import {
  CheckCircle2Icon,
  PencilIcon,
  PlusIcon,
  RefreshCwIcon,
  ShieldCheckIcon,
  Trash2Icon,
  XCircleIcon,
} from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";

import {
  createProvider,
  deleteProvider,
  listProviderModels,
  listProviders,
  testProvider,
  updateProvider,
  type LLMModel,
  type LLMProvider,
  type LLMProviderInput,
  type LLMTestResult,
} from "@/api/llm-providers";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 空表单。 */
const EMPTY_FORM: LLMProviderInput = {
  name: "",
  protocol: "openai",
  base_url: "",
  api_key: "",
  default_model: "",
  enabled: true,
};

/** 测试结果里的一行状态。 */
function CheckLine({ ok, label }: { ok: boolean; label: string }) {
  return (
    <span
      className={
        ok
          ? "inline-flex items-center gap-1 text-[0.72rem] text-status-success"
          : "inline-flex items-center gap-1 text-[0.72rem] text-muted-foreground"
      }
    >
      {ok ? <CheckCircle2Icon className="size-3" /> : <XCircleIcon className="size-3" />}
      {label}
    </span>
  );
}

/**
 * LLM 供应商管理页：增删改查、拉模型列表、测连通性/模型可用性/工具调用。
 *
 * API Key 只提交给后端加密保存，列表与编辑回显都只显示「已配置 / 未配置」。
 */
export function LLMProvidersPage() {
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [providers, setProviders] = useState<LLMProvider[]>([]);
  const [busyID, setBusyID] = useState<number | null>(null);
  const [testingID, setTestingID] = useState<number | null>(null);
  const [results, setResults] = useState<Record<number, LLMTestResult>>({});

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<LLMProvider | null>(null);
  const [form, setForm] = useState<LLMProviderInput>(EMPTY_FORM);
  const [submitting, setSubmitting] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<LLMProvider | null>(null);
  const [modelsTarget, setModelsTarget] = useState<LLMProvider | null>(null);
  const [models, setModels] = useState<LLMModel[]>([]);
  const [modelsState, setModelsState] = useState<LoadState>("loading");
  const [modelsError, setModelsError] = useState("");

  const load = useCallback(() => {
    setState("loading");
    listProviders()
      .then((items) => {
        setProviders(items);
        setState("ok");
      })
      .catch((error: unknown) => {
        setMessage(error instanceof ApiError ? error.message : "加载供应商失败");
        setState("error");
      });
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  /** 打开新增对话框。 */
  function openCreate() {
    setEditing(null);
    setForm(EMPTY_FORM);
    setFormOpen(true);
  }

  /** 打开编辑对话框。 */
  function openEdit(provider: LLMProvider) {
    setEditing(provider);
    setForm({
      name: provider.name,
      protocol: provider.protocol,
      base_url: provider.base_url,
      api_key: "",
      default_model: provider.default_model,
      enabled: provider.enabled,
    });
    setFormOpen(true);
  }

  /** 提交新增或修改。 */
  async function submitForm(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editing && form.api_key.trim() === "") {
      toast.error("新增供应商必须填写 API Key");
      return;
    }
    setSubmitting(true);
    try {
      if (editing) {
        await updateProvider(editing.id, form);
        toast.success("供应商已更新");
      } else {
        await createProvider(form);
        toast.success("供应商已添加");
      }
      setFormOpen(false);
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "保存失败");
    } finally {
      setSubmitting(false);
    }
  }

  /** 测试供应商。 */
  async function runTest(provider: LLMProvider) {
    setTestingID(provider.id);
    try {
      const result = await testProvider(provider.id);
      setResults((prev) => ({ ...prev, [provider.id]: result }));
      if (result.tool_ok) {
        toast.success("模型可用，工具调用正常");
      } else if (result.chat_ok) {
        toast.warning(result.message);
      } else {
        toast.error(result.message || "测试失败");
      }
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "测试失败");
    } finally {
      setTestingID(null);
    }
  }

  /** 打开模型列表。 */
  async function openModels(provider: LLMProvider) {
    setModelsTarget(provider);
    setModels([]);
    setModelsState("loading");
    setModelsError("");
    try {
      const items = await listProviderModels(provider.id);
      setModels(items);
      setModelsState("ok");
    } catch (error) {
      setModelsError(error instanceof ApiError ? error.message : "拉取模型失败");
      setModelsState("error");
    }
  }

  /** 删除供应商。 */
  async function confirmDelete() {
    if (!deleteTarget) {
      return;
    }
    setBusyID(deleteTarget.id);
    try {
      await deleteProvider(deleteTarget.id);
      toast.success("供应商已删除");
      setDeleteTarget(null);
      load();
    } catch (error) {
      toast.error(error instanceof ApiError ? error.message : "删除失败");
    } finally {
      setBusyID(null);
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-4">
      <Card>
        <CardHeader className="grid-cols-[1fr_auto]">
          <div className="flex flex-col gap-1">
            <CardTitle className="text-[0.95rem]">LLM 供应商</CardTitle>
            <CardDescription className="text-[0.78rem]">
              支持 OpenAI 兼容与 Anthropic Messages 协议；API Key 加密后落库，不会回显。
            </CardDescription>
          </div>
          <Button size="sm" onClick={openCreate}>
            <PlusIcon />
            添加供应商
          </Button>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {state === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true">
              <Skeleton className="h-20 w-full" />
              <Skeleton className="h-20 w-full" />
            </div>
          )}

          {state === "error" && (
            <div className="flex flex-col gap-2" role="alert">
              <p className="text-[0.8rem] text-destructive">{message}</p>
              <Button size="sm" variant="outline" onClick={load} className="self-start">
                重新加载
              </Button>
            </div>
          )}

          {state === "ok" && providers.length === 0 && (
            <div className="flex flex-col items-start gap-2 py-6">
              <p className="text-[0.85rem]">还没有供应商配置。</p>
              <p className="text-[0.78rem] text-muted-foreground">
                添加一个 OpenAI 兼容或 Anthropic 配置后，才能拉模型列表并测试工具调用。
              </p>
              <Button size="sm" variant="outline" onClick={openCreate}>
                添加第一个供应商
              </Button>
            </div>
          )}

          {state === "ok" &&
            providers.map((provider) => {
              const result = results[provider.id];
              return (
                <div
                  key={provider.id}
                  className="flex min-w-0 flex-col gap-3 rounded-xl border border-border p-3"
                >
                  <div className="flex min-w-0 flex-wrap items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-col gap-1">
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        <span className="truncate text-[0.85rem] font-medium">{provider.name}</span>
                        <span className="rounded-full bg-muted px-2 py-0.5 text-[0.68rem] text-muted-foreground">
                          {provider.protocol === "anthropic" ? "Anthropic" : "OpenAI 兼容"}
                        </span>
                        <span
                          className={
                            provider.enabled
                              ? "text-[0.68rem] text-status-success"
                              : "text-[0.68rem] text-muted-foreground"
                          }
                        >
                          {provider.enabled ? "已启用" : "已停用"}
                        </span>
                      </div>
                      <span className="truncate font-mono text-[0.72rem] text-muted-foreground">
                        {provider.base_url}
                      </span>
                      <span className="flex flex-wrap items-center gap-2 text-[0.72rem] text-muted-foreground">
                        <span>默认模型：{provider.default_model || "未填写"}</span>
                        <span className="inline-flex items-center gap-1">
                          <ShieldCheckIcon className="size-3" />
                          {provider.has_api_key ? "Key 已配置" : "Key 缺失"}
                        </span>
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Button
                        size="xs"
                        variant="outline"
                        disabled={testingID === provider.id}
                        onClick={() => runTest(provider)}
                      >
                        <RefreshCwIcon
                          className={testingID === provider.id ? "animate-spin" : undefined}
                        />
                        {testingID === provider.id ? "测试中…" : "测试"}
                      </Button>
                      <Button size="xs" variant="outline" onClick={() => openModels(provider)}>
                        模型列表
                      </Button>
                      <Button size="xs" variant="ghost" onClick={() => openEdit(provider)}>
                        <PencilIcon />
                        编辑
                      </Button>
                      <Button
                        size="xs"
                        variant="destructive"
                        disabled={busyID === provider.id}
                        onClick={() => setDeleteTarget(provider)}
                      >
                        <Trash2Icon />
                        删除
                      </Button>
                    </div>
                  </div>

                  {result && (
                    <div className="flex flex-col gap-1.5 rounded-lg bg-muted/50 px-3 py-2">
                      <div className="flex flex-wrap items-center gap-3">
                        <CheckLine
                          ok={result.models_ok}
                          label={`模型列表（${result.model_count}）`}
                        />
                        <CheckLine ok={result.chat_ok} label="基础对话" />
                        <CheckLine ok={result.tool_ok} label="工具调用" />
                        <span className="text-[0.7rem] text-muted-foreground tabular-nums">
                          {result.latency_ms} ms · {result.model || "未选模型"}
                        </span>
                      </div>
                      <p className="text-[0.72rem] text-muted-foreground">{result.message}</p>
                    </div>
                  )}
                </div>
              );
            })}
        </CardContent>
      </Card>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{editing ? "编辑供应商" : "添加供应商"}</DialogTitle>
            <DialogDescription>
              OpenAI 兼容填到包含 /v1 的根地址；Anthropic 填到 /v1 或根地址，后端会自动补齐。
            </DialogDescription>
          </DialogHeader>
          <form className="flex flex-col gap-3" onSubmit={submitForm}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="provider-name" className="text-[0.78rem]">
                名称
              </Label>
              <Input
                id="provider-name"
                value={form.name}
                onChange={(event) => setForm({ ...form, name: event.target.value })}
                required
              />
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="provider-protocol" className="text-[0.78rem]">
                  协议
                </Label>
                <select
                  id="provider-protocol"
                  className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
                  value={form.protocol}
                  onChange={(event) =>
                    setForm({
                      ...form,
                      protocol: event.target.value as LLMProviderInput["protocol"],
                    })
                  }
                >
                  <option value="openai">OpenAI 兼容</option>
                  <option value="anthropic">Anthropic</option>
                </select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="provider-enabled" className="text-[0.78rem]">
                  状态
                </Label>
                <select
                  id="provider-enabled"
                  className="h-8 rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring dark:bg-input/30"
                  value={form.enabled ? "1" : "0"}
                  onChange={(event) => setForm({ ...form, enabled: event.target.value === "1" })}
                >
                  <option value="1">启用</option>
                  <option value="0">停用</option>
                </select>
              </div>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="provider-base-url" className="text-[0.78rem]">
                根地址
              </Label>
              <Input
                id="provider-base-url"
                type="url"
                placeholder="https://api.openai.com/v1"
                value={form.base_url}
                onChange={(event) => setForm({ ...form, base_url: event.target.value })}
                required
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="provider-key" className="text-[0.78rem]">
                API Key{editing ? "（留空不修改）" : ""}
              </Label>
              <Input
                id="provider-key"
                type="password"
                autoComplete="off"
                value={form.api_key}
                onChange={(event) => setForm({ ...form, api_key: event.target.value })}
                required={!editing}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="provider-model" className="text-[0.78rem]">
                默认模型（可空，测试时自动取列表第一个）
              </Label>
              <Input
                id="provider-model"
                value={form.default_model}
                onChange={(event) => setForm({ ...form, default_model: event.target.value })}
                placeholder="gpt-4o-mini / claude-3-5-sonnet-latest"
              />
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setFormOpen(false)}>
                取消
              </Button>
              <Button type="submit" disabled={submitting}>
                {submitting ? "保存中…" : "保存"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={modelsTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setModelsTarget(null);
          }
        }}
      >
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>模型列表</DialogTitle>
            <DialogDescription>{modelsTarget?.name} · 实时从供应商读取</DialogDescription>
          </DialogHeader>
          {modelsState === "loading" && (
            <div className="flex flex-col gap-2" aria-busy="true">
              <Skeleton className="h-6 w-full" />
              <Skeleton className="h-6 w-full" />
            </div>
          )}
          {modelsState === "error" && (
            <p className="text-[0.8rem] text-destructive" role="alert">
              {modelsError}
            </p>
          )}
          {modelsState === "ok" && models.length === 0 && (
            <p className="text-[0.8rem] text-muted-foreground">供应商没有返回模型。</p>
          )}
          {modelsState === "ok" && models.length > 0 && (
            <div className="max-h-72 overflow-y-auto">
              <ul className="flex flex-col gap-1">
                {models.map((model) => (
                  <li
                    key={model.id}
                    className="flex items-center justify-between gap-3 rounded-lg bg-muted/50 px-2.5 py-1.5"
                  >
                    <span className="truncate font-mono text-[0.74rem]">{model.id}</span>
                    <span className="shrink-0 text-[0.7rem] text-muted-foreground">
                      {model.name}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setModelsTarget(null)}>
              关闭
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>删除供应商</DialogTitle>
            <DialogDescription>
              确认删除 {deleteTarget?.name}？已使用该配置的任务不会回滚。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>
              取消
            </Button>
            <Button
              variant="destructive"
              disabled={busyID === deleteTarget?.id}
              onClick={confirmDelete}
            >
              删除
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
