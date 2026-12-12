# AgriLysis

> 农产品分析超级智能体。
> 英文全称：**Super Intelligent Analyzer for Agricultural Products**。
> 当前状态：**底座 + 账号与权限 + 模型供应商管理已就绪；首条业务垂直切片（玉米区域价差 → 采购决策，含一页纸回溯）已跑通**。
> 产品宪法与总体设计见 [产品宪法与总体设计](docs/design/产品宪法与总体设计/产品宪法与总体设计.md)（历史目标架构 [已取代](docs/design/目标架构/目标架构.md)），本轮设计见 [用户与登录](docs/design/用户与登录/用户与登录.md) 与 [模型供应商](docs/design/模型供应商/模型供应商.md)。

本仓以 yumi 全栈底座为起点复制而来，不带旧项目的 Git 历史、归档与运行时数据。
保留的是分层骨架、鉴权、迁移器、设计系统、规范与检查链；本轮补上角色与后台用户管理、
模型供应商（OpenAI / Anthropic 协议）与管理界面；农产品首条垂直切片（观测 → 区域价差 → 观点 → 采购决策 → 一页纸）已接入。

## 现在有什么

| 部分 | 内容 |
| --- | --- |
| 后端 | Go + Gin 分层骨架；GORM + PostgreSQL + Redis；自研 HS256 JWT + bcrypt；角色（超管/管理员/用户）、令牌吊销、登录限流；模型供应商（OpenAI / Anthropic 协议，含 tool calling）；农产品决策切片（双时间观测、区域价差指标、观点/决策与一页纸）；`/health` 存活、`/ready` 真探活 |
| 前端 | React 19 + Vite + Tailwind 4 + shadcn/ui + Motion；三层 token、清透胶囊外壳、登录/注册/个人页、用户管理、模型供应商与模型管理、决策工作台 |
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
bash scripts/dev.sh   # Docker 只跑 PostgreSQL/Redis；前端 :5173、后端 :8080
```

打开 **http://127.0.0.1:5173**。Ctrl-C 只停前后端，数据库容器保留；开发完要更新本地
Docker 全栈时跑 `bash scripts/dev.sh docker`。需要手动分步启动见 [docs/development.md](docs/development.md)。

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
| 产品宪法与总体设计（架构基线） | [产品宪法与总体设计](docs/design/产品宪法与总体设计/产品宪法与总体设计.md) |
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