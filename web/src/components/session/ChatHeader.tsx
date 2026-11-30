// Layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/chat/ChatHeader.tsx.

import { Link } from "@tanstack/react-router";
import {
  ArrowRightLeftIcon,
  ChevronDownIcon,
  Columns2Icon,
  CornerUpLeftIcon,
  GitBranchIcon,
  GitForkIcon,
  SearchIcon,
  ServerIcon,
  SparklesIcon,
  XIcon,
} from "lucide-react";
import { useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { AgentIcon } from "~/components/AgentIcon";
import { PaneToolbar } from "~/components/panes/PaneToolbar";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { OpenInButton } from "~/components/session/OpenInButton";
import { renameSession, SessionActionItems, useSessionActions } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Menu, MenuItem, MenuPopup, MenuSeparator, MenuTrigger } from "~/components/ui/menu";
import { SidebarTrigger, useSidebar } from "~/components/ui/sidebar";
import { modelOf, shortModelTitle } from "~/lib/agentOptions";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { cn, isComposing } from "~/lib/utils";
import { splitSession, useSplitSession } from "~/state/split";
import { sessionIdOf, useAppStore, type NodeData } from "~/state/store";

export function ChatHeader(props: {
  nodeId: string;
  node: NodeData;
  session: Session;
  workspace: Workspace;
  agent: Agent | undefined;
  scope: string;
  embedded?: boolean;
  onHandoff?: () => void;
  onSearch?: () => void;
  onCloseSplit?: () => void;
}) {
  const { nodeId, node, session, workspace, agent, scope, embedded = false, onHandoff, onSearch, onCloseSplit } = props;
  const status = useSessionStatus(nodeId, session);
  const { open: sidebarOpen, isMobile } = useSidebar();
  const splitTarget = useSplitSession((s) => s.secondary);
  const allNodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  // Named as the composer names it: the catalog's title of the model the agent runs, else of the one chosen, else its id.
  const listed = agent && (modelOf(agent, session.resolvedModel) ?? modelOf(agent, session.model));
  const model = listed ? shortModelTitle(listed) : session.resolvedModel || session.model;
  const parentSessionId = session.parent?.session ? sessionIdOf(session.parent.session) : "";
  const parentNodeId = session.parent?.nodeId || nodeId;

  const splitCandidates = nodeOrder.flatMap((nid) => {
    const n = allNodes[nid];
    if (!n) return [];
    return Object.values(n.sessions)
      .filter((s) => s.archiveTime === undefined && !(nid === nodeId && s.name === session.name))
      .map((s) => ({ nodeId: nid, nodeTitle: n.node.title, session: s }));
  });

  const macDesktop = isMacDesktop();
  return (
    <header
      data-tauri-drag-region={macDesktop && !embedded ? "" : undefined}
      onMouseDown={macDesktop && !embedded ? onDesktopDragMouseDown : undefined}
      className={cn(
        "glass-header hairline-b flex h-(--workspace-topbar-height) shrink-0 items-center gap-3 border-divider border-b px-3 sm:px-4",
        macDesktop && !embedded && !sidebarOpen && "ps-[78px] sm:ps-[78px]",
      )}
    >
      {!embedded && (isMobile || !sidebarOpen) && (
        <SidebarTrigger className="size-7 text-muted-foreground hover:text-foreground" />
      )}
      <ol className="flex min-w-0 flex-1 items-center gap-1.5 text-sm" aria-label="会话位置">
        <li className="hidden min-w-0 shrink items-center gap-1.5 text-muted-foreground sm:flex">
          <ServerIcon className="size-3.5 shrink-0 opacity-80" />
          <span className="truncate">{node.node.title}</span>
        </li>
        <li className="hidden text-muted-foreground/45 sm:block" aria-hidden>
          /
        </li>
        <li className="hidden min-w-0 shrink sm:flex">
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
        <li className="hidden text-muted-foreground/45 sm:block" aria-hidden>
          /
        </li>
        {parentSessionId && (
          <li className="flex shrink-0 items-center">
            <Hint label="返回父会话" side="bottom">
              <Link
                to="/s/$node/$session"
                params={{ node: parentNodeId, session: parentSessionId }}
                className="inline-flex items-center gap-1 rounded-full border border-border/80 bg-card px-2 py-0.5 text-muted-foreground text-xs shadow-2xs transition-colors hover:bg-accent hover:text-foreground"
              >
                <CornerUpLeftIcon className="size-3 shrink-0" />
                <span>父会话</span>
              </Link>
            </Hint>
          </li>
        )}
        <li className="flex min-w-10 flex-1 items-center gap-2">
          <TitleMenu nodeId={nodeId} session={session} onHandoff={onHandoff} />
          {session.forkedFrom && (
            <Hint label={`查看分叉源会话${session.forkedAtTurn > 0 ? `（第 ${session.forkedAtTurn} 轮）` : ""}`} side="bottom">
              <Link
                to="/s/$node/$session"
                params={{ node: nodeId, session: sessionIdOf(session.forkedFrom) }}
                className="hidden shrink-0 items-center gap-1 rounded-full border border-border/80 bg-card/80 px-2 py-0.5 text-[11px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground lg:inline-flex"
              >
                <GitForkIcon className="size-3 shrink-0 text-clay" />
                <span>{session.forkedAtTurn > 0 ? `分叉自第 ${session.forkedAtTurn} 轮` : "分叉会话"}</span>
              </Link>
            </Hint>
          )}
          {session.worktreeBranch && (
            <span
              title={session.worktreePath ? `Git Worktree: ${session.worktreePath}` : session.worktreeBranch}
              className="hidden max-w-44 shrink-0 items-center gap-1 rounded-full border border-border/80 bg-card/80 px-2 py-0.5 font-mono text-[11px] text-muted-foreground lg:inline-flex"
            >
              <GitBranchIcon className="size-3 shrink-0 text-clay" />
              <span className="truncate">{session.worktreeBranch}</span>
            </span>
          )}
        </li>
      </ol>
      <div className="flex shrink-0 items-center gap-1.5">
        {status && <StatusPill status={status} />}
        <span
          className="hidden max-w-48 items-center gap-1.5 rounded-full border border-border/75 bg-card/80 px-2.5 py-1 text-muted-foreground text-xs xl:flex"
          title={model}
        >
          <AgentIcon agent={session.agent} className="size-3.5" />
          <span className="truncate">{model}</span>
        </span>
        {onSearch && (
          <Hint label="会话内搜索 (⌘F)" side="bottom">
            <Button variant="ghost" size="icon-xs" aria-label="会话内搜索" onClick={onSearch}>
              <SearchIcon className="size-3.5" />
            </Button>
          </Hint>
        )}
        {!embedded && (
          <Menu>
            <Hint label={splitTarget ? "管理多会话分屏" : "与另一会话分屏对比"} side="bottom">
              <MenuTrigger
                render={
                  <Button
                    variant="ghost"
                    size="icon-xs"
                    aria-label="分屏对比"
                    className={splitTarget ? "hidden bg-accent text-foreground lg:inline-flex" : "hidden lg:inline-flex"}
                  />
                }
              >
                <Columns2Icon className="size-3.5" />
              </MenuTrigger>
            </Hint>
            <MenuPopup align="end" className="max-h-72 w-64 overflow-y-auto">
              {splitTarget && (
                <>
                  <MenuItem onClick={() => splitSession.close()}>
                    <XIcon />
                    关闭右侧分屏
                  </MenuItem>
                  <MenuSeparator />
                </>
              )}
              {splitCandidates.length === 0 ? (
                <MenuItem disabled>没有其他可分屏的活跃会话</MenuItem>
              ) : (
                splitCandidates.slice(0, 15).map(({ nodeId: cid, nodeTitle, session: s }) => (
                  <MenuItem key={`${cid}/${s.name}`} onClick={() => splitSession.open(cid, s.name)}>
                    <AgentIcon agent={s.agent} className="size-3.5 shrink-0" />
                    <span className="min-w-0 flex-1 truncate">{s.title}</span>
                    <span className="shrink-0 text-[10px] text-muted-foreground">{nodeTitle}</span>
                  </MenuItem>
                ))
              )}
            </MenuPopup>
          </Menu>
        )}
        {onHandoff && (
          <Hint label="交接上下文（切换智能体或机器）" side="bottom">
            <Button variant="ghost" size="icon-xs" aria-label="交接上下文" onClick={onHandoff}>
              <ArrowRightLeftIcon className="size-3.5" />
            </Button>
          </Hint>
        )}
        {!embedded && <OpenInButton nodeId={nodeId} node={node} workspace={workspace} scope={scope} />}
        {!embedded && <PaneToolbar scope={scope} nodeId={nodeId} session={session} />}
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

/** The session's title, opening its actions; renaming edits it in place. */
function TitleMenu({ nodeId, session, onHandoff }: { nodeId: string; session: Session; onHandoff?: () => void }) {
  const [renaming, setRenaming] = useState(false);
  const actions = useSessionActions(nodeId, session, { onRename: () => setRenaming(true), onHandoff });

  const rename = (title: string) => {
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
          if (e.key === "Escape") e.currentTarget.value = session.title;
          e.currentTarget.blur();
        }}
        className="min-w-0 flex-1 rounded-sm bg-transparent px-1 font-medium text-foreground text-sm outline-none ring-1 ring-ring/50 ring-inset focus:ring-ring"
      />
    );
  }
  return (
    <Menu>
        <MenuTrigger
        className="group/title inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-label={`${session.title} 的操作`}
      >
        {session.titleGenerating && (
          <SparklesIcon className="size-3.5 shrink-0 animate-pulse text-primary" aria-label="正在自动生成标题" />
        )}
        <h2 className={cn("min-w-0 truncate font-medium text-foreground", session.titleGenerating && "animate-pulse opacity-80")}>
          {session.title}
        </h2>
        <ChevronDownIcon className="size-3.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/title:opacity-100 group-focus-visible/title:opacity-100 group-data-popup-open/title:opacity-100" />
      </MenuTrigger>
      {/* Focus stays where the menu leaves it, on the rename field. */}
      <MenuPopup align="start" finalFocus={false}>
        <SessionActionItems actions={actions} />
      </MenuPopup>
    </Menu>
  );
}
