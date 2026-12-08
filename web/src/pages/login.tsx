import { useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";

import { login, register } from "@/api/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuthStore } from "@/stores/auth";
import { ApiError } from "@/utils/requests";

/** 表单模式：登录或注册。 */
type Mode = "login" | "register";

/** 只在客户端判断，避免把「记住登录」之类的状态塞进 URL。 */
const DEFAULT_NEXT = "/profile";

/**
 * 登录 / 注册页。
 *
 * 两种模式共用一套表单：注册时多一个昵称字段。提交成功后直接写登录态再跳转，
 * 不额外走一次「拉资料」，少一次往返。
 */
export function LoginPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const signIn = useAuthStore((state) => state.signIn);

  const [mode, setMode] = useState<Mode>("login");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");

  /** 只接受站内跳转：直接信 next 参数会变成开放重定向。 */
  const next = (() => {
    const target = params.get("next");
    return target && target.startsWith("/") ? target : DEFAULT_NEXT;
  })();

  /** 提交表单：按当前模式调登录或注册。 */
  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError("");
    try {
      const session =
        mode === "login"
          ? await login(username, password)
          : await register(username, password, nickname);
      signIn(session.token, session.user);
      navigate(next, { replace: true });
    } catch (cause) {
      // 请求层已经弹过全局提示，这里只把原因留在表单里，方便对着改
      setError(cause instanceof ApiError ? cause.message : "请求失败，请稍后再试");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-md flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.95rem]">{mode === "login" ? "登录" : "注册"}</CardTitle>
          <CardDescription className="text-[0.75rem]">
            {mode === "login"
              ? "登录后访问需要身份的接口"
              : "注册即登录，用户名 3-32 位小写字母、数字或下划线，密码至少 8 位"}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-4" onSubmit={onSubmit}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="username" className="text-[0.78rem]">
                用户名
              </Label>
              <Input
                id="username"
                name="username"
                autoComplete="username"
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                placeholder="alice"
                required
              />
            </div>

            {mode === "register" && (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="nickname" className="text-[0.78rem]">
                  昵称（可空）
                </Label>
                <Input
                  id="nickname"
                  name="nickname"
                  value={nickname}
                  onChange={(event) => setNickname(event.target.value)}
                  placeholder="显示名，留空就用用户名"
                />
              </div>
            )}

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="password" className="text-[0.78rem]">
                密码
              </Label>
              <Input
                id="password"
                name="password"
                type="password"
                autoComplete={mode === "login" ? "current-password" : "new-password"}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                required
              />
            </div>

            {error !== "" && (
              <p role="alert" className="text-[0.78rem] text-destructive">
                {error}
              </p>
            )}

            <div className="flex items-center gap-2">
              <Button type="submit" size="sm" disabled={pending}>
                {pending ? "提交中…" : mode === "login" ? "登录" : "注册并登录"}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => {
                  setMode(mode === "login" ? "register" : "login");
                  setError("");
                }}
              >
                {mode === "login" ? "没有账号？注册" : "已有账号？登录"}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <p className="text-center text-[0.75rem] text-muted-foreground">
        密码只用于本次请求，服务端只保存哈希。第一次用可以先注册一个账号试试。
        <Link className="ml-1 underline underline-offset-2" to="/status">
          去看运行状态
        </Link>
      </p>
    </div>
  );
}
