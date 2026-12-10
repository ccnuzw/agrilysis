import { describe, expect, it } from "bun:test";

import { mapAdminUser, roleLabel } from "@/api/admin-users";
import {
  mapModel,
  mapProvider,
  mapSyncResult,
  mapTestResult,
  toModelType,
} from "@/api/model-providers";
import { mapAvailableModel, mapPreference } from "@/api/model-preference";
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
  it("协议默认 openai，保留密钥与模型计数", () => {
    const provider = mapProvider({
      id: 1,
      name: "OpenAI",
      protocol: "anthropic",
      base_url: "https://api.anthropic.com",
      enabled: true,
      has_api_key: true,
      api_key_masked: "sk-a****mnop",
      model_count: 3,
      enabled_model_count: 1,
    });
    expect(provider.protocol).toBe("anthropic");
    expect(provider.has_api_key).toBe(true);
    expect(provider.api_key_masked).toBe("sk-a****mnop");
    expect(provider.model_count).toBe(3);
    expect(provider.enabled_model_count).toBe(1);
  });

  it("未知协议按 openai 兜底", () => {
    expect(mapProvider({ protocol: "gemini" }).protocol).toBe("openai");
  });

  it("缺少脱敏密钥时回落为空串", () => {
    expect(mapProvider({}).api_key_masked).toBe("");
  });
});

describe("mapModel", () => {
  it("能力三态保留 null 为未知", () => {
    const model = mapModel({
      id: 5,
      provider_id: 1,
      model_id: "gpt-4o",
      display_name: "GPT-4o",
      model_type: "chat",
      supports_vision: true,
      supports_tools: null,
      supports_reasoning: false,
      context_window: 128000,
      enabled: true,
    });
    expect(model.model_type).toBe("chat");
    expect(model.capabilities.vision).toBe(true);
    expect(model.capabilities.tools).toBeNull();
    expect(model.capabilities.reasoning).toBe(false);
    expect(model.context_window).toBe(128000);
  });

  it("保留能力证据与三类上限", () => {
    const model = mapModel({
      model_id: "gpt-6.2-astra",
      context_window: 1050000,
      max_input_tokens: 922000,
      max_output_tokens: 128000,
      capability_facts: { vision: { value: true, source: "curated", confidence: "exact" } },
      status: "deprecated",
      successor_model: "gpt-6.2-sol",
    });
    expect(model.max_input_tokens).toBe(922000);
    expect(model.capability_facts?.vision?.source).toBe("curated");
    expect(model.status).toBe("deprecated");
    expect(model.successor_model).toBe("gpt-6.2-sol");
  });

  it("未知类型与字段兜底", () => {
    const model = mapModel({ model_type: "something", model_id: "m1" });
    expect(model.model_type).toBe("unknown");
    expect(model.display_name).toBe("m1");
    expect(toModelType("embedding")).toBe("embedding");
  });
});

describe("mapSyncResult", () => {
  it("保留新增、更新、删除与未知能力计数", () => {
    const result = mapSyncResult({ added: 2, updated: 1, deleted: 3, unknown_capability: 1 });
    expect(result.added).toBe(2);
    expect(result.deleted).toBe(3);
    expect(result.unknown_capability).toBe(1);
  });
});

describe("mapPreference", () => {
  it("保留失效原因与分类", () => {
    const pref = mapPreference({
      category: "image",
      provider_id: 2,
      model_id: "img-1",
      valid: false,
      reason: "模型已停用",
    });
    expect(pref.category).toBe("image");
    expect(pref.valid).toBe(false);
    expect(pref.reason).toBe("模型已停用");
  });

  it("未知分类按文本兜底", () => {
    expect(mapPreference({ category: "audio-x" }).category).toBe("text");
  });
});

describe("mapAvailableModel", () => {
  it("保留供应商、能力与上下文", () => {
    const model = mapAvailableModel({
      provider_id: 1,
      provider_name: "OpenAI",
      model_id: "gpt-4o",
      display_name: "GPT-4o",
      model_type: "chat",
      supports_vision: true,
      context_window: 128000,
    });
    expect(model.provider_name).toBe("OpenAI");
    expect(model.capabilities.vision).toBe(true);
    expect(model.context_window).toBe(128000);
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
