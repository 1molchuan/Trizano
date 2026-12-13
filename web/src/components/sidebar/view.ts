// What the sidebar shows of its lists: its filters, tree expansion, and each
// machine, workspace or group folded or opened past its first sessions.

import { create } from "zustand";

import type { HeldOrder, StatusCat } from "./model";

export interface SidebarView {
  order?: HeldOrder;
  /** By folderKey. */
  folded: Record<string, boolean>;
  /** By folderKey: every session listed, not only the first SHOWN. */
  more: Record<string, boolean>;
  /** By sessionKey ("nodeId/sessions/id"): explicit user expand/collapse of child sessions. */
  expandedParents: Record<string, boolean>;
  /** Ordinary children requested beyond the device setting, by parent. */
  extraChildren: Record<string, number>;
  /** Status buckets the filter hides. */
  hiddenStatuses: StatusCat[];
  /** Agent ids the filter hides. */
  hiddenAgents: string[];
  /** Machines the filter hides, by nodeId. */
  hiddenNodes: string[];
  /** Archived sessions are listed too, dimmed, to take back. */
  showArchived: boolean;
  /** The whole list under the header is folded away. */
  listShut: boolean;
  /** By nodeId: a machine's workspaces folded under its label. */
  nodeFolded: Record<string, boolean>;
}

type Hidden = "hiddenStatuses" | "hiddenAgents" | "hiddenNodes";

/** Whether any filter narrows the list: the filter button shows a dot and its menu a reset. */
export function filtersActive(view: Pick<SidebarView, Hidden | "showArchived">): boolean {
  return view.hiddenStatuses.length > 0 || view.hiddenAgents.length > 0 || view.hiddenNodes.length > 0 || view.showArchived;
}

export const useSidebarView = create<SidebarView>(() => ({
  folded: {},
  more: {},
  expandedParents: {},
  extraChildren: {},
  hiddenStatuses: [],
  hiddenAgents: [],
  hiddenNodes: [],
  showArchived: false,
  listShut: false,
  nodeFolded: {},
}));

export const folderKey = (nodeId: string, workspace: string) => `${nodeId}/${workspace}`;

export const sidebarView = {
  /** Folds or opens every listed folder at once. */
  setAllFolded(keys: string[], folded: boolean) {
    useSidebarView.setState((s) => ({ folded: { ...s.folded, ...Object.fromEntries(keys.map((k) => [k, folded])) } }));
  },
  toggleFolded(key: string) {
    useSidebarView.setState((s) => ({ folded: { ...s.folded, [key]: !s.folded[key] } }));
  },
  setMore(key: string, more: boolean) {
    useSidebarView.setState((s) => ({ more: { ...s.more, [key]: more } }));
  },
  setParentExpanded(key: string, open: boolean) {
    useSidebarView.setState((s) => ({ expandedParents: { ...s.expandedParents, [key]: open } }));
  },
  showChildren(key: string, more: boolean) {
    useSidebarView.setState(({ extraChildren }) => ({
      // Each press reveals twenty more ordinary children at this level.
      extraChildren: { ...extraChildren, [key]: more ? (extraChildren[key] ?? 0) + 20 : 0 },
    }));
  },
  /** Hides what is shown, shows what is hidden. */
  toggleHidden(kind: Hidden, value: string) {
    useSidebarView.setState((s) => {
      const list = s[kind] as string[];
      return { [kind]: list.includes(value) ? list.filter((v) => v !== value) : [...list, value] };
    });
  },
  setShowArchived(showArchived: boolean) {
    useSidebarView.setState({ showArchived });
  },
  resetFilters() {
    useSidebarView.setState({ hiddenStatuses: [], hiddenAgents: [], hiddenNodes: [], showArchived: false });
  },
  toggleListShut() {
    useSidebarView.setState((s) => ({ listShut: !s.listShut }));
  },
  toggleNodeFolded(nodeId: string) {
    useSidebarView.setState((s) => ({ nodeFolded: { ...s.nodeFolded, [nodeId]: !s.nodeFolded[nodeId] } }));
  },
};
