import { afterEach, describe, expect, it, vi } from "vitest";

type Keys = Partial<Pick<KeyboardEvent, "type" | "key" | "code" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">> & {
  altGraph?: boolean;
};

function key(k: string, { altGraph = false, ...rest }: Keys = {}): KeyboardEvent {
  return {
    type: rest.type ?? "keydown",
    key: k,
    code: rest.code ?? (k.length === 1 ? `Key${k.toUpperCase()}` : k),
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    getModifierState: (m: string) => m === "AltGraph" && altGraph,
    ...rest,
  } as unknown as KeyboardEvent;
}

async function on(platform: "mac" | "windows") {
  vi.stubGlobal("navigator", {
    userAgent:
      platform === "mac"
        ? "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
        : "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
  });
  vi.resetModules();
  return import("./keyHandler");
}

afterEach(() => vi.unstubAllGlobals());

describe("terminalKeyAction", () => {
  it("delegates Ctrl+V, Ctrl+Shift+V, and Shift+Insert to browser paste on non-Mac", async () => {
    const { terminalKeyAction } = await on("windows");
    const opts = { hasSelection: false, canFind: true };
    expect(terminalKeyAction(key("v", { ctrlKey: true }), opts)).toBe("browser-paste");
    expect(terminalKeyAction(key("V", { ctrlKey: true, shiftKey: true }), opts)).toBe("browser-paste");
    expect(terminalKeyAction(key("Insert", { shiftKey: true }), opts)).toBe("browser-paste");
    // Non-ASCII keyboard layout falls back to physical code via matches().
    expect(terminalKeyAction(key("м", { ctrlKey: true, code: "KeyV" }), opts)).toBe("browser-paste");
  });

  it("handles Ctrl+C and Ctrl+Shift+C based on selection on non-Mac", async () => {
    const { terminalKeyAction } = await on("windows");
    expect(terminalKeyAction(key("c", { ctrlKey: true }), { hasSelection: true, canFind: true })).toBe("copy-clear");
    expect(terminalKeyAction(key("c", { ctrlKey: true }), { hasSelection: false, canFind: true })).toBe("xterm");
    expect(terminalKeyAction(key("C", { ctrlKey: true, shiftKey: true }), { hasSelection: true, canFind: true })).toBe("copy");
    expect(terminalKeyAction(key("C", { ctrlKey: true, shiftKey: true }), { hasSelection: false, canFind: true })).toBe("consume");
  });

  it("keeps macOS native Cmd shortcuts and Ctrl control keys untouched", async () => {
    const { terminalKeyAction } = await on("mac");
    const opts = { hasSelection: true, canFind: true };
    expect(terminalKeyAction(key("v", { ctrlKey: true }), opts)).toBe("xterm");
    expect(terminalKeyAction(key("c", { ctrlKey: true }), opts)).toBe("xterm");
    expect(terminalKeyAction(key("C", { ctrlKey: true, shiftKey: true }), opts)).toBe("xterm");
    expect(terminalKeyAction(key("f", { metaKey: true }), opts)).toBe("find");
    expect(terminalKeyAction(key("c", { metaKey: true }), opts)).toBe("xterm");
    expect(terminalKeyAction(key("c", { metaKey: true }), { ...opts, hasSelection: false })).toBe("consume");
    expect(terminalKeyAction(key("c", { ctrlKey: true }), { ...opts, hasSelection: false })).toBe("xterm");
  });

  it("handles find shortcut and ignores keyup and AltGr", async () => {
    const { terminalKeyAction } = await on("windows");
    expect(terminalKeyAction(key("F", { ctrlKey: true, shiftKey: true }), { hasSelection: false, canFind: true })).toBe("find");
    expect(terminalKeyAction(key("F", { ctrlKey: true, shiftKey: true }), { hasSelection: false, canFind: false })).toBe("xterm");
    expect(terminalKeyAction(key("v", { ctrlKey: true, type: "keyup" }), { hasSelection: false, canFind: true })).toBe("xterm");
    expect(terminalKeyAction(key("v", { ctrlKey: true, altKey: true, altGraph: true }), { hasSelection: false, canFind: true })).toBe("xterm");
  });
});
