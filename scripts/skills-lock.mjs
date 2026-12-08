#!/usr/bin/env node
// 技能锁：校验 .claude/skills/*/SKILL.md 的内容指纹，防止「仓库里改了技能、锁文件没跟上」。
//
// 用法：
//   node scripts/skills-lock.mjs           # 校验（CI / check.sh 用）
//   node scripts/skills-lock.mjs --check   # 同上
//   node scripts/skills-lock.mjs --write   # 重写 skills-lock.json
//
// 只用 Node 内置模块；锁文件只记 path 与 sha256，来源与改编说明在 .claude/sk/UPSTREAM.md。

import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SKILLS_DIR = path.join(ROOT, ".claude", "skills");
const LOCK_FILE = path.join(ROOT, "skills-lock.json");
const SKILL_FILE = "SKILL.md";

const args = new Set(process.argv.slice(2));
const wantWrite = args.has("--write");
const wantCheck = args.has("--check") || !wantWrite;

function sha256(content) {
	return createHash("sha256").update(content).digest("hex");
}

function readSkills() {
	const skills = {};
	for (const entry of readdirSync(SKILLS_DIR, { withFileTypes: true })) {
		if (!entry.isDirectory()) continue;
		const rel = `.claude/skills/${entry.name}/${SKILL_FILE}`;
		const abs = path.join(SKILLS_DIR, entry.name, SKILL_FILE);
		if (!existsSync(abs)) {
			skills[entry.name] = { path: rel, missing: true };
			continue;
		}
		skills[entry.name] = { path: rel, sha256: sha256(readFileSync(abs)) };
	}
	return skills;
}

function readLock() {
	if (!existsSync(LOCK_FILE)) return { version: 1, skills: {} };
	try {
		const data = JSON.parse(readFileSync(LOCK_FILE, "utf8"));
		return { version: 1, skills: data.skills ?? {} };
	} catch (err) {
		console.error(`skills-lock: 无法解析 ${path.relative(ROOT, LOCK_FILE)}：${err.message}`);
		process.exit(2);
	}
}

function sortedSkills(skills) {
	return Object.fromEntries(Object.entries(skills).sort(([a], [b]) => a.localeCompare(b)));
}

const actual = readSkills();
const lock = readLock();

if (wantWrite) {
	const next = { version: 1, skills: {} };
	for (const [name, meta] of Object.entries(actual)) {
		if (meta.missing) continue;
		next.skills[name] = { path: meta.path, sha256: meta.sha256 };
	}
	next.skills = sortedSkills(next.skills);
	writeFileSync(LOCK_FILE, `${JSON.stringify(next, null, 2)}\n`);
	console.log(`skills-lock: 已写入 ${Object.keys(next.skills).length} 个技能`);
	process.exit(0);
}

const problems = [];
for (const [name, meta] of Object.entries(actual)) {
	if (meta.missing) {
		problems.push(`缺少 skill 文件：${meta.path}`);
		continue;
	}
	const recorded = lock.skills[name];
	if (!recorded) {
		problems.push(`锁里没有技能：${name}`);
		continue;
	}
	if (recorded.sha256 !== meta.sha256) {
		problems.push(`技能内容已变：${name}`);
	}
}
for (const name of Object.keys(lock.skills)) {
	if (!actual[name]) problems.push(`技能已删除但锁里还在：${name}`);
}

if (problems.length > 0) {
	console.error("skills-lock 未通过：");
	for (const p of problems) console.error(`  - ${p}`);
	console.error("修法：node scripts/skills-lock.mjs --write，然后一起提交。");
	process.exit(1);
}

if (wantCheck) {
	console.log(`skills-lock: ${Object.keys(actual).length} 个技能指纹一致`);
}