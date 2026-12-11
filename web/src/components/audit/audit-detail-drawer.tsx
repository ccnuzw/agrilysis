import { useEffect, useRef, type ReactNode } from "react";
import { Link } from "react-router";
import { CopyIcon, ExternalLinkIcon, XIcon } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { toast } from "sonner";

import type { AuditLogDetail } from "@/api/audit";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DURATION, EASE_OUT } from "@/lib/motion";

/** 详情加载状态。 */
export type AuditDetailState = "idle" | "loading" | "ok" | "error";

/** 审计详情抽屉的 props。 */
export interface AuditDetailDrawerProps {
  /** 当前事件 ID；null 表示关闭。 */
  eventID: number | null;
  /** 加载状态。 */
  state: AuditDetailState;
  /** 事件详情。 */
  detail: AuditLogDetail | null;
  /** 错误文案。 */
  error: string;
  /** 动作中文名。 */
  actionLabel: (action: string) => string;
  /** 模块中文名。 */
  moduleLabel: (module: string) => string;
  /** 关闭抽屉。 */
  onClose: () => void;
  /** 重试加载。 */
  onRetry: () => void;
}

/** 严重级中文名。 */
function severityLabel(severity: string): string {
  if (severity === "critical") {
    return "高危";
  }
  if (severity === "warning") {
    return "敏感";
  }
  return "普通";
}

/** 严重级徽标样式。 */
function severityClass(severity: string): string {
  if (severity === "critical") {
    return "bg-destructive/10 text-destructive";
  }
  if (severity === "warning") {
    return "bg-status-warning/10 text-status-warning";
  }
  return "bg-muted text-muted-foreground";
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

/** 格式化本地时间。 */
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

/** 把 JSON 值渲染成一行可读文本。 */
function formatValue(key: string, value: unknown): string {
  if (key === "api_key") {
    return "已更新";
  }
  if (value === null || value === undefined) {
    return "—";
  }
  if (typeof value === "object") {
    return JSON.stringify(value);
  }
  return String(value);
}

/** 把 before/after 展开成字段级差异。 */
function diffRows(
  before: Record<string, unknown> | null,
  after: Record<string, unknown> | null,
): { key: string; oldText: string; newText: string; changed: boolean }[] {
  const oldValues = before ?? {};
  const newValues = after ?? {};
  const keys = Array.from(new Set([...Object.keys(oldValues), ...Object.keys(newValues)])).sort();
  return keys.map((key) => {
    const oldText = formatValue(key, oldValues[key]);
    const newText = formatValue(key, newValues[key]);
    return { key, oldText, newText, changed: oldText !== newText };
  });
}

/** 目标对象详情页。 */
function targetLink(targetType: string, targetID: number): string | null {
  if (!targetID) {
    return null;
  }
  if (targetType === "user") {
    return `/admin/users/${targetID}`;
  }
  if (targetType === "provider") {
    return `/admin/models/${targetID}`;
  }
  return null;
}

/** 一条基本信息。 */
function InfoRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[88px_minmax(0,1fr)] gap-2 text-[0.78rem]">
      <span className="text-muted-foreground">{label}</span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

/**
 * 审计详情抽屉：只读，展示操作者、来源、目标、结果与变更字段。
 *
 * 使用固定右侧面板 + 遮罩，不引入新的抽屉依赖；关闭后焦点回到触发元素由页面负责。
 */
export function AuditDetailDrawer({
  eventID,
  state,
  detail,
  error,
  actionLabel,
  moduleLabel,
  onClose,
  onRetry,
}: AuditDetailDrawerProps) {
  const open = eventID !== null;
  const closeRef = useRef<HTMLButtonElement | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) {
      return;
    }
    const handler = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onCloseRef.current();
      }
    };
    window.addEventListener("keydown", handler);
    closeRef.current?.focus();
    return () => window.removeEventListener("keydown", handler);
  }, [open]);

  const link = detail ? targetLink(detail.target_type, detail.target_id) : null;
  const rows = detail ? diffRows(detail.before, detail.after) : [];

  return (
    <AnimatePresence>
      {open && (
        <>
          <motion.button
            type="button"
            aria-label="关闭审计详情"
            tabIndex={-1}
            className="fixed inset-0 z-40 bg-black/30"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: DURATION.base, ease: EASE_OUT }}
            onClick={onClose}
          />
          <motion.aside
            aria-modal="true"
            aria-labelledby="audit-drawer-title"
            className="fixed inset-y-0 right-0 z-50 flex w-full max-w-[460px] flex-col border-l border-border bg-card shadow-2xl"
            initial={{ x: "100%" }}
            animate={{ x: 0 }}
            exit={{ x: "100%" }}
            transition={{ duration: DURATION.slow, ease: EASE_OUT }}
            role="dialog"
          >
            <div className="flex items-start gap-3 border-b border-border px-4 py-4">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 id="audit-drawer-title" className="text-[0.95rem] font-semibold">
                    {detail ? actionLabel(detail.action) : "审计详情"}
                  </h2>
                  {detail && <ResultBadge result={detail.result} />}
                  {detail && (
                    <span
                      className={`inline-flex items-center rounded-full px-2 py-0.5 text-[0.7rem] ${severityClass(detail.severity)}`}
                    >
                      {severityLabel(detail.severity)}
                    </span>
                  )}
                </div>
                {detail && (
                  <p className="mt-1 text-[0.72rem] text-muted-foreground">
                    {formatTime(detail.created_at)} · {moduleLabel(detail.module)}
                  </p>
                )}
              </div>
              <button
                ref={closeRef}
                type="button"
                aria-label="关闭审计详情"
                className="grid size-8 shrink-0 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                onClick={onClose}
              >
                <XIcon className="size-4" />
              </button>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              {(state === "loading" || state === "idle") && (
                <div className="flex flex-col gap-3" aria-busy="true">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-4 w-full" />
                  <Skeleton className="h-4 w-4/5" />
                  <Skeleton className="h-24 w-full" />
                </div>
              )}

              {state === "error" && (
                <div className="flex flex-col items-start gap-3" role="alert">
                  <p className="text-[0.8rem] text-destructive">{error || "加载审计详情失败"}</p>
                  <Button size="sm" variant="outline" onClick={onRetry}>
                    重试
                  </Button>
                </div>
              )}

              {state === "ok" && detail && (
                <div className="flex flex-col gap-5">
                  <section className="flex flex-col gap-2">
                    <h3 className="text-[0.72rem] font-medium text-muted-foreground">基本信息</h3>
                    <InfoRow label="事件 ID">
                      <span className="font-mono">#{detail.id}</span>
                    </InfoRow>
                    <InfoRow label="request_id">
                      {detail.request_id ? (
                        <span className="flex min-w-0 items-center gap-1">
                          <code className="truncate rounded bg-muted px-1.5 py-0.5 font-mono text-[0.72rem]">
                            {detail.request_id}
                          </code>
                          <button
                            type="button"
                            aria-label="复制 request_id"
                            className="grid size-6 shrink-0 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                            onClick={() => {
                              navigator.clipboard.writeText(detail.request_id).then(
                                () => toast.success("已复制 request_id"),
                                () => toast.error("复制失败，请手动选择"),
                              );
                            }}
                          >
                            <CopyIcon className="size-3.5" />
                          </button>
                        </span>
                      ) : (
                        <span className="text-muted-foreground">旧记录无此字段</span>
                      )}
                    </InfoRow>
                    <InfoRow label="模块">
                      <span>
                        {moduleLabel(detail.module)}{" "}
                        <span className="font-mono text-[0.72rem] text-muted-foreground">
                          ({detail.module})
                        </span>
                      </span>
                    </InfoRow>
                    <InfoRow label="动作">
                      <span className="font-mono text-[0.72rem]">{detail.action}</span>
                    </InfoRow>
                  </section>

                  <section className="flex flex-col gap-2">
                    <h3 className="text-[0.72rem] font-medium text-muted-foreground">
                      操作者与来源
                    </h3>
                    <InfoRow label="操作者">
                      <span>
                        {detail.actor_name || "系统"}{" "}
                        <span className="text-muted-foreground">
                          ({detail.actor_role || "未识别"})
                        </span>
                      </span>
                    </InfoRow>
                    <InfoRow label="用户 ID">
                      <span className="font-mono">{detail.actor_id || "—"}</span>
                    </InfoRow>
                    <InfoRow label="来源 IP">
                      <span className="font-mono">{detail.ip || "—"}</span>
                    </InfoRow>
                    <InfoRow label="User-Agent">
                      <span className="break-words text-[0.72rem] text-muted-foreground">
                        {detail.user_agent || "旧记录无此字段"}
                      </span>
                    </InfoRow>
                  </section>

                  <section className="flex flex-col gap-2">
                    <h3 className="text-[0.72rem] font-medium text-muted-foreground">对象与结果</h3>
                    <InfoRow label="对象">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <span>{detail.target_name || "—"}</span>
                        <span className="font-mono text-[0.72rem] text-muted-foreground">
                          ({detail.target_type || "—"} #{detail.target_id || "—"})
                        </span>
                        {link && (
                          <Link
                            to={link}
                            className="inline-flex items-center gap-0.5 text-[0.72rem] text-info hover:underline"
                          >
                            查看
                            <ExternalLinkIcon className="size-3" />
                          </Link>
                        )}
                      </span>
                    </InfoRow>
                    <InfoRow label="结果">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <ResultBadge result={detail.result} />
                        {detail.result === "failure" && (
                          <span className="text-[0.72rem] text-muted-foreground">
                            业务码 {detail.error_code}
                          </span>
                        )}
                      </span>
                      {detail.error_msg && (
                        <p className="mt-1 text-[0.72rem] text-muted-foreground">
                          {detail.error_msg}
                        </p>
                      )}
                    </InfoRow>
                    <InfoRow label="严重级">
                      <span>{severityLabel(detail.severity)}</span>
                    </InfoRow>
                  </section>

                  <section className="flex flex-col gap-2">
                    <h3 className="text-[0.72rem] font-medium text-muted-foreground">变更前后</h3>
                    {rows.length === 0 ? (
                      <p className="text-[0.75rem] text-muted-foreground">该动作没有字段级变更。</p>
                    ) : (
                      <div className="overflow-x-auto rounded-lg border border-border">
                        <table className="w-full text-left text-[0.72rem]">
                          <thead className="bg-muted/60 text-muted-foreground">
                            <tr>
                              <th className="px-2 py-1.5 font-medium">字段</th>
                              <th className="px-2 py-1.5 font-medium">变更前</th>
                              <th className="px-2 py-1.5 font-medium">变更后</th>
                            </tr>
                          </thead>
                          <tbody>
                            {rows.map((row) => (
                              <tr key={row.key} className="border-t border-border">
                                <td className="px-2 py-1.5 font-mono text-muted-foreground">
                                  {row.key}
                                </td>
                                <td
                                  className={`px-2 py-1.5 ${row.changed ? "text-destructive line-through" : "text-muted-foreground"}`}
                                >
                                  {row.oldText}
                                </td>
                                <td
                                  className={`px-2 py-1.5 ${row.changed ? "text-status-success" : "text-muted-foreground"}`}
                                >
                                  {row.newText}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                  </section>

                  <section className="flex flex-col gap-2">
                    <h3 className="text-[0.72rem] font-medium text-muted-foreground">
                      附加信息（detail）
                    </h3>
                    <pre className="overflow-x-auto rounded-lg bg-muted/60 p-3 font-mono text-[0.7rem] leading-relaxed text-foreground">
                      {JSON.stringify(detail.detail, null, 2)}
                    </pre>
                  </section>

                  <p className="border-t border-border pt-3 text-[0.7rem] text-muted-foreground">
                    审计只读：不提供编辑或删除。旧记录缺失的字段统一显示为空，不做推断。
                  </p>
                </div>
              )}
            </div>
          </motion.aside>
        </>
      )}
    </AnimatePresence>
  );
}
