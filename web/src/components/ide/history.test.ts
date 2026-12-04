import { afterEach, describe, expect, it } from "vitest";

import { canGoBack, canGoForward, navHistory, pushLocation, stepBack, stepForward, type NavStack } from "./history";

afterEach(() => navHistory.clear("ws"));

describe("navigation history", () => {
  it("steps back and forward across files and distant lines", () => {
    let stack: NavStack = { entries: [], index: -1 };
    stack = pushLocation(stack, { path: "a.ts", line: 1, column: 1 });
    stack = pushLocation(stack, { path: "a.ts", line: 4, column: 5 });
    // Nearby edit updates in place instead of pushing a separate step.
    expect(stack.entries).toHaveLength(1);
    expect(stack.entries[0]).toEqual({ path: "a.ts", line: 4, column: 5 });

    stack = pushLocation(stack, { path: "a.ts", line: 30, column: 1 });
    stack = pushLocation(stack, { path: "b.ts", line: 10, column: 2 });
    expect(stack.entries).toHaveLength(3);
    expect(canGoBack(stack)).toBe(true);
    expect(canGoForward(stack)).toBe(false);

    const b1 = stepBack(stack);
    expect(b1.target).toEqual({ path: "a.ts", line: 30, column: 1 });
    const b2 = stepBack(b1.stack);
    expect(b2.target).toEqual({ path: "a.ts", line: 4, column: 5 });
    expect(canGoBack(b2.stack)).toBe(false);
    expect(canGoForward(b2.stack)).toBe(true);
    expect(stepBack(b2.stack).target).toBeUndefined();

    const f1 = stepForward(b2.stack);
    expect(f1.target).toEqual({ path: "a.ts", line: 30, column: 1 });
    const f2 = stepForward(f1.stack);
    expect(f2.target).toEqual({ path: "b.ts", line: 10, column: 2 });
    expect(stepForward(f2.stack).target).toBeUndefined();
  });

  it("truncates forward entries when navigating to a new location after going back", () => {
    navHistory.record("ws", { path: "a.ts", line: 1, column: 1 });
    navHistory.record("ws", { path: "b.ts", line: 1, column: 1 });
    navHistory.record("ws", { path: "c.ts", line: 1, column: 1 });

    expect(navHistory.back("ws")).toEqual({ path: "b.ts", line: 1, column: 1 });
    navHistory.record("ws", { path: "d.ts", line: 5, column: 1 });

    expect(navHistory.forward("ws")).toBeUndefined();
    expect(navHistory.state("ws").entries).toEqual([
      { path: "a.ts", line: 1, column: 1 },
      { path: "b.ts", line: 1, column: 1 },
      { path: "d.ts", line: 5, column: 1 },
    ]);
  });
});
