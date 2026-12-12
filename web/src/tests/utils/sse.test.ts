import { afterEach, beforeEach, describe, expect, it } from "bun:test";

import { ApiError } from "@/utils/api-error";
import { setToken } from "@/utils/auth-token";
import { UNAUTHORIZED_EVENT } from "@/utils/requests";
import { computeReconnectDelay, createSSEParser, streamTask } from "@/utils/sse";

const originalFetch = globalThis.fetch;
const originalWindow = globalThis.window;

/** Bun 的 fetch 类型额外带 preconnect；测试只关心调用行为，用 unknown 过渡。 */
function asFetch(impl: () => Promise<Response>): typeof fetch {
  return impl as unknown as typeof fetch;
}

/** 在 Bun 无 DOM 的测试环境中提供请求层所需的 window。 */
function installWindow(): void {
  const target = new EventTarget();
  const values = new Map<string, string>();
  const localStorage = {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
  };
  globalThis.window = Object.assign(target, { localStorage }) as unknown as Window &
    typeof globalThis;
}

beforeEach(() => {
  installWindow();
});

afterEach(() => {
  globalThis.fetch = originalFetch;
  globalThis.window = originalWindow;
});

describe("createSSEParser", () => {
  it("解析 event / id / 多行 data，并跨块保留未完成内容", () => {
    const messages: Array<{ id: string; event: string; data: string }> = [];
    const parser = createSSEParser((message) => messages.push(message));

    parser.feed("id: 7\nevent: progress\ndata: first\ndata: sec");
    parser.feed("ond\n\n");

    expect(messages).toEqual([{ id: "7", event: "progress", data: "first\nsecond" }]);
  });

  it("忽略注释心跳与没有 data 的空事件", () => {
    const messages: Array<{ id: string; event: string; data: string }> = [];
    const parser = createSSEParser((message) => messages.push(message));

    parser.feed(": ping\n\nevent: progress\n\n");

    expect(messages).toEqual([]);
  });
  it("CRLF 分隔符跨块时保留事件名", () => {
    const messages: Array<{ id: string; event: string; data: string }> = [];
    const parser = createSSEParser((message) => messages.push(message));

    parser.feed("event: progress\r");
    parser.feed("\ndata: ready\r\n\r\n");

    expect(messages).toEqual([{ id: "", event: "progress", data: "ready" }]);
  });

  it("EOF 丢弃没有空行结束的事件", () => {
    const messages: string[] = [];
    const parser = createSSEParser((message) => messages.push(message.data));

    parser.feed("data: complete\r\r");
    parser.feed("data: partial\n");
    parser.finish();

    expect(messages).toEqual(["complete"]);
  });

  it("末尾单独的 CR 也能立刻结束事件", () => {
    const messages: string[] = [];
    const parser = createSSEParser((message) => messages.push(message.data));

    parser.feed("data: complete\r\r");
    expect(messages).toEqual(["complete"]);
    parser.finish();
    expect(messages).toEqual(["complete"]);
  });
});

describe("computeReconnectDelay", () => {
  it("指数退避并封顶", () => {
    expect(computeReconnectDelay(1, 100, 1000)).toBe(100);
    expect(computeReconnectDelay(2, 100, 1000)).toBe(200);
    expect(computeReconnectDelay(9, 100, 1000)).toBe(1000);
  });
});

describe("streamTask", () => {
  it("收到空事件 ID 后重连不再发送旧的 Last-Event-ID", async () => {
    const receivedIds: Array<string | null> = [];
    globalThis.fetch = (async (_url: unknown, init?: RequestInit) => {
      receivedIds.push(new Headers(init?.headers).get("Last-Event-ID"));
      const body = receivedIds.length === 1 ? "id:\n\n" : "event: done\ndata: ok\n\n";
      return new Response(body, { headers: { "Content-Type": "text/event-stream" } });
    }) as typeof fetch;

    await streamTask(
      "/tasks/t/stream",
      {},
      {
        lastEventId: "previous",
        doneEvent: "done",
        reconnectBaseMs: 0,
      },
    );

    expect(receivedIds).toEqual(["previous", null]);
  });

  it("同一个数据块中收到 done 后不再交付后续事件", async () => {
    const events: string[] = [];
    globalThis.fetch = asFetch(
      async () =>
        new Response("event: done\ndata: ok\n\nevent: progress\ndata: stale\n\n", {
          headers: { "Content-Type": "text/event-stream" },
        }),
    );

    await streamTask(
      "/tasks/t/stream",
      { onMessage: ({ event }) => events.push(event) },
      {
        doneEvent: "done",
      },
    );

    expect(events).toEqual(["done"]);
  });

  it("重试耗尽后 reject 最后一次错误，而不是伪装成正常结束", async () => {
    let calls = 0;
    const finalError = new TypeError("network down");
    globalThis.fetch = asFetch(async () => {
      calls += 1;
      throw finalError;
    });

    await expect(
      streamTask("/tasks/t/stream", {}, { maxRetries: 1, reconnectBaseMs: 0 }),
    ).rejects.toBe(finalError);
    expect(calls).toBe(2);
  });

  it("识别非 401 响应里的 10002，清令牌、广播鉴权失效且不重试", async () => {
    setToken("expired-token");
    let calls = 0;
    let unauthorizedEvents = 0;
    const listener = () => {
      unauthorizedEvents += 1;
    };
    window.addEventListener(UNAUTHORIZED_EVENT, listener);
    globalThis.fetch = asFetch(async () => {
      calls += 1;
      return new Response(JSON.stringify({ code: 10002, msg: "未登录或登录已过期" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });

    try {
      await expect(
        streamTask("/tasks/t/stream", {}, { maxRetries: 3, reconnectBaseMs: 0 }),
      ).rejects.toMatchObject({
        code: 10002,
        message: "未登录或登录已过期",
      } satisfies Partial<ApiError>);
      expect(calls).toBe(1);
      expect(window.localStorage.getItem("agrilysis.auth.token")).toBeNull();
      expect(unauthorizedEvents).toBe(1);
    } finally {
      window.removeEventListener(UNAUTHORIZED_EVENT, listener);
    }
  });
});
