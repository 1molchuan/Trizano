import { ConnectError } from "@connectrpc/connect";
import { AlertCircleIcon, CrownIcon, PlusIcon, SparklesIcon, Trash2Icon, UsersIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { DiscussionGraph } from "@molchuan/proto/node/v1/item";
import type { DiscussionMode, DiscussionModeInfo } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { DiscussionGraphCard } from "~/components/session/timeline/DiscussionGraphCard";
import { Button } from "~/components/ui/button";
import {
  defaultDiscussionForMode,
  maxParticipantsForMode,
  minParticipantsForMode,
  modeHasEditableRole,
  modeSourceLabel,
  pickDefaultRole,
  toDiscussionConfig,
  validateDiscussionParticipants,
  type DraftDiscussion,
  type DraftParticipant,
} from "~/lib/discussion";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";

const PREVIEW_DEBOUNCE_MS = 400;

/**
 * Compact Claude-warm configuration surface for launching a multi-agent
 * discussion room from the New Session page.
 */
export function DiscussionSetup({
  nodeId,
  workspace,
  agents,
  modes,
  loading,
  selectedMode,
  value,
  onSelectMode,
  onChange,
  onAuthorMode,
}: {
  nodeId: string | undefined;
  workspace: string | undefined;
  agents: Agent[];
  modes: DiscussionModeInfo[];
  loading: boolean;
  selectedMode: DiscussionMode | undefined;
  value: DraftDiscussion | null;
  onSelectMode: (mode: DiscussionMode) => void;
  onChange: (next: DraftDiscussion) => void;
  onAuthorMode: () => void;
}) {
  const enabledAgents = agents.filter((a) => a.unavailableReason === "");
  const editable = selectedMode ? modeHasEditableRole(selectedMode) : false;
  const minParticipants = selectedMode ? minParticipantsForMode(selectedMode) : 2;
  const maxParticipants = selectedMode ? maxParticipantsForMode(selectedMode) : null;
  const validationError =
    selectedMode && value ? validateDiscussionParticipants(selectedMode, value.participants) : null;

  const [preview, setPreview] = useState<{
    graph: DiscussionGraph | undefined;
    error: string | null;
    loading: boolean;
  }>({ graph: undefined, error: null, loading: false });

  const previewPayload = useMemo(
    () => (nodeId && workspace && value ? toDiscussionConfig(value) : null),
    [nodeId, workspace, value?.preset, value?.maxRounds, value?.chairId, value?.participants],
  );
  const previewKey = useMemo(
    () => (previewPayload ? JSON.stringify({ nodeId, workspace, discussion: previewPayload }) : ""),
    [nodeId, workspace, previewPayload],
  );

  // Clear stale preview when switching machine or workspace.
  useEffect(() => {
    setPreview({ graph: undefined, error: null, loading: false });
  }, [nodeId, workspace]);

  // Debounce PreviewDiscussion requests by 400ms while preserving the previous graph during loads.
  useEffect(() => {
    if (!previewKey || !nodeId || !workspace || !previewPayload) {
      setPreview({ graph: undefined, error: null, loading: false });
      return;
    }
    let cancelled = false;
    setPreview((prev) => ({ ...prev, loading: true }));
    const timer = setTimeout(() => {
      void nodeApi(nodeId)
        .sessions.previewDiscussion({ workspace, discussion: previewPayload })
        .then((res) => {
          if (cancelled) return;
          setPreview({ graph: res.graph!, error: null, loading: false });
        })
        .catch((err) => {
          if (cancelled) return;
          setPreview((prev) => ({ ...prev, error: ConnectError.from(err).rawMessage, loading: false }));
        });
    }, PREVIEW_DEBOUNCE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [previewKey]);

  const switchMode = (mode: DiscussionMode) => {
    onSelectMode(mode);
    const fresh = defaultDiscussionForMode(mode, agents);
    onChange({ ...fresh, title: value?.title ?? "" });
  };

  const updateParticipant = (idx: number, patch: Partial<DraftParticipant>) => {
    if (!value) return;
    const next = value.participants.map((p, i) => (i === idx ? { ...p, ...patch } : p));
    onChange({ ...value, participants: next });
  };

  const addParticipant = () => {
    if (!selectedMode || !value) return;
    const nextIdx = value.participants.length;
    const picked = enabledAgents[nextIdx % Math.max(enabledAgents.length, 1)];
    const roleCounts = new Map<string, number>();
    for (const p of value.participants) roleCounts.set(p.role, (roleCounts.get(p.role) ?? 0) + 1);
    const defaultRole = pickDefaultRole(selectedMode.roles, roleCounts);
    const id = `p${nextIdx + 1}`;
    const baseName = picked?.title ?? picked?.id ?? `参与者 ${nextIdx + 1}`;
    const existingCount = value.participants.filter((p) => p.agent === picked?.id).length;
    onChange({
      ...value,
      participants: [
        ...value.participants,
        {
          id,
          name: existingCount > 0 ? `${baseName} #${existingCount + 1}` : baseName,
          agent: picked?.id ?? "",
          model: picked?.defaultModel ?? "",
          role: defaultRole,
        },
      ],
    });
  };

  const removeParticipant = (idx: number) => {
    if (!value || value.participants.length <= minParticipants) return;
    const removed = value.participants[idx];
    const next = value.participants.filter((_, i) => i !== idx);
    const chairId = removed && value.chairId === removed.id ? (next[0]?.id ?? "") : value.chairId;
    onChange({ ...value, participants: next, chairId });
  };

  return (
    <div className="surface-card mb-3 rounded-card border border-clay/25 bg-card/85 p-3.5 shadow-xs">
      <div className="flex flex-wrap items-center justify-between gap-2 pb-2.5">
        <div className="flex items-center gap-2">
          <span className="inline-flex size-6 items-center justify-center rounded-lg bg-clay/12 text-clay">
            <UsersIcon className="size-3.5" />
          </span>
          <span className="font-medium text-foreground text-sm">多智能体讨论室</span>
          {selectedMode && (
            <span
              className={cn(
                "rounded-full px-2 py-0.5 text-[11px]",
                editable
                  ? "border border-amber-500/35 bg-amber-500/12 text-amber-700 dark:text-amber-300"
                  : "bg-clay/10 text-clay",
              )}
            >
              {editable ? "可写" : "全员只读"}
            </span>
          )}
        </div>
        <Button
          type="button"
          variant="outline"
          size="chip"
          onClick={onAuthorMode}
          className="gap-1 border-clay/30 text-clay hover:bg-clay/10"
        >
          <SparklesIcon className="size-3" />
          <span>让智能体帮我写模式</span>
        </Button>
      </div>

      {loading && modes.length === 0 ? (
        <p className="py-3 text-center text-muted-foreground text-xs">正在加载讨论模式…</p>
      ) : modes.length === 0 ? (
        <p className="py-3 text-center text-muted-foreground text-xs">未找到讨论模式</p>
      ) : (
        <div className="mb-3 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
          {modes.map((info, idx) => {
            const broken = info.error !== "";
            const mode = info.mode;
            const active = !broken && mode !== undefined && mode.id === selectedMode?.id;
            const canEdit = !broken && mode !== undefined && modeHasEditableRole(mode);
            const title = mode?.title || mode?.id || info.path || "清单解析失败";
            return (
              <button
                key={`${info.source}:${mode?.id ?? ""}:${idx}`}
                type="button"
                disabled={broken}
                onClick={() => {
                  if (!broken && mode) switchMode(mode);
                }}
                className={cn(
                  "flex flex-col items-start gap-1 rounded-lg border px-2.5 py-2 text-left transition-colors",
                  broken
                    ? "cursor-not-allowed border-border/60 bg-muted/40 opacity-60"
                    : active
                      ? "cursor-pointer border-clay/50 bg-clay/10"
                      : "cursor-pointer border-border/80 bg-background/60 hover:bg-accent",
                )}
              >
                <div className="flex w-full flex-wrap items-center gap-1.5">
                  <span
                    className={cn(
                      "font-medium text-xs",
                      broken ? "text-muted-foreground" : active ? "text-clay" : "text-foreground",
                    )}
                  >
                    {title}
                  </span>
                  <span className="rounded-full border border-border/80 bg-background/70 px-1.5 py-0.5 text-[10px] text-muted-foreground">
                    {modeSourceLabel(info.source)}
                  </span>
                  {canEdit && (
                    <span className="rounded-full border border-amber-500/35 bg-amber-500/12 px-1.5 py-0.5 text-[10px] text-amber-700 dark:text-amber-300">
                      可写
                    </span>
                  )}
                </div>
                {broken ? (
                  <p className="flex items-start gap-1 break-all text-[11px] text-destructive">
                    <AlertCircleIcon className="mt-0.5 size-3 shrink-0" />
                    <span>{info.error}</span>
                  </p>
                ) : (
                  mode?.description && (
                    <p className="line-clamp-2 text-[11px] text-muted-foreground">{mode.description}</p>
                  )
                )}
              </button>
            );
          })}
        </div>
      )}

      {selectedMode && value && (
        <>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <input
              type="text"
              value={value.title}
              onChange={(e) => onChange({ ...value, title: e.target.value })}
              placeholder="讨论标题（留空按首条议题自动命名）"
              className="min-w-44 flex-1 rounded-lg border border-border/80 bg-background/70 px-2.5 py-1 text-foreground text-xs outline-none placeholder:text-placeholder focus:border-clay/50"
            />
            <label className="inline-flex items-center gap-1.5 rounded-lg border border-border/80 bg-background/70 px-2.5 py-1 text-muted-foreground text-xs">
              <span>轮次上限</span>
              <input
                type="number"
                min={1}
                max={Math.max(16, selectedMode.defaults!.maxRounds)}
                value={value.maxRounds}
                onChange={(e) => {
                  const cap = Math.max(16, selectedMode.defaults!.maxRounds);
                  const n = Math.max(1, Math.min(cap, Number(e.target.value) || 1));
                  onChange({ ...value, maxRounds: n });
                }}
                className="w-10 bg-transparent text-center font-mono text-foreground outline-none"
              />
            </label>
          </div>

          <div className="space-y-1.5">
            {value.participants.map((p, idx) => {
              const ag = enabledAgents.find((a) => a.id === p.agent);
              const isChair = value.chairId === p.id;
              return (
                <div
                  key={p.id}
                  className="flex flex-wrap items-center gap-1.5 rounded-lg border border-border/70 bg-background/60 px-2 py-1.5 text-xs"
                >
                  <button
                    type="button"
                    title={isChair ? "当前主席（负责总结）" : "设为主席"}
                    onClick={() => onChange({ ...value, chairId: p.id })}
                    className={cn(
                      "inline-flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors",
                      isChair
                        ? "bg-clay/15 text-clay"
                        : "text-muted-foreground/45 hover:bg-accent hover:text-foreground",
                    )}
                  >
                    <CrownIcon className="size-3.5" />
                  </button>

                  <AgentIcon agent={p.agent} className="size-4 shrink-0" />

                  <select
                    aria-label={`参与者 ${idx + 1} 智能体`}
                    value={p.agent}
                    onChange={(e) => {
                      const nextAgent = enabledAgents.find((a) => a.id === e.target.value);
                      updateParticipant(idx, {
                        agent: e.target.value,
                        model: nextAgent?.defaultModel ?? "",
                        name: nextAgent?.title ?? e.target.value,
                      });
                    }}
                    className="rounded-md border border-border/70 bg-card px-2 py-1 text-foreground text-xs outline-none focus:border-clay/50"
                  >
                    {enabledAgents.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.title}
                      </option>
                    ))}
                  </select>

                  <select
                    aria-label={`参与者 ${idx + 1} 模型`}
                    value={p.model}
                    onChange={(e) => updateParticipant(idx, { model: e.target.value })}
                    className="max-w-40 truncate rounded-md border border-border/70 bg-card px-2 py-1 text-foreground text-xs outline-none focus:border-clay/50"
                  >
                    <option value="">默认模型</option>
                    {(ag?.models ?? []).map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.title || m.id}
                      </option>
                    ))}
                  </select>

                  <select
                    aria-label={`参与者 ${idx + 1} 角色`}
                    value={p.role}
                    onChange={(e) => updateParticipant(idx, { role: e.target.value })}
                    className="rounded-md border border-border/70 bg-card px-2 py-1 text-foreground text-xs outline-none focus:border-clay/50"
                  >
                    {selectedMode.roles.map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.canEdit ? `${r.label || r.id}（可写）` : r.label || r.id}
                      </option>
                    ))}
                  </select>

                  <input
                    type="text"
                    aria-label={`参与者 ${idx + 1} 名称`}
                    value={p.name}
                    onChange={(e) => updateParticipant(idx, { name: e.target.value })}
                    placeholder="显示名（用于 @）"
                    className="min-w-24 flex-1 rounded-md border border-border/70 bg-card px-2 py-1 text-foreground text-xs outline-none focus:border-clay/50"
                  />

                  {value.participants.length > minParticipants && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label="移除参与者"
                      onClick={() => removeParticipant(idx)}
                      className="size-6 shrink-0 text-muted-foreground hover:text-destructive"
                    >
                      <Trash2Icon className="size-3.5" />
                    </Button>
                  )}
                </div>
              );
            })}
          </div>

          {validationError && (
            <p className="mt-2 text-[11px] text-destructive">{validationError}</p>
          )}

          <div className="mt-2.5 flex items-center justify-between gap-2">
            <span className="text-[11px] text-muted-foreground">
              点选皇冠指定主席 · 当前 {value.participants.length} 位参与者
            </span>
            {(maxParticipants === null || value.participants.length < maxParticipants) && (
              <Button
                type="button"
                variant="outline"
                size="chip"
                onClick={addParticipant}
                disabled={enabledAgents.length === 0}
                className="gap-1 border-clay/30 text-clay hover:bg-clay/10"
              >
                <PlusIcon className="size-3" />
                <span>添加参与者</span>
              </Button>
            )}
          </div>

          <DiscussionGraphCard
            graph={preview.graph}
            title="流程预览"
            note="示意，实际以讨论为准"
            buttonLabel="查看流程图"
            dialogTitle="流程预览（示意）"
            error={preview.error}
            loading={preview.loading}
            className="mt-3 bg-background/60"
          />
        </>
      )}
    </div>
  );
}
