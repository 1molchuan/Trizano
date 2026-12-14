// Frame follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ChatView.tsx. Left to right: the chat under its
// header, the panes beside it with their headers level with the chat's, and
// the work rail that opens them, mirroring the sidebar.

import { useNavigate } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";

import type { Item } from "@trizano/proto/node/v1/item";

import { MarkdownUrlContext } from "~/components/Markdown";
import { openBrowserUrl } from "~/components/panes/browser/open";
import { PaneArea } from "~/components/panes/PaneArea";
import { ChatKeys } from "~/components/session/chatFocus";
import { askInSideChat, openSideChat, showSideQuote } from "~/components/panes/sidechat/SideChatPane";
import { ChatHeader } from "~/components/session/ChatHeader";
import { HandoffDialog } from "~/components/session/HandoffDialog";
import { MissingView } from "~/components/session/MissingView";
import { MobileSessionTabs } from "~/components/session/MobileSessionTabs";
import { SplitPaneMenu, useSplitPane } from "~/components/session/SplitStage";
import { SessionComposer } from "~/components/session/composer/Composer";
import { DelegatedSubagentComposer, NativeSubagentComposer } from "~/components/session/composer/SubagentComposers";
import { SubagentOverlay } from "~/components/session/timeline/SubagentOverlay";
import { Timeline } from "~/components/session/timeline/Timeline";
import { TimelineSearchBar } from "~/components/session/timeline/TimelineSearchBar";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { Button } from "~/components/ui/button";
import { SidebarTrigger, useSidebar } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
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
import { enterEditDraft, useDraft } from "~/state/drafts";
import { isShown, panes, useGitView, useLayout, usePaneViewOf, useTimelineJump, wsKey } from "~/state/panes";
import { splitSession, usePaneFocused } from "~/state/split";
import { sessionIdOf, timelineKey, useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { loadTimeline, openTimeline, putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

export function SessionView({
  nodeId,
  sessionName,
  paneId,
}: {
  nodeId: string;
  sessionName: string;
  paneId?: string;
}) {
  const navigate = useNavigate();
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const live = useAppStore((s) => s.stream === "live");
  const { open: sidebarOpen, isMobile, setOpenMobile } = useSidebar();
  const pane = useSplitPane();
  const [composerHeight, setComposerHeight] = useState(0);
  const [reservedHeight, setReservedHeight] = useState(0);
  const [activeSubagent, setActiveSubagent] = useState<SubagentRef | null>(null);
  const [backToBottom, setBackToBottom] = useState<() => void>();
  const takeBackToBottom = useCallback((back: (() => void) | undefined) => setBackToBottom(() => back), []);
  const [handoff, setHandoff] = useState<{ open: boolean; cutoffTurn: number; agentId?: string }>({ open: false, cutoffTurn: 0 });
  const [searchOpen, setSearchOpen] = useState(false);
  const earlier = timeline?.earlier ?? 0;
  const [highlightedItemId, setHighlightedItemId] = useState<string>();
  const [scrollTarget, setScrollTarget] = useState<{ itemId: string; nonce: number }>();
  const [main, setMain] = useState<HTMLDivElement | null>(null);
  const [swipeEl, setSwipeEl] = useState<HTMLDivElement | null>(null);
  const mainWidth = useWidth(main);
  const scope = timelineKey(nodeId, sessionName);
  const editingItemId = useDraft(scope).edit?.item;
  const annotations = useScopeAnnotations(scope);
  const layout = useLayout(scope);
  const paneView = usePaneViewOf(scope);
  const gitView = useGitView(scope);
  const workspace = session && node?.workspaces[session.workspace];
  const canOpenIn = useCanOpenIn();
  const covered = layout.maximized !== null;
  const focused = usePaneFocused(paneId);
  const [sideFocused, setSideFocused] = useState(false);
  const sideKeys = isShown(scope, "sidechat") && (sideFocused || covered || paneView.mode !== "columns");
  const trackChat = (e: { target: EventTarget }) => {
    if (e.target instanceof Element) setSideFocused(!!e.target.closest('[data-pane="sidechat"]'));
  };
  const handlers = useSessionHandlers(nodeId, sessionName, scope);

  // Keep git status fresh (event-driven, no polling) so ChatHeader can surface "+N −M" diff chips.
  const workspaceName = session?.workspace;
  const worktree = session?.worktreePath ?? "";
  useEffect(() => {
    if (!workspaceName) return;
    return watchGit(nodeId, workspaceName, worktree);
  }, [nodeId, workspaceName, worktree]);

  // Entering multi-pane split parks any open workbench panes cleanly so they do not crowd narrow panes;
  // they remain one click away in the header and open as overlays when the pane is narrow.
  const wasMultiRef = useRef(false);
  useEffect(() => {
    if (pane.isMulti && !wasMultiRef.current && paneView.asked !== "sidechat") {
      panes.setAway(scope, true);
    }
    wasMultiRef.current = pane.isMulti;
  }, [pane.isMulti, scope, paneView.asked]);

  const host = session?.sideSessionOf;
  useEffect(() => {
    if (!host) return;
    const target = { kind: "session" as const, nodeId, sessionName: host };
    if (paneId) splitSession.replace(paneId, target);
    else splitSession.openSession(nodeId, host);
    splitSession.forget(nodeId, sessionName);
    openSideChat(timelineKey(nodeId, host), sessionName);
  }, [host, nodeId, sessionName, paneId]);

  useSwipeDrawers(swipeEl, {
    enabled: !covered,
    left: { open: () => setOpenMobile(true), close: () => setOpenMobile(false) },
    right: { open: () => panes.reveal(scope), close: () => panes.setAway(scope, true) },
  });

  useEffect(() => {
    setActiveSubagent(null);
    setReservedHeight(0);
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
  useCommand("pane.knowledge", () => panes.toggle(scope, "knowledge"), focused);
  useCommand("pane.tasks", () => panes.toggle(scope, "tasks"), focused);
  useCommand("pane.sidechat", () => panes.toggle(scope, "sidechat"), focused);
  useCommand("pane.services", () => panes.toggle(scope, "services"), focused);
  useCommand("pane.browser", () => panes.toggle(scope, "browser"), focused);
  useCommand("pane.toggleArea", () => panes.toggleArea(scope), focused);
  useCommand("pane.closeAll", () => panes.closeAll(scope), focused);
  useCommand("pane.maximize", () => panes.toggleMaximized(scope), focused);
  useCommand("session.search", () => setSearchOpen((o) => !o), focused && !sideKeys);
  useCommand(
    "editor.open",
    () => openIn(getSetting("editor"), node!.node, session!.worktreePath || workspace!.path, { directory: true }),
    focused && canOpenIn && !!workspace,
  );

  /** A session made from this one replaces this pane in place (or focuses it if already open). */
  const showMade = useCallback(
    (madeNode: string, madeSession: string) => {
      if (paneId) splitSession.replace(paneId, { kind: "session", nodeId: madeNode, sessionName: madeSession });
      else void navigate({ to: "/s/$node/$session", params: { node: madeNode, session: sessionIdOf(madeSession) } });
    },
    [paneId, navigate],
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

  const handleEditMessage = useCallback(
    (item: Item, turnIndex: number) => {
      if (item.body.case === "user") enterEditDraft(scope, item.id, turnIndex, item.body.value);
    },
    [scope],
  );

  const quote = useCallback(
    (itemId: string, text: string, note: string) => annotationsStore.add(scope, itemId, text, note),
    [scope],
  );

  // A note on a file quote or diff line leads there; any other to its message.
  const sessionWorkspace = session?.workspace;
  const openReview = useCallback(
    (path?: string) => {
      if (!sessionWorkspace) return;
      if (path) panes.showReview(wsKey(nodeId, sessionWorkspace), path, scope);
      else panes.open(scope, "files");
    },
    [nodeId, scope, sessionWorkspace],
  );
  const jumpToAnnotation = useCallback(
    (itemId: string) => {
      const ann = annotations.find((a) => a.itemId === itemId);
      if (ann?.source) return showSideQuote(scope, nodeId, ann.source);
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

  const gitFullscreen = layout.maximized === "diff" && !paneView.away && !paneView.launcher && paneView.mode !== "sheet";
  const ownWorktree = gitView.worktree === undefined || gitView.worktree === session?.worktreePath;
  const floatComposer = gitFullscreen && ownWorktree;
  const scrolledAway = !floatComposer && backToBottom !== undefined;
  // Preserve the expanded prompt height while scrolled up so collapsing the prompt card
  // does not shrink the timeline's scrollHeight and cause a collapse/expand oscillation.
  useEffect(() => {
    if (!scrolledAway) setReservedHeight(composerHeight);
  }, [scrolledAway, composerHeight]);
  const timelineBottomInset = scrolledAway ? Math.max(composerHeight, reservedHeight) : composerHeight;

  const wsName = workspace?.name;
  const openUrl = useCallback(
    (url: string) => {
      void openBrowserUrl(scope, nodeId, wsName!, url);
    },
    [scope, nodeId, wsName],
  );

  if (host) return null;
  if (!node || !session || !workspace) {
    if (!pane.isMulti) return <MissingView loading={!live} message="找不到这个会话" />;
    const titleBar = hasCustomTitleBar();
    const sidebarAway = pane.atTopLeft && (isMobile || !sidebarOpen);
    const drag = titleBar && pane.atTop;
    const missing = <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">{live ? "找不到这个会话" : <Spinner />}</div>;
    return (
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header
          data-drag-region={drag ? "" : undefined}
          onMouseDown={drag ? onDesktopDragMouseDown : undefined}
          className={cn(
            "glass-header flex h-(--workspace-topbar-height) shrink-0 items-center gap-2 border-divider border-b px-3",
            titleBar && sidebarAway && "titlebar-inset-start",
            titleBar && pane.atTopRight && "titlebar-inset-end",
          )}
        >
          {sidebarAway && <SidebarTrigger className="-ms-1 size-7 text-muted-foreground hover:text-foreground" />}
          <div className="flex-1" />
          <SplitPaneMenu />
        </header>
        {missing}
      </div>
    );
  }

  const agent = node.agents.find((a) => a.id === session.agent);
  const isDiscussion = isDiscussionSession(session);

  return (
    <MarkdownUrlContext value={openUrl}>
      <div className="relative flex min-h-0 min-w-0 flex-1 bg-background">
        {/* The chat and the panes beside it: a maximized pane covers both, up to the work rail. */}
        {/* A composer floating over the maximized Git pane: its views scroll their ends out from under it. */}
        <div
          ref={setMain}
          onPointerDownCapture={trackChat}
          onFocusCapture={trackChat}
          className="relative flex min-h-0 min-w-0 flex-1"
          style={{ "--composer-float": floatComposer ? `${composerHeight + 12}px` : "0px" } as CSSProperties}
        >
          <ChatKeys value={!sideKeys}>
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
                onHandoff={() => openHandoff(0)}
                onSearch={() => setSearchOpen((o) => !o)}
              />
              {!pane.isMulti && <MobileSessionTabs nodeId={nodeId} session={session} />}
              <div ref={setSwipeEl} className="relative flex min-h-0 flex-1">
                <TimelineSearchBar
                  open={searchOpen}
                  nodeId={nodeId}
                  sessionName={sessionName}
                  items={timeline?.items}
                  earlier={earlier}
                  onLoadEarlier={() => loadTimeline(nodeId, sessionName, true)}
                  paneId={paneId}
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
                  onEditMessage={handleEditMessage}
                  editingItemId={editingItemId}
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
                  bottomInset={timelineBottomInset}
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
                    paneId={paneId}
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
                    paneId={paneId}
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
                    paneId={paneId}
                  />
                )}
              </div>
            </div>
          </div>
          </ChatKeys>
          {mainWidth > 0 && (
            <ChatKeys value={sideKeys}>
              <PaneArea
                scope={scope}
                nodeId={nodeId}
                session={session}
                workspace={workspace}
                agent={agent}
                width={mainWidth}
                paneId={paneId}
                flushTop={pane.atTop}
                flushLeft={pane.atTopLeft}
                flushRight={pane.atTopRight}
              />
            </ChatKeys>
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
    </MarkdownUrlContext>
  );
}
