package editor

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// Going to a definition (F12, a click with mod held, the context menu): the
// file's server finds where the word at the caret is defined; one place is
// gone to, several are listed to choose from, each with its file, line and
// that line's text. A place outside the workspace, as the standard library
// or the module cache, opens read only when the node lets it be read, and
// is said not to be otherwise.

// Place is where to go: a path of the workspace's, or an absolute one
// outside it, and a line and a column from 1, the column in UTF-16 units.
type Place struct {
	Path         string
	Line, Column int
}

// Navigation is what a window does for its editors: going to a place of a
// workspace's files, recorded in its history. (The next and the previous
// problem are keys of the window's: keys.ProblemNext.)
type Navigation struct {
	GoTo func(wsKey string, at Place)
}

var (
	navigationsMu sync.Mutex
	navigations   = map[*ui.Context]*Navigation{}
)

// ServeNavigation says the window being made goes to places for its editors,
// for as long as the view lasts.
func ServeNavigation(n Navigation) {
	c := ui.Current()
	navigationsMu.Lock()
	defer navigationsMu.Unlock()
	if _, ok := navigations[c]; !ok {
		screen.OnClose(c, func() {
			navigationsMu.Lock()
			defer navigationsMu.Unlock()
			delete(navigations, c)
		})
	}
	navigations[c] = &n
	ui.OnCleanup(func() {
		navigationsMu.Lock()
		defer navigationsMu.Unlock()
		if navigations[c] == &n {
			delete(navigations, c)
		}
	})
}

// navigationOf is the window's navigation, nil while none is served.
func navigationOf(c *ui.Context) *Navigation {
	navigationsMu.Lock()
	defer navigationsMu.Unlock()
	return navigations[c]
}

var (
	// The list of places: a popover a reading column wide.
	pickBox  = s.Of(s.Width(520), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider), s.Background(theme.Popover), theme.ShadowPanel, theme.TextXS)
	pickHead = s.Of(s.Padding(4, 8, 6), s.TextColor(s.Palette.TextMuted))
	// A place: its file and line, its folder, then the line's text in the
	// code's font.
	pickRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(26), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer))
	pickOn   = s.Of(s.Background(s.Palette.SurfaceHover))
	pickFile = s.Of(s.NoShrink(true), s.SingleLine(true), s.FontWeight(s.Medium))
	pickDir  = s.Of(s.NoShrink(true), s.SingleLine(true), s.MaxWidth(160), s.TextColor(s.Palette.TextMuted))
	pickCode = s.Of(theme.Mono, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
	// The filter, a file's row heading its places, and a place's line
	// number before its text.
	pickSearch  = s.Of(s.Height(26), s.Margin(0, 4, 4), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Transparent))
	pickFileRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(pickHeight), s.Padding(0, 8))
	pickCount   = s.Of(s.NoShrink(true), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
	pickLine    = s.Of(s.NoShrink(true), s.Width(36), s.Padding(0, 0, 0, 12), s.TextColor(s.Palette.TextMuted), theme.Mono, s.FontSize(11))
)

const (
	// pickHeight is a row's height in the list of places, and pickShown
	// how many rows show before it scrolls: a screen's third.
	pickHeight = 26
	pickShown  = 14
)

// ColumnOf is the column, from 1 in UTF-16 units, of a column of bytes of
// a line, from 1, of a text.
func ColumnOf(text string, line, char int) int {
	l := strings.TrimRight(strings.Split(text, "\n")[line-1], "\r")
	return column16(l, min(char, len(l)))
}

// target is a place a definition is at, with the text of its line, and why
// its file cannot be read, nil when it can.
type target struct {
	at   Place
	text string
	err  error
}

// absolute says a path the node gives lies outside the workspace.
func absolute(p string) bool { return strings.HasPrefix(p, "/") || len(p) > 2 && p[1] == ':' }

// definitions goes to where the word at off is defined.
func (ls *session) definitions(off int) {
	version := ls.e.Buffer.Version()
	var res *nodev1.DefinitionResponse
	ls.stopDefinition()
	ls.stopDefinition = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		res, err = ls.sp.Client().Definition(ctx, &nodev1.DefinitionRequest{Doc: doc, Version: node, Position: positionAt(snap, off)})
		return err
	}, func(err error) {
		switch {
		case err != nil:
			ls.failed(err, true)
		case len(res.GetLocations()) == 0:
			toast.Show(ls.v.c, toast.Toast{Title: "没有找到定义"})
		default:
			ls.targets(res.GetLocations(), func(ts []target) {
				if len(ts) == 1 {
					ls.goTo(ts[0])
					return
				}
				ls.pick(off, strconv.Itoa(len(ts))+" 处定义", ts)
			})
		}
	})
}

// targets reads the lines of the places, those of the file from its buffer,
// those of others from the node.
func (ls *session) targets(locs []*nodev1.Location, done func([]target)) {
	texts := map[string]string{}
	failures := map[string]error{}
	var others []string
	for _, l := range locs {
		if p := l.GetPath(); p != ls.e.Path && !slices.Contains(others, p) {
			others = append(others, p)
		}
	}
	files := ls.v.act.Node(ls.e.Node).Files
	ls.v.scope.Do(func(ctx context.Context) error {
		for _, p := range others {
			var text string
			var err error
			if absolute(p) {
				var res *nodev1.ReadExternalFileResponse
				res, err = files.ReadExternalFile(ctx, &nodev1.ReadExternalFileRequest{Path: p})
				text = res.GetText()
			} else {
				var res *nodev1.ReadFileResponse
				res, err = files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: ls.e.Workspace, Path: p})
				text = res.GetText()
			}
			texts[p], failures[p] = text, err
		}
		return nil
	}, func(error) {
		texts[ls.e.Path] = textOf(ls.e.Buffer)
		ts := make([]target, len(locs))
		for i, l := range locs {
			start := l.GetRange().GetStart()
			line := ""
			if lines := strings.Split(texts[l.GetPath()], "\n"); int(start.GetLine()) < len(lines) {
				line = strings.TrimRight(lines[start.GetLine()], "\r")
			}
			col := min(int(start.GetCharacter()), len(line))
			ts[i] = target{at: Place{Path: l.GetPath(), Line: int(start.GetLine()) + 1, Column: column16(line, col)}, text: strings.TrimSpace(line), err: failures[l.GetPath()]}
		}
		done(ts)
	})
}

// goTo goes to a place, or says why its file cannot be read.
func (ls *session) goTo(t target) {
	switch {
	case t.err != nil && absolute(t.at.Path):
		// The node's message names the file.
		toast.Show(ls.v.c, toast.Toast{Title: "定义在工作区之外，这台机器不允许读取", Description: toast.Message(t.err), Tone: toast.Error})
	case t.err != nil:
		toastError(ls.v.c, "无法打开定义所在的文件", t.err)
	default:
		navigationOf(ls.v.c).GoTo(ls.e.WsKey, t.at)
	}
}

// pickEntry is a row of the list of places: a file's, which heads its places,
// or a place's, its index among the places.
type pickEntry struct {
	path  string
	count int
	place int
}

// pickEntries are the rows of the places whose file or line has query in it,
// those of a file under its own row, in the order of the places.
func pickEntries(ts []target, query string) []pickEntry {
	q := strings.ToLower(query)
	var out []pickEntry
	head := -1
	for i, t := range ts {
		if q != "" && !strings.Contains(strings.ToLower(t.at.Path+" "+t.text), q) {
			continue
		}
		if head < 0 || out[head].path != t.at.Path {
			out = append(out, pickEntry{path: t.at.Path, place: -1})
			head = len(out) - 1
		}
		out[head].count++
		out = append(out, pickEntry{path: t.at.Path, place: i})
	}
	return out
}

// pick lists the places under the word, under a head that says what they
// are, by file, to filter by typing and choose one with the arrows and Enter
// or a click.
func (ls *session) pick(off int, head string, ts []target) {
	ls.st.ShowPopup(off, func(panel ui.Element) {
		query := ui.NewSignal("")
		rows := ui.NewMemoFunc(func() []pickEntry { return pickEntries(ts, query.Get()) }, slices.Equal)
		active := ui.NewSignal(0)
		choose := func(i int) {
			ls.st.ClosePopup()
			ls.goTo(ts[i])
		}
		var list *ui.ListElement[pickEntry, int]
		// step moves to the next place shown, or the previous one, round.
		step := func(by int) {
			rs := rows.Peek()
			at := slices.IndexFunc(rs, func(r pickEntry) bool { return r.place == active.Peek() })
			for range len(rs) {
				at = (at + by + len(rs)) % len(rs)
				if rs[at].place >= 0 {
					active.Set(rs[at].place)
					list.ScrollTo(at, s.Center)
					return
				}
			}
		}
		// The first place shown is chosen as the filter leaves the one chosen out.
		ui.WatchFunc(rows.Get, func(rs, _ []pickEntry) {
			if i := slices.IndexFunc(rs, func(r pickEntry) bool { return r.place >= 0 }); i >= 0 && !slices.ContainsFunc(rs, func(r pickEntry) bool { return r.place == active.Peek() }) {
				active.Set(rs[i].place)
			}
		}, slices.Equal)
		panel.Label("位置").FocusRing(false).Style(pickBox)
		ui.Text(head).Style(pickHead)
		ui.TextInput(query).Placeholder("筛选").OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Mods != 0:
				return false
			case k.Key == ui.KeyDown:
				step(1)
			case k.Key == ui.KeyUp:
				step(-1)
			case k.Key == ui.KeyEnter:
				if slices.ContainsFunc(rows.Peek(), func(r pickEntry) bool { return r.place == active.Peek() }) {
					choose(active.Peek())
				}
			case k.Key == ui.KeyEscape:
				ls.st.ClosePopup()
			default:
				return false
			}
			return true
		}).Label("筛选位置").AutoFocus().Style(pickSearch)
		list = ui.List(rows, func(r pickEntry) int {
			if r.place < 0 {
				return -1 - slices.IndexFunc(ts, func(t target) bool { return t.at.Path == r.path })
			}
			return r.place
		}, func(r pickEntry, _ ui.ListRow) {
			if r.place < 0 {
				ui.Row().Style(pickFileRow).Children(func() {
					ui.Text(path.Base(r.path)).Style(pickFile)
					// The workspace's own folder goes without saying.
					ui.Text(map[bool]string{true: path.Dir(r.path)}[path.Dir(r.path) != "."]).Style(pickDir)
					ui.Text(strconv.Itoa(r.count)).Style(pickCount)
				})
				return
			}
			t := ts[r.place]
			ui.Row().Role(ui.RoleListItem).Label(t.at.Path+":"+strconv.Itoa(t.at.Line)).Style(pickRow, s.When(func() bool { return active.Get() == r.place }, pickOn)).
				OnPointerMove(func(float32, float32) { active.Set(r.place) }).OnClick(func() { choose(r.place) }).Children(func() {
				ui.Text(strconv.Itoa(t.at.Line)).Style(pickLine)
				ui.Text(t.text).Style(pickCode)
			})
		}).EstimatedRowHeight(pickHeight).Style(s.Height(func() s.Length { return s.Px(float32(min(len(rows.Get()), pickShown)) * pickHeight) }))
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有符合的位置").Style(pickHead) })
	})
}

// lookup is a question whose answer is places, as where a symbol is used:
// what they are, what to say of none, and the call.
type lookup struct {
	what, none string
	call       func(ctx context.Context, c nodev1connect.LanguageServiceClient, doc *nodev1.DocumentRef, node int64, at *nodev1.Position) ([]*nodev1.Location, bool, error)
}

var (
	references = lookup{"引用", "没有找到引用", func(ctx context.Context, c nodev1connect.LanguageServiceClient, doc *nodev1.DocumentRef, node int64, at *nodev1.Position) ([]*nodev1.Location, bool, error) {
		res, err := c.References(ctx, &nodev1.ReferencesRequest{Doc: doc, Version: node, Position: at, IncludeDeclaration: true})
		return res.GetLocations(), res.GetMore(), err
	}}
	implementations = lookup{"实现", "没有找到实现", func(ctx context.Context, c nodev1connect.LanguageServiceClient, doc *nodev1.DocumentRef, node int64, at *nodev1.Position) ([]*nodev1.Location, bool, error) {
		res, err := c.Implementation(ctx, &nodev1.ImplementationRequest{Doc: doc, Version: node, Position: at})
		return res.GetLocations(), res.GetMore(), err
	}}
	typeDefinitions = lookup{"类型定义", "没有找到类型定义", func(ctx context.Context, c nodev1connect.LanguageServiceClient, doc *nodev1.DocumentRef, node int64, at *nodev1.Position) ([]*nodev1.Location, bool, error) {
		res, err := c.TypeDefinition(ctx, &nodev1.TypeDefinitionRequest{Doc: doc, Version: node, Position: at})
		return res.GetLocations(), res.GetMore(), err
	}}
)

// locate asks the places of a lookup of the word at the caret: one is gone
// to, several are listed to choose from, as definitions are.
func (ls *session) locate(l lookup) {
	off, version := ls.st.Cursor(), ls.e.Buffer.Version()
	var locs []*nodev1.Location
	var more bool
	ls.stopDefinition()
	ls.stopDefinition = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		locs, more, err = l.call(ctx, ls.sp.Client(), doc, node, positionAt(snap, off))
		return err
	}, func(err error) {
		ts := make([]target, len(locs))
		for i, loc := range locs {
			start := loc.GetRange().GetStart()
			col := min(int(start.GetCharacter()), len(loc.GetLine()))
			ts[i] = target{at: Place{Path: loc.GetPath(), Line: int(start.GetLine()) + 1, Column: column16(loc.GetLine(), col)}, text: strings.TrimSpace(loc.GetLine())}
		}
		head := strconv.Itoa(len(ts)) + " 处" + l.what
		if more {
			head = "超过 " + strconv.Itoa(len(ts)) + " 处" + l.what + "，只列出前 " + strconv.Itoa(len(ts)) + " 处"
		}
		switch {
		case err != nil:
			ls.failed(err, true)
		case len(ts) == 0:
			toast.Show(ls.v.c, toast.Toast{Title: l.none})
		case len(ts) == 1:
			ls.goTo(ts[0])
		default:
			ls.pick(off, head, ts)
		}
	})
}
