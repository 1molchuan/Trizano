// Status colors follow t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/Sidebar.logic.ts resolveThreadStatusPill.
// They are the app's one set of state colors: whatever shows a session or a
// task working, waiting or done takes them from STATUS. Which agent it is
// shows only in AgentIcon.

import { PromptKind, PromptState, type Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { useUnseenCompletion } from "~/lib/seen";
import { cn } from "~/lib/utils";
import { timelineKey, useAppStore } from "~/state/store";

export type SessionStatus = "waiting" | "approval" | "question" | "plan" | "parentHandling" | "working" | "failed" | "completed";

export const STATUS: Record<SessionStatus, { label: string; text: string; dot: string; pulse?: boolean }> = {
  waiting: { label: "待处理", text: "text-amber-600 dark:text-amber-300/90", dot: "bg-amber-500 dark:bg-amber-300/90" },
  approval: { label: "待批准", text: "text-amber-600 dark:text-amber-300/90", dot: "bg-amber-500 dark:bg-amber-300/90" },
  question: { label: "待回答", text: "text-indigo-600 dark:text-indigo-300/90", dot: "bg-indigo-500 dark:bg-indigo-300/90" },
  plan: { label: "计划待确认", text: "text-violet-600 dark:text-violet-300/90", dot: "bg-violet-500 dark:bg-violet-300/90" },
  parentHandling: { label: "主代理审批中", text: "text-muted-foreground", dot: "bg-muted-foreground/70", pulse: true },
  working: { label: "工作中", text: "text-sky-600 dark:text-sky-300/80", dot: "bg-sky-500 dark:bg-sky-300/80", pulse: true },
  failed: { label: "失败", text: "text-red-600 dark:text-red-300/90", dot: "bg-red-500 dark:bg-red-300/90" },
  completed: { label: "已完成", text: "text-emerald-600 dark:text-emerald-300/90", dot: "bg-emerald-500 dark:bg-emerald-300/90" },
};

/** What a session needs from the person, if anything: an answer, patience, a look at a failure or at finished work. */
export function useSessionStatus(nodeId: string, session: Session): SessionStatus | undefined {
  const items = useAppStore((s) => s.timelines[timelineKey(nodeId, session.name)]?.items);
  const parentRunning = useAppStore((s) => {
    const parent = session.parent;
    if (!parent?.session) return false;
    const parentNodeId = parent.nodeId || nodeId;
    return s.nodes[parentNodeId]?.sessions[parent.session]?.state === SessionState.RUNNING;
  });
  const unseen = useUnseenCompletion(nodeId, session);
  if (session.attention) return parentRunning ? "parentHandling" : waitingOn(items);
  if (session.state === SessionState.RUNNING) return "working";
  if (session.state === SessionState.FAILED) return "failed";
  return unseen ? "completed" : undefined;
}

/** The kind of the prompt a session waits on, once its timeline is loaded and tells. */
function waitingOn(items: Item[] | undefined): SessionStatus {
  const prompt = items?.findLast((it) => it.body.case === "prompt" && it.body.value.state === PromptState.PENDING)?.body;
  if (prompt?.case !== "prompt") return "waiting";
  const kind = prompt.value.kind;
  return kind === PromptKind.PLAN ? "plan" : kind === PromptKind.QUESTION ? "question" : "approval";
}

export function StatusPill({ status, className }: { status: SessionStatus; className?: string }) {
  const { label, text } = STATUS[status];
  return (
    <span className={cn("inline-flex shrink-0 items-center gap-1 text-xs", text, className)}>
      <StatusDot status={status} />
      {label}
    </span>
  );
}

/** The status's dot alone, for places that show the label elsewhere or not at all. */
export function StatusDot({ status, className }: { status: SessionStatus; className?: string }) {
  const { dot, pulse } = STATUS[status];
  return <span className={cn("size-1.5 shrink-0 rounded-full", dot, pulse && "status-pulse", className)} />;
}
