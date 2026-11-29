// Layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/chat/ChatHeader.tsx.

import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronDownIcon, PanelBottomIcon, PencilIcon, ServerIcon, SquareTerminalIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Session } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { Hint } from "~/components/ui/hint";
import { Menu, MenuItem, MenuPopup, MenuSeparator, MenuTrigger } from "~/components/ui/menu";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { Toggle } from "~/components/ui/toggle";
import { modelOf } from "~/lib/agentOptions";
import { isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { type NodeData } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt } from "~/state/toast";

export function ChatHeader(props: {
  nodeId: string;
  node: NodeData;
  session: Session;
  agent: Agent | undefined;
  terminalOpen: boolean;
  onTerminalOpenChange: (open: boolean) => void;
}) {
  const { nodeId, node, session, agent } = props;
  const workspace = node.workspaces[session.workspace];
  const status = useSessionStatus(nodeId, session);
  const model = session.resolvedModel || (agent && modelOf(agent, session.model)?.title) || session.model;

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
              {workspace?.title ?? session.workspace}
            </Link>
          </Hint>
        </li>
        <li className="hidden text-muted-foreground/60 sm:block" aria-hidden>
          /
        </li>
        <li className="flex min-w-10 flex-1">
          <TitleMenu nodeId={nodeId} session={session} agent={agent} />
        </li>
      </ol>
      <div className="flex shrink-0 items-center gap-2">
        {status && <StatusPill status={status} />}
        <span className="hidden max-w-48 items-center gap-1.5 text-muted-foreground text-xs sm:flex" title={model}>
          <AgentIcon agent={session.agent} className="size-3.5" />
          <span className="truncate">{model}</span>
        </span>
        <Hint label="终端 (Ctrl+`)" side="bottom">
          <Toggle size="sm" pressed={props.terminalOpen} onPressedChange={props.onTerminalOpenChange} aria-label="终端">
            <PanelBottomIcon className="size-4" />
          </Toggle>
        </Hint>
      </div>
    </header>
  );
}

/** The session's title, opening its actions; renaming edits it in place. */
function TitleMenu({ nodeId, session, agent }: { nodeId: string; session: Session; agent: Agent | undefined }) {
  const [renaming, setRenaming] = useState(false);
  const navigate = useNavigate();
  const api = nodeApi(nodeId);

  const rename = async (title: string) => {
    setRenaming(false);
    if (!title || title === session.title) return;
    const res = await attempt("无法重命名", () => api.sessions.updateSession({ name: session.name, title }));
    if (res) putSession(nodeId, res.session!);
  };
  const openNative = async () => {
    const res = await attempt("无法打开终端", () => api.terminals.createTerminal({ workspace: session.workspace, agent: session.agent }));
    if (res) void navigate({ to: "/t/$node/$terminal", params: { node: nodeId, terminal: res.terminal!.name.slice("terminals/".length) } });
  };
  const remove = async () => {
    if (!window.confirm(`删除会话「${session.title}」？对话记录会一起删除。`)) return;
    const done = await attempt("无法删除会话", () => api.sessions.deleteSession({ name: session.name }));
    if (done) void navigate({ to: "/" });
  };

  if (renaming) {
    return (
      <input
        autoFocus
        aria-label="会话标题"
        defaultValue={session.title}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={(e) => void rename(e.currentTarget.value.trim())}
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
        <MenuItem onClick={() => setRenaming(true)}>
          <PencilIcon />
          重命名
        </MenuItem>
        <MenuItem disabled={!agent || agent.unavailableReason !== ""} onClick={() => void openNative()}>
          <SquareTerminalIcon />
          在终端打开原生界面
        </MenuItem>
        <MenuSeparator />
        <MenuItem variant="destructive" onClick={() => void remove()}>
          <Trash2Icon />
          删除会话
        </MenuItem>
      </MenuPopup>
    </Menu>
  );
}
