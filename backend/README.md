# backend

Go + Gin 后端。技术栈与分层已完整搭好，业务模块待定。

## 技术栈

| 项     | 选择                                        | 备注                                          |
| ------ | ------------------------------------------- | --------------------------------------------- |
| 语言   | Go 1.26                                     | 模块名 `github.com/ccnuzw/agrilysis`               |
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

日常开发在仓库根跑 `bash scripts/dev.sh`，它会同时起前端、后端和 Docker 依赖；
只调后端时用下面的分步命令：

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
| `auth.rate_limit.enabled`  | `true`         | 登录/注册限流开关                                        |
| `auth.rate_limit.window`   | `5m`           | 限流计数窗口                                             |
| `auth.rate_limit.max_attempts` | `10`       | 窗口内允许的尝试次数                                     |
| `auth.rate_limit.block_duration` | `15m`   | 超限后的冷却时间                                         |
| `security.encryption_key`  | 空             | 敏感字段加密主密钥，**至少 32 字节**；非 debug 必须注入（`APP_SECURITY_ENCRYPTION_KEY`），与 `auth.secret` 解耦。换钥需重新填写供应商 API Key |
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
| PATCH | `/api/v1/auth/profile` | 是 | 修改当前用户昵称 |
| POST | `/api/v1/auth/password` | 是 | 修改密码；返回新令牌，旧令牌全部失效 |
| POST | `/api/v1/auth/logout-all` | 是 | 吊销当前用户全部令牌 |
| GET  | `/api/v1/admin/users` | 管理员 | 分页查询用户，支持 `q` / `role` / `status` |
| PATCH | `/api/v1/admin/users/:id/role` | 超管 | 修改角色 |
| PATCH | `/api/v1/admin/users/:id/status` | 管理员 | 停用/启用用户 |
| POST | `/api/v1/admin/users/:id/reset-password` | 管理员 | 重置密码并吊销该用户旧令牌 |
| GET  | `/api/v1/admin/model-providers` | 管理员 | 模型供应商配置列表 |
| POST | `/api/v1/admin/model-providers` | 管理员 | 新增供应商配置 |
| PUT | `/api/v1/admin/model-providers/order` | 管理员 | 保存供应商展示顺序（必须覆盖现有全部配置） |
| GET  | `/api/v1/admin/model-providers/:id` | 管理员 | 供应商详情与模型计数 |
| PATCH | `/api/v1/admin/model-providers/:id` | 管理员 | 修改供应商配置 |
| DELETE | `/api/v1/admin/model-providers/:id` | 管理员 | 删除供应商配置（级联删除模型） |
| POST | `/api/v1/admin/model-providers/:id/sync` | 管理员 | 同步模型列表，严格对齐本地目录 |
| GET  | `/api/v1/admin/model-providers/:id/models` | 管理员 | 分页查询本地模型目录 |
| PATCH | `/api/v1/admin/model-providers/:id/models/:modelID` | 管理员 | 单个模型开放/停用 |
| POST | `/api/v1/admin/model-providers/:id/test` | 管理员 | 测试连通性、模型可用性与工具调用 |
| GET  | `/api/v1/admin/audit-logs/meta` | 管理员 | 审计模块与动作目录，不含事件数据 |
| GET  | `/api/v1/admin/audit-logs` | 超管 | 分页查询全局审计；默认 7 天、最多 90 天 |
| GET  | `/api/v1/admin/audit-logs/:id` | 超管 | 审计详情，含 before/after/detail |
| POST | `/api/v1/admin/audit-logs/export` | 超管 | 按筛选导出 CSV；最多 5000 条 |
| GET  | `/api/v1/models` | 是 | 当前分类下用户可选的已开放模型 |
| GET  | `/api/v1/auth/model-preference` | 是 | 当前用户的模型偏好与有效性 |
| PUT  | `/api/v1/auth/model-preference` | 是 | 保存当前用户的模型偏好 |
| DELETE | `/api/v1/auth/model-preference` | 是 | 清除当前用户的模型偏好 |
| POST | `/api/v1/agri/observations` | 是 | 录入一条价格观测（事实只追加；`value` 必填，可为 `0`；业务时间不得晚于当前时间 24 小时） |
| GET  | `/api/v1/agri/observations` | 是 | 按序列查 as-of 观测（`series_key` 必填，`from`/`to`/`as_of` 为 RFC3339） |
| POST | `/api/v1/agri/indicators/region-spread` | 是 | 计算两现货序列区域价差 A − B 并落指标 |
| POST | `/api/v1/agri/copilot/views/draft` | 是 | Copilot 由指标起草观点（只返回草稿，不落库） |
| POST | `/api/v1/agri/views` | 是 | 确认落库观点（依据、`[0,1]` 内的置信度、非空白失效条件均必填） |
| GET  | `/api/v1/agri/views` | 是 | 当前用户创建的观点列表（可按 `instrument`、`limit` 过滤） |
| GET  | `/api/v1/agri/views/:id` | 是 | 读取当前用户创建的一条观点（不存在/不属于本人返回 31004） |
| POST | `/api/v1/agri/decisions` | 是 | 创建决策（须关联至少一个本人创建且生效的观点） |
| GET  | `/api/v1/agri/decisions/:id/one-pager` | 是 | 生成当前用户一条决策的一页纸，回溯到指标与原子观测 |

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
| `10009` | 审计查询跨度超过 90 天 | 400  |
| `10010` | 审计导出超过 5000 条 | 400  |
| `20001` | 用户名已被占用       | 409  |
| `20002` | 用户名或密码不正确   | 401  |
| `20003` | 账号已停用           | 403  |
| `20004` | 密码不符合要求       | 400  |
| `20005` | 原密码不正确         | 400  |
| `20007` | 角色不合法           | 400  |
| `20008` | 至少保留一个超级管理员 | 409  |
| `30001` | LLM 尚未配置         | 500  |
| `30002` | 模型供应商鉴权失败   | 503  |
| `30003` | 模型供应商限流       | 503  |
| `30004` | 模型供应商超时       | 503  |
| `30005` | LLM 响应无法解析     | 502  |
| `30006` | LLM 额度已用完       | 429  |
| `30007` | 模型供应商暂不可用   | 503  |
| `30008` | 模型不可用或已停用   | 409  |
| `30009` | 没有可用的模型       | 409  |
| `30010` | 尚未选择模型         | 409  |
| `31001` | 农产品参数不合法     | 400  |
| `31002` | 数据不足，无法计算指标 | 422 |
| `31003` | 指标不存在           | 404  |
| `31004` | 观点不存在           | 404  |
| `31005` | 决策不存在           | 404  |
| `31006` | 观点缺少必备要素     | 422  |
| `31007` | 决策必须关联有效观点 | 422  |

业务码从 `3xxxx` 起（A9）。已发布的数值不改。

用户角色：`super_admin` / `admin` / `user`。**第一个注册的用户自动成为超级管理员**；
管理员只能管理普通用户，超级管理员可管理所有用户，但系统始终保留至少一个正常状态的超级管理员。
模型供应商的 API Key 用 `security.encryption_key` 派生出的 AES-256 密钥加密后落库（与 `auth.secret`
分离，轮换 JWT 密钥不影响历史密文），接口只返回 `has_api_key`
与脱敏后的 `api_key_masked`（前 4 位 + `****` + 后 4 位，短于 16 个字符时整体打码），完整明文不出后端。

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
