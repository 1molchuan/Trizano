package titlebar_test

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/fixture"
)

// The title bar the desktop app draws:
//
//  1. A press on the empty part of a header drags the window, and a double
//     click there is the system's title bar's (maximizing); a button in the
//     header takes its own press.
//  2. A header drags only while its condition holds (a pane at the top edge).
//  3. Where there is no desktop shell, nothing drags.
//  4. A header keeps clear of the buttons at the side its condition names, by
//     their room and its own 12; at the other it has its own padding; with
//     the buttons gone, in full screen, only the 12 is left.

var (
	macBar = ui.TitleBar{Height: 28, Left: 78, Bottom: 28}
	winBar = ui.TitleBar{Height: 36, Right: 138, Bottom: 36}
)

// header is a 40-high header of the window's width, a start mark and an end
// mark in it, and a button in the middle; at and drags are its conditions.
func header(t *testing.T, bar ui.TitleBar, at, drags *ui.Signal[bool]) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 12), titlebar.Inset(at.Get, at.Get, 12, 12)).Children(func() {
			titlebar.Handle(drags.Get)
			ui.Text("起点").Label("起点")
			ui.Spacer()
			ui.Button("按钮").Label("按钮")
			ui.Spacer()
			ui.Text("终点").Label("终点")
		})
	}, 400, 100)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(bar)
	tt.Frame()
	return tt
}

func use(t *testing.T) {
	appshell.Current = fixture.NewShell(appshell.Standalone)
	t.Cleanup(func() { appshell.Current = nil })
}

func TestEmptyPartOfTheHeaderDragsTheWindow(t *testing.T) {
	use(t)
	tt := header(t, macBar, ui.NewSignal(true), ui.NewSignal(true))
	tt.ClickAt(ui.Point{X: 200, Y: 30})
	tt.Frame()
	if tt.WindowDrags() != 1 {
		t.Errorf("a press on the empty part started %d drags", tt.WindowDrags())
	}
	tt.ClickCount(ui.Point{X: 200, Y: 30}, 2)
	if tt.TitleBarDoubleClicks() != 1 {
		t.Errorf("%d double clicks", tt.TitleBarDoubleClicks())
	}
	before := tt.WindowDrags()
	if err := tt.Click("按钮"); err != nil {
		t.Fatal(err)
	}
	if tt.WindowDrags() != before {
		t.Error("a press on the button dragged the window")
	}
}

func TestHeaderDragsOnlyWhileItsConditionHolds(t *testing.T) {
	use(t)
	drags := ui.NewSignal(false)
	tt := header(t, macBar, ui.NewSignal(true), drags)
	tt.ClickAt(ui.Point{X: 200, Y: 30})
	if tt.WindowDrags() != 0 {
		t.Error("dragged with the condition false")
	}
	drags.Set(true)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 200, Y: 30})
	if tt.WindowDrags() != 1 {
		t.Errorf("drags %d with the condition true", tt.WindowDrags())
	}
}

func TestNoShellNoDrag(t *testing.T) {
	tt := header(t, macBar, ui.NewSignal(true), ui.NewSignal(true))
	tt.ClickAt(ui.Point{X: 200, Y: 30})
	if tt.WindowDrags() != 0 {
		t.Error("a browser's header drags the window")
	}
	if r, _ := tt.Find("起点"); r.X != 12 {
		t.Errorf("a browser's header keeps clear of buttons: starts at %v", r.X)
	}
}

func TestHeaderKeepsClearOfTheWindowButtons(t *testing.T) {
	use(t)
	at := ui.NewSignal(true)
	tt := header(t, macBar, at, ui.NewSignal(true))
	if r, _ := tt.Find("起点"); r.X != 78+12 {
		t.Errorf("with the traffic lights the start is at %v", r.X)
	}
	at.Set(false)
	tt.Frame()
	if r, _ := tt.Find("起点"); r.X != 12 {
		t.Errorf("away from the corner the start is at %v", r.X)
	}
	at.Set(true)
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if r, _ := tt.Find("起点"); r.X != 12 {
		t.Errorf("in full screen the start is at %v", r.X)
	}
	tt = header(t, winBar, ui.NewSignal(true), ui.NewSignal(true))
	if r, _ := tt.Find("终点"); r.X+r.W != 400-138-12 {
		t.Errorf("with the three buttons the end is at %v", r.X+r.W)
	}
}
