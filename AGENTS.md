# AGENTS.md — AgriLysis 仓库入口

本文件写给在本仓库写代码的 AI 编码助手和新加入的开发者。**「必须遵守的优先级」和「工作方式」两节是硬约束**，其余是索引。

仓库现状：**底座已初始化，首条业务垂直切片已落地**。`backend/` 有健康检查、就绪探活、数据库/缓存接入、迁移器、用户名密码鉴权，以及农产品决策切片（观测 → 指标 → 观点 → 决策 → 一页纸）；
`web/` 有设计系统（三层 token + 清透胶囊外壳）、请求层、登录/注册、状态页与决策工作台。
产品宪法与总体设计见 [docs/design/产品宪法与总体设计](docs/design/产品宪法与总体设计/产品宪法与总体设计.md)（历史目标架构 [已取代](docs/design/目标架构/目标架构.md)）；本仓从 yumi 底座复制，没有旧项目的历史与归档。

## 必须遵守的优先级

冲突时按这个顺序取上者：

1. 用户当前请求与已经上线的行为契约。
2. 目标目录最近的 `AGENTS.md`（`backend/AGENTS.md`、`web/AGENTS.md`）。
3. 本文件的全项目约定。
4. `docs/standards/` 的完整规范与 `docs/design/` 的设计决定。

## 规则索引

| 位置                                                         | 管什么                                                       |
| ------------------------------------------------------------ | ------------------------------------------------------------ |
| [backend/AGENTS.md](backend/AGENTS.md)                       | 后端分层、依赖方向、错误码、迁移、新增接口步骤清单            |
| [web/AGENTS.md](web/AGENTS.md)                               | 前端目录职责、API 层、状态与样式约定                          |
| [docs/standards/](docs/standards/README.md)                  | 完整规范：A 架构 / E 错误日志 / R 可读性 / U 复用 / T 测试 / G 工程化 / V UI 与交互 |
| [docs/deployment.md](docs/deployment.md)                     | 生产部署、升级、备份与回退                                   |
| [docs/design/](docs/design/README.md)                        | 设计记录（背景、决定、取舍、分期）                            |
| [docs/design/产品宪法与总体设计](docs/design/产品宪法与总体设计/产品宪法与总体设计.md) | 产品宪法与总体设计：三本账、双时间、头寸三态、决策权、工程红线 |
| [.claude/skills/ci-check/SKILL.md](.claude/skills/ci-check/SKILL.md) | 提交前对齐 CI 的完整修法                                      |
| [.claude/skills/ui-design/SKILL.md](.claude/skills/ui-design/SKILL.md) | 界面设计五步流程（信息层级 → 版式 → token → 动效 → 实测验收）  |

## 工作方式

- **先读现状，再动手**。改之前看目标文件、相邻实现和已有测试；不要凭印象假设结构。
- **TDD**：功能、修复、行为变化和重构，先写能复现需求或 bug 的**失败测试**，再实现，再重构。测试覆盖用户可观察行为、边界和业务错误。
- **只改当前任务需要的文件**。不覆盖、不回退别人未提交的改动；动手前先看 `git status`。
- **不顺手格式化无关文件**。只格式化自己改的文件，避免把别人的改动混进提交。
- **不把密钥、令牌、真实连接串、运行时数据写进仓库**。配置走 `configs/*.local.yaml`（已忽略）或 `APP_` 前缀环境变量。
- **产品行为、接口、配置项、用户可见文案变了，同步更新文档**（接口表、配置说明、设计记录的「状态」）。
- **规则按「可检查」写**：新增规范必须能说清由哪个 linter 或哪一步 review 检查；说不清就不要写成「必须」。

## 操作授权边界（硬约束）

**用户说「改」，不等于授权「提交、推送、开 PR、合并、部署、发版」。** 每个新任务都从最低授权开始，不继承上一轮授权。

| 用户说法 | 允许的动作 | 结束时状态 |
| --- | --- | --- |
| 看一下 / 为什么 / 分析 | 只读 | 不改文件 |
| 改一下 / 修复 / 优化 | 改文件 + 跑相关检查 | **未提交** |
| 提交 / commit | 本地 commit | 已提交，未推送 |
| 推送 / 开 PR | push + 创建 PR | 已开 PR，未合并 |
| 合并 / 合进去 | merge PR | 已合并 |
| 部署 / 上线 | 构建并启动 | 已部署 |
| 发版 / 打标签 | VERSION + tag + Release | 已发版 |

- **默认不执行**：`git commit`、`git push`、`gh pr create`、`gh pr merge`、`docker compose build/up`、`deploy.sh`、打 tag。
- **分支保护只限制「怎么进 master」，不意味着现在必须进 master**。改完可以留在工作区或本地分支。
- 有外部副作用的动作（提交、推送、PR、合并、部署、发版、删数据、轮换密钥）必须先得到明确指令；模糊的「按你的建议来」只授权改文件与验证，不授权发布。
- **不要为了「完成」自动补 PR/合并**。完成标准是：改完 + 相关检查通过；是否发布由用户决定。
- 不要每次跑 `check.sh --all`：按影响面选（`web`、`backend`、`skills`），`--all` 只用于发版或跨端大改。
- 交付报告必须包含三行：**改了什么 / 验证了什么 / 当前状态**（未提交、已提交未推送、已开 PR、已合并、已部署）。

## 格式与提交前检查

CI 经常因为格式 / lint 挂掉返工，下面几条是硬约束：

- **改完一个文件就格式化它**，不要攒到最后：Go 用 `cd backend && golangci-lint fmt <文件>`；前端用 `cd web && bun node_modules/oxfmt/bin/oxfmt <文件>`。
  前端**只用仓库自带的 oxfmt / oxlint**，不要用 prettier、eslint 或编辑器默认格式化。
- **编辑钩子会替你格式化**（`.claude/settings.json`）：AI 每 Edit / Write 完一个文件，`scripts/ai-hooks/format-on-edit.mjs`
  立刻用 CI 同一套工具格式化它，lint 报错以 exit 2 回给 AI 当场改。另有一道 `guard-git.mjs` 拦下
  `--no-verify` / `commit -n` / 把 `core.hooksPath` 指空这类绕过 pre-commit 的命令。
- **提交前跑 `bash scripts/check.sh`**（`--fix` 先自动格式化，`SKIP_TESTS=1` 跳过测试，可指定 `web` / `backend`），
  它按改动范围执行和 `.github/workflows/ci.yml` 相同的检查。全部通过再提交。
- **改技能要更新锁**：改 `.claude/skills` 下任何文件（含 data / scripts / references），同一提交里跑 `node scripts/skills-lock.mjs --write`，
  否则「技能锁（G11）」和 CI 的 `meta` job 会拦。
- **不许跳过 git 钩子**：不用 `--no-verify`、`git commit -n`，不把 `core.hooksPath` 指空。钩子报什么修什么；确认是钩子本身坏了就停下来告诉用户。
- **写 Go 就按限额写**：函数 ≤ 80 行、≤ 50 条语句、认知复杂度 ≤ 20。超了就拆函数，不加 `//nolint` 糊过去。
- **界面改完要实测**：`node scripts/ui-check.mjs` 量对比度、断行、溢出（三档宽度 × 亮暗两套），
  绿灯也要把报告里的「设计截断」逐条判断该不该截。见 [07-UI与交互](docs/standards/07-UI与交互.md)。
- **开发期不改 `CHANGELOG.md` 和 `VERSION`**，它们由发版流程维护，见 [CONTRIBUTING.md](CONTRIBUTING.md#版本日志changelog)。

## 关键架构记忆

- 后端分层链路：`router → middleware → handler → service → repository / cache → PostgreSQL / Redis`，依赖单向下行，由 `depguard` 卡死。
- 依赖只在 `backend/internal/initialize/app.go` 手动组装，**不引入 DI 框架、不做包级可变单例**。
- HTTP 响应只走 `internal/pkg/response` 的 `OK / OKPage / Fail`，handler 里不出现 `c.JSON`。
- 业务错误只在 service 产生，且必须是 `internal/pkg/errcode` 的类型；已发布的错误码数值不改。
- 数据库结构只由 `backend/migrations/` 的 SQL 决定，**只向前**：已发布的迁移文件不改、不删、不改名；删列改名按 Expand–Contract 分两个版本做。
- 前端通过 HTTP 读写资源；异步与推送方式以 [产品宪法与总体设计](docs/design/产品宪法与总体设计/产品宪法与总体设计.md) 为准，未定前不要各入口自己轮询。
- 鉴权：注册/登录签发自研 HS256 JWT；受保护接口一律挂在 `router` 的 authed 分组下，业务查询必须带 `user_id`。
- 农产品数据的来源、抓取时间、地区、单位、品种必须一起入库；LLM 只通过工具取数，不直连数据库。
- `/health` 是存活探针（不碰依赖），`/ready` 是就绪探针（真 ping 数据库与缓存，失败返回 503 + `10008`）。
- 界面颜色只来自 token（`web/src/index.css` 是唯一定义处），动效参数只来自 `web/src/lib/motion.ts`；
  组件里写色值字面量或动效数字会分别被「色值守卫（V1）」「动效守卫（V7）」打回。
- 版本契约：`VERSION`、`CHANGELOG.md` 最新段落、`v*` 标签三者一致，CI 校验。

## 交付时说什么

给出：**改了什么**（文件 + 一句话）、**跑了哪些验证命令及结果**、**没跑成的检查及原因与替代验证**。
不要只说「已完成」；不要用「应该没问题」代替实际运行结果。
