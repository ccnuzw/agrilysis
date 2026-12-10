# 技能库

这里的技能分两类：**本仓库自研**的（针对 AgriLysis 定制）和**从 video-canvas 迁移**的（通用方法论，原样搬运）。

## 本仓库自研（改之前先想清楚，别覆盖）

| 技能 | 干什么 | 为什么不用上游的 |
| ---- | ------ | ---------------- |
| [ci-check](ci-check/SKILL.md) | 提交前对齐 CI，按报错修 | 上游版本写死 video-canvas 的四端结构与它的守卫，命令、端口、目录全对不上 |
| [ui-design](ui-design/SKILL.md) | 界面设计五步：信息层级 → 版式 → token → 动效 → 实测验收 | 上游版本场景写死「画布外壳、节点、连线、分镜」，且与这里的三层 token / V1–V12 标准不一致 |
| [release](release/SKILL.md) | 发版：全量检查 → CHANGELOG → VERSION → tag → 部署验证 → 回退 | 上游是 `video-canvas-release`，写死它的仓库、CHANGELOG 与发布流程 |

这三份是这一轮的落地成果，**升级技能时不要拿上游覆盖**。

技能目录内全部文件（含 data / scripts / references）由 `skills-lock.json` 锁住（sha256 聚合）；改任何文件后跑
`node scripts/skills-lock.mjs --write`，否则 `check.sh` 的「技能锁（G11）」和 CI 的 `meta` job 会拦。

## 技能与仓库硬规则的优先级

技能给的是通用方法论，**不是本仓库的契约**。冲突时按这个顺序：

1. 用户当前请求与已上线的行为契约。
2. 最近的 `AGENTS.md` 与 `docs/standards/`。
3. 技能里的默认建议。

具体到界面：技能推荐的配色、字体、间距、动效时长只能当**参考**，落地必须换成
`web/src/index.css` 的 token 与 `web/src/lib/motion.ts` 的常量（V1、V7）。技能里写了色值或数字，
不代表可以照抄进组件。

界面相关技能的边界：

| 技能 | 管什么 | 不管什么 |
| ---- | ------ | -------- |
| `design` | 做什么、用户流程、信息架构、方案比较 | 不画具体界面 |
| `ui-design` | 本仓库界面五步流程与验收 | 不替 `design` 定产品方向 |
| `design-system` | token 结构、组件规格、排版尺度 | 不直接出页面 |
| `ui-styling` | shadcn/ui + Tailwind 的实现做法 | 不覆盖 V1–V12 |
| `ui-ux-pro-max` | 风格、配色、字体、图表的参考库 | 不是本仓库的规则来源 |

当前没有对应业务面的技能先**备着、不删**：`write-swift`（没有 iOS）、`animate-expo`（没有 RN）、
`banner-design` / `brand` / `slides`（还没有营销物料与演示稿需求）。用到时再读，不要主动套用。

## 从 video-canvas 迁移（23 个，原样搬运）

来源：`.claude/skills/`（video-canvas 自研）+ `.agents/skills/`（第三方）。迁移时的上游 commit 见 [UPSTREAM.md](UPSTREAM.md)；
本仓库的 `skills-lock.json` 记录每个 SKILL.md 的 sha256 指纹，不记录上游版本。

**除了 `design`，其余 22 个内容未改**——只搬不改编，方便日后与上游对比同步。
`design` 做了改编（唯一一处），原因与改动点见下表。

### 设计系统与视觉

| 技能 | 什么时候用 |
| ---- | ---------- |
| [design](design/SKILL.md) | 研究驱动的产品/交互/信息架构设计：先调研、再逐题访谈收敛、最后出「可交互 HTML 演示 + Markdown 设计记录」。**已改编**：去掉 video-canvas 的场景与数据结构假设，改写为本仓库真实基线，并与 `ui-design` 双向划清边界（它管「做什么」，`ui-design` 管「怎么画」） |
| [design-system](design-system/SKILL.md) | 建/改设计系统：三层 token、组件规格、间距与排版尺度 |
| [ui-styling](ui-styling/SKILL.md) | 用 shadcn/ui + Tailwind 搭界面、配主题、做深色模式、可用组件（弹窗/表单/表格） |
| [ui-ux-pro-max](ui-ux-pro-max/SKILL.md) | UI/UX 综合智能：按产品类型查风格/配色/字体/堆栈建议（带 3MB 索引数据与生成脚本） |
| [apple-design](apple-design/SKILL.md) | 手势驱动界面、弹簧动效、物理感——Apple 那套做法的网页版 |
| [brand](brand/SKILL.md) | 品牌语气、视觉身份、信息框架、素材一致性 |
| [banner-design](banner-design/SKILL.md) | 横幅 / 社交图 / 首页 hero / 印刷物，多套艺术方向 |
| [slides](slides/SKILL.md) | 用 Chart.js + 设计 token 做 HTML 演示稿 |

### 动效

| 技能 | 什么时候用 |
| ---- | ---------- |
| [animate](animate/SKILL.md) | 从零挑一套动画：该不该动、什么目的、走哪条线程、用什么缓动 |
| [animate-expo](animate-expo/SKILL.md) | React Native / Expo 里的同一套决策 |
| [animation-performance](animation-performance/SKILL.md) | 把动画摁在帧预算内：只动合成属性、繁忙时让出主线程 |
| [animation-vocabulary](animation-vocabulary/SKILL.md) | 反向词典：把「弹一下那个感觉」翻译成准确的动效术语 |
| [find-animation-opportunities](find-animation-opportunities/SKILL.md) | 只读扫描：哪里该动却没动，并给出具体数值建议 |
| [improve-animations](improve-animations/SKILL.md) | 以资深动效顾问视角做审计，输出可执行的改造计划 |
| [review-animations](review-animations/SKILL.md) | 按高标准审动画代码，默认挑刺、不轻易放行 |
| [emil-design-eng](emil-design-eng/SKILL.md) | Emil Kowalski 的设计工程哲学：细节、组件、动画决策（其他动效技能的方法论源头） |

### 界面质量与交互

| 技能 | 什么时候用 |
| ---- | ---------- |
| [break-ui](break-ui/SKILL.md) | 用极端数据压测界面：超长名、断不开的邮箱、缺字段、海量条目、零条目 |
| [mobile-native](mobile-native/SKILL.md) | 让网页在手机上像原生应用：那几处 CSS 与 meta 标签 |
| [prototype](prototype/SKILL.md) | 同一块 UI 出多套真正不同的方案，带挑选器现场切换 |
| [pick-ui-library](pick-ui-library/SKILL.md) | 按任务选库：数字滚动、OTP 输入、图表、命令面板、虚拟滚动、拖拽 |
| [ask-sonner](ask-sonner/SKILL.md) | Sonner 提示库的正确用法（本仓库已在用 sonner） |

### 工程方法

| 技能 | 什么时候用 |
| ---- | ---------- |
| [architecture-engineer](architecture-engineer/SKILL.md) | 接到编码/修复/重构任务时：先摸清现状、调研成熟实现，再定可执行计划 |

### 备着，当前用不到

| 技能 | 备注 |
| ---- | ---- |
| [write-swift](write-swift/SKILL.md) | Swift 6 并发与现代写法。本仓库没有 iOS 端，等有了再用 |

## 没有迁移的 4 个（以及原因）

| 上游技能 | 原因 |
| -------- | ---- |
| `ci-check` | 本仓库已有一份定制的，见上表 |
| `ui-design` | 同上；上游版写死画布场景 |
| `agent-review` | 分析 video-canvas 自己的 Agent 运行记录（会话、工具调用、撤销），AgriLysis 没有 Agent 埋点，搬来只会去读不存在的日志 |
| `video-canvas-release` | 发版 video-canvas：改它的 CHANGELOG、推它的 tag。对 AgriLysis 是错的仓库 |

前两个是**有意替换**，后两个是**纯项目专用**。要补的话从 `~/Progame/video-canvas/.claude/skills/<name>` 复制即可。

## 重新同步上游

上游改了某个技能，单独覆盖一个就好（**不要整体覆盖**，会冲掉 ci-check 与 ui-design）：

```bash
SRC=~/Progame/video-canvas
cp -R "$SRC/.claude/skills/design-system" .claude/skills/design-system   # 自研的那批
cp -R "$SRC/.agents/skills/animate"        .claude/skills/animate         # 第三方那批
```

同步后跑一遍 `git status` 看清楚改了哪些文件，再提交。第三方技能的上游版本记在上游的 `skills-lock.json` 里。

**注意**：`design` 已改编，从上游覆盖会退回写死 video-canvas 的版本。要同步它，先看 diff 再把改编重新做一遍。

### `design` 改了哪几处

| 改了什么 | 为什么 |
| -------- | ------ |
| 重写 frontmatter `description` | 原来写死「为 video-canvas 做设计……画布、节点、导演分镜」，会抢走 `ui-design` 的触发；现在只认方向/流程/信息架构/方案比较，并显式把界面实现让给 `ui-design` |
| 标题、适用范围、设计面分类改成通用形态 | 本仓库业务未定，写死画布与分镜会误导设计方向 |
| 第 2 步的「项目基线」换成本仓库真实情况 | 原文写 Go 1.27、`canvas_projects`、`payload_json`、`revision` 乐观锁，全都不存在；留着会让 AI 把不存在的结构当现状 |
| 删除对 `/Users/Zhuanz/.codex/skills/grill-me/SKILL.md` 的引用 | 那是别人机器上的绝对路径，本机不存在；提问规则本来就内联在同一节，改成自带 |
| 竞品与依赖清单去掉视频/分镜专属项 | 换成通用类别（列表、编辑器、表格、图表、拖拽等） |
| `payload` / `revision` 措辞泛化为「数据结构 / 版本与并发控制」 | 不绑定某个项目的字段名 |
| **主文件名 `skill.md` → `SKILL.md`** | 它是 25 个技能里唯一的小写，其余都是大写；区分大小写的系统（Linux / 容器）会加载不到 |

## 让 WorkBuddy 自动发现

WorkBuddy 只扫 `~/.workbuddy/skills/` 与**当前工作区**的 `.workbuddy/skills/`，不扫 `.claude/skills/`。
本目录为了进版本库放在 `.claude/skills/`，同时用软链暴露给 WorkBuddy：

```bash
cd .workbuddy/skills && ln -s ../../.claude/skills/<name> <name>
```

`.workbuddy/` 已 gitignore，软链不进版本库；换机器时重建一次即可。

## 让 Codex 自动发现

Codex CLI 只扫 `.agents/skills`（和 `~/.agents/skills`），**不读 `.claude/skills`**；Claude Code 与 omp 反过来只认 `.claude/skills`。
本目录用一条软链把两种根接起来，仓库根已有 `.agents/skills -> ../.claude/skills`：

```bash
ln -s ../.claude/skills .agents/skills
```

这条软链**进版本库**，clone 后即生效（Windows 需开启 symlink 支持）。技能内容仍只存在于 `.claude/skills/`，
`skills-lock.json` 也仍只锁这一份，不要为 `.agents/` 另建锁——经软链改的仍是同一批文件，锁会照常拦住。
验证：`codex debug prompt-input` 的 skill roots 里应出现 `.../.claude/skills`，且 `## Available skills` 列出 `design` 等本仓技能。