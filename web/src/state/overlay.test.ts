import { beforeEach, describe, expect, it, vi } from "vitest";

let keydown: ((e: KeyboardEvent) => void) | undefined;
let popup = false;
let focusInTerminal = false;

beforeEach(() => {
  keydown = undefined;
  popup = false;
  focusInTerminal = false;
  vi.stubGlobal("window", {
    addEventListener: (_: string, f: (e: KeyboardEvent) => void) => (keydown = f),
    removeEventListener: () => (keydown = undefined),
  });
  vi.stubGlobal("document", {
    querySelector: () => (popup ? {} : null),
    activeElement: { closest: (sel: string) => (sel === "[data-terminal]" && focusInTerminal ? {} : null) },
  });
  vi.resetModules();
});

const load = () => import("./overlay");

function esc(init: Partial<KeyboardEvent> = {}) {
  const e = { key: "Escape", defaultPrevented: false, isComposing: false, keyCode: 27, preventDefault: vi.fn(), ...init };
  keydown!(e as unknown as KeyboardEvent);
  return e;
}

describe("the overlay stack", () => {
  it("closes only the topmost layer per Esc, by level and then by age", async () => {
    const { pushOverlay } = await load();
    const closed: string[] = [];
    const drop = (name: string, level: "composer" | "approval" | "pane" | "bar") => pushOverlay({ level, close: () => closed.push(name) });
    const offBar = drop("bar", "bar");
    drop("composer", "composer");
    drop("pane", "pane");
    const offBar2 = drop("bar2", "bar");
    esc();
    expect(closed).toEqual(["bar2"]);
    offBar2();
    esc();
    expect(closed).toEqual(["bar2", "bar"]);
    offBar();
    esc();
    expect(closed).toEqual(["bar2", "bar", "pane"]);
  });

  it("passes over a layer that does not take Esc now", async () => {
    const { pushOverlay, topOverlay } = await load();
    let active = false;
    const closed: string[] = [];
    pushOverlay({ level: "composer", close: () => closed.push("composer") });
    pushOverlay({ level: "approval", close: () => closed.push("approval"), active: () => active });
    expect(topOverlay()?.level).toBe("composer");
    esc();
    active = true;
    esc();
    expect(closed).toEqual(["composer", "approval"]);
  });

  it("leaves Esc handled already, typed into an input method, or meant for a terminal", async () => {
    const { pushOverlay } = await load();
    const close = vi.fn();
    pushOverlay({ level: "pane", close });
    esc({ defaultPrevented: true });
    esc({ isComposing: true });
    focusInTerminal = true;
    esc();
    expect(close).not.toHaveBeenCalled();
    focusInTerminal = false;
    const e = esc();
    expect(close).toHaveBeenCalledOnce();
    expect(e.preventDefault).toHaveBeenCalled();
  });

  it("ignores other keys and stops listening once the last layer goes", async () => {
    const { pushOverlay } = await load();
    const close = vi.fn();
    const off = pushOverlay({ level: "bar", close });
    esc({ key: "Enter" });
    expect(close).not.toHaveBeenCalled();
    off();
    expect(keydown).toBeUndefined();
  });

  it("is not on top under an open popup", async () => {
    const { pushOverlay, isTopOverlay } = await load();
    pushOverlay({ level: "approval", close: () => {} });
    expect(isTopOverlay("approval")).toBe(true);
    popup = true;
    expect(isTopOverlay("approval")).toBe(false);
  });
});
