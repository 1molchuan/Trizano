package timeline

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// recorder keeps the answers given, and passes them on.
type recorder struct {
	state.Actions
	answers []state.Answer
}

func (r *recorder) Answer(key state.SessionKey, item string, a state.Answer) {
	r.answers = append(r.answers, a)
	r.Actions.Answer(key, item, a)
}

// open shows the timeline of a sample session of the node mac-mini in a
// window h high.
func open(session string, h float32) (*ui.Tester, *state.Timeline, *recorder) {
	key := state.SessionKey{Node: "mac-mini", Session: session}
	var m *state.App
	rec := &recorder{}
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		rec.Actions = fixture.NewInstant(m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { View(m, rec, key) })
	}, 900, h)
	tt.SetLocale(theme.Locale)
	tt.Advance(time.Second)
	return tt, m.Timeline(key), rec
}

func TestShowsTheSession(t *testing.T) {
	tt, _, _ := open("s1", 3000)
	for _, want := range []string{"把时间线换成原生列表", "列表第一项", "native/app/timeline/timeline.go", "跑测试", "允许一次", "始终允许", "拒绝"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestAllowOnce(t *testing.T) {
	tt, _, rec := open("s1", 3000)
	if err := tt.Click("允许一次"); err != nil {
		t.Fatal(err)
	}
	if len(rec.answers) != 1 || rec.answers[0].Option != "allow" {
		t.Errorf("answers %+v", rec.answers)
	}
	if !tt.HasText("已回答：运行命令 · 允许一次") || tt.HasText("始终允许") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestDeltaMakesOnlyItsText(t *testing.T) {
	tt, tl, _ := open("s2", 800)
	items := tl.Items.Peek()
	reply := items[len(items)-1]
	before := tt.Stats()
	reply.Text.Update(func(s string) string { return s + "\n\n新的一段" })
	tt.Frame()
	tt.Advance(time.Second)
	// A paragraph Markdown appends is 5 nodes, as markdown.Stream alone makes
	// for this text. The least a row made anew makes is 6: its box, its
	// column, the Show of its heading, a Dynamic, and a turn end's line and
	// rule.
	if made := tt.Stats().Made - before.Made; made > 5 || !tt.HasText("新的一段") {
		t.Errorf("made %d nodes, texts %q", made, tt.Texts())
	}
}

func TestLongTimelineIsVirtual(t *testing.T) {
	tt, tl, _ := open("s2", 800)
	n := len(tl.Items.Peek())
	// Made for every row, the items would make at least 6 nodes each, as the
	// least row, a turn's end, does: fewer nodes than items is less than a
	// sixth of that.
	if made := tt.Stats().Made; made >= n {
		t.Errorf("made %d nodes for %d items", made, n)
	}
	// To the top, where the turns not loaded head the list.
	for range 200 {
		tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -2000, true, 0)
	}
	if err := tt.Click("显示更早的 3 轮对话"); err != nil {
		t.Fatal(err)
	}
	if got := len(tl.Items.Peek()); got <= n || tl.Earlier.Peek() != 0 {
		t.Errorf("items %d (were %d), earlier %d", got, n, tl.Earlier.Peek())
	}
}

func TestFileChangesShowTheDiff(t *testing.T) {
	tt, _, _ := open("s1", 3000)
	if err := tt.Click("Edit"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("+2"); err != nil {
		t.Fatal(err)
	}
	// The diff viewer paints its lines, which assistive technology reads.
	var added, deleted bool
	for _, a := range tt.AccessAll() {
		added = added || a.Role == ui.RoleInsertion && strings.Contains(a.Name, "ui.List(items, key, row).")
		deleted = deleted || a.Role == ui.RoleDeletion && strings.Contains(a.Name, `ui.Text("timeline")`)
	}
	if !added || !deleted {
		t.Errorf("added %v, deleted %v: %v", added, deleted, tt.AccessAll())
	}
}

// TestFingerScrollsFromText has a finger that rests on a long reply before
// it moves scroll the timeline, as on a phone, rather than select the text.
func TestFingerScrollsFromText(t *testing.T) {
	key := state.SessionKey{Node: "vps", Session: "s5"}
	tt := ui.NewTester(func() {
		theme.Use()
		m := state.New()
		act := fixture.NewInstant(m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { View(m, act, key) })
	}, 390, 800)
	tt.SetLocale(theme.Locale)
	tt.Advance(time.Second)
	before, _ := tt.Find("列表第一项")
	tt.FingerDown(ui.Point{X: 195, Y: 300})
	// Longer than the delay after which a finger presses what it is on.
	tt.Advance(250 * time.Millisecond)
	for y := float32(320); y <= 500; y += 20 {
		tt.FingerMove(ui.Point{X: 195, Y: y})
		tt.Frame()
	}
	tt.FingerUp(ui.Point{X: 195, Y: 500})
	tt.Advance(time.Second)
	if after, _ := tt.Find("列表第一项"); after.Y <= before.Y {
		t.Errorf("the reply stayed at y=%v, was %v", after.Y, before.Y)
	}
}

// watches counts the watches of each timeline and their releases.
type watches struct {
	state.Actions
	watched, released map[state.SessionKey]int
}

func (w *watches) Watch(key state.SessionKey) func() {
	w.watched[key]++
	release := w.Actions.Watch(key)
	return func() {
		w.released[key]++
		release()
	}
}

// TestTwoTimelinesLoadAndTheGoneOneReleasesItsWatch shows two sessions'
// timelines side by side, as panes will.
func TestTwoTimelinesLoadAndTheGoneOneReleasesItsWatch(t *testing.T) {
	a, b := state.SessionKey{Node: "mac-mini", Session: "s1"}, state.SessionKey{Node: "vps", Session: "s5"}
	second := ui.NewSignal(true)
	w := &watches{watched: map[state.SessionKey]int{}, released: map[state.SessionKey]int{}}
	var m *state.App
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		w.Actions = fixture.NewInstant(m)
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() { View(m, w, a) })
			ui.Show(second, func() {
				ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() { View(m, w, b) })
			})
		})
	}, 1600, 3000)
	tt.SetLocale(theme.Locale)
	tt.Advance(time.Second)
	if !m.Timeline(a).Loaded.Peek() || !m.Timeline(b).Loaded.Peek() || w.watched[a] != 1 || w.watched[b] != 1 || !tt.HasText("允许一次") {
		t.Fatalf("loaded %v %v, watched %v, texts %q", m.Timeline(a).Loaded.Peek(), m.Timeline(b).Loaded.Peek(), w.watched, tt.Texts())
	}
	second.Set(false)
	tt.Frame()
	if w.released[b] != 1 || w.released[a] != 0 {
		t.Errorf("released %v", w.released)
	}
}
