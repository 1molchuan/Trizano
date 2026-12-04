// Frame follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ChatView.tsx. Left to right: the chat under its
// header, the panes beside it with their headers level with the chat's, and
// the work rail that opens them, mirroring the sidebar.

import { useNavigate } from "@tanstack/react-router";
import { XIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";

import { TaskState } from "@molchuan/proto/node/v1/session";

import { PaneArea } from "~/components/panes/PaneArea";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { askInSideChat } from "~/components/panes/sidechat/SideChatPane";
import { ChatHeader } from "~/components/session/ChatHeader";
import { HandoffDialog } from "~/components/session/HandoffDialog";
import { MissingView } from "~/components/session/MissingView";
import { MobileSessionTabs } from "~/components/session/MobileSessionTabs";
import { ReadOnlySubagentComposer, SessionComposer } from "~/components/session/composer/Composer";
import { SubagentOverlay } from "~/components/session/timeline/SubagentOverlay";
import { Timeline } from "~/components/session/timeline/Timeline";
import { TimelineSearchBar } from "~/components/session/timeline/TimelineSearchBar";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { useSidebar } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { useMediaQuery } from "~/hooks/useMediaQuery";
import { useSwipeDrawers } from "~/hooks/useSwipeDrawers";
import { useWidth } from "~/hooks/useWidth";
import { hasCustomTitleBar, onDesktopDragMouseDown } from "~/lib/desktop";
import { diffAnnotationLine } from "~/lib/diff";
import { isDiscussionSession } from "~/lib/discussion";
import { watchGit } from "~/lib/git";
import { useCommand } from "~/lib/keybindings";
import { openIn, useCanOpenIn } from "~/lib/openIn";
import { markSeen } from "~/lib/seen";
import { getSetting } from "~/lib/settings";
import type { SubagentRef } from "~/lib/subagents";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { annotationsStore, useScopeAnnotations } from "~/state/annotations";
import { panes, useGitView, useLayout, usePaneViewOf, useTimelineJump, wsKey } from "~/state/panes";
import { clampRatio, splitSession, useSideFocused, useSplitSession, type SplitSide } from "~/state/split";
import { sessionIdOf, timelineKey, useAppStore, useNode, useSession, useTasks, useTimeline } from "~/state/store";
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
  const [activeSubagent, setActiveSubagent] = useState<SubagentRef | null>(null);
  const [backToBottom, setBackToBottom] = useState<() => void>();
  const takeBackToBottom = useCallback((back: (() => void) | undefined) => setBackToBottom(() => back), []);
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
  const paneView = usePaneViewOf(scope);
  const gitView = useGitView(scope);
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
  const covered = layout.maximized !== null;
  // The side of a split this view is; shortcuts and Esc act on the side last clicked or focused into.
  const side: SplitSide | undefined = embedded ? "secondary" : showSplit ? "primary" : undefined;
  const focused = useSideFocused(side);
  const handlers = useSessionHandlers(nodeId, sessionName, scope);
  const primaryBox = useRef<HTMLDivElement>(null);
  const secondaryBox = useRef<HTMLDivElement>(null);
  const ratioAt = (offset: number) => clampRatio(splitRatio + offset / splitHostWidth);

  // Keep git status fresh (event-driven, no polling) so ChatHeader can surface "+N −M" diff chips.
  const workspaceName = session?.workspace;
  const worktree = session?.worktreePath ?? "";
  useEffect(() => {
    if (!workspaceName) return;
    return watchGit(nodeId, workspaceName, worktree);
  }, [nodeId, workspaceName, worktree]);

  // Entering split view parks any open panes cleanly so they do not float over the left composer;
  // the right work rail keeps them one click away. The split's other side starts with its panes away too:
  // they open within it when its messages open a file, a diff or a terminal.
  const wasSplitRef = useRef(false);
  useEffect(() => {
    if ((embedded || showSplit) && !wasSplitRef.current) {
      panes.setAway(scope, true);
    }
    wasSplitRef.current = embedded || showSplit;
  }, [embedded, scope, showSplit]);

  useSwipeDrawers(swipeEl, {
    enabled: !covered,
    left: { open: () => setOpenMobile(true), close: () => setOpenMobile(false) },
    right: { open: () => panes.reveal(scope), close: () => panes.setAway(scope, true) },
  });

  useEffect(() => {
    setActiveSubagent(null);
  }, [nodeId, sessionName]);

  useEffect(() => {
    if (live && node) void attempt("无法打开会话", () => openTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  // What is on screen counts as seen, including what arrives while it stays open.
  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

  useCommand("pane.terminal", () => panes.toggle(scope, "terminal"), focused);
  useCommand("pane.files", () => panes.toggle(scope, "files"), focused);
  useCommand("pane.diff", () => panes.toggle(scope, "diff"), focused);
  useCommand("pane.tasks", () => panes.toggle(scope, "tasks"), focused);
  useCommand("pane.sidechat", () => panes.toggle(scope, "sidechat"), focused);
  useCommand("pane.services", () => panes.toggle(scope, "services"), focused);
  useCommand("pane.browser", () => panes.toggle(scope, "browser"), focused);
  useCommand("pane.toggleArea", () => panes.toggleArea(scope), focused);
  useCommand("pane.closeAll", () => panes.closeAll(scope), focused);
  useCommand("pane.maximize", () => panes.toggleMaximized(scope), focused);
  useCommand("session.search", () => setSearchOpen((o) => !o), focused);
  useCommand(
    "editor.open",
    () => openIn(getSetting("editor"), node!.node, session!.worktreePath || workspace!.path, { directory: true }),
    focused && canOpenIn && !!workspace,
  );

  /** A session made from this one shows where this one does: in the main view, or on the split's side. */
  const showMade = useCallback(
    (madeNode: string, madeSession: string) => {
      if (embedded) splitSession.open(madeNode, madeSession);
      else void navigate({ to: "/s/$node/$session", params: { node: madeNode, session: sessionIdOf(madeSession) } });
    },
    [embedded, navigate],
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
      showMade(nodeId, res.session.name);
    },
    [nodeId, sessionName, showMade],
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

  const quote = useCallback((itemId: string, text: string) => annotationsStore.add(scope, itemId, text, ""), [scope]);

  // A note on a file quote or diff line leads there; any other to its message.
  const sessionWorkspace = session?.workspace;
  const openReview = useCallback(
    (path?: string) => {
      if (!sessionWorkspace) return;
      if (path) panes.openFile(scope, wsKey(nodeId, sessionWorkspace), path);
      else panes.open(scope, "files");
    },
    [nodeId, scope, sessionWorkspace],
  );
  const jumpToAnnotation = useCallback(
    (itemId: string) => {
      const ann = annotations.find((a) => a.itemId === itemId);
      if (ann?.location && sessionWorkspace) {
        panes.openFile(scope, wsKey(nodeId, sessionWorkspace), ann.location.path, ann.location.startLine);
        return;
      }
      const line = diffAnnotationLine(itemId);
      if (line && sessionWorkspace) panes.showDiffLine(scope, wsKey(nodeId, sessionWorkspace), line.path, line.line);
      else setScrollTarget({ itemId, nonce: Date.now() });
    },
    [annotations, scope, nodeId, sessionWorkspace],
  );

  // A pane (a task's "在时间线中查看") asks for an item through the store; the timeline unfolds what holds it.
  const paneJump = useTimelineJump((s) => s[scope]);
  useEffect(() => {
    if (!paneJump) return;
    setActiveSubagent(null);
    setScrollTarget({ itemId: paneJump.itemId, nonce: Date.now() });
    panes.consumeTimelineJump(scope);
  }, [paneJump, scope]);

  if (!node || !session || !workspace) {
    if (!embedded) return <MissingView loading={!live} message="找不到这个会话" />;
    const titleBar = hasCustomTitleBar();
    const missing = <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">{live ? "找不到这个会话" : <Spinner />}</div>;
    // The split's side keeps a way out: the session it showed may have been deleted, or its machine removed.
    return (
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header
          data-tauri-drag-region={titleBar ? "" : undefined}
          onMouseDown={titleBar ? onDesktopDragMouseDown : undefined}
          className={cn(
            "glass-header flex h-(--workspace-topbar-height) shrink-0 items-center justify-end border-divider border-b px-3",
            titleBar && "titlebar-inset-end",
          )}
        >
          <Button variant="ghost" size="icon-xs" aria-label="关闭分屏" onClick={() => (onCloseSplit ?? splitSession.close)()}>
            <XIcon className="size-3.5" />
          </Button>
        </header>
        {missing}
      </div>
    );
  }

  const agent = node.agents.find((a) => a.id === session.agent);
  const isDiscussion = isDiscussionSession(session);
  const gitFullscreen = layout.maximized === "diff" && !paneView.away && !paneView.launcher && paneView.mode !== "sheet";
  const ownWorktree = gitView.worktree === undefined || gitView.worktree === session.worktreePath;
  const floatComposer = gitFullscreen && ownWorktree;
  const flushRight = embedded || !showSplit;

  const primaryView = (
    <div
      className={cn("relative flex min-h-0 min-w-0 flex-1 bg-background", side && focused && "shadow-[inset_0_2px_0_var(--color-primary)]")}
      onPointerDownCapture={side && (() => splitSession.focus(side))}
      onFocusCapture={side && (() => splitSession.focus(side))}
    >
      {/* The chat and the panes beside it: a maximized pane covers both, up to the work rail. */}
      {/* A composer floating over the maximized Git pane: its views scroll their ends out from under it. */}
      <div
        ref={setMain}
        className="relative flex min-h-0 min-w-0 flex-1"
        style={{ "--composer-float": floatComposer ? `${composerHeight + 12}px` : "0px" } as CSSProperties}
      >
        {/* Keep the single composer mounted here; dropping relative lifts it to main above a maximized Git pane. */}
        <div className={cn("flex min-w-0 flex-1 flex-col", !floatComposer && "relative")}>
          {/* Under a maximized pane the chat keeps its place and scroll, out of sight and reach. */}
          <div className={cn("flex min-h-0 min-w-0 flex-1 flex-col", covered && "invisible")} inert={covered}>
            <ChatHeader
              nodeId={nodeId}
              node={node}
              session={session}
              workspace={workspace}
              scope={scope}
              embedded={embedded}
              flushRight={flushRight}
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
              <Timeline
                nodeId={nodeId}
                session={session}
                agent={agent}
                items={timeline?.items}
                earlier={earlier}
                onLoadEarlier={() => attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true))}
                onAnswer={handlers.onAnswer}
                onHandoff={(cutoffTurn = 0) => openHandoff(cutoffTurn)}
                onFork={isDiscussion ? undefined : (cutoffTurn) => void handleFork(cutoffTurn)}
                onRewind={isDiscussion ? undefined : (toTurn) => void handleRewind(toTurn)}
                onOpenFile={handlers.onOpenFile}
                onRunCommand={handlers.onRunCommand}
                resolveMediaUrl={handlers.resolveMediaUrl}
                onOpenSubagent={setActiveSubagent}
                onBackToBottom={takeBackToBottom}
                highlightedItemId={highlightedItemId}
                scrollTarget={scrollTarget}
                onQuote={quote}
                // A discussion room has no agent of its own for a side chat to start with.
                onAskSide={isDiscussion ? undefined : (itemId, text) => askInSideChat(scope, itemId, text)}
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
                  scope={scope}
                  side={side}
                  bottomInset={composerHeight}
                  onOpenSubagent={setActiveSubagent}
                  onExpand={(childNodeId, childSession) => {
                    setActiveSubagent(null);
                    showMade(childNodeId, childSession);
                  }}
                  onClose={() => setActiveSubagent(null)}
                />
              )}
            </div>
          </div>
          {/* The page shows through above the composer and is covered from its middle down, so nothing scrolls by beneath it. */}
          <div
            className={cn(
              "chat-lane pointer-events-none absolute inset-x-0 bottom-0",
              floatComposer
                ? "z-40 pb-3"
                : covered
                  ? "invisible z-20 pb-2.5"
                  : "z-20 bg-linear-to-t from-50% from-background to-transparent pb-2.5",
            )}
            inert={covered && !floatComposer}
          >
            <div className="chat-content pointer-events-auto">
              {activeSubagent?.kind === "session" ? (
                <DelegatedSubagentComposer
                  nodeId={activeSubagent.nodeId}
                  sessionName={activeSubagent.session}
                  scope={scope}
                  side={side}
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
                  nodeId={nodeId}
                  session={session}
                  agent={agent}
                  items={timeline?.items}
                  onAnswer={handlers.onAnswer}
                  onReview={openReview}
                  markdown={handlers}
                  onHandoffAgent={(agentId) => openHandoff(0, agentId)}
                  onOpenSubagent={setActiveSubagent}
                  onBackToBottom={floatComposer ? undefined : backToBottom}
                  annotations={annotations}
                  onJumpAnnotation={jumpToAnnotation}
                  onHoverAnnotation={setHighlightedItemId}
                  onRemoveAnnotation={(id) => annotationsStore.remove(scope, id)}
                  onClearAnnotations={() => annotationsStore.clear(scope)}
                  onHeightChange={setComposerHeight}
                  side={side}
                />
              )}
            </div>
          </div>
        </div>
        {mainWidth > 0 && (
          <PaneArea
            scope={scope}
            nodeId={nodeId}
            session={session}
            workspace={workspace}
            agent={agent}
            width={mainWidth}
            flushLeft={!embedded}
            flushRight={flushRight}
          />
        )}
        {gitFullscreen && !ownWorktree && (
          <div className="pointer-events-none absolute inset-x-0 bottom-0 z-40 flex justify-center px-4 pb-3">
            <div className="pointer-events-auto flex items-center gap-3 rounded-full border border-border bg-card/95 py-1.5 ps-4 pe-2 text-xs shadow-panel backdrop-blur-md">
              <span className="text-muted-foreground">正在查看其他 worktree</span>
              <Button size="xs" variant="secondary" onClick={() => panes.showGit(scope, gitView.tab, session.worktreePath)}>
                回到本会话的 worktree
              </Button>
            </div>
          </div>
        )}
      </div>
      <HandoffDialog
        open={handoff.open}
        onOpenChange={(open) => setHandoff((h) => ({ ...h, open }))}
        sourceNodeId={nodeId}
        session={session}
        cutoffTurn={handoff.cutoffTurn}
        initialAgentId={handoff.agentId}
        onCreated={showMade}
      />
    </div>
  );

  if (embedded) return primaryView;

  return (
    <div className="flex min-h-0 min-w-0 flex-1">
      <div ref={setSplitHost} className="flex min-h-0 min-w-0 flex-1">
        <div ref={primaryBox} className="flex min-h-0 min-w-0" style={showSplit ? { flexBasis: `${splitRatio * 100}%` } : { flex: 1 }}>
          {primaryView}
        </div>
        {showSplit && secondary && (
          <>
            {/* The sides follow the drag in the DOM; the split keeps the ratio once, when it ends. */}
            <ResizeHandle
              orientation="vertical"
              label="调整分屏比例"
              onDrag={(offset) => {
                const ratio = ratioAt(offset);
                primaryBox.current!.style.flexBasis = `${ratio * 100}%`;
                secondaryBox.current!.style.flexBasis = `${(1 - ratio) * 100}%`;
              }}
              onCommit={(offset) => splitSession.setRatio(ratioAt(offset))}
            />
            <div ref={secondaryBox} className="flex min-h-0 min-w-0 border-divider border-l" style={{ flexBasis: `${(1 - splitRatio) * 100}%` }}>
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
    </div>
  );
}

function DelegatedSubagentComposer({
  nodeId,
  sessionName,
  scope,
  side,
  onOpenSubagent,
  onHeightChange,
}: {
  nodeId: string;
  sessionName: string;
  scope: string;
  side?: SplitSide;
  onOpenSubagent: (ref: SubagentRef) => void;
  onHeightChange: (px: number) => void;
}) {
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const handlers = useSessionHandlers(nodeId, sessionName, scope);
  const agent = node?.agents.find((a) => a.id === session?.agent);

  if (!session) {
    return <ReadOnlySubagentComposer message="子代理会话不可用，关闭浮层后可在主会话继续" onHeightChange={onHeightChange} />;
  }

  return (
    <SessionComposer
      key={`${nodeId}/${sessionName}`}
      nodeId={nodeId}
      session={session}
      agent={agent}
      items={timeline?.items}
      onAnswer={handlers.onAnswer}
      onReview={(path) => (path ? panes.openFile(scope, wsKey(nodeId, session.workspace), path) : panes.open(scope, "files"))}
      markdown={handlers}
      placeholder="继续和子代理对话"
      onOpenSubagent={onOpenSubagent}
      onHeightChange={onHeightChange}
      side={side}
    />
  );
}

function NativeSubagentComposer({
  nodeId,
  sessionName,
  toolItemId,
  onHeightChange,
}: {
  nodeId: string;
  sessionName: string;
  toolItemId: string;
  onHeightChange: (px: number) => void;
}) {
  const tasks = useTasks(nodeId, sessionName);
  const task = tasks.find((t) => t.toolItem === toolItemId);
  const canStop = task?.state === TaskState.RUNNING && task.stoppable;

  return (
    <ReadOnlySubagentComposer
      message="原生子代理不支持直接追问，关闭浮层后可在主会话继续"
      onStop={
        canStop
          ? async () => {
              await attempt("无法停止子代理", () => nodeApi(nodeId).sessions.stopTask({ name: task.name }));
            }
          : undefined
      }
      onHeightChange={onHeightChange}
    />
  );
}
