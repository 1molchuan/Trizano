// Frame follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ChatView.tsx.

import { useCallback, useEffect, useState } from "react";

import { PaneArea } from "~/components/panes/PaneArea";
import { toggleMaximized } from "~/components/panes/PaneToolbar";
import { ChatHeader } from "~/components/session/ChatHeader";
import { HandoffDialog } from "~/components/session/HandoffDialog";
import { MobileSessionTabs } from "~/components/session/MobileSessionTabs";
import { SessionComposer } from "~/components/session/composer/Composer";
import type { AnswerFn } from "~/components/session/composer/PendingPromptPanel";
import { Timeline } from "~/components/session/timeline/Timeline";
import { useSidebar } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { useSwipeDrawers } from "~/hooks/useSwipeDrawers";
import { useWidth } from "~/hooks/useWidth";
import type { TextAnnotation } from "~/lib/annotations";
import { useCommand } from "~/lib/keybindings";
import { openIn, useCanOpenIn } from "~/lib/openIn";
import { markSeen } from "~/lib/seen";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { currentPane, panes, useLayout } from "~/state/panes";
import { timelineKey, useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { loadTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

let annSeq = 0;

export function SessionView({ nodeId, sessionName }: { nodeId: string; sessionName: string }) {
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const live = useAppStore((s) => s.stream === "live");
  const { setOpenMobile } = useSidebar();
  const [composerHeight, setComposerHeight] = useState(0);
  const [handoff, setHandoff] = useState<{ open: boolean; cutoffTurn: number; agentId?: string }>({ open: false, cutoffTurn: 0 });
  const [annotations, setAnnotations] = useState<TextAnnotation[]>([]);
  const [highlightedItemId, setHighlightedItemId] = useState<string>();
  const [scrollTarget, setScrollTarget] = useState<{ itemId: string; nonce: number }>();
  const [main, setMain] = useState<HTMLDivElement | null>(null);
  const [swipeEl, setSwipeEl] = useState<HTMLDivElement | null>(null);
  const mainWidth = useWidth(main);
  const scope = timelineKey(nodeId, sessionName);
  const layout = useLayout(scope);
  const workspace = session && node?.workspaces[session.workspace];
  const canOpenIn = useCanOpenIn();
  const covered = layout.maximized !== null;

  const openLeftDrawer = useCallback(() => setOpenMobile(true), [setOpenMobile]);
  const openRightDrawer = useCallback(() => {
    const kind = currentPane(scope) ?? "files";
    panes.open(scope, kind);
  }, [scope]);
  const swipePreview = useSwipeDrawers(swipeEl, {
    enabled: !covered,
    onOpenLeft: openLeftDrawer,
    onOpenRight: openRightDrawer,
  });

  useEffect(() => {
    if (live && node) void attempt("无法打开会话", () => loadTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  // What is on screen counts as seen, including what arrives while it stays open.
  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

  useCommand("pane.terminal", () => panes.toggle(scope, "terminal"));
  useCommand("pane.files", () => panes.toggle(scope, "files"));
  useCommand("pane.diff", () => panes.toggle(scope, "diff"));
  useCommand("pane.tasks", () => panes.toggle(scope, "tasks"));
  useCommand("pane.closeAll", () => panes.closeAll(scope));
  useCommand("pane.maximize", () => toggleMaximized(scope));
  useCommand("editor.open", () => openIn(getSetting("editor"), node!.node, workspace!.path, { directory: true }), canOpenIn && !!workspace);

  const onAnswer: AnswerFn = useCallback(
    async (item, option, answers, text) =>
      (await attempt("无法回应", () =>
        nodeApi(nodeId).sessions.answerPrompt({
          session: sessionName,
          item: item.id,
          option,
          answers: answers?.map((answer) => ({ answer })),
          text,
        }),
      )) !== undefined,
    [nodeId, sessionName],
  );

  const openHandoff = useCallback((cutoffTurn = 0, agentId?: string) => {
    setHandoff({ open: true, cutoffTurn, ...(agentId ? { agentId } : {}) });
  }, []);

  const addAnnotation = useCallback((itemId: string, quote: string, note: string) => {
    setAnnotations((prev) => [...prev, { id: `ann-${++annSeq}`, itemId, quote, note }]);
  }, []);

  const jumpToAnnotation = useCallback((itemId: string) => {
    setScrollTarget({ itemId, nonce: Date.now() });
  }, []);

  if (!node || !session || !workspace) {
    return (
      <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">{live ? "找不到这个会话" : <Spinner />}</div>
    );
  }

  const agent = node.agents.find((a) => a.id === session.agent);

  return (
    <div className="relative flex min-h-0 flex-1 flex-col bg-background">
      <ChatHeader
        nodeId={nodeId}
        node={node}
        session={session}
        workspace={workspace}
        agent={agent}
        scope={scope}
        onHandoff={() => openHandoff(0)}
      />
      <MobileSessionTabs nodeId={nodeId} session={session} />
      <div ref={setMain} className="relative flex min-h-0 flex-1">
        {/* Under a maximized pane the chat keeps its place and scroll, out of sight and reach. */}
        <div ref={setSwipeEl} className={cn("relative flex min-w-0 flex-1", covered && "invisible")} inert={covered}>
          {swipePreview && (
            <div
              aria-hidden
              className={cn(
                "pointer-events-none fixed top-1/2 z-40 -translate-y-1/2 rounded-full bg-foreground/15 backdrop-blur-md transition-transform md:hidden",
                swipePreview.side === "left" ? "left-1.5" : "right-1.5",
              )}
              style={{
                width: `${4 + swipePreview.progress * 6}px`,
                height: `${36 + swipePreview.progress * 52}px`,
                opacity: 0.35 + swipePreview.progress * 0.65,
              }}
            />
          )}
          <Timeline
            nodeId={nodeId}
            session={session}
            agent={agent}
            items={timeline?.items}
            onAnswer={onAnswer}
            onHandoff={(cutoffTurn = 0) => openHandoff(cutoffTurn)}
            highlightedItemId={highlightedItemId}
            scrollTarget={scrollTarget}
            onAddAnnotation={addAnnotation}
            bottomInset={composerHeight}
          />
          {/* The page shows through above the composer and is covered from its middle down, so nothing scrolls by beneath it. */}
          <div className="chat-lane pointer-events-none absolute inset-x-0 bottom-0 z-20 bg-linear-to-t from-50% from-background to-transparent pb-2.5">
            <div className="chat-content pointer-events-auto">
              <SessionComposer
                nodeId={nodeId}
                session={session}
                agent={agent}
                items={timeline?.items}
                onAnswer={onAnswer}
                onHandoffAgent={(agentId) => openHandoff(0, agentId)}
                annotations={annotations}
                onJumpAnnotation={jumpToAnnotation}
                onHoverAnnotation={setHighlightedItemId}
                onRemoveAnnotation={(id) => setAnnotations((prev) => prev.filter((a) => a.id !== id))}
                onClearAnnotations={() => setAnnotations([])}
                onHeightChange={setComposerHeight}
              />
            </div>
          </div>
        </div>
        {mainWidth > 0 && (
          <PaneArea scope={scope} nodeId={nodeId} session={session} workspace={workspace} agent={agent} width={mainWidth} />
        )}
      </div>
      <HandoffDialog
        open={handoff.open}
        onOpenChange={(open) => setHandoff((h) => ({ ...h, open }))}
        sourceNodeId={nodeId}
        session={session}
        cutoffTurn={handoff.cutoffTurn}
        initialAgentId={handoff.agentId}
      />
    </div>
  );
}
