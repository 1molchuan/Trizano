import { Link, useNavigate, useParams } from "@tanstack/react-router";
import {
  EllipsisIcon,
  FolderIcon,
  FolderPlusIcon,
  PlusIcon,
  ServerIcon,
  ServerCogIcon,
  ShieldCheckIcon,
  SquarePenIcon,
  SquareTerminalIcon,
  Trash2Icon,
} from "lucide-react";
import { useMemo, useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { AddNodeDialog } from "~/components/AddNodeDialog";
import { DevicesDialog } from "~/components/DevicesDialog";
import { AgentGlyph, SessionIndicator } from "~/components/SessionBits";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Button } from "~/components/ui/button";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import {
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
} from "~/components/ui/sidebar";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { sessionIdOf, useAppStore, type NodeData } from "~/state/store";
import { attempt } from "~/state/toast";

export function AppSidebar() {
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const stream = useAppStore((s) => s.stream);
  const [addingNode, setAddingNode] = useState(false);
  const [showingDevices, setShowingDevices] = useState(false);
  return (
    <>
      <SidebarHeader className="flex-row items-center justify-between gap-2 px-3 py-3">
        <Link to="/" className="flex items-center gap-2">
          <img src="/favicon.svg" alt="" className="size-5" />
          <span className="font-semibold text-sm tracking-tight">
            1molchuan <span className="text-muted-foreground">code</span>
          </span>
        </Link>
        <Button variant="ghost" size="icon-sm" render={<Link to="/" />} aria-label="新会话">
          <SquarePenIcon />
        </Button>
      </SidebarHeader>
      <SidebarContent>
        {nodeOrder.map((id) => (
          <NodeGroup key={id} nodeId={id} />
        ))}
      </SidebarContent>
      <SidebarFooter className="gap-1 px-3 py-2">
        <Button variant="ghost" size="sm" className="justify-start px-1.5 text-muted-foreground" onClick={() => setAddingNode(true)}>
          <ServerCogIcon />
          添加机器
        </Button>
        <AddNodeDialog open={addingNode} onOpenChange={setAddingNode} />
        <Button variant="ghost" size="sm" className="justify-start px-1.5 text-muted-foreground" onClick={() => setShowingDevices(true)}>
          <ShieldCheckIcon />
          设备与登录
        </Button>
        <DevicesDialog open={showingDevices} onOpenChange={setShowingDevices} />
        <p className="flex items-center gap-2 px-1.5 text-muted-foreground text-xs">
          <span
            className={cn(
              "size-1.5 rounded-full",
              stream === "live" ? "bg-success" : stream === "connecting" ? "bg-muted-foreground" : "bg-warning",
            )}
          />
          {stream === "live" ? "已连接" : stream === "connecting" ? "正在连接…" : "重新连接中…"}
        </p>
      </SidebarFooter>
    </>
  );
}

function NodeGroup({ nodeId }: { nodeId: string }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const [adding, setAdding] = useState(false);
  const navigate = useNavigate();
  const online = data.node.state === NodeState.ONLINE;
  const connecting = data.node.state === NodeState.CONNECTING;
  const workspaces = useMemo(() => sortedWorkspaces(data), [data.workspaces]);
  const sessionsByWorkspace = useMemo(() => groupSessions(data), [data.sessions]);

  return (
    <SidebarGroup>
      <SidebarGroupLabel className="gap-2 pr-14">
        <ServerIcon />
        <span className="truncate" title={data.node.transport}>
          {data.node.title}
        </span>
        {connecting ? (
          <Spinner className="size-3 shrink-0" />
        ) : (
          <span
            className={cn("size-1.5 shrink-0 rounded-full", online ? "bg-success" : "bg-muted-foreground/40")}
            title={online ? "在线" : data.node.error || "离线"}
          />
        )}
      </SidebarGroupLabel>
      <div className="absolute top-3.5 right-3 flex items-center gap-0.5">
        <button
          type="button"
          className="flex size-5 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-40"
          onClick={() => setAdding(true)}
          disabled={!online}
          aria-label="添加工作区"
          title="添加工作区"
        >
          <FolderPlusIcon className="size-3.5" />
        </button>
        {nodeId !== "local" && <NodeMenu nodeId={nodeId} title={data.node.title} />}
      </div>
      <SidebarMenu>
        {workspaces.map((ws) => (
          <WorkspaceItem
            key={ws.name}
            nodeId={nodeId}
            workspace={ws}
            sessions={sessionsByWorkspace.get(ws.name) ?? []}
            terminals={Object.values(data.terminals).filter((t) => t.agent !== "" && t.workspace === ws.name)}
          />
        ))}
        {online && workspaces.length === 0 && (
          <li className="px-2 py-1.5 text-muted-foreground text-xs">还没有工作区，点右上角添加一个目录。</li>
        )}
        {connecting && <li className="px-2 py-1.5 text-muted-foreground text-xs">{data.node.phase}…</li>}
        {data.node.state === NodeState.OFFLINE && (
          <li className="break-words px-2 py-1.5 text-destructive-foreground text-xs">{data.node.error || "离线"}</li>
        )}
      </SidebarMenu>
      <WorkspaceDialog
        nodeId={nodeId}
        nodeTitle={data.node.title}
        open={adding}
        onOpenChange={setAdding}
        onCreated={(workspace) => void navigate({ to: "/", search: { node: nodeId, workspace } })}
      />
    </SidebarGroup>
  );
}

function NodeMenu({ nodeId, title }: { nodeId: string; title: string }) {
  return (
    <Menu>
      <MenuTrigger
        className="flex size-5 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
        aria-label="机器操作"
      >
        <EllipsisIcon className="size-3.5" />
      </MenuTrigger>
      <MenuPopup align="end">
        <MenuItem
          variant="destructive"
          onClick={() => {
            if (window.confirm(`移除「${title}」？机器上的节点程序和会话会保留，之后可以重新添加。`)) {
              void attempt("无法移除机器", () => hub.nodes.removeNode({ name: `nodes/${nodeId}` }));
            }
          }}
        >
          <Trash2Icon />
          移除机器
        </MenuItem>
      </MenuPopup>
    </Menu>
  );
}

/** A workspace with its sessions and the agents running their own CLI in it. */
function WorkspaceItem(props: { nodeId: string; workspace: Workspace; sessions: Session[]; terminals: Terminal[] }) {
  const { nodeId, workspace, sessions, terminals } = props;
  const params = useParams({ strict: false });
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        render={<Link to="/" search={{ node: nodeId, workspace: workspace.name }} />}
        title={workspace.path}
      >
        <FolderIcon />
        <span className="truncate">{workspace.title}</span>
      </SidebarMenuButton>
      <SidebarMenuAction
        render={<Link to="/" search={{ node: nodeId, workspace: workspace.name }} />}
        aria-label="在这个工作区新建会话"
      >
        <PlusIcon />
      </SidebarMenuAction>
      {sessions.length + terminals.length > 0 && (
        <SidebarMenuSub>
          {terminals.map((t) => {
            const id = t.name.slice("terminals/".length);
            return (
              <SidebarMenuSubItem key={t.name}>
                <SidebarMenuSubButton
                  render={<Link to="/t/$node/$terminal" params={{ node: nodeId, terminal: id }} />}
                  isActive={params.node === nodeId && params.terminal === id}
                >
                  <AgentGlyph agent={t.agent} />
                  <span className="min-w-0 flex-1 truncate">{t.title}</span>
                  <SquareTerminalIcon className="size-3 text-muted-foreground" />
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            );
          })}
          {sessions.map((s) => {
            const id = sessionIdOf(s.name);
            return (
              <SidebarMenuSubItem key={s.name}>
                <SidebarMenuSubButton
                  render={<Link to="/s/$node/$session" params={{ node: nodeId, session: id }} />}
                  isActive={params.node === nodeId && params.session === id}
                >
                  <AgentGlyph agent={s.agent} />
                  <span className="min-w-0 flex-1 truncate">{s.title}</span>
                  <SessionIndicator session={s} />
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            );
          })}
        </SidebarMenuSub>
      )}
    </SidebarMenuItem>
  );
}

function sortedWorkspaces(data: NodeData): Workspace[] {
  return Object.values(data.workspaces).sort((a, b) => Number((a.createTime?.seconds ?? 0n) - (b.createTime?.seconds ?? 0n)));
}

/** Sessions by workspace, most recently active first. */
function groupSessions(data: NodeData): Map<string, Session[]> {
  const groups = new Map<string, Session[]>();
  const sessions = Object.values(data.sessions).sort((a, b) => Number((b.updateTime?.seconds ?? 0n) - (a.updateTime?.seconds ?? 0n)));
  for (const s of sessions) {
    const list = groups.get(s.workspace) ?? [];
    list.push(s);
    groups.set(s.workspace, list);
  }
  return groups;
}
