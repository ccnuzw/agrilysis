import { create } from "zustand";

import type { AuthUser } from "@/api/auth";
import { clearToken, getToken, setToken } from "@/utils/auth-token";

/** 登录态。 */
interface AuthState {
  /** 当前访问令牌；为 null 表示未登录。 */
  token: string | null;
  /** 当前登录用户；页面刷新后需要重新拉一次。 */
  user: AuthUser | null;
  /** 登录成功后写入令牌与用户。 */
  signIn: (token: string, user: AuthUser) => void;
  /** 登出或令牌失效时清空登录态。 */
  signOut: () => void;
  /** 只更新用户信息（刷新页面后拉到资料时用）。 */
  setUser: (user: AuthUser) => void;
}

/**
 * 全局登录态。
 *
 * 令牌是唯一真源，存在 localStorage 里；zustand 里的 token 是它的内存镜像，
 * 这样刷新页面后仍记得登录过，组件也能同步渲染。
 */
export const useAuthStore = create<AuthState>()((set) => ({
  token: getToken(),
  user: null,
  signIn: (token, user) => {
    setToken(token);
    set({ token, user });
  },
  signOut: () => {
    clearToken();
    set({ token: null, user: null });
  },
  setUser: (user) => set({ user }),
}));
