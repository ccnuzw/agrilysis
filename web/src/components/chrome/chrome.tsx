import { motion } from "motion/react";
import type { ComponentProps, ReactNode } from "react";

import { SPRING } from "@/lib/motion";
import { cn } from "@/lib/utils";

/**
 * 清透胶囊：所有浮在内容之上的工具条、浮窗、标签组都用这一套。
 *
 * 底是半透明 + 背景模糊 + 发丝描边，不用实心卡片，避免和内容抢注意力。
 */
export function ChromePill({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="chrome-pill"
      className={cn(
        "flex items-center gap-0.5 rounded-full bg-chrome text-foreground shadow-lg ring-1 ring-chrome-border backdrop-blur-xl backdrop-saturate-150",
        className,
      )}
      {...props}
    />
  );
}

/** 胶囊内的竖分隔线。 */
export function ChromeSeparator() {
  return <div aria-hidden className="mx-1 h-4 w-px shrink-0 bg-chrome-border" />;
}

type ChromeButtonProps = ComponentProps<"button"> & {
  /** 当前是否处于选中态。 */
  active?: boolean;
};

/**
 * 胶囊内的按钮：选中时用文字色表达，不换底色。
 */
export function ChromeButton({ active = false, className, ...props }: ChromeButtonProps) {
  return (
    <button
      type="button"
      data-slot="chrome-button"
      data-active={active || undefined}
      className={cn(
        "relative inline-flex h-7 shrink-0 items-center justify-center gap-1.5 rounded-full px-2.5 text-[0.8rem] whitespace-nowrap outline-none select-none",
        "transition-colors duration-100 active:scale-[0.97]",
        active
          ? "text-foreground"
          : "text-muted-foreground hover:bg-chrome-hover hover:text-foreground",
        "disabled:pointer-events-none disabled:opacity-50",
        className,
      )}
      {...props}
    />
  );
}

type SegmentOption<T extends string> = {
  /** 选项值。 */
  value: T;
  /** 展示文案。 */
  label: ReactNode;
  /** 可选图标。 */
  icon?: ReactNode;
};

type ChromeSegmentProps<T extends string> = {
  /** 滑块动画的 layoutId，同一页面内必须唯一。 */
  id: string;
  /** 可选项，2–4 个。 */
  options: SegmentOption<T>[];
  /** 当前选中值。 */
  value: T;
  /** 选中回调。 */
  onChange: (value: T) => void;
  /** 外层附加类名。 */
  className?: string;
  /** 无障碍标签。 */
  label: string;
};

/**
 * 分段控件：选中块用 layoutId 滑块跟着移动，跟手而不做宽度动画。
 *
 * 只对 transform 做动画（layout 投影），符合「不对布局属性做动画」的约定。
 */
export function ChromeSegment<T extends string>({
  id,
  options,
  value,
  onChange,
  className,
  label,
}: ChromeSegmentProps<T>) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn(
        "relative flex items-center gap-0.5 rounded-full bg-chrome-hover p-0.5 ring-1 ring-chrome-border",
        className,
      )}
    >
      {options.map((option) => {
        const active = option.value === value;
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(option.value)}
            className={cn(
              "relative inline-flex h-6 shrink-0 items-center gap-1 rounded-full px-2 text-[0.75rem] whitespace-nowrap outline-none select-none",
              active ? "text-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            {active && (
              <motion.span
                layoutId={`chrome-segment-${id}`}
                className="absolute inset-0 rounded-full bg-background shadow-sm ring-1 ring-chrome-border"
                transition={SPRING}
              />
            )}
            <span className="relative z-10 flex items-center gap-1">
              {option.icon}
              {option.label}
            </span>
          </button>
        );
      })}
    </div>
  );
}
