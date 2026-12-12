# 部署与升级

面向「一台机器、Docker Compose、本机构建镜像」的部署方式。四个容器：`postgres` / `redis` / `backend` / `web`（nginx）。
只有 `web` 对外映射端口，数据库与缓存只在 compose 内网可达。

## 首次部署

```bash
bash scripts/deploy.sh                 # 默认对外 8080
bash scripts/deploy.sh --port 38080    # 换端口
```

脚本做四件事：生成 `.env`（随机数据库口令、令牌签名密钥与加密主密钥，权限 0600）、`docker compose build`、
`docker compose up -d`、轮询 `/api/v1/ready` 直到就绪（最多 120 秒）。
已有 `.env` 时**沿用不覆盖**，避免把线上口令换掉。

`.env` 里有两个相互独立的密钥：

- `AUTH_SECRET`：令牌签名密钥（至少 32 字节，脚本自动生成）。**换掉它等于让所有已登录用户立即掉线**，除非怀疑泄露，不要动。
- `ENCRYPTION_KEY`：供应商 API Key 等落库敏感字段的加密主密钥（至少 32 字节）。首次部署自动生成独立随机值。
  旧版本升级时，`update.sh` 仅在缺少该变量时沿用旧 `AUTH_SECRET`，并由新版本启动时验证、幂等重加密历史密文；若验证失败则拒绝启动。
  两者分离后可独立轮换；轮换加密密钥前仍需专用重加密流程，不能直接替换现有密钥。

部署完访问 `http://<主机>:<端口>`；`/api/v1/ready` 是给运维看的真探活。

## 升级

```bash
bash scripts/update.sh                 # 升到仓库 VERSION 里的版本
bash scripts/update.sh --tag 0.2.0     # 指定版本
```

流程：**在线备份数据库 → 构建新镜像 → `up -d` → 等 `/ready`**。新镜像启动或就绪失败时，脚本保留新版本标签和现场，不自动启动旧镜像：迁移可能已经向前执行，旧程序可能拒绝识别新 schema。
备份落在 `backups/pre-<旧版本>-<时间>.dump`，默认保留最近 3 份（`--keep-backups N` 可调）。
若旧 `.env` 没有 `ENCRYPTION_KEY`，`update.sh` 会先补成当前 `AUTH_SECRET`，兼容历史密文；`deploy.sh` 对已有 `.env` 缺少该项会拒绝运行，避免把新部署误判为旧数据升级。
升级前仍可用 `docker compose ps` 查看容器状态。启动新版后端时必须提供有效的加密密钥。

回退时数据库结构不会跟着退：**迁移只向前**。真要退结构，只能拿备份恢复（见下）。

## 一次升级发生了什么

```mermaid
sequenceDiagram
  participant U as update.sh
  participant P as postgres
  participant B as backend(新)
  participant W as web
  U->>P: pg_dump 全库备份
  U->>U: 构建 agrilysis-backend:<新> / agrilysis-web:<新>
  U->>B: up -d（auto_migrate 打开）
  B->>P: advisory lock 抢锁 → 执行未跑过的迁移
  U->>W: 轮询 /api/v1/ready
  W-->>U: 200 就绪 → 完成
  Note over U,B: 激活后失败保留现场，不自动启动旧镜像；schema 迁移只向前
```

**升级前必须知道的两件事**：

1. 新版本启动时会自动迁移（`APP_DATABASE_AUTO_MIGRATE=true`）。迁移是**只向前**的：
   加了列之后再退回旧版本，旧代码不认识新列但通常不影响运行；删了列再退就回不去了。
   所以删列 / 改名都按 Expand–Contract 分两次发版：先加新列并双写 → 下一版再删旧列。
2. 老版本遇到「库比程序新」（库里有旧程序不认识的迁移）会**拒绝启动**，
   这是特性不是 bug —— 避免旧代码在迁移过的库上写出半截数据。
   确实要退时，在 `.env` 设 `APP_DATABASE_ALLOW_NEWER_SCHEMA=true`，前提是那些迁移只增不改。

## 从备份恢复

```bash
docker compose stop backend
docker compose exec -T postgres pg_restore -U agrilysis -d agrilysis --clean --if-exists \
  < backups/pre-0.1.0-20261208-134500.dump
docker compose start backend
```

`--clean` 会先删现有对象，**不可逆**：先确认备份文件和目标库都是对的。

## 目录与文件

| 文件                          | 作用                                                        |
| ----------------------------- | ----------------------------------------------------------- |
| `docker-compose.yml`          | 生产编排（本文件里数据库不映射端口）                         |
| `docker-compose.dev.yml`      | 只起 postgres / redis 给本地开发用（映射 15432 / 16380）     |
| `.env.example`                | 环境变量模板；复制成 `.env` 后改，`.env` 已 gitignore        |
| `scripts/deploy.sh`           | 首次部署                                                     |
| `scripts/update.sh`           | 升级与回退                                                   |
| `backend/Dockerfile`          | 两阶段构建，运行镜像里没有 Go 工具链与源码                    |
| `web/Dockerfile`              | bun 构建静态产物 → nginx 托管                                |
| `web/nginx.conf`              | SPA 回退、静态缓存、`/api` 反代到 `backend:8080`             |
| `backend/.dockerignore`       | **排除 `configs/*.local.yaml`**，本地连接串不进镜像          |

## 常见问题

| 现象                                              | 处理                                                                 |
| ------------------------------------------------- | -------------------------------------------------------------------- |
| 部署卡在「等待就绪」                               | `docker compose logs --tail 60 backend`。常见原因是 `.env` 里口令为空 |
| `permission denied` 连不上数据库                    | 库里已有旧口令的数据卷，改 `.env` 的 `POSTGRES_PASSWORD` 不会改库口令 |
| 页面能开但接口 502                                | backend 没起来或不健康：`docker compose ps`；nginx 的 `/api` 反代靠服务名解析 |
| 升级后页面白屏                                     | 浏览器缓存了旧 `index.html`；`index.html` 已设不缓存，强制刷新一次    |
| 想换对外端口                                       | 改 `.env` 的 `WEB_PORT`（或 `deploy.sh --port`），再 `docker compose up -d` |
| 磁盘被旧镜像占满                                   | `docker image prune -f`（只清悬空镜像，不碰在用的）                   |
