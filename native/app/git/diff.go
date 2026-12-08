// Package git holds what the web client keeps of git and diffs outside its
// components: patches as files, hunks and lines (web/src/lib/diff.ts), word
// diffs of paired lines (wordDiff.ts), the swimlanes of a commit graph
// (commitGraph.ts) and the shared status of work trees (git.ts).
//
// All but the last are plain functions of their input. Offsets of text, as the
// character ranges of a word diff, are byte offsets into the Go string, which
// the web's are UTF-16 offsets into.
package git

import (
	"regexp"
	"strconv"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// LineKind is what a line of a hunk does.
type LineKind string

const (
	KindAdd LineKind = "add"
	KindDel LineKind = "del"
	KindCtx LineKind = "ctx"
)

// Change is what a patch does to a file.
type Change string

const (
	ChangeModified Change = "modified"
	ChangeAdded    Change = "added"
	ChangeDeleted  Change = "deleted"
	ChangeRenamed  Change = "renamed"
)

// DiffLine is one line of a hunk. Lines are numbered from 1, so Old and New
// are 0 where the line has none (an addition has no old number).
type DiffLine struct {
	Kind LineKind
	Old  int
	New  int
	Text string
	// NoNewline: the patch marked the line "\ No newline at end of file".
	NoNewline bool
}

// DiffHunk is one @@ section of a file's patch.
type DiffHunk struct {
	Header string
	Lines  []*DiffLine
	// Raw is the hunk as the patch wrote it, with its "\ No newline at end of file" lines.
	Raw string

	raw []string
}

// DiffFile is one file of a patch.
type DiffFile struct {
	Path     string
	FromPath string
	Change   Change
	// Header is the lines before the file's first hunk as the patch wrote
	// them: names, modes, renames.
	Header    string
	Binary    bool
	Truncated bool
	Hunks     []*DiffHunk
	Adds      int
	Dels      int
}

// jsSlice is JavaScript's s.slice(from, to) for the non-negative offsets of
// this file: out of range is clamped, and an empty range is "".
func jsSlice(s string, from, to int) string {
	to = min(to, len(s))
	if from >= to {
		return ""
	}
	return s[from:to]
}

// ParsePatch splits a patch into files. Takes git's "diff --git" sections,
// combined "diff --cc" ones (merges), and bare "--- / +++" sections as agents
// write them. A hunk's lines are counted off its header, so a deleted line
// that reads "-- x" is never taken for a file header.
func ParsePatch(patch string) []*DiffFile {
	var files []*DiffFile
	var file *DiffFile
	var hunk *DiffHunk
	// A combined diff has one sign column per parent and no usable counts.
	var combined bool
	var oldLine, newLine, oldLeft, newLeft int

	start := func(path string, isCombined bool) {
		file = &DiffFile{Path: path, Change: ChangeModified}
		files = append(files, file)
		hunk = nil
		combined = isCombined
	}
	isSign := func(c byte) bool { return c == ' ' || c == '+' || c == '-' }
	inHunk := func(line string) bool {
		if combined {
			return len(line) >= 2 && isSign(line[0]) && isSign(line[1])
		}
		return oldLeft > 0 || newLeft > 0
	}

	for _, line := range strings.Split(patch, "\n") {
		// "\ No newline at end of file" belongs to the line before it, which may be the hunk's last.
		if hunk != nil && (inHunk(line) || strings.HasPrefix(line, "\\")) {
			hunk.raw = append(hunk.raw, line)
			if strings.HasPrefix(line, "\\") {
				if n := len(hunk.Lines); n > 0 {
					hunk.Lines[n-1].NoNewline = true
				}
				continue
			}
			width := 1
			if combined {
				width = 2
			}
			signs, text := jsSlice(line, 0, width), jsSlice(line, width, len(line))
			switch {
			case strings.Contains(signs, "+"):
				hunk.Lines = append(hunk.Lines, &DiffLine{Kind: KindAdd, New: newLine, Text: text})
				newLine++
				newLeft--
				file.Adds++
			case strings.Contains(signs, "-"):
				hunk.Lines = append(hunk.Lines, &DiffLine{Kind: KindDel, Old: oldLine, Text: text})
				oldLine++
				oldLeft--
				file.Dels++
			default:
				hunk.Lines = append(hunk.Lines, &DiffLine{Kind: KindCtx, Old: oldLine, New: newLine, Text: text})
				oldLine++
				newLine++
				oldLeft--
				newLeft--
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			start(gitHeaderPath(line[len("diff --git "):]), false)
		case strings.HasPrefix(line, "diff --cc ") || strings.HasPrefix(line, "diff --combined "):
			// The path follows the option, whose end the first space after "diff " marks.
			i := strings.IndexByte(line[5:], ' ')
			if i >= 0 {
				i += 5
			}
			start(unquote(line[i+1:]), true)
		case strings.HasPrefix(line, "--- ") && (file == nil || len(file.Hunks) > 0):
			// A bare section: no "diff --git" line opened it.
			start(stripPrefix(unquote(trimTab(line[4:]))), false)
			if line == "--- /dev/null" {
				file.Change = ChangeAdded
			}
		case file == nil:
			continue
		case strings.HasPrefix(line, "@@"):
			// A header without both spans opens no hunk: its lines are not counted off it.
			from, to, ok := hunkSpans(line)
			if !ok {
				hunk = nil
				continue
			}
			oldLine, oldLeft, newLine, newLeft = from.start, from.count, to.start, to.count
			hunk = &DiffHunk{Header: line, raw: []string{line}}
			file.Hunks = append(file.Hunks, hunk)
		case strings.HasPrefix(line, "new file mode"):
			file.Change = ChangeAdded
		case strings.HasPrefix(line, "deleted file mode"):
			file.Change = ChangeDeleted
		case strings.HasPrefix(line, "rename from "):
			file.Change = ChangeRenamed
			file.FromPath = unquote(line[len("rename from "):])
		case strings.HasPrefix(line, "rename to "):
			file.Path = unquote(line[len("rename to "):])
		case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
			file.Binary = true
		case line == "--- /dev/null":
			file.Change = ChangeAdded
		case line == "+++ /dev/null":
			file.Change = ChangeDeleted
		case strings.HasPrefix(line, "+++ ") && file.Change != ChangeRenamed:
			file.Path = stripPrefix(unquote(trimTab(line[4:])))
		}
		if line != "" && len(file.Hunks) == 0 {
			file.Header += line + "\n"
		}
	}
	for _, f := range files {
		for _, h := range f.Hunks {
			h.Raw = strings.Join(h.raw, "\n") + "\n"
		}
	}
	return files
}

var sectionStart = regexp.MustCompile(`(?m)^diff --(?:git|cc|combined) `)

// PatchSections is a git patch's sections, one per file: "diff --git", or
// "diff --cc" and "diff --combined" of a merge.
func PatchSections(patch string) []string {
	var out []string
	last := 0
	for _, m := range sectionStart.FindAllStringIndex(patch, -1) {
		if m[0] > last {
			out = append(out, patch[last:m[0]])
			last = m[0]
		}
	}
	if last < len(patch) {
		out = append(out, patch[last:])
	}
	return out
}

type span struct{ start, count int }

var (
	hunkHeader = regexp.MustCompile(`^@+ (.*?) @+`)
	spanText   = regexp.MustCompile(`^[-+](\d+)(?:,(\d+))?$`)
)

// hunkSpans reads "@@ -12,3 +12,4 @@ f()" as its old and new spans; not ok when
// either is missing or not numbers.
func hunkSpans(header string) (from, to span, ok bool) {
	m := hunkHeader.FindStringSubmatch(header)
	if m == nil {
		return
	}
	var f, t string
	for _, s := range strings.Split(m[1], " ") {
		if f == "" && strings.HasPrefix(s, "-") {
			f = s
		}
		if strings.HasPrefix(s, "+") {
			t = s
		}
	}
	from, okFrom := rangeOf(f)
	to, okTo := rangeOf(t)
	return from, to, okFrom && okTo
}

// rangeOf reads "-12,3" as line 12, 3 lines; a missing count means one line.
func rangeOf(s string) (span, bool) {
	m := spanText.FindStringSubmatch(s)
	if m == nil {
		return span{}, false
	}
	start, err := strconv.Atoi(m[1])
	if err != nil {
		return span{}, false
	}
	count := 1
	if m[2] != "" {
		if count, err = strconv.Atoi(m[2]); err != nil {
			return span{}, false
		}
	}
	return span{start, count}, true
}

// gitHeaderPath reads "a/x b/x": both halves name the same path unless
// renamed, and then "rename to" names it.
func gitHeaderPath(rest string) string {
	if strings.HasPrefix(rest, `"`) {
		return stripPrefix(unquote(rest[:strings.Index(rest, `" `)+1]))
	}
	return jsSlice(rest, 2, 2+(len(rest)-5)/2)
}

// trimTab drops the tab git appends to ---/+++ names holding a space.
func trimTab(s string) string { return strings.TrimSuffix(s, "\t") }

func stripPrefix(path string) string {
	if strings.HasPrefix(path, "a/") || strings.HasPrefix(path, "b/") {
		return path[2:]
	}
	return path
}

var escapes = map[byte]byte{'n': 10, 't': 9, 'r': 13, 'a': 7, 'b': 8, 'f': 12, 'v': 11, '"': 34, '\\': 92}

// unquote reads a name git C-quoted for holding control characters, quotes or
// backslashes, other bytes as octal.
func unquote(s string) string {
	if !strings.HasPrefix(s, `"`) {
		return s
	}
	var b []byte
	for i := 1; i < len(s)-1; i++ {
		switch {
		case s[i] != '\\':
			b = append(b, s[i])
		case s[i+1] >= '0' && s[i+1] <= '7':
			n := 0
			for k := i + 1; k < min(i+4, len(s)) && s[k] >= '0' && s[k] <= '7'; k++ {
				n = n*8 + int(s[k]-'0')
			}
			b = append(b, byte(n))
			i += 3
		default:
			i++
			b = append(b, escapes[s[i]])
		}
	}
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

// Row is a row of the side-by-side view; either side is nil where the other
// has a line of its own.
type Row struct{ Left, Right *DiffLine }

// SplitRows is the side-by-side rows of a hunk: context on both sides, each
// run of deletions paired in order with the additions after it.
func SplitRows(h *DiffHunk) []Row {
	var rows []Row
	var dels, adds []*DiffLine
	flush := func() {
		for i := range max(len(dels), len(adds)) {
			var r Row
			if i < len(dels) {
				r.Left = dels[i]
			}
			if i < len(adds) {
				r.Right = adds[i]
			}
			rows = append(rows, r)
		}
		dels, adds = nil, nil
	}
	for _, line := range h.Lines {
		switch line.Kind {
		case KindCtx:
			flush()
			rows = append(rows, Row{line, line})
		case KindDel:
			if len(adds) > 0 {
				flush()
			}
			dels = append(dels, line)
		default:
			adds = append(adds, line)
		}
	}
	flush()
	return rows
}

var sign = map[LineKind]string{KindAdd: "+", KindDel: "-", KindCtx: " "}

const noNewline = "\n\\ No newline at end of file"

// HunkPatch is one hunk of a file as a patch for `git apply --cached` (or
// `-R`): the file's header and the hunk, both as git wrote them.
func HunkPatch(file *DiffFile, hunk *DiffHunk) string { return file.Header + hunk.Raw }

// changesOf is the file changes a tool call made.
func changesOf(call *nodev1.ToolCall) []*nodev1.FileChange {
	return call.GetFileChanges().GetChanges()
}

// SessionPatch is the session's own changes as one patch, one section per path
// holding the hunks of all its FileChanges in order. A path the session
// created counts as added, one it deleted last as deleted.
func SessionPatch(items []*nodev1.Item) string {
	type entry struct {
		path  string
		kinds []nodev1.FileChangeKind
		hunks []*DiffHunk
	}
	var entries []*entry
	byPath := map[string]*entry{}
	for _, it := range items {
		call := it.GetTool()
		// A failed or canceled edit changed nothing.
		if call == nil || call.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED || call.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_CANCELED {
			continue
		}
		for _, c := range changesOf(call) {
			e, ok := byPath[c.GetPath()]
			if !ok {
				e = &entry{path: c.GetPath()}
				byPath[e.path] = e
				entries = append(entries, e)
			}
			e.kinds = append(e.kinds, c.GetKind())
			for _, f := range ParsePatch(PatchOf(c)) {
				e.hunks = append(e.hunks, f.Hunks...)
			}
		}
	}
	var out strings.Builder
	for _, e := range entries {
		from, to := "a/"+e.path, "b/"+e.path
		if e.kinds[0] == nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD {
			from = "/dev/null"
		}
		if e.kinds[len(e.kinds)-1] == nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
			to = "/dev/null"
		}
		out.WriteString("diff --git a/" + e.path + " b/" + e.path + "\n--- " + from + "\n+++ " + to + "\n")
		for i, h := range e.hunks {
			if i > 0 {
				out.WriteString("\n")
			}
			out.WriteString(hunkText(h))
		}
		out.WriteString("\n")
	}
	return out.String()
}

// hunkText is a hunk's header and lines, without a newline at the end.
func hunkText(h *DiffHunk) string {
	parts := []string{h.Header}
	for _, l := range h.Lines {
		t := sign[l.Kind] + l.Text
		if l.NoNewline {
			t += noNewline
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, "\n")
}

var patchStart = regexp.MustCompile(`^(---|diff) `)

// PatchOf is a FileChange as a bare section. Some agents give hunks without
// file headers, and an added file's content instead of a diff. Only how it
// starts tells them apart: the content of a file may hold lines that read
// like headers.
func PatchOf(c *nodev1.FileChange) string {
	diff := c.GetUnifiedDiff()
	if diff == "" {
		return ""
	}
	if patchStart.MatchString(diff) {
		return diff
	}
	if strings.HasPrefix(diff, "@@ ") {
		return "--- a/" + c.GetPath() + "\n+++ b/" + c.GetPath() + "\n" + diff
	}
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "+" + l
	}
	return "--- /dev/null\n+++ b/" + c.GetPath() + "\n@@ -0,0 +1," + strconv.Itoa(len(lines)) + " @@\n" + strings.Join(lines, "\n") + "\n"
}

// DiffAnnotationID names the annotation a line of the diff pane adds
// "diff:<path as shown>:<line>".
func DiffAnnotationID(path string, line int) string {
	return "diff:" + path + ":" + strconv.Itoa(line)
}

var annotation = regexp.MustCompile(`^diff:(.+):(\d+)$`)

// DiffAnnotationLine is the path and line a diff pane annotation names; not
// ok for one of the timeline.
func DiffAnnotationLine(id string) (path string, line int, ok bool) {
	m := annotation.FindStringSubmatch(id)
	if m == nil {
		return "", 0, false
	}
	line, err := strconv.Atoi(m[2])
	return m[1], line, err == nil
}

// contextLines is how many unchanged lines a hunk keeps around a change, as git diff's default.
const contextLines = 3

// myersMaxD caps the edit distance of the Myers diff; past it, the changed
// middle shows as one replace block.
const myersMaxD = 1000

type textLines struct {
	lines []string
	noEol bool
}

func splitTextLines(text string) textLines {
	if text == "" {
		return textLines{}
	}
	noEol := !strings.HasSuffix(text, "\n")
	if !noEol {
		text = text[:len(text)-1]
	}
	return textLines{strings.Split(text, "\n"), noEol}
}

type op int8

const (
	opCtx op = iota
	opDel
	opAdd
)

// myersOps is the edit script of two sequences of n and m items, by Myers'
// greedy O(ND) algorithm.
func myersOps(n, m int, same func(i, j int) bool) []op {
	maxD := min(n+m, myersMaxD)
	off := maxD
	v := make([]int32, 2*maxD+1)
	var trace [][]int32

	for d := 0; d <= maxD; d++ {
		trace = append(trace, append([]int32(nil), v[off-d:off+d+1]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && same(x, y) {
				x++
				y++
			}
			v[off+k] = int32(x)
			if x == n && y == m {
				var ops []op
				for step := d; step > 0; step-- {
					snap := trace[step]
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
				for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
					ops[i], ops[j] = ops[j], ops[i]
				}
				return ops
			}
		}
	}
	ops := make([]op, 0, n+m)
	for range n {
		ops = append(ops, opDel)
	}
	for range m {
		ops = append(ops, opAdd)
	}
	return ops
}

func repeat(o op, n int) []op {
	ops := make([]op, n)
	for i := range ops {
		ops[i] = o
	}
	return ops
}

func diffTextLines(baseText, text string) []*DiffLine {
	a, b := splitTextLines(baseText), splitTextLines(text)
	same := func(i, j int) bool {
		return a.lines[i] == b.lines[j] && (a.noEol && i == len(a.lines)-1) == (b.noEol && j == len(b.lines)-1)
	}

	prefix := 0
	minLen := min(len(a.lines), len(b.lines))
	for prefix < minLen && same(prefix, prefix) {
		prefix++
	}
	suffix := 0
	for suffix < minLen-prefix && same(len(a.lines)-1-suffix, len(b.lines)-1-suffix) {
		suffix++
	}

	aMid := len(a.lines) - prefix - suffix
	bMid := len(b.lines) - prefix - suffix
	var midOps []op
	switch {
	case aMid == 0:
		midOps = repeat(opAdd, bMid)
	case bMid == 0:
		midOps = repeat(opDel, aMid)
	default:
		midOps = myersOps(aMid, bMid, func(i, j int) bool { return same(prefix+i, prefix+j) })
	}

	var out []*DiffLine
	ai, bi := 0, 0
	push := func(o op) {
		switch o {
		case opCtx:
			nl := (a.noEol && ai == len(a.lines)-1) || (b.noEol && bi == len(b.lines)-1)
			out = append(out, &DiffLine{Kind: KindCtx, Old: ai + 1, New: bi + 1, Text: a.lines[ai], NoNewline: nl})
			ai++
			bi++
		case opDel:
			out = append(out, &DiffLine{Kind: KindDel, Old: ai + 1, Text: a.lines[ai], NoNewline: a.noEol && ai == len(a.lines)-1})
			ai++
		default:
			out = append(out, &DiffLine{Kind: KindAdd, New: bi + 1, Text: b.lines[bi], NoNewline: b.noEol && bi == len(b.lines)-1})
			bi++
		}
	}
	for range prefix {
		push(opCtx)
	}
	for _, o := range midOps {
		push(o)
	}
	for range suffix {
		push(opCtx)
	}
	return out
}

func groupHunks(all []*DiffLine) []*DiffHunk {
	var ranges [][2]int
	for i, l := range all {
		if l.Kind == KindCtx {
			continue
		}
		start, end := max(0, i-contextLines), min(len(all)-1, i+contextLines)
		if n := len(ranges); n > 0 && start <= ranges[n-1][1]+1 {
			ranges[n-1][1] = end
		} else {
			ranges = append(ranges, [2]int{start, end})
		}
	}
	hunks := make([]*DiffHunk, 0, len(ranges))
	for _, r := range ranges {
		lines := all[r[0] : r[1]+1]
		var oldCount, newCount, oldStart, newStart int
		for _, l := range lines {
			if l.Old != 0 {
				if oldCount == 0 {
					oldStart = l.Old
				}
				oldCount++
			}
			if l.New != 0 {
				if newCount == 0 {
					newStart = l.New
				}
				newCount++
			}
		}
		h := &DiffHunk{Header: "@@ -" + strconv.Itoa(oldStart) + "," + strconv.Itoa(oldCount) + " +" + strconv.Itoa(newStart) + "," + strconv.Itoa(newCount) + " @@", Lines: lines}
		h.Raw = hunkText(h) + "\n"
		hunks = append(hunks, h)
	}
	return hunks
}

func reviewChange(file *nodev1.ReviewFile, content *nodev1.GetReviewFileResponse) Change {
	switch {
	case !content.GetBaseExists() && content.GetExists():
		return ChangeAdded
	case content.GetBaseExists() && !content.GetExists():
		return ChangeDeleted
	case file.GetKind() == nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
		return ChangeAdded
	case file.GetKind() == nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
		return ChangeDeleted
	}
	return ChangeModified
}

// ReviewDiffFile converts a review file's baseline and current texts into a
// DiffFile.
func ReviewDiffFile(file *nodev1.ReviewFile, content *nodev1.GetReviewFileResponse) *DiffFile {
	change := reviewChange(file, content)
	if file.GetBinary() || content.GetBinary() {
		return &DiffFile{Path: file.GetPath(), Change: change, Binary: true}
	}
	if content.GetTruncated() {
		return &DiffFile{Path: file.GetPath(), Change: change, Truncated: true, Adds: int(file.GetAdded()), Dels: int(file.GetRemoved())}
	}
	var base, text string
	if content.GetBaseExists() {
		base = content.GetBaseText()
	}
	if content.GetExists() {
		text = content.GetText()
	}
	all := diffTextLines(base, text)
	f := &DiffFile{Path: file.GetPath(), Change: change, Hunks: groupHunks(all)}
	for _, l := range all {
		switch l.Kind {
		case KindAdd:
			f.Adds++
		case KindDel:
			f.Dels++
		}
	}
	return f
}
