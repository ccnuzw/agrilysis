import { describe, expect, it } from "bun:test";

import { mapReadiness } from "@/api/readiness";

describe("mapReadiness", () => {
  it("正常响应时保留依赖明细与跳过项", () => {
    const dto = mapReadiness({
      code: 0,
      msg: "ok",
      data: {
        status: "ok",
        components: [{ name: "db", ok: true }],
        skipped: ["cache"],
      },
    });

    expect(dto.status).toBe("ok");
    expect(dto.components).toHaveLength(1);
    expect(dto.components[0]?.name).toBe("db");
    expect(dto.skipped).toEqual(["cache"]);
  });

  it("降级响应保留 degraded 与失败原因，不假装正常", () => {
    const dto = mapReadiness({
      code: 0,
      data: {
        status: "degraded",
        components: [{ name: "cache", ok: false, detail: "缓存 ping 失败: 连接被拒绝" }],
      },
    });

    expect(dto.status).toBe("degraded");
    expect(dto.components[0]?.ok).toBe(false);
    expect(dto.components[0]?.detail).toContain("连接被拒绝");
  });

  it("data 缺失时给空数组兜底，页面结构不塌", () => {
    const dto = mapReadiness({ code: 0, msg: "ok" });

    expect(dto.status).toBe("unknown");
    expect(dto.components).toEqual([]);
    expect(dto.skipped).toEqual([]);
  });

  it("非对象输入同样兜底，不抛异常", () => {
    expect(() => mapReadiness(null)).not.toThrow();
    expect(mapReadiness("unexpected").status).toBe("unknown");
  });
});
