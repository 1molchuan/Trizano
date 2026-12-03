// Borderless two-line timeline row for a subagent (native Task/Agent or
// delegated child session), after Cursor's subagent list: clicking opens the
// subagent overlay; hovering a running stoppable row reveals "停止".

import { useEffect, useState } from "react";

import type { Item, ToolCall } from "@molchuan/proto/node/v1/item";

import { markInterrupted } from "~/lib/notifications";
import type { SubagentRef } from "~/lib/subagents";
import {
  activeTurnSteps,
  deriveSubagentStatus,
  resolveDelegatedSubagentState,
  resolveNativeSubagentState,
  type SubagentState,
} from "~/lib/subagentStatus";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { timelineKey, useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { openTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { useTimelineCtx } from "./context";

const EMPTY_ITEMS: Item[] = [];
const GENERIC_TOOL_NAMES = new Set(["Task", "Agent", "invoke_subagent", "subagent", "dispatch_agent", "spawnAgent"]);

/** Animated 2x3 dot-matrix spinner matching Cursor's running subagent indicator. */
export function SubagentDotSpinner({ className, label = "子代理运行中" }: { className?: string; label?: string }) {
  return (
    <svg
      viewBox="0 0 12 12"
      role="status"
      aria-label={label}
      className={cn("size-3.5 shrink-0", className)}
      fill="currentColor"
    >
      <circle cx="4" cy="2.5" r="1.05" className="animate-pulse" style={{ animationDelay: "0ms" }} />
      <circle cx="8" cy="2.5" r="1.05" className="animate-pulse" style={{ animationDelay: "200ms" }} />
      <circle cx="8" cy="6" r="1.05" className="animate-pulse" style={{ animationDelay: "400ms" }} />
      <circle cx="8" cy="9.5" r="1.05" className="animate-pulse" style={{ animationDelay: "600ms" }} />
      <circle cx="4" cy="9.5" r="1.05" className="animate-pulse" style={{ animationDelay: "800ms" }} />
      <circle cx="4" cy="6" r="1.05" className="animate-pulse" style={{ animationDelay: "1000ms" }} />
    </svg>
  );
}

export function SubagentCard({ item, call }: { item: Item; call?: ToolCall; forceOpen?: boolean }) {
  const { nodeId, childrenByParent, tasksByToolItem, onOpenSubagent } = useTimelineCtx();
  const [stopping, setStopping] = useState(false);

  const toolCall = call ?? (item.body.case === "tool" ? item.body.value : undefined);
  const sub = toolCall?.detail.case === "subagent" ? toolCall.detail.value : undefined;
  const isDelegated = Boolean(sub?.session);
  const childNodeId = sub?.nodeId || nodeId;
  const childSessionName = sub?.session || "";

  const live = useAppStore((s) => s.stream === "live");
  const childNode = useNode(isDelegated ? childNodeId : "");
  const childSession = useSession(childNodeId, isDelegated ? childSessionName : "");
  const delegatedRunning = isDelegated && resolveDelegatedSubagentState(childSession) === "running";
  const childTimeline = useTimeline(childNodeId, delegatedRunning ? childSessionName : "");

  useEffect(() => {
    if (delegatedRunning && live && childSession) {
      void attempt("无法加载子代理时间线", () => openTimeline(childNodeId, childSessionName));
    }
  }, [delegatedRunning, live, childNodeId, childSessionName, childSession !== undefined]);

  if (!toolCall) return null;

  const task = isDelegated ? undefined : tasksByToolItem.get(item.id);
  const state = isDelegated ? resolveDelegatedSubagentState(childSession) : resolveNativeSubagentState(toolCall, task);
  const running = state === "running";

  const role = isDelegated
    ? childNode?.agents.find((a) => a.id === childSession?.agent)?.title || childSession?.agent || sub?.subagentType || ""
    : sub?.subagentType || (toolCall.name && !GENERIC_TOOL_NAMES.has(toolCall.name) ? toolCall.name : "");
  const title = isDelegated
    ? childSession?.title || toolCall.title || role || "子代理"
    : toolCall.title || task?.title || role || "子代理";

  const steps = isDelegated ? activeTurnSteps(childTimeline?.items) : (childrenByParent.get(item.id) ?? EMPTY_ITEMS);
  const status = deriveSubagentStatus({
    state,
    steps,
    attention: isDelegated ? childSession?.attention : false,
    progress: isDelegated ? undefined : task?.summary || sub?.progress,
  });

  const canStop = isDelegated ? running && childSession !== undefined : running && Boolean(task?.stoppable);
  const ref: SubagentRef = isDelegated
    ? { kind: "session", nodeId: childNodeId, session: childSessionName }
    : { kind: "native", toolItem: item.id };

  const stop = async () => {
    if (stopping || !canStop) return;
    setStopping(true);
    if (isDelegated) {
      markInterrupted(timelineKey(childNodeId, childSessionName));
      await attempt("无法停止子代理", () => nodeApi(childNodeId).sessions.interrupt({ session: childSessionName }));
    } else if (task) {
      await attempt("无法停止子代理", () => nodeApi(nodeId).sessions.stopTask({ name: task.name }));
    }
    setStopping(false);
  };

  return (
    <div className="group/subagent-row relative flex items-start gap-2 rounded-md px-1 py-1 transition-colors hover:bg-accent/40">
      <button
        type="button"
        onClick={() => onOpenSubagent?.(ref)}
        className="flex min-w-0 flex-1 cursor-pointer flex-col gap-0.5 rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
      >
        <div className="flex min-w-0 items-center gap-2 text-sm leading-snug">
          <span className="flex size-4 shrink-0 items-center justify-center">
            <RowStateMark state={state} />
          </span>
          <span className="truncate font-medium text-foreground">{title}</span>
          {role && <span className="shrink-0 truncate text-muted-foreground">{role}</span>}
        </div>
        <div className="ps-6 truncate text-muted-foreground text-xs leading-snug">{status.text}</div>
      </button>

      {canStop && (
        <button
          type="button"
          disabled={stopping}
          onClick={() => void stop()}
          className="mt-0.5 shrink-0 cursor-pointer rounded-full border border-border/80 bg-accent/80 px-2.5 py-0.5 text-foreground text-xs opacity-0 transition-opacity hover:bg-accent focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50 group-hover/subagent-row:opacity-100 group-focus-within/subagent-row:opacity-100 pointer-coarse:opacity-100"
        >
          停止
        </button>
      )}
    </div>
  );
}

function RowStateMark({ state }: { state: SubagentState }) {
  switch (state) {
    case "running":
      return <SubagentDotSpinner className="size-3.5 text-muted-foreground" />;
    case "failed":
      return <span aria-label="失败" className="size-1.5 rounded-full bg-destructive-foreground" />;
    case "stopped":
      return <span aria-label="已停止" className="size-1.5 rounded-full bg-muted-foreground/45" />;
    case "completed":
      return <span aria-label="已完成" className="size-1.5 rounded-full bg-muted-foreground/60" />;
  }
}
