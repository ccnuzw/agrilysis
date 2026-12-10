import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { toast } from "sonner";

import { roleLabel, statusLabel } from "@/api/admin-users";
import { changePassword, fetchProfile, logoutAll, updateProfile } from "@/api/auth";
import { ModelPicker } from "@/components/models/model-picker";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/** 资料加载状态。 */
type LoadState = "loading" | "ok" | "error";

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

/** 角色能力说明。 */
const ROLE_POWERS: Record<string, string> = {
  super_admin:
    "可以管理所有用户、修改角色与注册策略；不能修改自己的角色或状态，系统始终保留至少一个正常超管。",
  admin: "可以查看所有用户、审核注册、停用/启用与重置普通用户；不能操作系统管理员或超级管理员。",
  user: "只能管理自己的昵称、邮箱、密码与模型偏好，看不到管理端入口。",
};

/**
 * 个人中心：身份、账号信息、安全、模型偏好与管理入口。
 *
 * 侧栏用户卡片和登录后的默认落地页都指向这里；强制改密期间由路由守卫拦到 /set-password。
 */
export function ProfilePage() {
  const navigate = useNavigate();
  const user = useAuthStore((state) => state.user);
  const setUser = useAuthStore((state) => state.setUser);
  const signIn = useAuthStore((state) => state.signIn);
  const signOut = useAuthStore((state) => state.signOut);

  const [state, setState] = useState<LoadState>(user ? "ok" : "loading");
  const [editOpen, setEditOpen] = useState(false);
  const [logoutAllOpen, setLogoutAllOpen] = useState(false);
  const [nickname, setNickname] = useState(user?.nickname ?? "");
  const [email, setEmail] = useState(user?.email ?? "");
  const [savingProfile, setSavingProfile] = useState(false);
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [savingPassword, setSavingPassword] = useState(false);
  const [revoking, setRevoking] = useState(false);

  useEffect(() => {
    if (user) {
      setNickname(user.nickname);
      setEmail(user.email);
      setState("ok");
      return;
    }
    let alive = true;
    fetchProfile()
      .then((data) => {
        if (!alive) {
          return;
        }
        setUser(data);
        setNickname(data.nickname);
        setEmail(data.email);
        setState("ok");
      })
      .catch(() => {
        if (alive) {
          setState("error");
        }
      });
    return () => {
      alive = false;
    };
  }, [user, setUser]);

  /** 保存昵称与邮箱。 */
  async function saveProfile(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingProfile(true);
    try {
      const updated = await updateProfile(nickname.trim(), email.trim());
      setUser(updated);
      setEditOpen(false);
      toast.success("资料已更新");
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "保存失败");
    } finally {
      setSavingProfile(false);
    }
  }

  /** 修改密码并替换本地令牌。 */
  async function savePassword(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (newPassword.length < 8) {
      toast.error("新密码至少 8 位");
      return;
    }
    if (newPassword !== confirmPassword) {
      toast.error("两次输入的新密码不一致");
      return;
    }
    setSavingPassword(true);
    try {
      const session = await changePassword(oldPassword, newPassword);
      signIn(session.token, session.user);
      setOldPassword("");
      setNewPassword("");
      setConfirmPassword("");
      toast.success("密码已修改，其他设备的登录已失效");
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "修改密码失败");
    } finally {
      setSavingPassword(false);
    }
  }

  /** 吊销所有令牌并回登录页。 */
  async function revokeAll() {
    setRevoking(true);
    try {
      await logoutAll();
      signOut();
      toast.success("已退出所有设备");
      navigate("/login", { replace: true });
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "操作失败");
    } finally {
      setRevoking(false);
    }
  }

  if (state === "loading") {
    return (
      <div className="mx-auto flex w-full max-w-4xl flex-col gap-3" aria-busy="true">
        <Skeleton className="h-32 w-full" />
        <div className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_300px]">
          <Skeleton className="h-64 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </div>
    );
  }

  if (state === "error" || !user) {
    return (
      <div className="mx-auto flex w-full max-w-4xl flex-col gap-2" role="alert">
        <p className="text-[0.85rem] text-destructive">登录状态已失效，请重新登录。</p>
        <Button size="sm" variant="outline" onClick={() => navigate("/login", { replace: true })}>
          去登录
        </Button>
      </div>
    );
  }

  const isAdminRole = user.role === "admin" || user.role === "super_admin";

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
      <Card>
        <CardContent className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 items-start gap-3">
            <span
              aria-hidden
              className="grid size-12 shrink-0 place-items-center rounded-full bg-primary text-[1.1rem] font-semibold text-primary-foreground"
            >
              {(user.nickname || user.username).slice(0, 1).toUpperCase()}
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="truncate text-[1.1rem]">
                  {user.nickname || user.username}
                </CardTitle>
                <span className="rounded-full bg-muted px-2 py-0.5 text-[0.7rem] text-muted-foreground">
                  {roleLabel(user.role)}
                </span>
                <span
                  className={`rounded-full px-2 py-0.5 text-[0.7rem] ${
                    user.status === 1
                      ? "bg-status-success/10 text-status-success"
                      : "bg-status-warning/10 text-status-warning"
                  }`}
                >
                  {statusLabel(user.status)}
                </span>
              </div>
              <p className="mt-1 truncate font-mono text-[0.75rem] text-muted-foreground">
                @{user.username} · {user.email || "未填写邮箱"}
              </p>
              <p className="mt-1 text-[0.72rem] text-muted-foreground">
                加入 {formatTime(user.created_at)} · 最后登录 {formatTime(user.last_login_at)}
              </p>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setNickname(user.nickname);
                setEmail(user.email);
                setEditOpen(true);
              }}
            >
              编辑资料
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                signOut();
                navigate("/login", { replace: true });
              }}
            >
              退出登录
            </Button>
          </div>
        </CardContent>
      </Card>

      {user.must_change_password && (
        <div className="rounded-lg bg-status-warning/10 px-3 py-2 text-[0.78rem] text-foreground">
          当前账号仍需修改临时密码，请先在安全区完成改密。
        </div>
      )}

      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">账号信息</CardTitle>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 gap-2 text-[0.8rem] sm:grid-cols-2">
                {[
                  ["用户名", user.username],
                  ["昵称", user.nickname || "未填写"],
                  ["邮箱", user.email || "未填写"],
                  ["角色", roleLabel(user.role)],
                  ["加入时间", formatTime(user.created_at)],
                  ["最后登录", formatTime(user.last_login_at)],
                  ["密码上次修改", formatTime(user.password_changed_at)],
                  ["账号状态", statusLabel(user.status)],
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
            <CardHeader>
              <CardTitle className="text-[0.9rem]">安全</CardTitle>
              <CardDescription className="text-[0.75rem]">
                密码修改后会吊销其他设备的登录；本期不支持查看单个设备。
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form className="flex flex-col gap-3" onSubmit={savePassword}>
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="old-password" className="text-[0.78rem]">
                    当前密码
                  </Label>
                  <Input
                    id="old-password"
                    type="password"
                    autoComplete="current-password"
                    value={oldPassword}
                    onChange={(event) => setOldPassword(event.target.value)}
                    required
                  />
                </div>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="flex flex-col gap-1.5">
                    <Label htmlFor="new-password" className="text-[0.78rem]">
                      新密码（至少 8 位）
                    </Label>
                    <Input
                      id="new-password"
                      type="password"
                      autoComplete="new-password"
                      value={newPassword}
                      onChange={(event) => setNewPassword(event.target.value)}
                      minLength={8}
                      maxLength={64}
                      required
                    />
                  </div>
                  <div className="flex flex-col gap-1.5">
                    <Label htmlFor="confirm-password" className="text-[0.78rem]">
                      确认新密码
                    </Label>
                    <Input
                      id="confirm-password"
                      type="password"
                      autoComplete="new-password"
                      value={confirmPassword}
                      onChange={(event) => setConfirmPassword(event.target.value)}
                      minLength={8}
                      maxLength={64}
                      required
                    />
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button type="submit" size="sm" disabled={savingPassword}>
                    {savingPassword ? "修改中…" : "修改密码"}
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="destructive"
                    onClick={() => setLogoutAllOpen(true)}
                  >
                    退出所有设备
                  </Button>
                </div>
              </form>
            </CardContent>
          </Card>
        </div>

        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">模型偏好</CardTitle>
              <CardDescription className="text-[0.75rem]">
                从管理员已开放的模型里选择，后续调用沿用。
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ModelPicker />
            </CardContent>
          </Card>

          {isAdminRole && (
            <Card>
              <CardHeader>
                <CardTitle className="text-[0.9rem]">管理入口</CardTitle>
                <CardDescription className="text-[0.75rem]">
                  {user.role === "super_admin"
                    ? "你可以管理所有用户、角色与注册策略。"
                    : "你可以审核注册、管理普通用户。"}
                </CardDescription>
              </CardHeader>
              <CardContent>
                <Button size="sm" variant="outline" onClick={() => navigate("/admin/users")}>
                  进入用户管理
                </Button>
              </CardContent>
            </Card>
          )}

          <Card>
            <CardHeader>
              <CardTitle className="text-[0.9rem]">角色与权限</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-[0.75rem] text-muted-foreground">
                {ROLE_POWERS[user.role] ?? ROLE_POWERS.user}
              </p>
            </CardContent>
          </Card>
        </div>
      </div>

      <Dialog open={editOpen} onOpenChange={setEditOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>编辑资料</DialogTitle>
            <DialogDescription>邮箱必填，本期不做邮件验证。</DialogDescription>
          </DialogHeader>
          <form className="flex flex-col gap-3" onSubmit={saveProfile}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="nickname" className="text-[0.78rem]">
                昵称（可空）
              </Label>
              <Input
                id="nickname"
                value={nickname}
                onChange={(event) => setNickname(event.target.value)}
                maxLength={32}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="email" className="text-[0.78rem]">
                邮箱
              </Label>
              <Input
                id="email"
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                required
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setEditOpen(false)}>
                取消
              </Button>
              <Button type="submit" disabled={savingProfile}>
                {savingProfile ? "保存中…" : "保存"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={logoutAllOpen} onOpenChange={setLogoutAllOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>退出所有设备</DialogTitle>
            <DialogDescription>你的所有旧令牌立即失效，当前页面也会回到登录页。</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setLogoutAllOpen(false)}>
              取消
            </Button>
            <Button variant="destructive" disabled={revoking} onClick={revokeAll}>
              {revoking ? "退出中…" : "退出所有设备"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
