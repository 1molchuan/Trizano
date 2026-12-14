// Floating overlay over the conversation timeline showing a subagent's full
// timeline (Cursor §4.2): reuses <Timeline> directly for delegated child
// sessions and with synthesized items for native Task/Agent subagents.

import { create } from "@bufbuild/protobuf";
import { durationFromMs, timestampMs } from "@bufbuild/protobuf/wkt";
import { Maximize2Icon, XIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, type ReactNode } from "react";

import type { Agent } from "@trizano/proto/node/v1/agent";
import { ItemSchema, TurnOutcome, type Item } from "@trizano/proto/node/v1/item";
import { SessionState, type Session } from "@trizano/proto/node/v1/session";

import { MarkdownUrlContext } from "~/components/Markdown";
import { openBrowserUrl } from "~/components/panes/browser/open";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { SubagentSpinner } from "~/components/SubagentMarks";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { markSeen } from "~/lib/seen";
import type { SubagentRef } from "~/lib/subagents";
import { nativeSubagentState } from "~/lib/subagentStatus";
import { enterEditDraft, useDraft } from "~/state/drafts";
import { useOverlay } from "~/state/overlay";
import { useChatFocused } from "~/components/session/chatFocus";
import { timelineKey, useAppStore, useNode, useSession, useTasks, useTimeline } from "~/state/store";
import { loadTimeline, openTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { Timeline } from "./Timeline";

export function SubagentOverlay({
  subagent,
  parentNodeId,
  parentSession,
  parentAgent,
  parentItems,
  parentHandlers,
  scope,
  paneId,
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
  paneId?: string;
  bottomInset: number;
  onOpenSubagent: (ref: SubagentRef) => void;
  onExpand: (nodeId: string, sessionName: string) => void;
  onClose: () => void;
}) {
  const focused = useChatFocused(paneId);
  useOverlay("pane", true, onClose, () => focused);

  return (
    <div className="@container/subagent-overlay absolute inset-0 z-[15]">
      <div aria-hidden className="absolute inset-0 bg-background/60 backdrop-blur-[1px]" onClick={onClose} />
      {/* Leave room at the top for the sticky user message and stop cleanly above the composer. */}
      <div
        className="chat-lane pointer-events-none absolute inset-x-0 top-2 flex flex-col @max-[32rem]/subagent-overlay:px-2! @[32rem]/subagent-overlay:top-14"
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
          {running && <SubagentSpinner className="text-muted-foreground" />}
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
      <div className="relative flex min-h-0 flex-1 flex-col bg-background [&_.chat-lane]:px-3! @[32rem]/subagent-overlay:[&_.chat-lane]:px-4!">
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
  const childScope = timelineKey(nodeId, sessionName);
  const editingItemId = useDraft(childScope).edit?.item;
  const workspace = session?.workspace;
  const openUrl = useCallback((url: string) => void openBrowserUrl(scope, nodeId, workspace!, url), [scope, nodeId, workspace]);

  useEffect(() => {
    if (live && node) void attempt("无法打开子代理会话", () => openTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

  return (
    <OverlayFrame title={session?.title ?? ""} running={session?.state === SessionState.RUNNING} onExpand={onExpand} onClose={onClose}>
      {!session ? (
        <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
          {live ? "找不到这个子代理会话" : <Spinner />}
        </div>
      ) : (
        <MarkdownUrlContext value={openUrl}>
          <Timeline
            key={`${nodeId}/${sessionName}`}
            nodeId={nodeId}
            session={session}
            agent={agent}
            items={timeline?.items}
            earlier={timeline?.earlier ?? 0}
            onLoadEarlier={() => attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true))}
            onAnswer={handlers.onAnswer}
            onEditMessage={(item, turnIndex) => {
              if (item.body.case === "user") enterEditDraft(childScope, item.id, turnIndex, item.body.value);
            }}
            editingItemId={editingItemId}
            onOpenFile={handlers.onOpenFile}
            onRunCommand={handlers.onRunCommand}
            resolveMediaUrl={handlers.resolveMediaUrl}
            onOpenSubagent={onOpenSubagent}
            stickyUser={false}
            bottomInset={12}
          />
        </MarkdownUrlContext>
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
  // The running-tasks dock can open before the spawning item arrives, or
  // while that item's turn is outside the loaded tail of the timeline.
  const toolItem = parentItems?.find((it) => it.id === toolItemId);
  const call = toolItem?.body.case === "tool" ? toolItem.body.value : undefined;
  const sub = call?.detail.case === "subagent" ? call.detail.value : undefined;
  const task = toolItemId ? tasks.find((t) => t.toolItem === toolItemId) : undefined;
  const state = nativeSubagentState(call, task);
  const running = state === "running";
  const title = call?.title || task?.title || "子代理";
  const earlier = useAppStore((s) => s.timelines[timelineKey(parentNodeId, parentSession.name)]?.earlier ?? 0);
  useEffect(() => {
    if (toolItemId && !toolItem && earlier > 0) {
      void attempt("无法加载子代理记录", () => loadTimeline(parentNodeId, parentSession.name, true));
    }
  }, [toolItemId, toolItem, earlier, parentNodeId, parentSession.name]);

  const syntheticSession = useMemo<Session>(
    () => ({
      ...parentSession,
      name: `${parentSession.name}/subagents/${toolItemId}`,
      title,
      state: running ? SessionState.RUNNING : SessionState.IDLE,
      attention: false,
      handoff: undefined,
      plan: false,
    }),
    [parentSession, toolItemId, title, running],
  );

  // The subagent's run as a conversation of its own: its brief, its steps, then how it ended.
  const syntheticItems = useMemo<Item[] | undefined>(() => {
    if (!call && !task) return undefined;
    const turn = `sub-${toolItemId}`;
    const start = task?.createTime ?? toolItem?.createTime;
    const children = parentItems?.filter((it) => it.parentToolId === toolItemId) ?? [];
    const out: Item[] = [];
    const brief = sub?.prompt || task?.title;
    if (brief) {
      out.push(create(ItemSchema, { id: `sub-prompt-${toolItemId}`, turn, createTime: start, body: { case: "user", value: { text: brief } } }));
    }
    for (const child of children) out.push({ ...child, parentToolId: "", turn });
    if (running && children.length > 0) return out;
    // Some agents report only task progress until they return their answer.
    const lastText = children.findLast((it) => it.body.case === "text");
    const summary = lastText ? undefined : task?.summary || sub?.progress;
    const output = running ? summary : call?.output || summary;
    if (output && !(lastText?.body.case === "text" && lastText.body.value.text.trim() === output.trim())) {
      out.push(
        create(ItemSchema, {
          id: `sub-output-${toolItemId}`,
          turn,
          createTime: task?.endTime ?? start,
          body: { case: "text", value: { text: output } },
        }),
      );
    }
    if (running) return out;
    const end = task?.endTime ?? out.at(-1)?.createTime;
    out.push(
      create(ItemSchema, {
        id: `sub-end-${toolItemId}`,
        turn,
        createTime: end,
        body: {
          case: "turnEnd",
          value: {
            outcome: state === "stopped" ? TurnOutcome.INTERRUPTED : state === "failed" ? TurnOutcome.FAILED : TurnOutcome.COMPLETED,
            duration: start && end ? durationFromMs(timestampMs(end) - timestampMs(start)) : undefined,
          },
        },
      }),
    );
    return out;
  }, [toolItem, call, sub, task, toolItemId, parentItems, running, state]);

  return (
    <OverlayFrame title={title} running={running} onClose={onClose}>
      {!syntheticItems ? (
        <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
          {parentItems ? "暂无子代理记录" : <Spinner />}
        </div>
      ) : (
        <Timeline
          key={toolItemId}
          nodeId={parentNodeId}
          session={syntheticSession}
          detailSessionName={parentSession.name}
          agent={parentAgent}
          items={syntheticItems}
          earlier={0}
          onLoadEarlier={async () => undefined}
          onAnswer={parentHandlers.onAnswer}
          onOpenFile={parentHandlers.onOpenFile}
          onRunCommand={parentHandlers.onRunCommand}
          resolveMediaUrl={parentHandlers.resolveMediaUrl}
          onOpenSubagent={onOpenSubagent}
          stickyUser={false}
          bottomInset={12}
        />
      )}
    </OverlayFrame>
  );
}
