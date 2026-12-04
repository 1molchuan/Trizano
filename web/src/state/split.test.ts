import { beforeEach, describe, expect, it } from "vitest";

import {
  MAX_PANES,
  MIN_PANE_HEIGHT,
  MIN_PANE_WIDTH,
  clampRatio,
  countLeaves,
  dropZoneAt,
  focusedLeaf,
  leavesOf,
  minSize,
  paneFocused,
  sessionKeysInTree,
  splitOf,
  splitSession,
  useSplitSession,
} from "./split";
import { resetAppStore } from "./store";

beforeEach(() => splitSession.reset());

describe("split tree", () => {
  it("splits along rows and columns, focuses the new leaf, and gates focus per pane", () => {
    const firstId = useSplitSession.getState().focusedId;
    expect(paneFocused(firstId)).toBe(true);
    expect(paneFocused(undefined)).toBe(true);

    splitSession.openSession("n1", "sessions/a");
    const secondId = splitSession.split(firstId, "row")!;
    expect(countLeaves(useSplitSession.getState().root)).toBe(2);
    expect(useSplitSession.getState().focusedId).toBe(secondId);
    expect(focusedLeaf(useSplitSession.getState()).content).toEqual({ kind: "new" });
    expect(paneFocused(secondId)).toBe(true);
    expect(paneFocused(firstId)).toBe(false);
    expect(paneFocused(undefined)).toBe(true);

    const thirdId = splitSession.split(secondId, "col", {
      content: { kind: "session", nodeId: "n1", sessionName: "sessions/b" },
      before: true,
    })!;
    const root = useSplitSession.getState().root;
    expect(countLeaves(root)).toBe(3);
    expect(leavesOf(root).map((l) => l.id)).toEqual([firstId, thirdId, secondId]);
    expect(minSize(root)).toEqual({ width: MIN_PANE_WIDTH * 2, height: MIN_PANE_HEIGHT * 2 });
  });

  it("collapses parent branches on close and leaves a single pane intact", () => {
    const firstId = useSplitSession.getState().focusedId;
    splitSession.openSession("n1", "sessions/a");
    const secondId = splitSession.split(firstId, "row", { content: { kind: "session", nodeId: "n1", sessionName: "sessions/b" } })!;
    const thirdId = splitSession.split(secondId, "col", { content: { kind: "session", nodeId: "n1", sessionName: "sessions/c" } })!;

    // Closing the focused leaf collapses its parent branch and moves focus to its sibling.
    splitSession.close(thirdId);
    expect(countLeaves(useSplitSession.getState().root)).toBe(2);
    expect(useSplitSession.getState().focusedId).toBe(secondId);

    splitSession.close(secondId);
    expect(useSplitSession.getState().root.type).toBe("leaf");
    expect(useSplitSession.getState().focusedId).toBe(firstId);

    // Closing the sole remaining pane is a no-op.
    splitSession.close(firstId);
    expect(useSplitSession.getState().root.type).toBe("leaf");
    expect(focusedLeaf(useSplitSession.getState()).content).toEqual({ kind: "session", nodeId: "n1", sessionName: "sessions/a" });
  });

  it("enforces the 4-pane cap", () => {
    const p1 = useSplitSession.getState().focusedId;
    const p2 = splitSession.split(p1, "row")!;
    const p3 = splitSession.split(p1, "col")!;
    const p4 = splitSession.split(p2, "col")!;
    expect(countLeaves(useSplitSession.getState().root)).toBe(MAX_PANES);
    expect(splitSession.split(p3, "row")).toBeUndefined();
    expect(splitSession.split(p4, "col")).toBeUndefined();
    expect(countLeaves(useSplitSession.getState().root)).toBe(MAX_PANES);
  });

  it("focuses an already-open session instead of duplicating it across panes", () => {
    const p1 = useSplitSession.getState().focusedId;
    splitSession.openSession("n1", "sessions/a");
    const p2 = splitSession.split(p1, "row", { content: { kind: "session", nodeId: "n1", sessionName: "sessions/b" } })!;
    expect(useSplitSession.getState().focusedId).toBe(p2);

    // Opening or replacing with session a focuses p1 without replacing p2.
    expect(splitSession.openSession("n1", "sessions/a")).toBe(p1);
    expect(useSplitSession.getState().focusedId).toBe(p1);
    expect(leavesOf(useSplitSession.getState().root).map((l) => l.content)).toEqual([
      { kind: "session", nodeId: "n1", sessionName: "sessions/a" },
      { kind: "session", nodeId: "n1", sessionName: "sessions/b" },
    ]);

    // Splitting with session b focuses p2 without adding a 3rd pane.
    expect(splitSession.split(p1, "col", { content: { kind: "session", nodeId: "n1", sessionName: "sessions/b" } })).toBe(p2);
    expect(countLeaves(useSplitSession.getState().root)).toBe(2);
    expect(useSplitSession.getState().focusedId).toBe(p2);
    expect(sessionKeysInTree(useSplitSession.getState().root)).toEqual(new Set(["n1/sessions/a", "n1/sessions/b"]));
  });

  it("forgets deleted sessions or nodes, falling back to a single new-session pane when all go", () => {
    const p1 = useSplitSession.getState().focusedId;
    splitSession.openSession("n1", "sessions/a");
    const p2 = splitSession.split(p1, "row", { content: { kind: "session", nodeId: "n1", sessionName: "sessions/b" } })!;
    const p3 = splitSession.split(p2, "col", { content: { kind: "session", nodeId: "n2", sessionName: "sessions/c" } })!;

    // Unrelated forget leaves tree untouched.
    splitSession.forget("n1", "sessions/other");
    splitSession.forget("n3");
    expect(countLeaves(useSplitSession.getState().root)).toBe(3);

    // Forgetting one session collapses just its leaf.
    splitSession.forget("n1", "sessions/b");
    expect(countLeaves(useSplitSession.getState().root)).toBe(2);
    expect(leavesOf(useSplitSession.getState().root).map((l) => l.id)).toEqual([p1, p3]);

    // Forgetting a whole node removes every leaf on it.
    splitSession.forget("n1");
    expect(countLeaves(useSplitSession.getState().root)).toBe(1);
    expect(useSplitSession.getState().focusedId).toBe(p3);

    // Forgetting the last remaining session falls back to a single new-session draft.
    splitSession.forget("n2", "sessions/c");
    expect(countLeaves(useSplitSession.getState().root)).toBe(1);
    expect(focusedLeaf(useSplitSession.getState()).content).toEqual({ kind: "new" });

    // Signing out resets the split tree too.
    splitSession.openSession("n1", "sessions/x");
    splitSession.split(useSplitSession.getState().focusedId, "row");
    resetAppStore();
    expect(countLeaves(useSplitSession.getState().root)).toBe(1);
    expect(focusedLeaf(useSplitSession.getState()).content).toEqual({ kind: "new" });
  });

  it("validates stored trees and clamps ratios and drop zones", () => {
    expect(clampRatio(0.01)).toBe(0.15);
    expect(clampRatio(0.99)).toBe(0.85);
    expect(clampRatio(0.1, 320, 320, 1000)).toBeCloseTo(0.32);

    const rect = { left: 0, top: 0, width: 400, height: 400 };
    expect(dropZoneAt(rect, 200, 200, true, true)).toBe("center");
    expect(dropZoneAt(rect, 40, 200, true, true)).toBe("left");
    expect(dropZoneAt(rect, 360, 200, true, true)).toBe("right");
    expect(dropZoneAt(rect, 200, 40, true, true)).toBe("top");
    expect(dropZoneAt(rect, 200, 360, true, true)).toBe("bottom");
    // Unsplittable axes fall back to center replace.
    expect(dropZoneAt(rect, 40, 200, false, true)).toBe("center");

    const valid = splitOf({
      focusedId: "p2",
      root: {
        type: "branch",
        id: "b1",
        dir: "row",
        ratio: 0.4,
        a: { type: "leaf", id: "p1", content: { kind: "new" } },
        b: { type: "leaf", id: "p2", content: { kind: "session", nodeId: "n1", sessionName: "sessions/a" } },
      },
    });
    expect(valid?.focusedId).toBe("p2");

    // Duplicate session in persisted JSON is rejected.
    expect(
      splitOf({
        focusedId: "p1",
        root: {
          type: "branch",
          id: "b1",
          dir: "row",
          ratio: 0.5,
          a: { type: "leaf", id: "p1", content: { kind: "session", nodeId: "n1", sessionName: "sessions/a" } },
          b: { type: "leaf", id: "p2", content: { kind: "session", nodeId: "n1", sessionName: "sessions/a" } },
        },
      }),
    ).toBeUndefined();
  });
});
