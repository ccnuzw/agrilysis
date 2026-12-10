import { EyeIcon, EyeOffIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { toast } from "sonner";

import { fetchRegistrationPolicy, login, register, type RegistrationPolicy } from "@/api/auth";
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

/** 简单邮箱格式校验；最终以后端为准。 */
function looksLikeEmail(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim());
}

/**
 * 登录 / 注册页。
 *
 * 注册入口由后端公开的注册策略决定：关闭时不显示；review 模式提交后进入待审核。
 * 密码需要输入两次，但接口只接收一次，确认只在前端校验。
 */
export function LoginPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const signIn = useAuthStore((state) => state.signIn);

  const [mode, setMode] = useState<Mode>("login");
  const [policy, setPolicy] = useState<RegistrationPolicy | null>(null);
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [pendingName, setPendingName] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");

  /** 只接受站内跳转：直接信 next 参数会变成开放重定向。 */
  const next = (() => {
    const target = params.get("next");
    return target && target.startsWith("/") ? target : DEFAULT_NEXT;
  })();

  useEffect(() => {
    let alive = true;
    fetchRegistrationPolicy()
      .then((value) => {
        if (alive) {
          setPolicy(value);
        }
      })
      .catch(() => {
        if (alive) {
          setPolicy({ mode: "closed", bootstrap: false });
        }
      });
    return () => {
      alive = false;
    };
  }, []);

  const registrationOpen = policy !== null && policy.mode !== "closed";
  const registerMode = mode === "register" && registrationOpen;

  /** 切换登录 / 注册：密码不跨模式保留，避免已输入的密码被带到另一张表单。 */
  function switchMode(target: Mode) {
    setMode(target);
    setPassword("");
    setConfirmPassword("");
    setShowPassword(false);
    setError("");
  }

  /** 提交表单：按当前模式调登录或注册。 */
  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (registerMode) {
      if (!looksLikeEmail(email)) {
        setError("请填写正确的邮箱地址");
        return;
      }
      if (password.length < 8) {
        setError("密码至少 8 位");
        return;
      }
      if (password !== confirmPassword) {
        setError("两次输入的密码不一致");
        return;
      }
    }
    setPending(true);
    try {
      if (registerMode) {
        const outcome = await register(username, email, password, nickname);
        if (outcome.pending) {
          setPendingName(outcome.user.username);
          setUsername("");
          setEmail("");
          setPassword("");
          setConfirmPassword("");
          setNickname("");
          return;
        }
        signIn(outcome.token, outcome.user);
        toast.success("注册成功");
        navigate(outcome.user.must_change_password ? "/set-password" : next, { replace: true });
        return;
      }
      const session = await login(username, password);
      signIn(session.token, session.user);
      navigate(session.user.must_change_password ? "/set-password" : next, { replace: true });
    } catch (cause) {
      // 请求层已经弹过全局提示，这里只把原因留在表单里，方便对着改
      setError(cause instanceof ApiError ? cause.message : "请求失败，请稍后再试");
    } finally {
      setPending(false);
    }
  }

  if (pendingName !== "") {
    return (
      <div className="mx-auto flex w-full max-w-md flex-col gap-4">
        <Card>
          <CardHeader>
            <CardTitle className="text-[0.95rem]">等待管理员审核</CardTitle>
            <CardDescription className="text-[0.75rem]">
              账号 {pendingName}{" "}
              已提交，管理员通过前不能登录。没有邮件通知，请联系管理员或稍后重试。
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Button size="sm" variant="outline" onClick={() => setPendingName("")}>
              返回登录
            </Button>
          </CardContent>
        </Card>
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-md flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.95rem]">{registerMode ? "注册" : "登录"}</CardTitle>
          <CardDescription className="text-[0.75rem]">
            {registerMode
              ? policy?.mode === "review"
                ? "提交后需管理员审核，通过后即可登录"
                : "注册即登录"
              : "登录后访问需要身份的接口"}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {policy?.bootstrap && (
            <p className="mb-3 rounded-lg bg-status-warning/10 px-3 py-2 text-[0.75rem] text-foreground">
              首次部署：第一个注册的账号将成为超级管理员。
            </p>
          )}
          {policy !== null && policy.mode === "closed" && (
            <p className="mb-3 rounded-lg bg-muted px-3 py-2 text-[0.75rem] text-muted-foreground">
              管理员已关闭自助注册。需要账号请联系管理员开通。
            </p>
          )}
          {registrationOpen && (
            <div className="mb-3 flex gap-1 rounded-lg bg-muted p-1">
              <button
                type="button"
                className={`flex-1 rounded-md px-3 py-1.5 text-[0.78rem] ${
                  !registerMode ? "bg-card font-medium shadow-sm" : "text-muted-foreground"
                }`}
                onClick={() => switchMode("login")}
              >
                登录
              </button>
              <button
                type="button"
                className={`flex-1 rounded-md px-3 py-1.5 text-[0.78rem] ${
                  registerMode ? "bg-card font-medium shadow-sm" : "text-muted-foreground"
                }`}
                onClick={() => switchMode("register")}
              >
                注册
              </button>
            </div>
          )}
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

            {registerMode && (
              <>
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="email" className="text-[0.78rem]">
                    邮箱
                  </Label>
                  <Input
                    id="email"
                    name="email"
                    type="email"
                    autoComplete="email"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                    placeholder="name@example.com"
                    required
                  />
                  <p className="text-[0.7rem] text-muted-foreground">
                    邮箱只做格式与唯一性校验，本期不会发送验证邮件。
                  </p>
                </div>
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
              </>
            )}

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="password" className="text-[0.78rem]">
                密码{registerMode ? "（至少 8 位）" : ""}
              </Label>
              <div className="flex gap-2">
                <Input
                  id="password"
                  name="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete={registerMode ? "new-password" : "current-password"}
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  required
                />
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  aria-label={showPassword ? "隐藏密码" : "显示密码"}
                  title={showPassword ? "隐藏密码" : "显示密码"}
                  onClick={() => setShowPassword((value) => !value)}
                >
                  {showPassword ? <EyeOffIcon /> : <EyeIcon />}
                </Button>
              </div>
            </div>

            {registerMode && (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="confirm-password" className="text-[0.78rem]">
                  确认密码
                </Label>
                <Input
                  id="confirm-password"
                  name="confirm-password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  value={confirmPassword}
                  onChange={(event) => setConfirmPassword(event.target.value)}
                  required
                />
              </div>
            )}

            {error !== "" && (
              <p role="alert" className="text-[0.78rem] text-destructive">
                {error}
              </p>
            )}

            <div className="flex items-center gap-2">
              <Button type="submit" size="sm" disabled={pending}>
                {pending ? "提交中…" : registerMode ? "注册并登录" : "登录"}
              </Button>
              {registrationOpen && (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => switchMode(registerMode ? "login" : "register")}
                >
                  {registerMode ? "已有账号？登录" : "没有账号？注册"}
                </Button>
              )}
            </div>
          </form>
        </CardContent>
      </Card>

      <p className="text-center text-[0.75rem] text-muted-foreground">
        密码只用于本次请求，服务端只保存哈希。
        <Link className="ml-1 underline underline-offset-2" to="/status">
          去看运行状态
        </Link>
      </p>
    </div>
  );
}
