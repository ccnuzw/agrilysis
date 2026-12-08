import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { readFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";

/**
 * 版本号唯一真相是仓库根的 VERSION，由发版流程维护；前端不另存一份。
 *
 * 容器构建时构建上下文只有 web/，读不到上级目录，改用 Dockerfile 传进来的 APP_VERSION；
 * 两者都没有时退回 dev，不要为了一个版本号让构建失败。
 */
function readVersion(): string {
  const injected = process.env.APP_VERSION?.trim();
  if (injected) {
    return injected;
  }
  try {
    return readFileSync(new URL("../VERSION", import.meta.url), "utf8").trim();
  } catch {
    return "dev";
  }
}

const version = readVersion();

/**
 * Vite 配置：开发时把 /api 代理到后端，避免前端处理跨域。
 */
export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: {
    __APP_VERSION__: JSON.stringify(version),
  },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  build: {
    // 把第三方依赖按用途拆开：主包只留业务代码，依赖升级时用户不必重下整包。
    // 不拆的话，登录页、账号页这些懒加载页面一进来就把主包顶过 500kB 警告线。
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (id.includes("node_modules/motion")) return "motion";
          if (id.includes("node_modules/react")) return "react";
          if (
            id.includes("node_modules/axios") ||
            id.includes("node_modules/sonner") ||
            id.includes("node_modules/@base-ui")
          ) {
            return "vendor";
          }
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: process.env.VITE_PROXY_TARGET ?? "http://127.0.0.1:8080",
        changeOrigin: true,
      },
    },
  },
});
