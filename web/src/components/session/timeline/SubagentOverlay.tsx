// Floating overlay over the conversation timeline showing a subagent's full
// timeline (Cursor §4.2): reuses <Timeline> directly for delegated child
// sessions and with synthesized items for native Task/Agent subagents.

import { create } from "@bufbuild/protobuf";
import { durationFromMs, timestampMs } from "@bufbuild/protobuf/wkt";
import { Maximize2Icon, XIcon } from "lucide-react";
import { useEffect, useMemo, type ReactNode } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import { ItemSchema, TurnOutcome, type Item, type ToolCall } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { markSeen } from "~/lib/seen";
import type { SubagentRef } from "~/lib/subagents";
import { resolveNativeSubagentState } from "~/lib/subagentStatus";
import { useOverlay } from "~/state/overlay";
import { sideFocused, type SplitSide } from "~/state/split";
import { useAppStore, useNode, useSession, useTasks, useTimeline } from "~/state/store";
import { loadTimeline, openTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { SubagentDotSpinner } from "./SubagentCard";
import { Timeline } from "./Timeline";

export function SubagentOverlay({
  subagent,
  parentNodeId,
  parentSession,
  parentAgent,
  parentItems,
  parentHandlers,
  scope,
  side,
  bottomInset,
  onOpenSubagent,
  onExpand,
  onClose,
}: {
  subagent: SubagentRef;
  parentNodeId: string;
  parentSession: Session;
  parentAgent: Agent | undefined;
  parentItems: Item[] | undefined;
  parentHandlers: ReturnType<typeof useSessionHandlers>;
  scope: string;
  side?: SplitSide;
  bottomInset: number;
  onOpenSubagent: (ref: SubagentRef) => void;
  onExpand: (nodeId: string, sessionName: string) => void;
  onClose: () => void;
}) {
  useOverlay("pane", true, onClose, () => sideFocused(side));

  return (
    <div className="absolute inset-0 z-[15]">
      <div aria-hidden className="absolute inset-0 bg-background/60 backdrop-blur-[1px]" onClick={onClose} />
      {/* Leave room at the top for the sticky user message and stop cleanly above the composer. */}
      <div
        className="chat-lane pointer-events-none absolute inset-x-0 top-14 flex flex-col"
        style={{ bottom: Math.max(bottomInset, 0) + 8 }}
      >
        <div className="chat-content pointer-events-auto flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card shadow-panel">
          {subagent.kind === "session" ? (
            <DelegatedOverlayContent
              key={`${subagent.nodeId}/${subagent.session}`}
              nodeId={subagent.nodeId}
              sessionName={subagent.session}
              scope={scope}
              onOpenSubagent={onOpenSubagent}
              onExpand={() => onExpand(subagent.nodeId, subagent.session)}
              onClose={onClose}
            />
          ) : (
            <NativeOverlayContent
              key={subagent.toolItem}
              toolItemId={subagent.toolItem}
              parentNodeId={parentNodeId}
              parentSession={parentSession}
              parentAgent={parentAgent}
              parentItems={parentItems}
              parentHandlers={parentHandlers}
              onOpenSubagent={onOpenSubagent}
              onClose={onClose}
            />
          )}
        </div>
      </div>
    </div>
  );
}

function OverlayFrame({
  title,
  running,
  onExpand,
  onClose,
  children,
}: {
  title: string;
  running: boolean;
  onExpand?: () => void;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <>
      <header className="flex h-10 shrink-0 items-center justify-between gap-2 border-divider/60 border-b px-3.5">
        <div className="flex min-w-0 items-center gap-2">
          {running && <SubagentDotSpinner className="size-3.5 text-muted-foreground" />}
          <span className="truncate font-medium text-foreground/85 text-xs">{title}</span>
        </div>
        <div className="flex shrink-0 items-center gap-0.5">
          {onExpand && (
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label="在会话页打开"
              title="在会话页打开"
              onClick={onExpand}
              className="text-muted-foreground hover:text-foreground"
            >
              <Maximize2Icon className="size-3.5" />
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label="关闭子代理详情"
            title="关闭 (Esc)"
            onClick={onClose}
            className="text-muted-foreground hover:text-foreground"
          >
            <XIcon className="size-3.5" />
          </Button>
        </div>
      </header>
      <div className="relative flex min-h-0 flex-1 flex-col bg-background [&_.chat-lane]:px-3 sm:[&_.chat-lane]:px-4">
        {children}
      </div>
    </>
  );
}

function DelegatedOverlayContent({
  nodeId,
  sessionName,
  scope,
  onOpenSubagent,
  onExpand,
  onClose,
}: {
  nodeId: string;
  sessionName: string;
  scope: string;
  onOpenSubagent: (ref: SubagentRef) => void;
  onExpand: () => void;
  onClose: () => void;
}) {
  const live = useAppStore((s) => s.stream === "live");
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const handlers = useSessionHandlers(nodeId, sessionName, scope);
  const agent = node?.agents.find((a) => a.id === session?.agent);

  useEffect(() => {
    if (live && node) void attempt("无法打开子代理会话", () => openTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

  const title = session?.title || session?.agent || "子代理";
  const running = session?.state === SessionState.RUNNING;

  return (
    <OverlayFrame title={title} running={running} onExpand={onExpand} onClose={onClose}>
      {!session ? (
        <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
          {live ? "找不到这个子代理会话" : <Spinner />}
        </div>
      ) : (
        <Timeline
          key={`${nodeId}/${sessionName}`}
          nodeId={nodeId}
          session={session}
          agent={agent}
          items={timeline?.items}
          earlier={timeline?.earlier ?? 0}
          onLoadEarlier={() => attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true))}
          onAnswer={handlers.onAnswer}
          onOpenFile={handlers.onOpenFile}
          onRunCommand={handlers.onRunCommand}
          resolveMediaUrl={handlers.resolveMediaUrl}
          onOpenSubagent={onOpenSubagent}
          bottomInset={12}
        />
      )}
    </OverlayFrame>
  );
}

function NativeOverlayContent({
  toolItemId,
  parentNodeId,
  parentSession,
  parentAgent,
  parentItems,
  parentHandlers,
  onOpenSubagent,
  onClose,
}: {
  toolItemId: string;
  parentNodeId: string;
  parentSession: Session;
  parentAgent: Agent | undefined;
  parentItems: Item[] | undefined;
  parentHandlers: ReturnType<typeof useSessionHandlers>;
  onOpenSubagent: (ref: SubagentRef) => void;
  onClose: () => void;
}) {
  const tasks = useTasks(parentNodeId, parentSession.name);
  const toolItem = parentItems?.find((it) => it.id === toolItemId);
  const call = toolItem?.body.case === "tool" ? toolItem.body.value : undefined;
  const sub = call?.detail.case === "subagent" ? call.detail.value : undefined;
  const task = tasks.find((t) => t.toolItem === toolItemId);
  const state = call ? resolveNativeSubagentState(call, task) : "completed";
  const running = state === "running";
  const title = call?.title || task?.title || sub?.subagentType || "子代理";

  const syntheticSession = useMemo<Session>(
    () => ({
      ...parentSession,
      name: `${parentSession.name}/subagents/${toolItemId}`,
      title,
      state: running ? SessionState.RUNNING : state === "failed" ? SessionState.FAILED : SessionState.IDLE,
      attention: false,
      handoff: undefined,
      plan: false,
    }),
    [parentSession, toolItemId, title, running, state],
  );

  const syntheticItems = useMemo<Item[]>(() => {
    if (!toolItem || !call) return [];
    const turn = `sub-${toolItemId}`;
    const startTime = task?.createTime ?? toolItem.createTime;
    const out: Item[] = [];

    const promptText = sub?.prompt || extractPromptFromInput(call);
    if (promptText) {
      out.push(
        create(ItemSchema, {
          id: `sub-prompt-${toolItemId}`,
          turn,
          createTime: startTime,
          body: { case: "user", value: { text: promptText } },
        }),
      );
    }

    const children = (parentItems ?? []).filter((it) => it.parentToolId === toolItemId);
    for (const child of children) {
      out.push({ ...child, parentToolId: "", turn });
    }

    const lastChildText = children.findLast((it) => it.body.case === "text");
    const lastText = lastChildText?.body.case === "text" ? lastChildText.body.value.text.trim() : "";
    const trimmedOutput = call.output.trim();
    if (!running && trimmedOutput && trimmedOutput !== lastText) {
      out.push(
        create(ItemSchema, {
          id: `sub-output-${toolItemId}`,
          turn,
          createTime: task?.endTime ?? toolItem.createTime,
          body: { case: "text", value: { text: trimmedOutput, streaming: false, plan: false } },
        }),
      );
    }

    if (!running) {
      const startMs = startTime ? timestampMs(startTime) : undefined;
      const endTs = task?.endTime ?? children.at(-1)?.createTime;
      const endMs = endTs ? timestampMs(endTs) : undefined;
      const duration = startMs !== undefined && endMs !== undefined ? durationFromMs(Math.max(0, endMs - startMs)) : undefined;
      const outcome =
        state === "stopped" ? TurnOutcome.INTERRUPTED : state === "failed" ? TurnOutcome.FAILED : TurnOutcome.COMPLETED;
      out.push(
        create(ItemSchema, {
          id: `sub-end-${toolItemId}`,
          turn,
          createTime: endTs ?? startTime,
          body: {
            case: "turnEnd",
            value: {
              outcome,
              ...(duration ? { duration } : {}),
            },
          },
        }),
      );
    }

    return out;
  }, [toolItem, call, sub, task, toolItemId, parentItems, running, state]);

  return (
    <OverlayFrame title={title} running={running} onClose={onClose}>
      {!toolItem || !call ? (
        <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">找不到这个子代理</div>
      ) : (
        <Timeline
          key={toolItemId}
          nodeId={parentNodeId}
          session={syntheticSession}
          agent={parentAgent}
          items={syntheticItems}
          earlier={0}
          onLoadEarlier={async () => undefined}
          onAnswer={parentHandlers.onAnswer}
          onOpenFile={parentHandlers.onOpenFile}
          onRunCommand={parentHandlers.onRunCommand}
          resolveMediaUrl={parentHandlers.resolveMediaUrl}
          onOpenSubagent={onOpenSubagent}
          bottomInset={12}
        />
      )}
    </OverlayFrame>
  );
}

function extractPromptFromInput(call: ToolCall): string {
  const input = call.input;
  if (!input) return "";
  for (const key of ["prompt", "Prompt", "message", "Message", "task"]) {
    const v = input[key];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}
