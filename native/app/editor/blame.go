package editor

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/git"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// blameIdle is how long the caret rests before its line's blame shows, as
// huncrow's: a caret passing through lines makes no flicker.
const blameIdle = 350 * time.Millisecond

// uncommitted is what a line changed and not committed shows.
const uncommitted = "未提交的更改"

// blame is the line blame of one editor, its own part of lineEnds. The node
// blames the file as it is on disk; a buffer with edits is held against the
// disk's text, so a line the edits left alone keeps its commit and a line they
// changed or added is not committed.
type blame struct {
	e  *Entry
	st *editor.State
	on func() bool
	// idle is whether the caret has rested.
	idle bool
	// lines maps the buffer's lines onto the disk's, as of the buffer's
	// version and the disk's SHA-256 it was made for.
	lines        git.LineMap
	linesVersion uint64
	linesSha     string
}

// commitAt is the commit of the buffer's line, nil for a line not committed,
// and false when the line shows no blame at all.
func (b *blame) commitAt(line int) (c *nodev1.BlameCommit, shows bool) {
	m, buf := b.e.marks, b.e.Buffer
	sel := b.st.Selection()
	switch {
	case !b.on() || !b.idle || sel.Anchor != sel.Head, m == nil || m.blamed == nil || m.blamed.Sha != b.e.Sha:
		return nil, false
	// The empty line after a final newline is no line of the file.
	case line == buf.LineCount()-1 && buf.Line(line) == "":
		return nil, false
	case !b.e.dirty:
		return m.blamed.At(line), true
	}
	if b.lines == nil || b.linesVersion != buf.Version() || b.linesSha != b.e.Sha {
		b.lines, b.linesVersion, b.linesSha = git.NewLineMap(b.e.Disk, textOf(buf)), buf.Version(), b.e.Sha
	}
	if old := b.lines.Old(line); old >= 0 {
		return m.blamed.At(old), true
	}
	return nil, true
}

// text is what the line shows at its end.
func (b *blame) text(line int) string {
	c, shows := b.commitAt(line)
	switch {
	case !shows:
		return ""
	case c == nil:
		return uncommitted
	}
	return git.BlameLine(c, time.Now())
}

// detail is what the hover of the line's blame shows: the commit's short hash,
// its author and address, its time and its title.
func (b *blame) detail(line int) string {
	c, shows := b.commitAt(line)
	switch {
	case !shows:
		return ""
	case c == nil:
		return uncommitted
	}
	return fmt.Sprintf("%s\n%s <%s>\n%s\n%s", c.GetSha()[:7], c.GetAuthor(), c.GetAuthorEmail(),
		c.GetAuthorTime().AsTime().Local().Format("2006年1月2日 15:04"), c.GetSubject())
}
