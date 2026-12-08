# AgriLysis

> 农产品分析超级智能体。
> 英文全称：**Super Intelligent Analyzer for Agricultural Products**。
> 当前状态：**底座 + 账号与权限 + LLM 供应商管理已就绪，农产品分析业务尚未开始**。
> 目标架构见 [docs/design/目标架构](docs/design/目标架构/目标架构.md)，本轮设计见 [用户与登录](docs/design/用户与登录/用户与登录.md) 与 [LLM 供应商](docs/design/LLM供应商/LLM供应商.md)。

本仓以 yumi 全栈底座为起点复制而来，不带旧项目的 Git 历史、归档与运行时数据。
保留的是分层骨架、鉴权、迁移器、设计系统、规范与检查链；本轮补上角色与后台用户管理、
LLM Provider（OpenAI / Anthropic）与管理界面；农产品分析业务尚未接入。

## 现在有什么

| 部分 | 内容 |
| --- | --- |
| 后端 | Go + Gin 分层骨架；GORM + PostgreSQL + Redis；自研 HS256 JWT + bcrypt；角色（超管/管理员/用户）、令牌吊销、登录限流；LLM Provider（OpenAI / Anthropic，含 tool calling）；`/health` 存活、`/ready` 真探活 |
| 前端 | React 19 + Vite + Tailwind 4 + shadcn/ui + Motion；三层 token、清透胶囊外壳、登录/注册/个人页、用户管理、LLM 供应商管理 |
| 数据 | 自研迁移器（内嵌 SQL、advisory lock、checksum 防改） |
| 部署 | Docker Compose（pg/redis/backend/web）+ 部署/升级/备份/回退脚本 |
| 规范 | [docs/standards](docs/standards/README.md)：七篇，规则编号 A / E / R / U / T / G / V |
| 检查链 | [scripts/check.sh](scripts/check.sh) + git hook + GitHub Actions + 技能锁 |
| 发版契约 | `VERSION` + `CHANGELOG.md` + `v*` tag 三者一致，CI 校验 |

## 命名约定

| 位置 | 值 |
| --- | --- |
| 产品名 | `AgriLysis` |
| 仓库 / 二进制 / 数据库 | `agrilysis` |
| Web 包名 | `@agrilysis/web` |
| Go module | `github.com/ccnuzw/agrilysis`（import 与 ldflags 注入都用此全路径） |
| Docker 镜像 | `agrilysis-backend`、`agrilysis-web` |

仓库地址：[github.com/ccnuzw/agrilysis](https://github.com/ccnuzw/agrilysis)。默认分支为 `master`。

## 环境要求

| 项 | 版本 | 说明 |
| --- | --- | --- |
| Go | 1.26+ | 模块声明 `go 1.26` |
| Bun | 1.4+ | 前端包管理与测试运行器 |
| Node | 22+ | 仅部分工具链需要；`bun` 为主 |
| Docker | 29+ | 起 PostgreSQL / Redis；生产编排也用 Docker Compose |

## 快速开始

```bash
# 1. 起依赖（PostgreSQL:15432 / Redis:16380）
cd backend && make db-up

# 2. 后端：http://127.0.0.1:8080/health
cd backend && make run

# 3. 前端：http://127.0.0.1:5173（/api 代理到 :8080）
cd web && bun install && bun run dev
```

本地登录需要数据库；未配置 `database.dsn` 时鉴权路由不注册，`/health` 仍可用。

## 提交前

```bash
bash scripts/check.sh          # 按改动自动选端；迁移冒烟默认跳过
DB_SMOKE=1 bash scripts/check.sh backend   # 有可连的库时补跑迁移 up x2 + status
bash scripts/check.sh --fix    # 先自动格式化再检查
bash scripts/install-hooks.sh  # 装一次 git hook
```

界面改动另跑 `node scripts/ui-check.mjs`（CI 的 `ui` job 会跑同一脚本）。

## 文档

| 内容 | 文档 |
| --- | --- |
| 给编码助手的入口与优先级 | [AGENTS.md](AGENTS.md) |
| 目标架构与边界 | [docs/design/目标架构](docs/design/目标架构/目标架构.md) |
| 环境、目录、常见任务 | [docs/development.md](docs/development.md) |
| 部署、升级、备份与回退 | [docs/deployment.md](docs/deployment.md) |
| 代码规范 | [docs/standards/](docs/standards/README.md) |
| 贡献、提交信息、PR、发版 | [CONTRIBUTING.md](CONTRIBUTING.md) |
| 设计记录 | [docs/design/](docs/design/README.md) |

## 底座来源

- 工程底座：yumi（本地仓库）。
- 技术选型与规范参照：[video-canvas](https://github.com/zaylora/video-canvas)（连镜），针对性减负，保留提交前硬门禁。
- 新仓 Git 历史从第一次提交开始，不继承 yumi 历史。

## 许可

本项目原创代码以 [Apache License 2.0](LICENSE) 发布，版权声明见 [NOTICE](NOTICE)。
第三方技能、字体、图标与依赖不适用该许可证，见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。