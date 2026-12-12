import { ApiError, type Envelope } from "@/utils/api-error";
import { clearToken, getToken } from "@/utils/auth-token";
import { UNAUTHORIZED_CODE, UNAUTHORIZED_EVENT } from "@/utils/requests";

/** SSE 消息的归一化形状。 */
export interface SSEMessage {
  /** 事件 ID；没有时为空串。 */
  id: string;
  /** 事件名；没有显式 event 时为 message。 */
  event: string;
  /** data 行按 SSE 规范用换行拼接。 */
  data: string;
}

/** SSE 订阅回调。 */
export interface SSEHandlers {
  /** 连接建立。 */
  onOpen?: () => void;
  /** 收到完整事件。 */
  onMessage?: (message: SSEMessage) => void;
  /** 一次连接尝试失败；仍可能继续重连。 */
  onError?: (error: unknown) => void;
}

/** SSE 订阅选项。 */
export interface SSEOptions {
  /** 中止信号。 */
  signal?: AbortSignal;
  /** 断点续传事件 ID。 */
  lastEventId?: string;
  /** 收到该事件后视为业务正常完成。 */
  doneEvent?: string;
  /** 最大重连次数；首次连接不计入重连。 */
  maxRetries?: number;
  /** 重连基础等待毫秒数。 */
  reconnectBaseMs?: number;
  /** 重连等待上限毫秒数。 */
  reconnectMaxMs?: number;
}

/** SSE 增量解析器。 */
export interface SSEParser {
  /** 喂入一个 UTF-8 文本块。 */
  feed(chunk: string): void;
  /** 流关闭时丢弃未结束的事件。 */
  finish(): void;
}

/**
 * 创建 SSE 增量解析器。
 *
 * @param onMessage 完整事件回调
 * @param initialId 上次连接已确认的事件 ID
 * @param onEventId 空行确认的续传 ID，即使该块无 data
 * @returns 增量解析器
 */
export function createSSEParser(
  onMessage: (message: SSEMessage) => void,
  initialId = "",
  onEventId?: (id: string) => void,
): SSEParser {
  let buffer = "";
  let lastEventId = initialId;
  let event = "";
  let data: string[] = [];
  let skipLeadingLF = false;

  function dispatch(): void {
    onEventId?.(lastEventId);
    if (data.length === 0) {
      event = "";
      return;
    }
    onMessage({ id: lastEventId, event: event || "message", data: data.join("\n") });
    event = "";
    data = [];
  }

  function consumeLine(line: string): void {
    if (line === "") {
      dispatch();
      return;
    }
    if (line.startsWith(":")) {
      return;
    }

    const colon = line.indexOf(":");
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? "" : line.slice(colon + 1);
    if (value.startsWith(" ")) {
      value = value.slice(1);
    }

    if (field === "event") {
      event = value;
    } else if (field === "data") {
      data.push(value);
    } else if (field === "id" && !value.includes("\0")) {
      lastEventId = value;
    }
  }

  function drain(): void {
    for (;;) {
      const newline = buffer.search(/[\r\n]/);
      if (newline === -1) {
        break;
      }
      const line = buffer.slice(0, newline);
      const first = buffer[newline];
      const skip = first === "\r" && buffer[newline + 1] === "\n" ? 2 : 1;
      skipLeadingLF = first === "\r" && newline === buffer.length - 1;
      buffer = buffer.slice(newline + skip);
      consumeLine(line);
    }
  }

  return {
    feed(chunk) {
      if (!chunk) {
        return;
      }
      buffer += skipLeadingLF && chunk.startsWith("\n") ? chunk.slice(1) : chunk;
      skipLeadingLF = false;
      drain();
    },
    finish() {
      buffer = "";
      event = "";
      data = [];
      skipLeadingLF = false;
    },
  };
}

/**
 * 计算 SSE 重连退避时间。
 *
 * @param attempt 第几次重连，从 1 开始
 * @param baseMs 基础等待
 * @param maxMs 最大等待
 * @returns 等待毫秒数
 */
export function computeReconnectDelay(attempt: number, baseMs = 500, maxMs = 10000): number {
  if (attempt <= 0) {
    return 0;
  }
  return Math.min(baseMs * 2 ** (attempt - 1), maxMs);
}

/** 可取消延迟；取消时立即返回。 */
async function delay(ms: number, signal?: AbortSignal): Promise<void> {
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

/** 统一执行 SSE 鉴权失效副作用。 */
function handleUnauthorized(error: ApiError): void {
  if (error.code !== UNAUTHORIZED_CODE) {
    return;
  }
  clearToken();
  window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
}

/** 尝试从非 SSE 响应读取后端统一 envelope。 */
async function responseError(response: Response): Promise<ApiError> {
  let body: Envelope<unknown> | undefined;
  try {
    body = (await response.clone().json()) as Envelope<unknown>;
  } catch {
    body = undefined;
  }

  if (body && typeof body.code === "number" && body.code !== 0) {
    return new ApiError(body.code, body.msg || "请求失败", response.status, body.request_id);
  }
  if (response.status === 401) {
    return new ApiError(UNAUTHORIZED_CODE, "未登录或登录已过期", response.status);
  }
  return new ApiError(
    response.status || -1,
    `SSE 连接失败（HTTP ${response.status}）`,
    response.status,
  );
}

/** 判断错误是否不应重试。 */
function isFatal(error: unknown): boolean {
  return error instanceof ApiError && error.code === UNAUTHORIZED_CODE;
}

/**
 * 建立可断线重连的 SSE 订阅。
 *
 * 只有收到 doneEvent（若配置）或调用方主动 abort 才算正常结束；连接失败重试耗尽会
 * reject 最后一次错误，避免把“已放弃订阅”伪装成任务正常完成。
 *
 * @param path API 路径（不含 `/api/v1`）
 * @param handlers 订阅回调
 * @param options 订阅选项
 */
export async function streamTask(
  path: string,
  handlers: SSEHandlers = {},
  options: SSEOptions = {},
): Promise<void> {
  const maxRetries = options.maxRetries ?? 3;
  let attempt = 0;
  let lastEventId = options.lastEventId ?? "";

  for (;;) {
    if (options.signal?.aborted) {
      return;
    }

    try {
      const headers = new Headers({ Accept: "text/event-stream" });
      const token = getToken();
      if (token) {
        headers.set("Authorization", `Bearer ${token}`);
      }
      if (lastEventId) {
        headers.set("Last-Event-ID", lastEventId);
      }
      const response = await fetch(`/api/v1${path}`, { headers, signal: options.signal });
      const contentType = response.headers.get("Content-Type") ?? "";
      if (!response.ok || !contentType.toLowerCase().includes("text/event-stream")) {
        const error = await responseError(response);
        handleUnauthorized(error);
        throw error;
      }
      if (!response.body) {
        throw new ApiError(-1, "SSE 响应没有可读取的数据流", response.status);
      }

      handlers.onOpen?.();
      let completed = false;
      const parser = createSSEParser(
        (message) => {
          if (completed) {
            return;
          }
          completed = message.event === options.doneEvent;
          handlers.onMessage?.(message);
        },
        lastEventId,
        (id) => {
          if (!completed) {
            lastEventId = id;
          }
        },
      );
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      try {
        while (!completed) {
          const { done, value } = await reader.read();
          if (done) {
            parser.finish();
            break;
          }
          parser.feed(decoder.decode(value, { stream: true }));
        }
      } finally {
        if (completed) {
          await reader.cancel();
        }
        reader.releaseLock();
      }

      if (completed || options.signal?.aborted || !options.doneEvent) {
        return;
      }
      throw new ApiError(-1, "SSE 连接在任务完成前中断");
    } catch (error) {
      if (options.signal?.aborted) {
        return;
      }
      handlers.onError?.(error);
      if (isFatal(error)) {
        throw error;
      }

      attempt += 1;
      if (attempt > maxRetries) {
        throw error;
      }
      await delay(
        computeReconnectDelay(attempt, options.reconnectBaseMs, options.reconnectMaxMs),
        options.signal,
      );
    }
  }
}
