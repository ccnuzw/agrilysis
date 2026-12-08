import { ThemeProvider } from "next-themes";
import { useEffect } from "react";
import { RouterProvider } from "react-router";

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

  return (
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <TooltipProvider>
        <RouterProvider router={router} />
        <Toaster position="bottom-right" />
      </TooltipProvider>
    </ThemeProvider>
  );
}
