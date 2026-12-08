# Skills 上游锁

记录从 video-canvas 迁移技能时的上游版本，方便日后对比、只覆盖单个技能。

| 项 | 值 |
| --- | --- |
| 上游仓库 | `~/Progame/video-canvas` |
| 上游 commit | `bf123024` |
| 上游日期 | 2026-12-07 |
| 同步日期 | 2026-12-08 |
| 本仓库策略 | 只搬不改编；`ci-check` 与 `ui-design` 为自研，不从上游覆盖 |

## 迁移清单

- 自研（不随上游更新）：`ci-check`、`ui-design`、`release`
- 改编（同步前先看 diff）：`design`
- 原样搬运：其余 22 个目录
- 指纹：`skills-lock.json` 由 `node scripts/skills-lock.mjs --write` 生成，改技能后必须重跑

## 同步方法

```bash
SRC=~/Progame/video-canvas
cp -R "$SRC/.claude/skills/design-system" .claude/skills/design-system
cp -R "$SRC/.agents/skills/animate"        .claude/skills/animate
```

只覆盖单个技能，不要整体覆盖。同步后更新上表的 commit 与日期，并跑 `git status` 确认改动范围。