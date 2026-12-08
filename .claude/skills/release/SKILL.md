---
name: release
description: 发版与回退。按 VERSION / CHANGELOG / v* tag 三方一致契约，先跑全量检查，再整理版本日志、提交、打标签、推送，并验证 CI 与部署。用户提到「发版」「打 tag」「发布版本」「版本日志」时使用。
---

# 发版

本技能把「发一个版本」拆成可检查的步骤。**开发期不碰 `VERSION` 与 `CHANGELOG.md`；只有本技能在发版时改。**

## 硬约束（G9）

- `VERSION` = `CHANGELOG.md` 最新段落号 = 推送的 `v*` 标签，三者必须一致。
- 已发布的 migration 永不改、不删、不改名；首个 `v*` tag 是迁移不可变守卫的启用点。
- 不改写已推送的历史；标签推错了，先确认没人部署，再删远端标签重打，否则只能发新补丁。
- 不跳过 Git 钩子；发版前 `bash scripts/check.sh --all` 必须全绿。

## 版本号

- 语义化：修 bug 发 patch，加兼容功能发 minor，破坏契约发 major。
- 首次发布用 `v0.1.0`；它同时激活迁移守卫与 CI 的 release-check。
- 版本号只写进 `VERSION`，不散落到代码与文档。

## 流程

### 1. 预检

```bash
git status --short          # 必须是干净工作区；有改动先提交或回退
bash scripts/check.sh --all # 全量检查，全绿再进行
git fetch origin --tags
```

未定的设计决策不能带上线；`docs/design/` 里有 `待确认` 且阻塞本次发布的，先停下来。

### 2. 起草 CHANGELOG

```bash
git log --oneline "$(git describe --tags --abbrev=0 2>/dev/null || echo HEAD~20)"..HEAD
```

按「用户能感受到的变化」归类，不写函数名、文件名。顶部保留 `[Unreleased]` 空段；新版本段格式：

```markdown
## [0.2.0] - 2026-12-08

### Added
- 用户可以用邮箱找回密码。

### Fixed
- 数据库断开时返回 503，不再显示白屏。
```

### 3. 改版本并验证

1. 改 `VERSION` 为新版本号（不带 `v`）。
2. 在 `CHANGELOG.md` 顶部加新段落。
3. 若技能文件有改动，先 `node scripts/skills-lock.mjs --write`。
4. 再跑 `bash scripts/check.sh --all`。

### 4. 提交与打标签

```bash
git add VERSION CHANGELOG.md skills-lock.json
git commit -m "chore(release): vX.Y.Z"
git tag -a "vX.Y.Z" -m "vX.Y.Z"
git push origin master
git push origin "vX.Y.Z"
```

提交信息按仓库的 Conventional Commits，`type` 后用半角冒号。

### 5. 验证与部署

1. CI 的 `release-check` 校验 `VERSION` / `CHANGELOG` / tag 三方一致，且 `backend` / `web` / `ui` 全过。
2. 部署：`bash scripts/update.sh --tag vX.Y.Z`。
3. 验证：`/health`、`/ready`、关键接口冒烟；确认 `VERSION` 与 tag 一致。

### 6. 回退

- 部署失败：`bash scripts/update.sh --tag <上一个版本>`。
- 标签错了但没人部署：删远端 tag 后重打；已有人部署：不改历史，发新 patch。
- 数据库回退：只按 Expand–Contract 的上一版镜像回退，不手工改已发布迁移。

## 检查清单

| 项 | 通过标准 |
| --- | --- |
| 工作区 | 干净，改动都已提交 |
| 全量检查 | `bash scripts/check.sh --all` 全绿 |
| 版本契约 | `VERSION`、CHANGELOG 段号、tag 三者一致 |
| 技能锁 | 有技能改动时 `skills-lock.json` 已更新 |
| 迁移 | 没有改已发布迁移；首个 tag 前已确认迁移可执行 |
| 部署 | `/health`、`/ready` 正常，回退 tag 可用 |

## 失败处理

- `release-check` 报版本不一致：只改 `VERSION` 或 CHANGELOG 段落号，别改 tag 语义。
- 迁移冒烟失败：修迁移，新增文件；不要改已发布文件。
- CI 绿但部署后异常：按回退小节退到上一个 tag，再排查。