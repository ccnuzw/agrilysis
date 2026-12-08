# Changelog

所有重要变更都会记录在此文件中。开发期不改本文件，发版时统一整理，规则见 [CONTRIBUTING.md](CONTRIBUTING.md#版本日志changelog)。

## [Unreleased]

## [0.1.0] - 2026-12-08

### 新增

- 从 yumi 全栈底座初始化 AgriLysis，保留后端分层、鉴权、迁移器、前端设计系统与检查链。
- 全仓改名：Go module、imports、Web 包名、Compose 服务、数据库名、环境变量示例与文档统一为 `agrilysis`。
- 目标架构设计：数据面与智能体分离、数值由确定性代码计算、LLM 只通过工具取数。
- 新增技能锁（G11）与 release 技能，延续 VERSION / CHANGELOG / tag 三方一致契约。

### 说明

- 本版本只有底座，农产品分析业务尚未开始。
- Git 历史从本仓第一次提交开始，不继承 yumi 历史。