// Package diff renders the unified diff of an edit for display.
package diff

import (
	"fmt"
	"strings"
)

// maxCells bounds the LCS table; larger edits are shown as a full replacement.
const maxCells = 4_000_000

// Unified returns a one-hunk unified diff turning before into after. Agents
// edit fragments, so line numbers count from the fragment's first line.
func Unified(path, before, after string) string {
	a, b := lines(before), lines(after)
	var out strings.Builder
	from := "a/" + path
	if before == "" {
		from = "/dev/null"
	}
	fmt.Fprintf(&out, "--- %s\n+++ b/%s\n@@ -%s +%s @@\n", from, path, span(len(a)), span(len(b)))
	for _, op := range script(a, b) {
		out.WriteString(op)
		out.WriteByte('\n')
	}
	return out.String()
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func span(n int) string {
	if n == 0 {
		return "0,0"
	}
	return fmt.Sprintf("1,%d", n)
}

// script is the shortest edit script from a to b as diff lines.
func script(a, b []string) []string {
	if len(a)*len(b) > maxCells {
		return replaceAll(a, b)
	}
	// lcs[i][j] is the LCS length of a[i:] and b[j:].
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var ops []string
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			ops = append(ops, " "+a[i])
			i, j = i+1, j+1
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, "-"+a[i])
			i++
		default:
			ops = append(ops, "+"+b[j])
			j++
		}
	}
	for ; i < len(a); i++ {
		ops = append(ops, "-"+a[i])
	}
	for ; j < len(b); j++ {
		ops = append(ops, "+"+b[j])
	}
	return ops
}

func replaceAll(a, b []string) []string {
	ops := make([]string, 0, len(a)+len(b))
	for _, l := range a {
		ops = append(ops, "-"+l)
	}
	for _, l := range b {
		ops = append(ops, "+"+l)
	}
	return ops
}
