package gitpane

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// treeWidthKey is where the web keeps the tree's width, a number of
	// pixels.
	treeWidthKey = "trizano:diff-tree-width"
	// The tree is 224 wide until dragged, between 180 and 480 (WIDTH_MIN,
	// WIDTH_MAX).
	treeWidth, treeWidthMin, treeWidthMax = 224, 180, 480
	// treeIndent is how far each folder's rows sit in (ps-1.5 and 12 a
	// level).
	treeIndent = 12
)

func clampWidth(w float32) float32 {
	return float32(int(min(treeWidthMax, max(treeWidthMin, w)) + 0.5))
}

// section is a part of the tree: its files, and what each file's button
// does to it, "" for none.
type section struct {
	title   string
	entries []TreeEntry
	action  string
}

// sections are the tree's parts: the staged and the unstaged files of all
// the changes, else the scope's own, filtered.
func (ch *changes) sections() []section {
	tf := ch.tfiles.Get()
	if len(tf.paths) == 0 {
		return nil
	}
	filter := strings.ToLower(ch.filter.Get())
	entries := func(paths []string) []TreeEntry {
		var out []TreeEntry
		for _, id := range paths {
			if _, ok := tf.files[id]; ok {
				if shown := ch.locate(id).shown; strings.Contains(strings.ToLower(shown), filter) {
					out = append(out, TreeEntry{ID: id, Path: shown})
				}
			}
		}
		return out
	}
	in := func(files []string) []string {
		return slices.DeleteFunc(files, func(p string) bool { _, ok := tf.files[p]; return !ok })
	}
	staged, unstaged := in(pathsOf(ch.staged.Get())), in(pathsOf(ch.unstaged.Get()))
	sc := ch.diffScope.Get()
	switch {
	case ch.writable.Get() && sc == "all":
		var out []section
		if len(staged) > 0 {
			out = append(out, section{fmt.Sprintf("已暂存 (%d)", len(staged)), entries(staged), "unstage"})
		}
		if len(unstaged) > 0 {
			out = append(out, section{fmt.Sprintf("未暂存 (%d)", len(unstaged)), entries(unstaged), "stage"})
		}
		return out
	case ch.writable.Get() && sc == "staged":
		return []section{{fmt.Sprintf("已暂存 (%d)", len(tf.paths)), entries(tf.paths), "unstage"}}
	case ch.writable.Get():
		return []section{{fmt.Sprintf("未暂存 (%d)", len(tf.paths)), entries(tf.paths), "stage"}}
	case sc == "session":
		return []section{{fmt.Sprintf("待审阅 (%d)", len(tf.paths)), entries(tf.paths), ""}}
	}
	return []section{{fmt.Sprintf("已更改的文件 (%d)", len(tf.paths)), entries(tf.paths), ""}}
}

// mixed reports whether, of all the changes, a file has both staged and
// unstaged ones, which only their own scopes tell apart.
func (ch *changes) mixed() bool {
	if !ch.writable.Get() || ch.diffScope.Get() != "all" {
		return false
	}
	unstaged := pathsOf(ch.unstaged.Get())
	return slices.ContainsFunc(pathsOf(ch.staged.Get()), func(p string) bool { return slices.Contains(unstaged, p) })
}

// treeRow is a row of the tree: the note, a section's title, a folder or a
// file.
type treeRow struct {
	kind              uint8
	section, depth    int
	path, id, name    string
	title, action     string
	open              bool
	change            string
	adds, dels        int
	untracked, filter bool
}

const (
	noteRow uint8 = iota
	titleRow
	dirRow
	fileRow
)

var (
	// The tree: beside the diff, bg-card/30.
	treeBox = s.Of(s.NoShrink(true), s.MinHeight(0), s.Background(theme.Card.Alpha(0.3)))
	// Its filter: p-2 border-b, a field h-7 rounded-md bg-background/80.
	filterBox  = s.Of(s.Padding(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	treeList   = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(6, 0))
	treeNote   = s.Of(s.Margin(0, 8, 8, 8), s.Padding(6, 8), s.Radius(theme.RadiusMD), s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.FontSize(11), muted, s.LineHeight(1.625))
	treeTitle  = s.Of(s.Padding(4, 10), s.FontWeight(s.Medium), s.FontSize(11), muted)
	treeTitleG = s.Margin(8, 0, 0, 0)
	// A folder's or a file's row: rounded-md py-1 pe-1.5 text-xs, gap-1,
	// bg-accent hovered; the file shown bg-accent.
	treeItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(4, 6, 4, 0), s.Radius(theme.RadiusMD), theme.TextXS,
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	dirItem     = s.Of(treeItem, muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	currentItem = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	fileButton  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer))
	fileName    = s.Of(s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text.Alpha(0.85)))
	// A file's button: size-4, shown while its row is hovered (always on a
	// touch screen).
	rowAction = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		muted, s.Hover(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.4)))
	hoverOnly = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
)

// fileTree is the changed files as a folding tree beside the diff
// (DiffFileTree): folders of one folder in one row, each file with its
// change and lines, the file at the top of the diff marked, and a line on
// its left to make it wider.
func (ch *changes) fileTree() {
	st := store.Use()
	stored, _ := st.Local.Get(treeWidthKey)
	n, err := strconv.ParseFloat(stored, 32)
	if err != nil {
		n = treeWidth
	}
	width := ui.NewSignal(clampWidth(float32(n)))
	live := ui.NewSignal(width.Peek())
	// Folded folders by section and path; a filter shows every match,
	// folded or not.
	folded := ui.NewSignalFunc(map[string]bool{}, nil)
	sections := ui.NewMemoFunc(ch.sections, nil)
	rows := ui.NewMemoFunc(func() []treeRow {
		var out []treeRow
		if ch.mixed() {
			out = append(out, treeRow{kind: noteRow})
		}
		filtered := ch.filter.Get() != ""
		tf := ch.tfiles.Get()
		for i, sec := range sections.Get() {
			out = append(out, treeRow{kind: titleRow, section: i, title: sec.title})
			var walk func(nodes []*TreeNode, depth int)
			walk = func(nodes []*TreeNode, depth int) {
				for _, n := range nodes {
					if n.Dir {
						open := filtered || !folded.Get()[fmt.Sprint(i, ":", n.Path)]
						out = append(out, treeRow{kind: dirRow, section: i, depth: depth, path: n.Path, name: n.Name, open: open})
						if open {
							walk(n.Children, depth+1)
						}
						continue
					}
					f := tf.files[n.ID]
					untracked := ch.diffScope.Get() != "session" && commitOf(ch.diffScope.Get()) == "" && ch.untracked(n.ID)
					out = append(out, treeRow{kind: fileRow, section: i, depth: depth, path: n.Path, id: n.ID, name: n.Name, action: sec.action,
						change: f.change, adds: f.adds, dels: f.dels, untracked: untracked})
				}
			}
			walk(BuildDiffTree(sec.entries), 0)
		}
		return out
	}, slices.Equal)
	current := ui.NewMemo(func() string {
		if ch.single.Get() {
			return ch.active.Get()
		}
		return ch.top.Get()
	})
	isCurrent := ui.NewSelector(current)
	busy := func() bool { return ch.w.busy.Get() > 0 }
	// A finger hovers nothing: the rows' buttons show without it.
	touch := func() bool { return ch.c.Preferences().Pointer == ui.PointerCoarse }
	toggleDir := func(key string) {
		next := map[string]bool{key: !folded.Peek()[key]}
		for k, v := range folded.Peek() {
			if k != key {
				next[k] = v
			}
		}
		folded.Set(next)
	}

	panes.Handle(true, "调整文件列表宽度", func(offset float32) { live.Set(clampWidth(width.Peek() - offset)) }, func(offset float32) {
		w := clampWidth(width.Peek() - offset)
		width.Set(w)
		live.Set(w)
		st.Local.Set(treeWidthKey, strconv.Itoa(int(w)))
	})
	ui.Column().Style(treeBox, s.Width(func() s.Length { return s.Px(live.Get()) })).Label("变更文件").Children(func() {
		ui.Box().Style(filterBox).Children(func() {
			ui.TextInput(ch.filter).Placeholder("筛选文件…").Label("筛选变更文件").Style(smallField, s.Width(s.Fill), s.Background(s.Palette.Background.Alpha(0.8)))
		})
		var list *ui.ListElement[treeRow, string]
		list = ui.List(rows, func(r treeRow) string { return fmt.Sprint(r.kind, ":", r.section, ":", r.path, ":", r.title) }, func(r treeRow, _ ui.ListRow) {
			indent := s.PaddingLeft(float32(6 + r.depth*treeIndent))
			switch r.kind {
			case noteRow:
				ui.Text("同时有已暂存和未暂存改动的文件，切到“未暂存”或“已暂存”可逐块暂存或取消暂存").Style(treeNote)
			case titleRow:
				ui.Text(r.title).Style(treeTitle, s.When(r.section > 0, treeTitleG)).Role(ui.RoleHeading)
			case dirRow:
				ui.Row().Style(dirItem, indent).Role(ui.RoleTreeItem).Label(r.path).Tooltip(r.path).OnClick(func() { toggleDir(fmt.Sprint(r.section, ":", r.path)) }).
					Children(func() {
						icon.Of(icon.ChevronRight, 14).Style(noShrink, s.When(r.open, s.Rotate(90)))
						ui.Text(r.name).Style(oneLine)
					})
			default:
				l := letters[r.change]
				if r.untracked {
					l = letters["untracked"]
				}
				// The file at the top of the diff is checked, as the web's aria-current.
				current := func() bool { return isCurrent.Is(r.id) }
				ui.Row().Group().Style(treeItem, indent, s.When(current, currentItem)).Role(ui.RoleTreeItem).Label(r.path).Checked(current).Children(func() {
					ui.Row().Style(fileButton).Label(r.path).Tooltip(r.path).OnClick(func() { ch.selectFile(r.id) }).Children(func() {
						icon.Of(icon.File, 14).Style(subtle, noShrink, s.Margin(0, 0, 0, 18))
						ui.Text(r.name).Style(fileName, s.When(current, s.TextColor(s.Palette.Text)))
					})
					if r.adds > 0 || r.dels > 0 {
						stat(func() int { return r.adds }, func() int { return r.dels }, s.Of(noShrink, s.FontSize(10), s.Opacity(0.8)))
					}
					ui.Text(l.letter).Tooltip(l.title).Style(s.Width(12), noShrink, s.TextAlign(s.Center), theme.Mono, s.FontSize(10), s.TextColor(l.color))
					if r.action != "" {
						label, tip, ic := "暂存 "+r.path, "暂存", icon.Plus
						if r.action == "unstage" {
							label, tip, ic = "取消暂存 "+r.path, "取消暂存", icon.Minus
						}
						ui.ButtonBase().Label(label).Tooltip(tip).Style(rowAction, s.When(func() bool { return !touch() }, hoverOnly)).Disabled(busy).OnClick(func() {
							if r.action == "unstage" {
								ch.unstage([]string{r.id}, false)
							} else {
								ch.stage([]string{r.id}, false)
							}
						}).Children(func() { icon.Of(ic, 12) })
					}
				})
			}
		}).Label("变更文件列表").Style(treeList)
		// The current file's row scrolls into the list's sight.
		ui.Watch(current.Get, func(id, _ string) {
			if i := slices.IndexFunc(rows.Peek(), func(r treeRow) bool { return r.kind == fileRow && r.id == id }); i != -1 {
				list.ScrollTo(i, 0)
			}
		})
	})
}

// untracked reports whether a file of the work tree is not tracked.
func (ch *changes) untracked(path string) bool {
	for _, f := range ch.tree.Status.Get().GetFiles() {
		if f.GetPath() == path {
			return f.GetUnstaged() == nodev1.GitChange_GIT_CHANGE_UNTRACKED
		}
	}
	return false
}

// selectFile shows a file the tree names: alone in single-file mode, else
// at the top of the diff.
func (ch *changes) selectFile(id string) {
	if ch.single.Peek() {
		ch.selectSingle(id)
		return
	}
	ch.jumpTo(id, 0)
}
