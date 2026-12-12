import axios, { type AxiosResponse } from "axios";
import { toast } from "sonner";

import { ApiError, type Envelope, toApiError } from "@/utils/api-error";
import { clearToken, getToken } from "@/utils/auth-token";

export { ApiError, NETWORK_ERROR_CODE, toApiError, type Envelope } from "@/utils/api-error";

/** 后端 API 的统一前缀。 */
const API_BASE_URL = "/api/v1";

/** 令牌失效 / 未登录的业务码，与后端 errcode.ErrUnauthorized 对应。 */
export const UNAUTHORIZED_CODE = 10002;

/** 令牌失效时派发的事件名；App 监听它清空登录态，页面据 store 跳回登录页。 */
export const UNAUTHORIZED_EVENT = "agrilysis:unauthorized";

/** 同一错误码只留一条提示，避免并发请求同时失败时刷屏。 */
function notify(error: ApiError): void {
  toast.error(error.message, { id: `api-${error.code}` });
}

/**
 * 令牌失效的统一处理：清掉本地令牌并广播事件。
 *
 * 不在这里直接跳转：路由由 React 管，这里硬跳会整页刷新并丢掉当前上下文。
 *
 * @param error 已归一化的业务错误
 */
function handleUnauthorized(error: ApiError): void {
  if (error.code !== UNAUTHORIZED_CODE) {
    return;
  }
  clearToken();
  window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
}

/**
 * 前端唯一的 axios 实例。
 *
 * 约定：业务代码只通过 src/api/ 里的函数发请求，不直接 import axios。
 * 所有失败都会走全局提示；调用方只有在「失败后要做额外逻辑」时才 catch。
 *
 * 超时固定 15s：常规读写要快速失败，别让一个卡住的请求拖住页面。
 */
export const http = axios.create({
  baseURL: API_BASE_URL,
  timeout: 15000,
  headers: { "Content-Type": "application/json" },
});

// 每个请求自动带上令牌：登录后不必在各处手动拼 Authorization
http.interceptors.request.use((config) => {
  const token = getToken();
  if (token) {
    config.headers.set("Authorization", `Bearer ${token}`);
  }
  return config;
});

http.interceptors.response.use(
  (response: AxiosResponse<Envelope<unknown>>) => {
    // HTTP 2xx 但业务码非 0：后端把业务错误也走 2xx + code 的情况，这里统一拦
    const body = response.data;
    if (body && typeof body.code === "number" && body.code !== 0) {
      const error = new ApiError(
        body.code,
        body.msg || "请求失败",
        response.status,
        body.request_id,
      );
      handleUnauthorized(error);
      notify(error);
      return Promise.reject(error);
    }
    return response;
  },
  (error: unknown) => {
    const apiError = toApiError(error);
    handleUnauthorized(apiError);
    notify(apiError);
    return Promise.reject(apiError);
  },
);
