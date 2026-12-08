import { http, type Envelope } from "@/utils/requests";

/** 后端健康检查返回的数据。 */
export interface HealthDto {
  /** 服务状态，正常为 ok。 */
  status: string;
  /** 后端构建版本，用于确认跑的是哪一版。 */
  version: string;
}

/**
 * 把后端原始响应转成前端结构。
 *
 * 后端字段缺失或返回非对象时给 unknown 兜底，不让页面因为一个字段缺失整屏报错。
 *
 * @param raw 请求层拿到的响应体
 * @returns 前端使用的健康数据结构
 */
export function mapHealth(raw: unknown): HealthDto {
  const envelope = raw as Envelope<HealthDto> | null | undefined;
  const data = envelope?.data;
  return {
    status: data?.status ?? "unknown",
    version: data?.version ?? "unknown",
  };
}

/**
 * 生成给用户看的一行状态文案。
 *
 * @param dto 健康数据
 * @returns 例如「服务正常 · v0.1.0」
 */
export function healthLabel(dto: HealthDto): string {
  return dto.status === "ok" ? `服务正常 · v${dto.version}` : `服务状态未知 · ${dto.status}`;
}

/**
 * 读取后端健康状态。
 *
 * 路径由请求层的 baseURL（/api/v1）拼接，开发时经 Vite 代理转发到后端。
 * 失败由请求层统一提示；调用方只有在需要额外逻辑时才 catch。
 *
 * @returns 健康数据
 */
export async function fetchHealth(): Promise<HealthDto> {
  const response = await http.get<Envelope<HealthDto>>("/health");
  return mapHealth(response.data);
}
