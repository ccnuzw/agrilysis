# 开发指南

面向本仓库的开发者与 AI 编码助手：环境搭建、整体架构、目录职责、提交前检查。部署与使用见根目录 [README](../README.md)。

## 环境要求

| 方式       | 需要                                                       |
| ---------- | ---------------------------------------------------------- |
| 本地开发   | Go 1.26+、Bun 1.4+、Node 22+；起数据库时再加 Docker         |
| Docker     | Docker（含 Compose v2）                                     |

本机已验证版本：Go 1.26.4、Bun 1.4.3、Node 22.23.4、Docker 29.9.3。

## 本地开发

日常只需要一条命令：

```bash
bash scripts/dev.sh
```

它会：

1. 用 Docker 起 **PostgreSQL :15432 / Redis :16380**（只起依赖，不起应用容器）；
2. 在宿主机跑后端 **:8080**，启动时自动执行未跑过的迁移；
3. 在宿主机跑前端 **:5173**，`/api` 代理到 `:8080`，前端 HMR 自动生效。

打开 **http://127.0.0.1:5173**。Ctrl-C 只停前后端，数据库容器保留。

```bash
bash scripts/dev.sh status   # 查看端口、健康检查与 Docker 依赖
bash scripts/dev.sh stop     # 停本脚本启动的前后端（复用的后端不动）
bash scripts/dev.sh docker   # 一次性重建并更新本地 Docker 全栈
```

- 日志：`backend/tmp/dev-backend.log`、`web/tmp/dev-web.log`。
- 前端 HMR 自动生效；Go / 迁移 / 配置改动由内置轮询检测，自动重新编译并重启后端（默认 1s 轮询）。
- 想关闭后端自动重载用 `DEV_WATCH=0`；调轮询间隔用 `DEV_WATCH_INTERVAL=2`。
- 端口被其他项目占用时用 `DEV_BACKEND_PORT=8081 DEV_WEB_PORT=5174 bash scripts/dev.sh`。
  变量统一加 `DEV_` 前缀，避免被其他项目的 `WEB_PORT` / `PORT` 影响。
- 如果 `:8080` 已经有本项目的健康后端，脚本会直接复用；旧后端（没有 `/admin/model-providers`）会被拒绝并提示换端口。
- 首次运行生成的鉴权密钥在 `backend/tmp/dev-auth-secret`（已忽略），重启后端不会让所有令牌失效。

`docker` 子命令用于“开发完一次性更新本地 Docker”：重建 `web` / `backend` 镜像并重启
`docker-compose.yml` 全栈，数据库迁移由后端启动时自动执行。页面地址取 `.env` 的 `WEB_PORT`。
注意它用的是 `docker-compose.yml` 自带的数据库，不是开发库 `:15432`；两者数据不会自动同步。

### 手动启动（脚本不适用时）

```bash
# 依赖
docker compose -f docker-compose.dev.yml up -d   # PostgreSQL:15432 / Redis:16380
# 或 cd backend && make db-up

# 后端：127.0.0.1:8080
cd backend
cp configs/config.example.yaml configs/config.local.yaml   # 填 database.dsn 与 redis.addr
make run

# 前端：127.0.0.1:5173，/api 代理到 :8080
cd web
bun install
bun run dev
```

配置规则：`backend/configs/config.local.yaml` 优先于 `config.example.yaml`（前者已 gitignore）；
每个配置项都能用环境变量覆盖，规则是 `APP_` 前缀加大写的配置路径，例如 `APP_SERVER_PORT=9000`、`APP_DATABASE_DSN=...`。

## 架构

```mermaid
flowchart LR
  B[浏览器] -->|HTTP| W["web<br/>React 19 + Vite"]
  W -->|"/api 代理"| S["backend<br/>Go + Gin"]
  S --> P[("PostgreSQL 16")]
  S --> R[("Redis 7")]
  S -. 业务接入后 .-> K["worker<br/>异步任务"]
  K -. 状态推送 .-> S
```

当前已打通「浏览器 → web → backend → PostgreSQL / Redis」：`/health` 是存活探针，`/ready` 会真的去 ping 数据库与缓存；鉴权接口已可用。
首条业务切片（观测录入 → 区域价差指标 → 观点/决策 → 一页纸）已接入，设计见 [首条垂直切片](design/首条垂直切片/首条垂直切片.md)。数据接入、Agent、后台任务与推送仍按产品宪法分期推进；异步与推送方式未定前，各入口不要自己轮询。

- **请求链路**：`router → middleware → handler → service → repository / cache`，依赖单向下行，由 `depguard` 检查。
- **依赖组装**：只在 `internal/initialize/app.go` 手动组装，不引入 DI 框架。
- **统一响应**：`internal/pkg/response` 的 `OK / OKPage / Fail`；业务错误用 `internal/pkg/errcode` 的类型。
- **迁移**：结构只由 `backend/migrations/*.sql` 决定，服务启动时执行未跑过的文件并记录在 `schema_migrations`；**只向前**。
- **前端**：资源读写走 HTTP；异步任务的状态同步方式以产品宪法为准，未定前入口不自己轮询。

### 技术栈

| 层     | 已落地                                                          | 业务接入时按需加                       |
| ------ | --------------------------------------------------------------- | -------------------------------------- |
| 前端   | React 19 · TypeScript · Vite · Tailwind CSS 4 · shadcn/ui（base-nova）· Motion · zustand · axios 封装 · oxfmt / oxlint · bun test | lucide 之外的新图标库 · 表格 / 虚拟滚动 |
| 后端   | Go 1.26 · Gin · Viper · `log/slog` · GORM + PostgreSQL · go-redis · 自研迁移器 · 自研 HS256 JWT + bcrypt · 标准库 `testing` | validator · worker |
| 存储   | PostgreSQL 16（连接池 + 迁移）· Redis 7（未启用时降级）          | S3 兼容对象存储 |
| 部署   | Docker Compose（dev：postgres / redis）                          | 生产镜像 · 一键 deploy / update · 升级备份回退 |
| 工程   | golangci-lint v2 · oxfmt / oxlint · git hook · GitHub Actions    | pre-commit（可选）                     |

几处与常见模板不同的选择，理由写在这里免得被当成疏漏：

- **日志用标准库 `log/slog`，不用 Zap**：结构化日志、JSON handler、`Level` 过滤都是内置的，少一个依赖少一处版本漂移。需要日志切割时再引 lumberjack，只加在 `pkg/logger` 一处。
- **迁移自己写，不用 golang-migrate / goose**：需要的能力就四条——内嵌 SQL、advisory lock 串行、checksum 防改、`lock_timeout` 防卡死；引一个工具还要多一套 CLI 和版本约定。执行器在 `internal/migration`，约 400 行。
- **GORM 的 SQL 日志接进 slog**（`internal/pkg/gormlog`）：否则线上会同时有两种日志格式、两种级别，`request_id` 对不上。
- **`/health` 与 `/ready` 分开**：进程活着不代表能干活，依赖挂了要摘流量而不是重启进程。

## 目录结构

```text
agrilysis/
├── backend/                 # Go 后端
│   ├── cmd/server/           # 入口：加载配置、初始化、启动、优雅退出
│   ├── configs/              # 配置样例；*.local.yaml 为私有配置（忽略）
│   ├── internal/
│   │   ├── config/           # 配置结构体与 Load()
│   │   ├── initialize/       # 初始化 + 依赖组装（app.go）+ 优雅退出
│   │   ├── router/           # 路由注册、中间件挂载、鉴权分组
│   │   ├── middleware/       # RequestID / Logger / Recovery / CORS / JWTAuth
│   │   ├── handler/          # HTTP 层：取参 → 调 service → 统一响应
│   │   ├── service/          # 业务逻辑层；依赖以接口声明在本层
│   │   ├── repository/       # 数据访问层；DB 包装连接池、开事务、ping
│   │   ├── cache/            # 缓存层（Redis 未启用时降级为直接查库）
│   │   ├── model/            # 表模型与请求/响应结构体；BaseModel、跨层哨兵错误
│   │   ├── migration/        # 迁移执行器：advisory lock、checksum、执行记录
│   │   ├── pkg/              # 通用包：errcode / response / logger / gormlog / token
│   │   └── tests/            # 全部测试，目录结构与被测包一致
│   ├── migrations/           # 版本化迁移 SQL（编译时内嵌）
│   ├── Dockerfile            # 两阶段构建，运行镜像只有静态二进制
│   ├── cmd/migrate/          # 独立迁移命令：up / status
│   └── Makefile              # run / build / test / fmt / lint / db-* / migrate-*
├── web/                     # React 前端
│   ├── src/                  # 页面、组件、api、stores、utils
│   ├── Dockerfile            # bun 构建 → nginx 托管
│   ├── nginx.conf            # SPA 回退 + 静态缓存 + /api 反代
│   ├── docs/                 # 前端规范
│   └── package.json
├── docs/
│   ├── standards/            # 七篇代码规范（规则编号 + 检查栏）
│   ├── design/               # 设计记录（含目标架构）
│   ├── deployment.md         # 部署、升级、备份与回退
│   └── development.md        # 本文件
├── scripts/                  # check.sh、hooks、deploy.sh（首次部署）、update.sh（升级与回退）
├── .github/                  # CI、PR 与 Issue 模板
├── docker-compose.yml        # 生产编排：postgres / redis / backend / web
├── docker-compose.dev.yml    # 开发环境：只起 postgres / redis
├── .env.example              # 生产环境变量模板（.env 已 gitignore）
├── VERSION / CHANGELOG.md    # 发版契约
```

## 代码规范

| 范围     | 规范                                                              |
| -------- | ----------------------------------------------------------------- |
| 全项目   | [AGENTS.md](../AGENTS.md)：优先级、工作方式、格式与提交前检查      |
| 后端     | [backend/AGENTS.md](../backend/AGENTS.md) + [docs/standards/](standards/README.md) |
| 前端     | [web/docs/coding-standards.md](../web/docs/coding-standards.md)     |
| 设计记录 | [docs/design/README.md](design/README.md)                           |

## 常见开发任务

动手前先读 [AGENTS.md](../AGENTS.md) 和目标目录的规则，并按 TDD 先写失败测试。

| 任务               | 怎么做                                                                                                 |
| ------------------ | ------------------------------------------------------------------------------------------------------ |
| 新增后端接口/模块  | 按 [backend/AGENTS.md](../backend/AGENTS.md)「新增一个接口 / 模块的步骤清单」逐步完成，最后更新接口表    |
| 改数据库表结构     | 改 `internal/model` 的同时在 `migrations/` 新增 `NNNN_描述.sql`；`make migrate-status` 确认未执行后 `make migrate-up`。已发布的迁移不能改，删列改名分两个版本 |
| 前端页面 / 组件    | 遵循 [前端规范](../web/docs/coding-standards.md)；接口调用统一放 `src/api/`，测试放 `src/tests/`        |
| 做较大的功能       | 先在 `docs/design/<主题>/` 写设计记录（背景、决定、取舍、分期），再实现；设计变化时同步更新              |
| 加一个异步任务     | 先在设计记录里写清队列、幂等、重试与状态机，再动代码                                                    |

## 换行与文件编码

全仓 LF（见 `.gitattributes`，`.bat` / `.ps1` 例外为 CRLF）。所有文本文件 UTF-8 无 BOM。
macOS 上用 Python 写文件务必显式 `encoding="utf-8"`，避免在别的平台产生 CRLF。

## 测试与检查

功能、修复和重构都先写能复现需求或问题的失败测试，再实现。后端测试放 `backend/internal/tests/`，前端放 `web/src/tests/`。

提交前必须通过：

```bash
# 一条命令，按改动自动选端；跑 go mod tidy -diff 与 go test -race
bash scripts/check.sh

# 有可连的库时，补跑与 CI 相同的迁移冒烟（up 两次 + status）
DB_SMOKE=1 bash scripts/check.sh backend

# 或者分开跑
cd backend && make fmt && make lint && make test
cd web && bun run format:check && bun run typecheck && bun run lint && bun test && bun run build
```

界面的对比度 / 断行 / 溢出由 CI 的 `ui` job 跑 `scripts/ui-check.mjs`；本地起好前端后跑同一脚本。

改技能目录内任何文件（`.claude/skills/*`）后，先跑 `node scripts/skills-lock.mjs --write`，再跑
`bash scripts/check.sh skills` 校验指纹。

前端格式化只用仓库自带的 oxfmt（`bun run format`），不要用 Prettier 或编辑器自带格式化。

## 提交信息与 PR

使用 Conventional Commits，范围写模块名，描述用中文，type 后用半角冒号：

```text
feat(service): 支持按用户查询生成任务列表
docs: 更新部署说明
```

分支命名、提交粒度、PR 描述和合并流程见 [贡献指南](../CONTRIBUTING.md)。

## 持续集成与发布

- 推送到 `master` 和每个 PR：CI 跑后端（`golangci-lint` 增量 + 构建 + `go test -race`）与前端（格式 + 类型 + lint + 测试 + 构建）。
- 数据库迁移只能向前：最近一个 `v*` 标签里已有的迁移文件不能修改、删除或改名，CI 会拦。
- 推 `v*` 标签时，CI 先校验标签、`VERSION`、`CHANGELOG.md` 是否一致，再构建并推送 GHCR 镜像（`ghcr.io/ccnuzw/agrilysis-backend`、`ghcr.io/ccnuzw/agrilysis-web`，标签为 `vX.Y.Z` 与 `latest`），最后创建 GitHub Release。
- 发版时先整理 `CHANGELOG.md` 段落、改 `VERSION`、一起提交，再打标签。

## 相关文档

| 内容           | 文档                                                                  |
| -------------- | --------------------------------------------------------------------- |
| 后端目录与规则 | [backend/AGENTS.md](../backend/AGENTS.md) · [backend/README.md](../backend/README.md) |
| 规范全量       | [docs/standards/](standards/README.md)                                 |
| 设计记录       | [docs/design/](design/README.md)                                       |
| 提交前检查     | [.claude/skills/ci-check/SKILL.md](../.claude/skills/ci-check/SKILL.md) |
