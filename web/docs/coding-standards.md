# 前端代码规范

适用于 `web/`。读者是开发者与 AI 编码助手。硬性规则的精简版在 [AGENTS.md](../AGENTS.md)。

## 1. 注释

- 一律用多行 JSDoc 块注释，不用 `//` 写说明：

  ```ts
  /**
   * 说明
   * @param xxx 参数说明
   * @returns 返回值说明
   */
  ```

- **导出函数**都要有 JSDoc，写清 `@param` / `@returns`；没有返回值只写 `@param`。
- **类型注释**：每个 `interface` / `type` 的每个字段都要有 `/** */` 注释；有单位、取值含义、特殊约定时必须写明。
- 注释写「是什么、为什么」，不写「怎么做」；行内 `//` 只用于解释不显然的代码（如卸载时取消 setState）。

## 2. API 层

- 目录：`src/api/<模块>/index.ts` 放请求函数，`type.d.ts` 放类型。
- 请求统一走 `src/utils/requests.ts` 的封装（接入第一个业务模块时建），不直接在工作区里散写 `fetch`。
- 后端原始结构命名为 `BackendXxx`，保持 snake_case；前端结构用 camelCase。
- **转换只在 API 层做**（`mapXxx`），页面和组件不接触后端原始结构。
- 后端用 `0` 表示「没有该维度」的字段，前端统一转成 `null`。
- 列表接口对后端可能返回的 `null` 兜底（`?? []`）。
- **不手拼 `Authorization`**：令牌由 `src/utils/requests.ts` 的请求拦截器统一带上。
- 令牌失效（业务码 `10002`）由请求层清本地令牌并广播 `UNAUTHORIZED_EVENT`，
  `App` 监听后清登录态，`RequireAuth` 把页面送回登录页；业务页面不各写一套跳转。

## 3. 错误处理

- 请求失败的统一提示封装在请求层（全局 toast），业务代码不重复弹提示。
- 只有失败后需要**额外逻辑**时才 `catch`：409 后重拉详情、失败后回退到兜底状态、把错误翻译成面板内提示。
  这时全局提示照常，`catch` 里只处理状态。
- 只需要恢复 loading 时用 `try/finally`，不写空 `catch`。

## 4. 类型

- `strict: true`、`noUncheckedIndexedAccess: true` 已开，不要关。
- 不用 `any`、不用 `@ts-ignore`；确实需要放宽时先改类型定义并在 PR 里说明。
- 纯类型导入用 `import type`。
- 联合类型每个分支、每个字段都要注释（见第 1 节）。

## 5. 组件

- `src/components/ui/` 下的通用组件由 shadcn CLI 生成，**不手写**；生成后允许改样式与封装。
- 业务组件放 `src/components/<领域>/`，不放 `ui/`。
- 组件只做「展示 + 交互编排」，业务规则放 `src/utils/` 或 API 层。
- 状态最小化：能由 props 推导的不要另存一份；派生值用计算而不是 `useEffect + setState`。
- 副作用必须带清理（取消请求、清定时器），避免卸载后 `setState`。

## 6. 样式与视觉

**硬规则的完整版在 [docs/standards/07-UI与交互.md](../../docs/standards/07-UI与交互.md)（V1–V12）**，这里只列要点：

- 样式一律走 Tailwind 类名，不写内联 `style`（tags 动态值除外，如 `style={{ width: pct }}`）。
- 颜色只来自 token：语义类（`bg-card`、`text-muted-foreground`）或组件 token（`bg-chrome`、`ring-chrome-border`）。
  **组件里不写色值字面量**，缺 token 时在 `index.css` 的 `:root` 与 `.dark` 各补一对（V1、V2）。
- 圆角用 `--radius-*` 派生值（`rounded-lg` / `rounded-full`），不要写 `rounded-[13px]`。
- 数值字号、间距用 `clamp()` 或 token，避免在窄容器里被放大。
- 动效参数一律引用 `@/lib/motion`（`DURATION` / `EASE_OUT` / `SPRING` / `TAP`），不写数字（V7）；
  只动 `transform` 与 `opacity`（V8）。
- 断行与截断分开处理：数值 `whitespace-nowrap overflow-hidden text-ellipsis`，中文标签 `break-all` 一律不用（V4）。
- 多列栅格写 `minmax(0, 1fr)`（V6）。
- **不加操作说明小字**：界面自己会说话，不要写「拖动可排序」「点击这里继续」。
  保留必要的 `title` 悬停提示、禁用原因、错误原因（V12）。
- 每个接接口的区块都要有加载 / 空 / 错误三态，错误态给出下一步动作（V11）。

## 7. 测试

- 测试放 `src/tests/`，目录结构与 `src` 一致。
- 纯函数、数据转换、状态推导**必须有测试**；组件渲染测试按需加。
- 用 `bun:test`（`describe` / `test` / `expect`），不引 jest / vitest。
- 断言写具体值，不用「不为空」这种弱断言。

## 8. 格式化与检查

- 一条命令跑全套：`bash scripts/check.sh web`（含格式、类型、lint、测试、构建，以及「色值守卫」与「动效守卫」）。
- 视觉问题要实测：`node scripts/ui-check.mjs`（起好 dev server 后跑），量对比度、断行、溢出，三档宽度各一遍。
- 只用仓库自带的 **oxfmt / oxlint**：`bun run format`、`bun run format:check`、`bun run lint`。
- 不要用 prettier、eslint 或编辑器默认格式化——会把无关代码改成另一种风格，PR 里全是噪音。
- 配置在 `.oxfmtrc.json`，改风格先改配置，不要靠手工对齐。
- `BUN_OPTIONS` 带 `--preload` 时 `bun run <脚本>` 会假通过（只打印帮助返回 0），跑之前先 `unset BUN_OPTIONS`。
