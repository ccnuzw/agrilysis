import { describe, expect, it } from "bun:test";

import {
  mapAgriDecision,
  mapAgriIndicator,
  mapAgriObservation,
  mapAgriOnePager,
  mapAgriView,
} from "@/api/agri";

describe("Agri API 映射层", () => {
  it("mapAgriObservation 把后端 snake_case 转成前端 camelCase", () => {
    const obs = mapAgriObservation({
      id: 11,
      series_key: "corn:A",
      instrument: "corn",
      region: "A",
      unit: "元/吨",
      value: 3000,
      business_time: "2026-12-01T08:00:00Z",
      knowledge_time: "2026-12-01T09:00:00Z",
      data_mode: "imported",
    });

    expect(obs).toEqual({
      id: 11,
      seriesKey: "corn:A",
      instrument: "corn",
      region: "A",
      unit: "元/吨",
      value: 3000,
      businessTime: "2026-12-01T08:00:00Z",
      knowledgeTime: "2026-12-01T09:00:00Z",
      dataMode: "imported",
    });
  });

  it("mapAgriObservation 缺字段时按类型兜底，不抛错", () => {
    const empty = mapAgriObservation({});
    expect(empty).toEqual({
      id: 0,
      seriesKey: "",
      instrument: "",
      region: "",
      unit: "",
      value: 0,
      businessTime: "",
      knowledgeTime: "",
      dataMode: "",
    });
    expect(mapAgriObservation(null).id).toBe(0);
    expect(mapAgriObservation({ value: "三千" }).value).toBe(0);
  });

  it("mapAgriIndicator 转换取值并保留输入观测血缘数组", () => {
    const ind = mapAgriIndicator({
      id: 21,
      code: "region_spread",
      instrument: "corn",
      value: 200,
      unit: "元/吨",
      business_time: "2026-12-01T08:00:00Z",
      data_mode: "imported",
      input_observation_ids: [11, 12],
    });

    expect(ind).toEqual({
      id: 21,
      code: "region_spread",
      instrument: "corn",
      value: 200,
      unit: "元/吨",
      businessTime: "2026-12-01T08:00:00Z",
      dataMode: "imported",
      inputObservationIds: [11, 12],
    });
    expect(mapAgriIndicator({}).inputObservationIds).toEqual([]);
    expect(mapAgriIndicator({ input_observation_ids: ["x", 3] }).inputObservationIds).toEqual([3]);
  });

  it("mapAgriView 转换观点全部要素", () => {
    const view = mapAgriView({
      id: 31,
      instrument: "corn",
      dimension: "region_spread",
      direction: "long",
      window_start: "2026-12-01T00:00:00Z",
      window_end: "2026-12-07T00:00:00Z",
      confidence: 0.65,
      grounding: ["indicator:21"],
      invalidation_condition: "价差回到 100 以内",
      author_type: "hybrid",
      status: "active",
    });

    expect(view).toEqual({
      id: 31,
      instrument: "corn",
      dimension: "region_spread",
      direction: "long",
      windowStart: "2026-12-01T00:00:00Z",
      windowEnd: "2026-12-07T00:00:00Z",
      confidence: 0.65,
      grounding: ["indicator:21"],
      invalidationCondition: "价差回到 100 以内",
      authorType: "hybrid",
      status: "active",
    });

    const fallback = mapAgriView({ grounding: "bad" });
    expect(fallback.grounding).toEqual([]);
    expect(fallback.confidence).toBe(0);
    expect(fallback.invalidationCondition).toBe("");
  });

  it("mapAgriDecision 转换决策并过滤非法关联观点", () => {
    const decision = mapAgriDecision({
      id: 41,
      decision_type: "purchase",
      linked_view_ids: [31],
      action: "buy",
      size: 100,
      unit: "吨",
      status: "proposed",
    });

    expect(decision).toEqual({
      id: 41,
      decisionType: "purchase",
      linkedViewIds: [31],
      action: "buy",
      size: 100,
      unit: "吨",
      status: "proposed",
    });
    expect(mapAgriDecision({ linked_view_ids: [null, 5] }).linkedViewIds).toEqual([5]);
  });

  it("mapAgriOnePager 逐层转换决策、观点、指标与观测血缘", () => {
    const pager = mapAgriOnePager({
      generated_at: "2026-12-01T10:00:00Z",
      decision: { id: 41, decision_type: "purchase", linked_view_ids: [31], status: "proposed" },
      views: [
        {
          view: { id: 31, direction: "long", confidence: 0.5, invalidation_condition: "x" },
          indicators: [{ id: 21, value: 200 }],
          observations: [{ id: 11, series_key: "corn:A", value: 3000, business_time: "t" }],
        },
      ],
    });

    expect(pager.generatedAt).toBe("2026-12-01T10:00:00Z");
    expect(pager.decision.id).toBe(41);
    expect(pager.decision.decisionType).toBe("purchase");
    expect(pager.views).toHaveLength(1);
    expect(pager.views[0]?.view.direction).toBe("long");
    expect(pager.views[0]?.indicators[0]?.value).toBe(200);
    expect(pager.views[0]?.observations[0]?.seriesKey).toBe("corn:A");
    expect(pager.views[0]?.observations[0]?.businessTime).toBe("t");
  });

  it("mapAgriOnePager 缺字段时给出空一页纸而非崩溃", () => {
    const empty = mapAgriOnePager({});
    expect(empty.generatedAt).toBe("");
    expect(empty.decision.id).toBe(0);
    expect(empty.views).toEqual([]);
    expect(
      mapAgriOnePager({ views: [{ view: {}, indicators: null, observations: null }] }).views[0],
    ).toEqual({ view: mapAgriView({}), indicators: [], observations: [] });
  });
});
