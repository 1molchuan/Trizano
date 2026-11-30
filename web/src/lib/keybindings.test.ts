import { afterEach, describe, expect, it, vi } from "vitest";

type Keys = Partial<Pick<KeyboardEvent, "key" | "code" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey" | "isComposing">>;

const key = (k: Keys) =>
  ({ ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, isComposing: false, code: "", preventDefault: vi.fn(), stopPropagation: vi.fn(), ...k }) as unknown as KeyboardEvent;

/** The module as it loads on a Mac or elsewhere. */
async function on(platform: "mac" | "windows") {
  vi.stubGlobal("navigator", {
    userAgent: platform === "mac" ? "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" : "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
  });
  vi.resetModules();
  return import("./keybindings");
}

afterEach(() => vi.unstubAllGlobals());

describe("matches", () => {
  it("reads mod as ⌘ on a Mac and Ctrl elsewhere", async () => {
    const mac = await on("mac");
    expect(mac.matches(key({ key: "k", code: "KeyK", metaKey: true }), "mod+k")).toBe(true);
    expect(mac.matches(key({ key: "k", code: "KeyK", ctrlKey: true }), "mod+k")).toBe(false);
    const win = await on("windows");
    expect(win.matches(key({ key: "k", code: "KeyK", ctrlKey: true }), "mod+k")).toBe(true);
    expect(win.matches(key({ key: "k", code: "KeyK", ctrlKey: true, shiftKey: true }), "mod+k")).toBe(false);
  });

  it("knows the key Shift or Option turned into another character", async () => {
    const mac = await on("mac");
    expect(mac.matches(key({ key: "{", code: "BracketLeft", metaKey: true, shiftKey: true }), "mod+shift+[")).toBe(true);
    expect(mac.matches(key({ key: "}", code: "BracketRight", metaKey: true, shiftKey: true }), "mod+shift+[")).toBe(false);
    expect(mac.matches(key({ key: "∫", code: "KeyB", metaKey: true, altKey: true }), "mod+alt+b")).toBe(true);
  });

  it("tells the backquote shortcuts apart", async () => {
    const win = await on("windows");
    expect(win.matches(key({ key: "`", code: "Backquote", ctrlKey: true }), "ctrl+`")).toBe(true);
    expect(win.matches(key({ key: "~", code: "Backquote", ctrlKey: true, shiftKey: true }), "ctrl+`")).toBe(false);
    expect(win.matches(key({ key: "~", code: "Backquote", ctrlKey: true, shiftKey: true }), "ctrl+shift+`")).toBe(true);
  });

  it("matches the backslash shortcut for toggling the work area", async () => {
    const mac = await on("mac");
    expect(mac.matches(key({ key: "\\", code: "Backslash", metaKey: true }), "mod+\\")).toBe(true);
    expect(mac.keysLabel("mod+\\")).toBe("⌘\\");
    const win = await on("windows");
    expect(win.matches(key({ key: "\\", code: "Backslash", ctrlKey: true }), "mod+\\")).toBe(true);
    expect(win.keysLabel("mod+\\")).toBe("Ctrl+\\");
  });
});

describe("keysLabel", () => {
  it("uses symbols on a Mac and names elsewhere", async () => {
    expect((await on("mac")).keysLabel("mod+shift+[")).toBe("⌘⇧[");
    expect((await on("mac")).keysLabel("ctrl+`")).toBe("⌃`");
    expect((await on("windows")).keysLabel("mod+shift+[")).toBe("Ctrl+Shift+[");
    expect((await on("windows")).keysLabel("mod+alt+e")).toBe("Ctrl+Alt+E");
  });
});

describe("onKeydown", () => {
  /** The document with focus inside a terminal or not. */
  const focus = (terminal: boolean) =>
    vi.stubGlobal("document", { activeElement: { closest: (sel: string) => (terminal && sel === "[data-terminal]" ? {} : null) } });

  async function setup() {
    vi.stubGlobal("window", { addEventListener: vi.fn(), removeEventListener: vi.fn() });
    const kb = await on("windows");
    const palette = vi.fn();
    const pane = vi.fn();
    const release = [kb.register("palette.toggle", palette), kb.register("pane.terminal", pane)];
    return { kb, palette, pane, release };
  }

  it("runs a terminal-excluded shortcut only outside the terminal", async () => {
    const { kb, palette } = await setup();
    focus(true);
    kb.onKeydown(key({ key: "k", code: "KeyK", ctrlKey: true }));
    expect(palette).not.toHaveBeenCalled();
    focus(false);
    const e = key({ key: "k", code: "KeyK", ctrlKey: true });
    kb.onKeydown(e);
    expect(palette).toHaveBeenCalledOnce();
    expect(e.preventDefault).toHaveBeenCalled();
  });

  it("runs an always shortcut inside the terminal too", async () => {
    const { kb, pane } = await setup();
    focus(true);
    kb.onKeydown(key({ key: "`", code: "Backquote", ctrlKey: true }));
    expect(pane).toHaveBeenCalledOnce();
  });

  it("runs the handler registered last, and none while composing", async () => {
    const { kb, palette } = await setup();
    focus(false);
    const later = vi.fn();
    const release = kb.register("palette.toggle", later);
    kb.onKeydown(key({ key: "k", code: "KeyK", ctrlKey: true, isComposing: true }));
    kb.onKeydown(key({ key: "k", code: "KeyK", ctrlKey: true }));
    expect(later).toHaveBeenCalledOnce();
    release();
    kb.onKeydown(key({ key: "k", code: "KeyK", ctrlKey: true }));
    expect(palette).toHaveBeenCalledOnce();
  });

  it("leaves shortcuts nobody registered to the page", async () => {
    const { kb } = await setup();
    focus(false);
    const e = key({ key: "p", code: "KeyP", ctrlKey: true });
    kb.onKeydown(e);
    expect(e.preventDefault).not.toHaveBeenCalled();
  });
});
