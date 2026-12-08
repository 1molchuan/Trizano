package overlay

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
)

// layers are layers shown while their signals hold, in the order given,
// which record their names as Escape closes them.
type layers struct {
	on     []*ui.Signal[bool]
	closed []string
}

// stack shows the layers of levels, named by names, under the window's
// Escape, with extra made before it.
func stack(t *testing.T, names []string, levels []Level, extra func(l *layers)) (*ui.Tester, *layers) {
	l := &layers{}
	tt := ui.NewTester(func() {
		extra(l)
		for i, name := range names {
			on := ui.NewSignal(true)
			l.on = append(l.on, on)
			ui.Show(on, func() { Use(levels[i], func() { l.closed = append(l.closed, name) }, nil) })
		}
		Root()
	}, 300, 200)
	t.Cleanup(tt.Close)
	return tt, l
}

// onTop shows whether the layer of level is on top.
func onTop(level Level) {
	top := IsTop(level)
	ui.Text(func() string {
		if top() {
			return "在上面"
		}
		return "在下面"
	})
}

func (l *layers) off(tt *ui.Tester, i int) {
	l.on[i].Set(false)
	tt.Frame()
}

func TestClosesOnlyTheTopmostLayerPerEscapeByLevelThenAge(t *testing.T) {
	tt, l := stack(t, []string{"bar", "composer", "pane", "bar2"}, []Level{Bar, Composer, Pane, Bar}, func(*layers) {})
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(l.closed, []string{"bar2"}) {
		t.Fatalf("closed %q", l.closed)
	}
	l.off(tt, 3)
	tt.Key(0, ui.KeyEscape)
	l.off(tt, 0)
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(l.closed, []string{"bar2", "bar", "pane"}) {
		t.Errorf("closed %q", l.closed)
	}
}

func TestPassesOverALayerThatDoesNotTakeEscapeNow(t *testing.T) {
	active := ui.NewSignal(false)
	var closed []string
	tt := ui.NewTester(func() {
		Use(Composer, func() { closed = append(closed, "composer") }, nil)
		Use(Approval, func() { closed = append(closed, "approval") }, active.Get)
		onTop(Composer)
		Root()
	}, 300, 200)
	if !tt.HasExactText("在上面") {
		t.Error("the composer is not on top")
	}
	tt.Key(0, ui.KeyEscape)
	active.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(closed, []string{"composer", "approval"}) {
		t.Errorf("closed %q", closed)
	}
}

func TestLeavesEscapeTakenAlreadyComposedOrMeantForATerminal(t *testing.T) {
	box := s.Of(s.Width(40), s.Height(20))
	tt, l := stack(t, []string{"pane"}, []Level{Pane}, func(*layers) {
		ui.Box().Style(box).Focusable().Label("搜索框").OnKey(func(k ui.KeyEvent) bool { return k.Key == ui.KeyEscape })
		ui.TextInput(ui.NewSignal("")).Label("输入框")
		keys.Terminal(ui.Box().Style(box).Focusable().Label("终端"))
		ui.Box().Style(box).Focusable().Label("别处")
	})
	for _, label := range []string{"搜索框", "输入框", "终端"} {
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
		if label == "输入框" {
			tt.Compose("ni", 2)
		}
		tt.Key(0, ui.KeyEscape)
		if len(l.closed) != 0 {
			t.Fatalf("Escape in %s closed %q", label, l.closed)
		}
	}
	if err := tt.Focus("别处"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if len(l.closed) != 1 {
		t.Errorf("closed %q", l.closed)
	}
}

func TestIgnoresOtherKeysAndLeavesEscapeOnceTheLastLayerGoes(t *testing.T) {
	escaped := 0
	tt, l := stack(t, []string{"bar"}, []Level{Bar}, func(*layers) { ui.Shortcut(0, ui.KeyEscape, func() { escaped++ }) })
	tt.Key(0, ui.KeyEnter)
	if len(l.closed) != 0 {
		t.Fatalf("Enter closed %q", l.closed)
	}
	l.off(tt, 0)
	tt.Key(0, ui.KeyEscape)
	if len(l.closed) != 0 || escaped != 1 {
		t.Errorf("closed %q, the window's Escape ran %d times", l.closed, escaped)
	}
}

func TestIsNotOnTopUnderACover(t *testing.T) {
	covered := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		Use(Approval, func() {}, nil)
		ui.Show(covered, Cover)
		onTop(Approval)
	}, 300, 200)
	if !tt.HasExactText("在上面") {
		t.Error("not on top")
	}
	covered.Set(true)
	tt.Frame()
	if !tt.HasExactText("在下面") {
		t.Error("on top under a cover")
	}
}

// Two layers that close themselves: one Escape a layer, the top first,
// and then Escape does nothing.
func TestEscapeClosesTheTopLayerThenTheNextThenNothing(t *testing.T) {
	var closed []string
	tt := ui.NewTester(func() {
		for _, c := range []struct {
			name  string
			level Level
		}{{"approval", Approval}, {"bar", Bar}} {
			on := ui.NewSignal(true)
			ui.Show(on, func() {
				Use(c.level, func() {
					closed = append(closed, c.name)
					on.Set(false)
				}, nil)
			})
		}
		Root()
	}, 300, 200)
	for range 3 {
		tt.Key(0, ui.KeyEscape)
	}
	if !slices.Equal(closed, []string{"bar", "approval"}) {
		t.Errorf("closed %q", closed)
	}
}
