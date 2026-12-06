// What the sidebar shows of its lists: the search, activity filter, tree
// expansion, and each workspace folded or opened past its first sessions.

import { create } from "zustand";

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
}

export const useSidebarView = create<SidebarView>(() => ({
  query: "",
  activityOnly: false,
  folded: {},
  more: {},
  expandedParents: {},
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
};
