// Pure-TS bridge between the lazily loaded Monaco editor and the IDE chrome
// (MenuBar, StatusBar, CommandPalette) so they never statically import Monaco.

import { useSyncExternalStore } from "react";

export type EolKind = "LF" | "CRLF";

export interface EditorStatus {
  wsKey: string;
  path: string;
  line: number;
  column: number;
  tabSize: number;
  insertSpaces: boolean;
  eol: EolKind;
  language: string;
}

export interface ActiveEditorHandle {
  status(): EditorStatus;
  trigger(actionId: string): void;
  setIndentation(opts: { tabSize?: number; insertSpaces?: boolean }): void;
  setEol(eol: EolKind): void;
  setLanguage(langId: string): Promise<void>;
  revealPosition(line: number, column?: number): void;
}

let current: ActiveEditorHandle | null = null;
let snapshot: EditorStatus | null = null;
const listeners = new Set<() => void>();

function sameStatus(a: EditorStatus | null, b: EditorStatus | null): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.wsKey === b.wsKey &&
    a.path === b.path &&
    a.line === b.line &&
    a.column === b.column &&
    a.tabSize === b.tabSize &&
    a.insertSpaces === b.insertSpaces &&
    a.eol === b.eol &&
    a.language === b.language
  );
}

function updateSnapshot() {
  const next = current ? current.status() : null;
  if (sameStatus(snapshot, next)) return;
  snapshot = next;
  for (const l of listeners) l();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function registerActiveEditor(handle: ActiveEditorHandle): { notify(): void; dispose(): void } {
  current = handle;
  updateSnapshot();
  return {
    notify() {
      if (current === handle) updateSnapshot();
    },
    dispose() {
      if (current !== handle) return;
      current = null;
      updateSnapshot();
    },
  };
}

export function useEditorStatus(): EditorStatus | null {
  return useSyncExternalStore(
    subscribe,
    () => snapshot,
    () => null,
  );
}

export const activeEditor = {
  status(): EditorStatus | null {
    return snapshot;
  },
  trigger(actionId: string) {
    current?.trigger(actionId);
  },
  setIndentation(opts: { tabSize?: number; insertSpaces?: boolean }) {
    current?.setIndentation(opts);
  },
  setEol(eol: EolKind) {
    current?.setEol(eol);
  },
  setLanguage(langId: string): Promise<void> {
    return current ? current.setLanguage(langId) : Promise.resolve();
  },
  revealPosition(line: number, column?: number) {
    current?.revealPosition(line, column);
  },
};
