import { http, type Envelope } from "@/utils/requests";

/** 用户模型分类。 */
export type ModelCategory = "text" | "image" | "audio" | "video";

/** 模型能力三态。 */
export interface ModelCapabilities {
  /** 视觉输入。 */
  vision: boolean | null;
  /** 工具调用。 */
  tools: boolean | null;
  /** 推理。 */
  reasoning: boolean | null;
  /** 流式输出。 */
  streaming: boolean | null;
  /** 结构化输出。 */
  json_mode: boolean | null;
}

/** 用户端可选的模型。 */
export interface AvailableModel {
  /** 供应商 ID。 */
  provider_id: number;
  /** 供应商名称。 */
  provider_name: string;
  /** 模型 ID。 */
  model_id: string;
  /** 展示名。 */
  display_name: string;
  /** 模型类型。 */
  model_type: string;
  /** 能力三态。 */
  capabilities: ModelCapabilities;
  /** 上下文窗口。 */
  context_window?: number;
}

/** 当前用户的模型偏好。 */
export interface ModelPreference {
  /** 分类。 */
  category: ModelCategory;
  /** 供应商 ID；没有偏好时为 0。 */
  provider_id: number;
  /** 模型 ID；没有偏好时为空。 */
  model_id: string;
  /** 供应商名称。 */
  provider_name: string;
  /** 模型展示名。 */
  model_name: string;
  /** 是否仍可用。 */
  valid: boolean;
  /** 失效原因；可用时为空。 */
  reason: string;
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
 * 把后端模型转成用户端结构。
 *
 * @param raw 后端原始对象
 * @returns 可选模型
 */
export function mapAvailableModel(raw: unknown): AvailableModel {
  const source = raw as
    | (Partial<AvailableModel> & {
        supports_vision?: unknown;
        supports_tools?: unknown;
        supports_reasoning?: unknown;
        supports_streaming?: unknown;
        supports_json_mode?: unknown;
      })
    | null
    | undefined;
  return {
    provider_id: source?.provider_id ?? 0,
    provider_name: source?.provider_name ?? "",
    model_id: source?.model_id ?? "",
    display_name: source?.display_name || source?.model_id || "",
    model_type: source?.model_type ?? "unknown",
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
  };
}

/**
 * 把后端偏好转成前端结构。
 *
 * @param raw 后端原始对象
 * @returns 模型偏好
 */
export function mapPreference(raw: unknown): ModelPreference {
  const source = raw as Partial<ModelPreference> | null | undefined;
  return {
    category:
      source?.category === "image" || source?.category === "audio" || source?.category === "video"
        ? source.category
        : "text",
    provider_id: source?.provider_id ?? 0,
    model_id: source?.model_id ?? "",
    provider_name: source?.provider_name ?? "",
    model_name: source?.model_name ?? "",
    valid: source?.valid ?? false,
    reason: source?.reason ?? "",
  };
}

/** 分类展示名。 */
export const CATEGORY_LABELS: Record<ModelCategory, string> = {
  text: "文本",
  image: "图像",
  audio: "音频",
  video: "视频",
};

/**
 * 拉取某分类下用户可选的模型。
 *
 * @param category 分类
 * @returns 可选模型
 */
export async function listAvailableModels(category: ModelCategory): Promise<AvailableModel[]> {
  const response = await http.get<Envelope<unknown[]>>("/models", {
    params: { category },
  });
  return (response.data.data ?? []).map(mapAvailableModel);
}

/**
 * 读取当前用户在某分类下的模型偏好。
 *
 * @param category 分类
 * @returns 模型偏好
 */
export async function getPreference(category: ModelCategory): Promise<ModelPreference> {
  const response = await http.get<Envelope<unknown>>("/auth/model-preference", {
    params: { category },
  });
  return mapPreference(response.data.data);
}

/**
 * 保存当前用户在某分类下的模型偏好。
 *
 * @param category 分类
 * @param providerID 供应商 ID
 * @param modelID 模型 ID
 * @returns 保存后的偏好
 */
export async function savePreference(
  category: ModelCategory,
  providerID: number,
  modelID: string,
): Promise<ModelPreference> {
  const response = await http.put<Envelope<unknown>>("/auth/model-preference", {
    category,
    provider_id: providerID,
    model_id: modelID,
  });
  return mapPreference(response.data.data);
}

/**
 * 清除当前用户在某分类下的模型偏好。
 *
 * @param category 分类
 */
export async function clearPreference(category: ModelCategory): Promise<void> {
  await http.delete("/auth/model-preference", { params: { category } });
}
