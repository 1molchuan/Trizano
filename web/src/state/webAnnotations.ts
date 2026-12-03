import { create } from "zustand";

import type { WebAnnotation } from "~/lib/webAnnotations";

let webAnnSeq = 0;
const EMPTY: WebAnnotation[] = [];

interface WebAnnotationsState {
  byScope: Record<string, WebAnnotation[]>;
}

export const useWebAnnotationsStore = create<WebAnnotationsState>(() => ({ byScope: {} }));

export function useScopeWebAnnotations(scope: string): WebAnnotation[] {
  return useWebAnnotationsStore((s) => s.byScope[scope] ?? EMPTY);
}

export const webAnnotationsStore = {
  add(scope: string, input: Omit<WebAnnotation, "id">) {
    const entry: WebAnnotation = { ...input, id: `web-ann-${++webAnnSeq}` };
    useWebAnnotationsStore.setState((s) => ({
      byScope: { ...s.byScope, [scope]: [...(s.byScope[scope] ?? EMPTY), entry] },
    }));
  },
  remove(scope: string, id: string) {
    useWebAnnotationsStore.setState((s) => ({
      byScope: { ...s.byScope, [scope]: (s.byScope[scope] ?? EMPTY).filter((a) => a.id !== id) },
    }));
  },
  removeScreenshot(scope: string, id: string) {
    useWebAnnotationsStore.setState((s) => ({
      byScope: {
        ...s.byScope,
        [scope]: (s.byScope[scope] ?? EMPTY).map((a) => (a.id === id ? { ...a, includeScreenshot: false } : a)),
      },
    }));
  },
  clear(scope: string) {
    useWebAnnotationsStore.setState((s) => {
      if (!(scope in s.byScope)) return s;
      const next = { ...s.byScope };
      delete next[scope];
      return { byScope: next };
    });
  },
};
