package editor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// Mode is which view shows a file (hunks.ts EditorMode).
type Mode uint8

const (
	// Normal is the plain editor.
	Normal Mode = iota
	// Review is the file against its baseline, inline, with the actions of
	// its changes.
	Review
	// ReviewNew is a file without a baseline, all of it a change.
	ReviewNew
	// DiskDiff is the buffer against what is on disk, in a conflict.
	DiskDiff
)

// modeOf chooses the view of a file: the conflict's diff while asked for and
// the disk's text is there, else the review's while the file awaits review
// and its baseline is loaded (resolveEditorMode).
func modeOf(viewingDisk, hasDisk, reviewing, hasBase, baseExists bool) Mode {
	switch {
	case viewingDisk && hasDisk:
		return DiskDiff
	case !reviewing || !hasBase:
		return Normal
	case baseExists:
		return Review
	}
	return ReviewNew
}

// acceptHunk is the baseline once a change of the modified text is accepted:
// its old lines replaced by its new ones. Lines are those of MyGo's diffs,
// from 0, OldEnd and NewEnd past the last; each text keeps its line endings.
func acceptHunk(original, modified string, h editor.DiffHunk) string {
	return patchLines(original, h.OldStart, h.OldEnd, modified, h.NewStart, h.NewEnd)
}

// patchLines replaces lines start to end of target with lines from to till
// of source.
func patchLines(target string, start, end int, source string, from, till int) string {
	eol := eolOf(target)
	lines := strings.Split(target, eol)
	repl := strings.Split(source, eolOf(source))[from:till]
	return strings.Join(append(lines[:start:start], append(repl, lines[end:]...)...), eol)
}

// eolOf is the line ending of a text: CRLF if any line has it.
func eolOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}
