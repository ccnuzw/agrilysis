import { ArrowRightIcon, CheckIcon, CircleDotIcon } from "lucide-react";
import { Link } from "react-router";

import { ChromePill, ChromeSeparator } from "@/components/chrome/chrome";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

/** 已经落地的工程能力。文案只说结果，不写实现细节。 */
const READY = [
  "后端分层骨架：router → middleware → handler → service → repository，依赖由 depguard 卡死",
  "前端设计系统：oklch 双主题 token、清透胶囊、统一动效参数",
  "54 条规则带「检查」栏，查不到的由三条守卫兜底",
  "一条命令跑完与 CI 相同的检查，git 钩子自动执行",
  "发版契约：VERSION / CHANGELOG / 标签三方一致，CI 校验",
];

/** 业务确定后的顺序。顺序本身是约定：先设计记录，再动代码。 */
const NEXT = [
  "写 docs/design/<主题>/ 设计记录，把决策编号成表",
  "按清单接迁移器与第一个表，再写接口",
  "前端加页面时先补状态表：加载、空、失败、禁用、窄屏",
];

/**
 * 概览页：一屏说清「底座有什么、下一步做什么」。
 */
export function OverviewPage() {
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-5">
      <section className="flex flex-col gap-3">
        <ChromePill className="w-fit px-2.5 py-1">
          <CircleDotIcon className="size-3 text-status-success" />
          <span className="text-[0.72rem] text-muted-foreground">业务未定 · 底座就绪</span>
          <ChromeSeparator />
          <span className="text-[0.72rem] text-muted-foreground tabular-nums">v0.1.0</span>
        </ChromePill>

        <h2 className="text-2xl font-semibold tracking-tight md:text-3xl">
          先把地基打牢，再决定盖什么
        </h2>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          这里没有业务代码，只有骨架、规范和门禁。所有约定都写成了能被自动检查的形式，
          而不是靠自觉。
        </p>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          <Button size="lg" render={<Link to="/design" />}>
            看设计系统
            <ArrowRightIcon data-icon="inline-end" />
          </Button>
          <Button size="lg" variant="outline" render={<Link to="/status" />}>
            查运行状态
          </Button>
        </div>
      </section>

      <section className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {[
          { label: "规范条款", value: "54", unit: "条", hint: "六篇，每条带检查栏" },
          { label: "运行端", value: "2", unit: "端", hint: "backend · web" },
          { label: "自动守卫", value: "3", unit: "道", hint: "响应 · 打印 · 迁移" },
        ].map((item) => (
          <Card key={item.label} className="py-4">
            <CardHeader className="px-4 pb-1">
              <CardDescription className="text-[0.72rem]">{item.label}</CardDescription>
            </CardHeader>
            <CardContent className="px-4">
              <div className="flex items-baseline gap-1">
                <span className="text-2xl font-semibold tabular-nums">{item.value}</span>
                <span className="text-[0.75rem] text-muted-foreground">{item.unit}</span>
              </div>
              <p className="mt-1 text-[0.72rem] text-muted-foreground">{item.hint}</p>
            </CardContent>
          </Card>
        ))}
      </section>

      <section className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-[0.9rem]">已就位</CardTitle>
            <CardDescription className="text-[0.75rem]">可以直接拿来用的部分</CardDescription>
          </CardHeader>
          <CardContent>
            <ul className="flex flex-col gap-2">
              {READY.map((item) => (
                <li key={item} className="flex gap-2 text-[0.8rem] leading-relaxed">
                  <CheckIcon className="mt-0.5 size-3.5 shrink-0 text-status-success" />
                  <span className="min-w-0 text-muted-foreground">{item}</span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-[0.9rem]">下一步</CardTitle>
            <CardDescription className="text-[0.75rem]">业务确定后按这个顺序走</CardDescription>
          </CardHeader>
          <CardContent>
            <ol className="flex flex-col gap-2">
              {NEXT.map((item, index) => (
                <li key={item} className="flex gap-2.5 text-[0.8rem] leading-relaxed">
                  <span className="mt-0.5 inline-flex size-4 shrink-0 items-center justify-center rounded-full bg-muted text-[0.65rem] tabular-nums text-muted-foreground">
                    {index + 1}
                  </span>
                  <span className="min-w-0 text-muted-foreground">{item}</span>
                </li>
              ))}
            </ol>
          </CardContent>
        </Card>
      </section>
    </div>
  );
}
