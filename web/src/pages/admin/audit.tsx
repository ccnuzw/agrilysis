import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import {
  ChevronRightIcon,
  DownloadIcon,
  RefreshCwIcon,
  SearchIcon,
  SlidersHorizontalIcon,
} from "lucide-react";
import { toast } from "sonner";

import {
  auditRangeBounds,
  downloadAuditCsv,
  exportAuditLogs,
  getAuditLog,
  getAuditMeta,
  listAuditLogs,
  withFreshWindow,
  type AuditLogDetail,
  type AuditLogItem,
  type AuditMeta,
  type AuditQuery,
} from "@/api/audit";
import { roleLabel } from "@/api/admin-users";
import { AuditDetailDrawer, type AuditDetailState } from "@/components/audit/audit-detail-drawer";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 导出超限的业务码，与后端 errcode.ErrAuditExportTooLarge 对应。 */
const EXPORT_TOO_LARGE_CODE = 10010;

/** 时间范围。 */
type RangeKey = "24h" | "7d" | "30d" | "90d" | "custom";

/** 页面筛选状态；range 只用于 UI，query 才是接口条件。 */
interface FilterState {
  /** 时间范围。 */
  range: RangeKey;
  /** 接口查询条件。 */
  query: AuditQuery;
}

/** 模块中文名兜底；meta 未加载或未知模块时使用。 */
const MODULE_LABELS: Record<string, string> = {
  auth: "登录与安全",
  user: "用户管理",
  provider: "模型管理",
  settings: "系统设置",
  audit: "操作审计",
};

/** 目标类型中文名。 */
const TARGET_LABELS: Record<string, string> = {
  user: "用户",
  provider: "模型供应商",
  model: "模型",
  setting: "系统设置",
  audit: "操作审计",
};

/** 严重级中文名。 */
const SEVERITY_LABELS: Record<string, string> = {
  info: "普通",
  warning: "敏感",
  critical: "高危",
};

/** 时间范围按钮。 */
const RANGES: { key: RangeKey; label: string }[] = [
  { key: "24h", label: "24 小时" },
  { key: "7d", label: "7 天" },
  { key: "30d", label: "30 天" },
  { key: "90d", label: "90 天" },
  { key: "custom", label: "自定义" },
];

/** 选择框的统一样式。 */
const SELECT_CLASS =
  "h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30";

/** 判断是否为合法时间范围。 */
function isRangeKey(value: string | null): value is RangeKey {
  return (
    value === "24h" || value === "7d" || value === "30d" || value === "90d" || value === "custom"
  );
}

/** 计算预设时间范围的起止；`custom` 由 URL 的 from/to 决定，这里只给它一个 7 天兜底。 */
function rangeBounds(range: RangeKey, now = Date.now()): { from: string; to: string } {
  return auditRangeBounds(range === "custom" ? "7d" : range, now);
}

/** 正整数解析；非法或空返回 0。 */
function positiveInt(value: string | null): number {
  if (!value) {
    return 0;
  }
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : 0;
}

/** 从 URL 读取筛选条件。 */
function readFilters(params: URLSearchParams): FilterState {
  const rawRange = params.get("range");
  const hasFromTo = params.has("from") || params.has("to");
  const range: RangeKey = isRangeKey(rawRange) ? rawRange : hasFromTo ? "custom" : "7d";
  // 预设范围每次渲染按当前时间推导，URL 里只保留 range；自定义范围才读显式起止。
  const bounds =
    range === "custom"
      ? { from: params.get("from") ?? "", to: params.get("to") ?? "" }
      : rangeBounds(range);
  const fallback = rangeBounds("7d");
  const page = Math.max(1, positiveInt(params.get("page")) || 1);
  return {
    range,
    query: {
      from: bounds.from || fallback.from,
      to: bounds.to || fallback.to,
      actor: params.get("actor") ?? "",
      actor_id: positiveInt(params.get("actor_id")),
      module: params.get("module") ?? "",
      action: params.get("action") ?? "",
      target_type: params.get("target_type") ?? "",
      target_id: positiveInt(params.get("target_id")),
      result: params.get("result") ?? "",
      severity: params.get("severity") ?? "",
      q: params.get("q") ?? "",
      page,
      size: 20,
    },
  };
}

/** 把筛选条件写回 URL；预设范围只写 range，起止由查询时实时计算。 */
function buildParams(filter: FilterState): URLSearchParams {
  const params = new URLSearchParams();
  params.set("range", filter.range);
  if (filter.range === "custom") {
    params.set("from", filter.query.from);
    params.set("to", filter.query.to);
  }
  if (filter.query.actor) {
    params.set("actor", filter.query.actor);
  }
  if (filter.query.actor_id) {
    params.set("actor_id", String(filter.query.actor_id));
  }
  if (filter.query.module) {
    params.set("module", filter.query.module);
  }
  if (filter.query.action) {
    params.set("action", filter.query.action);
  }
  if (filter.query.target_type) {
    params.set("target_type", filter.query.target_type);
  }
  if (filter.query.target_id) {
    params.set("target_id", String(filter.query.target_id));
  }
  if (filter.query.result) {
    params.set("result", filter.query.result);
  }
  if (filter.query.severity) {
    params.set("severity", filter.query.severity);
  }
  if (filter.query.q) {
    params.set("q", filter.query.q);
  }
  if (filter.query.page > 1) {
    params.set("page", String(filter.query.page));
  }
  return params;
}

/** 本地日期输入值。 */
function toDateInput(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}

/** 本地日期开始时。 */
function startOfDay(value: string): string {
  return new Date(`${value}T00:00:00`).toISOString();
}

/** 本地日期结束时；含毫秒，避免漏掉当天最后一秒内的记录。 */
function endOfDay(value: string): string {
  return new Date(`${value}T23:59:59.999`).toISOString();
}

/** 本地时间。 */
function formatTime(value: string): string {
  const date = new Date(value);
  if (!value || Number.isNaN(date.getTime())) {
    return "—";
  }
  return date.toLocaleString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

/** 结果徽标。 */
function ResultBadge({ result }: { result: string }) {
  const failed = result === "failure";
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[0.7rem] ${
        failed ? "bg-destructive/10 text-destructive" : "bg-status-success/10 text-status-success"
      }`}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {failed ? "失败" : "成功"}
    </span>
  );
}

/** 严重级圆点。 */
function SeverityDot({ severity }: { severity: string }) {
  const style =
    severity === "critical"
      ? "bg-destructive"
      : severity === "warning"
        ? "bg-status-warning"
        : "bg-muted-foreground";
  return (
    <span
      aria-label={`严重级：${SEVERITY_LABELS[severity] ?? severity}`}
      title={`严重级：${SEVERITY_LABELS[severity] ?? severity}`}
      className={`mt-1.5 size-1.5 shrink-0 rounded-full ${style}`}
    />
  );
}

/**
 * 全局操作审计页：筛选、分页、详情抽屉与 CSV 导出。
 *
 * 筛选状态以 URL 为准，打开详情写 `event` 参数，返回/刷新可复现同一视图。
 */
export function AdminAuditPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const filterKey = useMemo(() => {
    const params = new URLSearchParams(searchParams);
    params.delete("event");
    return params.toString();
  }, [searchParams]);
  const filter = useMemo(() => readFilters(new URLSearchParams(filterKey)), [filterKey]);
  const query = filter.query;
  const eventID = useMemo(() => positiveInt(searchParams.get("event")) || null, [searchParams]);

  const [meta, setMeta] = useState<AuditMeta | null>(null);
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<AuditLogItem[]>([]);
  const [total, setTotal] = useState(0);
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const [actorDraft, setActorDraft] = useState(query.actor);
  const [qDraft, setQDraft] = useState(query.q);
  const [targetDraft, setTargetDraft] = useState(query.target_id ? String(query.target_id) : "");
  const [detail, setDetail] = useState<AuditLogDetail | null>(null);
  const [detailState, setDetailState] = useState<AuditDetailState>("idle");
  const [detailError, setDetailError] = useState("");
  const [exportOpen, setExportOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");

  const loadSeq = useRef(0);
  const detailSeq = useRef(0);
  /** 打开详情前聚焦的元素；关闭抽屉后把焦点还回去。 */
  const triggerRef = useRef<HTMLElement | null>(null);
  /**
   * setSearchParams 会随 URL 变化换新引用；放进 load 的依赖里会让「打开详情」也触发整页重查。
   * 用 ref 固定住，保证只有筛选条件变化才重新请求。
   */
  const setParamsRef = useRef(setSearchParams);
  setParamsRef.current = setSearchParams;

  const actionMap = useMemo(
    () => new Map((meta?.actions ?? []).map((item) => [item.action, item])),
    [meta],
  );
  const actionLabel = useCallback(
    (action: string) => actionMap.get(action)?.label ?? action,
    [actionMap],
  );
  const moduleLabel = useCallback(
    (module: string) =>
      meta?.modules.find((item) => item.key === module)?.label ?? MODULE_LABELS[module] ?? module,
    [meta],
  );
  const actionOptions = useMemo(
    () => (meta?.actions ?? []).filter((item) => !query.module || item.module === query.module),
    [meta, query.module],
  );

  useEffect(() => {
    setActorDraft(query.actor);
    setQDraft(query.q);
    setTargetDraft(query.target_id ? String(query.target_id) : "");
  }, [query.actor, query.q, query.target_id]);

  useEffect(() => {
    getAuditMeta()
      .then(setMeta)
      .catch(() => {
        /* 请求层已提示；页面回退到原始动作值。 */
      });
  }, []);

  const load = useCallback(async () => {
    const seq = ++loadSeq.current;
    setState("loading");
    try {
      // 预设范围在每次查询时重算结束时间，刷新后能看到页面打开之后的新事件。
      const effective = filter.range === "custom" ? query : withFreshWindow(query, filter.range);
      const page = await listAuditLogs(effective);
      if (seq !== loadSeq.current) {
        return;
      }
      setItems(page.items);
      setTotal(page.total);
      setUpdatedAt(new Date());
      setState("ok");
      const totalPages = Math.max(1, Math.ceil(page.total / page.size));
      if (effective.page > totalPages) {
        const next = { ...filter, query: { ...effective, page: totalPages } };
        setParamsRef.current(buildParams(next));
      }
    } catch (error) {
      if (seq !== loadSeq.current) {
        return;
      }
      setMessage(error instanceof ApiError ? error.message : "加载审计记录失败");
      setState("error");
    }
  }, [query, filter]);

  useEffect(() => {
    load();
  }, [load]);

  const loadDetail = useCallback(async (id: number) => {
    const seq = ++detailSeq.current;
    setDetail(null);
    setDetailState("loading");
    setDetailError("");
    try {
      const event = await getAuditLog(id);
      if (seq !== detailSeq.current) {
        return;
      }
      setDetail(event);
      setDetailState("ok");
    } catch (error) {
      if (seq !== detailSeq.current) {
        return;
      }
      setDetail(null);
      setDetailError(error instanceof ApiError ? error.message : "加载审计详情失败");
      setDetailState("error");
    }
  }, []);

  useEffect(() => {
    if (!eventID) {
      setDetail(null);
      setDetailState("idle");
      setDetailError("");
      return;
    }
    loadDetail(eventID);
  }, [eventID, loadDetail]);

  const apply = useCallback(
    (next: FilterState) => {
      setSearchParams(buildParams(next));
    },
    [setSearchParams],
  );

  const update = useCallback(
    (patch: Partial<AuditQuery>) => {
      apply({ range: filter.range, query: { ...query, ...patch, page: 1 } });
    },
    [apply, filter.range, query],
  );

  const setPreset = useCallback(
    (range: RangeKey) => {
      // 起止由 readFilters 在下一轮按当前时间推导；URL 只记录预设。
      apply({ range, query: { ...query, page: 1 } });
    },
    [apply, query],
  );

  const submitSearch = useCallback(() => {
    update({ actor: actorDraft.trim(), q: qDraft.trim() });
  }, [actorDraft, qDraft, update]);

  const setPage = useCallback(
    (page: number) => {
      apply({ range: filter.range, query: { ...query, page: Math.max(1, page) } });
    },
    [apply, filter.range, query],
  );

  const openDetail = useCallback(
    (id: number, trigger?: HTMLElement | null) => {
      triggerRef.current = trigger ?? null;
      const next = new URLSearchParams(searchParams);
      next.set("event", String(id));
      setSearchParams(next);
    },
    [searchParams, setSearchParams],
  );

  const closeDetail = useCallback(() => {
    const next = new URLSearchParams(searchParams);
    next.delete("event");
    setSearchParams(next, { replace: true });
    triggerRef.current?.focus();
    triggerRef.current = null;
  }, [searchParams, setSearchParams]);

  const submitExport = useCallback(async () => {
    setExporting(true);
    setExportError("");
    try {
      // 导出同样按当前时间重算预设窗口，避免导出页面打开时的旧区间。
      const effective = filter.range === "custom" ? query : withFreshWindow(query, filter.range);
      const result = await exportAuditLogs(effective);
      downloadAuditCsv(result);
      toast.success(`已导出 ${result.rows} 条审计记录`);
      setExportOpen(false);
    } catch (error) {
      if (error instanceof ApiError && error.code === EXPORT_TOO_LARGE_CODE) {
        // 超限时后端没有内容可下载；明确提示下一步是缩小范围，而不是只说「导出失败」。
        setExportError("导出结果超过 5000 条，请缩小时间范围或按模块分批导出。");
      } else {
        setExportError(error instanceof ApiError ? error.message : "导出失败，请稍后再试");
      }
    } finally {
      setExporting(false);
    }
  }, [query, filter.range]);

  const totalPages = Math.max(1, Math.ceil(total / query.size));
  const updatedLabel = updatedAt ? updatedAt.toLocaleTimeString("zh-CN", { hour12: false }) : "—";
  const canExport = state === "ok" && total > 0 && !exporting;

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-4">
      <Card>
        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
          <div>
            <CardTitle className="text-[0.95rem]">操作审计</CardTitle>
            <p className="mt-1 text-[0.75rem] text-muted-foreground">
              谁在什么时候，对什么对象做了什么；只读浏览不记录 · 更新于 {updatedLabel}
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={state === "loading"}
              onClick={() => load()}
            >
              <RefreshCwIcon />
              刷新
            </Button>
            <Button
              size="sm"
              disabled={!canExport}
              title={
                state !== "ok"
                  ? "数据加载完成后可导出"
                  : total === 0
                    ? "当前筛选没有可导出的记录"
                    : "导出当前筛选，最多 5000 条"
              }
              onClick={() => {
                setExportError("");
                setExportOpen(true);
              }}
            >
              <DownloadIcon />
              导出 CSV
            </Button>
          </div>
        </CardHeader>

        <CardContent className="flex flex-col gap-3">
          <div className="flex flex-wrap items-end gap-2">
            <div className="flex flex-col gap-1">
              <span className="text-[0.72rem] text-muted-foreground">时间</span>
              <div className="flex flex-wrap gap-1 rounded-lg bg-muted p-0.5">
                {RANGES.map((item) => (
                  <button
                    key={item.key}
                    type="button"
                    aria-pressed={filter.range === item.key}
                    className={`h-7 rounded-md px-2 text-[0.72rem] transition-colors ${
                      filter.range === item.key
                        ? "bg-card text-foreground shadow-sm"
                        : "text-muted-foreground hover:text-foreground"
                    }`}
                    onClick={() => setPreset(item.key)}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            </div>

            {filter.range === "custom" && (
              <div className="flex flex-wrap items-end gap-2">
                <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                  开始
                  <input
                    type="date"
                    className={SELECT_CLASS}
                    value={toDateInput(query.from)}
                    onChange={(event) => {
                      if (event.target.value) {
                        update({ from: startOfDay(event.target.value) });
                      }
                    }}
                  />
                </label>
                <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                  结束
                  <input
                    type="date"
                    className={SELECT_CLASS}
                    value={toDateInput(query.to)}
                    onChange={(event) => {
                      if (event.target.value) {
                        update({ to: endOfDay(event.target.value) });
                      }
                    }}
                  />
                </label>
              </div>
            )}

            <label className="flex min-w-[8rem] flex-1 flex-col gap-1 text-[0.72rem] text-muted-foreground">
              操作者
              <Input
                value={actorDraft}
                onChange={(event) => setActorDraft(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter") {
                    submitSearch();
                  }
                }}
                placeholder="用户名"
                maxLength={64}
                className="h-8"
              />
            </label>

            <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
              模块
              <select
                className={SELECT_CLASS}
                value={query.module}
                onChange={(event) => update({ module: event.target.value, action: "" })}
              >
                <option value="">全部模块</option>
                {(
                  meta?.modules ??
                  Object.entries(MODULE_LABELS).map(([key, label]) => ({ key, label }))
                ).map((item) => (
                  <option key={item.key} value={item.key}>
                    {item.label}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
              动作
              <select
                className={SELECT_CLASS}
                value={query.action}
                onChange={(event) => update({ action: event.target.value })}
              >
                <option value="">全部动作</option>
                {actionOptions.map((item) => (
                  <option key={item.action} value={item.action}>
                    {item.label}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
              结果
              <select
                className={SELECT_CLASS}
                value={query.result}
                onChange={(event) => update({ result: event.target.value })}
              >
                <option value="">全部结果</option>
                <option value="success">成功</option>
                <option value="failure">失败</option>
              </select>
            </label>

            <label className="flex min-w-[10rem] flex-[1.4] flex-col gap-1 text-[0.72rem] text-muted-foreground">
              关键词
              <Input
                value={qDraft}
                onChange={(event) => setQDraft(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter") {
                    submitSearch();
                  }
                }}
                placeholder="对象名称、request_id 或 IP"
                maxLength={64}
                className="h-8"
              />
            </label>

            <div className="flex gap-1.5">
              <Button size="sm" onClick={submitSearch}>
                <SearchIcon />
                查询
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() => setSearchParams(new URLSearchParams())}
              >
                重置
              </Button>
            </div>
          </div>

          <details className="rounded-lg border border-border bg-muted/30 px-3 py-2">
            <summary className="flex cursor-pointer items-center gap-1.5 text-[0.75rem] text-muted-foreground">
              <SlidersHorizontalIcon className="size-3.5" />
              更多筛选
            </summary>
            <div className="mt-2 flex flex-wrap items-end gap-2">
              <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                严重级
                <select
                  className={SELECT_CLASS}
                  value={query.severity}
                  onChange={(event) => update({ severity: event.target.value })}
                >
                  <option value="">全部严重级</option>
                  <option value="info">普通</option>
                  <option value="warning">敏感</option>
                  <option value="critical">高危</option>
                </select>
              </label>
              <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                目标类型
                <select
                  className={SELECT_CLASS}
                  value={query.target_type}
                  onChange={(event) => update({ target_type: event.target.value })}
                >
                  <option value="">全部目标</option>
                  {Object.entries(TARGET_LABELS).map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="flex flex-col gap-1 text-[0.72rem] text-muted-foreground">
                目标 ID
                <Input
                  value={targetDraft}
                  onChange={(event) => setTargetDraft(event.target.value)}
                  onBlur={() => update({ target_id: positiveInt(targetDraft) })}
                  onKeyDown={(event) => {
                    if (event.key === "Enter") {
                      update({ target_id: positiveInt(targetDraft) });
                    }
                  }}
                  placeholder="例如 12"
                  inputMode="numeric"
                  className="h-8 w-28"
                />
              </label>
            </div>
          </details>

          {state === "error" && (
            <div
              className="flex flex-col items-start gap-2 rounded-lg bg-destructive/5 px-3 py-2"
              role="alert"
            >
              <p className="text-[0.8rem] text-destructive">{message || "加载审计记录失败"}</p>
              <Button size="xs" variant="outline" onClick={() => load()}>
                重试
              </Button>
            </div>
          )}

          <div className="overflow-x-auto rounded-lg border border-border">
            <table
              className="w-full min-w-[840px] text-left text-[0.78rem]"
              aria-label="操作审计事件"
            >
              <thead className="bg-muted/60 text-[0.72rem] text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 font-medium">时间</th>
                  <th className="px-3 py-2 font-medium">操作者</th>
                  <th className="px-3 py-2 font-medium">动作 / 对象</th>
                  <th className="px-3 py-2 font-medium">结果</th>
                  <th className="px-3 py-2 font-medium">来源</th>
                  <th className="px-3 py-2 font-medium" />
                </tr>
              </thead>
              <tbody>
                {state === "loading" &&
                  Array.from({ length: 6 }, (_, index) => (
                    <tr key={`skeleton-${index}`} className="border-t border-border">
                      {Array.from({ length: 6 }, (_, cell) => (
                        <td key={cell} className="px-3 py-3">
                          <Skeleton className="h-3 w-full" />
                        </td>
                      ))}
                    </tr>
                  ))}

                {state === "ok" && items.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-3 py-10 text-center text-muted-foreground">
                      <p className="text-[0.85rem] text-foreground">没有符合条件的操作</p>
                      <p className="mt-1">放宽时间范围或清除筛选后再试。</p>
                      <Button
                        size="xs"
                        variant="outline"
                        className="mt-3"
                        onClick={() => setSearchParams(new URLSearchParams())}
                      >
                        清除筛选
                      </Button>
                    </td>
                  </tr>
                )}

                {state === "ok" &&
                  items.map((item) => (
                    <tr
                      key={item.id}
                      className="cursor-pointer border-t border-border transition-colors hover:bg-accent/50 focus-visible:bg-accent/50 focus-visible:outline-none"
                      tabIndex={0}
                      onClick={(event) => openDetail(item.id, event.currentTarget)}
                      onKeyDown={(event) => {
                        if (event.key === "Enter" || event.key === " ") {
                          event.preventDefault();
                          openDetail(item.id, event.currentTarget);
                        }
                      }}
                    >
                      <td
                        className="whitespace-nowrap px-3 py-3 text-muted-foreground tabular-nums"
                        title={item.created_at}
                      >
                        {formatTime(item.created_at)}
                      </td>
                      <td className="px-3 py-3">
                        <span className="flex min-w-0 items-center gap-2">
                          <span
                            aria-hidden
                            className="grid size-6 shrink-0 place-items-center rounded-full bg-primary text-[0.62rem] font-semibold text-primary-foreground"
                          >
                            {(item.actor_name || "?").slice(0, 1).toUpperCase()}
                          </span>
                          <span className="min-w-0">
                            <span className="block truncate font-medium">
                              {item.actor_name || "系统"}
                            </span>
                            <span className="block text-[0.7rem] text-muted-foreground">
                              {item.actor_role ? roleLabel(item.actor_role) : "未识别"}
                            </span>
                          </span>
                        </span>
                      </td>
                      <td className="px-3 py-3">
                        <span className="flex min-w-0 items-start gap-2">
                          <SeverityDot severity={item.severity} />
                          <span className="min-w-0">
                            <span className="block font-medium">{actionLabel(item.action)}</span>
                            <span className="block truncate text-[0.72rem] text-muted-foreground">
                              {item.target_name || "—"}
                            </span>
                          </span>
                        </span>
                      </td>
                      <td className="px-3 py-3">
                        <ResultBadge result={item.result} />
                        {item.result === "failure" && (
                          <span className="mt-1 block text-[0.7rem] text-muted-foreground">
                            业务码 {item.error_code}
                          </span>
                        )}
                      </td>
                      <td className="whitespace-nowrap px-3 py-3 font-mono text-[0.72rem] text-muted-foreground">
                        {item.ip || "—"}
                      </td>
                      <td className="px-3 py-3 text-muted-foreground">
                        <ChevronRightIcon className="size-4" />
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 text-[0.75rem] text-muted-foreground">
            <span>
              {state === "loading"
                ? "加载中…"
                : `共 ${total} 条 · 第 ${query.page} / ${totalPages} 页`}
            </span>
            <div className="flex items-center gap-2">
              <Button
                size="xs"
                variant="outline"
                disabled={state === "loading" || query.page <= 1}
                onClick={() => setPage(query.page - 1)}
              >
                上一页
              </Button>
              <Button
                size="xs"
                variant="outline"
                disabled={state === "loading" || query.page >= totalPages}
                onClick={() => setPage(query.page + 1)}
              >
                下一页
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      <AuditDetailDrawer
        eventID={eventID}
        state={detailState}
        detail={detail}
        error={detailError}
        actionLabel={actionLabel}
        moduleLabel={moduleLabel}
        onClose={closeDetail}
        onRetry={() => {
          if (eventID) {
            loadDetail(eventID);
          }
        }}
      />

      <Dialog open={exportOpen} onOpenChange={setExportOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>导出当前筛选</DialogTitle>
            <DialogDescription>
              将当前筛选结果导出为 CSV。最多 5000 条；导出成功会写一条 audit.export 审计。
            </DialogDescription>
          </DialogHeader>
          {exportError && <p className="text-[0.8rem] text-destructive">{exportError}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setExportOpen(false)}>
              取消
            </Button>
            <Button disabled={exporting} onClick={submitExport}>
              {exporting ? "导出中…" : "确认导出"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
