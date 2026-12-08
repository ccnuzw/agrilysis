import { useEffect, useState } from "react";
import { useNavigate } from "react-router";

import { fetchProfile } from "@/api/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";

/** 资料加载状态。 */
type LoadState = "loading" | "ok" | "error";

/**
 * 账号页：展示当前登录用户，并演示一次「带令牌的请求」。
 *
 * 这个页面本身在受保护路由下，进得来就说明令牌有效；
 * 这里再拉一次资料，是为了验证请求层自动带 Authorization 这条链路。
 */
export function ProfilePage() {
  const navigate = useNavigate();
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const setUser = useAuthStore((state) => state.setUser);
  const signOut = useAuthStore((state) => state.signOut);

  const [state, setState] = useState<LoadState>(user ? "ok" : "loading");

  useEffect(() => {
    if (user) {
      return;
    }
    let alive = true;
    fetchProfile()
      .then((data) => {
        if (!alive) {
          return;
        }
        setUser(data);
        setState("ok");
      })
      .catch(() => {
        if (alive) {
          setState("error");
        }
      });
    // 卸载后不再 setState：请求可能比页面活得久
    return () => {
      alive = false;
    };
  }, [user, setUser]);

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
                <dt className="text-muted-foreground">用户 ID</dt>
                <dd className="font-mono tabular-nums">{user.id}</dd>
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

          <div className="flex items-center gap-2">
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
            {token === null && (
              <span className="text-[0.78rem] text-muted-foreground">当前没有有效令牌</span>
            )}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
