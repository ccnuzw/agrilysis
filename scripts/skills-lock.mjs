#!/usr/bin/env node
// 技能锁：校验 .claude/skills/* 目录内全部文件的聚合指纹，防止「仓库里改了技能、锁文件没跟上」。
//
// 用法：
//   node scripts/skills-lock.mjs           # 校验（CI / check.sh 用）
//   node scripts/skills-lock.mjs --check   # 同上
//   node scripts/skills-lock.mjs --write   # 重写 skills-lock.json
//
// 只锁内容，不锁来源；来源与改编说明在 .claude/skills/UPSTREAM.md。
// 目录内任何文件（含 data / scripts / references）变化都会让指纹变化。

import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SKILLS_DIR = path.join(ROOT, ".claude", "skills");
const LOCK_FILE = path.join(ROOT, "skills-lock.json");
const SKILL_FILE = "SKILL.md";
const IGNORED_NAMES = new Set([".DS_Store"]);
const IGNORED_DIRS = new Set(["__pycache__"]);

const args = new Set(process.argv.slice(2));
const wantWrite = args.has("--write");
const wantCheck = args.has("--check") || !wantWrite;

function collectFiles(dir, base = dir, out = []) {
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		if (IGNORED_NAMES.has(entry.name)) continue;
		const abs = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			if (IGNORED_DIRS.has(entry.name)) continue;
			collectFiles(abs, base, out);
			continue;
		}
		if (!entry.isFile()) continue;
		if (entry.name.endsWith(".pyc")) continue;
		out.push({ rel: path.relative(base, abs).split(path.sep).join("/"), abs });
	}
	return out;
}

function hashFiles(files) {
	const sorted = [...files].sort((a, b) => a.rel.localeCompare(b.rel));
	const hash = createHash("sha256");
	for (const file of sorted) {
		hash.update(file.rel);
		hash.update("\0");
		hash.update(readFileSync(file.abs));
		hash.update("\0");
	}
	return hash.digest("hex");
}

function readSkills() {
	const skills = {};
	for (const entry of readdirSync(SKILLS_DIR, { withFileTypes: true })) {
		if (!entry.isDirectory()) continue;
		const dir = path.join(SKILLS_DIR, entry.name);
		const rel = `.claude/skills/${entry.name}`;
		if (!existsSync(path.join(dir, SKILL_FILE))) {
			skills[entry.name] = { path: rel, missing: true };
			continue;
		}
		const files = collectFiles(dir);
		skills[entry.name] = {
			path: rel,
			files: files.length,
			sha256: hashFiles(files),
		};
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
		next.skills[name] = { path: meta.path, files: meta.files, sha256: meta.sha256 };
	}
	next.skills = sortedSkills(next.skills);
	writeFileSync(LOCK_FILE, `${JSON.stringify(next, null, 2)}\n`);
	const total = Object.values(next.skills).reduce((sum, s) => sum + s.files, 0);
	console.log(`skills-lock: 已写入 ${Object.keys(next.skills).length} 个技能 / ${total} 个文件`);
	process.exit(0);
}

const problems = [];
for (const [name, meta] of Object.entries(actual)) {
	if (meta.missing) {
		problems.push(`缺少 ${SKILL_FILE}：${meta.path}`);
		continue;
	}
	const recorded = lock.skills[name];
	if (!recorded) {
		problems.push(`锁里没有技能：${name}`);
		continue;
	}
	if (recorded.sha256 !== meta.sha256) {
		problems.push(`技能内容已变：${name}`);
		continue;
	}
	if (recorded.files !== meta.files) {
		problems.push(`技能文件数已变：${name}（锁 ${recorded.files}，实际 ${meta.files}）`);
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
	const total = Object.values(actual).reduce((sum, s) => sum + (s.files ?? 0), 0);
	console.log(`skills-lock: ${Object.keys(actual).length} 个技能 / ${total} 个文件指纹一致`);
}