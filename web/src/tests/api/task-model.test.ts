import { describe, expect, it } from "bun:test";

import { isTerminalStatus, nextPollDelay, parseTaskEvent } from "@/api/task-model";

describe("isTerminalStatus", () => {
  it("只把成功、失败、取消识别为终态", () => {
    expect(isTerminalStatus("pending")).toBe(false);
    expect(isTerminalStatus("running")).toBe(false);
    expect(isTerminalStatus("succeeded")).toBe(true);
    expect(isTerminalStatus("failed")).toBe(true);
    expect(isTerminalStatus("cancelled")).toBe(true);
  });
});

describe("nextPollDelay", () => {
  it("指数退避并封顶", () => {
    expect(nextPollDelay(0)).toBe(0);
    expect(nextPollDelay(1, 1000, 10000)).toBe(1000);
    expect(nextPollDelay(2, 1000, 10000)).toBe(2000);
    expect(nextPollDelay(4, 1000, 10000)).toBe(8000);
    expect(nextPollDelay(9, 1000, 10000)).toBe(10000);
  });
});

describe("parseTaskEvent", () => {
  it("解析 JSON 任务负载", () => {
    expect(
      parseTaskEvent({
        id: "1",
        event: "progress",
        data: '{"id":"t","status":"running","progress":40}',
      }),
    ).toEqual({ event: "progress", task: { id: "t", status: "running", progress: 40 } });
  });

  it("非 JSON 负载不伪造任务快照", () => {
    expect(parseTaskEvent({ id: "", event: "ping", data: "keepalive" })).toEqual({
      event: "ping",
      task: undefined,
    });
  });
});
