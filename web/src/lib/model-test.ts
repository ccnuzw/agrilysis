import type { ModelTestResult } from "@/api/model-providers";

/** 测试结果的视觉档位。 */
export type TestTone = "success" | "warning" | "error";

/** 按工具调用与基础对话的结果推出档位；部分可用不冒充失败。 */
export function testTone(result: Pick<ModelTestResult, "tool_ok" | "chat_ok">): TestTone {
  if (result.tool_ok) {
    return "success";
  }
  if (result.chat_ok) {
    return "warning";
  }
  return "error";
}

/** 把结果压成一行说明：原因 · 模型 · 耗时。 */
export function testSummary(result: ModelTestResult): string {
  return [
    result.message || "测试完成",
    result.model,
    result.latency_ms ? `${result.latency_ms} ms` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
