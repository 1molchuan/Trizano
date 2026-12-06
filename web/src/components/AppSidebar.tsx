import { Link, useLocation, useNavigate } from "@tanstack/react-router";
import { BarChart3Icon, ServerIcon, SquarePenIcon } from "lucide-react";
import { useEffect, useMemo, useRef } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";

import { SidebarFooter, useArchiveUndoShortcut } from "~/components/sidebar/SidebarFooter";
import { SidebarHeader } from "~/components/sidebar/SidebarHeader";
import { SidebarList } from "~/components/sidebar/SidebarList";
import { SidebarSearch } from "~/components/sidebar/SidebarSearch";
import { activityGroups, sidebarOrder } from "~/components/sidebar/model";
import { sidebarView, useSidebarView } from "~/components/sidebar/view";
import { useSidebar } from "~/components/ui/sidebar";
import { useCommand } from "~/lib/keybindings";
import { isUnseenCompletion, markManySeen, useSeenRevision } from "~/lib/seen";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { focusedLeaf, useFocusedContent, useSplitSession } from "~/state/split";
import { sessionIdOf, useAppStore } from "~/state/store";

export function AppSidebar() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const query = useSidebarView((s) => s.query);
  const seenRev = useSeenRevision();
  const pathname = useLocation({ select: (l) => l.pathname });
  const trimmed = query.trim();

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
      "flex h-8 w-full cursor-pointer items-center gap-2 rounded-lg px-(--sidebar-row-content-inset) text-[13px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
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
          {onlineCount < nodeOrder.length && (
            <span className="text-[11px] text-sidebar-muted-foreground tabular-nums" title={`${nodeOrder.length - onlineCount} 台离线`}>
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
      <SidebarList />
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
    const cur = inStage ? focusedLeaf(useSplitSession.getState()).content : undefined;
    const focused = cur?.kind === "session" ? { nodeId: cur.nodeId, sessionName: cur.sessionName } : undefined;
    const order = sidebarOrder({
      nodes,
      nodeOrder,
      settings: {
        sessionSort: getSetting("sessionSort"),
        sidebarGroup: getSetting("sidebarGroup"),
        hideChildSessions: getSetting("hideChildSessions"),
      },
      view: useSidebarView.getState(),
      focused,
      isUnread: isUnseenCompletion,
      now: Date.now(),
    });
    const at = focused ? order.findIndex((p) => p.nodeId === focused.nodeId && p.session.name === focused.sessionName) : -1;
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
