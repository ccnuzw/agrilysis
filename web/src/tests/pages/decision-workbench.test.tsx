import { describe, expect, it } from "bun:test";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import type { AgriView } from "@/api/agri";
import {
  StageErrorNotice,
  buildCreateViewInput,
  isDraftEditable,
  isValidConfidence,
} from "@/pages/decision-workbench";

/** 一份 Copilot 草稿样例，供微调相关用例复用。 */
function sampleDraft(): AgriView {
  return {
    id: 0,
    instrument: "corn",
    dimension: "region_spread",
    direction: "long",
    windowStart: "2026-12-01T00:00:00Z",
    windowEnd: "2026-12-07T00:00:00Z",
    confidence: 0.65,
    grounding: ["indicator:21", "observation:11"],
    invalidationCondition: "价差回到 100 以内",
    authorType: "ai",
    status: "draft",
  };
}

describe("StageErrorNotice", () => {
  it("把失败说明和可执行的当前阶段重试动作放在一起", () => {
    let retries = 0;
    const onRetry = () => {
      retries += 1;
    };
    const notice = StageErrorNotice({
      stage: "计算区域价差",
      message: "服务暂时不可用",
      onRetry,
    });
    const children = notice.props.children as [ReactElement, ReactElement<{ onClick: () => void }>];
    const html = renderToStaticMarkup(notice);
    children[1].props.onClick();

    expect(retries).toBe(1);

    expect(html).toContain('role="alert"');
    expect(html).toContain("计算区域价差失败：服务暂时不可用");
    expect(html).toContain("重试计算区域价差");
    expect(html).toContain("button");
  });
});

describe("Copilot 草稿微调", () => {
  it("置信度只接受 0–1 的有限数，空串不算 0", () => {
    expect(isValidConfidence("0")).toBe(true);
    expect(isValidConfidence("1")).toBe(true);
    expect(isValidConfidence("0.42")).toBe(true);
    expect(isValidConfidence("")).toBe(false);
    expect(isValidConfidence("   ")).toBe(false);
    expect(isValidConfidence("-0.1")).toBe(false);
    expect(isValidConfidence("1.01")).toBe(false);
    expect(isValidConfidence("abc")).toBe(false);
  });

  it("失效条件非空且置信度合法才允许确认落库", () => {
    expect(isDraftEditable("0.5", "价差收敛")).toBe(true);
    expect(isDraftEditable("0.5", "   ")).toBe(false);
    expect(isDraftEditable("1.5", "价差收敛")).toBe(false);
    expect(isDraftEditable("", "价差收敛")).toBe(false);
  });

  it("落库请求采用用户微调后的置信度与失效条件，并保持 hybrid 语义", () => {
    const input = buildCreateViewInput(sampleDraft(), "0.35", "  价差回到 100 以内  ");

    expect(input.confidence).toBe(0.35);
    expect(input.invalidationCondition).toBe("价差回到 100 以内");
    // 草稿作者是 ai，但落库是人确认的 hybrid，不随草稿改动。
    expect(input.authorType).toBe("hybrid");
    expect(input.instrument).toBe("corn");
    expect(input.dimension).toBe("region_spread");
    expect(input.direction).toBe("long");
    expect(input.windowStart).toBe("2026-12-01T00:00:00Z");
    expect(input.windowEnd).toBe("2026-12-07T00:00:00Z");
    expect(input.grounding).toEqual(["indicator:21", "observation:11"]);
  });

  it("微调不修改原草稿的 grounding 数组", () => {
    const draft = sampleDraft();
    const input = buildCreateViewInput(draft, "0.4", "条件");
    input.grounding.push("observation:99");
    expect(draft.grounding).toEqual(["indicator:21", "observation:11"]);
  });
});
