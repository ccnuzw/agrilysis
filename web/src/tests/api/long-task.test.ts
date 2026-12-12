import { afterEach, describe, expect, it } from "bun:test";

import { fetchLongTask, waitForLongTask } from "@/api/long-task";
import { http } from "@/utils/requests";

const originalGet = http.get.bind(http);

afterEach(() => {
  http.get = originalGet;
});

describe("fetchLongTask", () => {
  it("把 AbortSignal 传给 axios 请求", async () => {
    const controller = new AbortController();
    let receivedSignal: AbortSignal | undefined;
    http.get = (async (_url: string, config?: { signal?: AbortSignal }) => {
      receivedSignal = config?.signal;
      return {
        data: {
          code: 0,
          msg: "ok",
          data: { id: "task-1", status: "succeeded", progress: 100 },
        },
      };
    }) as typeof http.get;

    await fetchLongTask("task-1", controller.signal);

    expect(receivedSignal).toBe(controller.signal);
  });
});

describe("waitForLongTask", () => {
  it("轮询请求进行中 abort 时向下游 signal 传播并中止请求", async () => {
    const controller = new AbortController();
    let receivedSignal: AbortSignal | undefined;
    let requests = 0;

    http.get = ((_url: string, config?: { signal?: AbortSignal }) => {
      requests += 1;
      receivedSignal = config?.signal;
      return new Promise((_resolve, reject) => {
        config?.signal?.addEventListener(
          "abort",
          () => reject(new DOMException("请求已取消", "AbortError")),
          { once: true },
        );
      });
    }) as typeof http.get;

    const waiting = waitForLongTask("task-1", { signal: controller.signal });
    controller.abort();

    await expect(waiting).rejects.toMatchObject({ name: "AbortError" });
    expect(receivedSignal).toBe(controller.signal);
    expect(requests).toBe(1);
  });
});
