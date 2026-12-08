# 部署与升级

面向「一台机器、Docker Compose、本机构建镜像」的部署方式。四个容器：`postgres` / `redis` / `backend` / `web`（nginx）。
只有 `web` 对外映射端口，数据库与缓存只在 compose 内网可达。

## 首次部署

```bash
bash scripts/deploy.sh                 # 默认对外 8080
bash scripts/deploy.sh --port 38080    # 换端口
```

脚本做四件事：生成 `.env`（随机数据库口令与令牌签名密钥，权限 0600）、`docker compose build`、
`docker compose up -d`、轮询 `/api/v1/ready` 直到就绪（最多 120 秒）。
已有 `.env` 时**沿用不覆盖**，避免把线上口令换掉。

`.env` 里的 `AUTH_SECRET` 是令牌签名密钥（至少 32 字节，脚本自动生成），
同时用于派生 LLM 供应商 API Key 的落库加密密钥。
**换掉它等于让所有已登录用户立即掉线，并让已保存的 LLM Key 无法解密** —— 除非怀疑密钥泄露，不要动它；
确需更换时，换完要重新填写所有 LLM 供应商的 API Key。

部署完访问 `http://<主机>:<端口>`；`/api/v1/ready` 是给运维看的真探活。

## 升级

```bash
bash scripts/update.sh                 # 升到仓库 VERSION 里的版本
bash scripts/update.sh --tag 0.2.0     # 指定版本
```

流程：**在线备份数据库 → 构建新镜像 → `up -d` → 等 `/ready` → 失败自动退回旧标签**。
备份落在 `backups/pre-<旧版本>-<时间>.dump`，默认保留最近 3 份（`--keep-backups N` 可调）。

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
  Note over U,B: 失败则把 IMAGE_TAG 改回旧值并重建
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
