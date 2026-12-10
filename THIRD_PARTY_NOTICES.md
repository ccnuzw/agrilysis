# 第三方组件与素材

本项目原创代码以根目录 [LICENSE](LICENSE) 的 Apache License 2.0 发布。
下列内容来自第三方，**不适用本项目许可证**，按其各自的许可证分发。

| 位置 | 内容 | 许可证 / 来源 |
|---|---|---|
| `.claude/skills/**` | 从 video-canvas 迁移的技能与数据；迁移清单见 [UPSTREAM.md](.claude/skills/UPSTREAM.md) | 各目录自带条款；`ui-styling` 附 Apache-2.0 |
| `.claude/skills/ui-styling/LICENSE.txt` | ui-styling 技能 | Apache License 2.0 |
| `.claude/skills/ui-ux-pro-max/data/phosphor-icons-upstream.json` | Phosphor Icons 元数据 | MIT（`@phosphor-icons/core`） |
| `.claude/skills/ui-ux-pro-max/data/google-font-licenses.json` | Google Fonts 许可信息 | 各字体原许可证（多为 SIL OFL 1.1） |
| `backend/internal/agent/llm/facts_catalog.json` | 模型元数据目录，由 `scripts/model-facts.mjs` 从 models.dev 裁剪 | MIT（models.dev），快照 2026-12-09 |
| `backend/go.mod`、`web/package.json` 及锁文件 | Go 模块与 npm 依赖 | 各模块 / 包自带许可证 |

分发本仓库或镜像时，请保留上述许可证与版权声明。新增第三方代码或素材时，在同一 PR 里更新本文件。
