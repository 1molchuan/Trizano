// What the sidebar shows of its lists: the search, activity filter, tree
// expansion, and each workspace folded or opened past its first sessions.

import { create } from "zustand";

import type { StatusCat } from "./model";

export interface SidebarView {
  query: string;
  /** When true, lists only running, waiting-for-approval, or unread sessions across machines. */
  activityOnly: boolean;
  /** By folderKey. */
  folded: Record<string, boolean>;
  /** By folderKey: every session listed, not only the first SHOWN. */
  more: Record<string, boolean>;
  /** By sessionKey ("nodeId/sessions/id"): explicit user expand/collapse of child sessions. */
  expandedParents: Record<string, boolean>;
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
export function filtersActive(view: SidebarView): boolean {
  return view.hiddenStatuses.length > 0 || view.hiddenAgents.length > 0 || view.hiddenNodes.length > 0 || view.showArchived;
}

export const useSidebarView = create<SidebarView>(() => ({
  query: "",
  activityOnly: false,
  folded: {},
  more: {},
  expandedParents: {},
  hiddenStatuses: [],
  hiddenAgents: [],
  hiddenNodes: [],
  showArchived: false,
  listShut: false,
  nodeFolded: {},
}));

export const folderKey = (nodeId: string, workspace: string) => `${nodeId}/${workspace}`;

export const sidebarView = {
  search(query: string) {
    useSidebarView.setState({ query });
  },
  setActivityOnly(activityOnly: boolean) {
    useSidebarView.setState({ activityOnly });
  },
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
