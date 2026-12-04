import { describe, expect, it } from "vitest";

import { layoutCommits, type GraphCommit } from "./commitGraph";

const c = (sha: string, ...parents: string[]): GraphCommit => ({ sha, parents });

describe("layoutCommits", () => {
  it("lays out linear history in a single straight column", () => {
    const { rows, state } = layoutCommits([c("c3", "c2"), c("c2", "c1"), c("c1")]);

    expect(rows.map((r) => ({ sha: r.sha, col: r.col, color: r.color, columns: r.columns }))).toEqual([
      { sha: "c3", col: 0, color: 0, columns: 1 },
      { sha: "c2", col: 0, color: 0, columns: 1 },
      { sha: "c1", col: 0, color: 0, columns: 1 },
    ]);
    expect(rows[0]!.incoming).toEqual([]);
    expect(rows[0]!.outgoing).toEqual([{ toCol: 0, color: 0 }]);
    expect(rows[1]!.incoming).toEqual([{ fromCol: 0, color: 0 }]);
    expect(rows[1]!.outgoing).toEqual([{ toCol: 0, color: 0 }]);
    expect(rows[2]!.incoming).toEqual([{ fromCol: 0, color: 0 }]);
    expect(rows[2]!.outgoing).toEqual([]);
    expect(state.lanes).toEqual([]);
  });

  it("opens a slot on merge, keeps first parent straight, and converges back freeing extra slots", () => {
    // M merges B1 into A2; both A2 and B1 descend from A1.
    const { rows, state } = layoutCommits([
      c("m", "a2", "b1"),
      c("b1", "a1"),
      c("a2", "a1"),
      c("a1", "a0"),
      c("a0"),
    ]);

    expect(rows[0]).toMatchObject({
      sha: "m",
      col: 0,
      color: 0,
      columns: 2,
      incoming: [],
      outgoing: [
        { toCol: 0, color: 0 },
        { toCol: 1, color: 1 },
      ],
      passThrough: [],
    });
    expect(rows[1]).toMatchObject({
      sha: "b1",
      col: 1,
      color: 1,
      columns: 2,
      incoming: [{ fromCol: 1, color: 1 }],
      outgoing: [{ toCol: 1, color: 1 }],
      passThrough: [{ col: 0, color: 0 }],
    });
    expect(rows[2]).toMatchObject({
      sha: "a2",
      col: 0,
      color: 0,
      columns: 2,
      incoming: [{ fromCol: 0, color: 0 }],
      outgoing: [{ toCol: 0, color: 0 }],
      passThrough: [{ col: 1, color: 1 }],
    });
    expect(rows[3]).toMatchObject({
      sha: "a1",
      col: 0,
      color: 0,
      columns: 2,
      incoming: [
        { fromCol: 0, color: 0 },
        { fromCol: 1, color: 1 },
      ],
      outgoing: [{ toCol: 0, color: 0 }],
      passThrough: [],
    });
    // Freed slot 1 is gone on the ancestor row.
    expect(rows[4]).toMatchObject({ sha: "a0", col: 0, columns: 1, outgoing: [] });
    expect(state.lanes).toEqual([]);
  });

  it("handles interleaved branches, reuses existing waiting slots on merge, and reclaims freed holes", () => {
    // Three interleaved tips (f1, m1 merging a1 & x, g1) sharing ancestors, plus a later branch d1 reusing freed slot.
    const { rows, state } = layoutCommits([
      c("f1", "x"),
      c("m1", "a1", "x"),
      c("g1", "y"),
      c("a1", "x"),
      c("x", "base"),
      c("d1", "y"),
      c("y", "base"),
      c("base"),
    ]);

    // f1 takes col 0 waiting for x.
    expect(rows[0]).toMatchObject({ sha: "f1", col: 0, color: 0 });
    // m1 opens col 1; its 2nd parent x reuses col 0 instead of opening col 2.
    expect(rows[1]).toMatchObject({
      sha: "m1",
      col: 1,
      color: 1,
      columns: 2,
      passThrough: [{ col: 0, color: 0 }],
      outgoing: [
        { toCol: 1, color: 1 },
        { toCol: 0, color: 0 },
      ],
    });
    // g1 takes col 2 while cols 0 and 1 pass through.
    expect(rows[2]).toMatchObject({
      sha: "g1",
      col: 2,
      color: 2,
      passThrough: [
        { col: 0, color: 0 },
        { col: 1, color: 1 },
      ],
    });
    // x converges cols 0 and 1 into col 0, freeing col 1 while col 2 (waiting for y) stays in place.
    expect(rows[4]).toMatchObject({
      sha: "x",
      col: 0,
      color: 0,
      incoming: [
        { fromCol: 0, color: 0 },
        { fromCol: 1, color: 1 },
      ],
      passThrough: [{ col: 2, color: 2 }],
    });
    // d1 reuses the freed middle slot 1 with stable color 1.
    expect(rows[5]).toMatchObject({
      sha: "d1",
      col: 1,
      color: 1,
      passThrough: [
        { col: 0, color: 0 },
        { col: 2, color: 2 },
      ],
    });
    // y converges cols 1 and 2 into col 1 and frees col 2.
    expect(rows[6]).toMatchObject({
      sha: "y",
      col: 1,
      incoming: [
        { fromCol: 1, color: 1 },
        { fromCol: 2, color: 2 },
      ],
      passThrough: [{ col: 0, color: 0 }],
    });
    // base converges cols 0 and 1 and closes the graph.
    expect(rows[7]).toMatchObject({
      sha: "base",
      col: 0,
      incoming: [
        { fromCol: 0, color: 0 },
        { fromCol: 1, color: 1 },
      ],
      outgoing: [],
    });
    expect(state.lanes).toEqual([]);
  });

  it("handles multiple orphan roots cleanly", () => {
    const { rows, state } = layoutCommits([
      c("a2", "a1"),
      c("b2", "b1"),
      c("a1"),
      c("b1"),
      c("c1"),
    ]);

    expect(rows[2]).toMatchObject({
      sha: "a1",
      col: 0,
      incoming: [{ fromCol: 0, color: 0 }],
      outgoing: [],
      passThrough: [{ col: 1, color: 1 }],
    });
    expect(rows[3]).toMatchObject({
      sha: "b1",
      col: 1,
      incoming: [{ fromCol: 1, color: 1 }],
      outgoing: [],
      passThrough: [],
    });
    // After both roots close, a third orphan root starts back at col 0.
    expect(rows[4]).toMatchObject({
      sha: "c1",
      col: 0,
      columns: 1,
      incoming: [],
      outgoing: [],
      passThrough: [],
    });
    expect(state.lanes).toEqual([]);
  });

  it("produces identical rows and state when paged across two calls vs a single pass", () => {
    const commits = [
      c("m2", "a3", "c2"),
      c("c2", "c1"),
      c("a3", "m1"),
      c("m1", "a2", "b1"),
      c("b1", "a1"),
      c("c1", "a1"),
      c("a2", "a1"),
      c("a1"),
    ];

    const full = layoutCommits(commits);

    for (const splitAt of [1, 2, 4, 6]) {
      const page1 = layoutCommits(commits.slice(0, splitAt));
      const snapshot = [...page1.state.lanes];
      const page2 = layoutCommits(commits.slice(splitAt), page1.state);

      expect(page1.state.lanes).toEqual(snapshot);
      expect([...page1.rows, ...page2.rows]).toEqual(full.rows);
      expect(page2.state).toEqual(full.state);
    }
  });
});
