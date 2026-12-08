import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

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
  const { pathname } = useLocation();

  if (!token) {
    return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  }
  return children;
}
