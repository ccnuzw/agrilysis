import { useState } from "react";

import {
  computeRegionSpread,
  createDecision,
  createView,
  draftView,
  fetchOnePager,
  ingestObservation,
  type AgriDecision,
  type AgriIndicator,
  type AgriObservation,
  type AgriOnePager,
  type AgriView,
  type CreateViewInput,
} from "@/api/agri";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/utils/requests";
/** 工作台各异步阶段的稳定键。 */
type WorkbenchStage = "ingest" | "compute" | "draft" | "view" | "decision" | "pager";

/** 最近失败阶段及其可读错误。 */
interface WorkbenchError {
  /** 失败阶段键。 */
  stage: WorkbenchStage;
  /** 可展示的错误信息。 */
  message: string;
}

/** 阶段错误提示，始终提供对应阶段的重试动作。 */
export function StageErrorNotice({
  stage,
  message,
  onRetry,
}: {
  stage: string;
  message: string;
  onRetry: () => void;
}) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-[0.8rem] text-destructive"
    >
      <span>
        {stage}失败：{message}
      </span>
      <Button size="sm" variant="outline" onClick={onRetry}>
        重试{stage}
      </Button>
    </div>
  );
}

/** 阶段错误的用户可见名称。 */
const STAGE_LABELS: Record<WorkbenchStage, string> = {
  ingest: "录入观测",
  compute: "计算价差",
  draft: "起草观点",
  view: "落库观点",
  decision: "创建决策",
  pager: "生成一页纸",
};

/** 方向选项（中文展示 + 取值）。 */
const DIRECTIONS = [
  { value: "long", label: "看多" },
  { value: "short", label: "看空" },
  { value: "neutral", label: "中性" },
] as const;

/** 数值展示，固定两位小数。 */
function money(value: number): string {
  return value.toFixed(2);
}

/**
 * 判断置信度文本是否是合法取值（0–1 的有限数）。
 *
 * 空串按非法处理：Number("") 会得到 0，不能当成「用户填了 0」。
 *
 * @param raw 用户输入的置信度文本
 * @returns 是否在 [0,1] 内
 */
export function isValidConfidence(raw: string): boolean {
  if (raw.trim() === "") {
    return false;
  }
  const value = Number(raw);
  return Number.isFinite(value) && value >= 0 && value <= 1;
}

/**
 * 判断草稿在上报前是否可提交：置信度合法且失效条件非空。
 *
 * @param confidence 置信度文本
 * @param invalidation 失效条件文本
 * @returns 是否满足落库前提
 */
export function isDraftEditable(confidence: string, invalidation: string): boolean {
  return isValidConfidence(confidence) && invalidation.trim() !== "";
}

/**
 * 用草稿与用户在确认前的微调，组装观点落库请求。
 *
 * 作者类型固定为 hybrid：草稿由 AI 装配、由人确认，不是纯 AI 观点。
 *
 * @param draft Copilot 草稿
 * @param confidence 用户微调后的置信度文本
 * @param invalidation 用户微调后的失效条件文本
 * @returns 落库参数（前端 camelCase）
 */
export function buildCreateViewInput(
  draft: AgriView,
  confidence: string,
  invalidation: string,
): CreateViewInput {
  return {
    instrument: draft.instrument,
    dimension: draft.dimension,
    direction: draft.direction,
    windowStart: draft.windowStart,
    windowEnd: draft.windowEnd,
    confidence: Number(confidence),
    grounding: [...draft.grounding],
    invalidationCondition: invalidation.trim(),
    authorType: "hybrid",
  };
}

/**
 * 决策工作台：一条最窄垂直切片的可视化闭环。
 *
 * 依次走 录入观测 → 计算区域价差 → Copilot 起草观点 → 确认落库 → 创建决策 → 一页纸。
 * 每一步都只在成功后才解锁下一步；失败提示与重试动作固定在对应阶段。
 */
export function DecisionWorkbenchPage() {
  const [seriesA, setSeriesA] = useState("corn:A");
  const [seriesB, setSeriesB] = useState("corn:B");
  const [instrument, setInstrument] = useState("corn");
  const [unit, setUnit] = useState("元/吨");
  const [valueA, setValueA] = useState("3000");
  const [valueB, setValueB] = useState("2800");
  const [direction, setDirection] = useState<string>("long");

  const [observations, setObservations] = useState<{
    a?: AgriObservation;
    b?: AgriObservation;
  }>({});
  const [indicator, setIndicator] = useState<AgriIndicator | null>(null);
  const [draft, setDraft] = useState<AgriView | null>(null);
  const [confidenceInput, setConfidenceInput] = useState("");
  const [invalidationInput, setInvalidationInput] = useState("");
  const [view, setView] = useState<AgriView | null>(null);
  const [decision, setDecision] = useState<AgriDecision | null>(null);
  const [pager, setPager] = useState<AgriOnePager | null>(null);

  const [busy, setBusy] = useState<string>("");
  const [error, setError] = useState<WorkbenchError | null>(null);

  /** 统一处理阶段加载态与错误态。 */
  async function run(stage: WorkbenchStage, task: () => Promise<void>): Promise<void> {
    setBusy(stage);
    setError(null);
    try {
      await task();
    } catch (err) {
      setError({
        stage,
        message: err instanceof ApiError ? err.message : "操作失败，请稍后再试",
      });
    } finally {
      setBusy("");
    }
  }

  /** 清空草稿及其微调输入，避免旧草稿的置信度 / 失效条件串到下一次。 */
  function clearDraft(): void {
    setDraft(null);
    setConfidenceInput("");
    setInvalidationInput("");
  }

  /** 任一录入输入变化都会让观测及其下游全部失效，避免拿旧数据继续往下走。 */
  function invalidateAll(): void {
    setObservations({});
    setIndicator(null);
    clearDraft();
    setView(null);
    setDecision(null);
    setPager(null);
    setError(null);
  }

  /** 方向变化只让观点及其下游失效，观测与指标仍然有效。 */
  function invalidateJudgment(): void {
    clearDraft();
    setView(null);
    setDecision(null);
    setPager(null);
    setError(null);
  }

  function updateObservationInput(setter: (value: string) => void, value: string): void {
    setter(value);
    invalidateAll();
  }

  const bothIngested = Boolean(observations.a && observations.b);

  const ingest = () => {
    const priceA = Number(valueA);
    const priceB = Number(valueB);
    if (!valueA.trim() || !valueB.trim() || !Number.isFinite(priceA) || !Number.isFinite(priceB)) {
      setError({ stage: "ingest", message: "请为 A、B 两条观测输入有效数值。" });
      return;
    }
    return run("ingest", async () => {
      const now = new Date().toISOString();
      // A 已成功时只补 B：失败重试不会把 A 再追加一遍（事实只追加，不会覆盖）。
      let a = observations.a;
      if (!a) {
        a = await ingestObservation({
          seriesKey: seriesA,
          instrument,
          region: seriesA,
          unit,
          value: priceA,
          businessTime: now,
        });
        setObservations((prev) => ({ ...prev, a }));
      }
      const b = await ingestObservation({
        seriesKey: seriesB,
        instrument,
        region: seriesB,
        unit,
        value: priceB,
        businessTime: now,
      });
      setObservations({ a, b });
      setIndicator(null);
      clearDraft();
      setView(null);
      setDecision(null);
      setPager(null);
    });
  };

  const compute = () =>
    run("compute", async () => {
      const ind = await computeRegionSpread(seriesA, seriesB);
      setIndicator(ind);
      clearDraft();
      setView(null);
      setDecision(null);
      setPager(null);
    });

  const draftFromIndicator = () =>
    run("draft", async () => {
      if (!indicator) {
        return;
      }
      const result = await draftView(indicator.id, direction);
      setDraft(result);
      // 用草稿默认值初始化可微调项，用户可直接确认或先改再确认。
      setConfidenceInput(String(result.confidence));
      setInvalidationInput(result.invalidationCondition);
      setView(null);
      setDecision(null);
      setPager(null);
    });

  const confirmView = () =>
    run("view", async () => {
      if (!draft || !isDraftEditable(confidenceInput, invalidationInput)) {
        return;
      }
      const saved = await createView(
        buildCreateViewInput(draft, confidenceInput, invalidationInput),
      );
      setView(saved);
      setDecision(null);
      setPager(null);
    });

  const confirmDecision = () =>
    run("decision", async () => {
      if (!view) {
        return;
      }
      const saved = await createDecision({
        decisionType: "purchase",
        action: "buy",
        linkedViewIds: [view.id],
        size: 100,
        unit: "吨",
      });
      setDecision(saved);
      setPager(null);
    });

  const loadOnePager = () =>
    run("pager", async () => {
      if (!decision) {
        return;
      }
      setPager(await fetchOnePager(decision.id));
    });

  const draftReady = draft !== null && isDraftEditable(confidenceInput, invalidationInput);

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h1 className="text-base font-semibold tracking-tight">决策工作台</h1>
        <p className="text-[0.8rem] text-muted-foreground">
          玉米 · 区域价差 · 采购决策。一条最窄垂直切片，从原子观测走到可回溯的一页纸。
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">1. 录入两条基准观测</CardTitle>
          <CardDescription className="text-[0.75rem]">
            事实只追加、不修改；同一品种同一单位的 A、B 两地区现货价。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {error?.stage === "ingest" && (
            <StageErrorNotice
              stage={STAGE_LABELS.ingest}
              message={error.message}
              onRetry={ingest}
            />
          )}
          <fieldset disabled={busy !== ""} className="grid min-w-0 gap-3 sm:grid-cols-2">
            <div className="flex flex-col gap-1">
              <Label htmlFor="series-a">A 序列</Label>
              <Input
                id="series-a"
                value={seriesA}
                onChange={(e) => updateObservationInput(setSeriesA, e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="value-a">A 数值</Label>
              <Input
                id="value-a"
                type="number"
                value={valueA}
                onChange={(e) => updateObservationInput(setValueA, e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="series-b">B 序列</Label>
              <Input
                id="series-b"
                value={seriesB}
                onChange={(e) => updateObservationInput(setSeriesB, e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="value-b">B 数值</Label>
              <Input
                id="value-b"
                type="number"
                value={valueB}
                onChange={(e) => updateObservationInput(setValueB, e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="instrument">品种</Label>
              <Input
                id="instrument"
                value={instrument}
                onChange={(e) => updateObservationInput(setInstrument, e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1">
              <Label htmlFor="unit">单位</Label>
              <Input
                id="unit"
                value={unit}
                onChange={(e) => updateObservationInput(setUnit, e.target.value)}
              />
            </div>
          </fieldset>
          <div className="flex items-center gap-2">
            <Button size="sm" onClick={ingest} disabled={busy !== "" || bothIngested}>
              {busy === "ingest"
                ? "录入中…"
                : bothIngested
                  ? "已录入 A、B"
                  : observations.a
                    ? "补录 B"
                    : "录入 A、B"}
            </Button>
            {observations.a && observations.b && (
              <span className="text-[0.78rem] text-muted-foreground">
                已录入 #{observations.a.id} / #{observations.b.id}
              </span>
            )}
            {observations.a && !observations.b && (
              <span className="text-[0.78rem] text-muted-foreground">
                已录入 A #{observations.a.id}，还差 B
              </span>
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">2. 计算区域价差</CardTitle>
          <CardDescription className="text-[0.75rem]">
            确定性代码算 A − B，LLM 不参与；结果连同输入观测一起入库。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {error?.stage === "compute" && (
            <StageErrorNotice
              stage={STAGE_LABELS.compute}
              message={error.message}
              onRetry={compute}
            />
          )}
          {busy === "compute" && <Skeleton className="h-4 w-40" />}
          {indicator && (
            <div className="text-sm" aria-live="polite">
              价差 ={" "}
              <span className="font-semibold tabular-nums whitespace-nowrap overflow-hidden text-ellipsis">
                {money(indicator.value)} {indicator.unit}
              </span>{" "}
              <span className="text-[0.75rem] text-muted-foreground">
                （指标 #{indicator.id}，输入观测 {indicator.inputObservationIds.join("、")}）
              </span>
            </div>
          )}
          {!indicator && busy !== "compute" && (
            <p className="text-[0.78rem] text-muted-foreground">尚未计算。</p>
          )}
          <Button
            size="sm"
            variant="outline"
            onClick={compute}
            disabled={busy !== "" || !observations.a || !observations.b}
          >
            {busy === "compute" ? "计算中…" : "计算 A − B"}
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">3. Copilot 起草观点</CardTitle>
          <CardDescription className="text-[0.75rem]">
            AI 只起草不落库：自动装配依据与默认失效条件，你可在确认前微调置信度与失效条件。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2">
            {DIRECTIONS.map((d) => (
              <Button
                key={d.value}
                size="xs"
                variant={direction === d.value ? "default" : "outline"}
                onClick={() => {
                  setDirection(d.value);
                  invalidateJudgment();
                }}
                disabled={busy !== ""}
              >
                {d.label}
              </Button>
            ))}
            <Button size="sm" onClick={draftFromIndicator} disabled={busy !== "" || !indicator}>
              {busy === "draft" ? "起草中…" : "Copilot 起草"}
            </Button>
          </div>
          {error?.stage === "draft" && (
            <StageErrorNotice
              stage={STAGE_LABELS.draft}
              message={error.message}
              onRetry={draftFromIndicator}
            />
          )}
          {draft && (
            <div className="flex flex-col gap-3 rounded-lg bg-muted/40 p-3 text-[0.78rem]">
              {/* 草稿出现时播报方向与作者；可编辑输入放在 live region 外，避免每次按键都重播整块 */}
              <div
                className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground"
                aria-live="polite"
              >
                <span>方向：{draft.direction}</span>
                <span>作者：{draft.authorType}</span>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <div className="flex flex-col gap-1">
                  <Label htmlFor="draft-confidence">置信度（0–1）</Label>
                  <Input
                    id="draft-confidence"
                    type="number"
                    inputMode="decimal"
                    min={0}
                    max={1}
                    step={0.01}
                    value={confidenceInput}
                    onChange={(e) => setConfidenceInput(e.target.value)}
                    aria-invalid={!isValidConfidence(confidenceInput)}
                  />
                </div>
                <div className="flex flex-col gap-1">
                  <Label htmlFor="draft-invalidation">失效条件</Label>
                  <Input
                    id="draft-invalidation"
                    value={invalidationInput}
                    onChange={(e) => setInvalidationInput(e.target.value)}
                    aria-invalid={invalidationInput.trim() === ""}
                  />
                </div>
              </div>
              {!draftReady && (
                <p role="status" className="text-[0.75rem] text-status-warning">
                  置信度需在 0–1 之间，失效条件不能为空，满足后才能确认落库。
                </p>
              )}
              <p className="text-muted-foreground">依据：{draft.grounding.join("、")}</p>
            </div>
          )}
          {!draft && busy !== "draft" && (
            <p className="text-[0.78rem] text-muted-foreground">尚未起草。</p>
          )}
          {error?.stage === "view" && (
            <StageErrorNotice
              stage={STAGE_LABELS.view}
              message={error.message}
              onRetry={confirmView}
            />
          )}
          <Button size="sm" onClick={confirmView} disabled={busy !== "" || !draftReady}>
            {busy === "view" ? "落库中…" : "确认落库观点"}
          </Button>
          {view && (
            <p className="text-[0.78rem] text-status-success" aria-live="polite">
              观点 #{view.id} 已落库（{view.status}）。
            </p>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">4. 创建决策</CardTitle>
          <CardDescription className="text-[0.75rem]">
            决策必须关联一条生效中的观点，才会被记进决策账。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {error?.stage === "decision" && (
            <StageErrorNotice
              stage={STAGE_LABELS.decision}
              message={error.message}
              onRetry={confirmDecision}
            />
          )}
          <Button size="sm" onClick={confirmDecision} disabled={busy !== "" || !view}>
            {busy === "decision" ? "创建中…" : "创建采购决策（买 100 吨）"}
          </Button>
          {decision && (
            <p className="text-[0.78rem] text-muted-foreground" aria-live="polite">
              决策 #{decision.id}：{decision.decisionType} / {decision.action} / {decision.size}{" "}
              {decision.unit}（{decision.status}）
            </p>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-[0.9rem]">5. 一页纸（可回溯）</CardTitle>
          <CardDescription className="text-[0.75rem]">
            把决策、观点、指标一直下钻到原子观测：可复现、可审计。
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {error?.stage === "pager" && (
            <StageErrorNotice
              stage={STAGE_LABELS.pager}
              message={error.message}
              onRetry={loadOnePager}
            />
          )}
          {busy === "pager" && <Skeleton className="h-4 w-48" />}
          <Button
            size="sm"
            variant="outline"
            onClick={loadOnePager}
            disabled={busy !== "" || !decision}
          >
            {busy === "pager" ? "生成中…" : "生成一页纸"}
          </Button>
          {pager &&
            pager.views.map((lineage) => (
              <div
                key={lineage.view.id}
                className="rounded-lg border border-border p-3 text-[0.78rem]"
                aria-live="polite"
              >
                <p className="font-medium">
                  观点 #{lineage.view.id} · {lineage.view.direction} · 置信度{" "}
                  {lineage.view.confidence.toFixed(2)}
                </p>
                <p className="mt-1 text-muted-foreground">
                  指标：
                  {lineage.indicators.map((ind) => `#${ind.id} ${money(ind.value)}`).join("、") ||
                    "—"}
                </p>
                <ul className="mt-1 flex flex-col gap-0.5 text-muted-foreground">
                  {lineage.observations.map((obs) => (
                    <li key={obs.id} className="flex flex-wrap gap-x-3">
                      <span className="font-mono">{obs.seriesKey}</span>
                      <span className="tabular-nums">
                        {money(obs.value)} {obs.unit}
                      </span>
                      <span>{new Date(obs.businessTime).toLocaleString()}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          {!pager && busy !== "pager" && (
            <p className="text-[0.78rem] text-muted-foreground">尚未生成一页纸。</p>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
