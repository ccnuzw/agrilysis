import { motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";

import { ChromePill, ChromeSegment } from "@/components/chrome/chrome";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { TAP } from "@/lib/motion";
import { cn } from "@/lib/utils";

/** 色板项：类名 + 展示名 + 用途。 */
const SWATCHES = [
  { className: "bg-background", name: "background", use: "页面底" },
  { className: "bg-card", name: "card", use: "卡片" },
  { className: "bg-muted", name: "muted", use: "次级块" },
  { className: "bg-primary", name: "primary", use: "主按钮" },
  { className: "bg-secondary", name: "secondary", use: "次级按钮" },
  { className: "bg-accent", name: "accent", use: "悬停底" },
  { className: "bg-chrome", name: "chrome", use: "清透胶囊" },
  { className: "bg-status-running", name: "running", use: "进行中" },
  { className: "bg-status-success", name: "success", use: "成功" },
  { className: "bg-status-warning", name: "warning", use: "警告" },
  { className: "bg-destructive", name: "destructive", use: "危险" },
  { className: "bg-border", name: "border", use: "描边" },
] as const;

/** 圆角刻度。 */
const RADII = [
  "rounded-sm",
  "rounded-md",
  "rounded-lg",
  "rounded-xl",
  "rounded-2xl",
  "rounded-3xl",
];

/**
 * 设计系统页：token、组件状态与动效的唯一可视参照。
 *
 * 改了 token 或组件样式，这一页要跟着一起改；它就是「设计系统的当前真相」。
 */
export function DesignSystemPage() {
  const [segment, setSegment] = useState<"quiet" | "normal" | "loud">("normal");

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-4">
      <section className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold tracking-tight">设计系统</h2>
        <p className="text-[0.8rem] text-muted-foreground">
          颜色只引用 token，动效参数只从 lib/motion.ts 取；缺一档就在 index.css
          里补变量，不写死数值。
        </p>
      </section>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">颜色</CardTitle>
          <CardDescription className="text-[0.75rem]">
            浅色与深色各一套，同一个 token 名，用主题切换看两套表现
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-4">
            {SWATCHES.map((item) => (
              <div
                key={item.name}
                className="flex flex-col gap-1.5 rounded-lg border border-border p-2"
              >
                <div
                  className={cn("h-10 w-full rounded-md ring-1 ring-border/60", item.className)}
                />
                <div className="flex min-w-0 items-baseline justify-between gap-2">
                  <code className="truncate font-mono text-[0.68rem]">{item.name}</code>
                  <span className="shrink-0 text-[0.65rem] text-muted-foreground">{item.use}</span>
                </div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">排版与圆角</CardTitle>
          <CardDescription className="text-[0.75rem]">
            字号用 Tailwind 刻度，数字一律等宽
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <p className="text-2xl font-semibold tracking-tight">玉米行情日报</p>
            <p className="text-base">正文 16px，行高 1.6，用于可读的长段落。</p>
            <p className="text-sm text-muted-foreground">说明文字 14px，放在标题下方或列表里。</p>
            <p className="text-[0.75rem] text-muted-foreground">辅助信息 12px，只放必要字段。</p>
            <p className="font-mono text-sm tabular-nums">2,225 · 2,405 · -1.8%</p>
          </div>
          <div className="flex flex-wrap items-end gap-2">
            {RADII.map((radius, index) => (
              <div key={radius} className="flex flex-col items-center gap-1">
                <div className={cn("size-10 bg-muted ring-1 ring-border", radius)} />
                <code className="font-mono text-[0.65rem] text-muted-foreground">{index}</code>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">组件状态</CardTitle>
          <CardDescription className="text-[0.75rem]">
            每个可操作元素都要有 hover、按下、聚焦、禁用；这里一次看全
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-5">
          <div className="flex flex-wrap items-center gap-2">
            <Button>主要</Button>
            <Button variant="secondary">次要</Button>
            <Button variant="outline">描边</Button>
            <Button variant="ghost">幽灵</Button>
            <Button variant="destructive">危险</Button>
            <Button disabled>禁用</Button>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="ds-input">名称</Label>
              <Input id="ds-input" placeholder="输入点什么" />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="ds-input-error">名称（错误态）</Label>
              <Input id="ds-input-error" aria-invalid defaultValue="不能为空" />
              <span className="text-[0.72rem] text-destructive">这一项必填</span>
            </div>
          </div>

          <div className="flex flex-col gap-2">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-48" />
              <Skeleton className="h-3 w-32" />
            </div>
            <Button
              size="sm"
              variant="outline"
              className="w-fit"
              onClick={() => toast.success("这是一条成功提示")}
            >
              触发提示
            </Button>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">动效</CardTitle>
          <CardDescription className="text-[0.75rem]">
            补间不超过 250ms；退出约为进入的 70%；只动 transform 与 opacity
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-4">
          <motion.button
            type="button"
            whileTap={TAP}
            className="inline-flex h-8 items-center rounded-lg bg-primary px-3 text-[0.8rem] font-medium text-primary-foreground"
          >
            按一下看回弹
          </motion.button>

          <ChromePill className="px-1 py-0.5">
            <ChromeSegment
              id="demo"
              label="演示分段"
              value={segment}
              onChange={setSegment}
              options={[
                { value: "quiet", label: "安静" },
                { value: "normal", label: "标准" },
                { value: "loud", label: "热闹" },
              ]}
            />
          </ChromePill>

          <span className="text-[0.75rem] text-muted-foreground">
            当前档位：<span className="tabular-nums">{segment}</span>
          </span>
        </CardContent>
      </Card>
    </div>
  );
}
