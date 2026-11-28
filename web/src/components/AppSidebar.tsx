import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { FolderIcon, FolderPlusIcon, PlusIcon, ServerIcon, SquarePenIcon } from "lucide-react";
import { useMemo, useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { AgentGlyph, SessionIndicator } from "~/components/SessionBits";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Button } from "~/components/ui/button";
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
import { sessionIdOf, useAppStore, type NodeData } from "~/state/store";

export function AppSidebar() {
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const stream = useAppStore((s) => s.stream);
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
      <SidebarFooter className="px-3 py-2">
        <p className="flex items-center gap-2 text-muted-foreground text-xs">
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
  const workspaces = useMemo(() => sortedWorkspaces(data), [data.workspaces]);
  const sessionsByWorkspace = useMemo(() => groupSessions(data), [data.sessions]);

  return (
    <SidebarGroup>
      <SidebarGroupLabel className="gap-2 pr-8">
        <ServerIcon />
        <span className="truncate">{data.node.title}</span>
        <span
          className={cn("size-1.5 shrink-0 rounded-full", online ? "bg-success" : "bg-muted-foreground/40")}
          title={online ? "在线" : data.node.error || "离线"}
        />
      </SidebarGroupLabel>
      <button
        type="button"
        className="absolute top-3.5 right-3 flex size-5 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-40"
        onClick={() => setAdding(true)}
        disabled={!online}
        aria-label="添加工作区"
        title="添加工作区"
      >
        <FolderPlusIcon className="size-3.5" />
      </button>
      <SidebarMenu>
        {workspaces.map((ws) => (
          <WorkspaceItem key={ws.name} nodeId={nodeId} workspace={ws} sessions={sessionsByWorkspace.get(ws.name) ?? []} />
        ))}
        {online && workspaces.length === 0 && (
          <li className="px-2 py-1.5 text-muted-foreground text-xs">还没有工作区，点右上角添加一个目录。</li>
        )}
        {!online && <li className="px-2 py-1.5 text-muted-foreground text-xs">{data.node.error || "离线"}</li>}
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

function WorkspaceItem({ nodeId, workspace, sessions }: { nodeId: string; workspace: Workspace; sessions: Session[] }) {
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
      {sessions.length > 0 && (
        <SidebarMenuSub>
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
