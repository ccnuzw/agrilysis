import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { Skeleton } from "@/components/ui/skeleton";
import { useAuthStore } from "@/stores/auth";

/**
 * 受保护路由：没有令牌就回登录页，并带上原地址，登录后跳回来。
 *
 * 只在客户端挡一层；真正的权限判断必须在后端做 —— 前端这层是为了体验，不是安全边界。
 *
 * @param props.children 需要登录才能看的页面
 */
export function RequireAuth({ children }: { children: ReactNode }) {
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const { pathname } = useLocation();

  if (!token) {
    return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  }
  // 刷新后资料还没回来：先给骨架，避免把「未加载」误判成「不需要改密」。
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
  return children;
}
