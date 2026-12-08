import { describe, expect, test } from "bun:test";

import { healthLabel, mapHealth } from "@/api/health";

describe("mapHealth", () => {
  test("正常响应时取 data 里的字段", () => {
    expect(mapHealth({ code: 0, msg: "ok", data: { status: "ok", version: "0.1.0" } })).toEqual({
      status: "ok",
      version: "0.1.0",
    });
  });

  test("data 缺失时给 unknown 兜底，不抛异常", () => {
    expect(mapHealth({ code: 0, msg: "ok" })).toEqual({ status: "unknown", version: "unknown" });
  });

  test("非对象输入同样兜底", () => {
    expect(mapHealth(null)).toEqual({ status: "unknown", version: "unknown" });
    expect(mapHealth("boom")).toEqual({ status: "unknown", version: "unknown" });
  });
});

describe("healthLabel", () => {
  test("正常时拼接版本号", () => {
    expect(healthLabel({ status: "ok", version: "0.1.0" })).toBe("服务正常 · v0.1.0");
  });

  test("异常状态原样展示，不假装正常", () => {
    expect(healthLabel({ status: "degraded", version: "0.1.0" })).toBe("服务状态未知 · degraded");
  });
});
