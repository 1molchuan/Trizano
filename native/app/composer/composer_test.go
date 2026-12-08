package composer_test

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s2 = state.SessionKey{Node: "mac-mini", Session: "s2"}
)

// recorder remembers what the composer asked for, and answers nothing.
type recorder struct {
	state.Actions
	sent        []string
	interrupted []state.SessionKey
}

func (r *recorder) Send(_ state.SessionKey, text string) { r.sent = append(r.sent, text) }
func (r *recorder) Interrupt(key state.SessionKey)       { r.interrupted = append(r.interrupted, key) }

// setup shows the composer of the session key holds, s1 at first, made
// anew as it changes, as the window's session page does.
func setup(t *testing.T, w float32) (*ui.Tester, *state.App, *recorder, *ui.Signal[state.SessionKey]) {
	m := state.New()
	rec := &recorder{}
	key := ui.NewSignal(s1)
	tt := ui.NewTester(func() {
		theme.Use()
		rec.Actions = fixture.NewInstant(m)
		ui.DynamicOn(key.Get, func(k state.SessionKey) { composer.View(m, rec, k) })
	}, w, 400)
	tt.SetLocale(theme.Locale)
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	return tt, m, rec, key
}

func field(tt *ui.Tester) ui.AccessInfo {
	a, _ := tt.AccessByRole(ui.RoleTextField, "消息")
	return a
}

func TestEnterSendsTrimmedAndShiftEnterBreaksLine(t *testing.T) {
	tt, _, rec, _ := setup(t, 800)
	tt.Type("  你好\n")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行  ")
	if len(rec.sent) != 0 || field(tt).Value != "  你好\n\n第二行  " {
		t.Fatalf("sent %q, value %q", rec.sent, field(tt).Value)
	}
	tt.Key(0, ui.KeyEnter)
	if len(rec.sent) != 1 || rec.sent[0] != "你好\n\n第二行" || field(tt).Value != "" {
		t.Fatalf("sent %q, value %q", rec.sent, field(tt).Value)
	}
	tt.Type("  ")
	tt.Key(0, ui.KeyEnter)
	if len(rec.sent) != 1 {
		t.Fatalf("blank text was sent: %q", rec.sent)
	}
}

func TestEnterDuringCompositionConfirmsTheCandidate(t *testing.T) {
	tt, _, rec, _ := setup(t, 800)
	tt.Compose("nihao", 5)
	tt.Key(0, ui.KeyEnter)
	if len(rec.sent) != 0 {
		t.Fatalf("sent %q while composing", rec.sent)
	}
	tt.Type("你好")
	tt.Key(0, ui.KeyEnter)
	if len(rec.sent) != 1 || rec.sent[0] != "你好" {
		t.Fatalf("sent %q after the candidate was committed", rec.sent)
	}
}

func TestStopOnlyWhileRunning(t *testing.T) {
	tt, _, rec, key := setup(t, 800)
	if _, ok := tt.Find("停止"); ok {
		t.Fatal("stop shows on an idle session")
	}
	key.Set(s2)
	tt.Frame()
	if err := tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	if len(rec.interrupted) != 1 || rec.interrupted[0] != s2 {
		t.Fatalf("interrupted %v", rec.interrupted)
	}
}

func TestDraftsStayWithTheirSession(t *testing.T) {
	tt, _, _, key := setup(t, 800)
	tt.Type("草稿")
	key.Set(s2)
	tt.Frame()
	if v := field(tt).Value; v != "" {
		t.Fatalf("s2 shows %q", v)
	}
	key.Set(s1)
	tt.Frame()
	if v := field(tt).Value; v != "草稿" {
		t.Fatalf("s1 shows %q", v)
	}
}

func TestReadOnlySessionTakesNoText(t *testing.T) {
	tt, m, _, _ := setup(t, 800)
	se := m.Nodes.Peek()[0].Sessions.Peek()[0]
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.ReadOnly = true
	se.Info.Set(info)
	tt.Frame()
	if !field(tt).Disabled {
		t.Fatal("the field takes text")
	}
}

func TestEnterBreaksLineInNarrowWindow(t *testing.T) {
	tt, _, rec, _ := setup(t, 390)
	tt.Type("一")
	tt.Key(0, ui.KeyEnter)
	if len(rec.sent) != 0 || field(tt).Value != "一\n" {
		t.Fatalf("sent %q, value %q", rec.sent, field(tt).Value)
	}
}
