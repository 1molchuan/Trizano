package filespane

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/outline"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// The path row: min-w-0 items-center text-xs text-subtle; a segment
	// shrink-0 rounded-md px-1, the last min-w-0 shrink truncate.
	crumbRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinWidth(0), theme.TextXS, s.TextColor(theme.Subtle))
	crumbSegment = s.Of(theme.Ghost, s.Height(24), s.Padding(0, 4), s.Radius(theme.RadiusMD), s.FontWeight(s.Regular), theme.TextXS, s.TextColor(theme.Subtle), s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	crumbLast = s.Of(s.NoShrink(false), s.MinWidth(0))
	// A symbol of the trail: its kind's icon before its name; in the list
	// of those beside it, the one the caret is in stands out.
	crumbSymbol = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(false), s.MinWidth(0))
	crumbHere   = s.Of(s.FontWeight(s.Medium))
	// Without a file, the workspace's name: min-w-0 truncate px-1.
	crumbTitle = s.Of(s.MinWidth(0), s.Padding(0, 4), theme.TextXS, s.TextColor(theme.Subtle), s.SingleLine(true))
	// A file outside the workspace: a tag, then its whole path cut at the
	// start. The tag is rounded-md border bg-accent/60 px-1.5 py-0.5 text-[11px].
	externalRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0))
	externalTag  = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted))
	externalName = s.Of(s.MinWidth(0), s.FontSize(13), s.TextColor(theme.Subtle), s.SingleLine(true))
)

// breadcrumb is the open file's path, whose segments show their folder in
// the tree; past three segments the middle folds into "…", which lists them.
// Without a file, the workspace's name.
func (pn *pane) breadcrumb() {
	ui.DynamicOn(pn.active.Get, func(path string) {
		if path == "" {
			ui.Text(func() string { return pn.p.Workspace.Get().GetTitle() }).Style(crumbTitle)
			return
		}
		parts := strings.Split(path, "/")
		type segment struct{ name, path string }
		segments := make([]segment, len(parts))
		for i, name := range parts {
			segments[i] = segment{name, strings.Join(parts[:i+1], "/")}
		}
		var folded []segment
		shown := segments
		if len(segments) > 3 {
			folded = segments[1 : len(segments)-1]
			shown = []segment{segments[0], {}, segments[len(segments)-1]}
		}
		ui.Row().Style(crumbRow).Role(ui.RoleNavigation).Label("文件路径").Children(func() {
			for i, seg := range shown {
				if i > 0 {
					ui.Text("/").Style(s.NoShrink(true)).Role(ui.RoleNone)
				}
				switch {
				case seg.path == "":
					open := ui.NewSignal(false)
					mb := ui.MenuBase(open)
					mb.Trigger.Label("显示省略的文件夹").Style(crumbSegment).Children(func() { ui.Text("…") })
					mb.Popup(func(p ui.Element) {
						panel(p, 0)
						for _, f := range folded {
							menuItem(mb, nil, f.name).OnClick(func() { pn.showInTree(f.path) })
						}
					}, ui.Placement{Align: s.Start})
				default:
					el := ui.Button("").Label(seg.name).Tooltip(seg.path).Style(crumbSegment, s.When(i == len(shown)-1, crumbLast)).OnClick(func() { pn.showInTree(seg.path) })
					el.Children(func() { ui.Text(seg.name).Style(oneLine) })
				}
			}
			pn.symbolTrail(path)
		})
	})
}

// link is a symbol of the breadcrumb's trail, with those beside it.
type link struct {
	node     *outline.Node
	siblings []*outline.Node
}

// symbolTrail follows the path with the symbols the caret is in, as
// "main.go › Server › handle", while the file's language server gives them:
// a symbol lists those beside it, to go to one.
func (pn *pane) symbolTrail(path string) {
	symbols := lsp.For(pn.p.M, pn.p.Act).Of(pn.node, pn.p.Workspace.Peek().GetName()).Symbols(func() string { return path })
	h := editor.Active()
	trail := ui.NewMemoFunc(func() []*link {
		st, nodes := h.Status.Get(), symbols.Get()
		if st == nil || st.WsKey != pn.wsKey || st.Path != path {
			return nil
		}
		var out []*link
		for _, n := range outline.PathLine(nodes, st.Line) {
			out = append(out, &link{n, nodes})
			nodes = n.Children
		}
		return out
	}, func(a, b []*link) bool {
		return slices.EqualFunc(a, b, func(x, y *link) bool { return x.node == y.node })
	})
	ui.For(trail, func(l *link) *outline.Node { return l.node }, func(l *link) {
		icon.Of(icon.ChevronRight, 12).Style(s.NoShrink(true))
		open := ui.NewSignal(false)
		mb := ui.MenuBase(open)
		mb.Trigger.Label(l.node.Name).Style(crumbSegment, crumbSymbol).Children(func() {
			icon.Of(editor.SymbolIcon(l.node.Symbol), 12).Style(s.NoShrink(true))
			ui.Text(l.node.Name).Style(oneLine)
		})
		mb.Popup(func(p ui.Element) {
			panel(p, 0)
			for _, n := range l.siblings {
				it := menuItem(mb, editor.SymbolIcon(n.Symbol), n.Name).OnClick(func() { h.GoToLine(n.Line) })
				if n == l.node {
					it.Style(crumbHere)
				}
			}
		}, ui.Placement{Align: s.Start})
	})
}

// showInTree shows a folder of the open file's path in the tree: the tree
// comes up first, showing the open file, if it was away.
func (pn *pane) showInTree(path string) {
	if pn.showIn != nil {
		pn.showIn(path)
		return
	}
	reveal := func() { pn.f.reveal(pn.wsKey, path, path != pn.active.Peek()) }
	if pn.treeShown() {
		reveal()
		return
	}
	pn.showTree(true)
	pn.c.Post(reveal)
}

// externalPath is what stands for the breadcrumb of a file outside the
// workspace: what it is, and its whole path.
func (pn *pane) externalPath() {
	ui.DynamicOn(pn.active.Get, func(path string) {
		worktree := ""
		if se := pn.session(); se != nil {
			worktree = se.Info.Peek().GetWorktreePath()
		}
		kind := "外部文件"
		if _, in := relativeTo(worktree, path); worktree != "" && in {
			kind = "Worktree"
		}
		ui.Row().Style(externalRow).Tooltip(path + "（只读）").Children(func() {
			ui.Text(kind).Style(externalTag)
			ui.Text(path).Style(externalName).TruncateStart()
		})
	})
}
