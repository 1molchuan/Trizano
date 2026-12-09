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
// workspace's files, recorded in its history, and to the next or the
// previous problem of the workspace.
type Navigation struct {
	GoTo    func(wsKey string, at Place)
	Problem func(next bool)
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
				ls.pick(off, ts)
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

// pick lists the places under the word, to choose one with the arrows and
// Enter or a click.
func (ls *session) pick(off int, ts []target) {
	active := ui.NewSignal(0)
	choose := func(i int) {
		ls.st.ClosePopup()
		ls.goTo(ts[i])
	}
	ls.st.ShowPopup(off, func(panel ui.Element) {
		panel.Label("定义位置").FocusRing(false).Style(pickBox).OnKey(func(k ui.KeyEvent) bool {
			n := len(ts)
			switch {
			case k.Mods != 0:
				return false
			case k.Key == ui.KeyDown:
				active.Set((active.Peek() + 1) % n)
			case k.Key == ui.KeyUp:
				active.Set((active.Peek() + n - 1) % n)
			case k.Key == ui.KeyEnter:
				choose(active.Peek())
			default:
				return false
			}
			return true
		})
		ui.Text(strconv.Itoa(len(ts)) + " 处定义").Style(pickHead)
		for i, t := range ts {
			ui.Row().Role(ui.RoleListItem).Label(t.at.Path+":"+strconv.Itoa(t.at.Line)).Style(pickRow, s.When(func() bool { return active.Get() == i }, pickOn)).
				OnPointerMove(func(float32, float32) { active.Set(i) }).OnClick(func() { choose(i) }).Children(func() {
				ui.Text(path.Base(t.at.Path) + ":" + strconv.Itoa(t.at.Line)).Style(pickFile)
				ui.Text(path.Dir(t.at.Path)).Style(pickDir)
				ui.Text(t.text).Style(pickCode)
			})
		}
	})
}
