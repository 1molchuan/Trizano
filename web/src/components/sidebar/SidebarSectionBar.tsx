import { useNavigate } from "@tanstack/react-router";
import {
  ChevronDownIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  CircleDotIcon,
  ClockIcon,
  MessageSquareIcon,
  FolderIcon,
  FolderPlusIcon,
  GitBranchIcon,
  LayersIcon,
  ListFilterIcon,
  ListTreeIcon,
  LoaderCircleIcon,
  MonitorIcon,
  PlusIcon,
  ServerIcon,
  type LucideIcon,
} from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";

import { AddWorkspaceDialog } from "~/components/AddWorkspaceDialog";
import { AgentIcon } from "~/components/AgentIcon";
import { Hint } from "~/components/ui/hint";
import {
  Menu,
  MenuCheckboxItem,
  MenuGroup,
  MenuGroupLabel,
  MenuItem,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuSub,
  MenuSubPopup,
  MenuSubTrigger,
  MenuTrigger,
} from "~/components/ui/menu";
import { agentLabel, agentRank } from "~/lib/rateLimits";
import { isUnseenCompletion, markManySeen, useSeenRevision } from "~/lib/seen";
import { setSetting, useSetting, type DeviceSettings } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";

import { allSessions, type SessionSort, type StatusCat } from "./model";
import { filtersActive, folderKey, sidebarView, useSidebarView } from "./view";

type SidebarGroup = DeviceSettings["sidebarGroup"];

const GROUPINGS: { id: SidebarGroup; label: string; icon: LucideIcon }[] = [
  { id: "machine", label: "机器", icon: ServerIcon },
  { id: "workspace", label: "工作区", icon: FolderIcon },
  { id: "time", label: "时间", icon: ClockIcon },
  { id: "status", label: "状态", icon: LayersIcon },
];

const SORTS: { id: SessionSort; label: string; icon: LucideIcon }[] = [
  { id: "activity", label: "最近活跃", icon: ClockIcon },
  { id: "created", label: "创建时间", icon: PlusIcon },
  { id: "prompt", label: "最近发消息", icon: MessageSquareIcon },
];

const STATUS_CATS: { id: StatusCat; label: string; icon: LucideIcon }[] = [
  { id: "attn", label: "需要处理", icon: CircleAlertIcon },
  { id: "working", label: "工作中", icon: LoaderCircleIcon },
  { id: "unread", label: "未读", icon: CircleDotIcon },
  { id: "idle", label: "空闲", icon: CircleCheckIcon },
];

type Detail = "sidebarShowTime" | "sidebarShowWorkspace" | "sidebarShowMachine" | "sidebarShowBranch";

const DETAILS: { setting: Detail; label: string; icon: LucideIcon }[] = [
  { setting: "sidebarShowWorkspace", label: "工作区", icon: FolderIcon },
  { setting: "sidebarShowMachine", label: "机器", icon: ServerIcon },
  { setting: "sidebarShowBranch", label: "分支", icon: GitBranchIcon },
];

/** Section header above the session list: grouping label (folds the whole list), layered filter menu, and add-workspace action. */
export function SidebarSectionBar() {
  const navigate = useNavigate();
  const [adding, setAdding] = useState(false);
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const view = useSidebarView();
  const seenRev = useSeenRevision();

  const group = useSetting("sidebarGroup");
  const sort = useSetting("sessionSort");
  const hideChildSessions = useSetting("hideChildSessions");

  const groupLabel = GROUPINGS.find((g) => g.id === group)!.label;
  const hasFilters = filtersActive(view);

  const folders = useMemo(
    () => nodeOrder.flatMap((id) => Object.keys(nodes[id]!.workspaces).map((ws) => folderKey(id, ws))),
    [nodes, nodeOrder],
  );
  const allFolded = folders.length > 0 && folders.every((k) => view.folded[k]);

  const agents = useMemo(() => {
    const seen = new Set<string>();
    for (const id of nodeOrder) {
      for (const s of Object.values(nodes[id]!.sessions)) {
        if (!s.sideSessionOf) seen.add(s.agent);
      }
    }
    return [...seen].sort((a, b) => agentRank(a) - agentRank(b) || a.localeCompare(b));
  }, [nodes, nodeOrder]);

  const unread = useMemo(() => {
    void seenRev;
    return allSessions(nodes, nodeOrder).filter((p) => !p.session.attention && isUnseenCompletion(p.nodeId, p.session));
  }, [nodes, nodeOrder, seenRev]);

  const iconBtnClass =
    "relative flex size-6.5 cursor-pointer items-center justify-center rounded-md text-sidebar-muted-foreground outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-foreground";

  return (
    <div className="group/sec-bar mx-2 mt-2 mb-0.5 flex h-7 shrink-0 items-center ps-(--sidebar-row-content-inset) pe-1">
      <button
        type="button"
        aria-expanded={!view.listShut}
        onClick={sidebarView.toggleListShut}
        className="inline-flex h-6 cursor-pointer items-center gap-0.5 rounded-md text-sidebar-muted-foreground text-xs outline-none transition-colors hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span>{groupLabel}</span>
        <ChevronDownIcon
          className={cn(
            "size-3 shrink-0 transition",
            view.listShut ? "-rotate-90" : "opacity-0 group-has-focus-visible/sec-bar:opacity-100 group-hover/sec-bar:opacity-100",
          )}
        />
      </button>
      <div className="ms-auto flex items-center gap-0.5">
        <Menu>
          <Hint label="筛选与分组">
            <MenuTrigger aria-label="筛选与分组" className={iconBtnClass}>
              <ListFilterIcon className="size-3.5" />
              {hasFilters && <span className="absolute top-0.75 right-0.75 size-1.5 rounded-full bg-clay" />}
            </MenuTrigger>
          </Hint>
          <MenuPopup align="start" className="w-50">
            <MenuSub>
              <MenuSubTrigger>
                <span className="flex-1">分组</span>
                <span className="text-muted-foreground text-xs">{groupLabel}</span>
              </MenuSubTrigger>
              <MenuSubPopup className="w-40">
                <MenuRadioGroup value={group} onValueChange={(v) => setSetting("sidebarGroup", v as SidebarGroup)}>
                  {GROUPINGS.map(({ id, label, icon: Icon }) => (
                    <MenuRadioItem key={id} value={id} closeOnClick={false}>
                      <IconLabel icon={Icon}>{label}</IconLabel>
                    </MenuRadioItem>
                  ))}
                </MenuRadioGroup>
              </MenuSubPopup>
            </MenuSub>
            <MenuSub>
              <MenuSubTrigger>排序</MenuSubTrigger>
              <MenuSubPopup className="w-40">
                <MenuRadioGroup value={sort} onValueChange={(v) => setSetting("sessionSort", v as SessionSort)}>
                  {SORTS.map(({ id, label, icon: Icon }) => (
                    <MenuRadioItem key={id} value={id} closeOnClick={false}>
                      <IconLabel icon={Icon}>{label}</IconLabel>
                    </MenuRadioItem>
                  ))}
                </MenuRadioGroup>
              </MenuSubPopup>
            </MenuSub>
            <MenuSub>
              <MenuSubTrigger>显示</MenuSubTrigger>
              <MenuSubPopup className="w-40">
                <MenuCheckboxItem checked={!hideChildSessions} onCheckedChange={(v) => setSetting("hideChildSessions", !v)}>
                  <IconLabel icon={ListTreeIcon}>子会话</IconLabel>
                </MenuCheckboxItem>
                <ShowItem setting="sidebarShowTime" label="时间" icon={ClockIcon} />
                <MenuSeparator />
                {DETAILS.map((d) => (
                  <ShowItem key={d.setting} {...d} />
                ))}
              </MenuSubPopup>
            </MenuSub>
            <MenuGroup>
              <MenuGroupLabel className="flex items-center">
                <span>筛选</span>
                {hasFilters && (
                  <button
                    type="button"
                    onClick={sidebarView.resetFilters}
                    className="ms-auto cursor-pointer font-normal text-clay text-xs hover:underline"
                  >
                    重置
                  </button>
                )}
              </MenuGroupLabel>
              <MenuSub>
                <MenuSubTrigger>状态</MenuSubTrigger>
                <MenuSubPopup className="w-40">
                  {STATUS_CATS.map(({ id, label, icon: Icon }) => (
                    <MenuCheckboxItem
                      key={id}
                      checked={!view.hiddenStatuses.includes(id)}
                      onCheckedChange={() => sidebarView.toggleHidden("hiddenStatuses", id)}
                    >
                      <IconLabel icon={Icon}>{label}</IconLabel>
                    </MenuCheckboxItem>
                  ))}
                </MenuSubPopup>
              </MenuSub>
              <MenuSub>
                <MenuSubTrigger disabled={agents.length === 0}>智能体</MenuSubTrigger>
                <MenuSubPopup className="w-44">
                  {agents.map((agent) => (
                    <MenuCheckboxItem
                      key={agent}
                      checked={!view.hiddenAgents.includes(agent)}
                      onCheckedChange={() => sidebarView.toggleHidden("hiddenAgents", agent)}
                    >
                      <span className="flex items-center gap-2">
                        <AgentIcon agent={agent} className="size-3.5" />
                        <span className="truncate">{agentLabel(agent)}</span>
                      </span>
                    </MenuCheckboxItem>
                  ))}
                </MenuSubPopup>
              </MenuSub>
              {nodeOrder.length > 1 && (
                <MenuSub>
                  <MenuSubTrigger>机器</MenuSubTrigger>
                  <MenuSubPopup className="w-48">
                    {nodeOrder.map((id) => {
                      const n = nodes[id]!.node;
                      const online = n.state === NodeState.ONLINE;
                      return (
                        <MenuCheckboxItem
                          key={id}
                          checked={!view.hiddenNodes.includes(id)}
                          onCheckedChange={() => sidebarView.toggleHidden("hiddenNodes", id)}
                        >
                          <IconLabel icon={MonitorIcon}>
                            {n.title}
                            {!online && " · 离线"}
                          </IconLabel>
                        </MenuCheckboxItem>
                      );
                    })}
                  </MenuSubPopup>
                </MenuSub>
              )}
              <MenuCheckboxItem variant="switch" checked={view.showArchived} onCheckedChange={sidebarView.setShowArchived}>
                已归档
              </MenuCheckboxItem>
            </MenuGroup>
            <MenuSeparator />
            <MenuItem closeOnClick={false} onClick={() => sidebarView.setAllFolded(folders, !allFolded)}>
              {allFolded ? "全部展开" : "全部收起"}
            </MenuItem>
            <MenuItem
              disabled={unread.length === 0}
              onClick={() => markManySeen(unread.map((p) => ({ nodeId: p.nodeId, sessionName: p.session.name, rev: p.session.rev })))}
            >
              <span className="flex-1">全部标为已读</span>
              {unread.length > 0 && <span className="text-muted-foreground text-xs tabular-nums">{unread.length}</span>}
            </MenuItem>
          </MenuPopup>
        </Menu>
        <Hint label="添加工作区">
          <button type="button" aria-label="添加工作区" onClick={() => setAdding(true)} className={iconBtnClass}>
            <FolderPlusIcon className="size-3.5" />
          </button>
        </Hint>
      </div>
      <AddWorkspaceDialog
        open={adding}
        onOpenChange={setAdding}
        onCreated={(node, workspace) => void navigate({ to: "/", search: { node, workspace } })}
      />
    </div>
  );
}

/** A menu entry's icon and name. */
function IconLabel({ icon: Icon, children }: { icon: LucideIcon; children: ReactNode }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <Icon className="size-3.5 shrink-0 text-muted-foreground" />
      <span className="truncate">{children}</span>
    </span>
  );
}

/** Whether rows show one more detail. */
function ShowItem({ setting, label, icon }: { setting: Detail; label: string; icon: LucideIcon }) {
  const on = useSetting(setting);
  return (
    <MenuCheckboxItem checked={on} onCheckedChange={(v) => setSetting(setting, v)}>
      <IconLabel icon={icon}>{label}</IconLabel>
    </MenuCheckboxItem>
  );
}
