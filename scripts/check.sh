#!/usr/bin/env bash
# 本地跑一遍和 .github/workflows/ci.yml 相同的检查，只跑改动涉及的端。
#
# 用法：
#   bash scripts/check.sh            # 按改动自动选 web / backend
#   bash scripts/check.sh --fix      # 先自动格式化（web 用 oxfmt，backend 用 golangci-lint fmt）
#   bash scripts/check.sh --all      # 不看改动，所有存在的端全跑
#   bash scripts/check.sh web backend   # 只跑指定端
#   bash scripts/check.sh skills        # 只校验 .claude/skills 与 skills-lock.json
#   SKIP_TESTS=1 bash scripts/check.sh  # 只跑格式 / 类型 / lint / 构建，跳过测试
#   SKIP_RACE=1 bash scripts/check.sh   # 跳过 go test -race（本机没装 race 运行时才用）
#   DB_SMOKE=1 bash scripts/check.sh backend   # 额外跑迁移 up 两次 + status（需要可连的库）
#   bash scripts/check.sh --list-guards # 列出全部守卫与对应规则编号
#
# 注意：BUN_OPTIONS 里带 --preload 时 `bun run <脚本>` 会打印帮助并返回 0（假通过），这里统一清掉它。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1
unset BUN_OPTIONS

FIX=0
ALL=0
LIST_GUARDS=0
TARGETS=()

for arg in "$@"; do
  case "$arg" in
    --fix) FIX=1 ;;
    --all) ALL=1 ;;
    --list-guards) LIST_GUARDS=1 ;;
    backend | web | agent | cli | skills) TARGETS+=("$arg") ;;
    *)
      echo "未知参数：$arg" >&2
      exit 2
      ;;
  esac
done

if [ "$LIST_GUARDS" -eq 1 ]; then
  cat <<'EOF'
守卫清单（linter 查不到、提交前必须过的）：
  响应守卫（A6）   handler 里不出现 c.JSON / AbortWithStatusJSON
  print 守卫（E9） internal/ 里不出现 fmt.Print*
  迁移只增（G7）   已发布的迁移未被修改 / 删除 / 改名
  色值守卫（V1）   web/src 里除 index.css 外不出现色值字面量
  动效守卫（V7）   动效参数引用 lib/motion 常量，不写数字字面量
  技能锁（G11）     .claude/skills 目录内全部文件与 skills-lock.json 一致
  金标准评测（红线⑦） 接入 backend/internal/tests/eval 后自动跑；未接入则跳过并提示
EOF
  exit 0
fi

# 只跑实际存在的端；将来加 agent/ cli/ 不用改脚本
AVAILABLE=()
for t in backend web agent cli; do
  [ -d "$ROOT/$t" ] && AVAILABLE+=("$t")
done
[ -d "$ROOT/.claude/skills" ] && AVAILABLE+=("skills")

if [ ${#TARGETS[@]} -eq 0 ]; then
  if [ "$ALL" -eq 1 ]; then
    TARGETS=("${AVAILABLE[@]}")
  else
    changed=""
    if git rev-parse --git-dir >/dev/null 2>&1; then
      base="$(git merge-base HEAD master 2>/dev/null || git merge-base HEAD origin/master 2>/dev/null || echo HEAD)"
      changed="$({
        git diff --name-only "$base" 2>/dev/null
        git diff --name-only 2>/dev/null
        git ls-files --others --exclude-standard 2>/dev/null
      } | sort -u)"
    fi
    if [ -z "$changed" ]; then
      # 不在 git 仓库、或还没有任何改动：按全量检查，宁多跑不漏跑
      echo "提示：没有可识别的改动（非 git 仓库或工作区干净），按全量检查。"
      TARGETS=("${AVAILABLE[@]}")
    else
      for t in "${AVAILABLE[@]}"; do
        grep -q "^$t/" <<<"$changed" && TARGETS+=("$t")
      done
      grep -q "^\.claude/skills/" <<<"$changed" && TARGETS+=("skills")
      if [ ${#TARGETS[@]} -eq 0 ]; then
        echo "改动不涉及 backend/ web/ 或 .claude/skills/，无需检查。"
        exit 0
      fi
    fi
  fi
fi

FAILED=()
step() { # step <名称> <目录> <命令...>
  local name="$1" dir="$2"
  shift 2
  printf '\n\033[1m▶ %s\033[0m  (%s)\n' "$name" "$dir"
  if (cd "$ROOT/$dir" && "$@"); then
    printf '\033[32m✓ %s\033[0m\n' "$name"
  else
    printf '\033[31m✗ %s\033[0m\n' "$name"
    FAILED+=("$name")
  fi
}

guard() { # guard <名称> <命令...>
  local name="$1"
  shift
  printf '\n\033[1m▶ %s\033[0m  (守卫)\n' "$name"
  if "$@"; then
    printf '\033[32m✓ %s\033[0m\n' "$name"
  else
    printf '\033[31m✗ %s\033[0m\n' "$name"
    FAILED+=("$name")
  fi
}

want_tests() { [ "${SKIP_TESTS:-0}" != "1" ]; }

# 优先用 ripgrep：本机 grep 偶发假阴性，空结果不能当「没问题」的证据
search_code() { # search_code <pattern> <path>
  if command -v rg >/dev/null 2>&1; then
    rg -n --no-heading --color never -e "$1" "$2" 2>/dev/null || true
  else
    grep -rnE "$1" "$2" 2>/dev/null || true
  fi
}

# A6：handler 里不许直接写响应
guard_response() {
  local hits
  hits="$(search_code 'c\.JSON|AbortWithStatusJSON' backend/internal/handler)"
  if [ -z "$hits" ]; then
    return 0
  fi
  echo "A6 违反：handler 不许直接写响应，请用 response.OK / OKPage / Accepted / Fail"
  echo "$hits"
  return 1
}

# E9：不用 fmt.Print*（main 里的 fmt.Fprintf 用于启动期报错，不在此范围）
guard_print() {
  local hits
  hits="$(search_code 'fmt\.Print(f|ln)?\(' backend/internal)"
  if [ -z "$hits" ]; then
    return 0
  fi
  echo "E9 违反：内部包不许用 fmt.Print*，请用 internal/pkg/logger"
  echo "$hits"
  return 1
}

# rg_hits [--glob PATTERN]... -- <pattern> <path>
# 带文件过滤的搜索：优先 ripgrep（本机 grep 偶发假阴性），没有 rg 时把
# --glob 翻成 grep 的 --include / --exclude，两边的过滤条件保持一致。
rg_hits() {
  local globs=() pattern path g
  while [ "$1" = "--glob" ]; do
    globs+=("$2")
    shift 2
  done
  [ "${1:-}" = "--" ] || return 2
  shift
  pattern="${1:-}" path="${2:-}"

  if command -v rg >/dev/null 2>&1; then
    local args=()
    for g in "${globs[@]}"; do
      args+=(--glob "$g")
    done
    rg -n --no-heading --color never "${args[@]}" -e "$pattern" "$path" 2>/dev/null || true
    return 0
  fi

  local gopts=()
  for g in "${globs[@]}"; do
    case "$g" in
      !*) gopts+=(--exclude="${g#!}") ;;
      *) gopts+=(--include="$g") ;;
    esac
  done
  grep -rnE "${gopts[@]}" "$pattern" "$path" 2>/dev/null || true
}

# V1：颜色只能来自 token 层。index.css 是唯一定义处，其余文件出现色值字面量一律打回
guard_colors() {
  local hits
  hits="$(rg_hits --glob '!index.css' -- '#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(|oklch\(' web/src)"
  if [ -z "$hits" ]; then
    return 0
  fi
  echo "V1 违反：颜色只能来自 token 层（web/src/index.css），组件与页面里不许写色值字面量"
  echo "        缺 token 时在 :root 与 .dark 各补一对，再用语义类引用"
  echo "$hits"
  return 1
}

# V7：动效参数只许引用 lib/motion.ts 的常量，不写魔法数
guard_motion() {
  local hits
  hits="$(rg_hits --glob '*.ts' --glob '*.tsx' --glob '!motion.ts' \
    -- 'duration:\s*[0-9]|stiffness:\s*[0-9]|damping:\s*[0-9]|mass:\s*[0-9]|ease:\s*\[' web/src)"
  if [ -z "$hits" ]; then
    return 0
  fi
  echo "V7 违反：动效参数请引用 @/lib/motion 的常量（DURATION / SPRING / EASE_OUT），不要写数字字面量"
  echo "$hits"
  return 1
}

# G7：已发布的迁移只能新增
guard_migrations() {
  if ! git rev-parse --git-dir >/dev/null 2>&1; then
    echo "非 git 仓库，跳过"
    return 0
  fi
  local tag
  tag="$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)"
  if [ -z "$tag" ]; then
    echo "提示：尚无 v* 标签，迁移不可变守卫未启用；发版前的迁移仍可调整，首次发布请打基线 tag（G7）。"
    return 0
  fi
  local changed
  changed="$(git diff --name-status "$tag" -- backend/migrations/ 2>/dev/null | grep -v '^A' || true)"
  if [ -z "$changed" ]; then
    return 0
  fi
  # 变量紧邻中文标点时必须写 ${tag}：UTF-8 locale 下 bash 会把「tag，」当成一个变量名，
  # 报 unbound variable（set -u 下直接退出）。
  echo "G7 违反：相对 ${tag}，以下迁移文件被修改、删除或改名（已发布的迁移只能新增）："
  echo "$changed"
  return 1
}

# 红线⑦：金标准评测集入口。接入 backend/internal/tests/eval 后自动纳入提交前检查，
# 未接入时跳过并提示（不伪装成「检查过」）。
guard_golden_eval() {
  if [ ! -d "$ROOT/backend/internal/tests/eval" ]; then
    echo "提示：尚无金标准评测集（backend/internal/tests/eval），评测门禁暂未启用（红线⑦）。"
    return 0
  fi
  (cd "$ROOT/backend" && go test ./internal/tests/eval/...)
}

for t in "${TARGETS[@]}"; do
  case "$t" in
    skills)
      guard "技能锁（G11）" node scripts/skills-lock.mjs --check
      ;;
    backend)
      guard "响应守卫（A6）" guard_response
      guard "print 守卫（E9）" guard_print
      guard "迁移只增（G7）" guard_migrations
      guard "金标准评测（红线⑦）" guard_golden_eval
      if [ "$FIX" -eq 1 ]; then
        step "backend 自动格式化" backend golangci-lint fmt ./...
      fi
      if [ "$ALL" -eq 1 ]; then
        # --all 必须真的全量：增量模式在干净工作区下会「0 文件通过」，属于假绿
        step "backend golangci-lint（全量）" backend golangci-lint run ./...
      else
        base="$(git merge-base HEAD master 2>/dev/null || echo HEAD)"
        step "backend golangci-lint（增量，含 gofmt/goimports）" backend \
          golangci-lint run --new-from-merge-base="$base" ./...
      fi
      step "backend 构建" backend go build ./...
      # 与 CI 的 `go mod tidy` 后 diff 一致，但 -diff 不修改工作区。
      step "backend go.mod/go.sum 一致（tidy -diff）" backend go mod tidy -diff
      if [ "${DB_SMOKE:-0}" = "1" ]; then
        # 与 CI 的迁移冒烟一致：全新库建结构、第二次无待执行、status 可读。
        # 本地默认不跑：没起库时这一步必然失败，不能把它伪装成「检查过」。
        step "backend 迁移冒烟（up x2 + status）" backend bash -c \
          'go run ./cmd/migrate -c configs/config.example.yaml up && go run ./cmd/migrate -c configs/config.example.yaml up && go run ./cmd/migrate -c configs/config.example.yaml status'
      else
        echo "提示：未设 DB_SMOKE=1，跳过迁移冒烟；CI 会跑（G7）。"
      fi
      if want_tests; then
        if [ -z "${TEST_DATABASE_DSN:-}" ]; then
          echo "提示：未设置 TEST_DATABASE_DSN，连库测试会 t.Skip；本地绿不代表 CI 的集成路径跑过。"
        fi
        if [ "${SKIP_RACE:-0}" = "1" ]; then
          echo "提示：SKIP_RACE=1，本次不跑 -race；CI 仍会跑 go test -race（T9）。"
          step "backend 测试（go test）" backend go test ./...
        else
          step "backend 测试（go test -race）" backend go test -race ./...
        fi
      fi
      ;;
    web)
      if [ ! -d "$ROOT/web/node_modules" ]; then
        echo
        echo "web/node_modules 不存在，先跑：cd web && bun install"
        FAILED+=("web 依赖未安装")
        continue
      fi
      guard "色值守卫（V1）" guard_colors
      guard "动效守卫（V7）" guard_motion
      if [ "$FIX" -eq 1 ]; then
        step "web 自动格式化" web bun run format
      fi
      step "web 格式检查（oxfmt --check）" web bun run format:check
      step "web 类型检查（tsc）" web bun run typecheck
      step "web lint（oxlint）" web bun run lint
      want_tests && step "web 测试（bun test）" web bun run test
      step "web 构建" web bun run build
      ;;
    agent)
      if [ ! -d "$ROOT/agent/node_modules" ]; then
        echo
        echo "agent/node_modules 不存在，先跑：cd agent && npm ci"
        FAILED+=("agent 依赖未安装")
        continue
      fi
      if [ "$FIX" -eq 1 ]; then
        step "agent 自动格式化" agent npm run format
      fi
      step "agent 格式检查" agent npm run format:check
      step "agent lint" agent npm run lint
      step "agent 类型检查" agent npm run typecheck
      want_tests && step "agent 测试" agent npm test
      step "agent 构建" agent npm run build
      ;;
    cli)
      if [ ! -d "$ROOT/cli/node_modules" ]; then
        echo
        echo "cli/node_modules 不存在，先跑：cd cli && npm ci"
        FAILED+=("cli 依赖未安装")
        continue
      fi
      if [ "$FIX" -eq 1 ]; then
        step "cli 自动格式化" cli npm run format
      fi
      step "cli 格式检查" cli npm run format:check
      step "cli lint" cli npm run lint
      step "cli 类型检查" cli npm run typecheck
      want_tests && step "cli 测试" cli npm test
      step "cli 构建" cli npm run build
      ;;
  esac
done

echo
if [ ${#FAILED[@]} -eq 0 ]; then
  printf '\033[32m全部通过（%s）\033[0m\n' "${TARGETS[*]}"
  exit 0
fi
printf '\033[31m未通过：\033[0m\n'
printf '  - %s\n' "${FAILED[@]}"
exit 1
