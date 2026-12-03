// Client-local store for desktop port-forwarded browser tabs.
// Kept in memory only (survives session switches, not persisted across app restarts).

import { create } from "zustand";

export type ForwardViewportPreset = "auto" | "mobile" | "tablet" | "desktop";

export interface ForwardTab {
  /** Local identifier (`forward:<nodeId>:<port>`), disjoint from node `tabs/<id>`. */
  id: string;
  nodeId: string;
  port: number;
  /** URL explicitly requested for the iframe. */
  src: string;
  /** Current URL reported by the in-page forward bridge. */
  url: string;
  title: string;
  canGoBack: boolean;
  canGoForward: boolean;
  navNonce: number;
  viewportPreset: ForwardViewportPreset;
}

const EMPTY: ForwardTab[] = [];

interface ForwardTabsState {
  byNode: Record<string, ForwardTab[]>;
}

export const useForwardTabsStore = create<ForwardTabsState>(() => ({ byNode: {} }));

export function forwardTabId(nodeId: string, port: number): string {
  return `forward:${nodeId}:${port}`;
}

export function isForwardTabId(id: string | null | undefined): boolean {
  return Boolean(id?.startsWith("forward:"));
}

export function useForwardTabs(nodeId: string): ForwardTab[] {
  return useForwardTabsStore((s) => s.byNode[nodeId] ?? EMPTY);
}

export const forwardTabsStore = {
  open(nodeId: string, port: number, url: string, opts?: { title?: string; navigate?: boolean }): string {
    const id = forwardTabId(nodeId, port);
    useForwardTabsStore.setState((s) => {
      const list = s.byNode[nodeId] ?? EMPTY;
      const existing = list.find((t) => t.id === id);
      if (existing) {
        if (!opts?.navigate) return s;
        return {
          byNode: {
            ...s.byNode,
            [nodeId]: list.map((t) =>
              t.id === id ? { ...t, src: url, url, navNonce: t.navNonce + 1 } : t,
            ),
          },
        };
      }
      const tab: ForwardTab = {
        id,
        nodeId,
        port,
        src: url,
        url,
        title: opts?.title ?? "",
        canGoBack: false,
        canGoForward: false,
        navNonce: 1,
        viewportPreset: "auto",
      };
      return {
        byNode: { ...s.byNode, [nodeId]: [...list, tab] },
      };
    });
    return id;
  },

  navigate(nodeId: string, id: string, url: string) {
    useForwardTabsStore.setState((s) => {
      const list = s.byNode[nodeId];
      if (!list) return s;
      return {
        byNode: {
          ...s.byNode,
          [nodeId]: list.map((t) =>
            t.id === id ? { ...t, src: url, url, navNonce: t.navNonce + 1 } : t,
          ),
        },
      };
    });
  },

  updateLocation(
    nodeId: string,
    id: string,
    loc: { url: string; title: string; canGoBack: boolean; canGoForward: boolean },
  ) {
    useForwardTabsStore.setState((s) => {
      const list = s.byNode[nodeId];
      if (!list) return s;
      return {
        byNode: {
          ...s.byNode,
          [nodeId]: list.map((t) =>
            t.id === id
              ? {
                  ...t,
                  url: loc.url,
                  title: loc.title || t.title,
                  canGoBack: loc.canGoBack,
                  canGoForward: loc.canGoForward,
                }
              : t,
          ),
        },
      };
    });
  },

  setViewportPreset(nodeId: string, id: string, viewportPreset: ForwardViewportPreset) {
    useForwardTabsStore.setState((s) => {
      const list = s.byNode[nodeId];
      if (!list) return s;
      return {
        byNode: {
          ...s.byNode,
          [nodeId]: list.map((t) => (t.id === id ? { ...t, viewportPreset } : t)),
        },
      };
    });
  },

  remove(nodeId: string, id: string) {
    useForwardTabsStore.setState((s) => {
      const list = s.byNode[nodeId];
      if (!list) return s;
      const next = list.filter((t) => t.id !== id);
      if (next.length === 0) {
        const rest = { ...s.byNode };
        delete rest[nodeId];
        return { byNode: rest };
      }
      return { byNode: { ...s.byNode, [nodeId]: next } };
    });
  },
};
