import { describe, expect, it } from "vitest";

import { fuzzyMatch } from "./fuzzy";

describe("fuzzyMatch", () => {
  it("matches a subsequence ignoring case and spaces", () => {
    expect(fuzzyMatch("ABC", "a-b-c")?.positions).toEqual([0, 2, 4]);
    expect(fuzzyMatch("终端 字号", "终端 · 字号")?.positions).toEqual([0, 1, 5, 6]);
    expect(fuzzyMatch("acb", "abc")).toBeNull();
  });

  it("matches everything with an empty query", () => {
    expect(fuzzyMatch("", "x")).toEqual({ score: 0, positions: [] });
  });

  it("prefers runs, word starts and the file name", () => {
    const score = (q: string, t: string) => fuzzyMatch(q, t)!.score;
    expect(score("main", "src/main.go")).toBeGreaterThan(score("main", "m/a/i/n.go"));
    expect(score("fb", "fooBar")).toBeGreaterThan(score("fb", "fobar"));
    expect(fuzzyMatch("main", "main/src/main.go")?.positions).toEqual([9, 10, 11, 12]);
  });
});
