import { describe, expect, it } from "vitest";

import { isTerminalResponse } from "./replayFilter";

describe("isTerminalResponse", () => {
  it("matches terminal query responses emitted by xterm.js", () => {
    for (const seq of [
      "\x1b[?1;2c", // DA1
      "\x1b[>0;276;0c", // DA2
      "\x1b[12;34R", // CPR
      "\x1b[?12;34R", // DECXCPR
      "\x1b[0n", // DSR status
      "\x1b[?2004;2$y", // DECRQM
      "\x1b[4;1$y", // ANSI DECRQM
      "\x1b[?0u", // Kitty keyboard query
      "\x1b[8;40;120t", // Window size report
      "\x1b]10;rgb:ffff/ffff/ffff\x07", // OSC 10 foreground
      "\x1b]11;rgb:1414/1515/1818\x1b\\", // OSC 11 background with ST
      "\x1b]4;1;rgb:cc/00/00\x07", // OSC 4 palette color
      "\x1bP>|xterm.js(6.0.0)\x1b\\", // XTVERSION
      "\x1bP!|00000000\x1b\\", // DA3
      "\x1b[?1;2c\x1b[>0;276;0c", // Concatenated responses
    ]) {
      expect(isTerminalResponse(seq), JSON.stringify(seq)).toBe(true);
    }
  });

  it("lets user input, control keys, navigation keys, and pastes through", () => {
    for (const input of [
      "",
      "a",
      "ls -la\r",
      "\x03", // Ctrl+C
      "\x1b", // Escape
      "\x1b[A", // Up arrow
      "\x1b[1;5C", // Ctrl+Right
      "\x1b[5~", // PageUp
      "\x1bOP", // F1
      "\x1b[200~echo hi\n\x1b[201~", // Bracketed paste
      "0;276;0c", // Plain text without ESC introducer
      "\x1b[>0;276;0c ls", // Trailing real input
    ]) {
      expect(isTerminalResponse(input), JSON.stringify(input)).toBe(false);
    }
  });
});
