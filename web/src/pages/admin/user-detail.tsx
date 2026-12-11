import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import {
  ArrowLeftIcon,
  KeyRoundIcon,
  LogOutIcon,
  ShieldIcon,
  TriangleAlertIcon,
} from "lucide-react";
import { toast } from "sonner";

import {
  approveUser,
  forceUserLogout,
  getUser,
  listUserAudit,
  rejectUser,
  resetUserPassword,
  roleLabel,
  ROLE_ADMIN,
  ROLE_SUPER_ADMIN,
  ROLE_USER,
  statusLabel,
  updateUserRole,
  updateUserStatus,
  type AdminUser,
  type UserAuditEntry,
} from "@/api/admin-users";
import { getAuditMeta, type AuditMeta } from "@/api/audit";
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
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/** 加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 审计动作的中文名。 */
const ACTION_LABEL: Record<string, string> = {
  "user.register": "自助注册",
  "user.create": "管理员建号",
  "user.approve": "审核通过",
  "user.reject": "审核拒绝",
  "user.role_change": "修改角色",
  "user.status_change": "修改状态",
  "user.password_reset": "重置密码",
  "user.force_logout": "强制下线",
  "user.password_change": "用户修改密码",
  "settings.registration_change": "修改注册策略",
};

/** 角色能力说明。 */
const ROLE_POWERS: Record<string, string> = {
  super_admin:
    "可以管理所有用户、修改角色与注册策略；不能修改自己的角色或状态，系统始终保留至少一个正常超管。",
  admin: "可以查看所有用户、审核注册、停用/启用与重置普通用户；不能操作系统管理员或超级管理员。",
  user: "只能管理自己的昵称、邮箱、密码与模型偏好，看不到管理端入口。",
};

/** 把 ISO 时间转成本地短格式。 */
function formatTime(value?: string): string {
  if (!value) {
    return "从未";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  return date.toLocaleString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** 把审计 detail 压成一行可读摘要。 */
function detailText(detail: Record<string, unknown>): string {
  const parts: string[] = [];
  if (detail.from !== undefined || detail.to !== undefined) {
    parts.push(`${String(detail.from ?? "—")} → ${String(detail.to ?? "—")}`);
  }
  if (detail.role) {
    parts.push(`角色 ${String(detail.role)}`);
  }
  if (detail.from_status !== undefined || detail.to_status !== undefined) {
    parts.push(`状态 ${String(detail.from_status ?? "—")} → ${String(detail.to_status ?? "—")}`);
  }
  if (detail.must_change_password === true) {
    parts.push("需改密");
  }
  if (detail.token_version) {
    parts.push(`令牌 ${String(detail.token_version)}`);
  }
  if (parts.length > 0) {
    return parts.join(" · ");
  }
  return Object.keys(detail).length > 0 ? JSON.stringify(detail) : "无变更摘要";
}

/** 状态徽标。 */
function StatusBadge({ status }: { status: number }) {
  const style =
    status === 1
      ? "bg-status-success/10 text-status-success"
      : status === 2
        ? "bg-status-warning/10 text-status-warning"
        : "bg-destructive/10 text-destructive";
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[0.7rem] ${style}`}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {statusLabel(status)}
    </span>
  );
}

/** 角色徽标。 */
function RoleBadge({ role }: { role: string }) {
  const style =
    role === ROLE_SUPER_ADMIN
      ? "bg-status-warning/10 text-status-warning"
      : role === ROLE_ADMIN
        ? "bg-info/10 text-info"
        : "bg-muted text-muted-foreground";
  return (
    <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-[0.7rem] ${style}`}>
      {roleLabel(role)}
    </span>
  );
}

/** 审计结果徽标。 */
function AuditResultBadge({ result }: { result: "success" | "failure" }) {
  const failed = result === "failure";
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[0.65rem] ${
        failed ? "bg-destructive/10 text-destructive" : "bg-status-success/10 text-status-success"
      }`}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {failed ? "失败" : "成功"}
    </span>
  );
}

/**
 * 用户详情页：独立路由 /admin/users/:id，容纳概览、安全操作与操作记录。
 *
 * 直接打开可加载；返回列表用浏览器返回，尽量保留筛选条件。
 */
export function AdminUserDetailPage() {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const targetID = Number(id);
  const currentUser = useAuthStore((state) => state.user);

  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [user, setUser] = useState<AdminUser | null>(null);
  const [audits, setAudits] = useState<UserAuditEntry[]>([]);
  const [auditTotal, setAuditTotal] = useState(0);
  const [auditMeta, setAuditMeta] = useState<AuditMeta | null>(null);
  const [busy, setBusy] = useState(false);
  const [roleOpen, setRoleOpen] = useState(false);
  const [roleValue, setRoleValue] = useState(ROLE_USER);
  const [statusOpen, setStatusOpen] = useState(false);
  const [resetOpen, setResetOpen] = useState(false);
  const [forceOpen, setForceOpen] = useState(false);
  const [tempPassword, setTempPassword] = useState("");

  const load = useCallback(() => {
    if (!Number.isFinite(targetID) || targetID <= 0) {
      setMessage("用户不存在");
      setState("error");
      return;
    }
    setState("loading");
    Promise.all([getUser(targetID), listUserAudit(targetID, 1, 20)])
      .then(([item, page]) => {
        setUser(item);
        setAudits(page.items);
        setAuditTotal(page.total);
        setState("ok");
      })
      .catch((error: unknown) => {
        setMessage(error instanceof ApiError ? error.message : "加载用户失败");
        setState("error");
      });
  }, [targetID]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    getAuditMeta()
      .then(setAuditMeta)
      .catch(() => {
        /* 请求层已提示；操作记录回退到本地标签。 */
      });
  }, []);

  const isSuper = currentUser?.role === ROLE_SUPER_ADMIN;
  const actionLabel = (action: string) =>
    auditMeta?.actions.find((item) => item.action === action)?.label ??
    ACTION_LABEL[action] ??
    action;
  const canManage =
    !!user &&
    !!currentUser &&
    (currentUser.role === ROLE_SUPER_ADMIN ||
      (currentUser.role === ROLE_ADMIN && user.role === ROLE_USER));
  const self = !!user && !!currentUser && user.id === currentUser.id;
  const disableReason = self ? "不能修改自己" : !canManage ? "管理员只能管理普通用户" : "";

  /** 执行一次变更并刷新。 */
  async function run(action: () => Promise<unknown>, success: string) {
    setBusy(true);
    try {
      await action();
      toast.success(success);
      setRoleOpen(false);
      setStatusOpen(false);
      setResetOpen(false);
      setForceOpen(false);
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "操作失败");
    } finally {
      setBusy(false);
    }
  }

  /** 加载更多审计。 */
  async function loadMoreAudit() {
    if (!user) {
      return;
    }
    const nextPage = Math.floor(audits.length / 20) + 1;
    try {
      const page = await listUserAudit(user.id, nextPage, 20);
      setAudits((prev) => [...prev, ...page.items]);
      setAuditTotal(page.total);
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "加载操作记录失败");
    }
  }

  /** 复制临时密码。 */
  async function copyPassword() {
    try {
      await navigator.clipboard.writeText(tempPassword);
      toast.success("已复制临时密码");
    } catch {
      toast.error("请手动选中复制");
    }
  }

  if (state === "loading") {
    return (
      <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-3" aria-busy="true">
        <Skeleton className="h-9 w-40" />
        <Skeleton className="h-32 w-full" />
        <div className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_360px]">
          <Skeleton className="h-64 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </div>
    );
  }

  if (state === "error" || !user) {
    return (
      <div className="mx-auto flex w-full max-w-[1600px] flex-col items-start gap-3" role="alert">
        <p className="text-[0.85rem] text-destructive">{message || "用户不存在"}</p>
        <Button size="sm" variant="outline" onClick={() => navigate("/admin/users")}>
          返回用户管理
        </Button>
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="outline" onClick={() => navigate(-1)}>
          <ArrowLeftIcon />
          返回用户管理
        </Button>
        <span className="text-[0.75rem] text-muted-foreground">
          用户管理 / <b>{user.username}</b>
        </span>
      </div>

      <Card>
        <CardContent className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 items-start gap-3">
            <span
              aria-hidden
              className="grid size-11 shrink-0 place-items-center rounded-full bg-primary text-[1rem] font-semibold text-primary-foreground"
            >
              {user.username.slice(0, 1).toUpperCase()}
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="truncate text-[1.05rem]">{user.username}</CardTitle>
                <RoleBadge role={user.role} />
                <StatusBadge status={user.status} />
              </div>
              <p className="mt-1 text-[0.75rem] text-muted-foreground">
                {user.nickname || "无昵称"} · 用户 ID {user.id} · 加入 {formatTime(user.created_at)}{" "}
                · 最后登录 {formatTime(user.last_login_at)}
              </p>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            {user.status === 2 && (
              <>
                <Button
                  size="sm"
                  disabled={busy}
                  onClick={() => run(() => approveUser(user.id), "已通过审核")}
                >
                  通过审核
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => run(() => rejectUser(user.id), "已拒绝")}
                >
                  拒绝
                </Button>
              </>
            )}
            <Button
              size="sm"
              variant="outline"
              disabled={busy || disableReason !== ""}
              title={disableReason || undefined}
              onClick={() => setForceOpen(true)}
            >
              <LogOutIcon />
              强制下线
            </Button>
          </div>
        </CardContent>
        {user.status === 2 && (
          <div className="mx-4 mb-4 flex items-start gap-2 rounded-lg bg-status-warning/10 px-3 py-2 text-[0.75rem] text-foreground">
            <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0 text-status-warning" />
            该账号在等待审核，通过前不能登录。通过后操作记录里会留下操作者与时间。
          </div>
        )}
        {self && (
          <div className="mx-4 mb-4 rounded-lg bg-muted px-3 py-2 text-[0.75rem] text-muted-foreground">
            这是你自己：角色与状态操作被禁用，请到账号设置修改自己的密码。
          </div>
        )}
        {!self && !canManage && (
          <div className="mx-4 mb-4 rounded-lg bg-muted px-3 py-2 text-[0.75rem] text-muted-foreground">
            你只能查看该账号；管理员不能操作系统管理员或超级管理员。
          </div>
        )}
      </Card>

      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">账号概览</CardTitle>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 gap-2 text-[0.8rem] sm:grid-cols-2">
                {[
                  ["用户名", user.username],
                  ["昵称", user.nickname || "无昵称"],
                  ["邮箱", user.email || "未填写"],
                  ["角色", roleLabel(user.role)],
                  ["状态", statusLabel(user.status)],
                  ["加入时间", formatTime(user.created_at)],
                  ["最后登录", formatTime(user.last_login_at)],
                  ["密码上次修改", formatTime(user.password_changed_at)],
                  ["需改密", user.must_change_password ? "是（首次登录）" : "否"],
                ].map(([label, value]) => (
                  <div
                    key={label}
                    className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2"
                  >
                    <dt className="text-muted-foreground">{label}</dt>
                    <dd className="min-w-0 truncate text-right">{value}</dd>
                  </div>
                ))}
              </dl>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="flex flex-row items-center justify-between gap-2">
              <CardTitle className="text-[0.9rem]">操作记录</CardTitle>
              {isSuper && (
                <Link
                  to={`/admin/audit?range=90d&target_type=user&target_id=${user.id}`}
                  className="text-[0.72rem] text-info hover:underline"
                >
                  查看全部操作
                </Link>
              )}
            </CardHeader>
            <CardContent>
              {audits.length === 0 ? (
                <p className="py-6 text-center text-[0.78rem] text-muted-foreground">
                  暂无操作记录。注册、审核、角色、状态、重置密码与强制下线都会出现在这里。
                </p>
              ) : (
                <div className="flex flex-col gap-3">
                  {audits.map((entry) => (
                    <div key={entry.id} className="flex gap-2 text-[0.78rem]">
                      <span
                        aria-hidden
                        className="mt-1.5 size-1.5 shrink-0 rounded-full bg-border"
                      />
                      <div className="min-w-0">
                        <p className="flex flex-wrap items-center gap-2">
                          <b>{actionLabel(entry.action)}</b>
                          <AuditResultBadge result={entry.result} />
                          <span className="text-muted-foreground">
                            {entry.actor_name || "系统"}
                          </span>
                        </p>
                        <p className="text-[0.72rem] text-muted-foreground">
                          {detailText(entry.detail)} · {formatTime(entry.created_at)}
                          {entry.ip ? ` · ${entry.ip}` : ""}
                        </p>
                        {entry.result === "failure" && (
                          <p className="text-[0.7rem] text-destructive">
                            业务码 {entry.error_code}
                            {entry.error_msg ? ` · ${entry.error_msg}` : ""}
                          </p>
                        )}
                      </div>
                    </div>
                  ))}
                  {audits.length < auditTotal && (
                    <Button
                      size="xs"
                      variant="outline"
                      className="self-start"
                      onClick={loadMoreAudit}
                    >
                      加载更多
                    </Button>
                  )}
                </div>
              )}
            </CardContent>
          </Card>
        </div>

        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">权限说明</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-[0.75rem] text-muted-foreground">
                {ROLE_POWERS[user.role] ?? ROLE_POWERS.user}
              </p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">账户操作</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={busy || !isSuper || !canManage || self}
                title={!isSuper ? "只有超级管理员能修改角色" : disableReason || undefined}
                onClick={() => {
                  setRoleValue(user.role);
                  setRoleOpen(true);
                }}
              >
                <ShieldIcon />
                修改角色
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || !canManage || self}
                title={disableReason || undefined}
                onClick={() => setResetOpen(true)}
              >
                <KeyRoundIcon />
                重置密码
              </Button>
              <p className="text-[0.7rem] text-muted-foreground">
                重置密码会生成一次性临时密码，并要求对方下次登录改密。
              </p>
              {disableReason && (
                <p className="text-[0.72rem] text-muted-foreground">
                  不可用原因：{disableReason}。
                </p>
              )}
            </CardContent>
          </Card>

          <Card className="border-destructive/30">
            <CardHeader>
              <CardTitle className="text-[0.9rem] text-destructive">危险区</CardTitle>
            </CardHeader>
            <CardContent>
              {user.status === 2 ? (
                <p className="text-[0.72rem] text-muted-foreground">
                  待审核账号请用上方的「通过 / 拒绝」处理；拒绝后账号保持停用。
                </p>
              ) : (
                <>
                  <p className="text-[0.72rem] text-muted-foreground">
                    {user.status === 1
                      ? "停用后旧令牌立即失效，对方需要重新登录；账号数据与操作记录保留。"
                      : "启用后账号可以重新登录。"}
                  </p>
                  <Button
                    size="sm"
                    variant={user.status === 1 ? "destructive" : "outline"}
                    className="mt-2"
                    disabled={busy || !canManage || self}
                    title={disableReason || undefined}
                    onClick={() => setStatusOpen(true)}
                  >
                    {user.status === 1 ? "停用账号" : "启用账号"}
                  </Button>
                </>
              )}
            </CardContent>
          </Card>
        </div>
      </div>

      <Dialog open={roleOpen} onOpenChange={setRoleOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>修改角色</DialogTitle>
            <DialogDescription>
              {user.username}：{roleLabel(user.role)} → 新角色。修改后旧令牌立即失效。
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label className="text-[0.78rem]">目标角色</Label>
            <select
              className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
              value={roleValue}
              onChange={(event) => setRoleValue(event.target.value)}
            >
              <option value={ROLE_SUPER_ADMIN}>超级管理员</option>
              <option value={ROLE_ADMIN}>管理员</option>
              <option value={ROLE_USER}>用户</option>
            </select>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRoleOpen(false)}>
              取消
            </Button>
            <Button
              disabled={busy}
              onClick={() => run(() => updateUserRole(user.id, roleValue), "角色已更新")}
            >
              确认修改
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={statusOpen} onOpenChange={setStatusOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{user.status === 1 ? "停用账号" : "启用账号"}</DialogTitle>
            <DialogDescription>
              {user.status === 1
                ? `${user.username} 将被停用，旧令牌立即失效，下次请求需要重新登录。`
                : `${user.username} 将恢复为正常状态，可以重新登录。`}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setStatusOpen(false)}>
              取消
            </Button>
            <Button
              variant={user.status === 1 ? "destructive" : "default"}
              disabled={busy}
              onClick={() =>
                run(
                  () => updateUserStatus(user.id, user.status === 1 ? 0 : 1),
                  user.status === 1 ? "账号已停用" : "账号已启用",
                )
              }
            >
              {user.status === 1 ? "停用" : "启用"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={resetOpen} onOpenChange={setResetOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>重置密码</DialogTitle>
            <DialogDescription>
              为 {user.username} 生成一次性临时密码；旧令牌立即失效、下次登录必须改密。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setResetOpen(false)}>
              取消
            </Button>
            <Button
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                try {
                  const temp = await resetUserPassword(user.id);
                  setTempPassword(temp);
                  setResetOpen(false);
                  load();
                } catch (error) {
                  toast.error(error instanceof ApiError ? error.message : "重置失败");
                } finally {
                  setBusy(false);
                }
              }}
            >
              生成临时密码
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={forceOpen} onOpenChange={setForceOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>强制下线</DialogTitle>
            <DialogDescription>
              {user.username} 的所有旧令牌立即失效，需要重新登录；不会停用账号。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setForceOpen(false)}>
              取消
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() => run(() => forceUserLogout(user.id), "已强制下线")}
            >
              强制下线
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={tempPassword !== ""} onOpenChange={(open) => !open && setTempPassword("")}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>临时密码已生成</DialogTitle>
            <DialogDescription>交给 {user.username}；关闭后无法再次查看。</DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2 rounded-lg bg-muted px-3 py-2 font-mono text-[0.9rem]">
            <span className="min-w-0 flex-1 break-all">{tempPassword}</span>
            <Button size="xs" variant="outline" onClick={copyPassword}>
              复制
            </Button>
          </div>
          <DialogFooter>
            <Button onClick={() => setTempPassword("")}>我已记录</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
