import { useNavigate } from "@tanstack/react-router";
import { EllipsisIcon, FolderPlusIcon, Trash2Icon } from "lucide-react";
import { useMemo, useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Hint } from "~/components/ui/hint";
import { Button } from "~/components/ui/button";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { useAppStore, type NodeData } from "~/state/store";
import { attempt } from "~/state/toast";

import { WorkspaceFolder } from "./WorkspaceFolder";

/** A machine with its workspaces; with a query, only the workspaces holding matching sessions. */
export function NodeFolder({ nodeId, query }: { nodeId: string; query: string }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const [adding, setAdding] = useState(false);
  const navigate = useNavigate();
  const online = data.node.state === NodeState.ONLINE;
  const connecting = data.node.state === NodeState.CONNECTING;
  const workspaces = useMemo(() => sortedWorkspaces(data), [data.workspaces]);
  const sessions = useMemo(() => groupByWorkspace(recentFirst(Object.values(data.sessions)), query), [data.sessions, query]);
  const terminals = useMemo(
    () => groupByWorkspace(Object.values(data.terminals).filter((t) => t.agent !== ""), query),
    [data.terminals, query],
  );
  const shown = query ? workspaces.filter((ws) => sessions.has(ws.name) || terminals.has(ws.name)) : workspaces;

  return (
    <section className="group/node-folder flex flex-col gap-0.5">
      <div className="relative flex h-8 items-center gap-2.5 rounded-(--control-radius) px-(--sidebar-row-content-inset) font-medium text-muted-foreground text-xs uppercase tracking-wide">
        {connecting ? (
          <Spinner className="size-3 shrink-0" />
        ) : (
          <span className={cn("size-1.5 shrink-0 rounded-full", online ? "bg-success" : "bg-muted-foreground/40")} />
        )}
        <span className="min-w-0 flex-1 truncate" title={online ? data.node.transport : data.node.error || "离线"}>
          {data.node.title}
        </span>
        <span className="flex items-center gap-0.5 opacity-0 focus-within:opacity-100 group-hover/node-folder:opacity-100 pointer-coarse:opacity-100">
          <Hint label="添加工作区">
            <Button variant="ghost" size="icon-xs" onClick={() => setAdding(true)} disabled={!online} aria-label="添加工作区">
              <FolderPlusIcon />
            </Button>
          </Hint>
          {nodeId !== "local" && <NodeMenu nodeId={nodeId} title={data.node.title} />}
        </span>
      </div>
      <ul className="flex flex-col gap-0.5">
        {shown.map((ws) => (
          <WorkspaceFolder
            key={ws.name}
            nodeId={nodeId}
            workspace={ws}
            sessions={sessions.get(ws.name) ?? []}
            terminals={terminals.get(ws.name) ?? []}
            searching={query !== ""}
          />
        ))}
      </ul>
      {online && workspaces.length === 0 && (
        <p className="px-(--sidebar-row-content-inset) py-1.5 text-muted-foreground text-xs">还没有工作区，点右上角添加一个目录。</p>
      )}
      {connecting && <p className="px-(--sidebar-row-content-inset) py-1.5 text-muted-foreground text-xs">{data.node.phase}…</p>}
      {data.node.state === NodeState.OFFLINE && (
        <p className="break-words px-(--sidebar-row-content-inset) py-1.5 text-destructive-foreground text-xs">{data.node.error || "离线"}</p>
      )}
      <WorkspaceDialog
        nodeId={nodeId}
        nodeTitle={data.node.title}
        open={adding}
        onOpenChange={setAdding}
        onCreated={(workspace) => void navigate({ to: "/", search: { node: nodeId, workspace } })}
      />
    </section>
  );
}

function NodeMenu({ nodeId, title }: { nodeId: string; title: string }) {
  return (
    <Menu>
      <Hint label="机器设置">
        <MenuTrigger render={<Button variant="ghost" size="icon-xs" aria-label="机器设置" />}>
          <EllipsisIcon />
        </MenuTrigger>
      </Hint>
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

function sortedWorkspaces(data: NodeData): Workspace[] {
  return Object.values(data.workspaces).sort((a, b) => Number((a.createTime?.seconds ?? 0n) - (b.createTime?.seconds ?? 0n)));
}

function recentFirst(sessions: Session[]): Session[] {
  return sessions.sort((a, b) => Number((b.updateTime?.seconds ?? 0n) - (a.updateTime?.seconds ?? 0n)));
}

/** Sessions or terminals by workspace, keeping their order; only those whose title holds query. */
function groupByWorkspace<T extends Session | Terminal>(list: T[], query: string): Map<string, T[]> {
  const needle = query.toLowerCase();
  const groups = new Map<string, T[]>();
  for (const x of list) {
    if (!x.title.toLowerCase().includes(needle)) continue;
    groups.set(x.workspace, [...(groups.get(x.workspace) ?? []), x]);
  }
  return groups;
}
