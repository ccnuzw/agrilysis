import {
  BanIcon,
  CheckIcon,
  CircleCheckIcon,
  GaugeIcon,
  KeyRoundIcon,
  MoreHorizontalIcon,
  ShieldIcon,
} from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";

import {
  listUsers,
  resetUserPassword,
  roleLabel,
  ROLE_ADMIN,
  ROLE_SUPER_ADMIN,
  ROLE_USER,
  updateUserRole,
  updateUserStatus,
  type AdminUser,
  type AdminUserQuery,
} from "@/api/admin-users";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 角色徽标文案与样式。 */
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

/** 状态徽标。 */
function StatusBadge({ status }: { status: number }) {
  return (
    <span
      className={
        status === 1
          ? "inline-flex items-center gap-1 text-[0.75rem] text-status-success"
          : "inline-flex items-center gap-1 text-[0.75rem] text-destructive"
      }
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {status === 1 ? "正常" : "已停用"}
    </span>
  );
}

/** 把 ISO 时间转成本地短格式；空值显示「从未」。 */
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

/**
 * 用户管理页：搜索、筛选、改角色、停用/启用、重置密码。
 *
 * 权限规则：只有超级管理员能改角色；管理员只能操作普通用户；后端会再校验一次。
 */
export function AdminUsersPage() {
  const currentUser = useAuthStore((state) => state.user);
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [query, setQuery] = useState<AdminUserQuery>({
    page: 1,
    size: 20,
    q: "",
    role: "",
    status: "",
  });
  const [searchDraft, setSearchDraft] = useState("");
  const [busyID, setBusyID] = useState<number | null>(null);
  const [resetTarget, setResetTarget] = useState<AdminUser | null>(null);
  const [resetPassword, setResetPassword] = useState("");
  const [detailTarget, setDetailTarget] = useState<AdminUser | null>(null);

  const load = useCallback(() => {
    setState("loading");
    listUsers(query)
      .then((page) => {
        setUsers(page.items);
        setTotal(page.total);
        setState("ok");
      })
      .catch((error: unknown) => {
        setMessage(error instanceof ApiError ? error.message : "加载用户失败");
        setState("error");
      });
  }, [query]);

  useEffect(() => {
    load();
  }, [load]);

  const isSuper = currentUser?.role === ROLE_SUPER_ADMIN;
  const totalPages = Math.max(1, Math.ceil(total / query.size));

  /** 执行一次会改变用户的动作：统一 busy、提示与刷新。 */
  async function runAction(id: number, action: () => Promise<unknown>, success: string) {
    setBusyID(id);
    try {
      await action();
      toast.success(success);
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "操作失败");
    } finally {
      setBusyID(null);
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.95rem]">用户管理</CardTitle>
          <CardDescription className="text-[0.78rem]">
            共 {total} 个账号。角色变更与停用会让目标用户的旧令牌立即失效。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <form
            className="flex flex-col gap-2 sm:flex-row sm:items-end"
            onSubmit={(event) => {
              event.preventDefault();
              setQuery((prev) => ({ ...prev, page: 1, q: searchDraft.trim() }));
            }}
          >
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <Label htmlFor="user-search" className="text-[0.75rem]">
                搜索
              </Label>
              <Input
                id="user-search"
                value={searchDraft}
                onChange={(event) => setSearchDraft(event.target.value)}
                placeholder="用户名或昵称"
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="user-role" className="text-[0.75rem]">
                角色
              </Label>
              <select
                id="user-role"
                className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 dark:bg-input/30"
                value={query.role}
                onChange={(event) =>
                  setQuery((prev) => ({ ...prev, page: 1, role: event.target.value }))
                }
              >
                <option value="">全部</option>
                <option value={ROLE_SUPER_ADMIN}>超级管理员</option>
                <option value={ROLE_ADMIN}>管理员</option>
                <option value={ROLE_USER}>用户</option>
              </select>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="user-status" className="text-[0.75rem]">
                状态
              </Label>
              <select
                id="user-status"
                className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 dark:bg-input/30"
                value={query.status}
                onChange={(event) =>
                  setQuery((prev) => ({ ...prev, page: 1, status: event.target.value }))
                }
              >
                <option value="">全部</option>
                <option value="1">正常</option>
                <option value="0">已停用</option>
              </select>
            </div>
            <Button type="submit" size="sm" variant="outline">
              筛选
            </Button>
          </form>

          {state === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </div>
          )}

          {state === "error" && (
            <div className="flex flex-col gap-2" role="alert">
              <p className="text-[0.8rem] text-destructive">{message}</p>
              <Button size="sm" variant="outline" onClick={load} className="self-start">
                重新加载
              </Button>
            </div>
          )}

          {state === "ok" && users.length === 0 && (
            <p className="py-6 text-center text-[0.8rem] text-muted-foreground">
              没有匹配的账号。放宽筛选条件再试。
            </p>
          )}

          {state === "ok" && users.length > 0 && (
            <div className="flex flex-col">
              <div className="hidden border-b border-border px-2 py-2 text-[0.72rem] text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1.6fr)_auto_auto_auto] sm:items-center sm:gap-3">
                <span>账号</span>
                <span>角色</span>
                <span>状态</span>
                <span className="sm:text-right">操作</span>
              </div>
              {users.map((user) => {
                const isSelf = user.id === currentUser?.id;
                const canManage =
                  !isSelf &&
                  (isSuper || (currentUser?.role === ROLE_ADMIN && user.role === ROLE_USER));
                return (
                  <div
                    key={user.id}
                    className="flex flex-col gap-2 border-b border-border/60 py-3 text-[0.8rem] sm:grid sm:grid-cols-[minmax(0,1.6fr)_auto_auto_auto] sm:items-center sm:gap-3 sm:px-2"
                  >
                    <div className="flex min-w-0 flex-col">
                      <span className="font-mono text-[0.78rem]">{user.username}</span>
                      <span className="truncate text-[0.72rem] text-muted-foreground">
                        {user.nickname || "无昵称"} · 最后登录 {formatTime(user.last_login_at)}
                      </span>
                    </div>
                    <div className="flex items-center justify-between gap-2 sm:justify-start">
                      <span className="text-[0.72rem] text-muted-foreground sm:hidden">角色</span>
                      <RoleBadge role={user.role} />
                    </div>
                    <div className="flex items-center justify-between gap-2 sm:justify-start">
                      <span className="text-[0.72rem] text-muted-foreground sm:hidden">状态</span>
                      <StatusBadge status={user.status} />
                    </div>
                    <div className="flex items-center justify-end gap-0.5">
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={`查看 ${user.username} 的详情`}
                        title="查看详情"
                        onClick={() => setDetailTarget(user)}
                      >
                        <GaugeIcon />
                      </Button>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={
                          user.status === 1 ? `停用 ${user.username}` : `启用 ${user.username}`
                        }
                        title={user.status === 1 ? "停用" : "启用"}
                        className={user.status === 1 ? "text-destructive" : "text-status-success"}
                        disabled={!canManage || busyID === user.id}
                        onClick={() =>
                          runAction(
                            user.id,
                            () => updateUserStatus(user.id, user.status === 1 ? 0 : 1),
                            user.status === 1 ? "账号已停用" : "账号已启用",
                          )
                        }
                      >
                        {user.status === 1 ? <BanIcon /> : <CircleCheckIcon />}
                      </Button>
                      {canManage && (
                        <DropdownMenu>
                          <DropdownMenuTrigger
                            render={
                              <Button
                                size="icon-xs"
                                variant="ghost"
                                aria-label={`更多操作：${user.username}`}
                                title="更多操作"
                              />
                            }
                          >
                            <MoreHorizontalIcon />
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="w-44">
                            {isSuper && (
                              <>
                                <DropdownMenuSub>
                                  <DropdownMenuSubTrigger>
                                    <ShieldIcon />
                                    修改角色
                                  </DropdownMenuSubTrigger>
                                  <DropdownMenuSubContent className="w-40">
                                    {[ROLE_SUPER_ADMIN, ROLE_ADMIN, ROLE_USER].map((role) => (
                                      <DropdownMenuItem
                                        key={role}
                                        disabled={user.role === role || busyID === user.id}
                                        onClick={() =>
                                          runAction(
                                            user.id,
                                            () => updateUserRole(user.id, role),
                                            "角色已更新",
                                          )
                                        }
                                      >
                                        {user.role === role ? (
                                          <CheckIcon />
                                        ) : (
                                          <span aria-hidden className="size-4" />
                                        )}
                                        {roleLabel(role)}
                                      </DropdownMenuItem>
                                    ))}
                                  </DropdownMenuSubContent>
                                </DropdownMenuSub>
                                <DropdownMenuSeparator />
                              </>
                            )}
                            <DropdownMenuItem
                              disabled={busyID === user.id}
                              onClick={() => {
                                setResetTarget(user);
                                setResetPassword("");
                              }}
                            >
                              <KeyRoundIcon />
                              重置密码…
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          {state === "ok" && totalPages > 1 && (
            <div className="flex items-center justify-between gap-2 text-[0.75rem] text-muted-foreground">
              <span>
                第 {query.page} / {totalPages} 页
              </span>
              <div className="flex items-center gap-2">
                <Button
                  size="xs"
                  variant="outline"
                  disabled={query.page <= 1}
                  onClick={() => setQuery((prev) => ({ ...prev, page: prev.page - 1 }))}
                >
                  上一页
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  disabled={query.page >= totalPages}
                  onClick={() => setQuery((prev) => ({ ...prev, page: prev.page + 1 }))}
                >
                  下一页
                </Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      <Dialog
        open={detailTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDetailTarget(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>用户详情</DialogTitle>
            <DialogDescription>{detailTarget?.username}</DialogDescription>
          </DialogHeader>
          {detailTarget && (
            <dl className="grid grid-cols-1 gap-2 text-[0.8rem]">
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">用户 ID</dt>
                <dd className="font-mono tabular-nums">{detailTarget.id}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">昵称</dt>
                <dd>{detailTarget.nickname || "无昵称"}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">角色</dt>
                <dd>{roleLabel(detailTarget.role)}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">状态</dt>
                <dd>
                  <StatusBadge status={detailTarget.status} />
                </dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">最后登录</dt>
                <dd className="font-mono text-[0.75rem]">
                  {formatTime(detailTarget.last_login_at)}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">创建时间</dt>
                <dd className="font-mono text-[0.75rem]">{formatTime(detailTarget.created_at)}</dd>
              </div>
            </dl>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDetailTarget(null)}>
              关闭
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={resetTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setResetTarget(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>重置密码</DialogTitle>
            <DialogDescription>
              为 {resetTarget?.username} 设置新密码；提交后该用户的所有旧令牌立即失效。
            </DialogDescription>
          </DialogHeader>
          <form
            className="flex flex-col gap-3"
            onSubmit={async (event) => {
              event.preventDefault();
              if (!resetTarget) {
                return;
              }
              await runAction(
                resetTarget.id,
                () => resetUserPassword(resetTarget.id, resetPassword),
                "密码已重置",
              );
              setResetTarget(null);
            }}
          >
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="reset-password" className="text-[0.78rem]">
                新密码
              </Label>
              <Input
                id="reset-password"
                type="password"
                autoComplete="new-password"
                value={resetPassword}
                onChange={(event) => setResetPassword(event.target.value)}
                minLength={8}
                required
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setResetTarget(null)}>
                取消
              </Button>
              <Button type="submit" disabled={resetPassword.length < 8}>
                确认重置
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
