package git

import (
	"slices"
	"testing"
)

func c(sha string, parents ...string) GraphCommit { return GraphCommit{sha, parents} }

type rowShape struct {
	SHA                 string
	Col, Color, Columns int
}

func shapes(rows []GraphRow) []rowShape {
	out := make([]rowShape, len(rows))
	for i, r := range rows {
		out[i] = rowShape{r.SHA, r.Col, r.Color, r.Columns}
	}
	return out
}

func edges(e ...int) []Edge {
	out := make([]Edge, len(e))
	for i, col := range e {
		out[i] = Edge{col, col}
	}
	return out
}

func lanes(cols ...int) []Lane {
	out := make([]Lane, len(cols))
	for i, col := range cols {
		out[i] = Lane{col, col}
	}
	return out
}

// row checks the parts of a row that a case names.
func row(t *testing.T, r GraphRow, sha string, col int, in []Edge, out []Edge, pass []Lane) {
	t.Helper()
	same(t, r.SHA, sha)
	same(t, [2]int{r.Col, r.Color}, [2]int{col, col})
	same(t, slices.Clone(r.Incoming), in)
	same(t, slices.Clone(r.Outgoing), out)
	same(t, slices.Clone(r.PassThrough), pass)
}

func TestLayoutCommits(t *testing.T) {
	t.Run("lays out linear history in a single straight column", func(t *testing.T) {
		l := LayoutCommits([]GraphCommit{c("c3", "c2"), c("c2", "c1"), c("c1")}, nil)
		same(t, shapes(l.Rows), []rowShape{{"c3", 0, 0, 1}, {"c2", 0, 0, 1}, {"c1", 0, 0, 1}})
		same(t, len(l.Rows[0].Incoming), 0)
		same(t, l.Rows[0].Outgoing, edges(0))
		same(t, l.Rows[1].Incoming, edges(0))
		same(t, l.Rows[1].Outgoing, edges(0))
		same(t, l.Rows[2].Incoming, edges(0))
		same(t, len(l.Rows[2].Outgoing), 0)
		same(t, len(l.State.Lanes), 0)
	})

	t.Run("opens a slot on merge, keeps first parent straight, and converges back freeing extra slots", func(t *testing.T) {
		// M merges B1 into A2; both A2 and B1 descend from A1.
		l := LayoutCommits([]GraphCommit{c("m", "a2", "b1"), c("b1", "a1"), c("a2", "a1"), c("a1", "a0"), c("a0")}, nil)
		r := l.Rows
		row(t, r[0], "m", 0, nil, edges(0, 1), nil)
		same(t, r[0].Columns, 2)
		row(t, r[1], "b1", 1, edges(1), edges(1), lanes(0))
		same(t, r[1].Columns, 2)
		row(t, r[2], "a2", 0, edges(0), edges(0), lanes(1))
		same(t, r[2].Columns, 2)
		row(t, r[3], "a1", 0, edges(0, 1), edges(0), nil)
		same(t, r[3].Columns, 2)
		// Freed slot 1 is gone on the ancestor row.
		same(t, [3]any{r[4].SHA, r[4].Col, r[4].Columns}, [3]any{"a0", 0, 1})
		same(t, len(r[4].Outgoing), 0)
		same(t, len(l.State.Lanes), 0)
	})

	t.Run("handles interleaved branches, reuses existing waiting slots on merge, and reclaims freed holes", func(t *testing.T) {
		// Three interleaved tips (f1, m1 merging a1 & x, g1) sharing ancestors, plus a later branch d1 reusing freed slot.
		l := LayoutCommits([]GraphCommit{
			c("f1", "x"), c("m1", "a1", "x"), c("g1", "y"), c("a1", "x"), c("x", "base"), c("d1", "y"), c("y", "base"), c("base"),
		}, nil)
		r := l.Rows
		// f1 takes col 0 waiting for x.
		same(t, [2]any{r[0].SHA, r[0].Col}, [2]any{"f1", 0})
		// m1 opens col 1; its 2nd parent x reuses col 0 instead of opening col 2.
		same(t, [2]any{r[1].SHA, r[1].Col}, [2]any{"m1", 1})
		same(t, r[1].Columns, 2)
		same(t, r[1].PassThrough, lanes(0))
		same(t, r[1].Outgoing, edges(1, 0))
		// g1 takes col 2 while cols 0 and 1 pass through.
		same(t, [2]any{r[2].SHA, r[2].Col}, [2]any{"g1", 2})
		same(t, r[2].PassThrough, lanes(0, 1))
		// x converges cols 0 and 1 into col 0, freeing col 1 while col 2 (waiting for y) stays in place.
		same(t, [2]any{r[4].SHA, r[4].Col}, [2]any{"x", 0})
		same(t, r[4].Incoming, edges(0, 1))
		same(t, r[4].PassThrough, lanes(2))
		// d1 reuses the freed middle slot 1 with stable color 1.
		same(t, [2]any{r[5].SHA, r[5].Col}, [2]any{"d1", 1})
		same(t, r[5].PassThrough, lanes(0, 2))
		// y converges cols 1 and 2 into col 1 and frees col 2.
		same(t, [2]any{r[6].SHA, r[6].Col}, [2]any{"y", 1})
		same(t, r[6].Incoming, edges(1, 2))
		same(t, r[6].PassThrough, lanes(0))
		// base converges cols 0 and 1 and closes the graph.
		same(t, [2]any{r[7].SHA, r[7].Col}, [2]any{"base", 0})
		same(t, r[7].Incoming, edges(0, 1))
		same(t, len(r[7].Outgoing), 0)
		same(t, len(l.State.Lanes), 0)
	})

	t.Run("handles multiple orphan roots cleanly", func(t *testing.T) {
		l := LayoutCommits([]GraphCommit{c("a2", "a1"), c("b2", "b1"), c("a1"), c("b1"), c("c1")}, nil)
		r := l.Rows
		row(t, r[2], "a1", 0, edges(0), nil, lanes(1))
		row(t, r[3], "b1", 1, edges(1), nil, nil)
		// After both roots close, a third orphan root starts back at col 0.
		row(t, r[4], "c1", 0, nil, nil, nil)
		same(t, r[4].Columns, 1)
		same(t, len(l.State.Lanes), 0)
	})

	t.Run("produces identical rows and state when paged across two calls vs a single pass", func(t *testing.T) {
		commits := []GraphCommit{
			c("m2", "a3", "c2"), c("c2", "c1"), c("a3", "m1"), c("m1", "a2", "b1"), c("b1", "a1"), c("c1", "a1"), c("a2", "a1"), c("a1"),
		}
		full := LayoutCommits(commits, nil)
		for _, splitAt := range []int{1, 2, 4, 6} {
			page1 := LayoutCommits(commits[:splitAt], nil)
			snapshot := slices.Clone(page1.State.Lanes)
			page2 := LayoutCommits(commits[splitAt:], &page1.State)
			same(t, page1.State.Lanes, snapshot)
			same(t, slices.Concat(page1.Rows, page2.Rows), full.Rows)
			same(t, len(page2.State.Lanes), len(full.State.Lanes))
		}
	})
}
