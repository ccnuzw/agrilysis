import { http, type Envelope } from "@/utils/requests";

/** 审计模块。 */
export type AuditModule = "auth" | "user" | "provider" | "settings" | "audit";

/** 审计严重级。 */
export type AuditSeverity = "info" | "warning" | "critical";

/** 审计结果。 */
export type AuditResult = "success" | "failure";

/** 审计目标类型。 */
export type AuditTargetType = "user" | "provider" | "model" | "setting" | "audit";

/** 一条审计列表项；列表不含 before/after/detail。 */
export interface AuditLogItem {
  /** 记录 ID。 */
  id: number;
  /** 发生时间。 */
  created_at: string;
  /** 操作者 ID。 */
  actor_id: number;
  /** 操作者名称快照。 */
  actor_name: string;
  /** 操作者角色快照。 */
  actor_role: string;
  /** 模块。 */
  module: string;
  /** 动作值。 */
  action: string;
  /** 严重级。 */
  severity: AuditSeverity;
  /** 目标类型。 */
  target_type: string;
  /** 目标 ID。 */
  target_id: number;
  /** 目标名称快照。 */
  target_name: string;
  /** 结果。 */
  result: AuditResult;
  /** 失败业务码。 */
  error_code: number;
  /** 来源 IP。 */
  ip: string;
  /** 请求 ID。 */
  request_id: string;
}

/** 审计详情；额外包含来源、错误文案与变更 JSON。 */
export interface AuditLogDetail extends AuditLogItem {
  /** 来源 UA。 */
  user_agent: string;
  /** 失败提示。 */
  error_msg: string;
  /** 额外信息。 */
  detail: Record<string, unknown>;
  /** 变更前字段；旧记录可能为空。 */
  before: Record<string, unknown> | null;
  /** 变更后字段；旧记录可能为空。 */
  after: Record<string, unknown> | null;
}

/** 一个动作的展示元数据。 */
export interface AuditActionMeta {
  /** 动作值。 */
  action: string;
  /** 所属模块。 */
  module: string;
  /** 中文名。 */
  label: string;
  /** 严重级。 */
  severity: AuditSeverity;
  /** 目标类型。 */
  target_type: string;
}

/** 一个模块的展示元数据。 */
export interface AuditModuleMeta {
  /** 模块值。 */
  key: string;
  /** 中文名。 */
  label: string;
}

/** 审计模块与动作目录。 */
export interface AuditMeta {
  /** 模块目录。 */
  modules: AuditModuleMeta[];
  /** 动作目录。 */
  actions: AuditActionMeta[];
}

/** 审计查询条件；时间用 RFC3339 字符串。 */
export interface AuditQuery {
  /** 开始时间。 */
  from: string;
  /** 结束时间。 */
  to: string;
  /** 操作者名称关键词。 */
  actor: string;
  /** 操作者 ID；0 表示不限。 */
  actor_id: number;
  /** 模块；空表示不限。 */
  module: string;
  /** 动作；空表示不限。 */
  action: string;
  /** 目标类型；空表示不限。 */
  target_type: string;
  /** 目标 ID；0 表示不限。 */
  target_id: number;
  /** 结果；空表示不限。 */
  result: string;
  /** 严重级；空表示不限。 */
  severity: string;
  /** 关键词。 */
  q: string;
  /** 页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 审计分页结果。 */
export interface AuditPage {
  /** 当前页。 */
  items: AuditLogItem[];
  /** 总条数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 预设时间范围；`custom` 由页面单独处理。 */
export type AuditPresetRange = "24h" | "7d" | "30d" | "90d";

/** 预设范围对应的毫秒跨度。 */
const PRESET_SPANS: Record<AuditPresetRange, number> = {
  "24h": 24 * 60 * 60 * 1000,
  "7d": 7 * 24 * 60 * 60 * 1000,
  "30d": 30 * 24 * 60 * 60 * 1000,
  "90d": 90 * 24 * 60 * 60 * 1000,
};

/**
 * 计算预设时间的起止。
 *
 * 每次查询都重新计算，刷新后才能包含页面打开之后新产生的事件。
 *
 * @param range 预设范围
 * @param now 当前时间戳
 * @returns RFC3339 起止
 */
export function auditRangeBounds(
  range: AuditPresetRange,
  now = Date.now(),
): { from: string; to: string } {
  return {
    from: new Date(now - PRESET_SPANS[range]).toISOString(),
    to: new Date(now).toISOString(),
  };
}

/**
 * 用当前时间重算预设窗口，保留其它筛选条件。
 *
 * 自定义范围由用户明确指定起止，不在这里改写。
 *
 * @param query 当前筛选
 * @param range 预设范围
 * @param now 当前时间戳
 * @returns 新的查询条件
 */
export function withFreshWindow(
  query: AuditQuery,
  range: AuditPresetRange,
  now = Date.now(),
): AuditQuery {
  return { ...query, ...auditRangeBounds(range, now) };
}

/** 导出结果；content 为含 BOM 的 CSV 文本。 */
export interface AuditExportResult {
  /** 建议文件名。 */
  filename: string;
  /** 导出行数。 */
  rows: number;
  /** CSV 内容。 */
  content: string;
}

/** 把未知值收窄成对象；数组与 null 返回空对象。 */
function asRecord(value: unknown): Record<string, unknown> {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  return {};
}

/** 把未知值收窄成对象或 null。 */
function asRecordOrNull(value: unknown): Record<string, unknown> | null {
  if (value && typeof value === "object" && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  return null;
}

/** 把后端审计列表项转成前端结构。 */
export function mapAuditLogItem(raw: unknown): AuditLogItem {
  const source = (raw ?? {}) as Partial<AuditLogItem>;
  const severity: AuditSeverity =
    source.severity === "warning" || source.severity === "critical" ? source.severity : "info";
  return {
    id: source.id ?? 0,
    created_at: source.created_at ?? "",
    actor_id: source.actor_id ?? 0,
    actor_name: source.actor_name ?? "",
    actor_role: source.actor_role ?? "",
    module: source.module ?? "",
    action: source.action ?? "",
    severity,
    target_type: source.target_type ?? "",
    target_id: source.target_id ?? 0,
    target_name: source.target_name ?? "",
    result: source.result === "failure" ? "failure" : "success",
    error_code: source.error_code ?? 0,
    ip: source.ip ?? "",
    request_id: source.request_id ?? "",
  };
}

/** 把后端审计详情转成前端结构。 */
export function mapAuditLogDetail(raw: unknown): AuditLogDetail {
  const source = (raw ?? {}) as Partial<AuditLogDetail>;
  return {
    ...mapAuditLogItem(raw),
    user_agent: source.user_agent ?? "",
    error_msg: source.error_msg ?? "",
    detail: asRecord(source.detail),
    before: asRecordOrNull(source.before),
    after: asRecordOrNull(source.after),
  };
}

/** 把后端模块/动作目录转成前端结构。 */
export function mapAuditMeta(raw: unknown): AuditMeta {
  const source = (raw ?? {}) as Partial<AuditMeta>;
  const modules = Array.isArray(source.modules)
    ? source.modules.map((item) => ({ key: item?.key ?? "", label: item?.label ?? "" }))
    : [];
  const actions = Array.isArray(source.actions)
    ? source.actions.map((item) => ({
        action: item?.action ?? "",
        module: item?.module ?? "",
        label: item?.label ?? "",
        severity: (item?.severity === "warning" || item?.severity === "critical"
          ? item.severity
          : "info") as AuditSeverity,
        target_type: item?.target_type ?? "",
      }))
    : [];
  return { modules, actions };
}

/** 把查询条件转成 axios 参数；空值不发送。 */
export function buildAuditQuery(query: AuditQuery): Record<string, string | number> {
  const params: Record<string, string | number> = {
    page: query.page,
    size: query.size,
  };
  if (query.from) {
    params.from = query.from;
  }
  if (query.to) {
    params.to = query.to;
  }
  if (query.actor) {
    params.actor = query.actor;
  }
  if (query.actor_id) {
    params.actor_id = query.actor_id;
  }
  if (query.module) {
    params.module = query.module;
  }
  if (query.action) {
    params.action = query.action;
  }
  if (query.target_type) {
    params.target_type = query.target_type;
  }
  if (query.target_id) {
    params.target_id = query.target_id;
  }
  if (query.result) {
    params.result = query.result;
  }
  if (query.severity) {
    params.severity = query.severity;
  }
  if (query.q) {
    params.q = query.q;
  }
  return params;
}

/**
 * 分页查询全局审计。
 *
 * @param query 筛选与分页条件
 * @returns 当前页与总数
 */
export async function listAuditLogs(query: AuditQuery): Promise<AuditPage> {
  const response = await http.get<
    Envelope<{ items: unknown[]; total: number; page: number; size: number }>
  >("/admin/audit-logs", { params: buildAuditQuery(query) });
  const data = response.data.data;
  return {
    items: (data?.items ?? []).map(mapAuditLogItem),
    total: data?.total ?? 0,
    page: data?.page ?? query.page,
    size: data?.size ?? query.size,
  };
}

/**
 * 读取单条审计详情。
 *
 * @param id 记录 ID
 * @returns 完整事件
 */
export async function getAuditLog(id: number): Promise<AuditLogDetail> {
  const response = await http.get<Envelope<unknown>>(`/admin/audit-logs/${id}`);
  return mapAuditLogDetail(response.data.data);
}

/**
 * 读取审计模块与动作目录。
 *
 * @returns 模块与动作
 */
export async function getAuditMeta(): Promise<AuditMeta> {
  const response = await http.get<Envelope<unknown>>("/admin/audit-logs/meta");
  return mapAuditMeta(response.data.data);
}

/**
 * 按筛选导出 CSV。
 *
 * @param query 筛选条件
 * @returns 文件名、行数与 CSV 文本
 */
export async function exportAuditLogs(query: AuditQuery): Promise<AuditExportResult> {
  const response = await http.post<Envelope<{ filename: string; rows: number; content: string }>>(
    "/admin/audit-logs/export",
    {
      ...buildAuditQuery(query),
      format: "csv",
    },
  );
  const data = response.data.data;
  return {
    filename: data?.filename ?? "audit.csv",
    rows: data?.rows ?? 0,
    content: data?.content ?? "﻿",
  };
}

/**
 * 触发浏览器下载 CSV。
 *
 * @param result 导出结果
 */
export function downloadAuditCsv(result: AuditExportResult): void {
  const blob = new Blob([result.content], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = result.filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  // 部分浏览器异步读取 Blob，立即 revoke 可能中断下载；下一轮事件循环再释放。
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
