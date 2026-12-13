//go:build !js

package terminal

// The terminals as a user sees them, on the sample data, with MyGo's
// terminal (libghostty-vt) on the screen and the fixture's shells at the
// node's end:
//
//  1. The terminal pane on a workspace with a docked terminal shows it as
//     "终端 1", attached at the size its screen fits (TestPaneAttachesTheDockedTerminal).
//  2. Opened on a workspace without terminals, the pane starts one, and
//     shows no "这个工作区还没有终端。" meanwhile (TestPaneStartsOneOnAnEmptyWorkspace).
//  3. "新终端" makes a docked terminal in the shell chosen last, shown and
//     taking the keyboard; the shell menu lists the node's shells, the
//     default marked, and makes one in the shell chosen, which new ones take
//     from then on (TestNewTerminalAndShellMenu).
//  4. What is typed in the screen reaches the shell, and its echo shows
//     (TestTypingReachesTheShell).
//  5. A click on a tab shows that terminal, attached afresh, and the panes
//     keep the choice (TestTabsSwitchTerminals).
//  6. Closing a running terminal's tab asks first, "关闭" kills it; with the
//     setting off it closes at once, and the last gone leaves "新建终端"
//     (TestClosingAsksFirst).
//  7. "重命名终端" turns the tab into its name, which Enter keeps and Escape
//     drops (TestRenameInTheTab).
//  8. "重启终端" ends the terminal and makes another in its place, under its
//     name (TestRestartKeepsPlaceAndName).
//  9. "关闭其他终端" leaves the one shown (TestCloseOthers).
// 10. The find keys in the screen open the find bar, which counts the
//     matches as typed, Enter moving on; Escape closes it and gives the
//     screen back the keyboard (TestFindBar).
// 11. The menu's sizes set the terminals' font size, the screen refitting
//     its columns at once (TestFontSizeMenu).
// 12. The terminal's and the code's font families refit the screen at once;
//     its cursor's shape, blinking and scrollback attach it again
//     (TestFontAndCursorSettings).
// 13. Icons of Nerd Fonts (U+F015) and Powerline's arrows (U+E0B0) draw as
//     glyphs (TestNerdSymbolsDraw).
// 14. The screen's colors follow the window going dark (TestColorsFollowTheWindow).
// 15. A dropped connection shows "连接已断开，正在重新连接…" until it is back
//     (TestReconnectingNotice).
// 16. Closed for good, the screen says why, and "重新连接" attaches again
//     (TestClosedNoticeAttachesAgain).
// 17. A shell that exits says so on the screen with its code, and its tab
//     strikes through once the node says it exited (TestExitShows).
// 18. A command asked to run goes into the shell shown with Enter, or, with
//     no shell running, into a terminal made for it (TestRunCommand).
// 19. A command asked to be inserted is pasted bracketed; with bracketed
//     paste off, one line goes without Enter and several are refused
//     (TestInsertCommand).
// 20. In the screen, the window's keys of every place work (Ctrl+` closes the
//     pane, Ctrl+Shift+` makes a terminal); those kept from terminals do not
//     (TestShortcutsInTheScreen).
// 21. Ctrl+click on a relative path the output shows opens it in the files
//     pane at its line; on an absolute one, asks the window
//     (TestPathLinksOpen).
// 22. On a phone the keys' bar types: Ctrl for one letter, the arrows, Enter
//     sending with a newline unless turned off (TestPhoneKeys).
// 23. A terminal's page shows its name and place; a double click renames it;
//     "关闭终端" asks, kills it and goes home; a terminal gone says so
//     (TestTerminalPage).
// 24. A change of a terminal the pane does not show remakes nothing
//     (TestOtherTerminalsRemakeNothing).
// 25. Switched to another tab of its column and back, the terminal stays
//     attached (TestRetainedPaneStaysAttached).

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	"github.com/1molchuan/trizano/native/term"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "terminal-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	scope1 = "mac-mini/sessions/s1"
	ws1    = "mac-mini/workspaces/trizano"
	t2     = "terminals/t2"
)

var s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}

// rig is a window over the sample data showing what body makes, with the
// window's keys, layers and toasts.
type rig struct {
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	act state.Actions
	sh  *fixture.Shells
	n   *nav.Nav
	ps  *layout.Panes
	set *settings.Settings
	// opened are the files the window was asked to open, popped the
	// terminals it was asked to show in a window of their own.
	opened, popped []string
	// sc is the screen screenRig shows, pane the pane paneRig does.
	sc   *Screen
	pane *paneState
}

func (r *rig) hooks() Hooks {
	return Hooks{
		Trigger: func() {},
		OpenFile: func(_ panes.Props, path string, line int) {
			r.opened = append(r.opened, fmt.Sprintf("%s:%d", path, line))
		},
		PopOut: func(node, id string) { r.popped = append(r.popped, node+"/"+id) },
	}
}

func newRig(t *testing.T, w, h float32, body func(r *rig)) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		st.Local.Remove(layout.SplitStorageKey)
		st.Local.Remove(layout.PanesStorageKey)
		r.set = settings.Use()
		r.set.TerminalFontSize.Set(13)
		r.set.TerminalFontFamily.Set("")
		r.set.CodeFontFamily.Set("")
		r.set.TerminalCursorStyle.Set(settings.CursorBlock)
		r.set.TerminalCursorBlink.Set(true)
		r.set.TerminalScrollback.Set(5000)
		r.set.ConfirmTerminalClose.Set(true)
		r.set.TerminalFollowTitle.Set(false)
		r.m, r.n = state.New(), nav.Use()
		r.act = fixture.NewInstant(r.m)
		r.ps = panes.Use()
		r.n.View(func() { body(r) })
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	r.sh = fixture.ShellsOf(r.act)
	t.Cleanup(func() {
		// What this package reads once or watches statically: the panes'
		// own are theirs.
		var odd []string
		for _, at := range append(r.tt.Untracked(), r.tt.StaticEffects()...) {
			if strings.Contains(at, "/app/terminal/") {
				odd = append(odd, at)
			}
		}
		if len(odd) > 0 {
			t.Errorf("read once or watched statically: %v", odd)
		}
		r.tt.Close()
	})
	return r
}

// paneRig shows the session s1 and its terminal pane.
func paneRig(t *testing.T, w, h float32) *rig {
	r := newRig(t, w, h, func(r *rig) {
		stage.Keep(r.m, r.act)
		hooks := r.hooks()
		panes.Register(layout.Terminal, func(p panes.Props) {
			r.pane = newPane(p, hooks)
			r.pane.view()
		})
		stage.View(r.m, r.act, stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{Away: func() bool { return false }, Open: func() bool { return true }, Fold: func(bool) {}, Trigger: func() {}, Drawer: func(bool) {}},
				Pill:    func(*state.Session) {}, OpenURL: func(panes.Props, string) {},
			},
			Header: func(key state.SessionKey, _ *stage.Pane, trailing func()) {
				ui.Row().Style(s.Height(theme.TopBar)).Children(func() { ui.Spacer(); trailing() })
			},
			Timeline:   func(state.SessionKey) { ui.Box().Style(s.Grow(1)) },
			Composer:   func(state.SessionKey) {},
			NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
		})
	})
	r.n.Go(nav.SessionOf(s1))
	r.tt.Frame()
	r.ps.Open(scope1, layout.Terminal)
	r.tt.Frame()
	return r
}

// screenRig shows terminal name's screen alone.
func screenRig(t *testing.T, name string) *rig {
	var api *ui.Signal[*Screen]
	r := newRig(t, 700, 400, func(r *rig) {
		api = ui.NewSignal[*Screen](nil).OwnedWrite()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			screenView(r.act, screenProps{
				node: "mac-mini", name: name, autoFocus: ui.NewSignal(true), focused: func() {},
				status: func(term.Status) {}, ready: func() {}, api: api,
			})
		})
	})
	r.sc = api.Peek()
	return r
}

// until runs frames until ok, failing after a while: the screen's
// terminal and its connection run on goroutines of their own.
func (r *rig) until(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			r.t.Fatalf("%s; texts %q", what, r.tt.Texts())
		}
		r.tt.Frame()
	}
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

// text is what the screen shows, its scrollback too: the pane's shown, or
// the screen alone.
func (r *rig) text() string {
	sc := r.sc
	if r.pane != nil {
		sc = r.pane.api.Peek()
	}
	if sc == nil {
		return ""
	}
	return sc.emu.(ghostty).t.Text()
}

// attached waits for a screen attached to the terminal, n times in all.
func (r *rig) attached(name string, n int) {
	r.t.Helper()
	r.until(fmt.Sprintf("%s attached %d times, not %d", name, r.sh.Attaches(name), n), func() bool { return r.sh.Attaches(name) == n })
}

func (r *rig) node(id string) *state.Node {
	nodes := r.m.Nodes.Peek()
	return nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == id })]
}

// terminalsOf are the node's terminals of a workspace, docked.
func (r *rig) docked(ws string) []*nodev1.Terminal {
	var out []*nodev1.Terminal
	for _, t := range r.node("mac-mini").Terminals.Peek() {
		if v := t.Info.Peek(); v.GetDocked() && v.GetWorkspace() == ws {
			out = append(out, v)
		}
	}
	return out
}

// set changes a terminal as the node's event would.
func (r *rig) change(name string, change func(*nodev1.Terminal)) {
	for _, t := range r.node("mac-mini").Terminals.Peek() {
		if t.Name == name {
			v := proto.Clone(t.Info.Peek()).(*nodev1.Terminal)
			change(v)
			t.Info.Set(v)
		}
	}
	r.tt.Frame()
}

func TestPaneAttachesTheDockedTerminal(t *testing.T) {
	r := paneRig(t, 1400, 800)
	if !r.tt.HasExactText("终端 1") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.attached(t2, 1)
	box, _ := r.tt.Find(t2)
	size := r.sh.Size(t2)
	// The screen fits its columns and rows to its box, less px-3 pt-3 pb-1.
	if size.Cols < uint32(box.W-24)/10 || size.Cols > uint32(box.W-24)/6 || size.Rows < uint32(box.H-16)/24 || size.Rows > uint32(box.H-16)/12 {
		t.Errorf("attached at %dx%d in %v", size.Cols, size.Rows, box)
	}
}

func TestPaneStartsOneOnAnEmptyWorkspace(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.n.Go(nav.SessionOf(state.SessionKey{Node: "mac-mini", Session: "s3"}))
	r.tt.Frame()
	r.ps.Open("mac-mini/sessions/s3", layout.Terminal)
	r.tt.Frame()
	made := r.docked("workspaces/notes")
	if len(made) != 1 || made[0].GetShell() != "zsh" || r.tt.HasText("这个工作区还没有终端。") || !r.tt.HasExactText("终端 1") {
		t.Fatalf("made %v; texts %q", made, r.tt.Texts())
	}
	r.attached(made[0].GetName(), 1)
}

func TestNewTerminalAndShellMenu(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	made := r.docked("workspaces/trizano")
	if len(made) != 2 || r.ps.Terminal(ws1) != made[1].GetName() || !r.tt.HasExactText("终端 2") {
		t.Fatalf("made %v, shown %q", made, r.ps.Terminal(ws1))
	}
	r.attached(made[1].GetName(), 1)
	r.until("the new screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })

	r.click("选择终端 Shell")
	if !r.tt.HasExactText("默认") || !r.tt.HasExactText("bash") {
		t.Fatalf("menu %q", r.tt.Texts())
	}
	r.click("bash")
	made = r.docked("workspaces/trizano")
	if len(made) != 3 || made[2].GetShell() != "bash" || r.ps.TerminalShell("mac-mini") != "bash" {
		t.Fatalf("made %v", made)
	}
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	if made = r.docked("workspaces/trizano"); made[3].GetShell() != "bash" {
		t.Fatalf("the next in %q", made[3].GetShell())
	}
}

func TestTypingReachesTheShell(t *testing.T) {
	r := screenRig(t, t2)
	r.attached(t2, 1)
	r.until("the prompt shows", func() bool { return r.sc != nil && strings.Contains(r.text(), "$") })
	r.tt.Type("ls -la")
	r.tt.Key(0, ui.KeyEnter)
	r.until("typed", func() bool { return r.sh.Typed(t2) == "ls -la\r" })
	r.until("the echo shows", func() bool { return strings.Contains(r.text(), "$ ls -la\n$") })
}

func TestTabsSwitchTerminals(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	r.click("终端 1")
	if r.ps.Terminal(ws1) != t2 {
		t.Fatalf("shown %q", r.ps.Terminal(ws1))
	}
	r.attached(t2, 2)
}

func TestClosingAsksFirst(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.click("关闭 终端 1")
	if !r.tt.HasExactText("关闭终端「终端 1」？") || !r.tt.HasText("其中运行的进程会被结束。") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.click("关闭")
	if len(r.docked("workspaces/trizano")) != 0 || !r.tt.HasText("这个工作区还没有终端。") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.click("新建终端")
	r.set.ConfirmTerminalClose.Set(false)
	r.tt.Frame()
	r.click("关闭 终端 1")
	if len(r.docked("workspaces/trizano")) != 0 {
		t.Fatal("closed after asking with the setting off")
	}
}

func TestRenameInTheTab(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.click("更多终端操作")
	r.click("重命名终端")
	r.until("the name takes the keyboard", func() bool { return r.tt.Focused("终端名称") })
	r.tt.Key(ui.Ctrl, ui.KeyA)
	r.tt.Type("构建")
	r.tt.Key(0, ui.KeyEnter)
	if got := r.docked("workspaces/trizano")[0].GetTitle(); got != "构建" || !r.tt.HasExactText("构建") {
		t.Fatalf("title %q; texts %q", got, r.tt.Texts())
	}
	r.click("更多终端操作")
	r.click("重命名终端")
	r.tt.Type("不要")
	r.tt.Key(0, ui.KeyEscape)
	if got := r.docked("workspaces/trizano")[0].GetTitle(); got != "构建" || r.tt.HasText("不要") {
		t.Fatalf("title %q after Escape", got)
	}
}

func TestRestartKeepsPlaceAndName(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	r.change(t2, func(v *nodev1.Terminal) { v.Title = "构建" })
	r.click("构建")
	r.click("更多终端操作")
	r.click("重启终端")
	made := r.docked("workspaces/trizano")
	if len(made) != 2 || slices.ContainsFunc(made, func(v *nodev1.Terminal) bool { return v.GetName() == t2 }) {
		t.Fatalf("terminals %v", made)
	}
	tabs := r.tt.AccessAll()
	var order []string
	for _, a := range tabs {
		if a.Role == ui.RoleTab && a.Name != "终端" {
			order = append(order, a.Name)
		}
	}
	if !slices.Equal(order, []string{"构建", "终端 2"}) {
		t.Fatalf("tabs %q", order)
	}
}

func TestCloseOthers(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.set.ConfirmTerminalClose.Set(false)
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	r.click("新终端 · " + keys.Label("ctrl+shift+`"))
	shown := r.ps.Terminal(ws1)
	r.click("更多终端操作")
	r.click("关闭其他终端")
	if made := r.docked("workspaces/trizano"); len(made) != 1 || made[0].GetName() != shown {
		t.Fatalf("left %v, shown %q", made, shown)
	}
}

func TestFindBar(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.sh.Print(t2, "hello\r\nworld hello\r\n")
	r.until("printed", func() bool { return strings.Contains(r.text(), "world hello") })
	r.until("the screen takes the keyboard", func() bool { return r.tt.Focus("Terminal") == nil && r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyF)
	r.until("the find bar takes the keyboard", func() bool { return r.tt.Focused("在终端中查找") })
	r.tt.Type("hello")
	r.until("two matches", func() bool { return r.tt.HasExactText("2/2") })
	r.tt.Key(0, ui.KeyEnter)
	r.until("the next", func() bool { return r.tt.HasExactText("1/2") })
	r.tt.Key(0, ui.KeyEscape)
	r.tt.Frame()
	if r.tt.HasText("在终端中查找") || !r.tt.Focused("Terminal") {
		t.Fatalf("after Escape: texts %q", r.tt.Texts())
	}
}

func TestFontSizeMenu(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	cols := r.sh.Size(t2).GetCols()
	r.click("更多终端操作")
	r.click("字号")
	r.click("16")
	if r.set.TerminalFontSize.Peek() != 16 {
		t.Fatalf("size %d", r.set.TerminalFontSize.Peek())
	}
	r.until("fewer columns", func() bool { return r.sh.Size(t2).GetCols() < cols })
}

func TestFontAndCursorSettings(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	cols := r.sh.Size(t2).GetCols()
	r.set.CodeFontFamily.Set("DejaVu Serif")
	r.until("the code font refits", func() bool { return r.sh.Size(t2).GetCols() != cols })
	r.set.TerminalFontFamily.Set("Maple Mono")
	r.until("the terminal font comes first", func() bool { return r.sh.Size(t2).GetCols() == cols })
	r.set.TerminalCursorStyle.Set(settings.CursorBar)
	r.attached(t2, 2)
	r.set.TerminalCursorBlink.Set(false)
	r.attached(t2, 3)
	r.set.TerminalScrollback.Set(10000)
	r.attached(t2, 4)
}

// ink counts the pixels of a box that are not bg.
func ink(img *image.RGBA, box image.Rectangle, bg color.RGBA) int {
	n := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if c := img.RGBAAt(x, y); absDiff(c.R, bg.R)+absDiff(c.G, bg.G)+absDiff(c.B, bg.B) > 60 {
				n++
			}
		}
	}
	return n
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// cell is the box of a cell of the screen of rig r.
func (r *rig) cell(col, row int) image.Rectangle {
	box, _ := r.tt.Find(t2)
	size := r.sc.Size()
	w, h := (box.W-24)/float32(size.Cols), (box.H-16)/float32(size.Rows)
	x, y := box.X+12+float32(col)*w, box.Y+12+float32(row)*h
	return image.Rect(int(x), int(y), int(x+w), int(y+h))
}

func TestNerdSymbolsDraw(t *testing.T) {
	r := screenRig(t, t2)
	r.attached(t2, 1)
	// A house of Font Awesome's, Powerline's arrow, and a character no font
	// has, which draws as a font's missing glyph.
	r.sh.Print(t2, "\x1b[2J\x1b[H  \U0010fffd")
	r.until("printed", func() bool { return strings.Contains(r.text(), "") })
	r.tt.Frame()
	img := r.tt.Image()
	bg := img.RGBAAt(4, 4)
	house, arrow, none := ink(img, r.cell(0, 0), bg), ink(img, r.cell(2, 0), bg), ink(img, r.cell(4, 0), bg)
	if house == 0 || arrow == 0 || house == none {
		t.Fatalf("ink: house %d, arrow %d, a missing glyph %d", house, arrow, none)
	}
}

func TestColorsFollowTheWindow(t *testing.T) {
	r := screenRig(t, t2)
	r.attached(t2, 1)
	box, _ := r.tt.Find(t2)
	// Inside the grid, below the prompt.
	at := image.Pt(int(box.X+box.W/2), int(box.Y+box.H/2))
	light := r.tt.Image().RGBAAt(at.X, at.Y)
	r.tt.SetDark(true)
	r.until("the screen goes dark", func() bool {
		c := r.tt.Image().RGBAAt(at.X, at.Y)
		return int(c.R)+int(c.G)+int(c.B) < 200 && c != light
	})
}

func TestReconnectingNotice(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.sh.Drop(t2)
	r.until("the notice", func() bool { return r.tt.HasExactText("连接已断开，正在重新连接…") })
	r.attached(t2, 2)
	r.until("the notice goes", func() bool { return !r.tt.HasText("连接已断开") })
}

func TestClosedNoticeAttachesAgain(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.sh.End(t2, 4404, "terminals/t2 not found")
	r.until("why it ended", func() bool { return r.tt.HasExactText("终端连接已结束：terminals/t2 not found") })
	r.click("重新连接")
	r.attached(t2, 2)
	r.until("the notice goes", func() bool { return !r.tt.HasText("终端连接已结束") })
}

func TestExitShows(t *testing.T) {
	r := screenRig(t, t2)
	r.attached(t2, 1)
	r.sh.Exit(t2, 3)
	r.until("the exit shows", func() bool { return r.sc != nil && strings.Contains(r.text(), "[进程已退出，退出码 3]") })

	p := paneRig(t, 1400, 800)
	label, _ := p.tt.Find("终端 1")
	before := p.tt.Image()
	p.change(t2, func(v *nodev1.Terminal) { v.State, v.ExitCode = nodev1.TerminalState_TERMINAL_STATE_EXITED, 3 })
	after := p.tt.Image()
	box := image.Rect(int(label.X), int(label.Y), int(label.X+label.W), int(label.Y+label.H))
	if ink(before, box, before.RGBAAt(box.Min.X, box.Min.Y)) == ink(after, box, after.RGBAAt(box.Min.X, box.Min.Y)) {
		t.Error("the tab of a terminal exited looks as before")
	}
}

func TestRunCommand(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.ps.RunTerminalCommand(scope1, ws1, "make test", layout.CommandRun)
	r.until("run", func() bool { return r.sh.Typed(t2) == "make test\r" })
	if _, pending := r.ps.PendingCommand(ws1); pending {
		t.Error("the command stays pending")
	}

	r.change(t2, func(v *nodev1.Terminal) { v.State = nodev1.TerminalState_TERMINAL_STATE_EXITED })
	r.ps.RunTerminalCommand(scope1, ws1, "go vet", layout.CommandRun)
	r.tt.Frame()
	made := r.docked("workspaces/trizano")
	if len(made) != 2 || r.sh.Typed(made[1].GetName()) != "go vet\r" {
		t.Fatalf("made %v", made)
	}
}

func TestInsertCommand(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.ps.RunTerminalCommand(scope1, ws1, "echo a\necho b", layout.CommandInsert)
	r.until("pasted", func() bool { return strings.HasPrefix(r.sh.Typed(t2), "\x1b[200~echo a") })
	if typed := r.sh.Typed(t2); !strings.HasSuffix(typed, "echo b\x1b[201~") {
		t.Fatalf("typed %q", typed)
	}

	// A shell that never asks for bracketed pastes.
	res, _ := r.act.Node("mac-mini").Terminals.CreateTerminal(context.Background(), &nodev1.CreateTerminalRequest{Workspace: "workspaces/trizano", Docked: true})
	plain := res.GetTerminal().GetName()
	r.sh.Print(plain, "\x1b[?2004l")
	r.ps.SetTerminal(ws1, plain)
	r.tt.Frame()
	r.attached(plain, 1)
	r.ps.RunTerminalCommand(scope1, ws1, "echo a\necho b", layout.CommandInsert)
	r.until("refused", func() bool { return r.tt.HasText("该终端未开启括号粘贴，多行命令无法安全插入") })
	r.ps.RunTerminalCommand(scope1, ws1, "git status\n", layout.CommandInsert)
	r.until("sent", func() bool { return r.sh.Typed(plain) == "git status" })
}

func TestShortcutsInTheScreen(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.until("the screen takes the keyboard", func() bool { return r.tt.Focus("Terminal") == nil && r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyE)
	if layout.IsOpen(r.ps.Layout(scope1), layout.Files) {
		t.Fatal("a key kept from terminals opened the files")
	}
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBackquote)
	if len(r.docked("workspaces/trizano")) != 2 {
		t.Fatal("Ctrl+Shift+` made no terminal")
	}
	r.until("the new screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl, ui.KeyBackquote)
	if layout.IsOpen(r.ps.Layout(scope1), layout.Terminal) {
		t.Fatal("Ctrl+` left the pane")
	}
}

func TestPathLinksOpen(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.sh.Print(t2, "\x1b[2J\x1b[Hsrc/app.go:12\r\n/etc/hosts")
	r.until("printed", func() bool { return strings.Contains(r.text(), "/etc/hosts") })
	box, _ := r.tt.Find(t2)
	size := r.sh.Size(t2)
	cw, ch := (box.W-24)/float32(size.Cols), (box.H-16)/float32(size.Rows)
	at := func(col, row int) ui.Point {
		return ui.Point{X: box.X + 12 + (float32(col)+0.5)*cw, Y: box.Y + 12 + (float32(row)+0.5)*ch}
	}
	r.tt.Frame()
	// The absolute path first: the relative one opens the files pane over
	// the terminal.
	r.tt.HoldModifiers(ui.Ctrl)
	r.tt.MoveTo(at(3, 1))
	r.tt.ClickAt(at(3, 1))
	r.tt.Advance(time.Second)
	r.tt.MoveTo(at(3, 0))
	r.tt.ClickAt(at(3, 0))
	r.tt.HoldModifiers(0)
	if f := r.ps.Files(ws1); f.Active != "src/app.go" || f.Line != 12 {
		t.Errorf("files %+v", f)
	}
	if !slices.Equal(r.opened, []string{"/etc/hosts:0"}) {
		t.Errorf("opened %q", r.opened)
	}
}

func TestPhoneKeys(t *testing.T) {
	r := paneRig(t, 390, 800)
	r.attached(t2, 1)
	r.click("Ctrl")
	r.tt.Focus("终端命令")
	r.tt.Type("c")
	r.click("发送到终端")
	r.click("上")
	r.tt.Focus("终端命令")
	r.tt.Type("ls")
	r.tt.Key(0, ui.KeyEnter)
	r.click("发送时自动附带回车")
	r.tt.Focus("终端命令")
	r.tt.Type("pwd")
	r.click("发送到终端")
	r.until("typed", func() bool { return r.sh.Typed(t2) == "\x03\x1b[Als\rpwd" })

	wide := paneRig(t, 1400, 800)
	if wide.tt.HasText("发送到终端") {
		t.Error("the phone's keys show on a desktop")
	}
}

func TestTerminalPage(t *testing.T) {
	r := newRig(t, 1200, 700, func(r *rig) {
		hooks := r.hooks()
		ui.DynamicOn(func() string { return r.n.Current().Terminal }, func(id string) {
			Page(r.m, r.act, "mac-mini", "terminals/"+id, hooks)
		})
	})
	r.n.Go(nav.Parse("/t/mac-mini/t1"))
	r.tt.Frame()
	for _, text := range []string{"zsh", "Mac mini", "trizano"} {
		if !r.tt.HasExactText(text) {
			t.Fatalf("no %q in %q", text, r.tt.Texts())
		}
	}
	r.attached("terminals/t1", 1)
	b, _ := r.tt.Find("zsh")
	r.tt.ClickCount(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 2)
	r.tt.Frame()
	r.tt.Key(ui.Ctrl, ui.KeyA)
	r.tt.Type("日志")
	r.tt.Key(0, ui.KeyEnter)
	if !r.tt.HasExactText("日志") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.click("关闭终端")
	r.click("关闭")
	if got := r.n.Current().String(); got != "/" {
		t.Fatalf("at %q", got)
	}
	r.n.Go(nav.Parse("/t/mac-mini/t1"))
	r.tt.Frame()
	if !r.tt.HasExactText("这个终端已经关闭") || !r.tt.HasExactText("返回首页") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
}

func TestOtherTerminalsRemakeNothing(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.tt.Frame()
	before := r.tt.Stats()
	r.change("terminals/t1", func(v *nodev1.Terminal) { v.Title = "日志" })
	r.change(t2, func(v *nodev1.Terminal) { v.Busy = true })
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
}

func TestRetainedPaneStaysAttached(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	r.ps.Open(scope1, layout.Terminal)
	r.tt.Frame()
	time.Sleep(700 * time.Millisecond)
	r.tt.Frame()
	if n := r.sh.Attaches(t2); n != 1 {
		t.Errorf("attached %d times", n)
	}
}

func TestPreviousAndNextTerminalRoundTheEnds(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.attached(t2, 1)
	r.until("the screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBackquote)
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBackquote)
	list := r.docked("workspaces/trizano")
	if len(list) != 3 {
		t.Fatalf("%d terminals", len(list))
	}
	r.until("the last screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })
	shown := func() string { return r.ps.Terminal(ws1) }
	if shown() != list[2].GetName() {
		t.Fatalf("shown %q, want the last", shown())
	}
	// Next from the last is the first, previous from the first the last.
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBracketRight)
	if shown() != list[0].GetName() {
		t.Fatalf("next from the last: %q", shown())
	}
	r.until("the first screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBracketLeft)
	if shown() != list[2].GetName() {
		t.Fatalf("previous from the first: %q", shown())
	}
	r.until("the last screen takes the keyboard", func() bool { return r.tt.Focused("Terminal") })
	r.tt.Key(ui.Ctrl|ui.Shift, ui.KeyBracketLeft)
	if shown() != list[1].GetName() {
		t.Fatalf("previous from the last: %q", shown())
	}
}

func TestTabNameFollowsTheProgramTitleOnlyAsSet(t *testing.T) {
	r := paneRig(t, 1400, 800)
	r.change(t2, func(tm *nodev1.Terminal) { tm.ProgramTitle = "vim main.go" })
	// Off, as it starts: the tab is as it was.
	if !r.tt.HasExactText("终端 1") || r.tt.HasExactText("vim main.go") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.set.TerminalFollowTitle.Set(true)
	r.tt.Frame()
	if !r.tt.HasExactText("vim main.go") || r.tt.HasExactText("终端 1") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	// A long title is cut, a program that clears its title gives the number back.
	r.change(t2, func(tm *nodev1.Terminal) { tm.ProgramTitle = strings.Repeat("长", 40) })
	if !r.tt.HasExactText(strings.Repeat("长", titleRunes) + "…") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.change(t2, func(tm *nodev1.Terminal) { tm.ProgramTitle = "" })
	if !r.tt.HasExactText("终端 1") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	// A name a person gave wins over the program's.
	r.change(t2, func(tm *nodev1.Terminal) { tm.Title = "构建"; tm.ProgramTitle = "vim main.go" })
	if !r.tt.HasExactText("构建") || r.tt.HasExactText("vim main.go") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
}
