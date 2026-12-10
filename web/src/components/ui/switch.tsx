import { DURATION, ms } from "@/lib/motion";
import { cn } from "@/lib/utils";

/**
 * 滑块开关。
 *
 * 只动 transform 与颜色，时长统一从 motion.ts 取，避免在组件里写魔法数。
 */
export function Switch({
  checked,
  onCheckedChange,
  disabled = false,
  label,
  className,
}: {
  /** 当前是否开启。 */
  checked: boolean;
  /** 切换回调；禁用时不触发。 */
  onCheckedChange: (checked: boolean) => void;
  /** 是否禁用。 */
  disabled?: boolean;
  /** 读屏与悬浮提示用的名称。 */
  label: string;
  /** 额外的布局类。 */
  className?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border border-transparent transition-colors",
        "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
        checked ? "bg-primary" : "bg-input",
        disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer",
        className,
      )}
      style={{ transitionDuration: ms(DURATION.fast) }}
    >
      <span
        aria-hidden
        className={cn(
          "inline-block size-3.5 rounded-full bg-background shadow-sm ring-1 ring-border transition-transform",
          checked ? "translate-x-[1.05rem]" : "translate-x-0.5",
        )}
        style={{ transitionDuration: ms(DURATION.fast) }}
      />
    </button>
  );
}
