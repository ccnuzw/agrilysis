# AGENTS.md — backend

写给在本目录写代码的 AI 助手与新同学。动手前读完，**「硬性规则」一节必须遵守**。
完整规范在 [../docs/standards/](../docs/standards/README.md)，规则编号（A1、E3……）指向那里。

## 技术栈

- Go 1.26，模块名 `github.com/ccnuzw/agrilysis`
- Web：Gin；运行模式由 `server.mode` 控制（只有 `debug` 才开调试输出）
- 存储：GORM + PostgreSQL 16（连接池、pgx 驱动）；缓存：go-redis v9
- 配置：Viper（YAML + `APP_` 前缀环境变量覆盖）
- 日志：标准库 `log/slog`（薄封装在 `internal/pkg/logger`）；GORM 的 SQL 日志接进同一条流（`internal/pkg/gormlog`）
- 响应：`internal/pkg/response`；错误码：`internal/pkg/errcode`
- 测试：只用标准库 `testing` + `net/http/httptest`
- 检查：golangci-lint v2（[.golangci.yml](.golangci.yml)）

## 目录结构

```text
backend/
├── cmd/server/            # 入口：解析 -c、加载配置、构造 App、监听退出信号
├── cmd/migrate/           # 独立迁移命令：up / status（部署前先把库升好）
├── migrations/            # 版本化迁移 SQL，编译时内嵌；规则见该目录 README
├── configs/config.example.yaml   # 默认配置；私有覆盖用同目录 config.local.yaml（已忽略）
├── internal/
│   ├── config/            # 配置结构体与 Load()
│   ├── initialize/        # 依赖组装（app.go）+ 数据库 / 缓存连接 + 优雅退出
│   ├── router/            # 路由注册、中间件挂载、鉴权分组
│   ├── middleware/        # RequestID / Logger / Recovery / CORS /（将来 JWTAuth）
│   ├── handler/           # HTTP 层：取参 → 调 service → 统一响应
│   ├── service/           # 业务逻辑层；依赖以接口声明在本层
│   ├── repository/        # 数据访问层；DB 包装连接池并负责开事务
│   ├── cache/             # 缓存层（Redis 未启用时降级）
│   ├── model/             # 表模型与请求/响应结构体；base.go 是 BaseModel / SoftDeleteModel，errors.go 是跨层哨兵
│   ├── migration/         # 迁移执行器：advisory lock、checksum 校验、执行记录
│   ├── pkg/               # errcode / response / logger / gormlog / reqctx / token（自研 HS256 JWT） / version
│   └── tests/             # 全部测试，目录结构与被测包一致
└── Makefile               # run / build / test / fmt / lint / db-* / migrate-*
```

请求链路：`router → middleware → handler → service → repository / cache → PostgreSQL / Redis`

## 业务域分包与领域依赖（写第一张业务表前必读）

业务未开始时按技术层平铺（`service/ handler/ repository/ model/`）很清爽；业务域一旦落地就会腐化。
写第一张业务表前先对齐以下约定：

- **按域在每一层建同名子包**：`internal/{model,repository,service,handler}/<域>/`。域内的表、接口、逻辑都进对应子包，不再散落顶层。已有层规则（`depguard` 的 `service` / `handler` / `model`）对子包自动生效，无需复制。
- **首条切片暂留层根**：`agri_*` 是验证闭环的最小切片，代码仍在 `model/repository/service/handler` 顶层；新增业务域不得再往这四层平铺。拆分 agri 时按 `marketstore`（观测）/ `analytics`（指标）/ `judgment`（观点）/ `decision`（决策）迁入子包。
- **事实共享、判断归属用户**：观测与指标是可复用的组织事实，跨用户共享；观点与决策是用户数据，查询与引用一律带 `created_by`（A7 的用户数据规则）。新增判断类表必须同时落 `created_by` 并在仓储层过滤。
- **域间单向依赖**：事实链 `Reference → Ingestion → MarketStore → Analytics → Judgment → Decision → Book&Risk / Delivery` 只允许上游被下游 import，反向禁止。`.golangci.yml` 的 `domain-*` 规则已按 `MarketStore` / `Analytics` 预置，对应子包出现后自动生效；新增域时在同一提交里补对应边，跨域 import 由 `make lint` 拦截。
- **跨域取数走接口**：下游要用上游能力，在消费方 service 包声明接口、在 `initialize/app.go` 注入实现（A2 / A4），不 import 上游实现包。
- **Copilot / LLM 工具层独立在 `internal/copilot/`**：只能经受控工具契约取数。`depguard` 的 `llm-tool-no-storage` 禁止它 import `repository` / `cache` / `gorm.io/gorm` / `database/sql`（宪法红线⑤）。

### 双时间 / as-of 查询的 SQL 边界（P0-3）

双时间（`business_time` + `knowledge_time`）的 `as-of` 查询、修正覆盖、窗口聚合在 ORM 里表达力差且易出性能坑。约定：

- **`MarketStore` / `Analytics` 的复杂只读查询允许用参数化原生 SQL**（`DISTINCT ON`、CTE、窗口函数），不必强行套 GORM；简单 CRUD 仍走 GORM。
- **原生 SQL 必须参数化**：只用占位符（`$1` / `?`），禁止把用户输入拼进 SQL 字符串；由 review 与 SQL 守卫把关。
- **`as-of` 查询必须有复合索引支撑**：首张 `observations` 迁移就要建 `(series_key, business_time, knowledge_time)` 复合索引（按查询形态可再补），避免全表扫描。
- 原生 SQL 的结果仍由 `repository` 层返回，不把 `*sql.Rows` 泄漏到 service。

### 宪法红线门禁（P1-5）

宪法第 5 节的八条不变量逐步落成可机检项，已落地的高危三条：

1. **LLM 工具层不直连存储 / 裸 SQL** — `depguard` 的 `llm-tool-no-storage`（红线⑤）。
2. **观点三要素强制非空** — `View` 落库前必须调用 `internal/pkg/claim` 的 `Validate`，校验 `grounding`、`confidence`、`invalidation_condition` 齐备，缺一即拒收（红线⑥）；`grounding` 还必须通过 `indicator:<id>` / `observation:<id>` 格式与存在性校验，拒绝回溯不到事实的假依据。决策通过 `linked_view_ids` 关联已校验的观点，不重复三要素。
3. **金标准评测入口** — `scripts/check.sh` 已预留 `backend/internal/tests/eval` 评测入口，接入金标准集后自动纳入提交前检查（红线⑦）。

## 硬性规则

违反任意一条都视为改动未完成。

### 架构

1. **分层单向依赖**（A1）：service 不 import `gin`、`gorm.io/gorm`、`repository`、`cache`；
   handler 不 import `repository`、`cache`、`gorm`；model 不 import 任何 `internal` 包。由 `depguard` 检查。
2. **依赖接口声明在 service 包内**（A2）；不 import 具体实现包。
3. **依赖只在 [initialize/app.go](internal/initialize/app.go) 手动组装**（A4）。不引 DI 框架，不做包级可变单例。
4. **事务只通过 repository 的 `WithTx(ctx, fn)` 开启**（A5）。事务内只用 `tx`，不做网络 I/O。
5. **响应只走 `response.OK / OKPage / Accepted / Fail`**（A6）。handler 里不写 `c.JSON`。
6. **用户数据必须带 `user_id` 条件**；资源不存在和不属于当前用户，统一返回「不存在」（A7）。
7. **ctx 作为第一个参数一路往下传**（A8）。`context.Background()` 只出现在 initialize 与后台 goroutine 的根上。

### 错误与日志

8. **业务错误只在 service 产生**，并且必须是 `errcode.*`（E1）。内部错误信息不透传给前端。
9. **包装下层错误用 `%w`，判断用 `errors.Is / As`**（E3、E4）。断言业务错误比较 `Code`，不比较指针。
10. **日志只在边界记一次**（E7）：HTTP 由 Logger 中间件、后台任务由任务最外层记。service 不记「然后返回」的日志。
11. **已发布的错误码数值不改**（A9）。新业务从 `3xxxx` 起，通用码保持 `1xxxx`。

### 测试

12. **每新增或修改一个接口都必须写测试**（T1）：service 用 fake repo 做表驱动，覆盖成功路径与每一个业务错误分支；
    handler 至少覆盖成功、参数校验失败（400 + `10001`）、一个业务错误。
13. 测试统一放 `internal/tests/<包路径>/`，用外部测试包；需要未导出符号时用 `export_testing.go`（T2、T3）。
14. **只用标准库** `testing` + `httptest`，不引入 testify / gomock（T4）。

### 注释（R4、R6）

- 每个导出符号都要有中文注释，并以名字开头。
- service 方法体按步骤编号（`// 1. ...`），并在安全、降级、错误转换处写清**为什么**。
- 改了逻辑必须同步改注释。

### 数据库迁移（G7）

15. 改了 `internal/model` 的表结构，必须同时新增 `migrations/NNNN_描述.sql`。
16. 已发布的迁移文件**永远不改、不删、不改名**；要修正就新增。改过的文件会在启动时因 checksum 不一致被拒绝。
17. 只向前，不写 down 脚本；删列、改名、改类型按 Expand–Contract 分两个版本。
18. 不能进事务的语句用 `NNNN_xxx.notx.sql`，一条一个文件，且幂等。

### 鉴权

22. **需要登录的接口一律注册到 `authed` 分组**（`router.go` 里由 `middleware.Auth` 包着），公开接口才挂在 `v1` 上。
23. **密码只存 bcrypt 哈希**，不自己造哈希算法、不存明文、不把 `password_hash` 放进 JSON（`json:"-"`）。
24. **用户不存在与密码错误返回同一个错误**（`20002`），区分它们等于告诉攻击者账号存不存在。
25. **令牌密钥必须来自配置**：`auth.secret` 至少 32 字节；非 debug 环境缺失直接拒绝启动，禁止写死默认值。
26. **业务拿用户身份从 handler 传参**：`c.GetUint64(reqctx.UserID)` 取出来传给 service，service 不读 gin 上下文。

### 数据与缓存

19. **事务只走 `repository.DB.WithTx`**（A5）；事务内只用传进来的 `tx`，不做网络 I/O、不再开事务。
20. **缓存未启用时降级为「每次都查库」**，不许报错也不许返回空值；调用方不该知道缓存是否可用。
21. **`/ready` 探活失败返回 503 + `10008`**，msg 只点依赖名，完整失败原因只进日志（E2）。

### 提交前

27. 以下三件事全部通过才算完成：

```bash
make fmt     # golangci-lint fmt（gofmt + goimports）
make lint    # 增量检查，必须 0 issues
make test    # go test ./...；涉及 goroutine / worker / ws 的改动再跑 make test-race
```

## 新增一个接口 / 模块的步骤清单

以新增 `xxx` 模块为例，按顺序完成：

1. `internal/model/xxx.go`：表模型（嵌入 `BaseModel`；需要「误删可恢复」才用 `SoftDeleteModel`，写 `TableName()`）+ 请求结构体（`binding` + `label`）。
   部分更新字段用指针。新表要在同一提交里加 `migrations/NNNN_xxx.sql`。
2. `internal/pkg/errcode/errcode.go`：在该模块号段新增错误码（`3xxxx` 起，对齐相邻最大值）。
3. `internal/repository/xxx.go`：数据访问方法；把驱动错误翻成 `ErrNotFound` / `ErrConflict`。
4. `internal/service/xxx.go`：声明 `XxxRepo` 接口，实现业务方法，**按步骤编号写注释并写清为什么**。
5. `internal/handler/xxx.go`：绑定参数、调 service、`response.OK` / `response.Fail`。
6. `internal/router/router.go`：在 `Deps` 里加依赖并注册路由；**需要登录的一律挂在 `authed` 分组下**，别挂在 `v1` 上自己再包一层。
   接口表、错误码表、配置项三处同步更新（G8）。
7. `internal/initialize/app.go`：组装 `repo → service → handler`，传给 `router.Deps`。
8. 写 service 与 handler 的测试（`internal/tests/service/`、`internal/tests/handler/`）。
9. 更新 [README.md](README.md) 的接口表与配置项。

动手前先查 [公共设施清单](../docs/standards/04-复用与抽象.md#u1-动手前先查公共设施必须)，已有的能力不要重写。

## 常用命令

```bash
make run        # go run ./cmd/server -c configs/config.example.yaml
make build      # 编译到 bin/server，注入 VERSION
make test       # go test ./...
make test-race  # go test -race ./...
make fmt        # 格式化
make lint       # 增量检查（提交前必须通过）
make lint-all   # 全量检查
make tidy       # go mod tidy
make db-up      # 起开发用的 PostgreSQL(:15432) 与 Redis(:16380)
make db-down    # 停掉开发依赖（保留数据卷）
make migrate-up # 执行未跑过的迁移
make migrate-status  # 只读查看迁移状态
```

没装 make 时直接跑注释里的命令。

配置覆盖：`APP_` + 大写路径、点换下划线，例如 `APP_SERVER_PORT=9000`、`APP_DATABASE_DSN=...`。
`-c` 指向 `configs/` 下的文件时，会自动叠加同目录的 `config.local.yaml`（存在才叠）——本地连接串写那里最省事。
**不要把真实密钥写进 `configs/config.example.yaml`**。

## 其他

- 注释、错误提示、日志文案统一用中文。
- 新增外部依赖前先确认是否必要（U7），完成后 `go mod tidy`。
- 提交信息用 Conventional Commits，**type 后面用半角冒号**：`feat(service): 支持按用户查询任务`。
- `gochecknoglobals` 不支持 allow 配置：错误类型与 sync 相关变量已被内置豁免，
  版本号是唯一例外，用 `//nolint:gochecknoglobals // 原因` 标注。
