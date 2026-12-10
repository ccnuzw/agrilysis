import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { toast } from "sonner";

import { roleLabel } from "@/api/admin-users";
import { changePassword, fetchProfile, logoutAll, updateProfile } from "@/api/auth";
import { ModelPicker } from "@/components/models/model-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/** 资料加载状态。 */
type LoadState = "loading" | "ok" | "error";

/**
 * 账号页：展示当前登录用户，并提供改昵称、改密码、退出所有设备。
 *
 * 改密码成功后必须用后端返回的新令牌替换本地令牌，否则下一个请求会因
 * token_version 不匹配被登出。
 */
export function ProfilePage() {
  const navigate = useNavigate();
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const setUser = useAuthStore((state) => state.setUser);
  const signIn = useAuthStore((state) => state.signIn);
  const signOut = useAuthStore((state) => state.signOut);

  const [state, setState] = useState<LoadState>(user ? "ok" : "loading");
  const [nickname, setNickname] = useState(user?.nickname ?? "");
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [savingNickname, setSavingNickname] = useState(false);
  const [savingPassword, setSavingPassword] = useState(false);
  const [revoking, setRevoking] = useState(false);

  useEffect(() => {
    if (user) {
      setNickname(user.nickname);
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

  /** 保存昵称。 */
  async function saveNickname(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingNickname(true);
    try {
      const updated = await updateProfile(nickname.trim());
      setUser(updated);
      setNickname(updated.nickname);
      toast.success("昵称已更新");
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "保存失败");
    } finally {
      setSavingNickname(false);
    }
  }

  /** 修改密码并替换本地令牌。 */
  async function savePassword(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingPassword(true);
    try {
      const session = await changePassword(oldPassword, newPassword);
      signIn(session.token, session.user);
      setOldPassword("");
      setNewPassword("");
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

  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">当前账号</CardTitle>
          <CardDescription className="text-[0.75rem]">
            数据来自 <code className="font-mono text-[0.72rem]">GET /api/v1/auth/profile</code>
            ，令牌由请求层自动带上
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {state === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true" aria-live="polite">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-3 w-24" />
            </div>
          )}

          {state === "ok" && user && (
            <dl className="grid grid-cols-1 gap-2 text-[0.8rem] sm:grid-cols-2">
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">用户名</dt>
                <dd className="font-mono tabular-nums">{user.username}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">昵称</dt>
                <dd>{user.nickname || user.username}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">角色</dt>
                <dd className="text-[0.78rem]">{roleLabel(user.role)}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
                <dt className="text-muted-foreground">最后登录</dt>
                <dd className="font-mono text-[0.75rem]">{user.last_login_at ?? "首次登录"}</dd>
              </div>
            </dl>
          )}

          {state === "error" && (
            <div className="flex flex-col gap-2" role="alert">
              <p className="text-[0.8rem] text-destructive">登录状态已失效，请重新登录。</p>
              <p className="text-[0.78rem] text-muted-foreground">
                令牌过期或已登出时，请求层会自动清掉本地令牌并回到登录页。
              </p>
            </div>
          )}

          <div className="flex flex-wrap items-center gap-2">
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
            <Button size="sm" variant="destructive" disabled={revoking} onClick={revokeAll}>
              {revoking ? "退出中…" : "退出所有设备"}
            </Button>
            {token === null && (
              <span className="text-[0.78rem] text-muted-foreground">当前没有有效令牌</span>
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">模型偏好</CardTitle>
          <CardDescription className="text-[0.75rem]">
            从管理员已开放的模型里选一次，后续调用沿用；模型停用或下架时会提示重新选择。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ModelPicker />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">编辑资料</CardTitle>
          <CardDescription className="text-[0.75rem]">
            昵称会显示在账号信息里，最长 32 个字符。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-2 sm:flex-row sm:items-end" onSubmit={saveNickname}>
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <Label htmlFor="nickname" className="text-[0.78rem]">
                昵称
              </Label>
              <Input
                id="nickname"
                value={nickname}
                onChange={(event) => setNickname(event.target.value)}
                maxLength={32}
              />
            </div>
            <Button type="submit" size="sm" disabled={savingNickname}>
              {savingNickname ? "保存中…" : "保存昵称"}
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">修改密码</CardTitle>
          <CardDescription className="text-[0.75rem]">
            修改后旧令牌立即失效，其他设备需要重新登录；当前页面会自动换成新令牌。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-3" onSubmit={savePassword}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="old-password" className="text-[0.78rem]">
                原密码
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
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="new-password" className="text-[0.78rem]">
                新密码（8-64 位）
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
            <Button
              type="submit"
              size="sm"
              className="self-start"
              disabled={savingPassword || oldPassword === "" || newPassword.length < 8}
            >
              {savingPassword ? "修改中…" : "修改密码"}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
