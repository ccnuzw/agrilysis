# AGENTS.md — web

写给在本目录写代码的 AI 助手与新同学。前端代码风格见 [docs/coding-standards.md](docs/coding-standards.md)，
界面设计硬规则见 [docs/standards/07-UI与交互.md](../docs/standards/07-UI与交互.md)（V1–V12），
做界面的流程见 [.claude/skills/ui-design/SKILL.md](../.claude/skills/ui-design/SKILL.md)。

## 技术栈

- React 19 + TypeScript（严格模式，`noUncheckedIndexedAccess` 已开）
- Vite 8（开发服务器、`/api` 代理到后端）+ react-router（路由级 `lazy()` 分包）
- Tailwind CSS 4 + shadcn/ui（`base-nova` 风格，Base UI 底座）+ lucide 图标
- Motion（动效常量集中在 `src/lib/motion.ts`）、zustand（暂无 store，需要时用）
- axios 封装在 `src/utils/requests.ts`；next-themes 管主题
- oxlint + oxfmt：**只用仓库自带的这两个**，不要用 prettier、eslint 或编辑器默认格式化
- bun test 跑单元测试

**颜色只来自 `src/index.css` 的 token 层，动效参数只来自 `src/lib/motion.ts`** —— 写死会被 `scripts/check.sh` 的守卫打回。

## 目录职责

```text
web/
├── src/
│   ├── api/            # 请求函数与类型，按模块一文件（api/health.ts）
│   ├── pages/          # 页面（overview / design-system / status / not-found）
│   ├── components/
│   │   ├── ui/         # shadcn CLI 生成，不手写；生成后可改样式
│   │   ├── chrome/      # 清透胶囊基础件（ChromePill / ChromeButton / ChromeSegment）
│   │   └── layout/     # 应用外壳（侧栏 + 顶栏 + 抽屉）、主题开关
│   ├── router/         # createBrowserRouter + 路由级懒加载
│   ├── constants/      # 常量（版本号等）
│   ├── lib/            # utils（cn）、motion（动效常量）
│   ├── utils/          # 请求层（requests / api-error）、令牌存取（auth-token）
│   ├── stores/         # zustand 全局状态（auth：登录态与用户）
│   ├── tests/          # 测试，目录结构与 src 一致
│   ├── index.css       # 三层 token 的唯一真源
│   ├── App.tsx         # Provider 组装
│   └── main.tsx        # 挂载入口
├── nginx.conf          # 生产：SPA 回退 + 静态缓存 + /api 反代
├── Dockerfile          # bun 构建 → nginx 托管
└── docs/coding-standards.md
```

**异步与推送只走 `src/utils/sse.ts` + `src/api/long-task.ts`**（长任务轮询、断线续传、鉴权失效联动）。
SSE 在空行确认事件与续传 ID，空 `id` 清除旧续传 ID，`done` 结束订阅；断连时丢弃未结束的事件。
后端 `/tasks` 路由落地前，这两个模块没有页面调用点；各入口也不得自己轮询。

## 硬性规则

1. **接口调用只放 `src/api/`**，页面与组件不直接 `fetch`。
2. **后端原始结构不进入页面**：在 API 层做 `mapXxx` 转换，页面只拿前端结构。
3. **错误提示统一封装在请求层**；页面只有在「失败后要做额外逻辑」时才 `catch`，且不重复弹提示。
4. **类型不给 `any`、不用 `@ts-ignore`**。确实需要放宽时先改类型定义。
5. **组件里的状态与副作用保持最小**：能由 props 推导的就不要另存一份。
6. **不写死文案里的数字**：版本号、条数、时间都从数据来。
7. **注释用多行 JSDoc**，写「是什么、为什么」，不写「怎么做」；导出函数、类型、每个字段都要有注释。
8. **测试放 `src/tests/`**，纯函数与转换逻辑必须有测试。
9. **令牌由请求层统一带**：业务代码不手拼 `Authorization`；令牌失效（业务码 `10002`）时请求层会清令牌并广播事件，
   由 `App` 清登录态、`RequireAuth` 跳回登录页。页面不要自己写跳转逻辑。
10. **只有 token 层能出现色值**：组件与页面用语义类（`bg-card`、`text-muted-foreground`），
    不写 `#hex` / `rgb()` / `oklch()` / `bg-[#xxx]`（V1）。缺 token 时在 `:root` 与 `.dark` 各补一对（V2）。
11. **动效参数只引用 `@/lib/motion`**（`DURATION` / `EASE_OUT` / `SPRING` / `TAP`），不写数字；只动 `transform` 与 `opacity`（V7、V8）。
12. **数值不换行、标签不截断**：数值 `whitespace-nowrap overflow-hidden text-ellipsis`，中文标签 `word-break: keep-all`，
    禁用 `overflow-wrap: anywhere`（V4）。
13. **接接口的区块三态齐全**：加载（骨架）/ 空 / 错误，错误态要给下一步动作（V11）。

## 提交前

```bash
cd web && bun run format:check && bun run typecheck && bun run lint && bun test && bun run build
```

或直接在仓库根跑 `bash scripts/check.sh web`（含色值守卫与动效守卫）。

界面改动还要实测：

```bash
node scripts/ui-check.mjs        # 对比度 / 断行 / 溢出，375 / 768 / 1280 三档 × 亮暗两套
```

CI 的 `ui` job 会跑同一脚本；本地跑不过的，推上去同样会红。

- 改完一个文件就格式化它：`bun node_modules/oxfmt/bin/oxfmt <文件>`。
- `BUN_OPTIONS` 里带 `--preload` 时 `bun run <脚本>` 会只打印帮助并返回 0（假通过），跑脚本前先 `unset BUN_OPTIONS`。

## 其他

- 中文文案用简体中文，标点用中文标点；代码标识符用英文。
- 新增依赖前先确认必要性（标准库 / 现有依赖能不能做）。
- 提交信息用 Conventional Commits，scope 用 `web`：`feat(web): 增加任务列表页`。
