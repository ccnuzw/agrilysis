import { describe, expect, it } from "bun:test";

import {
  auditRangeBounds,
  buildAuditQuery,
  downloadAuditCsv,
  mapAuditLogDetail,
  mapAuditLogItem,
  mapAuditMeta,
  withFreshWindow,
  type AuditQuery,
} from "@/api/audit";
import { mapAuditEntry } from "@/api/admin-users";

const query: AuditQuery = {
  from: "2026-12-03T00:00:00Z",
  to: "2026-12-10T00:00:00Z",
  actor: "zhang",
  actor_id: 3,
  module: "user",
  action: "user.role_change",
  target_type: "user",
  target_id: 12,
  result: "success",
  severity: "critical",
  q: "lisi",
  page: 2,
  size: 20,
};

describe("mapAuditLogItem", () => {
  it("保留字段并兜底未知值", () => {
    const item = mapAuditLogItem({
      id: 1,
      created_at: "2026-12-10T12:00:00+08:00",
      actor_id: 3,
      actor_name: "zhang",
      actor_role: "super_admin",
      module: "user",
      action: "user.role_change",
      severity: "critical",
      target_type: "user",
      target_id: 12,
      target_name: "lisi",
      result: "failure",
      error_code: 10003,
      ip: "10.0.0.8",
      request_id: "req-1",
    });
    expect(item.actor_name).toBe("zhang");
    expect(item.result).toBe("failure");
    expect(item.severity).toBe("critical");
    expect(item.target_id).toBe(12);
  });

  it("缺字段时按安全默认值兜底", () => {
    const item = mapAuditLogItem({});
    expect(item.id).toBe(0);
    expect(item.result).toBe("success");
    expect(item.severity).toBe("info");
    expect(item.error_code).toBe(0);
  });
});

describe("mapAuditLogDetail", () => {
  it("解析 detail 与 before/after", () => {
    const detail = mapAuditLogDetail({
      id: 1,
      action: "user.role_change",
      detail: { reason: "promotion" },
      before: { role: "user" },
      after: { role: "admin" },
      user_agent: "ua",
      error_msg: "",
    });
    expect(detail.detail.reason).toBe("promotion");
    expect(detail.before?.role).toBe("user");
    expect(detail.after?.role).toBe("admin");
    expect(detail.user_agent).toBe("ua");
  });

  it("旧记录的 null 变更保持 null", () => {
    const detail = mapAuditLogDetail({ id: 1, before: null, after: null });
    expect(detail.before).toBeNull();
    expect(detail.after).toBeNull();
  });
});

describe("mapAuditMeta", () => {
  it("保留模块与动作目录", () => {
    const meta = mapAuditMeta({
      modules: [{ key: "user", label: "用户管理" }],
      actions: [
        {
          action: "user.role_change",
          module: "user",
          label: "修改角色",
          severity: "critical",
          target_type: "user",
        },
      ],
    });
    expect(meta.modules[0]?.label).toBe("用户管理");
    expect(meta.actions[0]?.label).toBe("修改角色");
    expect(meta.actions[0]?.severity).toBe("critical");
  });
});

describe("buildAuditQuery", () => {
  it("保留筛选并带分页", () => {
    const params = buildAuditQuery(query);
    expect(params.from).toBe(query.from);
    expect(params.actor).toBe("zhang");
    expect(params.actor_id).toBe(3);
    expect(params.target_id).toBe(12);
    expect(params.page).toBe(2);
    expect(params.size).toBe(20);
  });

  it("空筛选不发送", () => {
    const params = buildAuditQuery({
      ...query,
      actor: "",
      actor_id: 0,
      module: "",
      action: "",
      target_type: "",
      target_id: 0,
      result: "",
      severity: "",
      q: "",
    });
    expect(params.actor).toBeUndefined();
    expect(params.actor_id).toBeUndefined();
    expect(params.target_id).toBeUndefined();
    expect(params.result).toBeUndefined();
  });
});

describe("mapAuditEntry", () => {
  it("用户详情兼容新字段并回退旧目标字段", () => {
    const entry = mapAuditEntry({
      id: 1,
      actor_name: "zhang",
      action: "user.role_change",
      target_user_id: 12,
      target_username: "lisi",
      result: "failure",
      error_code: 10003,
      severity: "critical",
      module: "user",
      request_id: "req-1",
    });
    expect(entry.target_id).toBe(12);
    expect(entry.target_name).toBe("lisi");
    expect(entry.result).toBe("failure");
    expect(entry.severity).toBe("critical");
  });
});

describe("auditRangeBounds / withFreshWindow", () => {
  const now = Date.parse("2026-12-11T00:00:00Z");

  it("按当前时间计算预设起止", () => {
    expect(auditRangeBounds("7d", now)).toEqual({
      from: "2026-12-04T00:00:00.000Z",
      to: "2026-12-11T00:00:00.000Z",
    });
    expect(auditRangeBounds("90d", now).from).toBe("2026-09-12T00:00:00.000Z");
  });

  it("刷新时只重算时间窗，保留其它筛选与分页", () => {
    const refreshed = withFreshWindow(query, "24h", now);
    expect(refreshed.from).toBe("2026-12-10T00:00:00.000Z");
    expect(refreshed.to).toBe("2026-12-11T00:00:00.000Z");
    expect(refreshed.actor).toBe("zhang");
    expect(refreshed.module).toBe("user");
    expect(refreshed.page).toBe(2);
  });
});

describe("downloadAuditCsv", () => {
  it("用 CSV MIME 构造 Blob 并触发下载", async () => {
    const globals = globalThis as typeof globalThis & { document?: Document };
    const originalDocument = globals.document;
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;

    let capturedBlob: Blob | null = null;
    let clicked = false;
    let revoked = "";
    const anchor = {
      href: "",
      download: "",
      click: () => {
        clicked = true;
      },
      remove: () => {},
    };
    URL.createObjectURL = (value: Blob | MediaSource) => {
      capturedBlob = value as Blob;
      return "blob:audit";
    };
    URL.revokeObjectURL = (url: string) => {
      revoked = url;
    };
    globals.document = {
      createElement: () => anchor,
      body: { appendChild: () => {} },
    } as unknown as Document;

    try {
      downloadAuditCsv({ filename: "audit.csv", rows: 1, content: "﻿a,b\n1,2\n" });
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect((capturedBlob as Blob | null)?.type).toBe("text/csv;charset=utf-8");
      expect(anchor.download).toBe("audit.csv");
      expect(anchor.href).toBe("blob:audit");
      expect(clicked).toBe(true);
      expect(revoked).toBe("blob:audit");
    } finally {
      globals.document = originalDocument;
      URL.createObjectURL = originalCreateObjectURL;
      URL.revokeObjectURL = originalRevokeObjectURL;
    }
  });
});
