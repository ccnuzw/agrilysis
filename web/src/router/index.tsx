import { lazy } from "react";
import { createBrowserRouter } from "react-router";

import { AppShell } from "@/components/layout/app-shell";
import { RequireAuth } from "@/components/layout/require-auth";
import { RequireRole } from "@/components/layout/require-role";

/** 页面按路由懒加载：首屏只加载当前页，业务页面变多后不会把首包撑大。 */
const OverviewPage = lazy(() =>
  import("@/pages/overview").then((m) => ({ default: m.OverviewPage })),
);
const DesignSystemPage = lazy(() =>
  import("@/pages/design-system").then((m) => ({ default: m.DesignSystemPage })),
);
const StatusPage = lazy(() => import("@/pages/status").then((m) => ({ default: m.StatusPage })));
const DecisionWorkbenchPage = lazy(() =>
  import("@/pages/decision-workbench").then((m) => ({ default: m.DecisionWorkbenchPage })),
);
const LoginPage = lazy(() => import("@/pages/login").then((m) => ({ default: m.LoginPage })));
const ProfilePage = lazy(() => import("@/pages/profile").then((m) => ({ default: m.ProfilePage })));
const SetPasswordPage = lazy(() =>
  import("@/pages/set-password").then((m) => ({ default: m.SetPasswordPage })),
);
const AdminUsersPage = lazy(() =>
  import("@/pages/admin/users").then((m) => ({ default: m.AdminUsersPage })),
);
const AdminUserDetailPage = lazy(() =>
  import("@/pages/admin/user-detail").then((m) => ({ default: m.AdminUserDetailPage })),
);
const AdminAuditPage = lazy(() =>
  import("@/pages/admin/audit").then((m) => ({ default: m.AdminAuditPage })),
);
const ModelProvidersPage = lazy(() =>
  import("@/pages/admin/models").then((m) => ({ default: m.ModelProvidersPage })),
);
const ModelProviderDetailPage = lazy(() =>
  import("@/pages/admin/model-provider-detail").then((m) => ({
    default: m.ModelProviderDetailPage,
  })),
);
const NotFoundPage = lazy(() =>
  import("@/pages/not-found").then((m) => ({ default: m.NotFoundPage })),
);

/**
 * 路由表。
 *
 * 新增页面时在 AppShell 的 NAV 里加一项，并在这里挂上；两处不一致会出现「菜单点了 404」。
 * 需要登录的页面用 `<RequireAuth>` 包起来 —— 但真正的权限判断始终在后端，前端这层只是体验。
 * 懒加载的 Suspense 兜底挂在外壳的内容区里（见 app-shell.tsx），页面不用各自包一层。
 */
export const router = createBrowserRouter([
  {
    path: "/",
    element: <AppShell />,
    children: [
      { index: true, element: <OverviewPage /> },
      { path: "design", element: <DesignSystemPage /> },
      { path: "status", element: <StatusPage /> },
      {
        path: "decision",
        element: (
          <RequireAuth>
            <DecisionWorkbenchPage />
          </RequireAuth>
        ),
      },
      { path: "login", element: <LoginPage /> },
      {
        path: "profile",
        element: (
          <RequireAuth>
            <ProfilePage />
          </RequireAuth>
        ),
      },
      {
        path: "set-password",
        element: (
          <RequireAuth>
            <SetPasswordPage />
          </RequireAuth>
        ),
      },
      {
        path: "admin/users",
        element: (
          <RequireRole roles={["admin", "super_admin"]}>
            <AdminUsersPage />
          </RequireRole>
        ),
      },
      {
        path: "admin/users/:id",
        element: (
          <RequireRole roles={["admin", "super_admin"]}>
            <AdminUserDetailPage />
          </RequireRole>
        ),
      },
      {
        path: "admin/audit",
        element: (
          <RequireRole roles={["super_admin"]}>
            <AdminAuditPage />
          </RequireRole>
        ),
      },
      {
        path: "admin/models",
        element: (
          <RequireRole roles={["admin", "super_admin"]}>
            <ModelProvidersPage />
          </RequireRole>
        ),
      },
      {
        path: "admin/models/:id",
        element: (
          <RequireRole roles={["admin", "super_admin"]}>
            <ModelProviderDetailPage />
          </RequireRole>
        ),
      },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
]);
