import { CrownIcon, PlusIcon, Trash2Icon, UsersIcon } from "lucide-react";

import type { Agent } from "@molchuan/proto/node/v1/agent";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import {
  DISCUSSION_PRESETS,
  defaultDiscussionForPreset,
  presetMeta,
  type DiscussionPresetMeta,
  type DraftDiscussion,
  type DraftParticipant,
} from "~/lib/discussion";
import { cn } from "~/lib/utils";

/**
 * Compact Claude-warm configuration surface for launching a multi-agent
 * discussion room from the New Session page.
 */
export function DiscussionSetup({
  agents,
  value,
  onChange,
}: {
  agents: Agent[];
  value: DraftDiscussion;
  onChange: (next: DraftDiscussion) => void;
}) {
  const enabledAgents = agents.filter((a) => a.unavailableReason === "");
  const preset = presetMeta(value.preset);

  const switchPreset = (presetId: DiscussionPresetMeta["id"]) => {
    const fresh = defaultDiscussionForPreset(presetId, agents);
    onChange({ ...fresh, title: value.title });
  };

  const updateParticipant = (idx: number, patch: Partial<DraftParticipant>) => {
    const next = value.participants.map((p, i) => (i === idx ? { ...p, ...patch } : p));
    onChange({ ...value, participants: next });
  };

  const addParticipant = () => {
    const nextIdx = value.participants.length;
    const picked = enabledAgents[nextIdx % Math.max(enabledAgents.length, 1)];
    const defaultRole = preset.roles[preset.roles.length - 1]?.id ?? "member";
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
    if (value.participants.length <= 2) return;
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
          <span className="rounded-full bg-clay/10 px-2 py-0.5 text-[11px] text-clay">全员只读</span>
        </div>
        <div className="flex items-center gap-1.5">
          {DISCUSSION_PRESETS.map((p) => {
            const active = p.id === value.preset;
            return (
              <button
                key={p.id}
                type="button"
                onClick={() => switchPreset(p.id)}
                className={cn(
                  "cursor-pointer rounded-full border px-2.5 py-0.5 text-xs transition-colors",
                  active
                    ? "border-clay/50 bg-clay/12 font-medium text-clay"
                    : "border-border/80 bg-background/60 text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                {p.title}
              </button>
            );
          })}
        </div>
      </div>

      <p className="mb-3 text-muted-foreground text-xs">{preset.description}</p>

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
            max={8}
            value={value.maxRounds}
            onChange={(e) => {
              const n = Math.max(1, Math.min(8, Number(e.target.value) || 1));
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
                  isChair ? "bg-clay/15 text-clay" : "text-muted-foreground/45 hover:bg-accent hover:text-foreground",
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
                {preset.roles.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.label}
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

              {value.participants.length > 2 && (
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

      <div className="mt-2.5 flex items-center justify-between gap-2">
        <span className="text-[11px] text-muted-foreground">
          点选皇冠指定主席（默认第一位） · 当前 {value.participants.length} 位参与者
        </span>
        {value.participants.length < 6 && (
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
    </div>
  );
}
