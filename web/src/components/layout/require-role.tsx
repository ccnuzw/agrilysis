import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";

/**
 * 管理端路由：要求登录且具备指定角色。
 *
 * 真正的权限判断在后端；这里只负责不在界面上暴露进不去的入口。
 * 刷新页面时资料可能还没回来，先给骨架而不是直接判定无权限。
 */
export function RequireRole({ roles, children }: { roles: string[]; children: ReactNode }) {
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const { pathname } = useLocation();

  if (!token) {
    return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  }
  if (!user) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        <Skeleton className="h-6 w-40" />
        <Skeleton className="h-24 w-full" />
      </div>
    );
  }
  if (user.must_change_password && pathname !== "/set-password") {
    return <Navigate to="/set-password" replace />;
  }
  if (!roles.includes(user.role)) {
    return <Navigate to="/" replace />;
  }
  return children;
}
