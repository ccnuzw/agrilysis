import { ArrowLeftIcon, RefreshCwIcon, SearchIcon, TriangleAlertIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { toast } from "sonner";

import {
  getProvider,
  listProviderModels,
  syncProvider,
  testProvider,
  updateModelEnabled,
  type ProviderModel,
  type ModelProvider,
  type ModelTestResult,
} from "@/api/model-providers";
import { TestStatusButton, notifyTestResult } from "@/components/models/test-status-button";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 模型列表筛选条件。 */
interface ModelQuery {
  /** 页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
  /** 搜索词。 */
  q: string;
  /** 类型筛选。 */
  type: string;
  /** 能力筛选。 */
  capability: string;
  /** 开放状态筛选。 */
  enabled: string;
}

/** 模型类型展示名。 */
const TYPE_LABELS: Record<string, string> = {
  chat: "对话",
  embedding: "嵌入",
  rerank: "重排",
  image: "图像",
  audio: "音频",
  transcription: "语音识别",
  speech: "语音合成",
  video: "视频",
  moderation: "审核",
  unknown: "未知",
};

/** 能力展示名。 */
const CAPABILITY_LABELS: Array<{ key: keyof ProviderModel["capabilities"]; label: string }> = [
  { key: "vision", label: "视觉" },
  { key: "tools", label: "工具" },
  { key: "reasoning", label: "推理" },
  { key: "streaming", label: "流式" },
  { key: "json_mode", label: "JSON" },
];

/** 证据来源展示名。 */
const SOURCE_LABELS: Record<string, string> = {
  provider: "供应商声明",
  curated: "目录条目",
  family: "家族规则",
  unknown: "未知",
};

/** 把 token 数格式化成可读单位。 */
function formatTokens(value: number): string {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2).replace(/\.?0+$/, "")}M`;
  if (value >= 1_000) return `${Math.round(value / 1_000)}K`;
  return String(value);
}

/** 能力 chip 的说明文字：来源 + 置信度。 */
function capabilityHint(
  label: string,
  fact?: { source: string; confidence?: string },
  supported?: boolean | null,
): string {
  const status = supported === false ? "，不支持" : supported === null ? "，未知" : "";
  if (!fact) return `${label}${status}`;
  const source = SOURCE_LABELS[fact.source] ?? fact.source;
  const estimate = fact.confidence === "estimate" ? "，估计值" : "";
  return `${label}：${source}${estimate}${status}`;
}

/** 详情头部只保留最高优先级的一条警告。 */
function providerWarning(provider: ModelProvider): string {
  if (!provider.enabled) {
    return "供应商已停用，用户端看不到其下任何模型。";
  }
  if (provider.enabled_model_count === 0) {
    return "还没有开放模型，用户端将无模型可选。";
  }
  return "";
}

/**
 * 供应商详情页：概览与模型表。
 *
 * 模型默认停用；管理员在这里逐个或批量开放，用户端才会看到。
 */
export function ModelProviderDetailPage() {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const providerID = Number(id);
  return (
    <ModelProviderDetailPane providerID={providerID} onBack={() => navigate("/admin/models")} />
  );
}

/** 供应商详情面板：可独立渲染，也可作为左右分栏的右侧详情区。 */
export function ModelProviderDetailPane({
  providerID,
  onBack,
  onProviderChange,
  reloadToken = 0,
  embedded = false,
}: {
  providerID: number;
  onBack?: () => void;
  onProviderChange?: (provider: ModelProvider) => void;
  reloadToken?: number;
  embedded?: boolean;
}) {
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [provider, setProvider] = useState<ModelProvider | null>(null);
  const [models, setModels] = useState<ProviderModel[]>([]);
  const [total, setTotal] = useState(0);
  const [query, setQuery] = useState<ModelQuery>({
    page: 1,
    size: 20,
    q: "",
    type: "",
    capability: "",
    enabled: "",
  });
  const [searchDraft, setSearchDraft] = useState("");
  const [busyIDs, setBusyIDs] = useState<Set<number>>(() => new Set());
  const [syncing, setSyncing] = useState(false);
  const [testingIDs, setTestingIDs] = useState<Set<number>>(() => new Set());
  const [modelResults, setModelResults] = useState<Record<number, ModelTestResult>>({});

  const loadSeq = useRef(0);
  const providerRef = useRef(providerID);
  if (providerRef.current !== providerID) {
    providerRef.current = providerID;
  }

  /** 标记 / 清除进行中的操作；用集合保证并发操作互不覆盖。 */
  function markBusy(id: number, busy: boolean) {
    setBusyIDs((prev) => {
      const next = new Set(prev);
      if (busy) {
        next.add(id);
      } else {
        next.delete(id);
      }
      return next;
    });
  }

  function markTesting(id: number, testing: boolean) {
    setTestingIDs((prev) => {
      const next = new Set(prev);
      if (testing) {
        next.add(id);
      } else {
        next.delete(id);
      }
      return next;
    });
  }

  const load = useCallback(() => {
    if (!Number.isFinite(providerID) || providerID <= 0) {
      setMessage("供应商 ID 不合法");
      setState("error");
      return;
    }
    const seq = ++loadSeq.current;
    setState((prev) => (prev === "ok" ? "ok" : "loading"));
    Promise.all([getProvider(providerID), listProviderModels(providerID, query)])
      .then(([providerItem, page]) => {
        if (seq !== loadSeq.current) {
          return;
        }
        setProvider(providerItem);
        setModels(page.items);
        setTotal(page.total);
        setState("ok");
        onProviderChange?.(providerItem);
      })
      .catch((error: unknown) => {
        if (seq !== loadSeq.current) {
          return;
        }
        setMessage(error instanceof ApiError ? error.message : "加载供应商详情失败");
        setState("error");
      });
  }, [providerID, query, onProviderChange]);

  useEffect(() => {
    load();
  }, [load, reloadToken]);

  useEffect(() => {
    const timer = setTimeout(() => {
      const next = searchDraft.trim();
      setQuery((prev) => (prev.q === next ? prev : { ...prev, page: 1, q: next }));
    }, 300);
    return () => clearTimeout(timer);
  }, [searchDraft]);

  useEffect(() => {
    setModelResults({});
    setBusyIDs(new Set());
    setTestingIDs(new Set());
    setSyncing(false);
  }, [providerID]);

  /** 同步模型。 */
  async function runSync() {
    const startedFor = providerID;
    setSyncing(true);
    try {
      const result = await syncProvider(startedFor);
      if (providerRef.current !== startedFor) {
        return;
      }
      toast.success("同步完成", {
        description: `新增 ${result.added}，更新 ${result.updated}，删除 ${result.deleted}${
          result.added > 0 ? "；新模型默认停用" : ""
        }`,
      });
      load();
    } catch {
      /* 请求层已统一提示 */
    } finally {
      if (providerRef.current === startedFor) {
        setSyncing(false);
      }
    }
  }

  /** 修改单个模型开放状态。 */
  async function toggleModel(model: ProviderModel) {
    const startedFor = providerID;
    markBusy(model.id, true);
    try {
      const updated = await updateModelEnabled(startedFor, model.id, !model.enabled);
      if (providerRef.current !== startedFor) {
        return;
      }
      const filterMismatch =
        (query.enabled === "true" && !updated.enabled) ||
        (query.enabled === "false" && updated.enabled);
      setModels((prev) => {
        const next = prev.map((item) => (item.id === updated.id ? updated : item));
        return filterMismatch ? next.filter((item) => item.id !== updated.id) : next;
      });
      if (filterMismatch) {
        setTotal((prev) => Math.max(0, prev - 1));
      }
      if (provider) {
        const nextProvider = {
          ...provider,
          enabled_model_count: Math.max(
            0,
            provider.enabled_model_count + (updated.enabled ? 1 : -1),
          ),
        };
        setProvider(nextProvider);
        onProviderChange?.(nextProvider);
      }
      toast.success(
        `${model.display_name || model.model_id} ${updated.enabled ? "已开放" : "已停用"}`,
      );
    } finally {
      markBusy(model.id, false);
    }
  }

  /** 测试单个模型。 */
  async function runTest(model: ProviderModel) {
    const startedFor = providerID;
    markTesting(model.id, true);
    try {
      const result = await testProvider(startedFor, model.model_id);
      if (providerRef.current !== startedFor) {
        return;
      }
      setModelResults((prev) => ({ ...prev, [model.id]: result }));
      notifyTestResult(result, model.display_name || model.model_id);
    } catch {
      /* 请求层已统一提示 */
    } finally {
      markTesting(model.id, false);
    }
  }

  /** 清空搜索与筛选，回到第一页。 */
  function clearFilters() {
    setSearchDraft("");
    setQuery((prev) => ({
      ...prev,
      page: 1,
      q: "",
      type: "",
      capability: "",
      enabled: "",
    }));
  }

  const totalPages = Math.max(1, Math.ceil(total / query.size));
  const pageClass = embedded
    ? "flex w-full min-w-0 flex-col gap-4"
    : "mx-auto flex w-full max-w-[1600px] flex-col gap-4";

  if (state === "loading") {
    return (
      <div className={`${pageClass} gap-3`} aria-busy="true">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-24 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (state === "error" || !provider) {
    return (
      <div className={`${pageClass} gap-3`} role="alert">
        <p className="text-[0.85rem] text-destructive">{message || "供应商不存在"}</p>
        {!embedded && (
          <Button size="sm" variant="outline" className="self-start" onClick={() => onBack?.()}>
            返回列表
          </Button>
        )}
      </div>
    );
  }

  const lastSyncedAt = provider.last_synced_at
    ? new Date(provider.last_synced_at).toLocaleString("zh-CN")
    : "从未";
  const warning = providerWarning(provider);

  return (
    <div className={pageClass}>
      <Card size="sm">
        <CardContent className="flex flex-col gap-1.5">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            {!embedded && (
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="返回供应商列表"
                onClick={() => onBack?.()}
              >
                <ArrowLeftIcon />
              </Button>
            )}
            <CardTitle className="min-w-0 truncate text-[0.95rem]" title={provider.name}>
              {provider.name}
            </CardTitle>
            <span className="shrink-0 text-[0.68rem] whitespace-nowrap text-muted-foreground">
              {provider.protocol === "anthropic" ? "Anthropic" : "OpenAI 兼容"}
            </span>
            <span aria-hidden className="text-[0.68rem] text-border">
              ·
            </span>
            <span
              className={cn(
                "inline-flex shrink-0 items-center gap-1 text-[0.68rem] whitespace-nowrap",
                provider.enabled ? "text-foreground" : "text-muted-foreground",
              )}
            >
              <span
                aria-hidden
                className={cn(
                  "size-1.5 rounded-full",
                  provider.enabled ? "bg-status-success" : "bg-muted-foreground",
                )}
              />
              {provider.enabled ? "已启用" : "已停用"}
            </span>
            <div className="ml-auto flex shrink-0 items-center">
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="更新模型"
                title="更新模型"
                disabled={syncing}
                onClick={runSync}
              >
                <RefreshCwIcon className={syncing ? "animate-spin" : undefined} />
              </Button>
            </div>
          </div>
          <p
            className="truncate font-mono text-[0.72rem] text-muted-foreground"
            title={provider.base_url}
          >
            {provider.base_url}
          </p>
          <div className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[0.7rem] text-muted-foreground">
            <span>
              <span className="font-medium text-foreground tabular-nums">
                {provider.enabled_model_count}/{provider.model_count}
              </span>{" "}
              已开放
            </span>
            <span aria-hidden>·</span>
            <span className={provider.has_api_key ? undefined : "text-destructive"}>
              {provider.has_api_key ? "Key 已配置" : "Key 缺失"}
            </span>
            <span aria-hidden>·</span>
            <span>最近同步 {lastSyncedAt}</span>
          </div>
          {warning && (
            <div className="flex items-start gap-1.5 rounded-lg bg-status-warning/10 px-2 py-1.5 text-[0.72rem] text-foreground">
              <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0 text-status-warning" />
              {warning}
            </div>
          )}
        </CardContent>
      </Card>

      <Card size="sm">
        <CardHeader className="flex flex-row items-baseline gap-2">
          <CardTitle className="text-[0.9rem]">模型目录</CardTitle>
          <span className="text-[0.7rem] text-muted-foreground tabular-nums">
            {provider.enabled_model_count}/{provider.model_count} 已开放
          </span>
        </CardHeader>
        <CardContent className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <div className="relative min-w-32 flex-1 basis-48">
              <SearchIcon
                aria-hidden
                className="pointer-events-none absolute top-1/2 left-2 size-3 -translate-y-1/2 text-muted-foreground"
              />
              <Input
                aria-label="搜索模型"
                value={searchDraft}
                placeholder="模型 ID 或展示名"
                onChange={(event) => setSearchDraft(event.target.value)}
                className="h-8 pl-7 text-[0.78rem]"
              />
            </div>
            <select
              aria-label="按类型筛选"
              className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-[0.78rem] outline-none focus-visible:border-ring dark:bg-input/30"
              value={query.type}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, page: 1, type: event.target.value }))
              }
            >
              <option value="">全部类型</option>
              <option value="chat">对话</option>
              <option value="embedding">嵌入</option>
              <option value="rerank">重排</option>
              <option value="image">图像</option>
              <option value="audio">音频</option>
              <option value="video">视频</option>
            </select>
            <select
              aria-label="按能力筛选"
              className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-[0.78rem] outline-none focus-visible:border-ring dark:bg-input/30"
              value={query.capability}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, page: 1, capability: event.target.value }))
              }
            >
              <option value="">全部能力</option>
              <option value="vision">视觉</option>
              <option value="tools">工具</option>
              <option value="reasoning">推理</option>
              <option value="streaming">流式</option>
              <option value="json_mode">JSON</option>
            </select>
            <select
              aria-label="按开放状态筛选"
              className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-[0.78rem] outline-none focus-visible:border-ring dark:bg-input/30"
              value={query.enabled}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, page: 1, enabled: event.target.value }))
              }
            >
              <option value="">全部状态</option>
              <option value="true">已开放</option>
              <option value="false">已停用</option>
            </select>
          </div>

          {models.length === 0 ? (
            <div className="flex flex-col items-start gap-2 py-6">
              <p className="text-[0.85rem]">
                {provider.model_count === 0 ? "尚未添加模型。" : "没有匹配的模型。"}
              </p>
              {provider.model_count === 0 ? (
                <Button size="sm" variant="outline" onClick={runSync} disabled={syncing}>
                  <RefreshCwIcon />
                  更新模型
                </Button>
              ) : (
                <Button size="xs" variant="ghost" onClick={clearFilters}>
                  清除筛选
                </Button>
              )}
            </div>
          ) : (
            <>
              <p className="text-[0.7rem] text-muted-foreground xl:hidden">左右滑动查看完整列</p>
              <div className="overflow-x-auto rounded-lg border border-border">
                <table className="w-full min-w-[620px] border-collapse text-[0.75rem]">
                  <thead>
                    <tr className="bg-muted/60 text-left text-[0.7rem] text-muted-foreground">
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">模型</th>
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">类型</th>
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">能力</th>
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">上下文</th>
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">状态</th>
                      <th className="px-2 py-1.5 font-medium whitespace-nowrap">测试</th>
                    </tr>
                  </thead>
                  <tbody>
                    {models.map((model) => {
                      const result = modelResults[model.id];
                      return (
                        <tr key={model.id} className="border-t border-border/60">
                          <td className="px-2 py-1.5">
                            <div className="font-medium">
                              {model.display_name || model.model_id}
                            </div>
                            <div className="font-mono text-[0.68rem] text-muted-foreground">
                              {model.model_id}
                            </div>
                          </td>
                          <td className="px-2 py-1.5">
                            <div className="flex flex-col items-start gap-1">
                              <span className="rounded-full bg-muted px-1.5 py-0.5 text-[0.65rem] whitespace-nowrap">
                                {TYPE_LABELS[model.model_type] ?? model.model_type}
                              </span>
                              {model.status && model.status !== "active" ? (
                                <span
                                  title={
                                    model.successor_model
                                      ? `建议迁移到 ${model.successor_model}`
                                      : undefined
                                  }
                                  className="inline-flex items-center gap-1 rounded-full bg-status-warning/10 px-1.5 py-0.5 text-[0.62rem] text-foreground whitespace-nowrap"
                                >
                                  <span
                                    aria-hidden
                                    className="size-1 rounded-full bg-status-warning"
                                  />
                                  {model.status === "retired" ? "已下线" : "将下线"}
                                </span>
                              ) : null}
                            </div>
                          </td>
                          <td className="px-2 py-1.5">
                            <div className="flex flex-wrap gap-0.5">
                              {CAPABILITY_LABELS.map(({ key, label }) => {
                                const value = model.capabilities[key];
                                const fact = model.capability_facts?.[key];
                                if (value === null) {
                                  return (
                                    <span
                                      key={key}
                                      title={capabilityHint(label, fact, value)}
                                      className="inline-flex items-center gap-0.5 rounded-full bg-status-warning/10 px-1 py-0.5 text-[0.63rem] whitespace-nowrap text-foreground"
                                    >
                                      <span
                                        aria-hidden
                                        className="size-1 rounded-full bg-status-warning"
                                      />
                                      {label}未知
                                    </span>
                                  );
                                }
                                return (
                                  <span
                                    key={key}
                                    title={capabilityHint(label, fact, value)}
                                    className={
                                      value
                                        ? "inline-flex items-center gap-0.5 rounded-full bg-status-success/10 px-1 py-0.5 text-[0.63rem] whitespace-nowrap text-foreground"
                                        : "rounded-full bg-muted px-1 py-0.5 text-[0.63rem] whitespace-nowrap text-muted-foreground"
                                    }
                                  >
                                    {value ? (
                                      <span
                                        aria-hidden
                                        className="size-1 rounded-full bg-status-success"
                                      />
                                    ) : null}
                                    {label}
                                  </span>
                                );
                              })}
                            </div>
                          </td>
                          <td className="px-2 py-1.5 font-mono text-[0.7rem]">
                            <div>
                              {model.context_window ? formatTokens(model.context_window) : "未知"}
                            </div>
                            {model.max_input_tokens ? (
                              <div className="text-[0.63rem] text-muted-foreground">
                                输入 {formatTokens(model.max_input_tokens)}
                              </div>
                            ) : null}
                          </td>
                          <td className="px-2 py-1.5">
                            <div className="flex items-center gap-2">
                              <Switch
                                checked={model.enabled}
                                disabled={busyIDs.size > 0}
                                label={model.enabled ? "停用模型" : "开放模型"}
                                onCheckedChange={() => toggleModel(model)}
                              />
                              <span
                                className={
                                  model.enabled
                                    ? "whitespace-nowrap text-[0.68rem] text-foreground"
                                    : "whitespace-nowrap text-[0.68rem] text-muted-foreground"
                                }
                              >
                                {model.enabled ? "已开放" : "已停用"}
                              </span>
                            </div>
                          </td>
                          <td className="px-2 py-1.5">
                            <TestStatusButton
                              testing={testingIDs.has(model.id)}
                              result={result}
                              disabled={model.model_type !== "chat"}
                              disabledTitle="该类型暂不支持对话测试"
                              onClick={() => runTest(model)}
                              title="测试模型"
                            />
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </>
          )}

          {totalPages > 1 && (
            <div className="flex items-center justify-between gap-2 text-[0.75rem] text-muted-foreground">
              <span>
                第 {query.page} / {totalPages} 页
              </span>
              <div className="flex items-center gap-2">
                <Button
                  size="xs"
                  variant="outline"
                  disabled={query.page <= 1}
                  onClick={() => setQuery((prev) => ({ ...prev, page: prev.page - 1 }))}
                >
                  上一页
                </Button>
                <Button
                  size="xs"
                  variant="outline"
                  disabled={query.page >= totalPages}
                  onClick={() => setQuery((prev) => ({ ...prev, page: prev.page + 1 }))}
                >
                  下一页
                </Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
