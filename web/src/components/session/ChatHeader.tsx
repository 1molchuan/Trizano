// Layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/chat/ChatHeader.tsx. The header keeps to where the
// conversation is: its place, its title opening its menu (search, split view,
// handoff and the session's actions, as t3code's thread menu has "Find in
// thread"), its status and the editor. The panes live on the work rail.

import { Link } from "@tanstack/react-router";
import {
  CheckIcon,
  ChevronDownIcon,
  Code2Icon,
  Columns2Icon,
  CornerUpLeftIcon,
  GitBranchIcon,
  GitForkIcon,
  SearchIcon,
  ServerIcon,
  SparklesIcon,
  SquarePenIcon,
  XIcon,
} from "lucide-react";
import { useMemo, useRef, useState } from "react";

import type { Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { useStartSession } from "~/components/AppSidebar";
import { AgentIcon } from "~/components/AgentIcon";
import { GitChangesChip, PaneAreaToggle, PaneMenu } from "~/components/panes/PaneToggle";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { splitCandidates } from "~/components/sidebar/model";
import { OpenInButton } from "~/components/session/OpenInButton";
import { renameSession, SessionActionItems, useSessionActions } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import {
  Menu,
  MenuItem,
  MenuPopup,
  MenuSeparator,
  MenuShortcut,
  MenuSub,
  MenuSubPopup,
  MenuSubTrigger,
  MenuTrigger,
} from "~/components/ui/menu";
import { SidebarTrigger, useSidebar } from "~/components/ui/sidebar";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { isDiscussionSession, presetMeta } from "~/lib/discussion";
import { keysLabel, keysOf } from "~/lib/keybindings";
import { cn, isComposing } from "~/lib/utils";
import { panes, useIdeMode, useLayout, usePaneViewOf, wsKey } from "~/state/panes";
import { splitSession, useSplitSession } from "~/state/split";
import { sessionIdOf, useAppStore, type NodeData } from "~/state/store";

const crumbChip =
  "inline-flex shrink-0 items-center gap-1 rounded-full border border-border/80 bg-card/80 px-2 py-0.5 text-[11px] text-muted-foreground";

export function ChatHeader(props: {
  nodeId: string;
  node: NodeData;
  session: Session;
  workspace: Workspace;
  scope: string;
  embedded?: boolean;
  canSplit?: boolean;
  onHandoff: () => void;
  onSearch: () => void;
  onCloseSplit?: () => void;
}) {
  const { nodeId, node, session, workspace, scope, embedded = false, canSplit = false, onHandoff, onSearch, onCloseSplit } = props;
  const status = useSessionStatus(nodeId, session);
  const { open: sidebarOpen, isMobile } = useSidebar();
  const layout = useLayout(scope);
  const ide = useIdeMode(scope);
  const { away, launcher, mode } = usePaneViewOf(scope);
  const areaShown = (layout.columns.length > 0 || launcher) && !away;
  // While the panel is docked beside the chat, its own rightmost column header holds the toggle button.
  const showHeaderToggle = !(areaShown && mode === "columns");
  const startSession = useStartSession();
  const parentSessionId = session.parent?.session ? sessionIdOf(session.parent.session) : "";
  const parentNodeId = session.parent?.nodeId || nodeId;
  // On a Mac the header is title bar too; with the sidebar away it starts past the traffic lights.
  const titleBar = isMacDesktop() && !embedded;
  // With the sidebar away its toggle and "new session" come here, as CodexHost puts them by the traffic lights.
  const sidebarAway = !embedded && (isMobile || !sidebarOpen);

  return (
    <header
      data-tauri-drag-region={titleBar ? "" : undefined}
      onMouseDown={titleBar ? onDesktopDragMouseDown : undefined}
      className={cn(
        "glass-header hairline-b @container/header flex h-(--workspace-topbar-height) shrink-0 items-center gap-2 border-divider border-b px-3",
        titleBar && sidebarAway && "ps-[78px]",
      )}
    >
      {sidebarAway && (
        <div className="-ms-1 flex shrink-0 items-center">
          <Hint label={<HintKeys text="展开侧边栏" keys={keysOf("sidebar.toggle")} />} side="bottom">
            <SidebarTrigger className="size-7 text-muted-foreground hover:text-foreground" />
          </Hint>
          {!isMobile && (
            <Hint label={<HintKeys text="新会话" keys={keysOf("session.new")} />} side="bottom">
              <Button variant="ghost" size="icon-xs" aria-label="新会话" className="size-7 text-muted-foreground hover:text-foreground" onClick={startSession}>
                <SquarePenIcon className="size-4" />
              </Button>
            </Hint>
          )}
        </div>
      )}
      <ol className="flex min-w-0 flex-1 items-center gap-1.5 text-sm" aria-label="会话位置">
        <li className="hidden min-w-0 shrink items-center gap-1.5 text-muted-foreground @2xl/header:flex">
          <ServerIcon className="size-3.5 shrink-0 opacity-80" />
          <span className="truncate">{node.node.title}</span>
        </li>
        <li className="hidden text-muted-foreground/45 @2xl/header:block" aria-hidden>
          /
        </li>
        <li className="hidden min-w-0 shrink @lg/header:flex">
          <Hint label="在这个工作区新建会话" side="bottom">
            <Link
              to="/"
              search={{ node: nodeId, workspace: session.workspace }}
              className="truncate rounded-md px-1 py-0.5 text-muted-foreground outline-none transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              {workspace.title}
            </Link>
          </Hint>
        </li>
        <li className="hidden text-muted-foreground/45 @lg/header:block" aria-hidden>
          /
        </li>
        {parentSessionId && (
          <li className="flex shrink-0 items-center">
            <Hint label="返回父会话" side="bottom">
              <Link
                to="/s/$node/$session"
                params={{ node: parentNodeId, session: parentSessionId }}
                className={cn(crumbChip, "text-xs transition-colors hover:bg-accent hover:text-foreground")}
              >
                <CornerUpLeftIcon className="size-3 shrink-0" />
                <span>父会话</span>
              </Link>
            </Hint>
          </li>
        )}
        <li className="flex min-w-10 flex-1 items-center gap-2">
          <TitleMenu nodeId={nodeId} session={session} embedded={embedded} canSplit={canSplit} onHandoff={onHandoff} onSearch={onSearch} />
          {isDiscussionSession(session) && session.discussion && (
            <span className={cn(crumbChip, "hidden border-clay/30 bg-clay/10 text-clay @2xl/header:inline-flex")}>
              <span>
                {presetMeta(session.discussion.preset).title} · {session.discussion.participants.length} 人
              </span>
            </span>
          )}
          {session.forkedFrom && (
            <Hint label={`查看分叉源会话${session.forkedAtTurn > 0 ? `（第 ${session.forkedAtTurn} 轮）` : ""}`} side="bottom">
              <Link
                to="/s/$node/$session"
                params={{ node: nodeId, session: sessionIdOf(session.forkedFrom) }}
                className={cn(crumbChip, "hidden transition-colors hover:bg-accent hover:text-foreground @3xl/header:inline-flex")}
              >
                <GitForkIcon className="size-3 shrink-0 text-clay" />
                <span>{session.forkedAtTurn > 0 ? `分叉自第 ${session.forkedAtTurn} 轮` : "分叉会话"}</span>
              </Link>
            </Hint>
          )}
          {session.worktreeBranch && (
            <span
              title={session.worktreePath ? `Git Worktree: ${session.worktreePath}` : session.worktreeBranch}
              className={cn(crumbChip, "hidden max-w-44 font-mono @3xl/header:inline-flex")}
            >
              <GitBranchIcon className="size-3 shrink-0 text-clay" />
              <span className="truncate">{session.worktreeBranch}</span>
            </span>
          )}
        </li>
      </ol>
      <div className="flex shrink-0 items-center gap-1.5">
        {status && <StatusPill status={status} />}
        {!embedded && <GitChangesChip scope={scope} nodeId={nodeId} workspace={session.workspace} />}
        {!embedded && <OpenInButton nodeId={nodeId} node={node} workspace={workspace} scope={scope} root={session.worktreePath || workspace.path} />}
        {!embedded && !isMobile && (
          <Hint label={<HintKeys text={ide ? "退出 IDE 模式" : "进入 IDE 模式"} keys={keysOf("ide.toggle")} />} side="bottom">
            <button
              type="button"
              aria-label={ide ? "退出 IDE 模式" : "进入 IDE 模式"}
              aria-pressed={ide}
              onClick={() => panes.toggleIde(scope, wsKey(nodeId, session.workspace), sidebarOpen)}
              className={cn(
                "inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-full border px-2.5 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring max-md:hidden",
                ide
                  ? "border-border-strong bg-selected text-foreground"
                  : "border-border/80 bg-card/80 text-muted-foreground hover:bg-accent hover:text-foreground",
              )}
            >
              <Code2Icon className="size-3.5 shrink-0" />
              <span>IDE</span>
            </button>
          </Hint>
        )}
        {!embedded && <PaneMenu scope={scope} />}
        {showHeaderToggle && <PaneAreaToggle scope={scope} nodeId={nodeId} session={session} expanded={areaShown} />}
        {embedded && onCloseSplit && (
          <Hint label="关闭分屏" side="bottom">
            <Button variant="ghost" size="icon-xs" aria-label="关闭分屏" onClick={onCloseSplit}>
              <XIcon className="size-3.5" />
            </Button>
          </Hint>
        )}
      </div>
    </header>
  );
}

function HintKeys({ text, keys }: { text: string; keys: string }) {
  return (
    <span className="flex items-center gap-2">
      {text} <Kbd keys={keys} />
    </span>
  );
}

/**
 * The session's title, opening its menu: what the view can do with it first
 * (search, a split view beside another), then the session's actions; renaming
 * edits the title in place.
 */
function TitleMenu(props: {
  nodeId: string;
  session: Session;
  embedded: boolean;
  canSplit: boolean;
  onHandoff: () => void;
  onSearch: () => void;
}) {
  const { nodeId, session, embedded, canSplit, onHandoff, onSearch } = props;
  const [renaming, setRenaming] = useState(false);
  // Closing the menu gives focus back to the title, unless it closed for the rename field, which takes it.
  const renamePicked = useRef(false);
  // Opening this session beside itself shows nothing: the split view picks another one here.
  const actions = useSessionActions(nodeId, session, {
    onRename: () => {
      renamePicked.current = true;
      setRenaming(true);
    },
    onHandoff,
  }).filter((a) => a.id !== "split-open");

  const rename = (title: string) => {
    renamePicked.current = false;
    setRenaming(false);
    renameSession(nodeId, session, title);
  };

  if (renaming) {
    return (
      <input
        autoFocus
        aria-label="会话标题"
        defaultValue={session.title}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={(e) => rename(e.currentTarget.value.trim())}
        onKeyDown={(e) => {
          if (isComposing(e.nativeEvent) || (e.key !== "Enter" && e.key !== "Escape")) return;
          if (e.key === "Escape") {
            // Esc ends the rename only, not the turn or a sheet around the header.
            e.stopPropagation();
            e.currentTarget.value = session.title;
          }
          e.currentTarget.blur();
        }}
        className="min-w-0 flex-1 rounded-sm bg-transparent px-1 font-medium text-foreground text-sm outline-none ring-1 ring-ring/50 ring-inset focus:ring-ring"
      />
    );
  }
  return (
    <Menu>
      <MenuTrigger
        className="group/title inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 text-left outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent"
        aria-label={`${session.title} 的操作`}
      >
        {session.titleGenerating && (
          <SparklesIcon className="size-3.5 shrink-0 animate-pulse text-primary" aria-label="正在自动生成标题" />
        )}
        <h2 className={cn("min-w-0 truncate font-medium text-foreground", session.titleGenerating && "animate-pulse opacity-80")}>
          {session.title}
        </h2>
        <ChevronDownIcon className="size-3.5 shrink-0 text-muted-foreground/70 transition-colors group-hover/title:text-foreground group-data-popup-open/title:text-foreground" />
      </MenuTrigger>
      <MenuPopup align="start" finalFocus={() => !renamePicked.current} className="w-60">
        <MenuItem onClick={onSearch}>
          <SearchIcon />
          会话内搜索
          {!embedded && <MenuShortcut>{keysLabel(keysOf("session.search"))}</MenuShortcut>}
        </MenuItem>
        {canSplit && <SplitMenu nodeId={nodeId} session={session} />}
        <MenuSeparator />
        <SessionActionItems actions={actions} />
      </MenuPopup>
    </Menu>
  );
}

/** Another session to show beside this one, most recently active first, or the split view closed. */
function SplitMenu({ nodeId, session }: { nodeId: string; session: Session }) {
  const splitTarget = useSplitSession((s) => s.secondary);
  const allNodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const candidates = useMemo(
    () => splitCandidates(allNodes, nodeOrder, nodeId, session.name),
    [allNodes, nodeOrder, nodeId, session.name],
  );

  return (
    <MenuSub>
      <MenuSubTrigger>
        <Columns2Icon />
        {splitTarget ? "分屏对比" : "与另一会话分屏对比"}
      </MenuSubTrigger>
      <MenuSubPopup className="max-h-72 w-64">
        {splitTarget && (
          <>
            <MenuItem onClick={() => splitSession.close()}>
              <XIcon />
              关闭右侧分屏
            </MenuItem>
            <MenuSeparator />
          </>
        )}
        {candidates.length === 0 ? (
          <MenuItem disabled>没有其他可分屏的活跃会话</MenuItem>
        ) : (
          candidates.map(({ nodeId: cid, session: s }) => {
            const active = splitTarget?.nodeId === cid && splitTarget?.sessionName === s.name;
            return (
              <MenuItem key={`${cid}/${s.name}`} onClick={() => splitSession.open(cid, s.name)}>
                <AgentIcon agent={s.agent} className="size-3.5 shrink-0" />
                <span className="min-w-0 flex-1 truncate">{s.title}</span>
                {active && <CheckIcon className="size-3.5 shrink-0 text-primary" aria-label="当前分屏" />}
                <span className="shrink-0 text-[10px] text-muted-foreground">{allNodes[cid]!.node.title}</span>
              </MenuItem>
            );
          })
        )}
      </MenuSubPopup>
    </MenuSub>
  );
}
