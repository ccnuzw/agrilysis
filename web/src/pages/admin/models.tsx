import {
  GripVerticalIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
  TriangleAlertIcon,
} from "lucide-react";
import { Reorder, useDragControls } from "motion/react";
import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";

import {
  createProvider,
  deleteProvider,
  listProviders,
  reorderModelProviders,
  setProviderEnabled,
  syncProvider,
  testProvider,
  updateProvider,
  type ModelProvider,
  type ModelProviderInput,
  type ModelTestResult,
} from "@/api/model-providers";
import { ModelProviderDetailPane } from "@/pages/admin/model-provider-detail";
import { TestStatusButton, notifyTestResult } from "@/components/models/test-status-button";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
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
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import { ApiError } from "@/utils/requests";

/** 页面加载状态。 */
type LoadState = "loading" | "ok" | "error";

/** 空表单。 */
const EMPTY_FORM: ModelProviderInput = {
  name: "",
  protocol: "openai",
  base_url: "",
  api_key: "",
  enabled: true,
};

/**
 * 模型供应商管理页：供应商增删改查、同步模型、测试连通性。
 *
 * API Key 只提交给后端加密保存；列表只提示缺失，详情回显脱敏后的前 4 位与后 4 位，完整明文不出后端。
 */
export function ModelProvidersPage() {
  const [state, setState] = useState<LoadState>("loading");
  const [message, setMessage] = useState("");
  const [providers, setProviders] = useState<ModelProvider[]>([]);
  const [selectedProviderID, setSelectedProviderID] = useState<number | null>(null);
  const [detailReloadToken, setDetailReloadToken] = useState(0);
  const [busyIDs, setBusyIDs] = useState<Set<number>>(() => new Set());
  const [testingIDs, setTestingIDs] = useState<Set<number>>(() => new Set());
  const [results, setResults] = useState<Record<number, ModelTestResult>>({});

  const detailRef = useRef<HTMLElement | null>(null);
  const loadSeq = useRef(0);
  const reorderSeq = useRef(0);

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

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<ModelProvider | null>(null);
  const [form, setForm] = useState<ModelProviderInput>(EMPTY_FORM);
  const [submitting, setSubmitting] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<ModelProvider | null>(null);

  const load = useCallback(() => {
    // 已有数据时静默刷新，避免每次启停/同步都闪一次整页骨架。
    const seq = ++loadSeq.current;
    setState((prev) => (prev === "ok" ? "ok" : "loading"));
    listProviders()
      .then((items) => {
        if (seq !== loadSeq.current) {
          return;
        }
        setProviders(items);
        setState("ok");
      })
      .catch((error: unknown) => {
        if (seq !== loadSeq.current) {
          return;
        }
        setMessage(error instanceof ApiError ? error.message : "加载供应商失败");
        setState("error");
      });
  }, []);

  /** 详情面板更新供应商后，同步刷新左侧列表里的计数与状态。 */
  const handleProviderChange = useCallback((updated: ModelProvider) => {
    setProviders((prev) => prev.map((item) => (item.id === updated.id ? updated : item)));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    if (selectedProviderID === null && providers.length > 0) {
      setSelectedProviderID(providers[0]?.id ?? null);
    }
  }, [providers, selectedProviderID]);

  /** 选中供应商；窄屏下滚动到右侧详情，避免用户还要手动下滑。 */
  function selectProvider(id: number) {
    setSelectedProviderID(id);
    if (window.matchMedia("(max-width: 1279px)").matches) {
      requestAnimationFrame(() => {
        detailRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      });
    }
  }

  /** 拖拽结束后的新顺序：先乐观更新界面，再提交服务端。 */
  function handleReorder(next: ModelProvider[]) {
    setProviders(next);
    const seq = ++reorderSeq.current;
    reorderModelProviders(next.map((item) => item.id)).catch(() => {
      // 请求层已经弹过错误提示；这里只在仍是最新一次排序时拉回服务端顺序，
      // 避免旧请求的失败把刚拖好的顺序又改回去。
      if (seq === reorderSeq.current) {
        load();
      }
    });
  }

  /** 打开新增对话框。 */
  function openCreate() {
    setEditing(null);
    setForm(EMPTY_FORM);
    setFormOpen(true);
  }

  /** 打开编辑对话框。 */
  function openEdit(provider: ModelProvider) {
    setEditing(provider);
    setForm({
      name: provider.name,
      protocol: provider.protocol,
      base_url: provider.base_url,
      api_key: "",
      enabled: provider.enabled,
    });
    setFormOpen(true);
  }

  /** 提交新增或修改；保存后自动同步一次。 */
  async function submitForm(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editing && form.api_key.trim() === "") {
      toast.error("新增供应商必须填写 API Key");
      return;
    }
    setSubmitting(true);
    try {
      const saved = editing ? await updateProvider(editing.id, form) : await createProvider(form);
      toast.success(editing ? "供应商已更新" : "供应商已添加");
      selectProvider(saved.id);
      setFormOpen(false);
      try {
        const result = await syncProvider(saved.id);
        toast.success("同步完成", {
          description: `新增 ${result.added}，更新 ${result.updated}，删除 ${result.deleted}${
            result.added > 0 ? "；新模型默认停用" : ""
          }`,
        });
      } catch {
        /* 请求层已统一提示 */
      }
      setDetailReloadToken((value) => value + 1);
      load();
    } catch {
      /* 请求层已统一提示 */
    } finally {
      setSubmitting(false);
    }
  }

  /** 切换供应商启用状态。 */
  async function runToggleProvider(provider: ModelProvider) {
    markBusy(provider.id, true);
    try {
      const updated = await setProviderEnabled(provider.id, !provider.enabled);
      toast.success(updated.enabled ? "供应商已启用" : "供应商已停用");
      setDetailReloadToken((value) => value + 1);
      load();
    } catch {
      /* 请求层已统一提示 */
    } finally {
      markBusy(provider.id, false);
    }
  }

  /** 测试供应商。 */
  async function runTest(provider: ModelProvider) {
    markTesting(provider.id, true);
    try {
      const result = await testProvider(provider.id);
      setResults((prev) => ({ ...prev, [provider.id]: result }));
      notifyTestResult(result);
    } catch {
      /* 请求层已统一提示 */
    } finally {
      markTesting(provider.id, false);
    }
  }

  /** 删除供应商。 */
  async function confirmDelete() {
    if (!deleteTarget) {
      return;
    }
    markBusy(deleteTarget.id, true);
    try {
      await deleteProvider(deleteTarget.id);
      if (selectedProviderID === deleteTarget.id) {
        setSelectedProviderID(null);
      }
      toast.success("供应商已删除");
      setDeleteTarget(null);
      load();
    } catch {
      /* 请求层已统一提示 */
    } finally {
      markBusy(deleteTarget.id, false);
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-4">
      <div className="grid gap-4 xl:grid-cols-[300px_minmax(0,1fr)] 2xl:grid-cols-[340px_minmax(0,1fr)]">
        <aside className="min-w-0 xl:sticky xl:top-20">
          <Card size="sm">
            <CardHeader className="grid-cols-[1fr_auto] items-center">
              <CardTitle className="text-[0.95rem]">模型供应商</CardTitle>
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label="添加供应商"
                title="添加供应商"
                onClick={openCreate}
              >
                <PlusIcon />
              </Button>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              {state === "loading" && (
                <div className="flex flex-col gap-2" aria-busy="true">
                  <Skeleton className="h-24 w-full" />
                  <Skeleton className="h-24 w-full" />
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
                    添加一个 OpenAI 兼容或 Anthropic 配置后，才能同步模型并开放给用户。
                  </p>
                  <Button size="sm" variant="outline" onClick={openCreate}>
                    添加第一个供应商
                  </Button>
                </div>
              )}

              {state === "ok" && (
                <Reorder.Group
                  as="div"
                  axis="y"
                  values={providers}
                  onReorder={handleReorder}
                  className="flex flex-col gap-3"
                >
                  {providers.map((provider) => (
                    <ProviderRow
                      key={provider.id}
                      provider={provider}
                      selected={selectedProviderID === provider.id}
                      busy={busyIDs.has(provider.id)}
                      testing={testingIDs.has(provider.id)}
                      result={results[provider.id]}
                      onSelect={() => selectProvider(provider.id)}
                      onToggle={() => runToggleProvider(provider)}
                      onTest={() => runTest(provider)}
                      onEdit={() => openEdit(provider)}
                      onDelete={() => setDeleteTarget(provider)}
                    />
                  ))}
                </Reorder.Group>
              )}
            </CardContent>
          </Card>
        </aside>

        <section ref={detailRef} className="min-w-0">
          {selectedProviderID ? (
            <ModelProviderDetailPane
              providerID={selectedProviderID}
              embedded
              reloadToken={detailReloadToken}
              onProviderChange={handleProviderChange}
            />
          ) : (
            <Card>
              <CardContent className="flex min-h-[320px] flex-col items-center justify-center gap-2 text-center">
                <p className="text-[0.9rem] font-medium">选择一个供应商</p>
                <p className="text-[0.78rem] text-muted-foreground">
                  左侧选择供应商查看详情；或添加第一个供应商。
                </p>
                <Button size="sm" variant="outline" onClick={openCreate}>
                  添加供应商
                </Button>
              </CardContent>
            </Card>
          )}
        </section>
      </div>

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
                      protocol: event.target.value as ModelProviderInput["protocol"],
                    })
                  }
                >
                  <option value="openai">OpenAI 兼容</option>
                  <option value="anthropic">Anthropic</option>
                </select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label className="text-[0.78rem]">状态</Label>
                <div className="flex h-8 items-center gap-2">
                  <Switch
                    checked={form.enabled}
                    label={form.enabled ? "停用供应商" : "启用供应商"}
                    onCheckedChange={(checked) => setForm({ ...form, enabled: checked })}
                  />
                  <span className="text-[0.78rem] text-muted-foreground">
                    {form.enabled ? "启用" : "停用"}
                  </span>
                </div>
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

      <Dialog open={deleteTarget !== null} onOpenChange={(open) => !open && setDeleteTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>删除供应商</DialogTitle>
            <DialogDescription>
              确认删除 {deleteTarget?.name}？其下模型会一并删除，用户偏好会失效并提示重新选择。
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>
              取消
            </Button>
            <Button
              variant="destructive"
              disabled={deleteTarget !== null && busyIDs.has(deleteTarget.id)}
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

/**
 * 左侧供应商卡片。
 *
 * 拖拽只从左侧手柄开始：整卡点击是选中，开关与操作按钮各自响应，互不抢指针。
 * Reorder.Item 自带 Tab 焦点，空格抓起后可用上下方向键调整，键盘用户也能排序。
 */
function ProviderRow({
  provider,
  selected,
  busy,
  testing,
  result,
  onSelect,
  onToggle,
  onTest,
  onEdit,
  onDelete,
}: {
  /** 供应商配置。 */
  provider: ModelProvider;
  /** 是否是当前选中项。 */
  selected: boolean;
  /** 是否有进行中的操作。 */
  busy: boolean;
  /** 是否正在测试。 */
  testing: boolean;
  /** 最近一次测试结果。 */
  result?: ModelTestResult;
  /** 选中该供应商。 */
  onSelect: () => void;
  /** 切换启用状态。 */
  onToggle: () => void;
  /** 测试供应商。 */
  onTest: () => void;
  /** 打开编辑对话框。 */
  onEdit: () => void;
  /** 打开删除确认。 */
  onDelete: () => void;
}) {
  const dragControls = useDragControls();
  const protocolLabel = provider.protocol === "anthropic" ? "Anthropic" : "OpenAI 兼容";

  return (
    <Reorder.Item
      as="div"
      value={provider}
      dragListener={false}
      dragControls={dragControls}
      className={cn(
        "flex min-w-0 cursor-pointer flex-col gap-1 rounded-lg border bg-card px-2.5 py-2 transition-colors",
        selected ? "border-primary/40 bg-accent/50" : "border-border hover:bg-accent/30",
      )}
      onClick={onSelect}
    >
      <div className="flex min-w-0 items-center gap-1.5">
        <button
          type="button"
          className="shrink-0 cursor-grab touch-none rounded-sm p-0.5 text-muted-foreground hover:text-foreground active:cursor-grabbing"
          aria-label={`拖动排序：${provider.name}`}
          title="拖动排序；聚焦后按空格抓起，再用上下方向键调整"
          onPointerDown={(event) => {
            event.stopPropagation();
            dragControls.start(event);
          }}
          onClick={(event) => event.stopPropagation()}
        >
          <GripVerticalIcon className="size-3.5" />
        </button>
        <button
          type="button"
          className="min-w-0 flex-1 truncate text-left text-[0.85rem] font-medium"
          title={provider.name}
          onClick={(event) => {
            event.stopPropagation();
            onSelect();
          }}
        >
          {provider.name}
        </button>
        <Switch
          checked={provider.enabled}
          disabled={busy}
          label={provider.enabled ? "停用供应商" : "启用供应商"}
          onCheckedChange={onToggle}
        />
      </div>
      <div className="flex min-w-0 items-center gap-1.5">
        <span
          className="min-w-0 flex-1 truncate text-[0.68rem] text-muted-foreground"
          title={`${protocolLabel} · ${provider.enabled_model_count}/${provider.model_count} 已开放`}
        >
          {protocolLabel}
          <span className="mx-1">·</span>
          <span className="font-medium text-foreground tabular-nums">
            {provider.enabled_model_count}/{provider.model_count}
          </span>{" "}
          已开放
        </span>
        {!provider.has_api_key && (
          <span
            className="inline-flex shrink-0 text-destructive"
            role="img"
            title="API Key 缺失"
            aria-label="API Key 缺失"
          >
            <TriangleAlertIcon className="size-3" />
          </span>
        )}
        <div className="flex shrink-0 items-center" onClick={(event) => event.stopPropagation()}>
          <TestStatusButton testing={testing} result={result} onClick={onTest} title="测试供应商" />
          <Button
            size="icon-xs"
            variant="ghost"
            aria-label="编辑供应商"
            title="编辑供应商"
            onClick={onEdit}
          >
            <PencilIcon />
          </Button>
          <Button
            size="icon-xs"
            variant="ghost"
            aria-label="删除供应商"
            title="删除供应商"
            disabled={busy}
            onClick={onDelete}
          >
            <Trash2Icon />
          </Button>
        </div>
      </div>
    </Reorder.Item>
  );
}
