// The app's keyboard shortcuts in one table, and one window listener that
// runs whichever command a shortcut names, last registered handler first.

import { useEffect, useRef } from "react";

import { isMac } from "./platform";
import { isComposing } from "./utils";

export type CommandId =
  | "palette.toggle"
  | "file.picker"
  | "file.save"
  | "file.run"
  | "settings.open"
  | "shortcuts.show"
  | "sidebar.toggle"
  | "session.new"
  | "session.prev"
  | "session.next"
  | "pane.terminal"
  | "pane.files"
  | "pane.diff"
  | "pane.knowledge"
  | "pane.tasks"
  | "pane.sidechat"
  | "pane.services"
  | "pane.browser"
  | "pane.toggleArea"
  | "pane.closeAll"
  | "pane.maximize"
  | "split.right"
  | "split.down"
  | "split.close"
  | "editor.open"
  | "session.search"
  | "composer.model"
  | "composer.mode"
  | "composer.stash"
  | "terminal.new"
  | "nav.back"
  | "nav.forward";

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
  { command: "palette.toggle", keys: "/", title: "命令面板", group: "通用", when: "notTerminal" },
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
  { command: "pane.diff", keys: "mod+shift+g", title: "Git 窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.knowledge", keys: "mod+alt+k", title: "项目知识窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.tasks", keys: "mod+shift+b", title: "后台任务窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.sidechat", keys: "mod+shift+k", title: "侧栏对话窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.services", keys: "mod+shift+v", title: "服务窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.browser", keys: "mod+alt+w", title: "浏览器窗格", group: "窗格", when: "notTerminal" },
  { command: "pane.toggleArea", keys: "mod+\\", title: "显示/收起工作区", group: "窗格", when: "always" },
  { command: "pane.closeAll", keys: "mod+alt+b", title: "关闭所有窗格", group: "窗格", when: "always" },
  { command: "pane.maximize", keys: "mod+alt+e", title: "最大化/还原当前窗格", group: "窗格", when: "always" },
  { command: "split.right", keys: "mod+alt+d", title: "向右分屏", group: "窗格", when: "notTerminal" },
  { command: "split.down", keys: "mod+alt+shift+d", title: "向下分屏", group: "窗格", when: "notTerminal" },
  { command: "split.close", keys: "mod+alt+x", title: "关闭当前面板", group: "窗格", when: "notTerminal" },
  { command: "file.save", keys: "mod+s", title: "保存当前文件", group: "窗格", when: "notTerminal" },
  { command: "file.run", keys: "mod+r", title: "运行当前文件脚本", group: "窗格", when: "notTerminal" },
  { command: "composer.model", keys: "mod+shift+m", title: "模型选择器", group: "输入框", when: "notTerminal" },
  { command: "composer.mode", keys: "mod+shift+a", title: "权限模式", group: "输入框", when: "notTerminal" },
  { command: "composer.stash", keys: "mod+shift+s", title: "暂存草稿", group: "输入框", when: "notTerminal" },
  { command: "terminal.new", keys: "ctrl+shift+`", title: "新终端", group: "终端", when: "always" },
  { command: "nav.back", keys: "alt+arrowleft", title: "返回上一个编辑位置", group: "窗格", when: "notTerminal" },
  { command: "nav.forward", keys: "alt+arrowright", title: "前进到下一个编辑位置", group: "窗格", when: "notTerminal" },
];

/** The keys a command's shortcut takes. */
export function keysOf(command: CommandId): string {
  return BINDINGS.find((b) => b.command === command)!.keys;
}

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
  arrowleft: "ArrowLeft",
  arrowright: "ArrowRight",
  arrowup: "ArrowUp",
  arrowdown: "ArrowDown",
};

function codeOf(key: string): string {
  if (/^[a-z]$/.test(key)) return `Key${key.toUpperCase()}`;
  if (/^[0-9]$/.test(key)) return `Digit${key}`;
  return CODES[key] ?? key;
}

export function matches(e: KeyboardEvent, keys: string): boolean {
  // AltGr reads as Ctrl+Alt on Windows: it types €, [ or ] on European layouts and is no shortcut.
  // On a Mac, Option is a shortcut modifier and Firefox may report it as AltGraph.
  if (!isMac && e.getModifierState?.("AltGraph")) return false;
  const { mods, key } = parse(keys);
  const held = { ctrl: e.ctrlKey, meta: e.metaKey, alt: e.altKey, shift: e.shiftKey };
  if (MODIFIERS.some((m) => held[m] !== mods.has(m))) return false;
  if (e.key.toLowerCase() === key) return true;
  // The physical key only where e.key cannot name it: Option or Shift changed the character ("∫" for
  // b, "{" for [), or the layout types no ASCII there. Otherwise the layout's own letter wins, so ⌘X on
  // Dvorak, where X sits on QWERTY's B, cuts instead of toggling the sidebar.
  const changed = e.altKey || (e.shiftKey && !/^[a-z0-9]$/.test(key)) || !/^[\x20-\x7e]$/.test(e.key);
  return changed && e.code === codeOf(key);
}

/** Finding in a terminal: Ctrl+F is the shell's forward-char outside a Mac. */
export const TERMINAL_FIND_KEYS = isMac ? "mod+f" : "ctrl+shift+f";

const MAC_SYMBOLS: Record<string, string> = { mod: "⌘", ctrl: "⌃", alt: "⌥", shift: "⇧", meta: "⌘" };
const NAMES: Record<string, string> = { mod: "Ctrl", ctrl: "Ctrl", alt: "Alt", shift: "Shift", meta: "Win" };

const KEY_NAMES: Record<string, string> = {
  arrowleft: "←",
  arrowright: "→",
  arrowup: "↑",
  arrowdown: "↓",
};

/** The keys as caps: ["⌘", "⇧", "["] on a Mac, ["Ctrl", "Shift", "["] elsewhere. */
export function keyCaps(keys: string): string[] {
  const parts = keys.split("+");
  const key = parts.pop()!;
  const names = isMac ? MAC_SYMBOLS : NAMES;
  const cap = KEY_NAMES[key] ?? (key.length === 1 ? key.toUpperCase() : key[0]!.toUpperCase() + key.slice(1));
  return [...parts.map((p) => names[p]!), cap];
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

function inEditor(): boolean {
  return document.activeElement?.closest("[data-editor]") != null;
}

function inInput(): boolean {
  const el = document.activeElement as HTMLElement | null;
  return Boolean(el && (el.isContentEditable || el.closest("input, textarea, select")));
}

// Keys yielded to Monaco while focus is inside the editor (find/replace, comment, chord, goto line/symbol).
const EDITOR_KEYS = new Set(["mod+f", "mod+h", "mod+alt+f", "mod+/", "mod+k", "ctrl+g", "mod+shift+o"]);

// Popovers and sheets are dialogs too but leave the page usable (a sheet is the phone's sidebar or
// the narrow window's panes, which the shortcuts drive), so they do not count.
const MODAL = '[role="dialog"]:not([data-slot="popover-popup"]):not([data-slot="sheet-popup"]), [data-slot="alert-dialog-popup"]';

/**
 * A modal dialog over the page, or over el when given: the page's shortcuts stay
 * off while one is open, and the dialog gets the keys.
 */
export function modalOpen(el?: Element | null): boolean {
  return Array.from(document.querySelectorAll(MODAL)).some((modal) => !el || !modal.contains(el));
}

// Outside a Mac mod is Ctrl, and Ctrl with a letter, \ or / is the shell's: ^\ quits, ^/ undoes.
const TERMINAL_CTRL = /^[a-z\\/]$/;

/** Ctrl and one key the terminal reads as a control character. */
function terminalOwns(keys: string): boolean {
  if (isMac) return false;
  const { mods, key } = parse(keys);
  return mods.size === 1 && mods.has("ctrl") && TERMINAL_CTRL.test(key);
}

// In inputs too: mod+k in the composer opens the palette; bare keys like "/" stay out of inputs, editors and modals.
export function onKeydown(e: KeyboardEvent) {
  if (isComposing(e)) return;
  const modal = modalOpen();
  const terminal = inTerminal();
  const editor = inEditor();
  const input = inInput();
  for (const b of BINDINGS) {
    const run = handlers.get(b.command)?.at(-1);
    if (!run || (b.when === "terminal" && !terminal) || (b.when === "notTerminal" && terminal) || !matches(e, b.keys)) continue;
    if (terminal && terminalOwns(b.keys)) continue;
    if (editor && EDITOR_KEYS.has(b.keys)) continue;
    if (!b.keys.includes("+") && (input || editor || modal)) continue;
    // Under a modal the shortcut does nothing, and neither does what the browser has on its keys (⌘P prints);
    // the key still reaches the dialog, which may take it.
    e.preventDefault();
    if (modal) return;
    e.stopPropagation();
    run();
    return;
  }
}
