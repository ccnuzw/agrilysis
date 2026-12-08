#!/usr/bin/env bash
# 升级：先在线备份数据库，再构建并重建，等就绪；任一步失败退回原版本。
#
#   bash scripts/update.sh                 # 升到仓库 VERSION 里的版本
#   bash scripts/update.sh --tag 0.2.0     # 指定版本（也可用于回退，如 --tag 0.1.0）
#   bash scripts/update.sh --no-backup     # 不备份（不推荐：迁移只向前）
#
# 只在本机构建，不依赖镜像仓库。数据卷不动，数据库和缓存都保留。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TAG=""
BACKUP=true
KEEP_BACKUPS=3
TIMEOUT=300

log() { printf '==> %s\n' "$*"; }
warn() { printf '[提示] %s\n' "$*" >&2; }
die() { printf '[错误] %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
用法：update.sh [选项]

选项：
  --tag VERSION      目标版本，如 0.2.0；不带时读仓库根的 VERSION
  --no-backup        跳过数据库备份（不推荐：迁移只向前，回退不了结构）
  --keep-backups N   保留最近 N 份备份，默认 3
  --timeout SECONDS  等新版本就绪的最长时间，默认 300
  -h, --help         显示帮助

失败时会自动把 .env 的 IMAGE_TAG 改回旧值并重建，库结构不会被回退
（迁移只向前）——真需要回退结构，用备份文件恢复，见 docs/deployment.md。
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --tag) TAG="${2:?--tag 需要参数}"; shift 2 ;;
    --no-backup) BACKUP=false; shift ;;
    --keep-backups) KEEP_BACKUPS="${2:?--keep-backups 需要参数}"; shift 2 ;;
    --timeout) TIMEOUT="${2:?--timeout 需要参数}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) die "不支持的参数：$1" ;;
  esac
done

TAG="${TAG#v}"
[ -n "$TAG" ] || TAG="$(cat VERSION 2>/dev/null || true)"
[ -n "$TAG" ] || die "没拿到目标版本：用 --tag 指定，或先写好仓库根的 VERSION"

case "$KEEP_BACKUPS" in ''|*[!0-9]*) die "--keep-backups 应为正整数" ;; esac
case "$TIMEOUT" in ''|*[!0-9]*) die "--timeout 应为秒数" ;; esac
[ "$KEEP_BACKUPS" -ge 1 ] || KEEP_BACKUPS=1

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

command -v docker >/dev/null 2>&1 || die "未找到 Docker"
docker compose version >/dev/null 2>&1 || die "需要 Docker Compose v2"
[ -f .env ] || die "没有 .env：首次部署请先跑 bash scripts/deploy.sh"
command -v curl >/dev/null 2>&1 || die "需要 curl 做健康检查"

read_env() { grep -E "^$1=" .env | head -1 | cut -d= -f2-; }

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

OLD_TAG="$(read_env IMAGE_TAG)"
[ -n "$OLD_TAG" ] || die ".env 里没读到 IMAGE_TAG"
WEB_PORT="$(read_env WEB_PORT)"
[ -n "$WEB_PORT" ] || die ".env 里没读到 WEB_PORT"
READY_URL="http://127.0.0.1:${WEB_PORT}/api/v1/ready"

wait_ready() {
  local deadline=$(( $(date +%s) + TIMEOUT ))
  while [ "$(date +%s)" -lt "$deadline" ]; do
    if curl -fsS "$READY_URL" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  return 1
}

# ---------- 1. 备份（在线，用的是还在跑的旧容器） ----------
if [ "$BACKUP" = true ]; then
  PGUSER="$(read_env POSTGRES_USER)"
  PGDB="$(read_env POSTGRES_DB)"
  mkdir -p backups
  file="backups/pre-${OLD_TAG}-$(date +%Y%m%d-%H%M%S).dump"
  log "备份数据库到 $file"
  if docker compose exec -T postgres pg_dump -U "${PGUSER:-agrilysis}" -d "${PGDB:-agrilysis}" --no-owner > "$file"; then
    [ -s "$file" ] || die "备份文件是空的，停止升级"
    log "备份完成（$(du -h "$file" | cut -f1)）"
  else
    rm -f "$file"
    die "备份失败，已停止升级；确认数据库状态后再试"
  fi
  # 只留最近 N 份，按文件名里的时间排
  ls -1t backups/pre-*.dump 2>/dev/null | tail -n "+$((KEEP_BACKUPS + 1))" | while read -r old; do
    rm -f "$old"
  done || true
else
  warn "已跳过备份（--no-backup）：迁移只向前，出问题只能人工修结构"
fi

if [ "$TAG" = "$OLD_TAG" ]; then
  warn "目标版本与当前版本相同（${TAG}），只做重建"
fi

# ---------- 2. 构建并重建 ----------
rollback() {
  warn "新版本（${TAG}）没就绪，回退到 ${OLD_TAG}"
  set_env IMAGE_TAG "$OLD_TAG"
  docker compose up -d || warn "回退重建也失败了，需要人工介入：docker compose ps / logs"
  die "升级失败，已回退到 ${OLD_TAG}。库结构不会自动回退，需要时用 backups/ 里的备份恢复"
}

set_env IMAGE_TAG "$TAG"
log "构建 $TAG 镜像"
docker compose build || rollback

log "重建容器（数据卷不动）"
docker compose up -d || rollback

log "等待 $TAG 就绪（最多 ${TIMEOUT} 秒）"
if ! wait_ready; then
  docker compose ps
  docker compose logs --tail 60 backend
  rollback
fi

log "升级完成：$OLD_TAG → $TAG"
printf '\n访问地址：http://localhost:%s\n' "$WEB_PORT"
printf '回退版本：bash scripts/update.sh --tag %s\n' "$OLD_TAG"
