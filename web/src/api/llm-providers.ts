import { http, type Envelope } from "@/utils/requests";

/** 供应商协议。 */
export type LLMProtocol = "openai" | "anthropic";

/** LLM 供应商配置。 */
export interface LLMProvider {
  /** 配置 ID。 */
  id: number;
  /** 配置名称。 */
  name: string;
  /** 协议。 */
  protocol: LLMProtocol;
  /** API 根地址。 */
  base_url: string;
  /** 默认模型。 */
  default_model: string;
  /** 是否启用。 */
  enabled: boolean;
  /** 是否已配置 API Key。 */
  has_api_key: boolean;
  /** 创建时间。 */
  created_at?: string;
}

/** 新增/修改供应商的表单值。 */
export interface LLMProviderInput {
  /** 配置名称。 */
  name: string;
  /** 协议。 */
  protocol: LLMProtocol;
  /** API 根地址。 */
  base_url: string;
  /** API Key；修改时留空表示不修改。 */
  api_key: string;
  /** 默认模型。 */
  default_model: string;
  /** 是否启用。 */
  enabled: boolean;
}

/** 供应商返回的模型。 */
export interface LLMModel {
  /** 模型 ID。 */
  id: string;
  /** 展示名。 */
  name: string;
}

/** 供应商测试结果。 */
export interface LLMTestResult {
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
 * 把后端供应商转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 供应商配置
 */
export function mapProvider(raw: unknown): LLMProvider {
  const source = raw as Partial<LLMProvider> | null | undefined;
  return {
    id: source?.id ?? 0,
    name: source?.name ?? "",
    protocol: source?.protocol === "anthropic" ? "anthropic" : "openai",
    base_url: source?.base_url ?? "",
    default_model: source?.default_model ?? "",
    enabled: source?.enabled ?? false,
    has_api_key: source?.has_api_key ?? false,
    ...(source?.created_at ? { created_at: source.created_at } : {}),
  };
}

/**
 * 把测试结果转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 测试结果
 */
export function mapTestResult(raw: unknown): LLMTestResult {
  const source = raw as Partial<LLMTestResult> | null | undefined;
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
export async function listProviders(): Promise<LLMProvider[]> {
  const response = await http.get<Envelope<unknown[]>>("/admin/llm/providers");
  return (response.data.data ?? []).map(mapProvider);
}

/**
 * 新增供应商。
 *
 * @param input 表单值
 * @returns 新建的配置
 */
export async function createProvider(input: LLMProviderInput): Promise<LLMProvider> {
  const response = await http.post<Envelope<unknown>>("/admin/llm/providers", input);
  return mapProvider(response.data.data);
}

/**
 * 修改供应商；api_key 为空时后端保留原密钥。
 *
 * @param id 配置 ID
 * @param input 表单值
 * @returns 更新后的配置
 */
export async function updateProvider(id: number, input: LLMProviderInput): Promise<LLMProvider> {
  const response = await http.patch<Envelope<unknown>>(`/admin/llm/providers/${id}`, input);
  return mapProvider(response.data.data);
}

/**
 * 删除供应商。
 *
 * @param id 配置 ID
 */
export async function deleteProvider(id: number): Promise<void> {
  await http.delete(`/admin/llm/providers/${id}`);
}

/**
 * 拉取供应商模型列表。
 *
 * @param id 配置 ID
 * @returns 模型列表
 */
export async function listProviderModels(id: number): Promise<LLMModel[]> {
  const response = await http.get<Envelope<unknown[]>>(`/admin/llm/providers/${id}/models`);
  return (response.data.data ?? []).map((raw) => {
    const source = raw as Partial<LLMModel> | null | undefined;
    return {
      id: source?.id ?? "",
      name: source?.name || source?.id || "",
    };
  });
}

/**
 * 测试供应商连通性、模型可用性与工具调用。
 *
 * @param id 配置 ID
 * @returns 测试结果
 */
export async function testProvider(id: number): Promise<LLMTestResult> {
  const response = await http.post<Envelope<unknown>>(`/admin/llm/providers/${id}/test`);
  return mapTestResult(response.data.data);
}
