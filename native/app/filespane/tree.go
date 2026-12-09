package filespane

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The workspace's folders as a lazily loaded tree (FileTree), after Claude
// Desktop's file tree: folders show only a chevron, files their kind's icon
// in the same column, ignored entries are dimmed.

var (
	// The tree: py-1, scrolling.
	treeList = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 0))
	// A row: mx-1 h-7 gap-1.5 rounded-md pe-2 text-[14px], bg-accent hovered,
	// bg-foreground/10 for the file open, the ring of a cursor inset while
	// the tree has the keyboard.
	treeRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Margin(0, 4), s.Gap(6), s.Padding(0, 8, 0, 0), s.Radius(theme.RadiusMD), s.FontSize(14), s.FixedLineHeight(20),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	rowOpen    = s.Of(s.Background(s.Palette.Text.Alpha(0.1)), s.Hover(s.Background(s.Palette.Text.Alpha(0.1))))
	rowIgnored = s.TextColor(theme.Subtle)
	rowCursor  = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Focus))
	// A folder a file is dragged over: bg-primary/15 with a ring of it at 60%.
	rowDrop = s.Of(s.Background(s.Palette.Accent.Alpha(0.15)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.6)))
	// The icon's box: size-4, text-subtle.
	rowIcon = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.TextColor(theme.Subtle))
	rowName = s.Of(s.MinWidth(0), s.SingleLine(true))
	// The note of a listing cut short: mx-1 h-7 text-xs muted.
	moreRow = s.Of(s.Height(28), s.Margin(0, 4), s.Align(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Direction(s.Horizontal))
)

// treeIndent is how far each folder's rows sit in, 12 a level after the 8
// of the first.
const treeIndent = 12

// row is a row of the tree: an entry of a listing, or the note that a
// listing was cut short.
type row struct {
	more, dir, ignored bool
	path               string
	depth              int
}

// tree is the workspace's tree with its menu (FileTree).
func (pn *pane) tree() {
	f, wk := pn.f, pn.wsKey
	v := f.of(wk)
	ws := func() string { return pn.p.Workspace.Get().GetName() }
	// Its rows take files dropped on them, and may go before the pane does,
	// as the IDE shows another view.
	ui.OnCleanup(func() { dnd.Forget(pn.c) })
	// Folders listed before the pane was last open may have changed since.
	ui.Watch(func() int { return 0 }, func(int, int) { f.expire(wk) })
	// The open folders are listed, and again as a refresh asks.
	type ask struct {
		dirs    string
		version int
	}
	ui.Watch(func() ask {
		open := v.expanded.Get()
		return ask{fmtDirs(open), v.version.Get()}
	}, func(ask, ask) {
		for _, dir := range append([]string{""}, v.expanded.Peek()...) {
			f.load(pn.node, wk, ws(), dir)
		}
	})
	// A file shown is revealed, and scrolled to.
	pending := true
	ui.Watch(pn.active.Get, func(active, _ string) {
		if active != "" && active != settings.IDEJSONPath {
			f.reveal(wk, active, false)
			pending = true
		}
	})
	rows := ui.NewMemoFunc(func() []row {
		open := map[string]bool{}
		for _, d := range v.expanded.Get() {
			open[d] = true
		}
		var out []row
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			l := v.listing(dir).Get()
			if l == nil {
				return
			}
			for _, e := range l.entries {
				out = append(out, row{path: e.GetPath(), dir: e.GetDirectory(), ignored: e.GetIgnored(), depth: depth})
				if e.GetDirectory() && open[e.GetPath()] {
					walk(e.GetPath(), depth+1)
				}
			}
			if l.truncated {
				out = append(out, row{more: true, path: dir, depth: depth})
			}
		}
		walk("", 0)
		return out
	}, slices.Equal)
	isActive, isCursor := ui.NewSelector(pn.active), ui.NewSelector(v.cursor)
	// entries are the rows the keyboard goes over: the entries.
	entries := func() []row { return slices.DeleteFunc(slices.Clone(rows.Peek()), func(r row) bool { return r.more }) }
	at := func() int {
		return slices.IndexFunc(rows.Get(), func(r row) bool { return !r.more && r.path == v.cursor.Get() })
	}
	focused := ui.NewSignal(false)

	var list *ui.ListElement[row, string]
	activate := func(r row, preview bool) {
		f.setCursor(wk, r.path)
		switch {
		case r.dir:
			f.toggle(wk, r.path)
		case preview:
			pn.ps.PreviewFile(wk, r.path)
			pn.floatingOn.Set(false)
		default:
			pn.openFile(r.path, 0)
		}
	}
	move := func(to string) {
		f.setCursor(wk, to)
		pending = true
	}
	onKey := func(k ui.KeyEvent) bool {
		list := entries()
		cur := slices.IndexFunc(list, func(r row) bool { return r.path == v.cursor.Peek() })
		step := map[ui.Key]int{ui.KeyDown: 1, ui.KeyUp: -1}[k.Key]
		switch {
		case step != 0:
			next := 0
			if cur != -1 {
				next = max(0, min(len(list)-1, cur+step))
			}
			if len(list) > 0 {
				move(list[next].path)
			}
		case cur == -1:
			return false
		case k.Key == ui.KeyRight:
			c := list[cur]
			if !c.dir {
				return false
			}
			if !slices.Contains(v.expanded.Peek(), c.path) {
				f.toggle(wk, c.path)
			} else if cur+1 < len(list) && dirName(list[cur+1].path) == c.path {
				move(list[cur+1].path)
			}
		case k.Key == ui.KeyLeft:
			c := list[cur]
			if c.dir && slices.Contains(v.expanded.Peek(), c.path) {
				f.collapse(wk, c.path)
			} else if dirName(c.path) != "" {
				move(dirName(c.path))
			}
		case k.Key == ui.KeyEnter && !enterRenames:
			activate(list[cur], false)
		default:
			return pn.treeKey(k, list[cur])
		}
		return true
	}

	root := ui.Column().Style(s.Grow(1), s.MinHeight(0)).Role(ui.RoleTree).Label("文件树").Focusable().FocusRing(false).OnFocus(focused.Set).OnKey(onKey)
	pn.treeRoot = root
	root.Children(func() {
		list = ui.List(rows, func(r row) string {
			if r.more {
				return "more:" + r.path
			}
			return r.path
		}, func(r row, _ ui.ListRow) {
			if r.more {
				ui.Row().Style(moreRow, s.PaddingLeft(float32(8+r.depth*treeIndent))).Children(func() { ui.Text("还有更多条目没有列出") })
				return
			}
			pn.treeRow(r, isActive, isCursor, focused, activate)
		}).RowHeight(28).Label("文件").Style(treeList)
		pn.takeDrops(list.Element, "")
		contextMenu(list.Element, 0, func(m *ui.MenuParts) {
			pn.opsItems(m, "", true)
			pn.fileItems(m, "", true, func() { pn.pickUpload("") })
		})
	})
	// The cursor's row scrolls into the list's sight once it moved (a folder
	// shown from the path row too), as soon as it is drawn, not again on
	// every refresh.
	scrolledTo := ""
	ui.Watch(func() [2]any { return [2]any{at(), v.cursor.Get()} }, func(cur, _ [2]any) {
		i, path := cur[0].(int), cur[1].(string)
		if i == -1 || !pending && scrolledTo == path {
			return
		}
		list.ScrollTo(i, 0)
		pending, scrolledTo = false, path
	})
}

func fmtDirs(dirs []string) string {
	out := ""
	for _, d := range dirs {
		out += d + "\x00"
	}
	return out
}

// treeRow is a row of an entry.
func (pn *pane) treeRow(r row, isActive, isCursor *ui.Selector[string], focused *ui.Signal[bool], activate func(row, bool)) {
	f, wk := pn.f, pn.wsKey
	v := f.of(wk)
	name := baseName(r.path)
	open := ui.NewMemo(func() bool { return slices.Contains(v.expanded.Get(), r.path) })
	el := ui.Row().Style(treeRow, s.PaddingLeft(float32(8+r.depth*treeIndent)),
		s.When(r.ignored, rowIgnored), s.When(func() bool { return isActive.Is(r.path) }, rowOpen),
		s.When(func() bool { return focused.Get() && isCursor.Is(r.path) }, rowCursor),
		s.When(func() bool { return r.dir && pn.dropDir.Get() == r.path }, rowDrop))
	el.Role(ui.RoleTreeItem).Label(r.path).Tooltip(r.path).Level(r.depth + 1).AccessSelected(func() bool { return isActive.Is(r.path) })
	if r.dir {
		el.Expanded(open)
	}
	el.Drag(dnd.File{Node: pn.node, Workspace: pn.target().workspace, Path: r.path, Dir: r.dir})
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !r.dir {
			pn.openFile(r.path, 0)
		}
	}).OnClick(func() { activate(r, true) })
	// Files dragged from outside upload into the folder the row is or is in.
	into := r.path
	if !r.dir {
		into = dirName(r.path)
	}
	pn.takeDrops(el, into)
	el.OnFileDragOver(func(in bool) {
		switch {
		case in:
			pn.dropDir.Set(into)
		case pn.dropDir.Peek() == into:
			pn.dropDir.Set("")
		}
	}).OnFileDrop(func(paths []string) {
		pn.dropDir.Set("")
		pn.dropping.Set(false)
		pn.uploadPaths(into, paths)
	})
	el.Children(func() {
		ui.Box().Style(rowIcon).Children(func() {
			if r.dir {
				icon.Of(icon.ChevronRight, 14).Style(s.When(open, s.Rotate(90)))
			} else {
				icon.Seti(r.path, 16, 14)
			}
		})
		ui.Show(func() bool { return v.renaming.Get() == r.path }, func() { pn.renameField(r.path, r.dir) }, func() { ui.Text(name).Style(rowName) })
	})
	contextMenu(el, 0, func(m *ui.MenuParts) {
		pn.opsItems(m, r.path, r.dir)
		pn.fileItems(m, r.path, r.dir, func() { pn.pickUpload(into) })
	})
}
