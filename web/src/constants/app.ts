/**
 * 前端展示用的版本号。
 *
 * 构建期从仓库根的 VERSION 注入（见 vite.config.ts 的 define），前端不另存一份，
 * 避免和发版契约里的版本号漂移。
 */
export const version = __APP_VERSION__;
