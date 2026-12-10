package editor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/hosting"
)

// hostedLink is where the file's page on the platform its repository is
// hosted on is, for the context menu: only for a file of the workspace,
// while there is such a page (a remote of a known platform and a file the
// remote can have). A selection makes the link point at its lines. The link
// is to the branch the work tree is on, so a file with changes not pushed is
// not quite as the page shows it.
func (v *view) hostedLink(e *Entry, st *editor.State) func() (hosting.Link, bool) {
	if strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, ":") {
		return func() (hosting.Link, bool) { return hosting.Link{}, false }
	}
	tree := git.For(v.m, v.act).Cached(git.Key{Node: e.Node, Workspace: e.Workspace})
	return func() (hosting.Link, bool) {
		first, last := selectedLines(st)
		return tree.FileLink(e.Path, first, last)
	}
}

// selectedLines are the lines the selection reaches, first to last from 1,
// 0 and 0 without one; a selection ending at the start of a line leaves that
// line out.
func selectedLines(st *editor.State) (first, last int) {
	sel := st.Selection()
	if sel.Anchor == sel.Head {
		return 0, 0
	}
	b := st.Buffer
	start, end := b.Pos(min(sel.Anchor, sel.Head)), b.Pos(max(sel.Anchor, sel.Head))
	last = end.Line + 1
	if end.Col == 0 && end.Line > start.Line {
		last--
	}
	return start.Line + 1, last
}
