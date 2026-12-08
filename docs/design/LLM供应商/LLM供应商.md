# LLM 供应商（Provider）

> 范围：定义 `agent/llm` 的 Provider 契约、第一版 OpenAI 兼容实现、错误/重试/流式与观测边界；不含 prompt 管理、工具执行与 RAG。
> 配套：[目标架构](../目标架构/目标架构.md) D3/D6、`backend/internal/`、`backend/configs/config.example.yaml`。
> 日期：2026-12-08。状态：**草案**。

---

## 1. 设计摘要

**问题**：目标架构定了「LLM 只通过工具取数、先接一家供应商」，但没有可落地的 Provider 契约：请求/响应长什么样、流式怎么回、超时重试怎么定、错误怎么翻译、密钥和成本怎么管，都没成文。

**可选项**：直接引入某家官方 SDK；或者先写一个薄接口 + 标准库 HTTP 的 OpenAI 兼容实现；或者一次做多供应商路由。

**推荐结论**：

| #   | 决定 | 一句话 |
| --- | ---- | ------ |
| D1  | Provider 只做一次模型调用的传输 | 不负责 prompt 拼装、工具执行、会话存储；这些在 Agent 编排层 |
| D2  | 第一版走 OpenAI 兼容 HTTP | 覆盖 OpenAI / DeepSeek / Qwen 等兼容端点；不引 SDK，用 `net/http` + `encoding/json` |
| D3  | 单供应商、服务端配置 | Provider、base_url、model、超时、重试全部来自配置；密钥只走 `APP_LLM_API_KEY` |
| D4  | 统一请求/响应类型 | 支持 system/user/assistant/tool 消息、tool 定义与 tool_call、usage 统计；同时支持非流式与流式 |
| D5  | 错误分类后再翻译 | 供应商错误折成 `30001–30006`；429/5xx/超时有限重试，4xx 不重试，流式已开始不重试 |
| D6  | 成本可观测 | 每次调用记录 provider/model/latency/tokens/估算成本/request_id；默认不记录 prompt 正文 |
| D7  | 预算在编排层执行 | Provider 只返回 usage；按用户/按天的预算与用量落库由上层做 |
| D8  | 安全边界写死 | base_url 只能来自服务端配置；限制响应体大小；密钥不落库、不回传、不进日志 |
| D9  | 测试不依赖外网 | 单测用 fake Provider；兼容层用 `httptest.Server` 覆盖成功、429、超时、坏 JSON、流式分片 |

**分期**：

| 期  | 内容 | 依赖 | 预估改动 |
| --- | ---- | ---- | -------- |
| 一  | 接口 + OpenAI 兼容非流式/流式 + 错误重试 + 单测 | 无 | 新包 `internal/agent/llm` + 配置 |
| 二  | 用量落库、按用户预算、报告生成接入 | 数据表与任务队列 | 单独设计 |
| 三  | 多供应商路由、模型降级 | 真实需求 | 单独设计 |

---

## 2. 项目现状

| 事实 | 证据 |
| ---- | ---- |
| 目标架构已定「LLM 不直连数据库、工具取数」 | `docs/design/目标架构/目标架构.md` D3/D6 |
| 后端尚无 `agent` / `llm` 包与任何模型调用 | `backend/internal/` 目录 |
| 配置层是 Viper + `APP_` 环境变量 | `backend/internal/config/config.go` |
| 错误码段：1xxxx 通用、2xxxx 用户、3xxxx 业务 | `backend/internal/pkg/errcode/errcode.go` |
| 现有日志是 `log/slog` 结构化输出 | `backend/internal/pkg/logger/` |
| 部署为单实例 Docker Compose | `docker-compose.yml` |

---

## 3. 设计

### 3.1 分层与接口

```mermaid
flowchart LR
  A[Agent 编排层] -->|Request| P[agent/llm.Provider]
  P -->|HTTP| V[LLM 供应商]
  P -->|Response / Delta / Usage| A
  A --> T[工具层]
  T --> D[(PostgreSQL)]
```

- **Provider 职责**：发一次请求、解析一次响应/流、返回 usage 与标准化错误。
- **编排层职责**：拼 prompt、决定是否调用工具、执行工具、把工具结果回填给模型、落库、预算控制。
- **不做**：Provider 不读数据库、不执行工具、不存会话。

### 3.2 请求与响应类型

```go
// Provider 是一次模型调用的传输抽象。
type Provider interface {
    Complete(ctx context.Context, req Request) (*Response, error)
    Stream(ctx context.Context, req Request, onDelta func(Delta) error) (*Response, error)
}

type Request struct {
    Model       string        // 空则用配置默认值
    Messages    []Message
    Tools       []Tool
    MaxTokens   int
    Temperature float64
}

type Message struct {
    Role       string        // system / user / assistant / tool
    Content    string
    ToolCalls  []ToolCall    // assistant 消息里的工具调用
    ToolCallID string        // tool 消息对应哪次调用
}

type Tool struct {
    Name        string
    Description string
    Parameters  json.RawMessage // JSON Schema
}

type Response struct {
    Content      string
    ToolCalls    []ToolCall
    FinishReason string
    Usage        Usage
}

type Usage struct {
    PromptTokens     int
    CompletionTokens int
}
```

- 流式回调 `Delta` 只携带增量文本或工具调用增量；`Stream` 在结束时返回完整 `Response`（含 usage）。
- 前端 SSE 事件由编排层映射，Provider 不直接写 HTTP 响应。

### 3.3 供应商实现与配置

- **第一版**：`openai-compatible`。请求 `POST {base_url}/chat/completions`，Bearer `API key`。
- **适配点**：不同供应商的字段差异（如 `max_tokens` vs `max_completion_tokens`）收敛在适配器内部，不泄漏给编排层。
- **配置**：

```yaml
llm:
  enabled: false
  provider: openai-compatible
  base_url: https://api.deepseek.com/v1
  api_key: ""            # 只允许 APP_LLM_API_KEY 注入
  model: deepseek-chat
  timeout: 60s
  max_retries: 2
  max_tokens: 4096
  temperature: 0.2
  max_response_bytes: 1048576
  pricing:
    input_per_1m_usd: 0
    output_per_1m_usd: 0
```

- `enabled=false` 时不构造 Provider；依赖它的功能显式报 `30001`，不静默降级到假回答。

### 3.4 错误、重试与超时

| 码 | 含义 | HTTP | 重试 |
| --- | --- | --- | --- |
| `30001` | LLM 未配置 | 500 | 否 |
| `30002` | 供应商鉴权失败 | 503 | 否 |
| `30003` | 供应商限流 | 503 | 是（带 `Retry-After`） |
| `30004` | 供应商超时 | 503 | 是 |
| `30005` | 供应商响应无法解析 | 502 | 否 |
| `30006` | 预算超限 | 429 | 否 |

- 429 / 5xx / 网络超时：指数退避 + 抖动，最多 `max_retries` 次。
- 400 / 401 / 403：不重试，直接翻译为对应业务错误。
- 流式响应一旦开始输出，不重试；由编排层决定是否提示用户重试。
- 每次调用受 `context` 超时约束；超时包括连接、首字节与整体读取。

### 3.5 可观测与成本

- 每次调用一条结构化日志：`request_id`、`provider`、`model`、`latency_ms`、`prompt_tokens`、`completion_tokens`、`estimated_cost_usd`、`finish_reason`、`error_code`。
- **默认不记录 prompt / completion 正文**；排障需要时用显式 debug 开关，且日志脱敏。
- 价格表来自配置，不写死在代码；未知模型不估算成本，标 `pricing_missing`。
- 预算：编排层按 `user_id + day` 汇总用量；超限返回 `30006`。落库表与清理策略在二期设计。

### 3.6 安全

- API key 只从 `APP_LLM_API_KEY` 读取；不写 `config.example.yaml`、不返回前端、不进日志、不存数据库。
- `base_url` 只允许服务端配置；若将来支持用户自带端点，必须做域名白名单与私网地址拦截（SSRF）。
- 响应体读取加 `max_response_bytes` 上限，避免异常大响应打爆内存。
- 强制 HTTPS；本地调试允许 `http://127.0.0.1` 走显式开关。
- 供应商返回的内容视为不可信输入：只作为文本展示，不拼进 SQL、不直接执行。

---

## 4. 数据与接口

### 4.1 对外接口

本设计不新增前端 API；Provider 只被 Agent 编排层调用。前端 SSE 契约在「异步与推送」设计里定。

### 4.2 新增配置

见 3.3；同时需要在 `backend/README.md` 的配置表中登记，并补 `APP_LLM_API_KEY` 的部署说明。

### 4.3 新增错误码

`30001–30006` 写入 `errcode`，并同步 `backend/README.md` 错误码表。已发布数值不改。

### 4.4 代码位置

```text
backend/internal/agent/llm/
├── provider.go        # Provider、Request/Response/Message/Tool/Usage 类型
├── openai.go          # OpenAI 兼容实现
├── errors.go          # 供应商错误 → 业务错误
└── provider_test.go   # fake + httptest（实际放 internal/tests/agent/llm）
```

测试按 T2 放 `backend/internal/tests/agent/llm/`，不与被测包混放。

---

## 5. 风险与回退

- **风险**：供应商 API 字段漂移；适配器与契约测试要能快速暴露。
- **风险**：流式连接中断；编排层必须能区分「已输出部分内容」与「完全失败」。
- **风险**：成本失控；预算检查必须在调用前做，不能只在事后记账。
- **风险**：密钥泄露；密钥轮换流程与部署文档要同步补。
- **回退**：Provider 是新增包，回退代码即可；配置关闭 `llm.enabled` 后不影响鉴权与现有功能。

---

## 6. 待确认问题

| #   | 问题 | 状态 |
| --- | ---- | ---- |
| Q1  | 第一家供应商与模型（目标架构 Q3） | 待确认 |
| Q2  | 单次/每月预算上限与超限行为 | 待确认 |
| Q3  | 第一版是否需要 tool calling，还是先纯文本 | 待确认 |
| Q4  | 价格表来源与更新频率 | 待确认 |
| Q5  | 排障时是否允许记录脱敏后的 prompt | 待确认 |
