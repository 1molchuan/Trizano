// Matches terminal query responses xterm.js emits synchronously while parsing
// output (DA1/DA2/DA3, XTVERSION/DCS, DSR/CPR, DECRQM, OSC color reports,
// Kitty keyboard mode, and window/cell size reports). Used during snapshot
// replay so historical queries in the scrollback do not inject stale replies
// into the shell while still letting real user input and paste through.

const SINGLE_RESPONSE = [
  // DA1: CSI ? Ps ; ... c
  String.raw`\x1b\[\?[\d;]*c`,
  // DA2: CSI > Ps ; ... c
  String.raw`\x1b\[>[\d;]*c`,
  // DSR / CPR: CSI [?] Ps ; ... R|n
  String.raw`\x1b\[\??[\d;]*[Rn]`,
  // DECRQM: CSI [?] Ps ; Pm $ y
  String.raw`\x1b\[\??[\d;]*\$y`,
  // Kitty keyboard query response: CSI ? flags u
  String.raw`\x1b\[\?\d+u`,
  // Window/cell size report: CSI 1..9 ; ... t
  String.raw`\x1b\[[1-9](?:;\d+)*t`,
  // OSC color report (OSC 4 / 10 / 11 / 12 / 17 / 19): OSC ... ; rgb:... BEL|ST
  String.raw`\x1b\](?:4;\d+|1[01279]);rgb:[^\x07\x1b]*(?:\x07|\x1b\\)`,
  // DCS replies (XTVERSION, DA3, DECRQSS): DCS ... ST|BEL
  String.raw`\x1bP[^\x1b\x07]*(?:\x1b\\|\x07)`,
].join("|");

const TERMINAL_RESPONSE_RE = new RegExp(`^(?:${SINGLE_RESPONSE})+$`);

/** Reports whether data consists solely of xterm.js query responses. */
export function isTerminalResponse(data: string): boolean {
  return data.length > 0 && TERMINAL_RESPONSE_RE.test(data);
}
