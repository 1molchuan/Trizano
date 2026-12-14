package gitpane

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// highlightMax is the changed lines past which a file shows plain, and
	// only once asked for (HIGHLIGHT_MAX).
	highlightMax = 2000
	// commentHeight is the room a note being written takes under its line:
	// py-2 around a field h-7, and the borders.
	commentHeight = 46
	// headHeight is a file's header, h-8.
	headHeight = 32
)

// rowKind is what a row of the diff's list is: a file's header, which
// stays atop the list while the file scrolls under it, the file's diff, or
// the note that the diff was cut.
type rowKind uint8

const (
	headRow rowKind = iota
	bodyRow
	cutRow
)

type row struct {
	kind rowKind
	f    *git.DiffFile
}

func rowKey(r row) string {
	if r.kind == cutRow {
		return "cut"
	}
	return fmt.Sprint(r.kind, r.f.Path)
}

// comment is the note being written for a line of a file, by the side and
// the line of the side's text it was picked on.
type comment struct {
	path string
	side editor.DiffSide
	line int
	loc  annotations.Location
	id   string
	text string
	note *ui.Signal[string]
}

// fileList is the diff's files, one under the other.
type fileList struct {
	list *ui.ListElement[row, string]
	rows *ui.Memo[[]row]
	// states are the viewers shown, by path, for a jump to a line.
	states map[string]*editor.DiffState
}

var (
	// A file's header: h-8, border-b, bg-background, ps-2 pe-1.5,
	// text-[13px], gap-1.5.
	headBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(headHeight), s.Gap(6), s.Padding(0, 6, 0, 8), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.Divider), s.Background(s.Palette.Background), s.FontSize(13))
	foldButton = s.Of(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	nameButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Cursor(s.CursorPointer))
	linkName   = s.Hover(s.Underline(true))
	letterBox  = s.Of(s.Width(12), s.NoShrink(true), s.TextAlign(s.Center), theme.Mono, s.FontWeight(s.Semibold), s.FontSize(11))
	restButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Grow(1), s.MinWidth(8), s.Height(s.Fill), s.Cursor(s.CursorPointer))
	muted      = s.TextColor(s.Palette.TextMuted)
	subtle     = s.TextColor(theme.Subtle)
	// A file's section ends in a line (border-b).
	fileEnd = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// A note in place of a diff: px-3 py-2 text-xs, muted.
	noteBox   = s.Of(s.Padding(8, 12), theme.TextXS, muted)
	askButton = s.Of(s.Width(s.Fill), s.Padding(8, 12), theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	// A hunk's header: bg-info-surface/40 px-3, muted; its buttons
	// text-[11px] px-1.5 py-0.5, rounded, hover bg-accent.
	hunkBox    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(0, 12), s.Background(theme.InfoSurface.Alpha(0.4)), muted)
	hunkButton = s.Of(s.Padding(2, 6), s.Radius(theme.RadiusSM), s.FontSize(11), s.Font(theme.Font), s.TextColor(s.Palette.Text.Alpha(0.8)), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.5)))
	// The note of a line: border-y bg-card px-3 py-2 gap-2.
	commentBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.BorderWidth(1, 0, 1, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Card), s.Height(commentHeight))
	cutNote = s.Of(s.Padding(12), theme.TextXS, muted)
)

// filesView is the list of the diff's files.
func (ch *changes) filesView() {
	fl := &fileList{states: map[string]*editor.DiffState{}}
	ch.files = fl
	fl.rows = ui.NewMemoFunc(func() []row {
		r := ch.shown.Get()
		var out []row
		for _, f := range r.files {
			out = append(out, row{headRow, f})
			if !ch.collapsed(f.Path) {
				out = append(out, row{bodyRow, f})
			}
		}
		if r.truncated {
			out = append(out, row{kind: cutRow})
		}
		return out
	}, slices.Equal)
	c := ui.Current()
	fl.list = ui.List(fl.rows, rowKey, func(r row, _ ui.ListRow) {
		switch r.kind {
		case headRow:
			ch.header(r.f)
		case bodyRow:
			ui.Column().Style(fileEnd).Children(func() {
				ch.fileBody(r.f)
				ch.flashed(r.f.Path)
			})
		default:
			ui.Text("差异超过 4 MiB，只显示了前面的文件").Style(cutNote)
		}
	}).Header(func(r row) bool { return r.kind == headRow }).EstimatedRowHeight(headHeight).Label("差异").Style(s.Grow(1), s.MinHeight(0), floatRoom(ch.p, 0))
	ui.OnCleanup(func() {
		if ch.files == fl {
			ch.files = nil
		}
	})
	// The list asks which rows to keep as it lays out, as it scrolls too:
	// the row at its top then names the file the tree marks.
	fl.list.Keep(func() []int {
		first, _ := fl.list.Visible()
		if rows := fl.rows.Peek(); first < len(rows) && rows[first].f != nil && rows[first].f.Path != ch.top.Peek() {
			path := rows[first].f.Path
			c.Post(func() { ch.top.Set(path) })
		}
		return nil
	})
}

// header is a file's header (DiffFileView's): its fold, its path, which
// opens it, its change and lines, and its writes.
func (ch *changes) header(f *git.DiffFile) {
	at := ch.locate(f.Path)
	slash := strings.LastIndex(at.shown, "/")
	busy := func() bool { return ch.w.busy.Get() > 0 }
	sc := ch.diffScope.Peek()
	st := func() *nodev1.GitFile {
		for _, g := range ch.tree.Status.Get().GetFiles() {
			if g.GetPath() == f.Path {
				return g
			}
		}
		return nil
	}
	untracked := func() bool {
		return sc != "session" && commitOf(sc) == "" && st().GetUnstaged() == nodev1.GitChange_GIT_CHANGE_UNTRACKED
	}
	canStage := func() bool {
		return ch.writable.Get() && (st() != nil && st().GetUnstaged() != 0 || st() == nil && sc != "staged")
	}
	canUnstage := func() bool {
		return ch.writable.Get() && (st() != nil && st().GetStaged() != 0 || st() == nil && sc == "staged")
	}
	canDiscard := func() bool { return ch.writable.Get() && st().GetUnstaged() != 0 }
	opens := f.Change != git.ChangeDeleted || sc == "session"
	open := func() {
		if sc == "session" && ch.ps.IsIDE(ch.wsKey) {
			ch.ps.ShowReviewFile(ch.wsKey, f.Path)
			return
		}
		ch.ps.OpenFile(ch.p.Scope, ch.wsKey, at.relative, firstLine(f))
	}
	foldLabel := func() string {
		if ch.collapsed(f.Path) {
			return "展开 " + at.shown
		}
		return "折叠 " + at.shown
	}
	ui.Row().Style(headBox).Children(func() {
		ui.ButtonBase().Label(foldLabel).Style(foldButton).OnClick(func() { ch.toggle(f.Path) }).Children(func() {
			icon.Of(icon.ChevronRight, 14).Style(s.Rotate(func() float32 {
				if ch.collapsed(f.Path) {
					return 0
				}
				return 90
			}))
		})
		title := f.Path
		switch {
		case f.FromPath != "":
			title = f.FromPath + " → " + f.Path
		case opens:
			title = "在编辑区打开 " + f.Path
		}
		name := ui.ButtonBase().Label(at.shown).Tooltip(title).Style(nameButton, s.When(opens, linkName))
		name.OnClick(func() {
			if opens {
				open()
			} else {
				ch.toggle(f.Path)
			}
		}).Children(func() {
			icon.Seti(at.shown, 14, 12).Style(noShrink)
			ui.Row().Style(s.MinWidth(0)).Children(func() {
				ui.Text(at.shown[:slash+1]).Style(muted, oneLine)
				ui.Text(at.shown[slash+1:]).Style(noShrink)
			})
		})
		ui.Text(func() string { return letters[ch.changeOf(f, untracked())].letter }).Style(letterBox, s.TextColor(func() s.Color {
			return letters[ch.changeOf(f, untracked())].color
		})).Tooltip(func() string { return letters[ch.changeOf(f, untracked())].title })
		ui.ButtonBase().Label(foldLabel).Style(restButton).OnClick(func() { ch.toggle(f.Path) }).Children(func() {
			if !f.Binary {
				stat(func() int { return f.Adds }, func() int { return f.Dels }, s.Of(noShrink, s.Padding(0, 0, 0, 8)))
			}
		})
		ui.Show(canStage, func() {
			panes.Button(icon.Plus, "暂存此文件").Disabled(busy).OnClick(func() { ch.stage([]string{f.Path}, false) })
		})
		ui.Show(canUnstage, func() {
			panes.Button(icon.Minus, "取消暂存此文件").Disabled(busy).OnClick(func() { ch.unstage([]string{f.Path}, false) })
		})
		ui.Show(canDiscard, func() {
			panes.Button(icon.RotateCcw, "放弃此文件改动").Disabled(busy).OnClick(func() { ch.discard(f.Path, untracked()) })
		})
		if opens {
			panes.Button(icon.FileText, "在文件窗格中打开").OnClick(open)
		}
		if f.Change != git.ChangeDeleted {
			ui.Show(func() bool { return ch.set.CanOpenIn(ch.c) }, func() {
				label := func() string { return "在 " + ch.set.PreferredEditor().Title + " 中打开" }
				panes.Button(icon.SquareArrowOut, "").Label(label).Tooltip(label).OnClick(func() {
					ch.h.OpenIn(ch.p.Key.Node, at.absolute, firstLine(f))
				})
			})
		}
	})
}

// changeOf is a file's change as its letter names it.
func (ch *changes) changeOf(f *git.DiffFile, untracked bool) string {
	if untracked {
		return "untracked"
	}
	return string(f.Change)
}

// fileBody is a file's diff, or why it shows none.
func (ch *changes) fileBody(f *git.DiffFile) {
	changed := f.Adds + f.Dels
	ui.Show(func() bool { return changed > highlightMax && !ch.asked.Get()[f.Path] }, func() {
		ui.ButtonBase().Style(askButton).OnClick(func() {
			asked := map[string]bool{f.Path: true}
			for k := range ch.asked.Peek() {
				asked[k] = true
			}
			ch.asked.Set(asked)
		}).Children(func() { ui.Text(fmt.Sprintf("%d 行改动，点击显示", changed)) })
	}, func() {
		switch {
		case f.Binary:
			ui.Text("二进制文件，无法显示差异").Style(noteBox)
		case f.Truncated:
			ui.Text("文件过大，无法显示差异").Style(noteBox)
		case len(f.Hunks) == 0 && f.Change == git.ChangeRenamed:
			ui.Text("只是重命名，内容没有变化").Style(noteBox)
		case len(f.Hunks) == 0:
			ui.Text("内容没有变化").Style(noteBox)
		default:
			ch.diffView(f)
		}
	})
}

// patchText is a file's patch as the viewer reads it.
func patchText(f *git.DiffFile) string {
	var b strings.Builder
	if f.Header != "" {
		b.WriteString(f.Header)
	} else {
		b.WriteString("--- a/" + f.Path + "\n+++ b/" + f.Path + "\n")
	}
	for _, h := range f.Hunks {
		b.WriteString(h.Raw)
	}
	return b.String()
}

// look is what the viewer of a diff is made for: made again as it changes.
type look struct {
	colors                   *settings.CodeColors
	dark, split, wrap, words bool
	size                     int
}

// diffView is a file's hunks in the diff viewer, unified or side by side,
// with the stage and unstage of each hunk on its header and a note to
// write on a line from its gutter.
func (ch *changes) diffView(f *git.DiffFile) {
	patch, err := editor.ParsePatch(patchText(f))
	if err != nil {
		ui.Text("无法解析改动：" + err.Error()).Style(noteBox)
		return
	}
	fp := patch[0]
	// The hunks by their headers, as the viewer writes them.
	hunks := map[string]*git.DiffHunk{}
	for i, h := range fp.Hunks {
		header := fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
		if h.Section != "" {
			header += " " + h.Section
		}
		hunks[header] = f.Hunks[i]
	}
	// The lines of each side's text, in its order.
	var sides [2][]*git.DiffLine
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			if l.Kind != git.KindAdd {
				sides[editor.DiffOld] = append(sides[editor.DiffOld], l)
			}
			if l.Kind != git.KindDel {
				sides[editor.DiffNew] = append(sides[editor.DiffNew], l)
			}
		}
	}
	fl := ch.files
	sc := ch.diffScope.Peek()
	st := func() *nodev1.GitFile {
		for _, g := range ch.tree.Status.Get().GetFiles() {
			if g.GetPath() == f.Path {
				return g
			}
		}
		return nil
	}
	// Hunks of a diff that ignores whitespace do not apply to the files as
	// they are. Of all the changes, a file with none staged shows its
	// unstaged hunks, and one with none left unstaged its staged ones.
	hunksWrite := func() bool {
		return ch.writable.Get() && st().GetUnstaged() != nodev1.GitChange_GIT_CHANGE_UNTRACKED && !ch.set.DiffIgnoreWhitespace.Get()
	}
	canStage := func() bool { return hunksWrite() && (sc == "unstaged" || sc == "all" && st().GetStaged() == 0) }
	canUnstage := func() bool { return hunksWrite() && (sc == "staged" || sc == "all" && st().GetUnstaged() == 0) }
	busy := func() bool { return ch.w.busy.Get() > 0 }

	ui.DynamicOn(func() look {
		return look{ch.set.CodeColors(), ch.c.Theme().Dark, ch.split(), ch.set.CodeWrap.Get(), ch.set.DiffWordDiff.Get(), ch.set.CodeFontSize.Get()}
	}, func(l look) {
		th := ui.Untrack(ch.c.Theme)
		colors := *theme.Editor
		// The viewer mixes its tints from these, which a pair or a token of the
		// palette has none of until resolved.
		colors.Added, colors.Deleted, colors.Background = th.Resolve(theme.DiffAdd), th.Resolve(theme.DiffDel), th.Resolve(s.Palette.Background)
		colors.Text = th.Resolve(colors.Text)
		theme.ApplyCode(&colors, l.colors)
		d := &editor.DiffState{
			Layout: editor.DiffUnified, FitContent: true, Theme: &colors, Font: editor.Font{Family: theme.Font, Size: float32(l.size)}, LineHeight: 1.5,
			Indicators: editor.DiffClassic, Wrap: l.wrap, Inline: editor.DiffInlineNone,
		}
		if l.split {
			d.Layout, d.Wrap = editor.DiffSplit, true
		}
		if l.words {
			d.Inline = editor.DiffInlineWordAlt
		}
		d.SetPatch(fp)
		if f.Adds+f.Dels <= highlightMax {
			lang := editor.LanguageFor(f.Path)
			d.Old.SetLanguage(lang)
			d.New.SetLanguage(lang)
		}
		d.RenderSeparator = func(sep ui.Element, info *editor.DiffSeparator) {
			h, ok := hunks[info.Header]
			if info.Lines > 0 || !ok {
				editor.DefaultSeparator(sep, info)
				return
			}
			sep.Style(hunkBox, s.Font(theme.Font), s.FontSize(float32(l.size))).Children(func() {
				ui.Text(h.Header).Style(oneLine)
				ui.Row().Style(s.Gap(4), noShrink).Children(func() {
					ui.Show(canStage, func() {
						ui.ButtonBase().Style(hunkButton).Disabled(busy).OnClick(func() {
							ch.w.run(func(sc state.Scope) { ch.g.StageFiles(sc, ch.key, git.Selection{Patch: git.HunkPatch(f, h)}, nil) })
						}).Children(func() { ui.Text("+ 暂存此块") })
					})
					ui.Show(canUnstage, func() {
						ui.ButtonBase().Style(hunkButton).Disabled(busy).OnClick(func() {
							ch.w.run(func(sc state.Scope) { ch.g.UnstageFiles(sc, ch.key, git.Selection{Patch: git.HunkPatch(f, h)}, nil) })
						}).Children(func() { ui.Text("− 取消暂存") })
					})
				})
			})
		}
		d.OnGutterButton = func(r editor.DiffLineRange) {
			if c := ch.comment.Peek(); c != nil && c.path == f.Path && c.side == r.Side && c.line == r.End {
				ch.comment.Set(nil)
				return
			}
			l := sides[r.Side][r.End]
			path, side, no := f.Path, "new", l.New
			if r.Side == editor.DiffOld {
				side, no = "old", l.Old
				if f.FromPath != "" {
					path = f.FromPath
				}
			}
			root := ch.key.Worktree
			if root == "" {
				root = ch.p.Workspace.Peek().GetPath()
			}
			at := ch.locate(path)
			ch.comment.Set(&comment{
				path: f.Path, side: r.Side, line: r.End, text: l.Text, note: ui.NewSignal(""),
				id: git.DiffAnnotationID(at.shown, no),
				loc: annotations.Location{
					Node: ch.key.Node, Workspace: ch.key.Workspace, Root: root,
					Path: at.relative, Side: side, StartLine: no, EndLine: no,
				},
			})
		}
		d.RenderAnnotation = func(editor.DiffAnnotation) { ch.commentRow() }
		ui.Watch(ch.comment.Get, func(c, _ *comment) {
			d.Annotations = nil
			if c != nil && c.path == f.Path {
				d.Annotations = []editor.DiffAnnotation{{Side: c.side, Line: c.line, Height: commentHeight, Key: c}}
			}
			d.Refresh()
		})
		fl.states[f.Path] = d
		if j := ch.line; j != nil && j.Path == f.Path {
			ch.c.Post(ch.reveal)
		}
		ui.OnCleanup(func() {
			if fl.states[f.Path] == d {
				delete(fl.states, f.Path)
			}
		})
		editor.DiffView(d).Style(s.Width(s.Fill)).DragAxis(s.Horizontal)
	})
}

// commentRow is the note being written for a line; Enter hands it to the
// session's annotations, Escape drops it.
func (ch *changes) commentRow() {
	c := ch.comment.Peek()
	submit := func() {
		note := strings.TrimSpace(c.note.Peek())
		if note == "" {
			return
		}
		ch.h.Annotate(ch.p, c.id, c.text, note, &c.loc)
		ch.comment.Set(nil)
	}
	ui.Row().Style(commentBox).Children(func() {
		ui.Text(fmt.Sprintf("L%d", c.loc.StartLine)).Style(theme.Mono, s.FontSize(11), muted, noShrink)
		ui.TextInput(c.note).Placeholder("输入代码审阅意见，回车加入会话批注栏…").OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEnter:
				submit()
			case ui.KeyEscape:
				ch.comment.Set(nil)
			default:
				return false
			}
			return true
		}).Label("审阅意见").AutoFocus().Style(smallField, s.Grow(1), s.MinWidth(0))
		ui.Button("加入批注").Style(primaryXS).Disabled(func() bool { return strings.TrimSpace(c.note.Get()) == "" }).OnClick(submit)
		ui.Button("取消").Style(ghostXS).OnClick(func() { ch.comment.Set(nil) })
	})
}

// jumps takes what another view asks the pane to show: a file of the
// diff, and a line of it (a diff annotation in the composer, the dock's
// files).
func (ch *changes) jumps() {
	missing := func(path string) {
		toast.Show(ch.c, toast.Toast{Title: "当前差异范围里没有这个文件", Description: path, Duration: jumpNote})
	}
	type ask struct {
		jump  layout.DiffJump
		asked bool
		ready int
	}
	ui.Watch(func() ask {
		j, ok := ch.ps.DiffJump(ch.wsKey)
		ready := len(ch.ordered.Get())
		if !ch.single.Get() {
			ready = 0
			if r := ch.shown.Get(); r != nil {
				ready = len(r.files) + 1
			}
		}
		return ask{j, ok, ready}
	}, func(a, _ ask) {
		if !a.asked || a.ready == 0 {
			return
		}
		ch.ps.ConsumeDiffJump(ch.wsKey)
		var entries []TreeEntry
		if ch.single.Peek() {
			for _, id := range ch.ordered.Peek() {
				entries = append(entries, TreeEntry{ID: id, Path: ch.locate(id).shown})
			}
		} else {
			for _, f := range ch.shown.Peek().files {
				entries = append(entries, TreeEntry{ID: f.Path, Path: ch.locate(f.Path).shown})
			}
		}
		target := JumpTarget(entries, a.jump.Path)
		switch {
		case target == "":
			missing(a.jump.Path)
		case ch.single.Peek():
			ch.pending = &layout.DiffJump{Path: target, Line: a.jump.Line}
			ch.picked.Set(target)
		default:
			ch.c.Post(func() { ch.jumpTo(target, a.jump.Line) })
		}
	})
	// A jump in single-file mode goes to its line once its file is in.
	ui.Watch(ch.shown.Get, func(r, _ *result) {
		if p := ch.pending; p != nil && r != nil && slices.ContainsFunc(r.files, func(f *git.DiffFile) bool { return f.Path == p.Path }) {
			ch.pending = nil
			ch.c.Post(func() { ch.jumpTo(p.Path, p.Line) })
		}
	})
}

// jumpTo scrolls to a file, unfolded, and to a line of it once its diff
// is drawn.
func (ch *changes) jumpTo(path string, line int) {
	if ch.collapsed(path) {
		ch.toggle(path)
	}
	ui.Flush()
	fl := ch.files
	if fl == nil {
		return
	}
	if i := slices.IndexFunc(fl.rows.Peek(), func(r row) bool { return r.kind == headRow && r.f.Path == path }); i != -1 {
		fl.list.ScrollTo(i, s.Start)
	}
	if line > 0 {
		ch.line = &layout.DiffJump{Path: path, Line: line}
		if fl.states[path] != nil {
			ch.c.Post(ch.reveal)
		}
	}
}

// flashAt is a line of a file's diff, by where it is in the file's section.
type flashAt struct {
	path        string
	top, height float32
}

// flashFor is how long a line flashes: the web's two fades of 500 ms.
const flashFor = time.Second

// flashing is the line's two pulses, which the web makes of the row's
// opacity (.35 to 1, twice in 500 ms each).
func flashing() s.Attr {
	return ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: flashFor / 4, Value: 1}, {At: flashFor / 2, Value: 0}, {At: flashFor * 3 / 4, Value: 1}, {At: flashFor, Value: 0}}, ui.KeyframeOptions{}))
}

// flashBox lies over the line, where the viewer, one control for the whole
// file, has no row of it to dim.
var flashBox = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Background(theme.Info.Alpha(0.3)))

// flashLine makes a line flash, for as long as flashFor.
func (ch *changes) flashLine(at flashAt) {
	ch.flashStop()
	ch.flash.Set(at)
	ch.flashStop = ch.c.After(flashFor+100*time.Millisecond, func() { ch.flash.Set(flashAt{}) })
}

// flashed is the flash over a file's section, while it is on one of its lines.
func (ch *changes) flashed(path string) {
	ui.DynamicOn(func() flashAt {
		if f := ch.flash.Get(); f.path == path {
			return f
		}
		return flashAt{}
	}, func(f flashAt) {
		if f.path != "" {
			ui.Box().Style(flashBox, s.Top(f.top), s.Height(f.height), flashing()).PassThrough(true).Label("跳转到的行")
		}
	})
}

// reveal scrolls to the line a jump asked for, in its file's diff.
func (ch *changes) reveal() {
	fl, j := ch.files, ch.line
	if fl == nil || j == nil {
		return
	}
	ch.line = nil
	rows := fl.rows.Peek()
	i := slices.IndexFunc(rows, func(r row) bool { return r.kind == bodyRow && r.f.Path == j.Path })
	at := 0
	for _, h := range rows[i].f.Hunks {
		for _, l := range h.Lines {
			if l.Kind == git.KindDel {
				continue
			}
			if l.New == j.Line {
				top, height := float32(fl.states[j.Path].LineTop(editor.DiffNew, at)), float32(ch.set.CodeFontSize.Peek())*1.5
				fl.list.Reveal(i, top, height)
				ch.flashLine(flashAt{j.Path, top, height})
				return
			}
			at++
		}
	}
}
