import {
  CircleCheckIcon,
  CircleXIcon,
  PlayIcon,
  RefreshCwIcon,
  TriangleAlertIcon,
} from "lucide-react";
import { toast } from "sonner";

import type { ModelTestResult } from "@/api/model-providers";
import { Button } from "@/components/ui/button";
import { testSummary, testTone } from "@/lib/model-test";
import { cn } from "@/lib/utils";

/** 结果图标与颜色。颜色只用于图标，不用于小字。 */
const TONE_ICON = {
  success: CircleCheckIcon,
  warning: TriangleAlertIcon,
  error: CircleXIcon,
};

const TONE_CLASS = {
  success: "text-status-success hover:text-status-success",
  warning: "text-status-warning hover:text-status-warning",
  error: "text-destructive hover:text-destructive",
};

const TONE_LABEL = {
  success: "测试通过",
  warning: "部分可用",
  error: "测试失败",
};

/** 用 Toast 反馈测试结果；标题只给状态，原因和耗时放说明。 */
export function notifyTestResult(result: ModelTestResult, subject?: string): void {
  const tone = testTone(result);
  const title = subject ? `${subject} ${TONE_LABEL[tone]}` : TONE_LABEL[tone];
  if (tone === "error") {
    toast.error(title, { description: result.message || "测试失败" });
    return;
  }
  if (tone === "warning") {
    toast.warning(title, { description: testSummary(result) });
    return;
  }
  toast.success(title, { description: testSummary(result) });
}

/**
 * 测试按钮的四种外观：未测、测试中、结果态、禁用。
 *
 * 结果只留在图标颜色与 tooltip；卡片高度不随测试变化。
 */
export function TestStatusButton({
  testing,
  result,
  onClick,
  title,
  disabled = false,
  disabledTitle = "",
}: {
  /** 是否正在请求。 */
  testing: boolean;
  /** 最近一次结果；没有则显示播放图标。 */
  result?: ModelTestResult;
  /** 点击测试或重测。 */
  onClick: () => void;
  /** 未测时的按钮说明。 */
  title: string;
  /** 是否禁止测试（例如非对话模型）。 */
  disabled?: boolean;
  /** 禁止时的说明。 */
  disabledTitle?: string;
}) {
  if (testing) {
    return (
      <Button
        size="icon-xs"
        variant="ghost"
        disabled
        aria-label="正在测试"
        aria-busy="true"
        title="正在测试…"
        className="disabled:opacity-100"
      >
        <RefreshCwIcon className="animate-spin" />
      </Button>
    );
  }

  const tone = result ? testTone(result) : null;
  const Icon = tone ? TONE_ICON[tone] : PlayIcon;
  const label = disabled
    ? disabledTitle
    : result
      ? `${TONE_LABEL[tone ?? "error"]}：${testSummary(result)}（点击重测）`
      : title;

  return (
    <Button
      size="icon-xs"
      variant="ghost"
      disabled={disabled}
      aria-label={label}
      title={label}
      onClick={onClick}
      className={cn(tone && TONE_CLASS[tone])}
    >
      <Icon />
    </Button>
  );
}
