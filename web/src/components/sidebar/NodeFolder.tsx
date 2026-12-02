import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useNavigate } from "@tanstack/react-router";
import { ChevronDownIcon, EllipsisIcon, FolderPlusIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { useMemo, useState } from "react";

import { NodeKind, NodeState } from "@molchuan/proto/hub/v1/node";

import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Hint } from "~/components/ui/hint";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import { formatBytes, formatClock } from "~/lib/format";
import { formatUptime, loadNote, percentOf, useNodeHealth } from "~/lib/health";
import { getSetting, useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { nodeFolderLists, type DelegationIndex } from "./model";
import { WorkspaceFolder } from "./WorkspaceFolder";

/** A machine with its workspaces; with a query, only the workspaces holding matches, and nothing when none do. */
export function NodeFolder({ nodeId, query, delegation }: { nodeId: string; query: string; delegation: DelegationIndex }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const [adding, setAdding] = useState(false);
  const [folded, setFolded] = useState(false);
  const navigate = useNavigate();
  const online = data.node.state === NodeState.ONLINE;
  const connecting = data.node.state === NodeState.CONNECTING;
  const health = useNodeHealth(nodeId, online);
  const memPct = health ? percentOf(health.memUsedBytes, health.memTotalBytes) : 0;
  const healthTooltip = health
    ? `CPU ${Math.round(health.cpuPercent)}% · 内存 ${memPct}% (${formatBytes(Number(health.memUsedBytes))}/${formatBytes(Number(health.memTotalBytes))}) · 磁盘 ${percentOf(health.diskUsedBytes, health.diskTotalBytes)}%${loadNote(data.node, health)} · 运行 ${formatUptime(health.uptimeSeconds)}`
    : undefined;
  const sort = useSetting("sessionSort");
  const { workspaces, sessions, terminals, shown } = useMemo(
    () => nodeFolderLists(nodeId, data, sort, query, delegation.nested),
    [nodeId, data, sort, query, delegation.nested],
  );

  const open = query !== "" || !folded;
  if (query && shown.length === 0) return null;

  return (
    <section className="group/node-folder flex flex-col gap-0.5">
      <div className="relative flex h-7 items-center gap-1.5 rounded-lg px-(--sidebar-row-content-inset) text-sidebar-muted-foreground text-xs transition-colors hover:bg-sidebar-accent/60">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setFolded((f) => !f)}
          className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left outline-none"
          title={healthTooltip || (online ? data.node.transport : data.node.error || "离线")}
        >
          {connecting ? (
            <Spinner className="size-3 shrink-0" />
          ) : (
            <span className={cn("size-1.5 shrink-0 rounded-full", online ? "bg-success" : "bg-muted-foreground/40")} />
          )}
          <span className="min-w-0 flex-1 truncate font-medium text-[12px] text-sidebar-muted-foreground">
            {data.node.title}
          </span>
          <ChevronDownIcon className={cn("size-3 shrink-0 opacity-50 transition-transform", !open && "-rotate-90")} />
        </button>
        {online && health && health.memTotalBytes > 0n && (
          <span
            title={healthTooltip}
            className="shrink-0 font-mono text-[10px] text-sidebar-muted-foreground/70 tabular-nums group-focus-within/node-folder:hidden group-hover/node-folder:hidden pointer-coarse:hidden"
          >
            {Math.round(health.cpuPercent)}%·{memPct}%
          </span>
        )}
        <span className="flex items-center gap-0.5 opacity-0 focus-within:opacity-100 group-hover/node-folder:opacity-100 pointer-coarse:opacity-100">
          <Hint label="添加工作区">
            <Button variant="ghost" size="icon-xs" onClick={() => setAdding(true)} disabled={!online} aria-label="添加工作区">
              <FolderPlusIcon />
            </Button>
          </Hint>
          {nodeId !== "local" && (
            <NodeMenu nodeId={nodeId} title={data.node.title} isReverse={data.node.kind === NodeKind.REVERSE} />
          )}
        </span>
      </div>
      {open && (
        <>
          <ul className="flex flex-col gap-0.5">
            {shown.map((ws) => (
              <WorkspaceFolder
                key={ws.name}
                nodeId={nodeId}
                workspace={ws}
                sessions={sessions.get(ws.name) ?? []}
                terminals={terminals.get(ws.name) ?? []}
                delegation={delegation}
                searching={query !== ""}
              />
            ))}
          </ul>
          {online && workspaces.length === 0 && (
            <button
              type="button"
              onClick={() => setAdding(true)}
              className="mx-1 flex h-7 cursor-pointer items-center gap-1.5 rounded-lg px-2 text-sidebar-muted-foreground/80 text-xs transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground"
            >
              <PlusIcon className="size-3.5 shrink-0" />
              <span>添加工作区目录</span>
            </button>
          )}
          {connecting && !query && <p className="px-(--sidebar-row-content-inset) py-1 text-muted-foreground text-xs">{data.node.phase}…</p>}
          {data.node.state === NodeState.OFFLINE && !query && (
            <p
              className={cn(
                "break-words px-(--sidebar-row-content-inset) py-1 text-xs",
                data.node.error ? "text-destructive-foreground" : "text-muted-foreground",
              )}
            >
              {data.node.error ||
                (data.node.lastSeenTime ? `离线 · 上次在线于 ${formatClock(timestampDate(data.node.lastSeenTime))}` : "离线")}
            </p>
          )}
        </>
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

function NodeMenu({ nodeId, title, isReverse }: { nodeId: string; title: string; isReverse: boolean }) {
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
          onClick={async () => {
            const yes =
              !getSetting("confirmDelete") ||
              (await confirm({
                title: `移除「${title}」？`,
                description: isReverse
                  ? "将吊销该节点的连接密钥并立即断开连接；机器上的节点程序和会话会保留，之后可重新 join 接入。"
                  : "机器上的节点程序和会话会保留，之后可以重新添加。",
                action: "移除",
                destructive: true,
              }));
            if (yes) void attempt("无法移除机器", () => hub.nodes.removeNode({ name: `nodes/${nodeId}` }));
          }}
        >
          <Trash2Icon />
          移除机器
        </MenuItem>
      </MenuPopup>
    </Menu>
  );
}
