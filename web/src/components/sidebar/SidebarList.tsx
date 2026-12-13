import { useLocation } from "@tanstack/react-router";
import { PlusIcon, ServerIcon } from "lucide-react";
import { useEffect, useMemo } from "react";

import { useOpenSettings } from "~/components/settings/navigation";
import { Button } from "~/components/ui/button";
import { SidebarContent } from "~/components/ui/sidebar";
import { isUnseenCompletion, useSeenRevision } from "~/lib/seen";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { useFocusedContent } from "~/state/split";
import { useAppStore } from "~/state/store";

import { buildSidebar, holdOrder } from "./model";
import { NodeFolder } from "./NodeFolder";
import { SessionGroupSection } from "./SessionGroupSection";
import { SessionShelves } from "./SessionShelves";
import { filtersActive, useSidebarView } from "./view";
import { WorkspaceFolder } from "./WorkspaceFolder";

/** The sessions under the sidebar's header, as the active grouping and filters list them. */
export function SidebarList() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const live = useAppStore((s) => s.stream === "live");
  const sessionSort = useSetting("sessionSort");
  const sidebarGroup = useSetting("sidebarGroup");
  const hideChildSessions = useSetting("hideChildSessions");
  const sidebarShowChildren = useSetting("sidebarShowChildren");
  const extraChildren = useSidebarView((s) => s.extraChildren);
  const order = useSidebarView((s) => s.order);
  useEffect(() => () => useSidebarView.setState({ order: undefined }), []);
  const folded = useSidebarView((s) => s.folded);
  const more = useSidebarView((s) => s.more);
  const expandedParents = useSidebarView((s) => s.expandedParents);
  const nodeFolded = useSidebarView((s) => s.nodeFolded);
  const listShut = useSidebarView((s) => s.listShut);
  const hiddenStatuses = useSidebarView((s) => s.hiddenStatuses);
  const hiddenAgents = useSidebarView((s) => s.hiddenAgents);
  const hiddenNodes = useSidebarView((s) => s.hiddenNodes);
  const showArchived = useSidebarView((s) => s.showArchived);
  const seenRev = useSeenRevision();
  const openSettings = useOpenSettings();

  const pathname = useLocation({ select: (l) => l.pathname });
  const inStage = pathname === "/" || pathname.startsWith("/s/");
  const focusedContent = useFocusedContent();
  const focusedNodeId = inStage && focusedContent.kind === "session" ? focusedContent.nodeId : undefined;
  const focusedSessionName = inStage && focusedContent.kind === "session" ? focusedContent.sessionName : undefined;

  const view = useMemo(
    () => ({ order, folded, more, expandedParents, extraChildren, nodeFolded, listShut, hiddenStatuses, hiddenAgents, hiddenNodes, showArchived }),
    [order, folded, more, expandedParents, extraChildren, nodeFolded, listShut, hiddenStatuses, hiddenAgents, hiddenNodes, showArchived],
  );
  const model = useMemo(() => {
    void seenRev;
    return buildSidebar({
      nodes,
      nodeOrder,
      settings: { sessionSort, sidebarGroup, hideChildSessions, sidebarShowChildren },
      view,
      focused: focusedNodeId && focusedSessionName ? { nodeId: focusedNodeId, sessionName: focusedSessionName } : undefined,
      isUnread: isUnseenCompletion,
      now: Date.now(),
    });
  }, [nodes, nodeOrder, sessionSort, sidebarGroup, hideChildSessions, sidebarShowChildren, view, focusedNodeId, focusedSessionName, seenRev]);

  const bodyEmpty =
    model.body.kind === "machine"
      ? model.body.nodes.length === 0
      : model.body.kind === "workspace"
        ? model.body.folders.length === 0
        : model.body.groups.length === 0;

  return (
    <SidebarContent
      onPointerEnter={(event) => {
        if (event.pointerType === "mouse") {
          useSidebarView.setState({ order: holdOrder(nodes, nodeOrder, sessionSort, isUnseenCompletion) });
        }
      }}
      onPointerLeave={() => useSidebarView.setState({ order: undefined })}
      className={cn(
        "gap-3 px-2 pt-0.5 pb-2 transition-opacity duration-200",
        model.shut && "pointer-events-none opacity-0",
      )}
      aria-hidden={model.shut || undefined}
    >
      <SessionShelves pinned={model.pinned} />
      {model.body.kind === "machine" && model.body.nodes.map((section) => <NodeFolder key={section.nodeId} section={section} />)}
      {model.body.kind === "workspace" && model.body.folders.length > 0 && (
        <section className="flex flex-col">
          <ul className="flex flex-col">
            {model.body.folders.map((folder) => (
              <WorkspaceFolder key={folder.key} folder={folder} />
            ))}
          </ul>
        </section>
      )}
      {(model.body.kind === "time" || model.body.kind === "status") &&
        model.body.groups.map((group) => <SessionGroupSection key={group.key} group={group} />)}
      {live && nodeOrder.length === 0 ? (
        <section className="flex flex-col items-center gap-2 px-3 py-6 text-center" aria-label="还没有机器">
          <ServerIcon className="size-5 text-sidebar-muted-foreground" />
          <p className="font-medium text-sidebar-foreground text-sm">还没有机器</p>
          <p className="text-muted-foreground text-xs">添加一台运行节点程序的机器，就能在上面开工作区和会话。</p>
          <Button size="xs" variant="outline" className="mt-1" onClick={() => openSettings("machines")}>
            <PlusIcon />
            添加机器
          </Button>
        </section>
      ) : (
        nodeOrder.length > 0 &&
        model.pinned.length === 0 &&
        bodyEmpty && (
          <p className="px-(--sidebar-row-content-inset) py-4 text-center text-muted-foreground text-xs">
            {filtersActive(view) ? "没有符合筛选条件的会话" : "暂无会话"}
          </p>
        )
      )}
    </SidebarContent>
  );
}
