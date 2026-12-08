/**
 * 令牌的本地存取。
 *
 * 单独成文件是为了打断循环依赖：请求层要用令牌、登录态也要用令牌，
 * 但两边都不该互相 import。这里只碰 localStorage，不依赖任何模块。
 */

/** 令牌在 localStorage 里的键；改它要同步清理旧数据，否则老用户会带着失效令牌进来。 */
const TOKEN_KEY = "agrilysis.auth.token";

/**
 * 读取令牌。
 *
 * @returns 令牌；未登录或已登出时为 null
 */
export function getToken(): string | null {
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    // 隐私模式下 localStorage 可能不可写；此时按未登录处理，不做降级存储
    return null;
  }
}

/**
 * 写入令牌。
 *
 * @param token 后端签发的访问令牌
 */
export function setToken(token: string): void {
  try {
    window.localStorage.setItem(TOKEN_KEY, token);
  } catch {
    // 存不进去只影响「刷新后还记得」，本次会话仍可用内存里的登录态
  }
}

/** 清空令牌。登出与令牌失效时都调它。 */
export function clearToken(): void {
  try {
    window.localStorage.removeItem(TOKEN_KEY);
  } catch {
    // 同上：清不掉也不该让页面崩
  }
}
