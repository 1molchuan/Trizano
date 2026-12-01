import { describe, expect, it } from "vitest";

import { anchorCache, anchorRow, restoreBy, type RowBox } from "./scrollAnchor";

describe("anchorCache", () => {
  it("keeps the anchors used last, dropping the least recently set or read", () => {
    const cache = anchorCache(2);
    cache.set("a", { itemId: "1", offset: 0 });
    cache.set("b", { itemId: "2", offset: -10 });
    expect(cache.get("a")).toEqual({ itemId: "1", offset: 0 });
    cache.set("c", { itemId: "3", offset: 5 });
    expect(cache.get("b")).toBeUndefined();
    expect(cache.get("a")?.itemId).toBe("1");
    expect(cache.get("c")?.itemId).toBe("3");
  });

  it("replaces a key's anchor and forgets a deleted one", () => {
    const cache = anchorCache(2);
    cache.set("a", { itemId: "1", offset: 0 });
    cache.set("a", { itemId: "9", offset: 3 });
    expect(cache.get("a")).toEqual({ itemId: "9", offset: 3 });
    cache.delete("a");
    expect(cache.get("a")).toBeUndefined();
  });

  it("holds fifty by default", () => {
    const cache = anchorCache();
    for (let i = 0; i < 51; i++) cache.set(`s${i}`, { itemId: String(i), offset: 0 });
    expect(cache.get("s0")).toBeUndefined();
    expect(cache.get("s1")?.itemId).toBe("1");
  });
});

describe("anchorRow", () => {
  const pick = (boxes: RowBox[]) => anchorRow(boxes.length, (i) => boxes[i]!);

  it("picks the row the top of the view cuts through", () => {
    expect(pick([{ top: -300, bottom: -100 }, { top: -80, bottom: 40 }, { top: 60, bottom: 200 }])).toBe(1);
  });

  it("picks the next row when the top of the view falls in the gap between two", () => {
    expect(pick([{ top: -300, bottom: -20 }, { top: 12, bottom: 200 }])).toBe(1);
  });

  it("picks a row nested in another when it reaches the top of the view", () => {
    // A work group (0) holding entries (1, 2): the entry the view starts in is more precise.
    expect(pick([{ top: -200, bottom: 300 }, { top: -200, bottom: -150 }, { top: -140, bottom: 30 }, { top: 300, bottom: 400 }])).toBe(2);
  });

  it("picks the first row when the view starts above every row, and none past the last", () => {
    expect(pick([{ top: 24, bottom: 80 }])).toBe(0);
    expect(pick([{ top: -200, bottom: -100 }])).toBeUndefined();
    expect(pick([])).toBeUndefined();
  });
});

describe("restoreBy", () => {
  it("scrolls the row back to where it sat", () => {
    expect(restoreBy({ itemId: "1", offset: -40 }, 260)).toBe(300);
    expect(restoreBy({ itemId: "1", offset: 20 }, 20)).toBe(0);
  });
});
