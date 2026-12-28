// Maps keydown events in xterm.js to clipboard, find, or pass-through actions
// so non-macOS browsers get native Ctrl+V/Ctrl+Shift+V/Shift+Insert paste and
// Ctrl+Shift+C / selection-aware Ctrl+C copy without breaking macOS shortcuts.

import { matches, TERMINAL_FIND_KEYS } from "~/lib/keybindings";
import { isMac } from "~/lib/platform";

export type TerminalKeyAction =
  | "xterm"
  | "find"
  | "browser-paste"
  | "copy"
  | "copy-clear"
  | "consume";

export function terminalKeyAction(
  e: KeyboardEvent,
  opts: { hasSelection: boolean; canFind: boolean },
): TerminalKeyAction {
  if (e.type !== "keydown") return "xterm";
  if (opts.canFind && matches(e, TERMINAL_FIND_KEYS)) return "find";
  // ⌘C with a selection is the browser's copy event, which xterm fills in. Without one it
  // would copy what an earlier right click left in xterm's textarea.
  if (isMac) return !opts.hasSelection && matches(e, "meta+c") ? "consume" : "xterm";

  // Native paste: returning false without preventDefault lets the browser fire
  // a paste event on xterm's textarea (bracketed paste, works off secure context).
  if (matches(e, "ctrl+v") || matches(e, "ctrl+shift+v") || matches(e, "shift+insert")) {
    return "browser-paste";
  }

  // Ctrl+Shift+C copies when text is selected and always blocks Chrome DevTools.
  if (matches(e, "ctrl+shift+c")) {
    return opts.hasSelection ? "copy" : "consume";
  }

  // Ctrl+C copies and then clears the selection when text is selected, otherwise sends ^C.
  if (matches(e, "ctrl+c")) {
    return opts.hasSelection ? "copy-clear" : "xterm";
  }

  return "xterm";
}
