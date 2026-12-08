import { AxiosError } from "axios";

/** 网络层错误（连不上、超时）统一用这个业务码，与后端的 1xxxx 区分开。 */
export const NETWORK_ERROR_CODE = -1;

/** 后端统一响应体。 */
export interface Envelope<T> {
  /** 0 表示成功，其余为业务码。 */
  code: number;
  /** 可直接展示给用户的提示。 */
  msg: string;
  /** 业务数据。 */
  data?: T;
  /** 排查用的请求 ID。 */
  request_id?: string;
}

/** 请求失败的统一错误类型，页面按 code 分支，不解析字符串。 */
export class ApiError extends Error {
  /** 业务码；网络层错误为 -1。 */
  readonly code: number;
  /** HTTP 状态码；没有响应时为 0。 */
  readonly status: number;
  /** 后端请求 ID，便于对日志。 */
  readonly requestId?: string;

  constructor(code: number, message: string, status = 0, requestId?: string) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
    this.requestId = requestId;
  }
}

/**
 * 把任意异常转成 ApiError。
 *
 * 纯函数，单独成文件是为了能在没有 DOM 的测试环境里直接跑：
 * 后端返回了带 code 的响应体就沿用它的码和文案；连不上、超时归到 NETWORK_ERROR_CODE。
 *
 * @param error axios 抛出的异常或任意值
 * @returns 统一的 ApiError
 */
export function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) {
    return error;
  }

  if (error instanceof AxiosError) {
    const response = error.response;
    const body = response?.data as Envelope<unknown> | undefined;

    if (response && body && typeof body.code === "number") {
      return new ApiError(body.code, body.msg || "请求失败", response.status, body.request_id);
    }
    if (response) {
      return new ApiError(response.status, `请求失败（HTTP ${response.status}）`, response.status);
    }
    if (error.code === "ECONNABORTED") {
      return new ApiError(NETWORK_ERROR_CODE, "请求超时，请稍后再试");
    }
    return new ApiError(NETWORK_ERROR_CODE, "网络不可用，请检查后端是否已启动");
  }

  return new ApiError(NETWORK_ERROR_CODE, "请求失败，请稍后再试");
}
