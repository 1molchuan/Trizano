import { useLocation, useNavigate, useParams } from "@tanstack/react-router";
import { useEffect, useMemo, useRef } from "react";

import { NodeFolder } from "~/components/sidebar/NodeFolder";
import { SessionRow } from "~/components/sidebar/SessionRow";
import { SessionShelves } from "~/components/sidebar/SessionShelves";
import { SidebarFooter } from "~/components/sidebar/SidebarFooter";
import { SidebarHeader } from "~/components/sidebar/SidebarHeader";
import { SidebarSearch } from "~/components/sidebar/SidebarSearch";
import { activitySessions, buildDelegationIndex, sidebarOrder } from "~/components/sidebar/model";
import { sidebarView, useSidebarView } from "~/components/sidebar/view";
import { SidebarContent, useSidebar } from "~/components/ui/sidebar";
import { useCommand } from "~/lib/keybindings";
import { isUnseenCompletion, useSeenRevision } from "~/lib/seen";
import { getSetting, useSetting } from "~/lib/settings";
import { sessionIdOf, useAppStore } from "~/state/store";

export function AppSidebar() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const sort = useSetting("sessionSort");
  const query = useSidebarView((s) => s.query);
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const seenRev = useSeenRevision();
  const trimmed = query.trim();

  const delegation = useMemo(() => buildDelegationIndex(nodes, nodeOrder, sort), [nodes, nodeOrder, sort]);
  const active = useMemo(() => {
    void seenRev;
    return activitySessions(nodes, nodeOrder, trimmed, isUnseenCompletion);
  }, [nodes, nodeOrder, trimmed, seenRev]);

  useAwayOnNavigate();
  return (
    <>
      <SidebarHeader />
      <SidebarSearch value={query} onChange={sidebarView.search} activityCount={active.length} hasTree={delegation.nested.size > 0} />
      <SidebarContent className="gap-4 px-2 pt-1 pb-2">
        {activityOnly ? (
          <section className="flex flex-col gap-0.5" aria-label="活跃与待处理会话">
            <h2 className="flex h-8 items-center justify-between px-(--sidebar-row-content-inset) font-medium text-muted-foreground text-xs uppercase tracking-wide">
              <span>活跃与待处理</span>
              <span className="tabular-nums">{active.length}</span>
            </h2>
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
  return null;
}
