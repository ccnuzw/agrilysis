---
name: ci-check
description: 提交或推送代码前，在本地跑一遍与 GitHub Actions CI 相同的格式、lint、类型、测试和构建检查，并按规则修好再交付。改完代码准备 commit / push / 开 PR、git 钩子报错、CI 挂了要修、或用户提到「跑一下检查」「格式问题」时使用。
---

# 提交前对齐 CI

CI（`.github/workflows/ci.yml`）有两个主 job：**backend**（golangci-lint 增量 + 迁移只增 + go.mod 一致 + build + `go test -race`）和
**web**（oxfmt --check + tsc + oxlint + bun test + build）。本 skill 的目标是：**推上去之前本地就是绿的**。

## 已有的自动约束（不用手动做，但要知道）

1. **git 钩子**：`scripts/install-hooks.sh` 装好后，每次 `git commit` 自动跑 `scripts/check.sh`。
2. **不许跳过钩子**：不用 `--no-verify` / `git commit -n`，不把 `core.hooksPath` 置空。被拦就修问题；确认钩子本身坏了再停下来问。
3. **守卫步骤**：`check.sh` 里有六道 lint 查不到的守卫——handler 里不许 `c.JSON`（A6）、内部包不许 `fmt.Print*`（E9）、
   已发布迁移只能新增（G7）、`web/src` 里除 `index.css` 外不许写色值（V1）、动效参数不许写数字（V7）、
   `.claude/skills` 目录内文件与 `skills-lock.json` 一致（G11）。
   看清单：`bash scripts/check.sh --list-guards`。
4. **CHANGELOG**：开发时不改 `CHANGELOG.md` 与 `VERSION`，发版时统一整理（G9）。
5. **本地门禁已对齐 CI**：`check.sh` 跑 `go mod tidy -diff` 与 `go test -race`；迁移冒烟需要库，
   用 `DB_SMOKE=1 bash scripts/check.sh backend` 打开。`SKIP_RACE=1` 只在没装 race 运行时才用。
6. **UI 门禁在 CI**：`ui` job 跑 `scripts/ui-check.mjs`，量对比度、断行/截断、三档溢出（V3/V4/V6）。
   本地先起前端再跑同一脚本；推上去前先看一遍。

## 交付前流程

```bash
bash scripts/check.sh --fix      # 先自动格式化再检查；想先看问题就去掉 --fix
SKIP_TESTS=1 bash scripts/check.sh   # 快速版：不跑测试
DB_SMOKE=1 bash scripts/check.sh backend   # 有库时补跑迁移 up x2 + status
bash scripts/check.sh web        # 只跑某一端
bash scripts/check.sh skills     # 只校验技能指纹
bash scripts/check.sh --all      # 不看改动，全跑（含技能锁）
```

全部 ✓ 再 commit。失败项按下面「常见失败」处理，修完重跑失败项，最后整体再跑一遍。
交付说明里写清跑了哪些检查、结果如何；跑不了的（比如本机没有 PostgreSQL，集成测试会 Skip）要明说。

**改了界面再加一步**：`node scripts/ui-check.mjs`（量对比度、断行、溢出；先起好前端，Playwright 的安装方式见脚本头注释）。
CI 的 `ui` job 会跑同一脚本。它查的 V3 / V4 / V6 是静态检查完全覆盖不到的，`check.sh` 全绿也不代表界面没坏。

## 常见失败与修法

| 报错 | 原因 | 修法 |
| --- | --- | --- |
| `File is not properly formatted (gofmt/goimports)` | Go 没格式化或 import 分组不对 | `cd backend && golangci-lint fmt ./...` |
| `Format issues found in above N files` | 前端没用 oxfmt | `cd web && bun run format`；单文件：`bun node_modules/oxfmt/bin/oxfmt <文件>` |
| `cognitive complexity N ... (> 20) (gocognit)` | 分支嵌套太深 | 拆小函数、提前 return、表驱动；**不要**加 `//nolint` 糊过去 |
| `funlen`：超过 80 行 / 50 条语句 | 函数太长 | 按步骤拆函数 |
| `depguard`：`import ... is not allowed` | 违反分层（service 引 gin / handler 引 repository / model 引内部包） | 按 `backend/AGENTS.md` 的依赖方向改 |
| `exported ... should have comment` | 导出符号缺中文注释 | 补「以名字开头」的注释（R4） |
| oxlint `no-unused-vars` | 未用变量 / import | 删掉；确实要预留的用 `_` 前缀 |
| tsc 报错 | 类型不对 | 修类型，不用 `any` / `@ts-ignore` 绕过 |
| 测试失败 | 行为变了测试没跟上，或断言依赖时间 / 顺序 | 先判断是代码错还是测试过期；异步用轮询 + 超时（T8） |

## 本机的坑

- **`BUN_OPTIONS` 带 `--preload`** 时，`bun run <脚本>` 只打印帮助并**返回 0**——看起来通过，其实什么都没跑。
  `check.sh` 已经 `unset` 了；手动在 `web/` 跑脚本前也要先 `unset BUN_OPTIONS`。
- **本机默认 node 版本**可能较旧，`node_modules/.bin/oxfmt` 会报 `ERR_UNKNOWN_FILE_EXTENSION`，
  用 `bun node_modules/oxfmt/bin/oxfmt`。
- **不要顺手格式化无关文件**：`--fix` 会格式化整个端，有别人未提交改动时改用单文件格式化。
- **macOS 自带的 bash 是 3.2**，`check.sh` 只用 3.2 支持的语法；改脚本时不要用关联数组、`mapfile`。
