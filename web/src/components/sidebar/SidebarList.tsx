import { CheckCheckIcon, PlusIcon, ServerIcon } from "lucide-react";
import { useMemo } from "react";

import { useOpenSettings } from "~/components/settings/navigation";
import { Button } from "~/components/ui/button";
import { SidebarContent } from "~/components/ui/sidebar";
import { isUnseenCompletion, markManySeen, useSeenRevision } from "~/lib/seen";
import { useSetting } from "~/lib/settings";
import { useAppStore } from "~/state/store";

import { activityGroups, buildDelegationIndex, sessionKey } from "./model";
import { NodeFolder } from "./NodeFolder";
import { SessionRow } from "./SessionRow";
import { SessionShelves } from "./SessionShelves";
import { useSidebarView } from "./view";

/** The sessions under the sidebar's header, as the view lists them. */
export function SidebarList() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const live = useAppStore((s) => s.stream === "live");
  const sort = useSetting("sessionSort");
  const trimmed = useSidebarView((s) => s.query).trim();
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const seenRev = useSeenRevision();
  const openSettings = useOpenSettings();

  const delegation = useMemo(() => buildDelegationIndex(nodes, nodeOrder, sort), [nodes, nodeOrder, sort]);
  const activity = useMemo(() => {
    void seenRev;
    return activityGroups(nodes, nodeOrder, trimmed, isUnseenCompletion);
  }, [nodes, nodeOrder, trimmed, seenRev]);
  const activityCount = activity.working.length + activity.completed.length;
  const markAllCompletedSeen = () => {
    markManySeen(activity.completed.map((p) => ({ nodeId: p.nodeId, sessionName: p.session.name, rev: p.session.rev })));
  };

  return (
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
                  <h2 className="text-sidebar-muted-foreground text-xs">工作中</h2>
                  <span className="text-[11px] text-sidebar-muted-foreground/80 tabular-nums">{activity.working.length}</span>
                </div>
                <ul className="flex flex-col">
                  {activity.working.map((p) => (
                    <SessionRow key={sessionKey(p.nodeId, p.session.name)} nodeId={p.nodeId} session={p.session} place />
                  ))}
                </ul>
              </section>
            )}
            {activity.working.length > 0 && activity.completed.length > 0 && (
              <div className="mx-2 border-sidebar-border/70 border-t" role="separator" />
            )}
            {activity.completed.length > 0 && (
              <section className="flex flex-col gap-0.5" aria-label="已完成">
                <div className="flex h-7 items-center gap-1.5 px-(--sidebar-row-content-inset)">
                  <h2 className="text-sidebar-muted-foreground text-xs">已完成</h2>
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
                <ul className="flex flex-col">
                  {activity.completed.map((p) => (
                    <SessionRow key={sessionKey(p.nodeId, p.session.name)} nodeId={p.nodeId} session={p.session} place />
                  ))}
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
  );
}
