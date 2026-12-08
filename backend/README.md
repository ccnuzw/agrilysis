# backend

Go + Gin 后端。技术栈与分层已完整搭好，业务模块待定。

## 技术栈

| 项     | 选择                                        | 备注                                          |
| ------ | ------------------------------------------- | --------------------------------------------- |
| 语言   | Go 1.26                                     | 模块名 `agrilysis`                                 |
| Web    | Gin v1.12                                   | 只有 `server.mode=debug` 才输出调试信息        |
| ORM    | GORM v1.31 + pgx（PostgreSQL 16）           | SQL 日志接到 `log/slog`，见 `internal/pkg/gormlog` |
| 缓存   | go-redis v9                                 | 未启用时降级，不报错                          |
| 配置   | Viper v1.21                                 | YAML + `APP_` 前缀环境变量覆盖                 |
| 日志   | 标准库 `log/slog`                           | 薄封装在 `internal/pkg/logger`                 |
| 迁移   | 自研执行器（`internal/migration`，内嵌 SQL） | advisory lock 串行、checksum 校验、只向前     |
| 鉴权   | 自研 HS256 JWT + bcrypt                     | 令牌每请求校验、密码只存哈希；密钥走 `auth.secret` |
| 测试   | 标准库 `testing` + `httptest`               | 不引 testify / gomock                          |
| 检查   | golangci-lint v2.14                         | 配置见 `.golangci.yml`，规则编号见 `docs/standards` |

## 快速开始

```bash
make db-up                                                  # 起 PostgreSQL(:15432) 与 Redis(:16380)
cp configs/config.example.yaml configs/config.local.yaml    # 填 database.dsn 与 redis.addr
make migrate-up                                             # 建库结构（服务启动时也会自动跑）
make run                                                    # http://127.0.0.1:8080/health
```

```bash
curl -s http://127.0.0.1:8080/health
# {"code":0,"msg":"ok","data":{"status":"ok","version":"dev"},"request_id":"..."}
curl -s http://127.0.0.1:8080/ready
# {"code":0,"msg":"ok","data":{"status":"ok","components":[{"name":"db","ok":true},{"name":"cache","ok":true}],...}}
```

没配 `database.dsn` 也能起：`/ready` 会返回 `{"status":"ok","components":[],"skipped":["db","cache"]}`，
数据库相关能力不可用但接口照常响应。配了却连不上则**直接启动失败**——不带病运行。

配好库后走一遍鉴权（第一次跑先注册，注册即登录）：

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"secret123","nickname":"小爱"}'
# {"code":0,"data":{"token":"eyJ...","expires_at":"...","user":{...}}}

curl -s http://127.0.0.1:8080/api/v1/auth/profile \
  -H "Authorization: Bearer <上一步的 token>"
```

`auth.secret` 在 `debug` 模式下留空会生成临时密钥（重启后令牌全失效，仅本地可用）；
非 debug 模式留空**拒绝启动**，这是刻意的：短密钥或空密钥签出来的令牌等于没有鉴权。

## 配置项

配置文件默认读 `configs/config.example.yaml`（可用 `-c` 指定）；同目录存在 `config.local.yaml` 时合并覆盖（已 gitignore）。

| 键                         | 默认           | 说明                                                     |
| -------------------------- | -------------- | -------------------------------------------------------- |
| `env`                      | `dev`          | 环境标识，只用于日志与展示                                |
| `server.port`              | `8080`         | 监听端口                                                 |
| `server.mode`              | `debug`        | `debug` / `release`；其它值一律按 `release`              |
| `server.allow_origins`     | `[]`           | 允许跨域的来源；`*` 表示回显任意 Origin                   |
| `database.dsn`             | 空             | PostgreSQL 连接串，只能本地或环境变量注入                 |
| `database.auto_migrate`    | `false`        | 启动时执行未跑过的迁移                                    |
| `database.allow_newer_schema` | `false`     | 库里有本程序没有的迁移时是否照常启动（回滚用）             |
| `database.max_idle_conns`  | `10`           | 空闲连接上限                                             |
| `database.max_open_conns`  | `50`           | 同时打开的连接上限                                       |
| `database.conn_max_lifetime` | `1h`         | 单条连接最长存活时间                                     |
| `database.slow_threshold`  | `200ms`        | 慢查询阈值，超过按 warn 记一条                            |
| `database.log_level`       | `warn`         | GORM 日志级别：`silent` / `error` / `warn` / `info`      |
| `redis.enabled`            | `false`        | 关闭时不连缓存，`/ready` 把它列进 `skipped`               |
| `redis.addr`               | `127.0.0.1:6379` | 开发用 `127.0.0.1:16380`                               |
| `redis.password`           | 空             | 走本地配置或环境变量注入                                  |
| `redis.db`                 | `0`            | 逻辑库编号                                               |
| `auth.secret`              | 空             | 令牌签名密钥，**至少 32 字节**；非 debug 环境必须注入     |
| `auth.access_ttl`          | `24h`          | 访问令牌有效期                                           |
| `auth.issuer`              | `agrilysis`         | 签发者标识，校验时比对                                   |
| `log.level`                | `info`         | `debug` / `info` / `warn` / `error`                      |
| `log.format`               | `json`         | `json` / `text`                                          |

**环境变量覆盖**：`APP_` + 大写路径、点换下划线。例如 `APP_SERVER_PORT=9000`、`APP_DATABASE_DSN=...`。
优先级：环境变量 > `config.local.yaml` > `config.example.yaml` > 内置默认值。

## 接口表

| 方法 | 路径             | 鉴权 | 说明                                   |
| ---- | ---------------- | ---- | -------------------------------------- |
| GET  | `/health`        | 否   | 存活探针，只返回服务状态与构建版本，不碰依赖 |
| GET  | `/ready`         | 否   | 就绪探针，检查 db / cache；不可用返回 503 |
| GET  | `/api/v1/health` | 否   | 同 `/health`，给前端走统一前缀用        |
| GET  | `/api/v1/ready`  | 否   | 同 `/ready`                            |
| POST | `/api/v1/auth/register` | 否 | 注册并直接返回令牌（注册即登录）        |
| POST | `/api/v1/auth/login`    | 否 | 登录，返回令牌与用户                    |
| GET  | `/api/v1/auth/profile`  | 是 | 当前登录用户；需 `Authorization: Bearer <token>` |

`/health` 与 `/ready` 分开是刻意的：进程活着不代表能干活，依赖挂了要让负载均衡摘流量，
而不是重启一个没问题的进程。新增接口时同步更新本表（G8）。

## 响应格式

成功（HTTP 200）：

```json
{ "code": 0, "msg": "ok", "data": { "status": "ok", "version": "dev" }, "request_id": "9f2c..." }
```

失败（HTTP 状态码由错误码决定）：

```json
{ "code": 10004, "msg": "资源不存在", "request_id": "9f2c..." }
```

- `code=0` 表示成功，其余为业务码。
- `msg` 直接可展示给用户；内部原因不会出现在响应里。
- `request_id` 与响应头 `X-Request-ID` 一致，排查时凭它查日志。

## 错误码

| 数值    | 含义                 | HTTP |
| ------- | -------------------- | ---- |
| `10000` | 服务器内部错误       | 500  |
| `10001` | 参数错误             | 400  |
| `10002` | 未登录或登录已过期   | 401  |
| `10003` | 没有操作权限         | 403  |
| `10004` | 资源不存在           | 404  |
| `10005` | 请求过于频繁         | 429  |
| `10006` | 数据已被修改         | 409  |
| `10007` | 不支持的请求方法     | 405  |
| `10008` | 依赖服务不可用       | 503  |
| `20001` | 用户名已被占用       | 409  |
| `20002` | 用户名或密码不正确   | 401  |
| `20003` | 账号已停用           | 403  |
| `20004` | 密码不符合要求       | 400  |

业务码从 `3xxxx` 起（A9）。已发布的数值不改。

## 目录

见 [AGENTS.md](AGENTS.md) 的「目录结构」。分层链路：
`router → middleware → handler → service → repository / cache → PostgreSQL / Redis`。

## 检查与测试

```bash
make fmt && make lint && make test   # 提交前
make lint-all                        # 全量，跟踪存量
```

## 数据库与迁移

结构**只由 [migrations/](migrations/) 的 SQL 决定**，只向前，已发布的文件不改不删不改名。

```bash
make db-up           # PostgreSQL(:15432) / Redis(:16380)
make migrate-status  # 只读查看状态，可以对着生产库跑
make migrate-up      # 执行未跑过的迁移
make db-down         # 停掉开发依赖（保留数据卷）
```

迁移由 `internal/migration` 在启动时执行（`database.auto_migrate` 打开时）：内嵌 SQL、
`pg_advisory_lock` 串行化多实例、`schema_migrations` 记 checksum、`lock_timeout` 防卡死。
规则与常见问题见 [migrations/README.md](migrations/README.md)。
