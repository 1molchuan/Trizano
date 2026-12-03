package review

import (
	"bytes"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/files"
)

const maxDiffCells = 4_000_000

// countLines counts lines in b the way git does: empty is 0, each '\n' ends a
// line, and a trailing non-empty fragment counts as one more line.
func countLines(b []byte) int32 {
	if len(b) == 0 {
		return 0
	}
	n := int32(bytes.Count(b, []byte{'\n'}))
	if b[len(b)-1] != '\n' {
		n++
	}
	return n
}

func splitLines(b []byte) [][]byte {
	if len(b) == 0 {
		return nil
	}
	lines := bytes.SplitAfter(b, []byte{'\n'})
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// diffLines returns the number of added and removed lines turning a into b.
func diffLines(a, b []byte) (added, removed int32) {
	la, lb := splitLines(a), splitLines(b)
	// Trim common prefix and suffix before running DP.
	for len(la) > 0 && len(lb) > 0 && bytes.Equal(la[0], lb[0]) {
		la, lb = la[1:], lb[1:]
	}
	for len(la) > 0 && len(lb) > 0 && bytes.Equal(la[len(la)-1], lb[len(lb)-1]) {
		la, lb = la[:len(la)-1], lb[:len(lb)-1]
	}
	na, nb := len(la), len(lb)
	if na == 0 || nb == 0 {
		return int32(nb), int32(na)
	}
	if na*nb > maxDiffCells {
		return int32(nb), int32(na)
	}
	// Two-row LCS length DP.
	prev := make([]int, nb+1)
	curr := make([]int, nb+1)
	for i := range na {
		for j := range nb {
			if bytes.Equal(la[i], lb[j]) {
				curr[j+1] = prev[j] + 1
			} else {
				curr[j+1] = max(prev[j+1], curr[j])
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	lcs := prev[nb]
	return int32(nb - lcs), int32(na - lcs)
}

func diffStats(baseBytes []byte, baseExists bool, diskBytes []byte, diskExists bool) (kind nodev1.FileChangeKind, added, removed int32, binary bool) {
	switch {
	case !baseExists && diskExists:
		kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
	case baseExists && !diskExists:
		kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
	default:
		kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE
	}
	if (baseExists && files.IsBinary(baseBytes, false)) || (diskExists && files.IsBinary(diskBytes, false)) {
		return kind, 0, 0, true
	}
	switch kind {
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
		return kind, countLines(diskBytes), 0, false
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
		return kind, 0, countLines(baseBytes), false
	default:
		added, removed = diffLines(baseBytes, diskBytes)
		return kind, added, removed, false
	}
}
