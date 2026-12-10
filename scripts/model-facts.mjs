#!/usr/bin/env node
// 模型元数据目录生成器：从 models.dev 拉取公开目录，裁剪成本项目需要的字段。
//
// 用法：
//   node scripts/model-facts.mjs          # 生成 backend/internal/agent/llm/facts_catalog.json
//   node scripts/model-facts.mjs --check  # 只校验，不写文件
//
// 本脚本只在需要更新目录时手动执行，运行期不联网。数据来源 models.dev（MIT），
// 许可证与快照时间写在产物 generated_from 里，并在 THIRD_PARTY_NOTICES.md 登记。

import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const OUTPUT = path.join(ROOT, "backend", "internal", "agent", "llm", "facts_catalog.json");
const SOURCE = "https://models.dev/api.json";
const SNAPSHOT = "2026-12-09";

// 只保留本项目会接入的供应商，避免目录膨胀。
const PROVIDERS = [
	"openai",
	"anthropic",
	"google",
	"deepseek",
	"alibaba",
	"moonshotai",
	"zhipuai",
	"xai",
	"mistral",
	"meta",
	"groq",
	"siliconflow",
	"volcengine",
];

// 家族兜底规则：只给支持性断言与上限估计，不从关键字猜。
const FAMILIES = [
	{
		family: "gpt",
		min_version: [5, 0],
		capabilities: { vision: true, tools: true, reasoning: true, json_mode: true },
		limits: { output: 128000 },
		params: { max_tokens_key: "max_completion_tokens", temperature: false },
	},
	{
		family: "gpt",
		min_version: [4, 0],
		max_version: [5, 0],
		capabilities: { vision: true, tools: true, json_mode: true },
		params: { temperature: true },
	},
	{
		family: "gpt",
		min_version: [3, 0],
		max_version: [4, 0],
		capabilities: { tools: true },
		params: { temperature: true },
	},
	{
		family: "o",
		min_version: [1, 0],
		capabilities: { tools: true, reasoning: true },
		params: { max_tokens_key: "max_completion_tokens", temperature: false },
	},
	{
		family: "codex",
		capabilities: { tools: true, reasoning: true, json_mode: true },
		params: { max_tokens_key: "max_completion_tokens", temperature: false },
	},
	{ family: "claude", min_version: [4, 0], capabilities: { vision: true, tools: true, reasoning: true, json_mode: true } },
	{ family: "claude", min_version: [3, 0], max_version: [4, 0], capabilities: { vision: true, tools: true, json_mode: true } },
	{ family: "gemini", min_version: [2, 5], capabilities: { vision: true, tools: true, reasoning: true, json_mode: true } },
	{ family: "gemini", min_version: [1, 5], max_version: [2, 5], capabilities: { vision: true, tools: true, json_mode: true } },
	{ family: "qwen", capabilities: { tools: true, json_mode: true } },
	{ family: "qwen", variant_contains: ["vl"], capabilities: { vision: true } },
	{ family: "glm", capabilities: { tools: true, json_mode: true } },
	{ family: "glm", variant_contains: ["v"], capabilities: { vision: true } },
	{ family: "llama", capabilities: { tools: true, json_mode: true } },
	{ family: "mistral", capabilities: { tools: true, json_mode: true } },
	{ family: "grok", capabilities: { vision: true, tools: true, reasoning: true, json_mode: true } },
	{ family: "kimi", capabilities: { tools: true } },
	{ family: "moonshot", capabilities: { tools: true } },
];

// 价格只保留已验证按每百万 token 计价的供应商，避免单位混用。
const COST_PROVIDERS = new Set(["openai", "anthropic", "google", "deepseek", "xai", "mistral", "groq", "meta", "moonshotai", "alibaba"]);

const TYPES = new Set(["chat", "embedding", "image", "rerank", "speech", "transcription", "audio", "realtime", "moderation", "video"]);

// 拉取目录；网络失败时直接退出，不写半成品。
const response = await fetch(SOURCE);
if (!response.ok) {
	console.error(`拉取 ${SOURCE} 失败：${response.status}`);
	process.exit(1);
}
const source = await response.json();

const models = {};
for (const provider of PROVIDERS) {
	for (const [id, entry] of Object.entries(source[provider]?.models ?? {})) {
		if (models[id]) continue;
		models[id] = normalizeModel(provider, id, entry);
	}
}

const output = {
	schema: 1,
	generated_from: { source: "models.dev", url: SOURCE, license: "MIT", snapshot: SNAPSHOT },
	families: FAMILIES,
	models,
};
const text = `${JSON.stringify(output, null, 1)}\n`;

if (process.argv.includes("--check")) {
	const current = readFileSync(OUTPUT, "utf8");
	if (current !== text) {
		console.error("目录与 models.dev 快照不一致，请执行 node scripts/model-facts.mjs 重新生成");
		process.exit(1);
	}
	console.log("目录一致");
	process.exit(0);
}

writeFileSync(OUTPUT, text);
console.log(`已写入 ${Object.keys(models).length} 个模型到 ${path.relative(ROOT, OUTPUT)}`);

// normalizeModel 把供应商条目压成本项目的目录字段。
function normalizeModel(provider, id, entry) {
	const type = normalizeType(entry.type);
	const modalities = entry.modalities ?? {};
	const input = modalities.input ?? ["text"];
	const outputModalities = modalities.output ?? ["text"];
	const limits = entry.limit ?? {};
	const capabilities = {};
	if (input.includes("image")) capabilities.vision = true;
	if (entry.tool_call) capabilities.tools = true;
	if (entry.reasoning) capabilities.reasoning = true;
	if (entry.structured_output) capabilities.json_mode = true;
	if (input.includes("pdf")) capabilities.file_input = true;

	return {
		provider,
		id,
		name: entry.name || id,
		type,
		limits: pick(limits, ["context", "input", "output"]),
		modalities: { input, output: outputModalities },
		capabilities,
		status: entry.status || "active",
		release_date: entry.release_date ?? null,
		reasoning_options: entry.reasoning_options ?? [],
		params: { temperature: entry.temperature ?? null },
		cost: COST_PROVIDERS.has(provider)
			? { input: entry.cost?.input ?? null, output: entry.cost?.output ?? null }
			: { input: null, output: null },
	};
}

// normalizeType 把供应商类型归一化到内部枚举。
function normalizeType(value) {
	if (!value) return "chat";
	if (value === "realtime") return "chat";
	return TYPES.has(value) ? value : "chat";
}

// pick 只保留存在的数值字段。
function pick(object, keys) {
	const result = {};
	for (const key of keys) {
		if (typeof object[key] === "number") result[key] = object[key];
	}
	return result;
}