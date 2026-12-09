package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/git"
)

// The plain editor's view of the file's git: the lines changed against the
// index, marked beside the line numbers by MyGo's own DiffBase, and the blame
// of the caret's line at its end (blame.go, inlays.go). Both come from one
// read of the node, made as the work tree's status is fetched (git.Tree) and
// as the file's SHA-256 changes, so that moving the caret and typing ask the
// node for nothing.

// actions the IDE's change commands run, by id (commands.go of the ide).
func init() {
	actions["editor.action.dirtydiff.next"] = editor.NextHunk
	actions["editor.action.dirtydiff.previous"] = editor.PreviousHunk
	actions["git.revertChange"] = editor.RevertHunk
}

// fileGit is what a file's views know of its git, which outlives them.
type fileGit struct {
	// tracked is whether the index holds the file; index is its text there,
	// which a view shows the changes against.
	tracked bool
	index   *editor.Buffer
	// blamed is who last changed the lines of the disk's text, nil until
	// read.
	blamed *git.Blamed
	// trailing is what shows at the end of the caret's line.
	trailing string
}

// LineEnd is what shows at the end of the file's caret line, as the blame
// puts it: "" for nothing.
func (p *Models) LineEnd(wsKey, path string) string {
	if e := p.entries[modelKey(wsKey, path)]; e != nil && e.marks != nil {
		return e.marks.trailing
	}
	return ""
}

// git follows the file's git for the plain editor st shows: the marks of its
// changes and the blame of its caret's line.
func (v *view) git(e *Entry, st *editor.State) {
	// Only files of the workspace: a path outside it is absolute, or the
	// settings document's address.
	if e.large || strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, ":") {
		return
	}
	if e.marks == nil {
		e.marks = &fileGit{}
	}
	m := e.marks
	key := git.Key{Node: e.Node, Workspace: e.Workspace}
	tree := git.For(v.m, v.act).Watch(key, false)
	marks, blames := v.set.EditorChangeMarks, v.set.EditorBlame

	// The changes against the index, in the colors of the diff's, but for the
	// bar of a change: the info color, which the diff view has no use of.
	ui.Watch(v.lookOf(e), func(l, _ look) {
		th := *l.theme
		vs, _ := vars()
		th.Modified = vs.Color("--info-foreground")
		st.Theme = &th
		st.Refresh()
	})
	show := func() {
		var base *editor.Buffer
		if marks.Peek() && m.tracked {
			base = m.index
		}
		if st.DiffBase != base {
			st.DiffBase = base
			st.Refresh()
		}
	}

	ends := &lineEnds{st: st, buf: e.Buffer, out: &m.trailing}
	b := &blame{e: e, st: st, on: blames.Peek}
	ends.add(rankBlame, b.text)

	// What the node says, read as the status is fetched, as the file's
	// SHA-256 changes and as blame is turned on.
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	type ask struct {
		fetched int
		sha     string
		blame   bool
	}
	ui.Watch(func() ask {
		v.p.rev.Get()
		return ask{tree.Fetched.Get(), e.Sha, blames.Get()}
	}, func(a, _ ask) {
		status := tree.Status.Peek()
		if status == nil {
			return
		}
		if !status.GetRepository() {
			m.tracked, m.blamed = false, nil
			show()
			ends.refresh()
			return
		}
		// The blame is of one HEAD and one text of the disk's.
		blamed := m.blamed
		need := a.blame && (blamed == nil || blamed.Sha != e.Sha || !strings.HasPrefix(blamed.Head, status.GetHead()))
		cancel()
		cancel = git.For(v.m, v.act).LoadFile(v.scope, key, status.GetPrefix()+e.Path, need, func(fs git.FileState) {
			m.tracked = fs.Tracked
			switch {
			case !fs.Tracked:
				m.index, m.blamed = nil, nil
			case m.index == nil:
				m.index = editor.NewBuffer(fs.Index)
			case textOf(m.index) != fs.Index:
				m.index.Reset(fs.Index)
			}
			if need && fs.Tracked {
				m.blamed = fs.Blame
			}
			show()
			ends.refresh()
		})
	})
	ui.Watch(marks.Get, func(bool, bool) { show() })

	// The blame shows once the caret has rested, and goes as it moves or the
	// text changes.
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	type caret struct {
		sel     editor.Selection
		version uint64
	}
	ui.Watch(func() caret { return caret{st.Selection(), st.Version()} }, func(_, _ caret) {
		stop()
		b.idle = false
		ends.refresh()
		stop = v.c.After(blameIdle, func() {
			b.idle = true
			ends.refresh()
		})
	})
	ui.Watch(blames.Get, func(bool, bool) { ends.refresh() })

	// The full blame of a line, where the pointer rests on its text.
	st.OnHover = func(req editor.HoverRequest) {
		line := e.Buffer.Pos(req.Offset).Line
		if end := e.Buffer.Offset(editor.Pos{Line: line, Col: len(e.Buffer.Line(line))}); req.Offset == end && ends.shown != "" {
			st.ShowHover(end, end, b.detail(line), nil)
		}
	}
}
