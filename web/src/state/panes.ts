// The side panes of each conversation: which are open, in which columns, how
// wide and tall, plus what each pane shows per workspace. Placement follows
// Claude Desktop (research2/desktop-panes.md §2.2); everything is kept in
// localStorage so a reload, or another conversation, finds the panes as left.

import { create } from "zustand";

export type PaneKind = "tasks" | "terminal" | "diff" | "files" | "sidechat";
/**
 * heights are fractions summing to 1; width is px, 0 until the column is
 * resized (the default is derived from the room); id tells the columns apart
 * as they come and go, so the panes of one stay mounted when the other closes.
 */
export interface PaneColumn {
  id: number;
  panes: PaneKind[];
  heights: number[];
  width: number;
}
export interface PaneLayout {
  columns: PaneColumn[];
  maximized: PaneKind | null;
  lastColumn: number;
}
export type DiffScope = "all" | "staged" | "unstaged" | "session" | `commit:${string}`;
export interface FilesState {
  tabs: string[];
  active: string | null;
  tree: boolean;
  treeSide: "left" | "right";
  treeWidth: number;
  line?: number;
  lineNonce?: number;
}

export interface PanesState {
  /** By scope, the newest MAX_LAYOUTS kept. */
  layouts: Record<string, PaneLayout & { touched: number }>;
  /** What a conversation never laid out opens with. */
  lastLayout: PaneLayout;
  /** By wsKey. */
  files: Record<string, FilesState>;
  /** By wsKey: the terminal shown. */
  terminals: Record<string, string | null>;
  /** By wsKey. */
  diffScope: Record<string, DiffScope>;
  /** By scope: when finished tasks were cleared, in ms. */
  tasksClearedAt: Record<string, number>;
}

export const MAX_PANES_PER_COLUMN = 3;
export const MAX_COLUMNS = 2;
const MAX_LAYOUTS = 200;
const STORAGE_KEY = "molchuan:panes:v1";

export const EMPTY_LAYOUT: PaneLayout = { columns: [], maximized: null, lastColumn: 0 };
export const DEFAULT_FILES: FilesState = { tabs: [], active: null, tree: true, treeSide: "right", treeWidth: 240 };

const initial: PanesState = {
  layouts: {},
  lastLayout: EMPTY_LAYOUT,
  files: {},
  terminals: {},
  diffScope: {},
  tasksClearedAt: {},
};

/** Tests render without a DOM; they start empty. */
function load(): PanesState {
  const raw = typeof window === "undefined" ? null : window.localStorage.getItem(STORAGE_KEY);
  return raw === null ? initial : { ...initial, ...(JSON.parse(raw) as Partial<PanesState>) };
}

export const usePanes = create<PanesState>(load);

let saving: ReturnType<typeof setTimeout> | undefined;
function save() {
  clearTimeout(saving);
  saving = undefined;
  window.localStorage.setItem(STORAGE_KEY, JSON.stringify(usePanes.getState()));
}
usePanes.subscribe(() => {
  clearTimeout(saving);
  saving = setTimeout(save, 300);
});
// Leaving the page within those 300 ms keeps the last change too.
if (typeof window !== "undefined") window.addEventListener("pagehide", () => saving !== undefined && save());

/** A workspace's key in files, terminals and diffScope; workspaceName is the resource name. */
export function wsKey(nodeId: string, workspaceName: string): string {
  return `${nodeId}/${workspaceName}`;
}

export function layoutOf(state: PanesState, scope: string): PaneLayout {
  return state.layouts[scope] ?? state.lastLayout;
}

export function useLayout(scope: string): PaneLayout {
  return usePanes((s) => layoutOf(s, scope));
}

export function useFiles(wsKey: string): FilesState {
  return usePanes((s) => s.files[wsKey] ?? DEFAULT_FILES);
}

export function useTerminal(wsKey: string): string | null {
  return usePanes((s) => s.terminals[wsKey] ?? null);
}

export function useDiffScope(wsKey: string): DiffScope {
  return usePanes((s) => s.diffScope[wsKey] ?? "all");
}

export function useTasksClearedAt(scope: string): number {
  return usePanes((s) => s.tasksClearedAt[scope] ?? 0);
}

/**
 * By scope, for this page only: the pane last asked for, which is the one a
 * narrow screen shows, and whether the panes were sent away (the work rail's
 * toggle, a click on the chat, Esc, Back), still open but off screen.
 */
export interface PaneView {
  latest: PaneKind | null;
  away: boolean;
  /** The pane asked for until it takes the keyboard; one mounted again (another layout, a conversation come back to) leaves it be. */
  asked: PaneKind | null;
  /** How PaneArea places the panes now, which decides what is on screen. */
  mode: PaneMode;
}
export type PaneMode = "columns" | "overlay" | "sheet";
export const usePaneView = create<Record<string, PaneView>>(() => ({}));
const NO_VIEW: PaneView = { latest: null, away: false, asked: null, mode: "columns" };

export function usePaneViewOf(scope: string): PaneView {
  return usePaneView((s) => s[scope] ?? NO_VIEW);
}

export function setView(scope: string, view: Partial<PaneView>) {
  usePaneView.setState((s) => ({ [scope]: { ...(s[scope] ?? NO_VIEW), ...view } }));
}

/** The pane a narrow screen shows: the one last asked for while it is open, else the newest placed. */
export function currentPane(scope: string): PaneKind | null {
  const layout = layoutOf(usePanes.getState(), scope);
  const latest = usePaneView.getState()[scope]?.latest;
  return latest && isOpen(layout, latest) ? latest : latestPane(layout);
}

/**
 * Whether kind is on screen: open and not away, neither under another pane
 * that is maximized nor in the column a floating one leaves out, and on a
 * phone the one the sheet shows.
 */
export function isShown(scope: string, kind: PaneKind): boolean {
  const layout = layoutOf(usePanes.getState(), scope);
  const view = usePaneView.getState()[scope] ?? NO_VIEW;
  if (!isOpen(layout, kind) || view.away) return false;
  if (view.mode === "sheet") return currentPane(scope) === kind;
  if (layout.maximized) return layout.maximized === kind;
  return view.mode === "columns" || columnOf(layout, kind) === layout.lastColumn;
}

/** The column holding kind, or -1. */
export function columnOf(layout: PaneLayout, kind: PaneKind): number {
  return layout.columns.findIndex((c) => c.panes.includes(kind));
}

export function isOpen(layout: PaneLayout, kind: PaneKind): boolean {
  return columnOf(layout, kind) !== -1;
}

/** The pane opened last: the bottom of the column panes last went to. */
export function latestPane(layout: PaneLayout): PaneKind | null {
  return layout.columns[layout.lastColumn]?.panes.at(-1) ?? null;
}

/** Whether kind can go to a column of its own or to the other one. */
export function canMoveToOtherColumn(layout: PaneLayout, kind: PaneKind): boolean {
  const from = columnOf(layout, kind);
  if (layout.columns.length === 1) return layout.columns[0]!.panes.length > 1;
  return layout.columns[1 - from]!.panes.length < MAX_PANES_PER_COLUMN;
}

function normalized(heights: number[]): number[] {
  const sum = heights.reduce((a, b) => a + b, 0);
  return heights.map((h) => h / sum);
}

function withPane(column: PaneColumn, kind: PaneKind): PaneColumn {
  return { ...column, panes: [...column.panes, kind], heights: normalized([...column.heights, 1 / column.panes.length]) };
}

function withoutPane(column: PaneColumn, kind: PaneKind): PaneColumn {
  const i = column.panes.indexOf(kind);
  return {
    ...column,
    panes: column.panes.filter((_, j) => j !== i),
    heights: normalized(column.heights.filter((_, j) => j !== i)),
  };
}

/** A column beside the others, of which there is at most one. */
function newColumn(kind: PaneKind, others: PaneColumn[]): PaneColumn {
  return { id: others.some((c) => c.id === 0) ? 1 : 0, panes: [kind], heights: [1], width: 0 };
}

/** The layout with kind placed: under the column last used, else in a new or the other column, else instead of the last column's bottom pane. */
export function placed(layout: PaneLayout, kind: PaneKind): PaneLayout {
  const at = columnOf(layout, kind);
  if (at !== -1) return { ...layout, lastColumn: at };
  const { columns, lastColumn } = layout;
  const replace = (i: number, column: PaneColumn) => columns.map((c, j) => (j === i ? column : c));
  if (columns.length === 0) return { ...layout, columns: [newColumn(kind, columns)], lastColumn: 0 };
  if (columns[lastColumn]!.panes.length < MAX_PANES_PER_COLUMN) {
    return { ...layout, columns: replace(lastColumn, withPane(columns[lastColumn]!, kind)) };
  }
  if (columns.length < MAX_COLUMNS) return { ...layout, columns: [...columns, newColumn(kind, columns)], lastColumn: columns.length };
  const other = 1 - lastColumn;
  if (columns[other]!.panes.length < MAX_PANES_PER_COLUMN) {
    return { ...layout, columns: replace(other, withPane(columns[other]!, kind)), lastColumn: other };
  }
  const full = columns[lastColumn]!;
  const evicted = full.panes.at(-1)!;
  return {
    ...layout,
    columns: replace(lastColumn, { ...full, panes: [...full.panes.slice(0, -1), kind] }),
    maximized: layout.maximized === evicted ? null : layout.maximized,
  };
}

/** The layout without kind; a column left empty goes. */
export function removed(layout: PaneLayout, kind: PaneKind): PaneLayout {
  const at = columnOf(layout, kind);
  if (at === -1) return layout;
  const column = withoutPane(layout.columns[at]!, kind);
  const columns =
    column.panes.length > 0 ? layout.columns.map((c, j) => (j === at ? column : c)) : layout.columns.filter((_, j) => j !== at);
  const shifted = column.panes.length === 0 && at < layout.lastColumn ? layout.lastColumn - 1 : layout.lastColumn;
  return {
    columns,
    maximized: layout.maximized === kind ? null : layout.maximized,
    lastColumn: Math.max(0, Math.min(shifted, columns.length - 1)),
  };
}

function moved(layout: PaneLayout, kind: PaneKind): PaneLayout {
  if (!canMoveToOtherColumn(layout, kind)) return layout;
  if (layout.columns.length === 1) {
    return { ...layout, columns: [withoutPane(layout.columns[0]!, kind), newColumn(kind, layout.columns)], lastColumn: 1 };
  }
  const from = columnOf(layout, kind);
  const columns = layout.columns.map((c, j) => (j === from ? withoutPane(c, kind) : withPane(c, kind))).filter((c) => c.panes.length > 0);
  return { ...layout, columns, lastColumn: columns.findIndex((c) => c.panes.includes(kind)) };
}

function trimmed(layouts: PanesState["layouts"]): PanesState["layouts"] {
  const scopes = Object.keys(layouts);
  if (scopes.length <= MAX_LAYOUTS) return layouts;
  const kept = scopes.sort((a, b) => layouts[b]!.touched - layouts[a]!.touched).slice(0, MAX_LAYOUTS);
  return Object.fromEntries(kept.map((s) => [s, layouts[s]!]));
}

function setLayout(scope: string, change: (layout: PaneLayout) => PaneLayout) {
  usePanes.setState((s) => {
    const { touched: _, ...layout } = s.layouts[scope] ?? { ...s.lastLayout, touched: 0 };
    const next = change(layout);
    // A new conversation opens with these panes, but beside its chat, not over it.
    return { layouts: trimmed({ ...s.layouts, [scope]: { ...next, touched: Date.now() } }), lastLayout: { ...next, maximized: null } };
  });
}

function setFilesOf(wsKey: string, change: (files: FilesState) => Partial<FilesState>) {
  usePanes.setState((s) => {
    const files = s.files[wsKey] ?? DEFAULT_FILES;
    return { files: { ...s.files, [wsKey]: { ...files, ...change(files) } } };
  });
}

export const panes = {
  /** Closes a pane on screen; one open but off it is brought into view instead. */
  toggle(scope: string, kind: PaneKind) {
    if (isShown(scope, kind)) panes.close(scope, kind);
    else panes.open(scope, kind);
  },
  /** Places kind and shows it, restoring another pane maximized over it. */
  open(scope: string, kind: PaneKind) {
    setLayout(scope, (l) => {
      const next = placed(l, kind);
      return next.maximized === kind ? next : { ...next, maximized: null };
    });
    setView(scope, { latest: kind, away: false, asked: kind });
  },
  /** The pane asked for has taken the keyboard. */
  focused(scope: string) {
    setView(scope, { asked: null });
  },
  close(scope: string, kind: PaneKind) {
    setLayout(scope, (l) => removed(l, kind));
  },
  /** Sending the panes away also restores a maximized one, which would otherwise keep the chat hidden. */
  setAway(scope: string, away: boolean) {
    setView(scope, { away });
    if (away && layoutOf(usePanes.getState(), scope).maximized) panes.maximize(scope, null);
  },
  /** Brings the panes back with the one a narrow screen shows in front; with none open, opens the files pane. */
  reveal(scope: string) {
    panes.open(scope, currentPane(scope) ?? "files");
  },
  /** The work rail's toggle: sends the panes on screen away, open as they are, or brings them back. */
  toggleArea(scope: string) {
    const away = usePaneView.getState()[scope]?.away ?? false;
    if (layoutOf(usePanes.getState(), scope).columns.length > 0 && !away) panes.setAway(scope, true);
    else panes.reveal(scope);
  },
  closeAll(scope: string) {
    setLayout(scope, () => EMPTY_LAYOUT);
  },
  maximize(scope: string, kind: PaneKind | null) {
    setLayout(scope, (l) => ({ ...l, maximized: kind }));
  },
  /** Maximizes the pane opened last, bringing the panes back if they were away, or restores the maximized one. */
  toggleMaximized(scope: string) {
    const kind = currentPane(scope);
    if (layoutOf(usePanes.getState(), scope).maximized) return panes.maximize(scope, null);
    if (!kind) return;
    panes.open(scope, kind);
    panes.maximize(scope, kind);
  },
  moveToOtherColumn(scope: string, kind: PaneKind) {
    setLayout(scope, (l) => moved(l, kind));
  },
  resizeColumn(scope: string, index: number, width: number) {
    setLayout(scope, (l) => ({ ...l, columns: l.columns.map((c, j) => (j === index ? { ...c, width } : c)) }));
  },
  /** Moves the line above pane index of column down by fraction of the column's height. */
  resizeRow(scope: string, column: number, index: number, fraction: number) {
    setLayout(scope, (l) => ({
      ...l,
      columns: l.columns.map((c, j) =>
        j === column ? { ...c, heights: c.heights.map((h, k) => (k === index - 1 ? h + fraction : k === index ? h - fraction : h)) } : c,
      ),
    }));
  },
  openFile(scope: string, wsKey: string, path: string, line?: number) {
    panes.open(scope, "files");
    setFilesOf(wsKey, (f) => ({
      tabs: f.tabs.includes(path) ? f.tabs : [...f.tabs, path],
      active: path,
      line,
      lineNonce: line !== undefined ? (f.lineNonce ?? 0) + 1 : f.lineNonce,
    }));
  },
  closeFile(wsKey: string, path: string) {
    setFilesOf(wsKey, (f) => {
      const i = f.tabs.indexOf(path);
      const tabs = f.tabs.filter((t) => t !== path);
      return { tabs, active: f.active === path ? (tabs[i] ?? tabs.at(-1) ?? null) : f.active, line: undefined };
    });
  },
  setFiles(wsKey: string, patch: Partial<FilesState>) {
    setFilesOf(wsKey, () => patch);
  },
  openTerminal(scope: string, wsKey: string, name: string) {
    panes.open(scope, "terminal");
    panes.setTerminal(wsKey, name);
  },
  setTerminal(wsKey: string, name: string | null) {
    usePanes.setState((s) => ({ terminals: { ...s.terminals, [wsKey]: name } }));
  },
  setDiffScope(wsKey: string, scope: DiffScope) {
    usePanes.setState((s) => ({ diffScope: { ...s.diffScope, [wsKey]: scope } }));
  },
  clearCompletedTasks(scope: string) {
    usePanes.setState((s) => ({ tasksClearedAt: { ...s.tasksClearedAt, [scope]: Date.now() } }));
  },
  runTerminalCommand(scope: string, wsKey: string, command: string) {
    panes.open(scope, "terminal");
    usePendingTerminalCmd.setState((s) => ({ [wsKey]: { command, nonce: (s[wsKey]?.nonce ?? 0) + 1 } }));
  },
  consumeTerminalCommand(wsKey: string) {
    usePendingTerminalCmd.setState({ [wsKey]: null });
  },
};

export interface PendingTerminalCommand {
  command: string;
  nonce: number;
}

export const usePendingTerminalCmd = create<Record<string, PendingTerminalCommand | null>>(() => ({}));

export function usePendingTerminalCommand(wsKey: string): PendingTerminalCommand | null {
  return usePendingTerminalCmd((s) => s[wsKey] ?? null);
}
