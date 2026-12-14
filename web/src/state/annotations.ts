import { create } from "zustand";

import type { AnnotationLocation, TextAnnotation } from "~/lib/annotations";

let annSeq = 0;
const EMPTY: TextAnnotation[] = [];

interface AnnotationsState {
  byScope: Record<string, TextAnnotation[]>;
}

export const useAnnotationsStore = create<AnnotationsState>(() => ({ byScope: {} }));

export function useScopeAnnotations(scope: string): TextAnnotation[] {
  return useAnnotationsStore((s) => s.byScope[scope] ?? EMPTY);
}

export const annotationsStore = {
  add(scope: string, itemId: string, quote: string, note: string, location?: AnnotationLocation) {
    const entry: TextAnnotation = location
      ? { id: `ann-${++annSeq}`, itemId, quote, note, location }
      : { id: `ann-${++annSeq}`, itemId, quote, note };
    useAnnotationsStore.setState((s) => ({
      byScope: { ...s.byScope, [scope]: [...(s.byScope[scope] ?? EMPTY), entry] },
    }));
  },
  quoteFrom(scope: string, source: string, itemId: string, quote: string) {
    // Forked sessions share item ids with the parent. Keep cross-session
    // jumps distinct from highlights in the receiving timeline.
    const id = `ann-${++annSeq}`;
    const entry = { id, itemId: `quote:${id}`, quote, note: "", source: { scope: source, itemId } };
    useAnnotationsStore.setState((s) => ({
      byScope: { ...s.byScope, [scope]: [...(s.byScope[scope] ?? EMPTY), entry] },
    }));
  },
  remove(scope: string, id: string) {
    useAnnotationsStore.setState((s) => ({
      byScope: { ...s.byScope, [scope]: (s.byScope[scope] ?? EMPTY).filter((a) => a.id !== id) },
    }));
  },
  clear(scope: string) {
    useAnnotationsStore.setState((s) => {
      if (!(scope in s.byScope)) return s;
      const next = { ...s.byScope };
      delete next[scope];
      return { byScope: next };
    });
  },
};
