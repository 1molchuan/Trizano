import { afterEach, describe, expect, it, vi } from "vitest";

type Keys = Partial<Pick<KeyboardEvent, "key" | "code" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey" | "isComposing" | "keyCode">> & {
  altGraph?: boolean;
};

const key = ({ altGraph = false, ...k }: Keys) =>
  ({
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    isComposing: false,
    code: "",
    getModifierState: (m: string) => m === "AltGraph" && altGraph,
    preventDefault: vi.fn(),
    stopPropagation: vi.fn(),
    ...k,
  }) as unknown as KeyboardEvent;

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

  it("lets AltGr type its characters outside a Mac", async () => {
    const win = await on("windows");
    // German AltGr+8 types "[", and Windows reports it as Ctrl+Alt.
    expect(win.matches(key({ key: "[", code: "Digit8", ctrlKey: true, altKey: true, altGraph: true }), "mod+alt+[")).toBe(false);
    expect(win.matches(key({ key: "€", code: "KeyE", ctrlKey: true, altKey: true, altGraph: true }), "mod+alt+e")).toBe(false);
    expect(win.matches(key({ key: "e", code: "KeyE", ctrlKey: true, altKey: true }), "mod+alt+e")).toBe(true);
    // Firefox on a Mac may call Option AltGraph; it stays a shortcut modifier there.
    const mac = await on("mac");
    expect(mac.matches(key({ key: "´", code: "KeyE", metaKey: true, altKey: true, altGraph: true }), "mod+alt+e")).toBe(true);
  });

  it("follows the layout's letters and falls back to the physical key only where e.key cannot tell", async () => {
    const mac = await on("mac");
    // Dvorak types x on QWERTY's B: ⌘X is cut, not the sidebar.
    expect(mac.matches(key({ key: "x", code: "KeyB", metaKey: true }), "mod+b")).toBe(false);
    expect(mac.matches(key({ key: "b", code: "KeyN", metaKey: true }), "mod+b")).toBe(true);
    // A Cyrillic layout types no ASCII there, so the physical key decides.
    const win = await on("windows");
    expect(win.matches(key({ key: "л", code: "KeyK", ctrlKey: true }), "mod+k")).toBe(true);
    // A dead key names no character either.
    expect(win.matches(key({ key: "Dead", code: "Backquote", ctrlKey: true }), "ctrl+`")).toBe(true);
  });

  it("matches the backslash shortcut for toggling the work area", async () => {
    const mac = await on("mac");
    expect(mac.matches(key({ key: "\\", code: "Backslash", metaKey: true }), "mod+\\")).toBe(true);
    expect(mac.keysLabel("mod+\\")).toBe("⌘\\");
    const win = await on("windows");
    expect(win.matches(key({ key: "\\", code: "Backslash", ctrlKey: true }), "mod+\\")).toBe(true);
    expect(win.keysLabel("mod+\\")).toBe("Ctrl+\\");
  });

  it("matches the multi-pane split shortcuts across platforms", async () => {
    const mac = await on("mac");
    expect(mac.matches(key({ key: "∂", code: "KeyD", metaKey: true, altKey: true }), mac.keysOf("split.right"))).toBe(true);
    expect(mac.matches(key({ key: "Î", code: "KeyD", metaKey: true, altKey: true, shiftKey: true }), mac.keysOf("split.down"))).toBe(true);
    expect(mac.matches(key({ key: "≈", code: "KeyX", metaKey: true, altKey: true }), mac.keysOf("split.close"))).toBe(true);
    const win = await on("windows");
    expect(win.matches(key({ key: "d", code: "KeyD", ctrlKey: true, altKey: true }), win.keysOf("split.right"))).toBe(true);
    expect(win.matches(key({ key: "D", code: "KeyD", ctrlKey: true, altKey: true, shiftKey: true }), win.keysOf("split.down"))).toBe(true);
    expect(win.matches(key({ key: "x", code: "KeyX", ctrlKey: true, altKey: true }), win.keysOf("split.close"))).toBe(true);
  });
});

describe("keysLabel", () => {
  it("uses symbols on a Mac and names elsewhere", async () => {
    expect((await on("mac")).keysLabel("mod+shift+[")).toBe("⌘⇧[");
    expect((await on("mac")).keysLabel("ctrl+`")).toBe("⌃`");
    expect((await on("mac")).keysLabel("alt+arrowleft")).toBe("⌥←");
    expect((await on("windows")).keysLabel("mod+shift+[")).toBe("Ctrl+Shift+[");
    expect((await on("windows")).keysLabel("mod+alt+e")).toBe("Ctrl+Alt+E");
    expect((await on("windows")).keysLabel("alt+arrowright")).toBe("Alt+→");
  });
});

describe("onKeydown", () => {
  /** The document with focus inside a terminal or editor or neither, under a modal dialog or not. */
  const focus = (terminal: boolean, modal = false, editor = false) =>
    vi.stubGlobal("document", {
      activeElement: {
        closest: (sel: string) => ((terminal && sel === "[data-terminal]") || (editor && sel === "[data-editor]") ? {} : null),
      },
      querySelectorAll: () => (modal ? [{ contains: () => false }] : []),
    });

  async function setup(platform: "mac" | "windows" = "windows") {
    vi.stubGlobal("window", { addEventListener: vi.fn(), removeEventListener: vi.fn() });
    const kb = await on(platform);
    const palette = vi.fn();
    const pane = vi.fn();
    const release = [kb.register("palette.toggle", palette), kb.register("pane.terminal", pane)];
    return { kb, palette, pane, release };
  }

  it("leaves the keys to a modal dialog over the page, without the browser's own action on them", async () => {
    const { kb, palette, pane } = await setup();
    focus(false, true);
    const e = key({ key: "k", code: "KeyK", ctrlKey: true });
    kb.onKeydown(e);
    kb.onKeydown(key({ key: "`", code: "Backquote", ctrlKey: true }));
    expect(palette).not.toHaveBeenCalled();
    expect(pane).not.toHaveBeenCalled();
    // Ctrl+K would focus the browser's search bar; the dialog still gets the key.
    expect(e.preventDefault).toHaveBeenCalled();
    expect(e.stopPropagation).not.toHaveBeenCalled();
  });

  it("leaves Ctrl+\\ and Ctrl+/ to the shell outside a Mac, and keeps ⌘\\ on one", async () => {
    const win = await setup();
    const area = vi.fn();
    const shortcuts = vi.fn();
    win.kb.register("pane.toggleArea", area);
    win.kb.register("shortcuts.show", shortcuts);
    focus(true);
    const quit = key({ key: "\\", code: "Backslash", ctrlKey: true });
    win.kb.onKeydown(quit);
    win.kb.onKeydown(key({ key: "/", code: "Slash", ctrlKey: true }));
    expect(area).not.toHaveBeenCalled();
    expect(shortcuts).not.toHaveBeenCalled();
    expect(quit.preventDefault).not.toHaveBeenCalled();
    // Ctrl+` still toggles the terminal pane from inside it.
    win.kb.onKeydown(key({ key: "`", code: "Backquote", ctrlKey: true }));
    expect(win.pane).toHaveBeenCalledOnce();

    const mac = await setup("mac");
    const macArea = vi.fn();
    mac.kb.register("pane.toggleArea", macArea);
    focus(true);
    mac.kb.onKeydown(key({ key: "\\", code: "Backslash", metaKey: true }));
    expect(macArea).toHaveBeenCalledOnce();
  });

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
    // WKWebView ends a composition with a keydown that says so only by its keyCode.
    kb.onKeydown(key({ key: "k", code: "KeyK", ctrlKey: true, keyCode: 229 }));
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

  it("yields mod+f, mod+/, and mod+k to Monaco in the editor while keeping shell shortcuts", async () => {
    const { kb, palette } = await setup("mac");
    const search = vi.fn();
    const shortcuts = vi.fn();
    const newSession = vi.fn();
    const picker = vi.fn();
    const save = vi.fn();
    const sidebar = vi.fn();
    const settings = vi.fn();
    kb.register("session.search", search);
    kb.register("shortcuts.show", shortcuts);
    kb.register("session.new", newSession);
    kb.register("file.picker", picker);
    kb.register("file.save", save);
    kb.register("sidebar.toggle", sidebar);
    kb.register("settings.open", settings);

    focus(false, false, true);
    const find = key({ key: "f", code: "KeyF", metaKey: true });
    const comment = key({ key: "/", code: "Slash", metaKey: true });
    const chord = key({ key: "k", code: "KeyK", metaKey: true });
    const symbol = key({ key: "o", code: "KeyO", metaKey: true, shiftKey: true });
    kb.onKeydown(find);
    kb.onKeydown(comment);
    kb.onKeydown(chord);
    kb.onKeydown(symbol);
    expect(search).not.toHaveBeenCalled();
    expect(shortcuts).not.toHaveBeenCalled();
    expect(palette).not.toHaveBeenCalled();
    expect(newSession).not.toHaveBeenCalled();
    expect(find.preventDefault).not.toHaveBeenCalled();
    expect(comment.preventDefault).not.toHaveBeenCalled();
    expect(chord.preventDefault).not.toHaveBeenCalled();
    expect(symbol.preventDefault).not.toHaveBeenCalled();

    // Shell shortcuts still fire from inside the editor.
    kb.onKeydown(key({ key: "p", code: "KeyP", metaKey: true }));
    kb.onKeydown(key({ key: "s", code: "KeyS", metaKey: true }));
    kb.onKeydown(key({ key: "b", code: "KeyB", metaKey: true }));
    kb.onKeydown(key({ key: ",", code: "Comma", metaKey: true }));
    expect(picker).toHaveBeenCalledOnce();
    expect(save).toHaveBeenCalledOnce();
    expect(sidebar).toHaveBeenCalledOnce();
    expect(settings).toHaveBeenCalledOnce();
  });
});
