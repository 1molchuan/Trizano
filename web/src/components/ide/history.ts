// Edit-location navigation history per workspace (docs/ide.md §17.3).

import { create } from "zustand";

export interface NavLocation {
  path: string;
  line: number;
  column: number;
}

export interface NavStack {
  entries: NavLocation[];
  index: number;
}

const MAX_ENTRIES = 50;
const JUMP_LINES = 10;
const EMPTY: NavStack = { entries: [], index: -1 };

/** Records a location: nearby moves in the same file update in place; jumps or file switches push and truncate forward entries. */
export function pushLocation(stack: NavStack, loc: NavLocation): NavStack {
  const cur = stack.entries[stack.index];
  if (cur && cur.path === loc.path) {
    if (cur.line === loc.line && cur.column === loc.column) return stack;
    if (Math.abs(loc.line - cur.line) < JUMP_LINES) {
      const entries = stack.entries.slice();
      entries[stack.index] = loc;
      return { entries, index: stack.index };
    }
  }
  const next = [...stack.entries.slice(0, stack.index + 1), loc];
  const entries = next.length > MAX_ENTRIES ? next.slice(next.length - MAX_ENTRIES) : next;
  return { entries, index: entries.length - 1 };
}

export function stepBack(stack: NavStack): { stack: NavStack; target: NavLocation | undefined } {
  if (stack.index <= 0) return { stack, target: undefined };
  const index = stack.index - 1;
  return { stack: { entries: stack.entries, index }, target: stack.entries[index] };
}

export function stepForward(stack: NavStack): { stack: NavStack; target: NavLocation | undefined } {
  if (stack.index < 0 || stack.index >= stack.entries.length - 1) return { stack, target: undefined };
  const index = stack.index + 1;
  return { stack: { entries: stack.entries, index }, target: stack.entries[index] };
}

export function canGoBack(stack: NavStack): boolean {
  return stack.index > 0;
}

export function canGoForward(stack: NavStack): boolean {
  return stack.index >= 0 && stack.index < stack.entries.length - 1;
}

const useNavStore = create<Record<string, NavStack>>(() => ({}));

export function useNavHistory(wsKey: string): { canBack: boolean; canForward: boolean } {
  const stack = useNavStore((s) => s[wsKey] ?? EMPTY);
  return { canBack: canGoBack(stack), canForward: canGoForward(stack) };
}

export const navHistory = {
  record(wsKey: string, loc: NavLocation) {
    useNavStore.setState((s) => {
      const prev = s[wsKey] ?? EMPTY;
      const next = pushLocation(prev, loc);
      return next === prev ? s : { [wsKey]: next };
    });
  },
  back(wsKey: string): NavLocation | undefined {
    const prev = useNavStore.getState()[wsKey] ?? EMPTY;
    const { stack, target } = stepBack(prev);
    if (target) useNavStore.setState({ [wsKey]: stack });
    return target;
  },
  forward(wsKey: string): NavLocation | undefined {
    const prev = useNavStore.getState()[wsKey] ?? EMPTY;
    const { stack, target } = stepForward(prev);
    if (target) useNavStore.setState({ [wsKey]: stack });
    return target;
  },
  state(wsKey: string): NavStack {
    return useNavStore.getState()[wsKey] ?? EMPTY;
  },
  clear(wsKey: string) {
    useNavStore.setState((s) => {
      if (!(wsKey in s)) return s;
      const next = { ...s };
      delete next[wsKey];
      return next;
    });
  },
};
