import { describe, expect, it } from "bun:test";

import { testSummary, testTone } from "@/lib/model-test";

describe("testTone", () => {
  it("工具调用成功优先判为通过", () => {
    expect(testTone({ tool_ok: true, chat_ok: false })).toBe("success");
  });

  it("只有基础对话成功判为部分可用", () => {
    expect(testTone({ tool_ok: false, chat_ok: true })).toBe("warning");
  });

  it("两项都失败判为失败", () => {
    expect(testTone({ tool_ok: false, chat_ok: false })).toBe("error");
  });
});

describe("testSummary", () => {
  it("拼出原因、模型与耗时", () => {
    expect(
      testSummary({
        models_ok: true,
        chat_ok: true,
        tool_ok: true,
        model: "gpt-4o",
        model_count: 7,
        latency_ms: 312,
        message: "基础对话与工具调用正常",
      }),
    ).toBe("基础对话与工具调用正常 · gpt-4o · 312 ms");
  });

  it("跳过空模型与零耗时，保留兜底原因", () => {
    expect(
      testSummary({
        models_ok: false,
        chat_ok: false,
        tool_ok: false,
        model: "",
        model_count: 0,
        latency_ms: 0,
        message: "",
      }),
    ).toBe("测试完成");
  });
});
