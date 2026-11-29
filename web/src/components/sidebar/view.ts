// What the sidebar shows of its lists: the search, activity filter, tree
// expansion/style, and each workspace folded or opened past its first sessions.

import { create } from "zustand";

export type TreeCollapseStyle = "summary" | "ring";

const TREE_STYLE_KEY = "molchuan:sidebar-tree-style";

function readTreeStyle(): TreeCollapseStyle {
  try {
    return localStorage.getItem(TREE_STYLE_KEY) === "ring" ? "ring" : "summary";
  } catch {
    return "summary";
  }
}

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
  /** Collapsed child indicator style: compact summary sub-row or 22px icon status ring. */
  treeStyle: TreeCollapseStyle;
}

export const useSidebarView = create<SidebarView>(() => ({
  query: "",
  activityOnly: false,
  folded: {},
  more: {},
  expandedParents: {},
  treeStyle: readTreeStyle(),
}));

export const folderKey = (nodeId: string, workspace: string) => `${nodeId}/${workspace}`;

export const sidebarView = {
  search(query: string) {
    useSidebarView.setState({ query });
  },
  toggleActivity() {
    useSidebarView.setState((s) => ({ activityOnly: !s.activityOnly }));
  },
  toggleFolded(key: string) {
    useSidebarView.setState((s) => ({ folded: { ...s.folded, [key]: !s.folded[key] } }));
  },
  showMore(key: string) {
    useSidebarView.setState((s) => ({ more: { ...s.more, [key]: true } }));
  },
  setParentExpanded(key: string, open: boolean) {
    useSidebarView.setState((s) => ({ expandedParents: { ...s.expandedParents, [key]: open } }));
  },
  toggleTreeStyle() {
    useSidebarView.setState((s) => {
      const next: TreeCollapseStyle = s.treeStyle === "summary" ? "ring" : "summary";
      try {
        localStorage.setItem(TREE_STYLE_KEY, next);
      } catch {
        // ignore storage restrictions
      }
      return { treeStyle: next };
    });
  },
};
