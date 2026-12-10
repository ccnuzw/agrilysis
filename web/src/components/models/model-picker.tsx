import { CheckCircle2Icon, RefreshCwIcon, TriangleAlertIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";

import {
  getPreference,
  listAvailableModels,
  savePreference,
  type AvailableModel,
  type ModelCategory,
  type ModelPreference,
  CATEGORY_LABELS,
} from "@/api/model-preference";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/utils/requests";

/** 加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 能力标签。 */
const CAPABILITIES: Array<{ key: keyof AvailableModel["capabilities"]; label: string }> = [
  { key: "vision", label: "视觉" },
  { key: "tools", label: "工具" },
  { key: "reasoning", label: "推理" },
  { key: "streaming", label: "流式" },
];

/** 可用分类；本期只开放文本。 */
const CATEGORIES: Array<{ value: ModelCategory; enabled: boolean; reason: string }> = [
  { value: "text", enabled: true, reason: "" },
  { value: "image", enabled: false, reason: "暂无该领域功能" },
  { value: "audio", enabled: false, reason: "暂无该领域功能" },
  { value: "video", enabled: false, reason: "暂无该领域功能" },
];

/**
 * 用户端模型选择器：按分类选择一次，保存为用户偏好。
 *
 * 只展示供应商启用且模型启用的模型；偏好失效时提示重选，不自动切换。
 */
export function ModelPicker() {
  const [category, setCategory] = useState<ModelCategory>("text");
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [models, setModels] = useState<AvailableModel[]>([]);
  const [preference, setPreference] = useState<ModelPreference | null>(null);
  const [savingKey, setSavingKey] = useState("");
  const [search, setSearch] = useState("");

  const load = useCallback(() => {
    setState("loading");
    Promise.all([listAvailableModels(category), getPreference(category)])
      .then(([items, pref]) => {
        setModels(items);
        setPreference(pref);
        setState("ok");
      })
      .catch((error: unknown) => {
        setMessage(error instanceof ApiError ? error.message : "加载可用模型失败");
        setState("error");
      });
  }, [category]);

  useEffect(() => {
    load();
  }, [load]);

  /** 保存选择。 */
  async function choose(model: AvailableModel) {
    const key = `${model.provider_id}:${model.model_id}`;
    setSavingKey(key);
    try {
      const saved = await savePreference(category, model.provider_id, model.model_id);
      setPreference(saved);
      toast.success(`已选择 ${model.display_name || model.model_id}`);
    } catch {
      /* 请求层已统一提示 */
    } finally {
      setSavingKey("");
    }
  }

  const keyword = search.trim().toLowerCase();
  const visibleModels = models.filter((model) => {
    if (!keyword) {
      return true;
    }
    return `${model.display_name} ${model.model_id} ${model.provider_name}`
      .toLowerCase()
      .includes(keyword);
  });

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap gap-1.5">
        {CATEGORIES.map((item) => (
          <Button
            key={item.value}
            size="xs"
            variant={category === item.value ? "secondary" : "ghost"}
            disabled={!item.enabled}
            title={item.reason || undefined}
            onClick={() => setCategory(item.value)}
          >
            {CATEGORY_LABELS[item.value]}
          </Button>
        ))}
      </div>

      {state === "ok" && models.length > 0 && (
        <Input
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder="搜索模型或供应商"
          aria-label="搜索模型或供应商"
        />
      )}

      {preference && preference.model_id && !preference.valid && (
        <div className="flex items-start gap-2 rounded-lg bg-status-warning/10 px-3 py-2 text-[0.75rem] text-status-warning">
          <TriangleAlertIcon className="mt-0.5 size-3.5 shrink-0" />
          <span>
            你之前选择的 {preference.model_name || preference.model_id} 已不可用（
            {preference.reason}），请重新选择。
          </span>
        </div>
      )}

      {state === "loading" && (
        <div className="flex flex-col gap-2" aria-busy="true">
          <Skeleton className="h-16 w-full" />
          <Skeleton className="h-16 w-full" />
        </div>
      )}

      {state === "error" && (
        <div className="flex flex-col gap-2" role="alert">
          <p className="text-[0.8rem] text-destructive">{message}</p>
          <Button size="sm" variant="outline" className="self-start" onClick={load}>
            <RefreshCwIcon />
            重新加载
          </Button>
        </div>
      )}

      {state === "ok" && models.length === 0 && (
        <div className="rounded-lg bg-muted/50 px-3 py-4 text-[0.78rem] text-muted-foreground">
          管理员尚未开放任何{CATEGORY_LABELS[category]}模型，暂时无法选择。
        </div>
      )}

      {state === "ok" && models.length > 0 && visibleModels.length === 0 && (
        <div className="rounded-lg bg-muted/50 px-3 py-4 text-[0.78rem] text-muted-foreground">
          没有匹配的模型，换个关键词再试。
        </div>
      )}

      {state === "ok" &&
        visibleModels.map((model) => {
          const key = `${model.provider_id}:${model.model_id}`;
          const selected =
            preference?.valid &&
            preference.provider_id === model.provider_id &&
            preference.model_id === model.model_id;
          return (
            <div
              key={key}
              className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-border p-3"
            >
              <div className="flex min-w-0 flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate text-[0.85rem] font-medium">
                    {model.display_name || model.model_id}
                  </span>
                  <span className="rounded-full bg-muted px-2 py-0.5 text-[0.65rem] text-muted-foreground whitespace-nowrap">
                    {model.provider_name}
                  </span>
                  {selected && (
                    <span className="inline-flex items-center gap-1 text-[0.68rem] text-status-success">
                      <CheckCircle2Icon className="size-3" />
                      当前选择
                    </span>
                  )}
                </div>
                <span className="truncate font-mono text-[0.7rem] text-muted-foreground">
                  {model.model_id}
                </span>
                <div className="flex flex-wrap gap-1">
                  {CAPABILITIES.map(({ key: capKey, label }) => {
                    const value = model.capabilities[capKey];
                    if (value !== true) {
                      return null;
                    }
                    return (
                      <span
                        key={capKey}
                        className="rounded-full bg-status-success/10 px-2 py-0.5 text-[0.65rem] text-status-success whitespace-nowrap"
                      >
                        {label}
                      </span>
                    );
                  })}
                  {model.context_window && (
                    <span className="rounded-full bg-muted px-2 py-0.5 text-[0.65rem] text-muted-foreground whitespace-nowrap">
                      上下文 {Math.round(model.context_window / 1000)}K
                    </span>
                  )}
                </div>
              </div>
              <Button
                size="xs"
                variant={selected ? "outline" : "default"}
                disabled={selected || savingKey === key}
                onClick={() => choose(model)}
              >
                {selected ? "已选择" : savingKey === key ? "保存中" : "选择"}
              </Button>
            </div>
          );
        })}
    </div>
  );
}
