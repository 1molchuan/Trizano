// What the sidebar shows of its lists: the search, and each workspace folded
// or opened past its first sessions. It lives outside the sidebar, which a
// narrow screen mounts only while it shows, so that the previous and next
// session commands walk what it shows.

import { create } from "zustand";

export interface SidebarView {
  query: string;
  /** By folderKey. */
  folded: Record<string, boolean>;
  /** By folderKey: every session listed, not only the first SHOWN. */
  more: Record<string, boolean>;
}

export const useSidebarView = create<SidebarView>(() => ({ query: "", folded: {}, more: {} }));

export const folderKey = (nodeId: string, workspace: string) => `${nodeId}/${workspace}`;

export const sidebarView = {
  search(query: string) {
    useSidebarView.setState({ query });
  },
  toggleFolded(key: string) {
    useSidebarView.setState((s) => ({ folded: { ...s.folded, [key]: !s.folded[key] } }));
  },
  showMore(key: string) {
    useSidebarView.setState((s) => ({ more: { ...s.more, [key]: true } }));
  },
};
