package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// shell runs the window over the sample data at the given size.
func shell(w, h float32) (*ui.Tester, *state.App) {
	var m *state.App
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		View(m, fixture.NewInstant(m))
	}, w, h)
	tt.SetLocale(theme.Locale)
	return tt, m
}

func TestListShowsAndOpens(t *testing.T) {
	tt, m := shell(1200, 800)
	for _, text := range []string{"Mac mini", "VPS", "trizano", "notes", "site", "原生界面原型", "部署脚本", "新会话"} {
		if !tt.HasText(text) {
			t.Errorf("no %q in %q", text, tt.Texts())
		}
	}
	if err := tt.Click("修复时间线滚动"); err != nil {
		t.Fatal(err)
	}
	if got, want := m.Open.Peek(), (state.SessionKey{Node: "mac-mini", Session: "s2"}); got != want {
		t.Errorf("open %v, want %v", got, want)
	}
}

func TestInfoChangeUpdatesOneRow(t *testing.T) {
	tt, m := shell(1200, 800)
	se := m.Nodes.Peek()[0].Sessions.Peek()[2]
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.Title, info.State = "整理月报", nodev1.SessionState_SESSION_STATE_FAILED
	before := tt.Stats()
	se.Info.Set(info)
	tt.Frame()
	if made := tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
	if !tt.HasText("整理月报") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestNarrowWindowTakesTurns(t *testing.T) {
	tt, m := shell(390, 800)
	if !tt.HasText("整理周报") || tt.HasText("返回") {
		t.Fatalf("list first: %q", tt.Texts())
	}
	if err := tt.Click("原生界面原型"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("整理周报") || !tt.HasText("返回") {
		t.Fatalf("session open: %q", tt.Texts())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("整理周报") || m.Open.Peek() != (state.SessionKey{}) {
		t.Errorf("back to the list: open %v, %q", m.Open.Peek(), tt.Texts())
	}
}

func TestFailureShowsAToast(t *testing.T) {
	tt, m := shell(1200, 800)
	m.Report(errors.New("[unavailable] hub 不可达"))
	tt.Frame()
	if !tt.HasText("hub 不可达") {
		t.Errorf("texts %q", tt.Texts())
	}
}
