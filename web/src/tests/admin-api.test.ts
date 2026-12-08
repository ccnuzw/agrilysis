import { describe, expect, it } from "bun:test";

import { mapAdminUser, roleLabel } from "@/api/admin-users";
import { mapProvider, mapTestResult } from "@/api/llm-providers";
import { mapAuthUser } from "@/api/auth";

describe("roleLabel", () => {
  it("三个角色都有中文名", () => {
    expect(roleLabel("super_admin")).toBe("超级管理员");
    expect(roleLabel("admin")).toBe("管理员");
    expect(roleLabel("user")).toBe("用户");
    expect(roleLabel("unknown")).toBe("用户");
  });
});

describe("mapAuthUser role", () => {
  it("缺角色时按普通用户兜底", () => {
    expect(mapAuthUser({ data: { username: "alice" } }).role).toBe("user");
  });

  it("保留后端返回的角色", () => {
    expect(mapAuthUser({ data: { username: "root", role: "super_admin" } }).role).toBe(
      "super_admin",
    );
  });
});

describe("mapAdminUser", () => {
  it("保留创建时间并复用用户字段", () => {
    const user = mapAdminUser({
      id: 3,
      username: "bob",
      nickname: "小鲍",
      status: 1,
      role: "admin",
      created_at: "2026-12-09T10:00:00+08:00",
    });
    expect(user.id).toBe(3);
    expect(user.role).toBe("admin");
    expect(user.created_at).toBe("2026-12-09T10:00:00+08:00");
  });

  it("缺字段时兜底", () => {
    const user = mapAdminUser({});
    expect(user.id).toBe(0);
    expect(user.role).toBe("user");
  });
});

describe("mapProvider", () => {
  it("协议默认 openai，保留密钥状态", () => {
    const provider = mapProvider({
      id: 1,
      name: "OpenAI",
      protocol: "anthropic",
      base_url: "https://api.anthropic.com",
      default_model: "claude",
      enabled: true,
      has_api_key: true,
    });
    expect(provider.protocol).toBe("anthropic");
    expect(provider.has_api_key).toBe(true);
  });

  it("未知协议按 openai 兜底", () => {
    expect(mapProvider({ protocol: "gemini" }).protocol).toBe("openai");
  });
});

describe("mapTestResult", () => {
  it("保留三步结果与耗时", () => {
    const result = mapTestResult({
      models_ok: true,
      chat_ok: true,
      tool_ok: false,
      model: "m1",
      model_count: 2,
      latency_ms: 120,
      message: "工具没调用",
    });
    expect(result.models_ok).toBe(true);
    expect(result.tool_ok).toBe(false);
    expect(result.model_count).toBe(2);
    expect(result.latency_ms).toBe(120);
  });

  it("缺字段时全为 false", () => {
    expect(mapTestResult(null).chat_ok).toBe(false);
  });
});
