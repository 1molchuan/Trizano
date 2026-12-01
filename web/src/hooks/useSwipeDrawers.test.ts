import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { EDGE_PX, FLING, ignoresTouch, inEdge, openness, settlesOpen, velocityOf } from "./useSwipeDrawers";

interface Fake {
  tag: string;
  parent?: Element | null;
  attrs?: string[];
  scrollWidth?: number;
  clientWidth?: number;
  overflowX?: string;
}

/** An element as ignoresTouch reads one. */
function element({ tag, parent = null, attrs = [], scrollWidth = 100, clientWidth = 100, overflowX = "visible" }: Fake): Element {
  return { nodeType: 1, tagName: tag, parentElement: parent, hasAttribute: (a: string) => attrs.includes(a), scrollWidth, clientWidth, overflowX } as unknown as Element;
}

let selection = { isCollapsed: true };

beforeEach(() => {
  selection = { isCollapsed: true };
  vi.stubGlobal("window", { getSelection: () => selection });
  vi.stubGlobal("getComputedStyle", (el: { overflowX: string }) => ({ overflowX: el.overflowX }));
});
afterEach(() => vi.unstubAllGlobals());

describe("ignoresTouch", () => {
  const page = element({ tag: "DIV" });

  it("takes a touch on the page, on an SVG icon in it, and on its text", () => {
    expect(ignoresTouch(page)).toBe(false);
    const icon = element({ tag: "svg", parent: element({ tag: "BUTTON", parent: page }) });
    expect(ignoresTouch(element({ tag: "path", parent: icon }))).toBe(false);
    expect(ignoresTouch({ nodeType: 3, parentElement: page } as unknown as EventTarget)).toBe(false);
  });

  it("leaves fields, terminals and marked blocks their touches, from an SVG or text inside them too", () => {
    const terminal = element({ tag: "DIV", parent: page, attrs: ["data-terminal"] });
    expect(ignoresTouch(element({ tag: "svg", parent: terminal }))).toBe(true);
    expect(ignoresTouch({ nodeType: 3, parentElement: element({ tag: "PRE", parent: page }) } as unknown as EventTarget)).toBe(true);
    expect(ignoresTouch(element({ tag: "TEXTAREA", parent: page }))).toBe(true);
    expect(ignoresTouch(element({ tag: "SPAN", parent: element({ tag: "DIV", attrs: ["data-no-swipe"] }) }))).toBe(true);
  });

  it("leaves what scrolls sideways its touches, not what only overflows", () => {
    expect(ignoresTouch(element({ tag: "SPAN", parent: element({ tag: "DIV", scrollWidth: 400, clientWidth: 200, overflowX: "auto" }) }))).toBe(true);
    expect(ignoresTouch(element({ tag: "SPAN", parent: element({ tag: "DIV", scrollWidth: 400, clientWidth: 200, overflowX: "hidden" }) }))).toBe(false);
  });

  it("leaves a selection alone", () => {
    selection = { isCollapsed: false };
    expect(ignoresTouch(page)).toBe(true);
  });
});

describe("inEdge", () => {
  it("leaves the screen's sides to the OS's Back gesture", () => {
    expect(inEdge(EDGE_PX - 1, 390)).toBe(true);
    expect(inEdge(390 - EDGE_PX + 1, 390)).toBe(true);
    expect(inEdge(EDGE_PX, 390)).toBe(false);
    expect(inEdge(200, 390)).toBe(false);
  });
});

describe("velocityOf", () => {
  it("measures over the last 80ms only", () => {
    const samples = [
      { x: 0, t: 0 },
      { x: 10, t: 100 },
      { x: 30, t: 140 },
      { x: 50, t: 180 },
    ];
    expect(velocityOf(samples)).toBeCloseTo(0.5);
  });

  it("is still for a finger that rested before letting go", () => {
    expect(velocityOf([{ x: 0, t: 0 }, { x: 100, t: 50 }, { x: 100, t: 300 }])).toBe(0);
    expect(velocityOf([{ x: 40, t: 10 }])).toBe(0);
  });
});

describe("openness", () => {
  it("follows the finger 1:1 between shut and open", () => {
    expect(openness("left", 0, 120, 300)).toBe(120);
    expect(openness("left", 300, -100, 300)).toBe(200);
    expect(openness("right", 0, -120, 390)).toBe(120);
    expect(openness("right", 390, 100, 390)).toBe(290);
  });

  it("stops at either end", () => {
    expect(openness("left", 0, -50, 300)).toBe(0);
    expect(openness("left", 300, 80, 300)).toBe(300);
    expect(openness("right", 0, 80, 390)).toBe(0);
  });
});

describe("settlesOpen", () => {
  it("goes by distance when let go slowly", () => {
    expect(settlesOpen("left", 160, 300, 0)).toBe(true);
    expect(settlesOpen("left", 140, 300, 0.1)).toBe(false);
    expect(settlesOpen("right", 200, 390, -0.1)).toBe(true);
  });

  it("goes the way a fling went whatever the distance, back when reversed", () => {
    expect(settlesOpen("left", 40, 300, FLING)).toBe(true);
    expect(settlesOpen("left", 280, 300, -FLING)).toBe(false);
    expect(settlesOpen("right", 40, 390, -FLING)).toBe(true);
    expect(settlesOpen("right", 380, 390, FLING)).toBe(false);
  });
});
