// The app's keyboard shortcuts in one table, and one window listener that
// runs whichever command a shortcut names, last registered handler first.

import { useEffect, useRef } from "react";

import { isMac } from "./platform";

export type CommandId =
  | "palette.toggle"
  | "file.picker"
  | "settings.open"
  | "shortcuts.show"
  | "sidebar.toggle"
  | "session.new"
  | "session.prev"
  | "session.next"
  | "pane.terminal"
  | "pane.files"
  | "pane.diff"
  | "pane.tasks"
  | "pane.sidechat"
  | "pane.toggleArea"
  | "pane.closeAll"
  | "pane.maximize"
  | "editor.open"
  | "session.search"
  | "composer.model"
  | "composer.stash"
  | "terminal.new";

export interface Binding {
  command: CommandId;
  /** "mod+k", "ctrl+`", "mod+shift+["; mod is ⌘ on a Mac and Ctrl elsewhere. */
  keys: string;
  title: string;
  group: "通用" | "会话" | "窗格" | "输入框" | "终端";
  when: "always" | "notTerminal" | "terminal";
}

// The browser keeps Ctrl+N/T/W, Ctrl+Shift+N/T/W and Ctrl+Tab to itself, and on a Mac ⌘⇧[ and ⌘⇧],
// which switch its tabs: none is used.
export const BINDINGS: Binding[] = [
  { command: "palette.toggle", keys: "mod+k", title: "命令面板", group: "通用", when: "notTerminal" },
  { command: "file.picker", keys: "mod+p", title: "跳转到文件", group: "通用", when: "notTerminal" },
  { command: "settings.open", keys: "mod+,", title: "设置", group: "通用", when: "always" },
  { command: "shortcuts.show", keys: "mod+/", title: "快捷键", group: "通用", when: "always" },
  { command: "sidebar.toggle", keys: "mod+b", title: "显示/隐藏侧栏", group: "通用", when: "notTerminal" },
  { command: "editor.open", keys: "mod+o", title: "在首选编辑器中打开工作区", group: "通用", when: "notTerminal" },
  { command: "session.new", keys: "mod+shift+o", title: "新会话", group: "会话", when: "notTerminal" },
  { command: "session.prev", keys: "mod+alt+[", title: "上一个会话", group: "会话", when: "notTerminal" },
  { command: "session.next", keys: "mod+alt+]", title: "下一个会话", group: "会话", when: "notTerminal" },
  { command: "session.search", keys: "mod+f", title: "会话内搜索", group: "会话", when: "notTerminal" },
  { command: "pane.terminal", keys: "ctrl+`", title: "终端窗格", group: "窗格", when: "always" },
  { command: "pane.files", keys: "mod+shift+e", title: "文件窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.diff", keys: "mod+shift+g", title: "差异窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.tasks", keys: "mod+shift+b", title: "后台任务窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.sidechat", keys: "mod+shift+k", title: "侧栏对话窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.toggleArea", keys: "mod+\\", title: "显示/收起工作区", group: "窗格", when: "always" },
  { command: "pane.closeAll", keys: "mod+alt+b", title: "关闭所有窗格", group: "窗格", when: "always" },
  { command: "pane.maximize", keys: "mod+alt+e", title: "最大化/还原当前窗格", group: "窗格", when: "always" },
  { command: "composer.model", keys: "mod+shift+m", title: "模型选择器", group: "输入框", when: "notTerminal" },
  { command: "composer.stash", keys: "mod+shift+s", title: "暂存草稿", group: "输入框", when: "notTerminal" },
  { command: "terminal.new", keys: "ctrl+shift+`", title: "新终端", group: "终端", when: "always" },
];

type Modifier = "ctrl" | "meta" | "alt" | "shift";
const MODIFIERS: Modifier[] = ["ctrl", "meta", "alt", "shift"];

function parse(keys: string): { mods: Set<Modifier>; key: string } {
  const parts = keys.split("+");
  const key = parts.pop()!;
  return { mods: new Set(parts.map((p) => (p === "mod" ? (isMac ? "meta" : "ctrl") : (p as Modifier)))), key };
}

// The physical key, for when Shift or Option changes what e.key says ("{" for "[", "∫" for "b").
const CODES: Record<string, string> = {
  "`": "Backquote",
  "[": "BracketLeft",
  "]": "BracketRight",
  ",": "Comma",
  ".": "Period",
  "/": "Slash",
  ";": "Semicolon",
  "'": "Quote",
  "\\": "Backslash",
  "-": "Minus",
  "=": "Equal",
};

function codeOf(key: string): string {
  if (/^[a-z]$/.test(key)) return `Key${key.toUpperCase()}`;
  if (/^[0-9]$/.test(key)) return `Digit${key}`;
  return CODES[key] ?? key;
}

export function matches(e: KeyboardEvent, keys: string): boolean {
  const { mods, key } = parse(keys);
  const held = { ctrl: e.ctrlKey, meta: e.metaKey, alt: e.altKey, shift: e.shiftKey };
  if (MODIFIERS.some((m) => held[m] !== mods.has(m))) return false;
  return e.key.toLowerCase() === key || e.code === codeOf(key);
}

const MAC_SYMBOLS: Record<string, string> = { mod: "⌘", ctrl: "⌃", alt: "⌥", shift: "⇧", meta: "⌘" };
const NAMES: Record<string, string> = { mod: "Ctrl", ctrl: "Ctrl", alt: "Alt", shift: "Shift", meta: "Win" };

/** The keys as caps: ["⌘", "⇧", "["] on a Mac, ["Ctrl", "Shift", "["] elsewhere. */
export function keyCaps(keys: string): string[] {
  const parts = keys.split("+");
  const key = parts.pop()!;
  const names = isMac ? MAC_SYMBOLS : NAMES;
  return [...parts.map((p) => names[p]!), key.length === 1 ? key.toUpperCase() : key[0]!.toUpperCase() + key.slice(1)];
}

/** "⌘⇧[" on a Mac, "Ctrl+Shift+[" elsewhere. */
export function keysLabel(keys: string): string {
  return keyCaps(keys).join(isMac ? "" : "+");
}

/** Handlers by command; the last registered one runs. */
const handlers = new Map<CommandId, (() => void)[]>();

/** Makes run the command's handler until the returned function is called. */
export function register(command: CommandId, run: () => void): () => void {
  if (handlers.size === 0) window.addEventListener("keydown", onKeydown, { capture: true });
  handlers.set(command, [...(handlers.get(command) ?? []), run]);
  return () => {
    const rest = handlers.get(command)!.filter((h) => h !== run);
    if (rest.length > 0) handlers.set(command, rest);
    else handlers.delete(command);
    if (handlers.size === 0) window.removeEventListener("keydown", onKeydown, { capture: true });
  };
}

/** Does what the command's shortcut does, through whichever component registered it last. */
export function run(command: CommandId) {
  handlers.get(command)?.at(-1)?.();
}

/** Runs run on the command's shortcut while the component is mounted and enabled. */
export function useCommand(command: CommandId, run: () => void, enabled = true) {
  const latest = useRef(run);
  useEffect(() => {
    latest.current = run;
  });
  useEffect(() => {
    if (!enabled) return;
    return register(command, () => latest.current());
  }, [command, enabled]);
}

function inTerminal(): boolean {
  return document.activeElement?.closest("[data-terminal]") != null;
}

// In inputs too: mod+k in the composer opens the palette.
export function onKeydown(e: KeyboardEvent) {
  if (e.isComposing) return;
  const terminal = inTerminal();
  for (const b of BINDINGS) {
    const run = handlers.get(b.command)?.at(-1);
    if (!run || (b.when === "terminal" && !terminal) || (b.when === "notTerminal" && terminal) || !matches(e, b.keys)) continue;
    e.preventDefault();
    e.stopPropagation();
    run();
    return;
  }
}
