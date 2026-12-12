#!/usr/bin/env node
/**
 * 视觉与交互体检：量对比度、断行 / 截断、横向溢出，三档宽度各跑一遍。
 *
 * 用法：
 *   node scripts/ui-check.mjs                       # 量 http://localhost:5173
 *   UI_CHECK_URL=http://127.0.0.1:38090 node scripts/ui-check.mjs
 *   UI_CHECK_ROUTES=/,/status node scripts/ui-check.mjs
 *   UI_CHECK_WIDTHS=375,768,1280 node scripts/ui-check.mjs
 *   UI_CHECK_REDUCED_MOTION=1 node scripts/ui-check.mjs   # 系统「减少动态效果」下再跑一遍
 *   UI_CHECK_TOKEN=<登录令牌> node scripts/ui-check.mjs    # 额外体检需要登录的 /decision
 *
 * 认证页：设置 UI_CHECK_TOKEN 后，脚本会把令牌写入 localStorage（键 agrilysis.auth.token）
 * 并把 /decision 纳入默认路线；不设置时只量公开页，避免把登录页误当成工作台。
 *
 * Playwright 不进项目依赖（要下浏览器，太重）。一次性准备：
 *   mkdir -p /tmp/pw && cd /tmp/pw && bun add playwright && bunx playwright install chromium
 * 然后指定模块路径运行：
 *   PLAYWRIGHT_PATH=/tmp/pw/node_modules/playwright node scripts/ui-check.mjs
 *
 * 判定口径（对应 docs/standards/07-UI与交互.md）：
 *   - 对比度：正文 < 4.5:1、大字 / 图标 < 3:1 → 失败（V3）
 *   - 页面横向溢出：documentElement.scrollWidth > clientWidth → 失败（V6）
 *   - 元素真溢出：overflow-x 为 visible 且内容更宽 → 失败（V4、V6）
 *   - 设计截断：nowrap + ellipsis 且有内容被切 → 提示（不是错，但要人看一眼是否该截）
 */

import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";

// 默认用 localhost 而不是 127.0.0.1：vite 只监听 ::1 时，127.0.0.1 会连不上
const BASE = process.env.UI_CHECK_URL ?? "http://localhost:5173";
const AUTH_TOKEN = process.env.UI_CHECK_TOKEN ?? "";
const DEFAULT_ROUTES = "/,/status,/design,/login";
const ROUTES = (
  process.env.UI_CHECK_ROUTES ?? (AUTH_TOKEN ? `${DEFAULT_ROUTES},/decision` : DEFAULT_ROUTES)
).split(",");
const REDUCED_MOTION = process.env.UI_CHECK_REDUCED_MOTION === "1";
const WIDTHS = (process.env.UI_CHECK_WIDTHS ?? "375,768,1280")
  .split(",")
  .map((w) => Number(w.trim()))
  .filter((w) => Number.isFinite(w) && w > 0);

/** 按候选路径找 playwright，找不到就给出明确的准备命令。 */
async function loadPlaywright() {
  const candidates = [
    process.env.PLAYWRIGHT_PATH,
    "playwright",
    "web/node_modules/playwright",
    "node_modules/playwright",
  ].filter(Boolean);

  const require = createRequire(pathToFileURL(`${process.cwd()}/package.json`));
  for (const candidate of candidates) {
    try {
      // require.resolve 对「包名」和「绝对目录」都适用：目录会按 package.json 的 main 解析
      const resolved = require.resolve(candidate);
      const mod = await import(pathToFileURL(resolved).href);
      // playwright 是 CJS，动态 import 后导出挂在 default 上
      return mod.chromium ? mod : mod.default;
    } catch {
      // 继续试下一个候选
    }
  }
  console.error(
    [
      "找不到 playwright。一次性准备：",
      "  mkdir -p /tmp/pw && cd /tmp/pw && bun add playwright && bunx playwright install chromium",
      "  PLAYWRIGHT_PATH=/tmp/pw/node_modules/playwright node scripts/ui-check.mjs",
    ].join("\n"),
  );
  process.exit(2);
}

/**
 * 在页面里采集：文字对比度、溢出、截断。
 *
 * 这段函数会被序列化后传进浏览器，所以只能用页面里能拿到的 API，不能引用外部变量。
 */
function collect() {
  /** 线性光 → sRGB 8 位通道。 */
  function encodeChannel(linear) {
    const v = linear <= 0.0031308 ? linear * 12.92 : 1.055 * Math.pow(linear, 1 / 2.4) - 0.055;
    return Math.min(255, Math.max(0, v * 255));
  }

  /**
   * OKLab → sRGB（OKLCh 先转成 Lab 坐标再走这里）。
   *
   * 必须自己算：Tailwind 4 的 token 全部是 oklch，透明度修饰（bg-muted/60）算出来是 oklab，
   * 而浏览器 getComputedStyle 会把两者原样返回，canvas 归一化也不转 ——
   * 只认 rgb() 的话，所有对比度检查会静默跳过，变成假绿。
   */
  function oklabToRgb(l, a, b2) {
    const l_ = l + 0.3963377774 * a + 0.2158037573 * b2;
    const m_ = l - 0.1055613458 * a - 0.0638541728 * b2;
    const s_ = l - 0.0894841775 * a - 1.291485548 * b2;
    const l3 = l_ ** 3;
    const m3 = m_ ** 3;
    const s3 = s_ ** 3;
    const lr = 4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3;
    const lg = -1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3;
    const lb = -0.0041960863 * l3 - 0.7034186147 * m3 + 1.707614701 * s3;
    return { r: encodeChannel(lr), g: encodeChannel(lg), b: encodeChannel(lb) };
  }

  /** OKLCh → sRGB：先把极坐标换成 Lab 的 a / b。 */
  function oklchToRgb(l, c, h) {
    const rad = (h * Math.PI) / 180;
    return oklabToRgb(l, c * Math.cos(rad), c * Math.sin(rad));
  }

  /** 把常见颜色写法统一解析成 { r, g, b, a }；解析不了返回 null 并计入 unparsed。 */
  let unparsed = 0;
  const unparsedSamples = [];

  function parseColor(value) {
    if (!value) return null;
    const text = String(value).trim();

    const rgb = text.match(/rgba?\(([^)]+)\)/);
    if (rgb) {
      const parts = rgb[1].split(/[,/ ]+/).filter(Boolean).map((p) => Number.parseFloat(p));
      return { r: parts[0], g: parts[1], b: parts[2], a: parts.length > 3 ? parts[3] : 1 };
    }

    const hex = text.match(/^#([0-9a-f]{3,8})$/i);
    if (hex) {
      const raw = hex[1];
      const full =
        raw.length === 3 || raw.length === 4
          ? raw
              .split("")
              .map((ch) => ch + ch)
              .join("")
          : raw;
      const n = (i) => Number.parseInt(full.slice(i, i + 2), 16);
      return { r: n(0), g: n(2), b: n(4), a: full.length === 8 ? n(6) / 255 : 1 };
    }

    const oklch = text.match(/oklch\(([^)]+)\)/);
    if (oklch) {
      const parts = oklch[1].split(/[\/ ]+/).filter(Boolean).map((p) => Number.parseFloat(p));
      const alpha = oklch[1].includes("/") && parts.length > 3 ? parts[3] : 1;
      const l = parts[0] > 1 ? parts[0] / 100 : parts[0]; // 支持 0-100 的百分比写法
      const rgbValue = oklchToRgb(l, parts[1] || 0, parts[2] || 0);
      return { ...rgbValue, a: alpha };
    }

    const oklab = text.match(/oklab\(([^)]+)\)/);
    if (oklab) {
      const parts = oklab[1].split(/[\/ ]+/).filter(Boolean).map((p) => Number.parseFloat(p));
      const alpha = oklab[1].includes("/") && parts.length > 3 ? parts[3] : 1;
      return { ...oklabToRgb(parts[0], parts[1] || 0, parts[2] || 0), a: alpha };
    }

    const srgb = text.match(/color\(srgb\s+([^)]+)\)/);
    if (srgb) {
      const parts = srgb[1].split(/[\/ ]+/).filter(Boolean).map((p) => Number.parseFloat(p));
      return {
        r: parts[0] * 255,
        g: parts[1] * 255,
        b: parts[2] * 255,
        a: parts.length > 3 ? parts[3] : 1,
      };
    }

    if (text !== "transparent" && text !== "none") {
      unparsed += 1;
      if (unparsedSamples.length < 3) unparsedSamples.push(text);
    }
    return null;
  }

  /** WCAG 相对亮度。 */
  function luminance({ r, g, b }) {
    const channel = (v) => {
      const s = v / 255;
      return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
  }

  /** 算出不透明背景：沿祖先向上找第一个 alpha > 0.5 的颜色。 */
  function backgroundOf(el) {
    let node = el;
    while (node && node !== document.documentElement) {
      const bg = parseColor(getComputedStyle(node).backgroundColor);
      if (bg && bg.a > 0.5) return bg;
      node = node.parentElement;
    }
    const rootBg = parseColor(getComputedStyle(document.body).backgroundColor);
    return rootBg && rootBg.a > 0.5 ? rootBg : { r: 255, g: 255, b: 255, a: 1 };
  }

  const contrast = [];
  const overflow = [];
  const truncated = [];
  // 量到的文本节点数：为 0 说明页面根本没渲染出来，此时的「全部通过」是假绿
  let measured = 0;
  // 最低对比度：只报告违规不够 —— 全绿时也要能看出「到底算过没有」
  let minRatio = Infinity;
  let minRatioText = "";

  for (const el of document.querySelectorAll("*")) {
    const style = getComputedStyle(el);
    if (style.display === "inline" || style.visibility === "hidden" || style.opacity === "0") continue;

    const ownText = [...el.childNodes]
      .filter((n) => n.nodeType === Node.TEXT_NODE)
      .map((n) => n.textContent.trim())
      .join("");
    if (!ownText) continue;

    const rect = el.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) continue;
    measured += 1;

    // ---- 对比度 ----
    const fg = parseColor(style.color);
    if (fg && fg.a > 0.5) {
      const bg = backgroundOf(el);
      const l1 = luminance(fg) + 0.05;
      const l2 = luminance(bg) + 0.05;
      const ratio = l1 > l2 ? l1 / l2 : l2 / l1;
      const px = Number.parseFloat(style.fontSize);
      const bold = Number.parseInt(style.fontWeight, 10) >= 700;
      const large = px >= 18.66 || (bold && px >= 14);
      const min = large ? 3 : 4.5;
      if (ratio < minRatio) {
        minRatio = ratio;
        minRatioText = ownText.slice(0, 18);
      }
      if (ratio < min) {
        contrast.push({
          text: ownText.slice(0, 24),
          ratio: Number(ratio.toFixed(2)),
          min,
          color: style.color,
          size: style.fontSize,
          selector: el.tagName.toLowerCase() + (el.className ? `.${String(el.className).split(" ")[0]}` : ""),
        });
      }
    }

    // ---- 横向溢出 ----
    const overflowsX = el.scrollWidth - el.clientWidth > 1;
    const visible = style.overflowX === "visible";
    if (overflowsX && visible) {
      overflow.push({
        selector: el.tagName.toLowerCase() + (el.className ? `.${String(el.className).split(" ")[0]}` : ""),
        text: ownText.slice(0, 24),
        delta: el.scrollWidth - el.clientWidth,
      });
    }

    // ---- 设计截断（提示，不是错）----
    const nowrap = style.whiteSpace === "nowrap";
    const ellipsis = style.textOverflow === "ellipsis";
    if (overflowsX && nowrap && ellipsis) {
      truncated.push({
        selector: el.tagName.toLowerCase() + (el.className ? `.${String(el.className).split(" ")[0]}` : ""),
        text: ownText.slice(0, 24),
        delta: el.scrollWidth - el.clientWidth,
      });
    }
  }

  return {
    contrast,
    overflow,
    truncated,
    pageOverflow: {
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    },
    measured,
    unparsed,
    unparsedSamples,
    minRatio: Number.isFinite(minRatio) ? Number(minRatio.toFixed(2)) : null,
    minRatioText,
  };
}

/** 把主题设置成指定值：next-themes 读 localStorage 的 theme 键。 */
async function applyTheme(page, theme) {
  await page.evaluate((value) => {
    window.localStorage.setItem("theme", value);
    const root = document.documentElement;
    root.classList.remove("light", "dark");
    root.classList.add(value);
    root.style.colorScheme = value;
  }, theme);
  await page.waitForTimeout(120);
}

function report(title, lines) {
  if (lines.length === 0) {
    console.log(`  ${title}：无问题`);
    return 0;
  }
  console.log(`  ${title}：`);
  for (const line of lines) console.log(`    - ${line}`);
  return lines.length;
}

/**
 * 一页至少要有这么多文本元素，否则认为页面没渲染出来（防假绿）。
 * 取 8：纯色板 / 图表演示页的文本本来就少，但空白页连 8 个都到不了。
 */
const MIN_TEXT_NODES = 8;

const pw = await loadPlaywright();
const browser = await pw.chromium.launch();

let failed = 0;
let hinted = 0;
console.log(`体检目标：${BASE}`);
console.log(`路线：${ROUTES.join(" ")}；宽度：${WIDTHS.join(" / ")}`);
if (ROUTES.includes("/decision") && !AUTH_TOKEN) {
  console.log("提示：/decision 需要登录，请设置 UI_CHECK_TOKEN");
}
if (REDUCED_MOTION) console.log("动效偏好：reduce（模拟系统「减少动态效果」）");

for (const width of WIDTHS) {
  const context = await browser.newContext({
    viewport: { width, height: 900 },
    deviceScaleFactor: 1,
    // 开着「减少动态效果」时，动效应瞬时完成，但布局与可读性必须不变
    reducedMotion: REDUCED_MOTION ? "reduce" : "no-preference",
  });
  if (AUTH_TOKEN) {
    await context.addInitScript((token) => {
      window.localStorage.setItem("agrilysis.auth.token", token);
    }, AUTH_TOKEN);
  }
  const page = await context.newPage();

  for (const route of ROUTES) {
    console.log(`\n[${width}px] ${route}`);
    try {
      const target = new URL(`${BASE}${route}`);
      const response = await page.goto(target.href, { waitUntil: "networkidle", timeout: 20000 });
      if (!response?.ok()) throw new Error(`HTTP ${response?.status() ?? "无响应"}`);
      if (new URL(page.url()).pathname !== target.pathname) {
        throw new Error(`已跳转到 ${new URL(page.url()).pathname}`);
      }
      if (await page.getByRole("heading", { name: "这个页面不存在", exact: true }).isVisible()) {
        throw new Error("页面不存在");
      }
    } catch (error) {
      console.log(`  打不开页面：${error.message}`);
      failed += 1;
      continue;
    }

    for (const theme of ["light", "dark"]) {
      await applyTheme(page, theme);
      const result = await page.evaluate(collect);

      const contrastLines = result.contrast.map(
        (item) =>
          `${theme} ${item.ratio}:1 < ${item.min}:1（${item.color} / ${item.size}）「${item.text}」 @ ${item.selector}`,
      );
      const overflowLines = result.overflow.map(
        (item) => `溢出 ${item.delta}px「${item.text}」 @ ${item.selector}`,
      );

      // 先确认这页真的画出来了：量到的文本元素过少时，下面的「无问题」没有意义。
      // 只在亮色那一轮报一次，避免同一件事打印两遍。
      if (result.measured < MIN_TEXT_NODES) {
        if (theme === "light") {
          console.log(`  只量到 ${result.measured} 个文本元素，页面可能是空白的 —— 这次结果不算通过`);
          failed += 1;
        }
        continue;
      }

      failed += report(
        `${theme} 对比度（最低 ${result.minRatio ?? "—"}:1「${result.minRatioText}」，${result.measured} 个文本元素${result.unparsed > 0 ? `，${result.unparsed} 个颜色没解析` : ""}）`,
        contrastLines,
      );
      if (result.unparsed > 0) {
        console.log(
          `  有颜色没解析出来：${result.unparsedSamples.join(" | ")}`,
        );
        failed += 1;
      }
      failed += report(`${theme} 横向溢出`, overflowLines);

      if (theme === "light") {
        hinted += report("设计截断（提示）", result.truncated.map((item) => `切掉 ${item.delta}px「${item.text}」 @ ${item.selector}`));
        const pageOverflow = result.pageOverflow.scrollWidth - result.pageOverflow.clientWidth;
        if (pageOverflow > 1) {
          console.log(`  页面横向溢出：${pageOverflow}px（scrollWidth ${result.pageOverflow.scrollWidth} > clientWidth ${result.pageOverflow.clientWidth}）`);
          failed += 1;
        }
      }
    }
  }

  await context.close();
}

await browser.close();

console.log("");
if (failed === 0) {
  console.log(`全部通过${hinted > 0 ? `；有 ${hinted} 处设计截断，请人工确认是否需要截` : ""}`);
  process.exit(0);
}
console.log(`未通过：${failed} 项（对比度与溢出为硬指标；截断只是提示）`);
process.exit(1);
