// Frame follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ChatView.tsx. Left to right: the chat under its
// header, the panes beside it with their headers level with the chat's, and
// the work rail that opens them, mirroring the sidebar.

import { Code, ConnectError } from "@connectrpc/connect";
import { useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";

import { PaneArea } from "~/components/panes/PaneArea";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { WorkRail } from "~/components/panes/WorkRail";
import { relativePath, resolveNodeMediaUrl } from "~/components/panes/files/files";
import { ChatHeader } from "~/components/session/ChatHeader";
import { HandoffDialog } from "~/components/session/HandoffDialog";
import { MobileSessionTabs } from "~/components/session/MobileSessionTabs";
import { SessionComposer } from "~/components/session/composer/Composer";
import type { AnswerFn } from "~/components/session/composer/PendingPromptPanel";
import { Timeline } from "~/components/session/timeline/Timeline";
import { TimelineSearchBar } from "~/components/session/timeline/TimelineSearchBar";
import { confirm } from "~/components/ui/confirm";
import { useSidebar } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { useMediaQuery } from "~/hooks/useMediaQuery";
import { useSwipeDrawers } from "~/hooks/useSwipeDrawers";
import { useWidth } from "~/hooks/useWidth";
import { useCommand } from "~/lib/keybindings";
import { openIn, useCanOpenIn } from "~/lib/openIn";
import { markSeen } from "~/lib/seen";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { annotationsStore, useScopeAnnotations } from "~/state/annotations";
import { panes, useLayout, wsKey } from "~/state/panes";
import { splitSession, useSplitSession } from "~/state/split";
import { sessionIdOf, timelineKey, useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { loadTimeline, openTimeline, putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

export function SessionView({
  nodeId,
  sessionName,
  embedded = false,
  onCloseSplit,
}: {
  nodeId: string;
  sessionName: string;
  embedded?: boolean;
  onCloseSplit?: () => void;
}) {
  const navigate = useNavigate();
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const live = useAppStore((s) => s.stream === "live");
  const { setOpenMobile } = useSidebar();
  const [composerHeight, setComposerHeight] = useState(0);
  const [handoff, setHandoff] = useState<{ open: boolean; cutoffTurn: number; agentId?: string }>({ open: false, cutoffTurn: 0 });
  const [searchOpen, setSearchOpen] = useState(false);
  // Search looks through the whole conversation.
  const earlier = timeline?.earlier ?? 0;
  useEffect(() => {
    if (searchOpen && earlier > 0) void attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true));
  }, [searchOpen, earlier, nodeId, sessionName]);
  const [highlightedItemId, setHighlightedItemId] = useState<string>();
  const [scrollTarget, setScrollTarget] = useState<{ itemId: string; nonce: number }>();
  const [main, setMain] = useState<HTMLDivElement | null>(null);
  const [splitHost, setSplitHost] = useState<HTMLDivElement | null>(null);
  const [swipeEl, setSwipeEl] = useState<HTMLDivElement | null>(null);
  const mainWidth = useWidth(main);
  const splitHostWidth = useWidth(splitHost);
  const scope = timelineKey(nodeId, sessionName);
  const annotations = useScopeAnnotations(scope);
  const layout = useLayout(scope);
  const secondary = useSplitSession((s) => (embedded ? null : s.secondary));
  const splitRatio = useSplitSession((s) => s.ratio);
  const desktopWide = useMediaQuery("lg");
  const showSplit =
    !embedded &&
    secondary !== null &&
    !(secondary.nodeId === nodeId && secondary.sessionName === sessionName) &&
    (splitHostWidth === 0 || splitHostWidth >= 900);
  const canSplit = !embedded && (showSplit || (splitHostWidth > 0 ? splitHostWidth >= 900 : desktopWide));
  const workspace = session && node?.workspaces[session.workspace];
  const canOpenIn = useCanOpenIn();
  const covered = !embedded && layout.maximized !== null;

  // Entering split view parks any open panes cleanly so they do not float over the left composer;
  // the right work rail keeps them one click away.
  const wasSplitRef = useRef(false);
  useEffect(() => {
    if (!embedded && showSplit && !wasSplitRef.current) {
      panes.setAway(scope, true);
    }
    wasSplitRef.current = showSplit;
  }, [embedded, scope, showSplit]);

  const openLeftDrawer = useCallback(() => setOpenMobile(true), [setOpenMobile]);
  const openRightDrawer = useCallback(() => panes.reveal(scope), [scope]);
  const swipePreview = useSwipeDrawers(swipeEl, {
    enabled: !covered,
    onOpenLeft: openLeftDrawer,
    onOpenRight: openRightDrawer,
  });

  useEffect(() => {
    if (live && node) void attempt("无法打开会话", () => openTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  // What is on screen counts as seen, including what arrives while it stays open.
  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

  useCommand("pane.terminal", () => panes.toggle(scope, "terminal"), !embedded);
  useCommand("pane.files", () => panes.toggle(scope, "files"), !embedded);
  useCommand("pane.diff", () => panes.toggle(scope, "diff"), !embedded);
  useCommand("pane.tasks", () => panes.toggle(scope, "tasks"), !embedded);
  useCommand("pane.sidechat", () => panes.toggle(scope, "sidechat"), !embedded);
  useCommand("pane.toggleArea", () => panes.toggleArea(scope), !embedded);
  useCommand("pane.closeAll", () => panes.closeAll(scope), !embedded);
  useCommand("pane.maximize", () => panes.toggleMaximized(scope), !embedded);
  useCommand("session.search", () => setSearchOpen((o) => !o), !embedded);
  useCommand("editor.open", () => openIn(getSetting("editor"), node!.node, workspace!.path, { directory: true }), !embedded && canOpenIn && !!workspace);

  const onAnswer: AnswerFn = useCallback(
    async (item, option, answers, text) => {
      try {
        await nodeApi(nodeId).sessions.answerPrompt({
          session: sessionName,
          item: item.id,
          option,
          answers: answers?.map((answer) => ({ answer })),
          text,
        });
        return true;
      } catch (err) {
        const ce = ConnectError.from(err);
        if (ce.code === Code.FailedPrecondition || ce.code === Code.NotFound) {
          void loadTimeline(nodeId, sessionName);
          toast("该请求已处理", ce.rawMessage, { tone: "info", duration: 2500 });
          return true;
        }
        toast("无法回应", ce.rawMessage, { tone: "error" });
        return false;
      }
    },
    [nodeId, sessionName],
  );

  const openHandoff = useCallback((cutoffTurn = 0, agentId?: string) => {
    setHandoff({ open: true, cutoffTurn, ...(agentId ? { agentId } : {}) });
  }, []);

  const handleFork = useCallback(
    async (cutoffTurn: number) => {
      const res = await attempt("分叉会话失败", () =>
        nodeApi(nodeId).sessions.forkSession({ session: sessionName, cutoffTurn }),
      );
      if (!res?.session) return;
      putSession(nodeId, res.session);
      toast("已创建分叉会话", cutoffTurn > 0 ? `基于第 ${cutoffTurn} 轮上下文分叉` : "基于最新上下文分叉", {
        tone: "success",
        duration: 2500,
      });
      void navigate({
        to: "/s/$node/$session",
        params: { node: nodeId, session: sessionIdOf(res.session.name) },
      });
    },
    [nodeId, sessionName, navigate],
  );

  const handleRewind = useCallback(
    async (toTurn: number) => {
      const yes = await confirm({
        title: `回滚到第 ${toTurn} 轮？`,
        description: `第 ${toTurn} 轮之后的对话记录将被永久截断并重置会话状态（如需保留原记录，请使用「分叉」）。`,
        action: "回滚",
        destructive: true,
      });
      if (!yes) return;
      const res = await attempt("回滚会话失败", () =>
        nodeApi(nodeId).sessions.rewindSession({ session: sessionName, toTurn }),
      );
      if (!res?.session) return;
      putSession(nodeId, res.session);
      void loadTimeline(nodeId, sessionName);
      toast("会话已回滚", res.droppedTurns > 0 ? `已移除后续 ${res.droppedTurns} 轮对话` : `已定位到第 ${toTurn} 轮`, {
        tone: "success",
        duration: 2500,
      });
    },
    [nodeId, sessionName],
  );

  const handleOpenFile = useCallback(
    (path: string, line?: number) => {
      if (!session || !workspace) return;
      const rel = relativePath(workspace, path);
      if (rel === null) {
        toast("该文件不在当前工作区内", path, { duration: 3000 });
        return;
      }
      panes.openFile(scope, wsKey(nodeId, session.workspace), rel, line);
    },
    [nodeId, scope, session, workspace],
  );

  const resolveMediaUrl = useCallback(
    (path: string, opts?: { download?: boolean }) => resolveNodeMediaUrl(nodeId, workspace, path, opts),
    [nodeId, workspace],
  );

  const handleRunCommand = useCallback(
    (command: string) => {
      if (!session) return;
      panes.runTerminalCommand(scope, wsKey(nodeId, session.workspace), command);
    },
    [nodeId, scope, session],
  );

  const addAnnotation = useCallback(
    (itemId: string, quote: string, note: string) => {
      annotationsStore.add(scope, itemId, quote, note);
    },
    [scope],
  );

  const jumpToAnnotation = useCallback((itemId: string) => {
    setScrollTarget({ itemId, nonce: Date.now() });
  }, []);

  if (!node || !session || !workspace) {
    return (
      <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">{live ? "找不到这个会话" : <Spinner />}</div>
    );
  }

  const agent = node.agents.find((a) => a.id === session.agent);

  const primaryView = (
    <div className="relative flex min-h-0 min-w-0 flex-1 bg-background">
      {/* The chat and the panes beside it: a maximized pane covers both, up to the work rail. */}
      <div ref={setMain} className="relative flex min-h-0 min-w-0 flex-1">
        {/* Under a maximized pane the chat keeps its place and scroll, out of sight and reach. */}
        <div className={cn("flex min-w-0 flex-1 flex-col", covered && "invisible")} inert={covered}>
          <ChatHeader
            nodeId={nodeId}
            node={node}
            session={session}
            workspace={workspace}
            scope={scope}
            embedded={embedded}
            canSplit={canSplit}
            onHandoff={() => openHandoff(0)}
            onSearch={() => setSearchOpen((o) => !o)}
            onCloseSplit={onCloseSplit}
          />
          {!embedded && <MobileSessionTabs nodeId={nodeId} session={session} />}
          <div ref={setSwipeEl} className="relative flex min-h-0 flex-1">
            <TimelineSearchBar
              open={searchOpen}
              items={timeline?.items}
              onClose={() => setSearchOpen(false)}
              onSelectMatch={(itemId) => setScrollTarget({ itemId, nonce: Date.now() })}
            />
            {!embedded && swipePreview && (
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
              earlier={earlier}
              onLoadEarlier={() => void attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true))}
              onAnswer={onAnswer}
              onHandoff={(cutoffTurn = 0) => openHandoff(cutoffTurn)}
              onFork={(cutoffTurn) => void handleFork(cutoffTurn)}
              onRewind={(toTurn) => void handleRewind(toTurn)}
              onOpenFile={handleOpenFile}
              onRunCommand={handleRunCommand}
              resolveMediaUrl={resolveMediaUrl}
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
                  onRemoveAnnotation={(id) => annotationsStore.remove(scope, id)}
                  onClearAnnotations={() => annotationsStore.clear(scope)}
                  onHeightChange={setComposerHeight}
                />
              </div>
            </div>
          </div>
        </div>
        {!embedded && mainWidth > 0 && (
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

  if (embedded) return primaryView;

  return (
    <div className="flex min-h-0 min-w-0 flex-1">
      <div ref={setSplitHost} className="flex min-h-0 min-w-0 flex-1">
        <div className="flex min-h-0 min-w-0" style={showSplit ? { flexBasis: `${splitRatio * 100}%` } : { flex: 1 }}>
          {primaryView}
        </div>
        {showSplit && secondary && (
          <>
            <ResizeHandle
              orientation="vertical"
              label="调整分屏比例"
              onDrag={(dx) => {
                if (splitHostWidth > 0) splitSession.setRatio(splitRatio + dx / splitHostWidth);
              }}
            />
            <div className="flex min-h-0 min-w-0 border-divider border-l" style={{ flexBasis: `${(1 - splitRatio) * 100}%` }}>
              <SessionView
                key={`${secondary.nodeId}/${secondary.sessionName}`}
                nodeId={secondary.nodeId}
                sessionName={secondary.sessionName}
                embedded
                onCloseSplit={() => splitSession.close()}
              />
            </div>
          </>
        )}
      </div>
      <WorkRail scope={scope} nodeId={nodeId} session={session} />
    </div>
  );
}
