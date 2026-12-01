import { Link, useLocation, useNavigate, useParams } from "@tanstack/react-router";
import { BarChart3Icon, DownloadIcon, PlusIcon, ServerIcon, SquarePenIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { ImportNativeDialog } from "~/components/session/ImportNativeDialog";
import { useOpenSettings } from "~/components/settings/navigation";
import { NodeFolder } from "~/components/sidebar/NodeFolder";
import { SessionRow } from "~/components/sidebar/SessionRow";
import { SessionShelves } from "~/components/sidebar/SessionShelves";
import { SidebarFooter, useArchiveUndoShortcut } from "~/components/sidebar/SidebarFooter";
import { SidebarHeader } from "~/components/sidebar/SidebarHeader";
import { SidebarSearch } from "~/components/sidebar/SidebarSearch";
import { activitySessions, buildDelegationIndex, sidebarOrder } from "~/components/sidebar/model";
import { sidebarView, useSidebarView } from "~/components/sidebar/view";
import { Button } from "~/components/ui/button";
import { SidebarContent, useSidebar } from "~/components/ui/sidebar";
import { useCommand } from "~/lib/keybindings";
import { isUnseenCompletion, useSeenRevision } from "~/lib/seen";
import { getSetting, useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { sessionIdOf, useAppStore } from "~/state/store";

export function AppSidebar() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const live = useAppStore((s) => s.stream === "live");
  const sort = useSetting("sessionSort");
  const query = useSidebarView((s) => s.query);
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const seenRev = useSeenRevision();
  const pathname = useLocation({ select: (l) => l.pathname });
  const params = useParams({ strict: false });
  const openSettings = useOpenSettings();
  const [importOpen, setImportOpen] = useState(false);
  const trimmed = query.trim();

  const delegation = useMemo(() => buildDelegationIndex(nodes, nodeOrder, sort), [nodes, nodeOrder, sort]);
  const active = useMemo(() => {
    void seenRev;
    return activitySessions(nodes, nodeOrder, trimmed, isUnseenCompletion);
  }, [nodes, nodeOrder, trimmed, seenRev]);

  const onlineCount = nodeOrder.filter((id) => nodes[id]?.node.state === NodeState.ONLINE).length;

  // Target node/workspace for the quick "导入会话" sidebar action: active session's workspace, or first online workspace.
  const importTarget = useMemo(() => {
    if (params.node && params.session) {
      const n = nodes[params.node];
      const s = n?.sessions[`sessions/${params.session}`];
      const ws = s ? n?.workspaces[s.workspace] : undefined;
      if (n && ws && n.node.state === NodeState.ONLINE) {
        return { nodeId: params.node, workspaceName: ws.name, workspaceTitle: ws.title };
      }
    }
    for (const id of nodeOrder) {
      const n = nodes[id];
      if (!n || n.node.state !== NodeState.ONLINE) continue;
      const ws = Object.values(n.workspaces)[0];
      if (ws) return { nodeId: id, workspaceName: ws.name, workspaceTitle: ws.title };
    }
    return undefined;
  }, [nodes, nodeOrder, params.node, params.session]);

  useAwayOnNavigate();
  const navItemClass = (isActive = false) =>
    cn(
      "flex h-8 w-full cursor-pointer items-center gap-2.5 rounded-lg px-(--sidebar-row-content-inset) text-[13px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
      isActive
        ? "bg-sidebar-selected font-medium text-sidebar-foreground"
        : "text-sidebar-foreground/85 hover:bg-sidebar-accent hover:text-sidebar-foreground",
    );

  return (
    <>
      <SidebarHeader />
      {/* Codex App / CodexHost primary vertical navigation stack */}
      <nav aria-label="快捷导航" className="mx-2 mt-1 flex shrink-0 flex-col gap-0.5">
        <Link to="/" className={navItemClass(pathname === "/")}>
          <SquarePenIcon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span className="flex-1 truncate">新会话</span>
        </Link>
        {importTarget && (
          <button type="button" onClick={() => setImportOpen(true)} className={navItemClass(false)}>
            <DownloadIcon className="size-4 shrink-0 text-sidebar-muted-foreground" />
            <span className="flex-1 truncate text-left">导入会话</span>
          </button>
        )}
        <Link to="/usage" className={navItemClass(pathname === "/usage")}>
          <BarChart3Icon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span className="flex-1 truncate">用量统计</span>
        </Link>
        <button type="button" onClick={() => openSettings("machines")} className={navItemClass(false)}>
          <ServerIcon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span className="flex-1 truncate text-left">机器节点</span>
          {nodeOrder.length > 0 && (
            <span className="inline-flex items-center gap-1 text-[11px] text-sidebar-muted-foreground tabular-nums">
              <span className={cn("size-1.5 rounded-full", onlineCount > 0 ? "bg-success" : "bg-muted-foreground/40")} />
              {onlineCount}/{nodeOrder.length}
            </span>
          )}
        </button>
      </nav>
      <div className="mx-3 mt-2 border-sidebar-border/80 border-t" />
      <SidebarSearch value={query} onChange={sidebarView.search} activityCount={active.length} hasTree={delegation.nested.size > 0} />
      <SidebarContent className="gap-3 px-2 pt-0.5 pb-2">
        {activityOnly ? (
          <section className="flex flex-col gap-0.5" aria-label="活跃与待处理会话">
            {active.length === 0 ? (
              <p className="px-(--sidebar-row-content-inset) py-4 text-center text-muted-foreground text-xs">暂无运行中或待处理的会话</p>
            ) : (
              <ul className="flex flex-col gap-px">
                {active.map((p) => (
                  <SessionRow key={`${p.nodeId}/${p.session.name}`} nodeId={p.nodeId} session={p.session} place />
                ))}
              </ul>
            )}
          </section>
        ) : (
          <>
            <SessionShelves query={trimmed} delegation={delegation} />
            {nodeOrder.map((id) => (
              <NodeFolder key={id} nodeId={id} query={trimmed} delegation={delegation} />
            ))}
            {live && nodeOrder.length === 0 && (
              <section className="flex flex-col items-center gap-2 px-3 py-6 text-center" aria-label="还没有机器">
                <ServerIcon className="size-5 text-sidebar-muted-foreground" />
                <p className="font-medium text-sidebar-foreground text-sm">还没有机器</p>
                <p className="text-muted-foreground text-xs">添加一台运行节点程序的机器，就能在上面开工作区和会话。</p>
                <Button size="xs" variant="outline" className="mt-1" onClick={() => openSettings("machines")}>
                  <PlusIcon />
                  添加机器
                </Button>
              </section>
            )}
          </>
        )}
      </SidebarContent>
      <SidebarFooter />
      {importTarget && (
        <ImportNativeDialog
          open={importOpen}
          onOpenChange={setImportOpen}
          nodeId={importTarget.nodeId}
          workspaceName={importTarget.workspaceName}
          workspaceTitle={importTarget.workspaceTitle}
        />
      )}
    </>
  );
}

/**
 * On a phone the sidebar is a sheet over the page, mounted while it shows;
 * going anywhere from it, settings included, puts it away.
 */
function useAwayOnNavigate() {
  const { setOpenMobile } = useSidebar();
  const href = useLocation({ select: (l) => l.href });
  const shownAt = useRef(href);
  useEffect(() => {
    if (href !== shownAt.current) setOpenMobile(false);
  }, [href, setOpenMobile]);
}

/** Opens the new session page, starting from the place of the session on screen. */
export function useStartSession(): () => void {
  const navigate = useNavigate();
  const params = useParams({ strict: false });
  const workspace = useAppStore((s) =>
    params.node && params.session ? s.nodes[params.node]?.sessions[`sessions/${params.session}`]?.workspace : undefined,
  );
  return () => void navigate({ to: "/", search: workspace ? { node: params.node, workspace } : {} });
}

/**
 * Showing the sidebar, a new session, and walking the sessions in the
 * sidebar's order. It goes beside the sidebar, not in it: a narrow screen
 * mounts the sidebar only while it shows.
 */
export function SidebarCommands() {
  const { toggleSidebar } = useSidebar();
  const navigate = useNavigate();
  const params = useParams({ strict: false });
  const startSession = useStartSession();

  const step = (by: 1 | -1) => {
    const { nodes, nodeOrder } = useAppStore.getState();
    const order = sidebarOrder(nodes, nodeOrder, getSetting("sessionSort"), getSetting("runningShelf"), useSidebarView.getState());
    const at = order.findIndex((p) => p.nodeId === params.node && sessionIdOf(p.session.name) === params.session);
    const next = order[at === -1 ? (by === 1 ? 0 : order.length - 1) : at + by];
    if (next) void navigate({ to: "/s/$node/$session", params: { node: next.nodeId, session: sessionIdOf(next.session.name) } });
  };

  useCommand("sidebar.toggle", toggleSidebar);
  useCommand("session.new", startSession);
  useCommand("session.prev", () => step(-1));
  useCommand("session.next", () => step(1));
  useArchiveUndoShortcut();
  return null;
}
