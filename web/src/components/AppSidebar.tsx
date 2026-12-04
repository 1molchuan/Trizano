import { Link, useLocation, useNavigate } from "@tanstack/react-router";
import { BarChart3Icon, CheckCheckIcon, PlusIcon, ServerIcon, SquarePenIcon } from "lucide-react";
import { useEffect, useMemo, useRef } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { useOpenSettings } from "~/components/settings/navigation";
import { NodeFolder } from "~/components/sidebar/NodeFolder";
import { SessionRow } from "~/components/sidebar/SessionRow";
import { SessionShelves } from "~/components/sidebar/SessionShelves";
import { SidebarFooter, useArchiveUndoShortcut } from "~/components/sidebar/SidebarFooter";
import { SidebarHeader } from "~/components/sidebar/SidebarHeader";
import { SidebarSearch } from "~/components/sidebar/SidebarSearch";
import { activityGroups, buildDelegationIndex, sessionKey, sidebarOrder, subtreeStats } from "~/components/sidebar/model";
import { sidebarView, useSidebarView } from "~/components/sidebar/view";
import { Button } from "~/components/ui/button";
import { SidebarContent, useSidebar } from "~/components/ui/sidebar";
import { useCommand } from "~/lib/keybindings";
import { isUnseenCompletion, markManySeen, useSeenRevision } from "~/lib/seen";
import { getSetting, useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { focusedLeaf, useFocusedContent, useSplitSession } from "~/state/split";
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
  const openSettings = useOpenSettings();
  const trimmed = query.trim();

  const delegation = useMemo(() => buildDelegationIndex(nodes, nodeOrder, sort), [nodes, nodeOrder, sort]);
  const activity = useMemo(() => {
    void seenRev;
    return activityGroups(nodes, nodeOrder, trimmed, isUnseenCompletion);
  }, [nodes, nodeOrder, trimmed, seenRev]);
  const activityCount = activity.working.length + activity.completed.length;

  const markAllCompletedSeen = () => {
    markManySeen(activity.completed.map((p) => ({ nodeId: p.nodeId, sessionName: p.session.name, rev: p.session.rev })));
  };

  const onlineCount = nodeOrder.filter((id) => nodes[id]?.node.state === NodeState.ONLINE).length;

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
        <Link to="/usage" className={navItemClass(pathname === "/usage")}>
          <BarChart3Icon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span className="flex-1 truncate">用量统计</span>
        </Link>
        <Link to="/machines" className={navItemClass(pathname === "/machines")}>
          <ServerIcon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span className="flex-1 truncate">机器节点</span>
          {nodeOrder.length > 0 && (
            <span className="inline-flex items-center gap-1 text-[11px] text-sidebar-muted-foreground tabular-nums">
              <span className={cn("size-1.5 rounded-full", onlineCount > 0 ? "bg-success" : "bg-muted-foreground/40")} />
              {onlineCount}/{nodeOrder.length}
            </span>
          )}
        </Link>
      </nav>
      <div className="mx-3 mt-2 border-sidebar-border/80 border-t" />
      <SidebarSearch
        value={query}
        onChange={sidebarView.search}
        activityCount={activityCount}
        completedCount={activity.completed.length}
        onMarkAllRead={markAllCompletedSeen}
      />
      <SidebarContent className="gap-3 px-2 pt-0.5 pb-2">
        {activityOnly ? (
          activityCount === 0 ? (
            <section className="flex flex-col gap-0.5" aria-label="活跃与待处理会话">
              <p className="px-(--sidebar-row-content-inset) py-4 text-center text-muted-foreground text-xs">暂无运行中或待处理的会话</p>
            </section>
          ) : (
            <>
              {activity.working.length > 0 && (
                <section className="flex flex-col gap-0.5" aria-label="工作中">
                  <div className="flex h-7 items-center gap-1.5 px-(--sidebar-row-content-inset)">
                    <span className="size-1.5 shrink-0 rounded-full bg-sky-500 dark:bg-sky-300/80" aria-hidden />
                    <h2 className="font-medium text-sidebar-muted-foreground text-xs">工作中</h2>
                    <span className="text-[11px] text-sidebar-muted-foreground/80 tabular-nums">{activity.working.length}</span>
                  </div>
                  <ul className="flex flex-col gap-px">
                    {activity.working.map((p) => {
                      const key = sessionKey(p.nodeId, p.session.name);
                      return (
                        <SessionRow
                          key={key}
                          nodeId={p.nodeId}
                          session={p.session}
                          place
                          showRole
                          roleChildCount={subtreeStats(key, delegation).total}
                        />
                      );
                    })}
                  </ul>
                </section>
              )}
              {activity.working.length > 0 && activity.completed.length > 0 && (
                <div className="mx-2 border-sidebar-border/70 border-t" role="separator" />
              )}
              {activity.completed.length > 0 && (
                <section className="flex flex-col gap-0.5" aria-label="已完成">
                  <div className="flex h-7 items-center gap-1.5 px-(--sidebar-row-content-inset)">
                    <span className="size-1.5 shrink-0 rounded-full bg-emerald-500 dark:bg-emerald-300/90" aria-hidden />
                    <h2 className="font-medium text-sidebar-muted-foreground text-xs">已完成</h2>
                    <span className="text-[11px] text-sidebar-muted-foreground/80 tabular-nums">{activity.completed.length}</span>
                    <button
                      type="button"
                      onClick={markAllCompletedSeen}
                      className="ms-auto inline-flex h-6 cursor-pointer items-center gap-1 rounded-md px-1.5 text-[11px] text-sidebar-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <CheckCheckIcon className="size-3 shrink-0" />
                      <span>一键已读</span>
                    </button>
                  </div>
                  <ul className="flex flex-col gap-px">
                    {activity.completed.map((p) => {
                      const key = sessionKey(p.nodeId, p.session.name);
                      return (
                        <SessionRow
                          key={key}
                          nodeId={p.nodeId}
                          session={p.session}
                          place
                          showRole
                          roleChildCount={subtreeStats(key, delegation).total}
                        />
                      );
                    })}
                  </ul>
                </section>
              )}
            </>
          )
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

/** Opens the new session page, starting from the place of the focused session on screen. */
export function useStartSession(): () => void {
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });
  const inStage = pathname === "/" || pathname.startsWith("/s/");
  const focused = useFocusedContent();
  const nodeId = inStage && focused.kind === "session" ? focused.nodeId : undefined;
  const sessionName = inStage && focused.kind === "session" ? focused.sessionName : undefined;
  const workspace = useAppStore((s) => (nodeId && sessionName ? s.nodes[nodeId]?.sessions[sessionName]?.workspace : undefined));
  return () => void navigate({ to: "/", search: nodeId && workspace ? { node: nodeId, workspace } : {} });
}

/**
 * Showing the sidebar, a new session, and walking the sessions in the
 * sidebar's order. It goes beside the sidebar, not in it: a narrow screen
 * mounts the sidebar only while it shows.
 */
export function SidebarCommands() {
  const { toggleSidebar } = useSidebar();
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });
  const inStage = pathname === "/" || pathname.startsWith("/s/");
  const startSession = useStartSession();

  const step = (by: 1 | -1) => {
    const { nodes, nodeOrder } = useAppStore.getState();
    const order = sidebarOrder(
      nodes,
      nodeOrder,
      getSetting("sessionSort"),
      getSetting("runningShelf"),
      useSidebarView.getState(),
      getSetting("hideChildSessions"),
    );
    const cur = inStage ? focusedLeaf(useSplitSession.getState()).content : undefined;
    const at = cur?.kind === "session" ? order.findIndex((p) => p.nodeId === cur.nodeId && p.session.name === cur.sessionName) : -1;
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
