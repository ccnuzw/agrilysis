import { http, type Envelope } from "@/utils/requests";

/** 一条价格观测（事实账）。 */
export interface AgriObservation {
  /** 主键。 */
  id: number;
  /** 序列键（品种×地区×口径×来源×频率）。 */
  seriesKey: string;
  /** 品种。 */
  instrument: string;
  /** 地区。 */
  region: string;
  /** 单位。 */
  unit: string;
  /** 数值。 */
  value: number;
  /** 业务发生时间（RFC3339）。 */
  businessTime: string;
  /** 知晓时间（RFC3339）。 */
  knowledgeTime: string;
  /** 来源态。 */
  dataMode: string;
}

/** 一条派生指标。 */
export interface AgriIndicator {
  /** 主键。 */
  id: number;
  /** 指标编码。 */
  code: string;
  /** 品种。 */
  instrument: string;
  /** 指标值。 */
  value: number;
  /** 单位。 */
  unit: string;
  /** 业务时间（RFC3339）。 */
  businessTime: string;
  /** 输入数据的来源态。 */
  dataMode: string;
  /** 输入观测 ID（血缘）。 */
  inputObservationIds: number[];
}

/** 一条结构化观点。 */
export interface AgriView {
  /** 主键。 */
  id: number;
  /** 品种。 */
  instrument: string;
  /** 判断维度。 */
  dimension: string;
  /** 方向：long / short / neutral。 */
  direction: string;
  /** 时间窗起点（RFC3339）。 */
  windowStart: string;
  /** 时间窗终点（RFC3339）。 */
  windowEnd: string;
  /** 置信度 [0,1]。 */
  confidence: number;
  /** 依据引用。 */
  grounding: string[];
  /** 失效条件。 */
  invalidationCondition: string;
  /** 作者类型：human / ai / hybrid。 */
  authorType: string;
  /** 状态：draft / active / expired / invalidated。 */
  status: string;
}

/** 一条决策。 */
export interface AgriDecision {
  /** 主键。 */
  id: number;
  /** 决策类型：purchase / hedge。 */
  decisionType: string;
  /** 关联观点 ID。 */
  linkedViewIds: number[];
  /** 动作。 */
  action: string;
  /** 数量。 */
  size: number;
  /** 数量单位。 */
  unit: string;
  /** 状态。 */
  status: string;
}

/** 指标输入观测的录入参数。 */
export interface IngestObservationInput {
  /** 序列键。 */
  seriesKey: string;
  /** 品种。 */
  instrument: string;
  /** 地区。 */
  region: string;
  /** 单位。 */
  unit: string;
  /** 数值。 */
  value: number;
  /** 业务时间（RFC3339）。 */
  businessTime: string;
}

/** 落库观点的参数。 */
export interface CreateViewInput {
  /** 品种。 */
  instrument: string;
  /** 维度。 */
  dimension: string;
  /** 方向。 */
  direction: string;
  /** 时间窗起点（RFC3339）。 */
  windowStart: string;
  /** 时间窗终点（RFC3339）。 */
  windowEnd: string;
  /** 置信度。 */
  confidence: number;
  /** 依据引用。 */
  grounding: string[];
  /** 失效条件。 */
  invalidationCondition: string;
  /** 作者类型。 */
  authorType: string;
}

/** 创建决策的参数。 */
export interface CreateDecisionInput {
  /** 决策类型。 */
  decisionType: string;
  /** 关联观点 ID。 */
  linkedViewIds: number[];
  /** 动作。 */
  action: string;
  /** 数量。 */
  size: number;
  /** 数量单位。 */
  unit: string;
}

/** 一页纸里一条观点及其指标、观测血缘。 */
export interface AgriLineage {
  /** 观点。 */
  view: AgriView;
  /** 该观点引用的指标。 */
  indicators: AgriIndicator[];
  /** 回溯到的原子观测。 */
  observations: AgriObservation[];
}

/** 一条决策的一页纸快照。 */
export interface AgriOnePager {
  /** 生成时间（RFC3339）。 */
  generatedAt: string;
  /** 决策。 */
  decision: AgriDecision;
  /** 关联观点及完整血缘。 */
  views: AgriLineage[];
}

/** 把任意值读成可安全取字段的对象，非对象返回空对象（兜底缺字段）。 */
function asRecord(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" ? (value as Record<string, unknown>) : {};
}

/** 读出字符串字段，缺失或类型不符时给兜底值。 */
function readString(value: unknown, fallback = ""): string {
  return typeof value === "string" ? value : fallback;
}

/** 读出有限数值字段，缺失或非有限数时给兜底值。 */
function readNumber(value: unknown, fallback = 0): number {
  return typeof value === "number" && Number.isFinite(value) ? value : fallback;
}

/** 读出字符串数组，过滤掉非字符串元素。 */
function readStringArray(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === "string")
    : [];
}

/** 读出数值数组，过滤掉非数值元素。 */
function readNumberArray(value: unknown): number[] {
  return Array.isArray(value)
    ? value.filter((item): item is number => typeof item === "number" && Number.isFinite(item))
    : [];
}

/**
 * 把后端 snake_case 观测转成前端 camelCase 结构。
 *
 * 缺字段一律兜底，避免一个字段缺失把整页打崩。
 *
 * @param raw 后端返回的观测原始对象
 * @returns 前端观测结构
 */
export function mapAgriObservation(raw: unknown): AgriObservation {
  const data = asRecord(raw);
  return {
    id: readNumber(data.id),
    seriesKey: readString(data.series_key),
    instrument: readString(data.instrument),
    region: readString(data.region),
    unit: readString(data.unit),
    value: readNumber(data.value),
    businessTime: readString(data.business_time),
    knowledgeTime: readString(data.knowledge_time),
    dataMode: readString(data.data_mode),
  };
}

/**
 * 把后端 snake_case 指标转成前端 camelCase 结构。
 *
 * @param raw 后端返回的指标原始对象
 * @returns 前端指标结构
 */
export function mapAgriIndicator(raw: unknown): AgriIndicator {
  const data = asRecord(raw);
  return {
    id: readNumber(data.id),
    code: readString(data.code),
    instrument: readString(data.instrument),
    value: readNumber(data.value),
    unit: readString(data.unit),
    businessTime: readString(data.business_time),
    dataMode: readString(data.data_mode),
    inputObservationIds: readNumberArray(data.input_observation_ids),
  };
}

/**
 * 把后端 snake_case 观点转成前端 camelCase 结构。
 *
 * @param raw 后端返回的观点原始对象
 * @returns 前端观点结构
 */
export function mapAgriView(raw: unknown): AgriView {
  const data = asRecord(raw);
  return {
    id: readNumber(data.id),
    instrument: readString(data.instrument),
    dimension: readString(data.dimension),
    direction: readString(data.direction),
    windowStart: readString(data.window_start),
    windowEnd: readString(data.window_end),
    confidence: readNumber(data.confidence),
    grounding: readStringArray(data.grounding),
    invalidationCondition: readString(data.invalidation_condition),
    authorType: readString(data.author_type),
    status: readString(data.status),
  };
}

/**
 * 把后端 snake_case 决策转成前端 camelCase 结构。
 *
 * @param raw 后端返回的决策原始对象
 * @returns 前端决策结构
 */
export function mapAgriDecision(raw: unknown): AgriDecision {
  const data = asRecord(raw);
  return {
    id: readNumber(data.id),
    decisionType: readString(data.decision_type),
    linkedViewIds: readNumberArray(data.linked_view_ids),
    action: readString(data.action),
    size: readNumber(data.size),
    unit: readString(data.unit),
    status: readString(data.status),
  };
}

/**
 * 把后端 snake_case 一页纸转成前端 camelCase 结构，逐层转换观点、指标与观测。
 *
 * @param raw 后端返回的一页纸原始对象
 * @returns 前端一页纸结构
 */
export function mapAgriOnePager(raw: unknown): AgriOnePager {
  const data = asRecord(raw);
  const views = Array.isArray(data.views) ? data.views : [];
  return {
    generatedAt: readString(data.generated_at),
    decision: mapAgriDecision(data.decision),
    views: views.map((lineage) => {
      const entry = asRecord(lineage);
      return {
        view: mapAgriView(entry.view),
        indicators: Array.isArray(entry.indicators) ? entry.indicators.map(mapAgriIndicator) : [],
        observations: Array.isArray(entry.observations)
          ? entry.observations.map(mapAgriObservation)
          : [],
      };
    }),
  };
}

/**
 * 录入一条观测。
 *
 * @param input 录入参数（前端 camelCase）
 * @returns 落库后的观测
 */
export async function ingestObservation(input: IngestObservationInput): Promise<AgriObservation> {
  const response = await http.post<Envelope<unknown>>("/agri/observations", {
    series_key: input.seriesKey,
    instrument: input.instrument,
    region: input.region,
    unit: input.unit,
    value: input.value,
    business_time: input.businessTime,
  });
  return mapAgriObservation(response.data.data);
}

/**
 * 计算两个现货序列的区域价差 A − B。
 *
 * @param seriesA 被减序列
 * @param seriesB 减数序列
 * @returns 落库后的指标
 */
export async function computeRegionSpread(
  seriesA: string,
  seriesB: string,
): Promise<AgriIndicator> {
  const response = await http.post<Envelope<unknown>>("/agri/indicators/region-spread", {
    series_a: seriesA,
    series_b: seriesB,
  });
  return mapAgriIndicator(response.data.data);
}

/**
 * 由指标起草一条观点（不落库）。
 *
 * @param indicatorId 指标 ID
 * @param direction 方向
 * @param naturalLanguage 自然语言想法
 * @returns 草稿观点
 */
export async function draftView(
  indicatorId: number,
  direction: string,
  naturalLanguage = "",
): Promise<AgriView> {
  const response = await http.post<Envelope<unknown>>("/agri/copilot/views/draft", {
    indicator_id: indicatorId,
    direction,
    natural_language: naturalLanguage,
  });
  return mapAgriView(response.data.data);
}

/**
 * 确认落库一条观点。
 *
 * @param input 观点要素（前端 camelCase）
 * @returns 落库后的观点
 */
export async function createView(input: CreateViewInput): Promise<AgriView> {
  const response = await http.post<Envelope<unknown>>("/agri/views", {
    instrument: input.instrument,
    dimension: input.dimension,
    direction: input.direction,
    window_start: input.windowStart,
    window_end: input.windowEnd,
    confidence: input.confidence,
    grounding: input.grounding,
    invalidation_condition: input.invalidationCondition,
    author_type: input.authorType,
  });
  return mapAgriView(response.data.data);
}

/**
 * 读取当前用户创建的一条观点。
 *
 * @param id 观点 ID
 * @returns 观点
 */
export async function fetchView(id: number): Promise<AgriView> {
  const response = await http.get<Envelope<unknown>>(`/agri/views/${id}`);
  return mapAgriView(response.data.data);
}

/**
 * 创建一条决策。
 *
 * @param input 决策参数（前端 camelCase）
 * @returns 落库后的决策
 */
export async function createDecision(input: CreateDecisionInput): Promise<AgriDecision> {
  const response = await http.post<Envelope<unknown>>("/agri/decisions", {
    decision_type: input.decisionType,
    linked_view_ids: input.linkedViewIds,
    action: input.action,
    size: input.size,
    unit: input.unit,
  });
  return mapAgriDecision(response.data.data);
}

/**
 * 读取一条决策的一页纸。
 *
 * @param id 决策 ID
 * @returns 一页纸快照
 */
export async function fetchOnePager(id: number): Promise<AgriOnePager> {
  const response = await http.get<Envelope<unknown>>(`/agri/decisions/${id}/one-pager`);
  return mapAgriOnePager(response.data.data);
}
