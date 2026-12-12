import type { SSEMessage } from "@/utils/sse";

/** 长任务状态。 */
export type TaskStatus = "pending" | "running" | "succeeded" | "failed" | "cancelled";

/** 长任务快照。 */
export interface LongTask<T = unknown> {
  /** 任务 ID。 */
  id: string;
  /** 当前状态。 */
  status: TaskStatus;
  /** 0–100 的执行进度。 */
  progress?: number;
  /** 成功时的业务结果。 */
  result?: T;
  /** 失败时的错误信息。 */
  error?: string;
}

/** SSE 中归一化后的任务事件。 */
export interface TaskStreamEvent<T = unknown> {
  /** SSE 事件名。 */
  event: string;
  /** 可解析时附带的任务快照。 */
  task?: LongTask<T>;
}

/**
 * 判断任务状态是否已经结束。
 *
 * @param status 任务状态
 * @returns 是否为终态
 */
export function isTerminalStatus(status: TaskStatus): boolean {
  return status === "succeeded" || status === "failed" || status === "cancelled";
}

/**
 * 计算轮询退避时间。
 *
 * @param attempt 已完成的等待次数
 * @param baseMs 基础间隔
 * @param maxMs 最大间隔
 * @returns 本轮等待毫秒数
 */
export function nextPollDelay(attempt: number, baseMs = 1000, maxMs = 10000): number {
  if (attempt <= 0) {
    return 0;
  }
  return Math.min(baseMs * 2 ** (attempt - 1), maxMs);
}

/**
 * 把一条 SSE 消息转换为任务事件。
 *
 * 非 JSON 心跳或控制消息仍保留事件名，但不伪造任务快照。
 *
 * @param message 原始 SSE 消息
 * @returns 任务事件
 */
export function parseTaskEvent<T>(message: SSEMessage): TaskStreamEvent<T> {
  try {
    const task = JSON.parse(message.data) as LongTask<T>;
    return { event: message.event, task };
  } catch {
    return { event: message.event, task: undefined };
  }
}
