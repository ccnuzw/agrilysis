import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router";
import {
  BanIcon,
  CheckIcon,
  CircleCheckIcon,
  GaugeIcon,
  KeyRoundIcon,
  MoreHorizontalIcon,
  PlusIcon,
  Settings2Icon,
  ShieldIcon,
  TriangleAlertIcon,
} from "lucide-react";
import { toast } from "sonner";

import {
  approveUser,
  createUser,
  getRegistrationSetting,
  getUserStats,
  listUsers,
  rejectUser,
  resetUserPassword,
  roleLabel,
  ROLE_ADMIN,
  ROLE_SUPER_ADMIN,
  ROLE_USER,
  statusLabel,
  updateRegistrationSetting,
  updateUserRole,
  updateUserStatus,
  type AdminUser,
  type AdminUserQuery,
  type CreateUserInput,
  type UserStats,
} from "@/api/admin-users";
import type { RegistrationMode } from "@/api/auth";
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

/** 空建号表单。 */
const EMPTY_CREATE: CreateUserInput = {
  username: "",
  nickname: "",
  email: "",
  role: ROLE_USER,
};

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

/**
 * 用户管理列表：搜索、状态/角色筛选、待审核快捷通过、建号与注册设置。
 *
 * 行内保留停用/启用、修改角色与重置密码，点击账号行或「查看」进入 /admin/users/:id 详情页。
 */
export function AdminUsersPage() {
  const navigate = useNavigate();
  const currentUser = useAuthStore((state) => state.user);
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<UserStats>({ total: 0, active: 0, disabled: 0, pending: 0 });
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
  const [tempPassword, setTempPassword] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState<CreateUserInput>(EMPTY_CREATE);
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<{ username: string; password: string } | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingMode, setSettingMode] = useState<RegistrationMode>("closed");
  const [savingSetting, setSavingSetting] = useState(false);

  const isSuper = currentUser?.role === ROLE_SUPER_ADMIN;

  const load = useCallback(() => {
    setState("loading");
    Promise.all([listUsers(query), getUserStats()])
      .then(([page, counts]) => {
        setUsers(page.items);
        setTotal(page.total);
        setStats(counts);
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

  const totalPages = Math.max(1, Math.ceil(total / query.size));
  const filters = [
    { value: "", label: "全部", count: stats.total },
    { value: "2", label: "待审核", count: stats.pending },
    { value: "1", label: "正常", count: stats.active },
    { value: "0", label: "已停用", count: stats.disabled },
  ];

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

  /** 生成一次性临时密码并展示；关闭后无法再次查看。 */
  async function submitReset() {
    if (!resetTarget) {
      return;
    }
    setBusyID(resetTarget.id);
    try {
      const password = await resetUserPassword(resetTarget.id);
      setResetTarget(null);
      setTempPassword(password);
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "重置失败");
    } finally {
      setBusyID(null);
    }
  }

  /** 提交建号；成功后展示一次性临时密码。 */
  async function submitCreate(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setCreating(true);
    try {
      const result = await createUser({
        ...createForm,
        username: createForm.username.trim(),
        nickname: createForm.nickname.trim(),
        email: createForm.email.trim(),
      });
      setCreateOpen(false);
      setCreateForm(EMPTY_CREATE);
      setCreated({ username: result.user.username, password: result.temporaryPassword });
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "建号失败");
    } finally {
      setCreating(false);
    }
  }

  /** 打开注册设置并读取当前策略。 */
  async function openSettings() {
    try {
      setSettingMode(await getRegistrationSetting());
      setSettingsOpen(true);
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "读取注册策略失败");
    }
  }

  /** 保存注册策略。 */
  async function saveSettings() {
    setSavingSetting(true);
    try {
      await updateRegistrationSetting(settingMode);
      toast.success("注册策略已更新");
      setSettingsOpen(false);
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "保存失败");
    } finally {
      setSavingSetting(false);
    }
  }

  /** 复制临时密码。 */
  async function copyPassword(password: string) {
    try {
      await navigator.clipboard.writeText(password);
      toast.success("已复制临时密码");
    } catch {
      toast.error("请手动选中复制");
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-4">
      <Card>
        <CardHeader className="flex flex-row items-start justify-between gap-3">
          <div>
            <CardTitle className="text-[0.95rem]">用户管理</CardTitle>
            <p className="mt-1 text-[0.75rem] text-muted-foreground">
              共 {stats.total} 个账号 · {stats.pending} 个待审核
            </p>
          </div>
          <div className="flex shrink-0 gap-2">
            {isSuper && (
              <Button size="sm" variant="outline" onClick={openSettings}>
                <Settings2Icon />
                注册设置
              </Button>
            )}
            <Button size="sm" onClick={() => setCreateOpen(true)}>
              <PlusIcon />
              添加用户
            </Button>
          </div>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          <div className="flex flex-wrap items-end gap-2">
            <form
              className="flex min-w-0 flex-1 gap-2"
              onSubmit={(event) => {
                event.preventDefault();
                setQuery((prev) => ({ ...prev, page: 1, q: searchDraft.trim() }));
              }}
            >
              <Input
                value={searchDraft}
                onChange={(event) => setSearchDraft(event.target.value)}
                placeholder="搜索用户名、昵称或邮箱"
                className="min-w-0 flex-1 sm:max-w-xs"
              />
              <Button type="submit" size="sm" variant="outline">
                搜索
              </Button>
            </form>
            <select
              className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
              value={query.role}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, page: 1, role: event.target.value }))
              }
              aria-label="按角色筛选"
            >
              <option value="">全部角色</option>
              <option value={ROLE_SUPER_ADMIN}>超级管理员</option>
              <option value={ROLE_ADMIN}>管理员</option>
              <option value={ROLE_USER}>用户</option>
            </select>
          </div>

          <div className="flex flex-wrap gap-1">
            {filters.map((item) => (
              <button
                key={item.value}
                type="button"
                className={`rounded-full px-3 py-1 text-[0.72rem] ${
                  query.status === item.value
                    ? "bg-primary text-primary-foreground"
                    : "bg-muted text-muted-foreground hover:text-foreground"
                }`}
                onClick={() => setQuery((prev) => ({ ...prev, page: 1, status: item.value }))}
              >
                {item.label} {item.count}
              </button>
            ))}
          </div>

          {state === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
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
              <div className="hidden border-b border-border px-2 py-2 text-[0.72rem] text-muted-foreground sm:grid sm:grid-cols-[minmax(0,1fr)_7rem_7rem_9rem_14rem] sm:items-center sm:gap-4">
                <span>账号</span>
                <span>角色</span>
                <span>状态</span>
                <span>最后登录</span>
                <span className="text-right">操作</span>
              </div>
              {users.map((user) => {
                const pendingRow = user.status === 2;
                const isSelf = user.id === currentUser?.id;
                const canManage =
                  !isSelf &&
                  (isSuper || (currentUser?.role === ROLE_ADMIN && user.role === ROLE_USER));
                return (
                  <div
                    key={user.id}
                    className={`flex cursor-pointer flex-col gap-2 border-b border-border/60 py-3 text-[0.8rem] hover:bg-accent/30 sm:grid sm:grid-cols-[minmax(0,1fr)_7rem_7rem_9rem_14rem] sm:items-center sm:gap-4 sm:px-2 ${
                      pendingRow ? "bg-status-warning/5" : ""
                    }`}
                    onClick={() => navigate(`/admin/users/${user.id}`)}
                  >
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-mono text-[0.78rem]">{user.username}</span>
                      <span className="truncate text-[0.72rem] text-muted-foreground">
                        {user.nickname || "无昵称"} · {user.email || "未填写邮箱"}
                      </span>
                    </div>
                    <div>
                      <RoleBadge role={user.role} />
                    </div>
                    <div>
                      <StatusBadge status={user.status} />
                    </div>
                    <div className="text-[0.72rem] text-muted-foreground">
                      {formatTime(user.last_login_at)}
                    </div>
                    <div
                      className="flex items-center justify-end gap-0.5"
                      onClick={(event) => event.stopPropagation()}
                    >
                      {pendingRow && (
                        <>
                          <Button
                            size="xs"
                            variant="outline"
                            disabled={busyID === user.id}
                            onClick={() =>
                              runAction(user.id, () => approveUser(user.id), "已通过审核")
                            }
                          >
                            通过
                          </Button>
                          <Button
                            size="xs"
                            variant="ghost"
                            disabled={busyID === user.id}
                            onClick={() => runAction(user.id, () => rejectUser(user.id), "已拒绝")}
                          >
                            拒绝
                          </Button>
                        </>
                      )}
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={`查看 ${user.username} 的详情`}
                        title="查看详情"
                        onClick={() => navigate(`/admin/users/${user.id}`)}
                      >
                        <GaugeIcon />
                      </Button>
                      {!pendingRow && (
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
                      )}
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
                              onClick={() => setResetTarget(user)}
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

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>添加用户</DialogTitle>
            <DialogDescription>
              服务端生成一次性临时密码，用户首次登录必须改密；邮箱必填但暂不发验证邮件。
            </DialogDescription>
          </DialogHeader>
          <form className="flex flex-col gap-3" onSubmit={submitCreate}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="create-username" className="text-[0.78rem]">
                用户名
              </Label>
              <Input
                id="create-username"
                value={createForm.username}
                onChange={(event) => setCreateForm({ ...createForm, username: event.target.value })}
                placeholder="zhang_san"
                required
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="create-email" className="text-[0.78rem]">
                邮箱
              </Label>
              <Input
                id="create-email"
                type="email"
                value={createForm.email}
                onChange={(event) => setCreateForm({ ...createForm, email: event.target.value })}
                placeholder="name@example.com"
                required
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="create-nickname" className="text-[0.78rem]">
                昵称（可空）
              </Label>
              <Input
                id="create-nickname"
                value={createForm.nickname}
                onChange={(event) => setCreateForm({ ...createForm, nickname: event.target.value })}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="create-role" className="text-[0.78rem]">
                角色
              </Label>
              <select
                id="create-role"
                className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
                value={createForm.role}
                onChange={(event) => setCreateForm({ ...createForm, role: event.target.value })}
              >
                <option value={ROLE_USER}>用户</option>
                {isSuper && <option value={ROLE_ADMIN}>管理员</option>}
              </select>
              <p className="text-[0.7rem] text-muted-foreground">
                {isSuper ? "不能直接创建超级管理员。" : "管理员只能创建普通用户。"}
              </p>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
                取消
              </Button>
              <Button type="submit" disabled={creating}>
                {creating ? "创建中…" : "创建"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={created !== null} onOpenChange={(open) => !open && setCreated(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>用户已创建</DialogTitle>
            <DialogDescription>
              把临时密码交给 {created?.username}。关闭后无法再次查看。
            </DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2 rounded-lg bg-muted px-3 py-2 font-mono text-[0.9rem]">
            <span className="min-w-0 flex-1 break-all">{created?.password}</span>
            <Button
              size="xs"
              variant="outline"
              onClick={() => created && copyPassword(created.password)}
            >
              复制
            </Button>
          </div>
          <div className="flex items-start gap-2 rounded-lg bg-status-warning/10 px-3 py-2 text-[0.75rem] text-foreground">
            <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0 text-status-warning" />
            临时密码只显示一次；用户首次登录会被要求改密。
          </div>
          <DialogFooter>
            <Button onClick={() => setCreated(null)}>我已记录</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={resetTarget !== null} onOpenChange={(open) => !open && setResetTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>重置密码</DialogTitle>
            <DialogDescription>
              为 {resetTarget?.username} 生成一次性临时密码；旧令牌立即失效、下次登录必须改密。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setResetTarget(null)}>
              取消
            </Button>
            <Button disabled={busyID !== null} onClick={submitReset}>
              {busyID !== null ? "生成中…" : "生成临时密码"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={tempPassword !== ""} onOpenChange={(open) => !open && setTempPassword("")}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>临时密码已生成</DialogTitle>
            <DialogDescription>把临时密码交给用户。关闭后无法再次查看。</DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2 rounded-lg bg-muted px-3 py-2 font-mono text-[0.9rem]">
            <span className="min-w-0 flex-1 break-all">{tempPassword}</span>
            <Button size="xs" variant="outline" onClick={() => copyPassword(tempPassword)}>
              复制
            </Button>
          </div>
          <div className="flex items-start gap-2 rounded-lg bg-status-warning/10 px-3 py-2 text-[0.75rem] text-foreground">
            <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0 text-status-warning" />
            临时密码只显示一次；用户下次登录会被要求改密。
          </div>
          <DialogFooter>
            <Button onClick={() => setTempPassword("")}>我已记录</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={settingsOpen} onOpenChange={setSettingsOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>注册设置</DialogTitle>
            <DialogDescription>改变立即生效，修改会写入审计。</DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-2">
            {(
              [
                ["closed", "关闭注册", "登录页不显示注册入口"],
                ["open", "开放注册", "注册即登录"],
                ["review", "开放并需审核", "注册后待审核"],
              ] as const
            ).map(([value, label, desc]) => (
              <label key={value} className="flex items-start gap-2 text-[0.8rem]">
                <input
                  type="radio"
                  name="registration-mode"
                  className="mt-1"
                  checked={settingMode === value}
                  onChange={() => setSettingMode(value)}
                />
                <span>
                  <b>{label}</b>
                  <span className="block text-[0.72rem] text-muted-foreground">{desc}</span>
                </span>
              </label>
            ))}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setSettingsOpen(false)}>
              取消
            </Button>
            <Button disabled={savingSetting} onClick={saveSettings}>
              {savingSetting ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
