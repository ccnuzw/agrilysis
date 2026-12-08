import { AxiosError, AxiosHeaders } from "axios";
import { describe, expect, test } from "bun:test";

import { ApiError, NETWORK_ERROR_CODE, toApiError } from "@/utils/api-error";

/** 造一个带响应的 AxiosError。 */
function axiosErrorWithResponse(status: number, data: unknown): AxiosError {
  return new AxiosError("请求失败", "ERR_BAD_RESPONSE", undefined, undefined, {
    status,
    statusText: "",
    headers: new AxiosHeaders(),
    config: { headers: new AxiosHeaders() },
    data,
  });
}

describe("toApiError", () => {
  test("后端带 code 的响应体原样沿用码、文案与 request_id", () => {
    const error = axiosErrorWithResponse(404, {
      code: 10004,
      msg: "资源不存在",
      request_id: "abc123",
    });
    const result = toApiError(error);
    expect(result).toBeInstanceOf(ApiError);
    expect(result.code).toBe(10004);
    expect(result.status).toBe(404);
    expect(result.message).toBe("资源不存在");
    expect(result.requestId).toBe("abc123");
  });

  test("有响应体但没有 code 时用 HTTP 状态码兜底", () => {
    const result = toApiError(axiosErrorWithResponse(502, "<html>bad gateway</html>"));
    expect(result.code).toBe(502);
    expect(result.message).toContain("502");
  });

  test("超时归到网络错误码", () => {
    const error = new AxiosError("timeout", "ECONNABORTED");
    const result = toApiError(error);
    expect(result.code).toBe(NETWORK_ERROR_CODE);
    expect(result.message).toContain("超时");
  });

  test("连不上后端归到网络错误码", () => {
    const result = toApiError(new AxiosError("Network Error", "ERR_NETWORK"));
    expect(result.code).toBe(NETWORK_ERROR_CODE);
    expect(result.status).toBe(0);
  });

  test("已经是 ApiError 时原样返回，不重复包装", () => {
    const original = new ApiError(10001, "参数错误", 400);
    expect(toApiError(original)).toBe(original);
  });

  test("未知异常不抛出，转成兜底错误", () => {
    const result = toApiError(new Error("boom"));
    expect(result.code).toBe(NETWORK_ERROR_CODE);
    expect(result.message).toBe("请求失败，请稍后再试");
  });
});
