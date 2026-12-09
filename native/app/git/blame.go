package git

import (
	"context"
	"fmt"
	"sort"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the editor shows of a file's history: its text in the index, which its
// gutter marks the changes against, and who last changed each line. The node
// blames the file on disk only; a buffer with edits is mapped onto the disk's
// text on this side (NewLineMap), so typing asks the node for nothing.

// Blamed is the answer of BlameFile: who last changed each line of the text
// that has Sha.
type Blamed struct {
	Head, Sha string
	ranges    []*nodev1.BlameRange
	commits   []*nodev1.BlameCommit
}

// NewBlamed holds a node's answer.
func NewBlamed(res *nodev1.BlameFileResponse) *Blamed {
	return &Blamed{Head: res.GetHead(), Sha: res.GetSha256(), ranges: res.GetRanges(), commits: res.GetCommits()}
}

// At is the commit that last changed line (from 0) of the blamed text, nil
// for a line that is not committed.
func (b *Blamed) At(line int) *nodev1.BlameCommit {
	i := sort.Search(len(b.ranges), func(i int) bool { return int(b.ranges[i].GetStart()+b.ranges[i].GetCount()) > line })
	if r := b.ranges[i]; !r.GetUncommitted() {
		return b.commits[r.GetCommit()]
	}
	return nil
}

// LineMap says which line of one text each line of another is, as far as
// they have it.
type LineMap []int

// NewLineMap maps the lines of text onto those of base: a line the two texts
// have in common is the base's, a line text adds is none.
func NewLineMap(base, text string) LineMap {
	var m LineMap
	for _, l := range diffTextLines(base, text) {
		switch l.Kind {
		case KindCtx:
			m = append(m, l.Old-1)
		case KindAdd:
			m = append(m, -1)
		}
	}
	return m
}

// Old is the line of the base, from 0, that line is, -1 for a line the base
// has not: one past the last line the diff saw is the empty line an editor
// shows after a final newline.
func (m LineMap) Old(line int) int {
	if line >= len(m) {
		return -1
	}
	return m[line]
}

// FileState is what a node holds of a file in git.
type FileState struct {
	// Tracked is false for a file the index lacks, or one that is no text.
	Tracked bool
	// Index is the file's text in the index.
	Index string
	// Blame is nil unless asked for, or for a file not tracked.
	Blame *Blamed
}

// LoadFile reads a file's text in the index, and with blame who last changed
// each line of it on disk. path is relative to the work tree's top. A failure
// goes to App.Report and done is not called, but that of a node that has not
// the calls yet.
func (g *Git) LoadFile(scope state.Scope, key Key, path string, blame bool, done func(FileState)) (cancel func()) {
	var st FileState
	return scope.Do(func(ctx context.Context) error {
		c := g.act.Node(key.Node).Git
		res, err := c.ReadGitFile(ctx, &nodev1.ReadGitFileRequest{Workspace: key.Workspace, Worktree: key.Worktree, Path: path})
		if err != nil {
			return err
		}
		st = FileState{Tracked: res.GetExists() && !res.GetBinary(), Index: res.GetText()}
		if !st.Tracked || !blame {
			return nil
		}
		b, err := c.BlameFile(ctx, &nodev1.BlameFileRequest{Workspace: key.Workspace, Worktree: key.Worktree, Path: path})
		st.Blame = NewBlamed(b)
		return err
	}, func(err error) {
		// A node of an earlier version has neither call: the file is then
		// as one git does not track, with no marks and no blame, quietly,
		// as every file shown asks.
		if connect.CodeOf(err) == connect.CodeUnimplemented {
			done(FileState{})
			return
		}
		if err != nil {
			g.m.Report(fmt.Errorf("读取 Git 信息失败：%w", err))
			return
		}
		done(st)
	})
}

// BlameLine is the text a line shows at its end for its commit: "{author}，{how
// long ago} • {title}", just the first part for a commit without a title.
func BlameLine(c *nodev1.BlameCommit, now time.Time) string {
	text := c.GetAuthor() + "，" + Ago(c.GetAuthorTime().AsTime(), now)
	if c.GetSubject() != "" {
		text += " • " + c.GetSubject()
	}
	return text
}

// Ago is how long before now t was, as the common relative time says it up to
// 30 days, then in months and years.
func Ago(t, now time.Time) string {
	switch days := int(now.Sub(t).Hours() / 24); {
	case days < 30:
		return format.RelativeTime(t, now)
	case days < 365:
		return fmt.Sprintf("%d 个月前", days/30)
	default:
		return fmt.Sprintf("%d 年前", days/365)
	}
}
