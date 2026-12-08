import { ThemeProvider } from "next-themes";
import { useEffect } from "react";
import { RouterProvider } from "react-router";

import { fetchProfile } from "@/api/auth";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { router } from "@/router";
import { useAuthStore } from "@/stores/auth";
import { UNAUTHORIZED_EVENT } from "@/utils/requests";

/**
 * 应用根：主题、提示、悬浮说明三个全局能力 + 令牌失效的统一处理都在这里挂载。
 *
 * 顺序有依赖：Toaster 读主题，必须在 ThemeProvider 内。
 */
export function App() {
  const signOut = useAuthStore((state) => state.signOut);
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const setUser = useAuthStore((state) => state.setUser);

  // 请求层发现令牌失效时只广播事件，由这里清登录态：
  // 这样请求层不必知道路由与 store，也就不会和它们形成循环依赖。
  useEffect(() => {
    const onUnauthorized = () => {
      signOut();
    };
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => {
      window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    };
  }, [signOut]);

  // 刷新页面后只有令牌、没有用户：拉一次资料，角色才能决定管理端入口是否显示。
  useEffect(() => {
    if (!token || user) {
      return;
    }
    let alive = true;
    fetchProfile()
      .then((profile) => {
        if (alive) {
          setUser(profile);
        }
      })
      .catch(() => {
        // 请求层已经处理 10002（清令牌并广播）；这里不再重复跳转。
      });
    return () => {
      alive = false;
    };
  }, [token, user, setUser]);

  return (
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <TooltipProvider>
        <RouterProvider router={router} />
        <Toaster position="bottom-right" />
      </TooltipProvider>
    </ThemeProvider>
  );
}
