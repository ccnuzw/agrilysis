import { http, type Envelope } from "@/utils/requests";

/** 供应商协议。 */
export type ModelProtocol = "openai" | "anthropic";

/** 模型类型。 */
export type ProviderModelType =
  | "chat"
  | "embedding"
  | "rerank"
  | "image"
  | "audio"
  | "transcription"
  | "speech"
  | "video"
  | "moderation"
  | "unknown";

/** 模型能力键。 */
export type ModelCapability = "vision" | "tools" | "reasoning" | "streaming" | "json_mode";

/** 模型能力三态：true 支持、false 不支持、null 未知。 */
export type ModelCapabilityState = Record<ModelCapability, boolean | null>;

/** 单项能力的证据来源。 */
export interface ModelCapabilityFact {
  /** 是否支持。 */
  value: boolean;
  /** 证据来源：provider / curated / family / unknown。 */
  source: string;
  /** 置信度：exact / estimate；缺省为 exact。 */
  confidence?: string;
}

/** 模型供应商配置。 */
export interface ModelProvider {
  /** 配置 ID。 */
  id: number;
  /** 配置名称。 */
  name: string;
  /** 协议。 */
  protocol: ModelProtocol;
  /** API 根地址。 */
  base_url: string;
  /** 是否启用。 */
  enabled: boolean;
  /** 管理端展示顺序，越小越靠前。 */
  sort_order: number;
  /** 是否已配置 API Key。 */
  has_api_key: boolean;
  /** 脱敏后的 API Key（前 4 位 + **** + 后 4 位；短密钥整体打码）。 */
  api_key_masked: string;
  /** 模型总数。 */
  model_count: number;
  /** 已开放模型数。 */
  enabled_model_count: number;
  /** 最近同步时间。 */
  last_synced_at?: string;
}

/** 新增/修改供应商的表单值。 */
export interface ModelProviderInput {
  /** 配置名称。 */
  name: string;
  /** 协议。 */
  protocol: ModelProtocol;
  /** API 根地址。 */
  base_url: string;
  /** API Key；修改时留空表示不修改。 */
  api_key: string;
  /** 是否启用。 */
  enabled: boolean;
}

/** 供应商模型。 */
export interface ProviderModel {
  /** 数据库行 ID。 */
  id: number;
  /** 所属供应商 ID。 */
  provider_id: number;
  /** 供应商模型 ID。 */
  model_id: string;
  /** 展示名。 */
  display_name: string;
  /** 模型类型。 */
  model_type: ProviderModelType;
  /** 输入模态。 */
  input_modalities: string[];
  /** 输出模态。 */
  output_modalities: string[];
  /** 能力三态。 */
  capabilities: ModelCapabilityState;
  /** 上下文窗口。 */
  context_window?: number;
  /** 最大输出 token。 */
  max_output_tokens?: number;
  /** 最大输入 token；与总窗口口径不同。 */
  max_input_tokens?: number;
  /** 逐能力证据；键与 capabilities 对齐。 */
  capability_facts?: Partial<Record<ModelCapability, ModelCapabilityFact>>;
  /** 生命周期：active / deprecated / retired。 */
  status?: string;
  /** 建议迁移到的模型。 */
  successor_model?: string;
  /** 是否开放。 */
  enabled: boolean;
  /** 元数据来源。 */
  metadata_source: string;
  /** 最近同步时间。 */
  synced_at?: string;
}

/** 模型分页结果。 */
export interface ProviderModelPage {
  /** 当前页模型。 */
  items: ProviderModel[];
  /** 总条数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 模型列表筛选条件。 */
export interface ProviderModelQuery {
  /** 页码，从 1 开始。 */
  page: number;
  /** 每页条数。 */
  size: number;
  /** 模型 ID 或展示名模糊搜索。 */
  q: string;
  /** 类型筛选，空表示全部。 */
  type: string;
  /** 能力筛选，空表示全部。 */
  capability: string;
  /** 开放状态筛选，空表示全部。 */
  enabled: string;
}

/** 同步结果。 */
export interface ModelSyncResult {
  /** 新增模型数。 */
  added: number;
  /** 更新模型数。 */
  updated: number;
  /** 删除模型数。 */
  deleted: number;
  /** 能力未识别模型数。 */
  unknown_capability: number;
  /** 同步耗时。 */
  duration_ms: number;
  /** 同步完成时间。 */
  synced_at: string;
}

/** 供应商测试结果。 */
export interface ModelTestResult {
  /** 模型列表是否成功。 */
  models_ok: boolean;
  /** 基础对话是否成功。 */
  chat_ok: boolean;
  /** 工具调用是否成功。 */
  tool_ok: boolean;
  /** 使用的模型。 */
  model: string;
  /** 模型数量。 */
  model_count: number;
  /** 对话耗时。 */
  latency_ms: number;
  /** 结论或失败原因。 */
  message: string;
}

/**
 * 把未知值转成模型类型。
 *
 * @param value 后端原始值
 * @returns 合法模型类型
 */
export function toModelType(value: unknown): ProviderModelType {
  const allowed: ProviderModelType[] = [
    "chat",
    "embedding",
    "rerank",
    "image",
    "audio",
    "transcription",
    "speech",
    "video",
    "moderation",
    "unknown",
  ];
  return typeof value === "string" && allowed.includes(value as ProviderModelType)
    ? (value as ProviderModelType)
    : "unknown";
}

/**
 * 把未知值转成三态布尔。
 *
 * @param value 后端原始值
 * @returns true / false / null
 */
function nullableBool(value: unknown): boolean | null {
  return typeof value === "boolean" ? value : null;
}

/**
 * 把后端供应商转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 供应商配置
 */
export function mapProvider(raw: unknown): ModelProvider {
  const source = raw as Partial<ModelProvider> | null | undefined;
  return {
    id: source?.id ?? 0,
    name: source?.name ?? "",
    protocol: source?.protocol === "anthropic" ? "anthropic" : "openai",
    base_url: source?.base_url ?? "",
    enabled: source?.enabled ?? false,
    sort_order: source?.sort_order ?? 0,
    has_api_key: source?.has_api_key ?? false,
    api_key_masked: source?.api_key_masked ?? "",
    model_count: source?.model_count ?? 0,
    enabled_model_count: source?.enabled_model_count ?? 0,
    ...(source?.last_synced_at ? { last_synced_at: source.last_synced_at } : {}),
  };
}

/**
 * 把后端模型转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 模型
 */
export function mapModel(raw: unknown): ProviderModel {
  const source = raw as
    | (Partial<ProviderModel> & {
        supports_vision?: unknown;
        supports_tools?: unknown;
        supports_reasoning?: unknown;
        supports_streaming?: unknown;
        supports_json_mode?: unknown;
      })
    | null
    | undefined;
  return {
    id: source?.id ?? 0,
    provider_id: source?.provider_id ?? 0,
    model_id: source?.model_id ?? "",
    display_name: source?.display_name || source?.model_id || "",
    model_type: toModelType(source?.model_type),
    input_modalities: source?.input_modalities ?? [],
    output_modalities: source?.output_modalities ?? [],
    capabilities: {
      vision: nullableBool(source?.supports_vision),
      tools: nullableBool(source?.supports_tools),
      reasoning: nullableBool(source?.supports_reasoning),
      streaming: nullableBool(source?.supports_streaming),
      json_mode: nullableBool(source?.supports_json_mode),
    },
    ...(typeof source?.context_window === "number"
      ? { context_window: source.context_window }
      : {}),
    ...(typeof source?.max_output_tokens === "number"
      ? { max_output_tokens: source.max_output_tokens }
      : {}),
    ...(typeof source?.max_input_tokens === "number" && source.max_input_tokens > 0
      ? { max_input_tokens: source.max_input_tokens }
      : {}),
    ...(source?.capability_facts ? { capability_facts: source.capability_facts } : {}),
    ...(source?.status ? { status: source.status } : {}),
    ...(source?.successor_model ? { successor_model: source.successor_model } : {}),
    enabled: source?.enabled ?? false,
    metadata_source: source?.metadata_source ?? "unknown",
    ...(source?.synced_at ? { synced_at: source.synced_at } : {}),
  };
}

/**
 * 把后端同步结果转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 同步结果
 */
export function mapSyncResult(raw: unknown): ModelSyncResult {
  const source = raw as Partial<ModelSyncResult> | null | undefined;
  return {
    added: source?.added ?? 0,
    updated: source?.updated ?? 0,
    deleted: source?.deleted ?? 0,
    unknown_capability: source?.unknown_capability ?? 0,
    duration_ms: source?.duration_ms ?? 0,
    synced_at: source?.synced_at ?? "",
  };
}

/**
 * 把测试结果转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 测试结果
 */
export function mapTestResult(raw: unknown): ModelTestResult {
  const source = raw as Partial<ModelTestResult> | null | undefined;
  return {
    models_ok: source?.models_ok ?? false,
    chat_ok: source?.chat_ok ?? false,
    tool_ok: source?.tool_ok ?? false,
    model: source?.model ?? "",
    model_count: source?.model_count ?? 0,
    latency_ms: source?.latency_ms ?? 0,
    message: source?.message ?? "",
  };
}

/** 拉取供应商配置。 */
export async function listProviders(): Promise<ModelProvider[]> {
  const response = await http.get<Envelope<unknown[]>>("/admin/model-providers");
  return (response.data.data ?? []).map(mapProvider);
}

/**
 * 保存供应商展示顺序。
 *
 * @param ids 按目标顺序排列的供应商 ID，必须覆盖现有全部配置
 */
export async function reorderModelProviders(ids: number[]): Promise<void> {
  await http.put<Envelope<null>>("/admin/model-providers/order", { ids });
}

/**
 * 拉取单个供应商。
 *
 * @param id 配置 ID
 * @returns 供应商配置
 */
export async function getProvider(id: number): Promise<ModelProvider> {
  const response = await http.get<Envelope<unknown>>(`/admin/model-providers/${id}`);
  return mapProvider(response.data.data);
}

/**
 * 新增供应商。
 *
 * @param input 表单值
 * @returns 新建的配置
 */
export async function createProvider(input: ModelProviderInput): Promise<ModelProvider> {
  const response = await http.post<Envelope<unknown>>("/admin/model-providers", input);
  return mapProvider(response.data.data);
}

/**
 * 修改供应商；api_key 为空时后端保留密钥。
 *
 * @param id 配置 ID
 * @param input 表单值
 * @returns 更新后的配置
 */
export async function updateProvider(
  id: number,
  input: ModelProviderInput,
): Promise<ModelProvider> {
  const response = await http.patch<Envelope<unknown>>(`/admin/model-providers/${id}`, input);
  return mapProvider(response.data.data);
}

/**
 * 修改供应商启用状态。
 *
 * @param id 配置 ID
 * @param enabled 是否启用
 * @returns 更新后的配置
 */
export async function setProviderEnabled(id: number, enabled: boolean): Promise<ModelProvider> {
  const response = await http.patch<Envelope<unknown>>(`/admin/model-providers/${id}`, { enabled });
  return mapProvider(response.data.data);
}

/**
 * 删除供应商。
 *
 * @param id 配置 ID
 */
export async function deleteProvider(id: number): Promise<void> {
  await http.delete(`/admin/model-providers/${id}`);
}

/**
 * 同步供应商模型。
 *
 * @param id 配置 ID
 * @returns 同步结果
 */
export async function syncProvider(id: number): Promise<ModelSyncResult> {
  const response = await http.post<Envelope<unknown>>(`/admin/model-providers/${id}/sync`);
  return mapSyncResult(response.data.data);
}

/**
 * 拉取供应商模型列表。
 *
 * @param id 配置 ID
 * @param query 筛选与分页条件
 * @returns 模型分页
 */
export async function listProviderModels(
  id: number,
  query: ProviderModelQuery,
): Promise<ProviderModelPage> {
  const response = await http.get<
    Envelope<{ items: unknown[]; total: number; page: number; size: number }>
  >(`/admin/model-providers/${id}/models`, {
    params: {
      page: query.page,
      size: query.size,
      q: query.q || undefined,
      type: query.type || undefined,
      capability: query.capability || undefined,
      enabled: query.enabled || undefined,
    },
  });
  const data = response.data.data;
  return {
    items: (data?.items ?? []).map(mapModel),
    total: data?.total ?? 0,
    page: data?.page ?? query.page,
    size: data?.size ?? query.size,
  };
}

/**
 * 修改单个模型开放状态。
 *
 * @param providerID 供应商 ID
 * @param modelRowID 模型数据库行 ID
 * @param enabled 是否开放
 * @returns 更新后的模型
 */
export async function updateModelEnabled(
  providerID: number,
  modelRowID: number,
  enabled: boolean,
): Promise<ProviderModel> {
  const response = await http.patch<Envelope<unknown>>(
    `/admin/model-providers/${providerID}/models/${modelRowID}`,
    { enabled },
  );
  return mapModel(response.data.data);
}

/**
 * 测试供应商连通性、模型可用性与工具调用。
 *
 * @param id 配置 ID
 * @param modelID 可选模型 ID；为空时后端取第一个已开放模型
 * @returns 测试结果
 */
export async function testProvider(id: number, modelID?: string): Promise<ModelTestResult> {
  const response = await http.post<Envelope<unknown>>(
    `/admin/model-providers/${id}/test`,
    modelID ? { model_id: modelID } : {},
  );
  return mapTestResult(response.data.data);
}
