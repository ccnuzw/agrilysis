#!/usr/bin/env bash
# 本地开发入口：Docker 只跑 PostgreSQL / Redis，frontend 与 backend 在宿主机跑。
#
#   bash scripts/dev.sh            # 起依赖 + 后端 + 前端，Ctrl-C 一起停
#   bash scripts/dev.sh stop       # 停掉本脚本启动的后端 / 前端（保留数据库容器）
#   bash scripts/dev.sh status     # 看端口、健康检查与 Docker 依赖
#   bash scripts/dev.sh docker     # 一次性重建并更新本地 Docker 全栈
#
# 可用环境变量：
#   DEV_BACKEND_PORT=8080  DEV_WEB_PORT=5173  DEV_PG_PORT=15432  DEV_REDIS_PORT=16380
#   APP_DATABASE_DSN=...   覆盖默认 dev DSN
#   DEV_PG_USER / DEV_PG_PASSWORD / DEV_PG_DB  默认 postgres / postgres / agrilysis
#   DEV_WATCH=1  DEV_WATCH_INTERVAL=1   后端自动重载开关与轮询间隔（秒）
#   DEV_DISABLE_SYSTEM_PROXY=1          不读取 macOS 系统 HTTP 代理（默认自动读取）
#
# 说明：
# - 数据库结构由 migrations/ 决定，启动时自动执行未跑过的迁移（APP_DATABASE_AUTO_MIGRATE=true）。
# - 鉴权密钥只生成一次，存放在 backend/tmp/dev-auth-secret（已忽略），重启后端不会让令牌全部失效。
# - 前端 HMR 自动生效；Go / 迁移 / 配置改动由内置轮询自动重建并重启后端。
# - DEV_WATCH=0 可关闭后端自动重载，DEV_WATCH_INTERVAL 可调轮询间隔（默认 1s）。
# - docker 子命令会重建 agrilysis-web / agrilysis-backend 镜像并重启 compose 全栈，属于一次性发布动作。

set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEV_COMPOSE="${ROOT}/docker-compose.dev.yml"
DEV_BACKEND_PORT="${DEV_BACKEND_PORT:-8080}"
DEV_WEB_PORT="${DEV_WEB_PORT:-5173}"
DEV_PG_PORT="${DEV_PG_PORT:-15432}"
DEV_REDIS_PORT="${DEV_REDIS_PORT:-16380}"
DEV_PG_USER="${DEV_PG_USER:-postgres}"
DEV_PG_PASSWORD="${DEV_PG_PASSWORD:-postgres}"
DEV_PG_DB="${DEV_PG_DB:-agrilysis}"
DEV_WATCH="${DEV_WATCH:-1}"
DEV_WATCH_INTERVAL="${DEV_WATCH_INTERVAL:-1}"
BACKEND_PID_FILE="${ROOT}/backend/tmp/dev-backend.pid"
WEB_PID_FILE="${ROOT}/web/tmp/dev-web.pid"
BACKEND_LOG="${ROOT}/backend/tmp/dev-backend.log"
WEB_LOG="${ROOT}/web/tmp/dev-web.log"
SECRET_FILE="${ROOT}/backend/tmp/dev-auth-secret"
BACKEND_PID=""
WEB_PID=""
BACKEND_OWNED=0
WEB_OWNED=0
BACKEND_WATCH=0

DOCKER="$(command -v docker 2>/dev/null || true)"
DOCKER="${DOCKER:-/usr/local/bin/docker}"

log() { printf '%s\n' "$*"; }
fail() { printf '错误：%s\n' "$*" >&2; exit 1; }

usage() {
  sed -n '2,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

port_busy() {
  lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
}

kill_port() {
  local port="$1" pids
  pids="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null || true)"
  if [ -n "$pids" ]; then
    # shellcheck disable=SC2086
    kill $pids 2>/dev/null || true
  fi
}

wait_http() {
  local url="$1" tries="${2:-60}" i
  for ((i = 1; i <= tries; i++)); do
    if curl -sf --max-time 2 "$url" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

ensure_docker() {
  [ -x "${DOCKER}" ] || fail "找不到 docker，请先启动 Docker Desktop"
  "${DOCKER}" info >/dev/null 2>&1 || fail "Docker 没有运行，请先启动 Docker Desktop"
}

ensure_tools() {
  command -v go >/dev/null 2>&1 || fail "找不到 go，请先安装 Go 1.26+"
  command -v bun >/dev/null 2>&1 || fail "找不到 bun，请先安装 Bun 1.4+"
  command -v curl >/dev/null 2>&1 || fail "找不到 curl"
  command -v lsof >/dev/null 2>&1 || fail "找不到 lsof"
  command -v openssl >/dev/null 2>&1 || fail "找不到 openssl"
  ensure_docker
}

ensure_deps() {
  ensure_docker
  log "▶ 启动开发依赖（PostgreSQL :${DEV_PG_PORT} / Redis :${DEV_REDIS_PORT}）"
  "${DOCKER}" compose -f "${DEV_COMPOSE}" up -d postgres redis
  local i
  for ((i = 1; i <= 60; i++)); do
    if "${DOCKER}" compose -f "${DEV_COMPOSE}" exec -T postgres \
      pg_isready -U "${DEV_PG_USER}" -d "${DEV_PG_DB}" >/dev/null 2>&1; then
      log "  PostgreSQL 已就绪"
      return 0
    fi
    sleep 1
  done
  fail "PostgreSQL 60 秒内没有就绪，查看：${DOCKER} compose -f ${DEV_COMPOSE} logs postgres"
}

dev_secret() {
  mkdir -p "$(dirname "${SECRET_FILE}")"
  if [ ! -s "${SECRET_FILE}" ]; then
    openssl rand -hex 32 >"${SECRET_FILE}"
    chmod 600 "${SECRET_FILE}"
  fi
  cat "${SECRET_FILE}"
}

# 内置轮询重载：不依赖 watchexec / fswatch，改 Go 或迁移文件后自动重建并重启。
run_backend_watch() {
  local marker="${ROOT}/backend/tmp/.dev-watch-marker"
  local server_pid="" changed first=1
  touch "$marker"
  cleanup_watch() {
    if [ -n "${server_pid}" ]; then
      kill "${server_pid}" 2>/dev/null || true
    fi
    exit 0
  }
  trap cleanup_watch TERM INT
  while true; do
    changed="$(find "${ROOT}/backend" \
      \( -path "${ROOT}/backend/tmp" -o -path "${ROOT}/backend/bin" \) -prune -o \
      -type f \( -name '*.go' -o -name '*.sql' -o -name 'go.mod' -o -name 'go.sum' -o -name '*.yaml' \) \
      -newer "$marker" -print -quit 2>/dev/null || true)"
    if [ "$first" = 1 ] || [ -n "$changed" ]; then
      first=0
      touch "$marker"
      echo "检测到改动，重建后端..." >&2
      if [ -n "${server_pid}" ]; then
        kill "${server_pid}" 2>/dev/null || true
        wait "${server_pid}" 2>/dev/null || true
      fi
      if go build -o tmp/dev-server ./cmd/server; then
        ./tmp/dev-server -c configs/config.example.yaml &
        server_pid=$!
      else
        echo "构建失败，等待下一次改动..." >&2
        server_pid=""
      fi
    fi
    sleep "${DEV_WATCH_INTERVAL}"
  done
}

cleanup() {
  local code=$?
  trap - EXIT INT TERM
  if [ "${BACKEND_OWNED}" = 1 ]; then
    [ -n "${BACKEND_PID}" ] && kill "${BACKEND_PID}" 2>/dev/null || true
    rm -f "${BACKEND_PID_FILE}"
    # go run 会再起一个子进程，按端口兜底清理，避免 Ctrl-C 后残留。
    kill_port "${DEV_BACKEND_PORT}"
  fi
  if [ "${WEB_OWNED}" = 1 ]; then
    [ -n "${WEB_PID}" ] && kill "${WEB_PID}" 2>/dev/null || true
    rm -f "${WEB_PID_FILE}"
    kill_port "${DEV_WEB_PORT}"
  fi
  exit "$code"
}

# macOS 的系统代理（Clash / Surge 等）只对浏览器与 curl 生效；Go 的 http.Client
# 只认 HTTPS_PROXY/HTTP_PROXY。不导出时，后端调用模型供应商会直连被代理接管的
# fake-ip（198.18.0.0/15）并 TLS 重置，表现为「模型供应商暂时不可用」。
detect_system_proxy() {
  if [ "${DEV_DISABLE_SYSTEM_PROXY:-0}" = "1" ] || [ -n "${HTTPS_PROXY:-}" ]; then
    return 0
  fi
  command -v scutil >/dev/null 2>&1 || return 0
  local enabled host port
  enabled="$(scutil --proxy 2>/dev/null | awk '/^ *HTTPSEnable[[:space:]]*:/ {print $3}')"
  host="$(scutil --proxy 2>/dev/null | awk '/^ *HTTPSProxy[[:space:]]*:/ {print $3}')"
  port="$(scutil --proxy 2>/dev/null | awk '/^ *HTTPSPort[[:space:]]*:/ {print $3}')"
  if [ "$enabled" = "1" ] && [ -n "$host" ] && [ -n "$port" ]; then
    export HTTPS_PROXY="http://${host}:${port}"
    export HTTP_PROXY="http://${host}:${port}"
    export NO_PROXY="${NO_PROXY:-localhost,127.0.0.1,::1}"
    log "▶ 后端使用系统 HTTP 代理 ${host}:${port}（DEV_DISABLE_SYSTEM_PROXY=1 可关闭）"
  fi
}

start() {
  ensure_tools
  ensure_deps
  detect_system_proxy
  trap cleanup EXIT INT TERM
  port_busy "${DEV_WEB_PORT}" && fail "端口 ${DEV_WEB_PORT} 已被占用；用 DEV_WEB_PORT=5174 bash scripts/dev.sh"

  mkdir -p "${ROOT}/backend/tmp" "${ROOT}/web/tmp"
  # 清掉上次异常退出留下的失效 pid，避免 stop 误杀无关进程。
  local stale pid
  for stale in "${BACKEND_PID_FILE}" "${WEB_PID_FILE}"; do
    if [ -f "$stale" ]; then
      pid="$(cat "$stale")"
      kill -0 "$pid" 2>/dev/null || rm -f "$stale"
    fi
  done

  if port_busy "${DEV_BACKEND_PORT}"; then
    if ! curl -sf --max-time 2 "http://127.0.0.1:${DEV_BACKEND_PORT}/health" >/dev/null 2>&1; then
      fail "端口 ${DEV_BACKEND_PORT} 已被占用，但不是本项目的健康后端；用 DEV_BACKEND_PORT=8081 bash scripts/dev.sh"
    fi
    local route_code
    route_code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 \
      "http://127.0.0.1:${DEV_BACKEND_PORT}/api/v1/admin/model-providers" || true)"
    if [ "$route_code" = "404" ]; then
      fail "端口 ${DEV_BACKEND_PORT} 上仍是旧后端（没有 /admin/model-providers）；先停掉它，或用 DEV_BACKEND_PORT=8081"
    fi
    log "↷ 复用已在运行的后端 :${DEV_BACKEND_PORT}（请确认它连的是 dev 库；复用进程不会自动重载）"
  else
    local dsn secret
    dsn="${APP_DATABASE_DSN:-host=127.0.0.1 port=${DEV_PG_PORT} user=${DEV_PG_USER} password=${DEV_PG_PASSWORD} dbname=${DEV_PG_DB} sslmode=disable TimeZone=Asia/Shanghai}"
    secret="$(dev_secret)"

    local watch_note=""
    if [ "${DEV_WATCH}" = 1 ]; then
      watch_note="（内置轮询自动重载）"
      BACKEND_WATCH=1
    fi
    log "▶ 启动后端 :${DEV_BACKEND_PORT}${watch_note}（日志：${BACKEND_LOG}）"
    (
      cd "${ROOT}/backend" || exit 1
      export APP_DATABASE_DSN="$dsn" \
        APP_DATABASE_AUTO_MIGRATE=true \
        APP_REDIS_ENABLED=true \
        APP_REDIS_ADDR="127.0.0.1:${DEV_REDIS_PORT}" \
        APP_SERVER_PORT="${DEV_BACKEND_PORT}" \
        APP_SERVER_MODE=debug \
        APP_AUTH_SECRET="$secret" \
        APP_LOG_FORMAT=text
      if [ "${DEV_WATCH}" = 1 ]; then
        run_backend_watch
      else
        exec go run ./cmd/server -c configs/config.example.yaml
      fi
    ) >"${BACKEND_LOG}" 2>&1 &
    BACKEND_PID=$!
    BACKEND_OWNED=1
    echo "${BACKEND_PID}" >"${BACKEND_PID_FILE}"

    if ! wait_http "http://127.0.0.1:${DEV_BACKEND_PORT}/health" 60; then
      tail -n 40 "${BACKEND_LOG}" >&2 || true
      fail "后端没有在 60 秒内通过 /health"
    fi
    log "  后端已就绪：http://127.0.0.1:${DEV_BACKEND_PORT}/health"
  fi

  if [ ! -d "${ROOT}/web/node_modules" ]; then
    log "▶ 安装前端依赖（首次运行）"
    (cd "${ROOT}/web" && bun install) || fail "bun install 失败"
  fi

  log "▶ 启动前端 :${DEV_WEB_PORT}（日志：${WEB_LOG}）"
  (
    cd "${ROOT}/web" || exit 1
    VITE_PROXY_TARGET="http://127.0.0.1:${DEV_BACKEND_PORT}" \
      exec bun run dev -- --host 127.0.0.1 --port "${DEV_WEB_PORT}" --strictPort --bypass-lock
  ) >"${WEB_LOG}" 2>&1 &
  WEB_PID=$!
  WEB_OWNED=1
  echo "${WEB_PID}" >"${WEB_PID_FILE}"

  if ! wait_http "http://127.0.0.1:${DEV_WEB_PORT}/" 60; then
    tail -n 40 "${WEB_LOG}" >&2 || true
    fail "前端没有在 60 秒内起来"
  fi

  log ""
  log "  前端：http://127.0.0.1:${DEV_WEB_PORT}"
  log "  后端：http://127.0.0.1:${DEV_BACKEND_PORT}/health"
  if [ "${BACKEND_OWNED}" = 1 ]; then
    log "  日志：tail -f ${BACKEND_LOG}  |  tail -f ${WEB_LOG}"
    if [ "${BACKEND_WATCH}" = 1 ]; then
      log "  后端改动：内置轮询自动重编译并重启（约 ${DEV_WATCH_INTERVAL}s 内）；前端改动：Vite HMR"
    else
      log "  后端改动：已用 DEV_WATCH=0 关闭自动重载；前端改动：Vite HMR"
    fi
  else
    log "  日志：tail -f ${WEB_LOG}（后端为复用进程，不写日志）"
    log "  后端改动：复用进程不会热重载；先停掉 :${DEV_BACKEND_PORT} 再运行本脚本即可启用"
  fi
  log "  停止：Ctrl-C"
  log ""

  # 前端退出，或本脚本启动的后端退出，就一起收尾；复用的后端只观察健康。
  while kill -0 "${WEB_PID}" 2>/dev/null; do
    if [ "${BACKEND_OWNED}" = 1 ] && ! kill -0 "${BACKEND_PID}" 2>/dev/null; then
      break
    fi
    if [ "${BACKEND_OWNED}" = 0 ] && ! curl -sf --max-time 2 "http://127.0.0.1:${DEV_BACKEND_PORT}/health" >/dev/null 2>&1; then
      log "复用的后端已停止。"
      break
    fi
    sleep 2
  done
  cleanup
}

stop_local() {
  local pid stopped_backend=0 stopped_web=0
  if [ -f "${BACKEND_PID_FILE}" ]; then
    pid="$(cat "${BACKEND_PID_FILE}")"
    kill "$pid" 2>/dev/null || true
    rm -f "${BACKEND_PID_FILE}"
    stopped_backend=1
  fi
  if [ -f "${WEB_PID_FILE}" ]; then
    pid="$(cat "${WEB_PID_FILE}")"
    kill "$pid" 2>/dev/null || true
    rm -f "${WEB_PID_FILE}"
    stopped_web=1
  fi
  [ "$stopped_backend" = 1 ] && kill_port "${DEV_BACKEND_PORT}"
  [ "$stopped_web" = 1 ] && kill_port "${DEV_WEB_PORT}"
  if [ "$stopped_backend" = 1 ] || [ "$stopped_web" = 1 ]; then
    log "已停止本脚本启动的前后端；Docker 依赖保留。"
  else
    log "没有找到本脚本启动的进程；复用的后端或其他 Vite 未动。"
  fi
}

status_local() {
  log "Docker 依赖："
  "${DOCKER}" compose -f "${DEV_COMPOSE}" ps 2>/dev/null || true
  log ""
  log "后端 :${DEV_BACKEND_PORT}  $(curl -sf --max-time 2 "http://127.0.0.1:${DEV_BACKEND_PORT}/health" >/dev/null && echo 'OK' || echo '未启动')"
  log "前端 :${DEV_WEB_PORT}  $(curl -sf --max-time 2 "http://127.0.0.1:${DEV_WEB_PORT}/" >/dev/null && echo 'OK' || echo '未启动')"
  log "日志：${BACKEND_LOG} / ${WEB_LOG}"
}

docker_update() {
  ensure_docker
  cd "${ROOT}" || exit 1
  log "▶ 重建本地 Docker 镜像（web / backend）"
  "${DOCKER}" compose build
  log "▶ 重启 compose 全栈"
  "${DOCKER}" compose up -d
  local web_port
  web_port="$(sed -n 's/^WEB_PORT=//p' "${ROOT}/.env" 2>/dev/null | tail -1)"
  log ""
  log "  本地 Docker 页面：http://127.0.0.1:${web_port:-8080}"
  log "  状态：${DOCKER} compose ps"
}

case "${1:-start}" in
  start) start ;;
  stop) stop_local ;;
  status) status_local ;;
  docker) docker_update ;;
  -h | --help | help) usage ;;
  *) usage; exit 2 ;;
esac