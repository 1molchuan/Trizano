// Package diff renders the unified diff of an edit for display.
package diff

import (
	"fmt"
	"slices"
	"strings"
)

const (
	// Standard unified diff context around each change (matches git diff -U3).
	contextLines = 3
	// Edit distance cap for Myers diff; bounds worst-case int32 trace to ~4 MiB
	// and falls back to replacing only the trimmed middle. Matches web/src/lib/diff.ts.
	myersMaxD = 1000
)

type editOp byte

const (
	opCtx editOp = ' '
	opDel editOp = '-'
	opAdd editOp = '+'
)

// Unified returns the unified diff turning before into after, three lines of
// context around each change, or "" when they hold the same lines. Line
// numbers are those of the texts given: of the file when an agent gives whole
// files, of the fragment when it gives one.
func Unified(path, before, after string) string {
	if before == after {
		return ""
	}
	a, b := lines(before), lines(after)

	prefix := 0
	minLen := min(len(a), len(b))
	for prefix < minLen && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < minLen-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	aMid := a[prefix : len(a)-suffix]
	bMid := b[prefix : len(b)-suffix]
	if len(aMid) == 0 && len(bMid) == 0 {
		return ""
	}

	var midOps []editOp
	switch {
	case len(aMid) == 0:
		midOps = replaceAll(0, len(bMid))
	case len(bMid) == 0:
		midOps = replaceAll(len(aMid), 0)
	default:
		midOps = myers(aMid, bMid)
	}

	lead := min(prefix, contextLines)
	tail := min(suffix, contextLines)
	ops := make([]editOp, 0, lead+len(midOps)+tail)
	for range lead {
		ops = append(ops, opCtx)
	}
	ops = append(ops, midOps...)
	for range tail {
		ops = append(ops, opCtx)
	}

	var out strings.Builder
	from := "a/" + path
	if before == "" {
		from = "/dev/null"
	}
	fmt.Fprintf(&out, "--- %s\n+++ b/%s\n", from, path)
	writeHunks(&out, a, b, prefix-lead, ops)
	return out.String()
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// myers computes the shortest edit script from a to b using Myers O(ND) diff,
// falling back to a full block replacement when the edit distance exceeds myersMaxD.
func myers(a, b []string) []editOp {
	n, m := len(a), len(b)
	maxD := min(n+m, myersMaxD)
	off := maxD
	v := make([]int32, 2*maxD+1)
	var trace []int32

	for d := 0; d <= maxD; d++ {
		trace = append(trace, v[off-d:off+d+1]...)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = int32(x)
			if x == n && y == m {
				return backtrack(trace, d, x, y)
			}
		}
	}
	return replaceAll(n, m)
}

func backtrack(trace []int32, d, x, y int) []editOp {
	ops := make([]editOp, 0, (x+y+d)/2)
	for step := d; step > 0; step-- {
		snap := trace[step*step : (step+1)*(step+1)]
		diag := x - y
		var prevK int
		if diag == -step || (diag != step && snap[diag-1+step] < snap[diag+1+step]) {
			prevK = diag + 1
		} else {
			prevK = diag - 1
		}
		prevX := int(snap[prevK+step])
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			ops = append(ops, opCtx)
			x--
			y--
		}
		if x == prevX {
			ops = append(ops, opAdd)
		} else {
			ops = append(ops, opDel)
		}
		x, y = prevX, prevY
	}
	for x > 0 && y > 0 {
		ops = append(ops, opCtx)
		x--
		y--
	}
	slices.Reverse(ops)
	return ops
}

func replaceAll(n, m int) []editOp {
	ops := make([]editOp, n+m)
	for i := range n {
		ops[i] = opDel
	}
	for i := n; i < n+m; i++ {
		ops[i] = opAdd
	}
	return ops
}

type hunkRange struct {
	start, end int
}

func writeHunks(out *strings.Builder, a, b []string, startIdx int, ops []editOp) {
	var hunks []hunkRange
	for i, op := range ops {
		if op == opCtx {
			continue
		}
		s := max(0, i-contextLines)
		e := min(len(ops), i+contextLines+1)
		if n := len(hunks); n > 0 && s <= hunks[n-1].end {
			hunks[n-1].end = e
		} else {
			hunks = append(hunks, hunkRange{s, e})
		}
	}

	ai, bi := startIdx, startIdx
	pos := 0
	for _, h := range hunks {
		skip := h.start - pos
		ai += skip
		bi += skip
		pos = h.start

		oldCount, newCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			switch op {
			case opCtx:
				oldCount++
				newCount++
			case opDel:
				oldCount++
			case opAdd:
				newCount++
			}
		}
		oldStart, newStart := ai+1, bi+1
		if oldCount == 0 {
			oldStart = 0
		}
		if newCount == 0 {
			newStart = 0
		}
		fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for ; pos < h.end; pos++ {
			op := ops[pos]
			out.WriteByte(byte(op))
			switch op {
			case opCtx:
				out.WriteString(a[ai])
				ai++
				bi++
			case opDel:
				out.WriteString(a[ai])
				ai++
			case opAdd:
				out.WriteString(b[bi])
				bi++
			}
			out.WriteByte('\n')
		}
	}
}
