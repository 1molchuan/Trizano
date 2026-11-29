// Layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/chat/ChatHeader.tsx.

import { Link } from "@tanstack/react-router";
import { ChevronDownIcon, ServerIcon } from "lucide-react";
import { useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { AgentIcon } from "~/components/AgentIcon";
import { PaneToolbar } from "~/components/panes/PaneToolbar";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { OpenInButton } from "~/components/session/OpenInButton";
import { renameSession, SessionActionItems, useSessionActions } from "~/components/session/SessionActions";
import { Hint } from "~/components/ui/hint";
import { Menu, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { modelOf, shortModelTitle } from "~/lib/agentOptions";
import { isComposing } from "~/lib/utils";
import { type NodeData } from "~/state/store";

export function ChatHeader(props: {
  nodeId: string;
  node: NodeData;
  session: Session;
  workspace: Workspace;
  agent: Agent | undefined;
  scope: string;
}) {
  const { nodeId, node, session, workspace, agent, scope } = props;
  const status = useSessionStatus(nodeId, session);
  // Named as the composer names it: the catalog's title of the model the agent runs, else of the one chosen, else its id.
  const listed = agent && (modelOf(agent, session.resolvedModel) ?? modelOf(agent, session.model));
  const model = listed ? shortModelTitle(listed) : session.resolvedModel || session.model;

  return (
    <header className="flex h-(--workspace-topbar-height) shrink-0 items-center gap-3 border-divider border-b px-3 sm:px-4">
      <SidebarTrigger className="md:hidden" />
      <ol className="flex min-w-0 flex-1 items-center gap-2 text-sm" aria-label="会话位置">
        <li className="hidden min-w-0 shrink items-center gap-1.5 text-muted-foreground sm:flex">
          <ServerIcon className="size-3.5 shrink-0" />
          <span className="truncate">{node.node.title}</span>
        </li>
        <li className="hidden text-muted-foreground/60 sm:block" aria-hidden>
          /
        </li>
        <li className="hidden min-w-0 shrink sm:flex">
          <Hint label="在这个工作区新建会话" side="bottom">
            <Link
              to="/"
              search={{ node: nodeId, workspace: session.workspace }}
              className="truncate rounded-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              {workspace.title}
            </Link>
          </Hint>
        </li>
        <li className="hidden text-muted-foreground/60 sm:block" aria-hidden>
          /
        </li>
        <li className="flex min-w-10 flex-1">
          <TitleMenu nodeId={nodeId} session={session} />
        </li>
      </ol>
      <div className="flex shrink-0 items-center gap-2">
        {status && <StatusPill status={status} />}
        <span className="hidden max-w-48 items-center gap-1.5 text-muted-foreground text-xs xl:flex" title={model}>
          <AgentIcon agent={session.agent} className="size-3.5" />
          <span className="truncate">{model}</span>
        </span>
        <OpenInButton nodeId={nodeId} node={node} workspace={workspace} scope={scope} />
        <PaneToolbar scope={scope} nodeId={nodeId} session={session} />
      </div>
    </header>
  );
}

/** The session's title, opening its actions; renaming edits it in place. */
function TitleMenu({ nodeId, session }: { nodeId: string; session: Session }) {
  const [renaming, setRenaming] = useState(false);
  const actions = useSessionActions(nodeId, session, { onRename: () => setRenaming(true) });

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
        <h2 className="min-w-0 truncate font-medium text-foreground">{session.title}</h2>
        <ChevronDownIcon className="size-3.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/title:opacity-100 group-focus-visible/title:opacity-100 group-data-popup-open/title:opacity-100" />
      </MenuTrigger>
      {/* Focus stays where the menu leaves it, on the rename field. */}
      <MenuPopup align="start" finalFocus={false}>
        <SessionActionItems actions={actions} />
      </MenuPopup>
    </Menu>
  );
}
