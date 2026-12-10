package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/hosting"
)

// hostingMenu adds to the editor's context menu the file's pages on the
// platform its repository is hosted on, "在 GitHub 中打开" and "复制 GitHub
// 链接", after the items already in it, and only while there is such a page:
// a remote of a known platform and a file the remote can have. A selection
// makes the link point at its lines. The link is to the branch the work tree
// is on, so a file with changes not pushed is not quite as the page shows it.
func (v *view) hostingMenu(e *Entry, st *editor.State) {
	// Only files of the workspace, as the git of the editor's view has.
	if strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, ":") {
		return
	}
	tree := git.For(v.m, v.act).Cached(git.Key{Node: e.Node, Workspace: e.Workspace})
	more := st.ContextMenu
	st.ContextMenu = func(m *ui.Menu) {
		more(m)
		first, last := selectedLines(st)
		link, ok := tree.FileLink(e.Path, first, last)
		if !ok {
			return
		}
		m.Item(hosting.OpenWords(link)).OnClick(func() { hosting.Open(v.c, link) })
		m.Item(hosting.CopyWords(link)).OnClick(func() { hosting.Copy(v.c, link) })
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
