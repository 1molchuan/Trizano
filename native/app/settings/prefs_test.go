package settings

import (
	"reflect"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"

	"github.com/1molchuan/trizano/native/app/store"
)

func TestPrefsAreWrittenAndReadLikeThePage(t *testing.T) {
	st := store.NewMemory()
	_, s := open(st)
	if s.Prefs("n1").Peek() != nil {
		t.Fatal("prefs before any session was started")
	}
	p := &NewSessionPrefs{Agent: "claude", Model: "m", Mode: "x", Plan: true, Options: map[string]string{"a": "1", "b": "true"}}
	s.SetPrefs("n1", p)
	// What JSON.stringify makes of the page's prefs.
	want := `{"agent":"claude","model":"m","mode":"x","plan":true,"options":{"a":"1","b":"true"}}`
	if got, _ := st.Local.Get("trizano:new-session:n1"); got != want {
		t.Fatalf("stored %s", got)
	}
	st.Local.Set("trizano:new-session:local", `{"agent":"codex","plan":"yes"}`)
	_, s2 := open(st)
	if got := s2.Prefs("n1").Peek(); !reflect.DeepEqual(got, p) {
		t.Fatalf("read %+v", got)
	}
	s2.MoveLocalPrefs("n2")
	if got := s2.Prefs("n2").Peek(); got == nil || got.Agent != "codex" || got.Plan || got.Options != nil || s2.Prefs("local").Peek() != nil {
		t.Fatalf("moved %+v", got)
	}
}

func TestResolveKeepsWhatTheAgentsStillOffer(t *testing.T) {
	claude := &nodev1.Agent{
		Id: "claude", DefaultModel: "opus", DefaultMode: "default", SupportsPlan: true,
		Models: []*nodev1.AgentModel{{Id: "opus", Options: []*nodev1.AgentOption{{Id: "effort", Choices: []*nodev1.OptionChoice{{Id: "high"}}}}}},
		Modes:  []*nodev1.AgentMode{{Id: "default"}, {Id: "auto"}},
	}
	codex := &nodev1.Agent{Id: "codex", DefaultModel: "gpt", DefaultMode: "m"}
	off := &nodev1.Agent{Id: "off", UnavailableReason: "未安装"}
	got := Resolve(&NewSessionPrefs{Agent: "claude", Model: "gone", Mode: "auto", Plan: true, Options: map[string]string{"effort": "high", "x": "1"}}, []*nodev1.Agent{off, codex, claude})
	want := &NewSessionPrefs{Agent: "claude", Model: "opus", Mode: "auto", Plan: true, Options: map[string]string{"effort": "high"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved %+v, want %+v", got, want)
	}
	got = Resolve(&NewSessionPrefs{Agent: "off"}, []*nodev1.Agent{off, codex, claude})
	if got.Agent != "codex" || got.Model != "gpt" {
		t.Fatalf("resolved %+v with the agent gone", got)
	}
	if Resolve(nil, []*nodev1.Agent{off}) != nil {
		t.Fatal("resolved with no usable agent")
	}
}
