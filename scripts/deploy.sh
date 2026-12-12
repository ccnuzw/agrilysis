#!/usr/bin/env bash
# 首次部署：生成 .env、构建镜像、起服务、等健康检查通过。
#
#   bash scripts/deploy.sh                 # 默认 8080 端口
#   bash scripts/deploy.sh --port 38080    # 换对外端口
#
# 只在本机构建，不依赖镜像仓库。已有 .env 时沿用，不重新生成口令。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PORT=""

log() { printf '==> %s\n' "$*"; }
warn() { printf '[提示] %s\n' "$*" >&2; }
die() { printf '[错误] %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
用法：deploy.sh [选项]

选项：
  --port PORT   宿主机对外端口，默认 8080（写进 .env 的 WEB_PORT）
  -h, --help    显示帮助

部署完成后：
  访问地址        http://localhost:<PORT>
  就绪检查        http://localhost:<PORT>/api/v1/ready
  升级版本        bash scripts/update.sh --tag <新版本>
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --port) PORT="${2:?--port 需要参数}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) die "不支持的参数：$1" ;;
  esac
done

# Docker Desktop 的 CLI 与 credential helper 常在 /usr/local/bin（macOS 默认不在 PATH 里）
case ":$PATH:" in
  *:/usr/local/bin:*) ;;
  *)
    if [ -d /usr/local/bin ]; then
      PATH="/usr/local/bin:$PATH"
      export PATH
    fi
    ;;
esac

command -v docker >/dev/null 2>&1 || die "未找到 Docker，请先安装并启动 Docker Desktop"
docker compose version >/dev/null 2>&1 || die "需要 Docker Compose v2"
docker info >/dev/null 2>&1 || die "Docker daemon 未运行"
command -v curl >/dev/null 2>&1 || die "需要 curl 做健康检查"

rand_hex() {
  openssl rand -hex 24 2>/dev/null || head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n'
}

read_env() {
  awk -v prefix="$1=" 'index($0, prefix) == 1 { print substr($0, length(prefix) + 1); exit }' .env
}

# 改 .env 里某一项：先写临时文件再整体替换，避免写一半把 .env 写坏
set_env() {
  local key="$1" value="$2" tmp
  tmp="$(mktemp)"
  awk -v k="$key" -v v="$value" '
    $0 ~ "^" k "=" { print k "=" v; done = 1; next }
    { print }
    END { if (!done) print k "=" v }
  ' .env > "$tmp"
  cat "$tmp" > .env
  rm -f "$tmp"
}


TAG="$(cat VERSION 2>/dev/null || echo dev)"

if [ -f .env ]; then
  log ".env 已存在，沿用它（不重新生成口令）"
else
  log "生成 .env（口令随机，权限 0600）"
  (
    umask 077
    cat > .env <<EOF
POSTGRES_USER=agrilysis
POSTGRES_PASSWORD=$(rand_hex)
POSTGRES_DB=agrilysis
WEB_PORT=${PORT:-8080}
AUTH_SECRET=$(rand_hex)
AUTH_ACCESS_TTL=24h
ENCRYPTION_KEY=$(rand_hex)
IMAGE_TAG=${TAG}
APP_DATABASE_ALLOW_NEWER_SCHEMA=false
EOF
  )
fi

if [ -f .env ] && [ -z "$(read_env ENCRYPTION_KEY)" ]; then
  die "已有 .env 缺少 ENCRYPTION_KEY：若从旧版本升级，请使用 scripts/update.sh；首次部署请补充独立随机 ENCRYPTION_KEY"
fi
if [ -n "$PORT" ]; then
  set_env WEB_PORT "$PORT"
fi
WEB_PORT="$(read_env WEB_PORT)"
[ -n "$WEB_PORT" ] || die ".env 里没读到 WEB_PORT"

log "构建镜像（backend + web，版本 ${TAG}）"
docker compose build

log "启动服务"
docker compose up -d

log "等待就绪（最多 120 秒）"
ready_url="http://127.0.0.1:${WEB_PORT}/api/v1/ready"
for _ in $(seq 1 60); do
  if curl -fsS "$ready_url" >/dev/null 2>&1; then
    log "服务就绪：$ready_url"
    printf '\n访问地址：http://localhost:%s\n' "$WEB_PORT"
    printf '升级版本：bash scripts/update.sh --tag <新版本>\n'
    exit 0
  fi
  sleep 2
done

warn "等了 120 秒仍未就绪，下面是现场："
docker compose ps
docker compose logs --tail 60 backend
die "部署未完成：看上面的后端日志（常见原因是 .env 里的数据库口令为空）"
