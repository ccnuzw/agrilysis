import { useState } from "react";
import { useNavigate } from "react-router";
import { toast } from "sonner";

import { changePassword } from "@/api/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/**
 * 首次登录强制改密页。
 *
 * 服务端在 must_change_password 为 true 时只放行查看资料、改密与退出所有设备；
 * 该页面拿到新令牌后替换本地令牌，再回个人中心。
 */
export function SetPasswordPage() {
  const navigate = useNavigate();
  const user = useAuthStore((state) => state.user);
  const signIn = useAuthStore((state) => state.signIn);

  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  /** 提交新密码；确认只在前端校验，接口只接收一次密码。 */
  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (newPassword.length < 8) {
      setError("新密码至少 8 位");
      return;
    }
    if (newPassword !== confirmPassword) {
      setError("两次输入的新密码不一致");
      return;
    }
    if (newPassword === oldPassword) {
      setError("新密码不能与当前密码相同");
      return;
    }
    setSaving(true);
    try {
      const session = await changePassword(oldPassword, newPassword);
      signIn(session.token, session.user);
      toast.success("密码已更新");
      navigate("/profile", { replace: true });
    } catch (cause) {
      setError(cause instanceof ApiError ? cause.message : "修改密码失败，请稍后再试");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-md flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.95rem]">先设置新密码</CardTitle>
          <CardDescription className="text-[0.75rem]">
            {user?.username ? `${user.username}，` : ""}
            这是使用临时密码的第一次登录；改密成功后旧令牌立即失效。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-3" onSubmit={onSubmit}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="old-password" className="text-[0.78rem]">
                当前密码（临时密码）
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
            {error !== "" && (
              <p role="alert" className="text-[0.78rem] text-destructive">
                {error}
              </p>
            )}
            <Button type="submit" size="sm" disabled={saving}>
              {saving ? "保存中…" : "保存并继续"}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
