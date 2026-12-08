import type { Transition } from "motion/react";

/**
 * 全站动效的统一参数。
 *
 * 规则（见 docs/standards/07-UI与交互.md）：只对 transform 与 opacity 做动画；
 * 时长、曲线、弹簧只从这里取，组件里不写魔法数；退出比进入快（约 70%）。
 */

/** 标准缓出曲线：开头快、结尾稳，符合「立刻有反应」的预期。 */
export const EASE_OUT = [0.2, 0, 0, 1] as const;

export const DURATION = {
  /** hover、按下反馈 */
  fast: 0.12,
  /** 菜单、浮条、面板出现 */
  base: 0.18,
  /** base 动效的退出：约为进入的 70% */
  exit: 0.126,
  /** 抽屉、对话框 */
  slow: 0.24,
  /** slow 动效的退出 */
  slowExit: 0.168,
  /** 内容转场（不是交互反馈），不受 250ms 上限约束 */
  dissolve: 1,
} as const;

/** 把秒换算成 CSS 能用的毫秒字符串，例如 ms(DURATION.base) === "180ms"。 */
export const ms = (seconds: number): string => `${Math.round(seconds * 1000)}ms`;

/** EASE_OUT 的 CSS 写法，给 `ease-[cubic-bezier(...)]` 或 CSS 变量用。 */
export const EASE_OUT_CSS = `cubic-bezier(${EASE_OUT.join(", ")})`;

/** 滑块、面板变宽、进度条等需要「跟手」的场景。 */
export const SPRING: Transition = { type: "spring", stiffness: 500, damping: 38, mass: 0.8 };

/** 按钮按下的回弹。 */
export const TAP = { scale: 0.96 } as const;

/** 大卡片按下的回弹：面积大，用按钮的 0.96 会晃眼，压得更浅。 */
export const TAP_CARD = { scale: 0.985 } as const;

/** 列表依次入场的间隔（秒）。 */
export const STAGGER = 0.03;

/** 依次入场最多错开几项，超过后不再往后推，免得长列表等太久。 */
export const STAGGER_MAX = 6;

/** 占位骨架的延迟出现时间：缓存命中等快速返回的场景不该闪一块灰。 */
export const SKELETON_DELAY = 0.15;

/** 生成中状态指示的扫光周期（秒），属于状态反馈，允许循环。 */
export const SHIMMER = 1.6;
