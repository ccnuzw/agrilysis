import { useCallback, useEffect, useState } from "react";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { fetchHealth, healthLabel, type HealthDto } from "@/api/health";
import { fetchReadiness, type ReadinessDto } from "@/api/readiness";
import { version } from "@/constants/app";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。四种状态必须都有对应界面，不能只做成功态。 */
type LoadState = "loading" | "ok" | "error";

/** 把失败原因转成能给用户看的文案。 */
function describeFailure(error: unknown): string {
  return error instanceof ApiError ? error.message : "请求失败，请稍后再试";
}

/**
 * 依赖就绪卡片：展示后端 `/ready` 的真实探活结果。
 *
 * 依赖不可用时后端返回 503，这里走失败分支并显示后端给的提示，
 * 不自己做「降级也算正常」的判断。
 */
function ReadinessCard() {
  const [state, setState] = useState<LoadState>("loading");
  const [report, setReport] = useState<ReadinessDto | null>(null);
  const [message, setMessage] = useState("");

  const load = useCallback(() => {
    setState("loading");
    fetchReadiness()
      .then((data) => {
        setReport(data);
        setState("ok");
      })
      .catch((error: unknown) => {
        setReport(null);
        setMessage(describeFailure(error));
        setState("error");
      });
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-[0.9rem]">依赖就绪</CardTitle>
        <CardDescription className="text-[0.75rem]">
          请求 <code className="font-mono text-[0.72rem]">GET /api/v1/ready</code>
          ，后端会真的去 ping 数据库与缓存
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {state === "loading" && (
          <div className="flex flex-col gap-2" aria-busy="true" aria-live="polite">
            <Skeleton className="h-4 w-32" />
            <Skeleton className="h-3 w-48" />
          </div>
        )}

        {state === "ok" && report && (
          <div className="flex flex-col gap-2" aria-live="polite">
            {report.components.map((item) => (
              <div key={item.name} className="flex items-center gap-2 text-sm">
                <span
                  aria-hidden
                  className={
                    item.ok
                      ? "size-2 rounded-full bg-status-success"
                      : "size-2 rounded-full bg-destructive"
                  }
                />
                <span className="font-mono text-[0.8rem]">{item.name}</span>
                <span className="text-[0.78rem] text-muted-foreground">
                  {item.ok ? "可用" : (item.detail ?? "不可用")}
                </span>
              </div>
            ))}
            {report.components.length === 0 && (
              <p className="text-[0.78rem] text-muted-foreground">
                没有配置任何依赖，这次没有可检查的项。
              </p>
            )}
            {report.skipped && report.skipped.length > 0 && (
              <p className="text-[0.78rem] text-muted-foreground">
                未配置：{report.skipped.join("、")}
              </p>
            )}
          </div>
        )}

        {state === "error" && (
          <div className="flex flex-col gap-2" role="alert">
            <div className="flex items-center gap-2">
              <span aria-hidden className="size-2 rounded-full bg-destructive" />
              <span className="text-sm text-destructive">{message}</span>
            </div>
            <p className="text-[0.78rem] leading-relaxed text-muted-foreground">
              起依赖：
              <code className="font-mono text-[0.72rem]">cd backend &amp;&amp; make db-up</code>。
              本地没装数据库时，把 <code className="font-mono text-[0.72rem]">database.dsn</code>{" "}
              留空即可， 依赖会被跳过而不是判红。
            </p>
          </div>
        )}

        <div className="flex items-center gap-2">
          <Button size="sm" variant="outline" onClick={load} disabled={state === "loading"}>
            {state === "loading" ? "检查中…" : "重新检查"}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

/**
 * 运行状态页：确认前端起得来、后端连得上，并展示服务端版本与依赖就绪情况。
 */
export function StatusPage() {
  const [state, setState] = useState<LoadState>("loading");
  const [health, setHealth] = useState<HealthDto | null>(null);

  const load = useCallback(() => {
    setState("loading");
    fetchHealth()
      .then((data) => {
        setHealth(data);
        setState("ok");
      })
      .catch(() => {
        setHealth(null);
        setState("error");
      });
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">后端连通性</CardTitle>
          <CardDescription className="text-[0.75rem]">
            请求 <code className="font-mono text-[0.72rem]">GET /api/v1/health</code>
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {state === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true" aria-live="polite">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-3 w-24" />
            </div>
          )}

          {state === "ok" && health && (
            <div className="flex items-center gap-2" aria-live="polite">
              <span aria-hidden className="size-2 rounded-full bg-status-success" />
              <span className="text-sm">{healthLabel(health)}</span>
            </div>
          )}

          {state === "error" && (
            <div className="flex flex-col gap-2" role="alert">
              <div className="flex items-center gap-2">
                <span aria-hidden className="size-2 rounded-full bg-destructive" />
                <span className="text-sm text-destructive">连不上后端</span>
              </div>
              <p className="text-[0.78rem] leading-relaxed text-muted-foreground">
                先确认后端已启动（
                <code className="font-mono text-[0.72rem]">cd backend &amp;&amp; make run</code>），
                且前端代理指向同一个端口。
              </p>
            </div>
          )}

          <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" onClick={load} disabled={state === "loading"}>
              {state === "loading" ? "检查中…" : "重新检查"}
            </Button>
          </div>
        </CardContent>
      </Card>

      <ReadinessCard />

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">当前版本</CardTitle>
          <CardDescription className="text-[0.75rem]">
            前端版本来自构建期注入，后端版本来自服务端返回
          </CardDescription>
        </CardHeader>
        <CardContent>
          <dl className="grid grid-cols-1 gap-2 text-[0.8rem] sm:grid-cols-2">
            <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
              <dt className="text-muted-foreground">前端</dt>
              <dd className="font-mono tabular-nums">{version}</dd>
            </div>
            <div className="flex items-center justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2">
              <dt className="text-muted-foreground">后端</dt>
              <dd className="font-mono tabular-nums">{health?.version ?? "—"}</dd>
            </div>
          </dl>
        </CardContent>
      </Card>
    </div>
  );
}
