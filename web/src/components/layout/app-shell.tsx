import {
  ActivityIcon,
  BotIcon,
  LayoutDashboardIcon,
  MenuIcon,
  MoreHorizontalIcon,
  PaletteIcon,
  ScrollTextIcon,
  UserRoundIcon,
  UsersIcon,
  XIcon,
} from "lucide-react";
import { useState, Suspense } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router";

import { ThemeSwitch } from "@/components/layout/theme-switch";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { version } from "@/constants/app";
import { cn } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";

/** 一级导航。新增页面时在这里加一项，侧栏与顶栏标题自动跟上。 */
const NAV = [
  { to: "/", label: "概览", icon: LayoutDashboardIcon },
  { to: "/decision", label: "决策工作台", icon: ActivityIcon },
  { to: "/design", label: "设计系统", icon: PaletteIcon },
  { to: "/status", label: "运行状态", icon: ActivityIcon },
  { to: "/profile", label: "账号", icon: UserRoundIcon },
] as const;

/** 只有管理员与超级管理员可见的导航。 */
const ADMIN_NAV = [
  { to: "/admin/users", label: "用户管理", icon: UsersIcon },
  { to: "/admin/models", label: "模型管理", icon: BotIcon },
] as const;

/** 只有超级管理员可见的导航。 */
const SUPER_ADMIN_NAV = [{ to: "/admin/audit", label: "操作审计", icon: ScrollTextIcon }] as const;

/** 侧栏用户卡片里的角色名；与用户管理页保持同一套中文。 */
function roleLabel(role: string): string {
  switch (role) {
    case "super_admin":
      return "超级管理员";
    case "admin":
      return "管理员";
    default:
      return "用户";
  }
}

/**
 * 应用外壳：左侧栏 + 顶栏 + 内容区。
 *
 * 768px 以下侧栏收进抽屉，内容区保持 min-w-0 防止长内容把布局撑破。
 */
export function AppShell() {
  const [navOpen, setNavOpen] = useState(false);
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const signOut = useAuthStore((state) => state.signOut);
  const role = useAuthStore((state) => state.user?.role);
  const showAdmin = role === "admin" || role === "super_admin";
  const showSuperAdmin = role === "super_admin";
  const navItems = showSuperAdmin
    ? [...NAV, ...ADMIN_NAV, ...SUPER_ADMIN_NAV]
    : showAdmin
      ? [...NAV, ...ADMIN_NAV]
      : NAV;
  const current =
    navItems.find((item) => pathname === item.to || pathname.startsWith(`${item.to}/`)) ??
    navItems[0];

  return (
    <div className="min-h-dvh bg-background md:flex">
      {/* 窄屏遮罩：点空白处关闭抽屉 */}
      {navOpen && (
        <button
          type="button"
          aria-label="关闭导航"
          className="fixed inset-0 z-30 bg-black/30 backdrop-blur-sm md:hidden"
          onClick={() => setNavOpen(false)}
        />
      )}

      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-40 flex w-60 flex-col border-r border-sidebar-border bg-sidebar",
          "transition-transform duration-200 ease-out md:sticky md:top-0 md:h-dvh md:shrink-0 md:self-start md:translate-x-0",
          navOpen ? "translate-x-0" : "-translate-x-full",
        )}
      >
        <div className="flex h-14 items-center justify-between gap-2 px-4">
          <div className="flex min-w-0 items-baseline gap-2">
            <span className="text-[0.95rem] font-semibold tracking-tight">AgriLysis</span>
            <span className="truncate text-[0.7rem] text-muted-foreground tabular-nums">
              v{version}
            </span>
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            className="md:hidden"
            aria-label="关闭导航"
            onClick={() => setNavOpen(false)}
          >
            <XIcon />
          </Button>
        </div>

        <nav className="flex flex-1 flex-col gap-0.5 px-2 py-2">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === "/"}
              onClick={() => setNavOpen(false)}
              className={({ isActive }) =>
                cn(
                  "group flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[0.8rem] outline-none",
                  "transition-colors duration-100",
                  isActive
                    ? "bg-sidebar-accent text-sidebar-accent-foreground font-medium"
                    : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground",
                )
              }
            >
              <item.icon className="size-4 shrink-0" />
              <span className="truncate">{item.label}</span>
            </NavLink>
          ))}
        </nav>

        <div className="px-3 py-3">
          {token !== null && (
            <div className="mb-2">
              {user ? (
                <div className="flex items-center gap-2 rounded-lg px-1.5 py-1.5 transition-colors hover:bg-sidebar-accent/60">
                  <span
                    aria-hidden
                    className="grid size-8 shrink-0 place-items-center rounded-full bg-primary text-[0.75rem] font-semibold text-primary-foreground"
                  >
                    {(user.nickname || user.username).slice(0, 1).toUpperCase()}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div
                      className="truncate text-[0.78rem] font-medium"
                      title={user.nickname || user.username}
                    >
                      {user.nickname || user.username}
                    </div>
                    <div className="truncate text-[0.68rem] text-muted-foreground">
                      {roleLabel(user.role)}
                    </div>
                  </div>
                  <DropdownMenu>
                    <DropdownMenuTrigger
                      render={
                        <Button
                          size="icon-xs"
                          variant="ghost"
                          aria-label="账号菜单"
                          title="账号菜单"
                        />
                      }
                    >
                      <MoreHorizontalIcon />
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" side="top" className="w-44">
                      <DropdownMenuItem onClick={() => navigate("/profile")}>
                        账号设置
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        className="text-destructive"
                        onClick={() => {
                          signOut();
                          navigate("/login", { replace: true });
                        }}
                      >
                        退出登录
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              ) : (
                <div className="flex items-center gap-2 px-1.5 py-1.5" aria-busy="true">
                  <span className="size-8 animate-pulse rounded-full bg-muted" />
                  <div className="flex-1 space-y-1">
                    <div className="h-2.5 w-20 animate-pulse rounded bg-muted" />
                    <div className="h-2 w-12 animate-pulse rounded bg-muted" />
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center gap-3 border-b border-border/70 bg-background/80 px-4 backdrop-blur-xl">
          <Button
            variant="ghost"
            size="icon-sm"
            className="md:hidden"
            aria-label="打开导航"
            onClick={() => setNavOpen(true)}
          >
            <MenuIcon />
          </Button>
          <div className="flex min-w-0 flex-1 items-center">
            <h1 className="min-w-0 truncate text-[0.9rem] font-medium">{current.label}</h1>
          </div>
          <ThemeSwitch />
        </header>

        <main className="min-w-0 flex-1 px-4 py-5 md:px-8 md:py-8">
          {/* 懒加载页面的统一兜底：放在外壳里，页面本身不用各自包 Suspense */}
          <Suspense fallback={<PageSkeleton />}>
            <Outlet />
          </Suspense>
        </main>
      </div>
    </div>
  );
}

/** 内容区骨架：与页面结构大致对齐，避免加载态跳动。 */
function PageSkeleton() {
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-3" aria-busy="true">
      <div className="h-5 w-40 animate-pulse rounded-md bg-muted" />
      <div className="h-3 w-64 animate-pulse rounded-md bg-muted" />
      <div className="mt-2 h-32 w-full animate-pulse rounded-xl bg-muted" />
    </div>
  );
}
