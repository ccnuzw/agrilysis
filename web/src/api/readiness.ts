import { http, type Envelope } from "@/utils/requests";

/** 一路依赖的探活结果。 */
export interface ReadinessComponent {
  /** 依赖名，例如 db、cache。 */
  name: string;
  /** 是否可用。 */
  ok: boolean;
  /** 失败原因；正常时后端不返回。 */
  detail?: string;
}

/** 就绪检查的完整结果。 */
export interface ReadinessDto {
  /** ok 或 degraded。 */
  status: string;
  /** 已配置依赖的检查结果。 */
  components: ReadinessComponent[];
  /** 这次没检查的依赖（没配置），单独列出来免得被当成「检查过且正常」。 */
  skipped?: string[];
}

/**
 * 把后端原始响应转成前端结构。
 *
 * 字段缺失时给空数组兜底，让页面结构稳定；available 由 status 推出，
 * 不直接信 components —— 后端判定降级就有降级的理由。
 *
 * @param raw 请求层拿到的响应体
 * @returns 就绪数据
 */
export function mapReadiness(raw: unknown): ReadinessDto {
  const envelope = raw as Envelope<ReadinessDto> | null | undefined;
  const data = envelope?.data;
  return {
    status: data?.status ?? "unknown",
    components: data?.components ?? [],
    skipped: data?.skipped ?? [],
  };
}

/**
 * 读取依赖就绪状态。
 *
 * 依赖不可用时后端返回 503，请求层会统一提示并抛出 ApiError；
 * 调用方按 code 分支即可，不需要解析文案。
 *
 * @returns 就绪数据
 */
export async function fetchReadiness(): Promise<ReadinessDto> {
  const response = await http.get<Envelope<ReadinessDto>>("/ready");
  return mapReadiness(response.data);
}
