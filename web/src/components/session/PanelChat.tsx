import { useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";

import type { Agent } from "@trizano/proto/node/v1/agent";
import type { Item } from "@trizano/proto/node/v1/item";

import { DelegatedSubagentComposer, NativeSubagentComposer } from "~/components/session/composer/SubagentComposers";
import { SubagentOverlay } from "~/components/session/timeline/SubagentOverlay";
import { Timeline } from "~/components/session/timeline/Timeline";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { Spinner } from "~/components/ui/spinner";
import { diffAnnotationLine } from "~/lib/diff";
import { markSeen } from "~/lib/seen";
import type { SubagentRef } from "~/lib/subagents";
import { annotationsStore, useScopeAnnotations } from "~/state/annotations";
import { enterEditDraft, useDraft } from "~/state/drafts";
import { panes, useTimelineJump, wsKey } from "~/state/panes";
import { sessionIdOf, timelineKey, useAppStore, useSession, useTimeline } from "~/state/store";
import { loadTimeline, openTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { SessionComposer } from "./composer/Composer";
import { TimelineSearchBar } from "./timeline/TimelineSearchBar";

/** The chat column of SessionView, narrowed to the panel: the timeline under the composer, without the panes. */
export function PanelChat({
  nodeId,
  agents,
  sessionName,
  side,
}: {
  nodeId: string;
  agents: Agent[];
  sessionName: string;
  side?: {
    host: string;
    paneId?: string;
    visible: boolean;
    searching: boolean;
    closeSearch: () => void;
    quoteToMain: (item: string, text: string) => void;
    jumpToMain: (item: string) => void;
  };
}) {
  const navigate = useNavigate();
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const live = useAppStore((s) => s.stream === "live");
  const scope = timelineKey(nodeId, sessionName);
  const editingItemId = useDraft(scope).edit?.item;
  const annotations = useScopeAnnotations(scope);
  const host = side?.host ?? scope;
  const visible = side?.visible ?? true;
  const handlers = useSessionHandlers(nodeId, sessionName, host);
  const [composerHeight, setComposerHeight] = useState(0);
  const [activeSubagent, setActiveSubagent] = useState<SubagentRef | null>(null);
  const [backToBottom, setBackToBottom] = useState<() => void>();
  const takeBackToBottom = useCallback((back: (() => void) | undefined) => setBackToBottom(() => back), []);
  const [highlightedItemId, setHighlightedItemId] = useState<string>();
  const [scrollTarget, setScrollTarget] = useState<{ itemId: string; nonce: number }>();

  useEffect(() => {
    if (live) void attempt("无法打开会话", () => openTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName]);
  // What is on screen counts as seen, as in the session view.
  const rev = session?.rev;
  useEffect(() => {
    if (visible && rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev, visible]);
  // The composer's changes ask for an item through the store, as in the session view.
  const paneJump = useTimelineJump((s) => s[scope]);
  useEffect(() => {
    if (!paneJump || !visible) return;
    setActiveSubagent(null);
    setScrollTarget({ itemId: paneJump.itemId, nonce: Date.now() });
    panes.consumeTimelineJump(scope);
  }, [paneJump, scope, visible]);

  if (!session) return <div className="m-auto text-sm text-muted-foreground">{live ? "找不到这个会话" : <Spinner />}</div>;
  const key = wsKey(nodeId, session.workspace);
  const agent = agents.find((a) => a.id === session.agent);
  const handleEditMessage = (item: Item, turnIndex: number) => {
    if (item.body.case === "user") enterEditDraft(scope, item.id, turnIndex, item.body.value);
  };
  // A note on a file quote leads to it in the editor, one on a diff line to the diff, any other to its message.
  const jumpToAnnotation = (itemId: string) => {
    const ann = annotations.find((a) => a.itemId === itemId);
    if (side && ann?.source?.scope === host) return side.jumpToMain(ann.source.itemId);
    if (ann?.location) return panes.openFile(host, key, ann.location.path, ann.location.startLine);
    const line = diffAnnotationLine(itemId);
    if (line) panes.showDiffLine(host, key, line.path, line.line);
    else setScrollTarget({ itemId, nonce: Date.now() });
  };

  return (
    <div className="@container/chat-panel relative flex min-h-0 min-w-0 flex-1 [&_.chat-lane]:px-4">
      {side && (
        <TimelineSearchBar
          open={side.searching}
          nodeId={nodeId}
          sessionName={sessionName}
          items={timeline?.items}
          earlier={timeline?.earlier ?? 0}
          onLoadEarlier={() => loadTimeline(nodeId, sessionName, true)}
          paneId={side.paneId}
          onClose={side.closeSearch}
          onSelectMatch={(itemId) => setScrollTarget({ itemId, nonce: Date.now() })}
        />
      )}
      <Timeline
        foldInherited={!!side}
        onQuoteToMain={side?.quoteToMain}
        nodeId={nodeId}
        session={session}
        agent={agent}
        items={timeline?.items}
        earlier={timeline?.earlier ?? 0}
        onLoadEarlier={() => attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true))}
        onAnswer={handlers.onAnswer}
        onEditMessage={handleEditMessage}
        editingItemId={editingItemId}
        onOpenFile={handlers.onOpenFile}
        onRunCommand={handlers.onRunCommand}
        resolveMediaUrl={handlers.resolveMediaUrl}
        onOpenSubagent={setActiveSubagent}
        onBackToBottom={takeBackToBottom}
        highlightedItemId={highlightedItemId}
        scrollTarget={scrollTarget}
        onQuote={(itemId, quote, note) => annotationsStore.add(scope, itemId, quote, note)}
        bottomInset={composerHeight}
      />
      {activeSubagent && (
        <SubagentOverlay
          subagent={activeSubagent}
          parentNodeId={nodeId}
          parentSession={session}
          parentAgent={agent}
          parentItems={timeline?.items}
          parentHandlers={handlers}
          scope={host}
          paneId={side?.paneId}
          bottomInset={composerHeight}
          onOpenSubagent={setActiveSubagent}
          onExpand={(childNodeId, childSession) => {
            setActiveSubagent(null);
            void navigate({ to: "/s/$node/$session", params: { node: childNodeId, session: sessionIdOf(childSession) } });
          }}
          onClose={() => setActiveSubagent(null)}
        />
      )}
      <div className="chat-lane pointer-events-none absolute inset-x-0 bottom-0 z-20 bg-linear-to-t from-50% from-background to-transparent pb-3">
        <div className="chat-content pointer-events-auto">
          {activeSubagent?.kind === "session" ? (
            <DelegatedSubagentComposer
              nodeId={activeSubagent.nodeId}
              sessionName={activeSubagent.session}
              scope={host}
              paneId={side?.paneId}
              onOpenSubagent={setActiveSubagent}
              onHeightChange={setComposerHeight}
            />
          ) : activeSubagent?.kind === "native" ? (
            <NativeSubagentComposer
              nodeId={nodeId}
              sessionName={sessionName}
              toolItemId={activeSubagent.toolItem}
              onHeightChange={setComposerHeight}
            />
          ) : (
            <SessionComposer
              paneId={side?.paneId}
              paneScope={host}
              nodeId={nodeId}
              session={session}
              agent={agent}
              items={timeline?.items}
              onAnswer={handlers.onAnswer}
              onReview={(path) => (path ? panes.showReview(key, path, host) : panes.open(host, "files"))}
              markdown={handlers}
              onOpenSubagent={setActiveSubagent}
              onBackToBottom={backToBottom}
              annotations={annotations}
              onJumpAnnotation={jumpToAnnotation}
              onHoverAnnotation={setHighlightedItemId}
              onRemoveAnnotation={(id) => annotationsStore.remove(scope, id)}
              onClearAnnotations={() => annotationsStore.clear(scope)}
              onHeightChange={setComposerHeight}
            />
          )}
        </div>
      </div>
    </div>
  );
}
