import { http, type Envelope } from "@/utils/requests";
import {
  isTerminalStatus,
  nextPollDelay,
  parseTaskEvent,
  type LongTask,
  type TaskStreamEvent,
} from "@/api/task-model";
import { streamTask as streamSSE } from "@/utils/sse";

export type { LongTask, TaskStatus, TaskStreamEvent } from "@/api/task-model";
export { isTerminalStatus, nextPollDelay, parseTaskEvent } from "@/api/task-model";

/** 可取消等待；被 abort 时提前结束，下一轮会统一抛 AbortError。 */
async function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  if (ms <= 0 || signal?.aborted) {
    return;
  }

  const { promise, resolve } = Promise.withResolvers<void>();
  const timer = setTimeout(resolve, ms);
  signal?.addEventListener(
    "abort",
    () => {
      clearTimeout(timer);
      resolve();
    },
    { once: true },
  );
  await promise;
}

/**
 * 提交一个长任务。
 *
 * 长任务沿用统一 axios 实例的鉴权和错误语义，但单次提交关闭默认 15s 超时。
 *
 * @param path 任务提交接口路径（以 `/` 开头，不含 API 前缀）
 * @param payload 提交参数
 * @returns 任务快照
 */
export async function submitLongTask<T>(path: string, payload?: unknown): Promise<LongTask<T>> {
  const response = await http.post<Envelope<LongTask<T>>>(path, payload ?? {}, { timeout: 0 });
  return response.data.data as LongTask<T>;
}

/**
 * 读取长任务当前快照。
 *
 * @param id 任务 ID
 * @param signal 中止信号；会直接传给 axios，确保在途请求可取消
 * @returns 任务快照
 */
export async function fetchLongTask<T>(id: string, signal?: AbortSignal): Promise<LongTask<T>> {
  const response = await http.get<Envelope<LongTask<T>>>(`/tasks/${id}`, { signal });
  return response.data.data as LongTask<T>;
}

/** 轮询选项。 */
export interface WaitTaskOptions {
  /** 中止信号。 */
  signal?: AbortSignal;
  /** 每次拿到新快照时回调。 */
  onUpdate?: (task: LongTask<unknown>) => void;
  /** 基础轮询间隔（毫秒）。 */
  baseMs?: number;
  /** 轮询间隔上限（毫秒）。 */
  maxMs?: number;
}

/**
 * 轮询一个长任务直到终态。
 *
 * @param id 任务 ID
 * @param options 轮询选项
 * @returns 终态任务快照
 */
export async function waitForLongTask<T>(
  id: string,
  options: WaitTaskOptions = {},
): Promise<LongTask<T>> {
  let attempt = 0;

  for (;;) {
    if (options.signal?.aborted) {
      throw new DOMException("任务轮询已取消", "AbortError");
    }

    let task: LongTask<T>;
    try {
      task = await fetchLongTask<T>(id, options.signal);
    } catch (error) {
      if (options.signal?.aborted) {
        throw new DOMException("任务轮询已取消", "AbortError");
      }
      throw error;
    }
    options.onUpdate?.(task);
    if (isTerminalStatus(task.status)) {
      return task;
    }

    attempt += 1;
    await sleep(nextPollDelay(attempt, options.baseMs, options.maxMs), options.signal);
  }
}

/** 流式订阅选项。 */
export interface StreamTaskOptions {
  /** 中止信号。 */
  signal?: AbortSignal;
  /** 断点续传 ID。 */
  lastEventId?: string;
  /** 最大重连次数。 */
  maxRetries?: number;
}

/** 流式订阅回调。 */
export interface TaskStreamHandlers<T> {
  /** 连接建立。 */
  onOpen?: () => void;
  /** 收到一条任务事件。 */
  onEvent?: (event: TaskStreamEvent<T>) => void;
  /** 一次连接尝试失败；仍可能继续重连。 */
  onError?: (error: unknown) => void;
}

/**
 * 流式订阅一个长任务的进度。
 *
 * @param id 任务 ID
 * @param handlers 回调
 * @param options 订阅选项
 * @returns 正常完成或主动取消后 resolve；重试耗尽时 reject
 */
export function streamLongTask<T>(
  id: string,
  handlers: TaskStreamHandlers<T>,
  options: StreamTaskOptions = {},
): Promise<void> {
  return streamSSE(
    `/tasks/${id}/stream`,
    {
      onOpen: handlers.onOpen,
      onMessage: (message) => handlers.onEvent?.(parseTaskEvent<T>(message)),
      onError: handlers.onError,
    },
    {
      signal: options.signal,
      lastEventId: options.lastEventId,
      doneEvent: "done",
      maxRetries: options.maxRetries,
    },
  );
}
