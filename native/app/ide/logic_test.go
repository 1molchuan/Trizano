package ide

// The pure side of the IDE window, as the web's tests of it (route.test.ts,
// history.test.ts, scm.test.ts, agentPanel.test.ts, ideSettings.test.ts) and
// of the layout's arithmetic.

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestPlaceOfRoute(t *testing.T) {
	r := Link("mac", "workspaces/w1", "sessions/s1")
	p, ok := PlaceOf(r)
	if !ok || p != (Place{Node: "mac", Workspace: "workspaces/w1", Session: "sessions/s1"}) {
		t.Fatalf("place %+v %v", p, ok)
	}
	if p, _ := PlaceOf(Link("mac", "workspaces/w1", "")); p.Session != "" {
		t.Fatalf("session %q without the parameter", p.Session)
	}
	if _, ok := PlaceOf(nav.Route{Page: nav.IDE}); ok {
		t.Fatal("the welcome page has no place")
	}
}

func TestAgentsTarget(t *testing.T) {
	place := Place{Node: "mac", Workspace: "workspaces/w1"}
	Remember(nav.SessionOf(state.SessionKey{Node: "mac", Session: "s1"}))
	with := place
	with.Session = "sessions/s2"
	if got := AgentsTarget(&with); got != nav.SessionOf(state.SessionKey{Node: "mac", Session: "s2"}) {
		t.Fatalf("the conversation the panel shows: %+v", got)
	}
	if got := AgentsTarget(&place); got != nav.SessionOf(state.SessionKey{Node: "mac", Session: "s1"}) {
		t.Fatalf("the page entered from: %+v", got)
	}
	Remember(Link("mac", "workspaces/w1", "sessions/s1"))
	Remember(nav.Route{Page: nav.IDE})
	if got := AgentsTarget(nil); got.Page == nav.IDE {
		t.Fatalf("the IDE's own pages are not remembered: %+v", got)
	}
	lastAgents = nil
	if got := AgentsTarget(&place); got != (nav.Route{}) {
		t.Fatalf("home when opened directly: %+v", got)
	}
}

func TestHistorySteps(t *testing.T) {
	st := emptyStack()
	st = st.Push(Location{"a.ts", 1, 1})
	st = st.Push(Location{"a.ts", 4, 5})
	if len(st.Entries) != 1 || st.Entries[0] != (Location{"a.ts", 4, 5}) {
		t.Fatalf("a nearby move updates in place: %+v", st)
	}
	st = st.Push(Location{"a.ts", 30, 1}).Push(Location{"b.ts", 10, 2})
	if len(st.Entries) != 3 || !st.CanBack() || st.CanForward() {
		t.Fatalf("%+v", st)
	}
	st, loc, _ := st.Back()
	if loc != (Location{"a.ts", 30, 1}) {
		t.Fatalf("back to %+v", loc)
	}
	st, loc, _ = st.Back()
	if loc != (Location{"a.ts", 4, 5}) || st.CanBack() || !st.CanForward() {
		t.Fatalf("back to %+v, %+v", loc, st)
	}
	if _, _, ok := st.Back(); ok {
		t.Fatal("nothing before the first place")
	}
	st, loc, _ = st.Forward()
	st, loc, _ = st.Forward()
	if loc != (Location{"b.ts", 10, 2}) {
		t.Fatalf("forward to %+v", loc)
	}
	if _, _, ok := st.Forward(); ok {
		t.Fatal("nothing after the last place")
	}
}

func TestHistoryDropsWhatWasForward(t *testing.T) {
	h := newHistory()
	for _, p := range []string{"a.ts", "b.ts", "c.ts"} {
		h.Record("ws", Location{p, 1, 1})
	}
	if loc, _ := h.Back("ws"); loc.Path != "b.ts" {
		t.Fatalf("back to %+v", loc)
	}
	h.Record("ws", Location{"d.ts", 5, 1})
	if _, ok := h.Forward("ws"); ok {
		t.Fatal("what was forward is gone")
	}
	got := h.of("ws").Peek().Entries
	if len(got) != 3 || got[2].Path != "d.ts" {
		t.Fatalf("%+v", got)
	}
}

func TestSplitFilesAndBadges(t *testing.T) {
	file := func(path string, staged, unstaged nodev1.GitChange) *nodev1.GitFile {
		return &nodev1.GitFile{Path: path, Staged: staged, Unstaged: unstaged}
	}
	none, mod, add, del := nodev1.GitChange_GIT_CHANGE_UNSPECIFIED, nodev1.GitChange_GIT_CHANGE_MODIFIED, nodev1.GitChange_GIT_CHANGE_ADDED, nodev1.GitChange_GIT_CHANGE_DELETED
	staged, unstaged := SplitFiles([]*nodev1.GitFile{
		file("staged-only.ts", add, none), file("unstaged-only.ts", none, mod), file("both.go", mod, del), file("clean.txt", none, none),
	})
	paths := func(es []Entry) (out []string) {
		for _, e := range es {
			out = append(out, e.File.GetPath()+":"+BadgeOf(e.Change).Letter)
		}
		return
	}
	if got := paths(staged); len(got) != 2 || got[0] != "staged-only.ts:A" || got[1] != "both.go:M" {
		t.Fatalf("staged %v", got)
	}
	if got := paths(unstaged); len(got) != 2 || got[0] != "unstaged-only.ts:M" || got[1] != "both.go:D" {
		t.Fatalf("unstaged %v", got)
	}
	for _, c := range []nodev1.GitChange{1, 2, 3, 4, 5, 6, 7, 8} {
		if b := BadgeOf(c); b.Letter == "" || b.Label == "" || b.Tone == "" {
			t.Fatalf("change %v has no badge: %+v", c, b)
		}
	}
	if got := UnstagePaths(&nodev1.GitFile{Path: "new.ts", FromPath: "old.ts"}); len(got) != 2 || got[0] != "old.ts" {
		t.Fatalf("a rename unstages both paths: %v", got)
	}
}

func TestWorkspaceSessionsAndNewChat(t *testing.T) {
	session := func(id string, updated int64, f func(*nodev1.Session)) *state.Session {
		info := &nodev1.Session{Name: "sessions/" + id, Workspace: "workspaces/w", Agent: "claude", UpdateTime: timestamppb.New(time.UnixMilli(updated))}
		if f != nil {
			f(info)
		}
		return state.NewSession(state.KeyOf("n", info.Name), info)
	}
	list := model.WorkspaceSessions([]*state.Session{
		session("old", 1, nil), session("new", 3, nil),
		session("other", 4, func(i *nodev1.Session) { i.Workspace = "workspaces/x" }),
		session("archived", 5, func(i *nodev1.Session) { i.ArchiveTime = timestamppb.Now() }),
		session("child", 6, func(i *nodev1.Session) { i.Parent = &nodev1.SessionParent{Session: "sessions/new"} }),
		session("mid", 2, nil),
	}, "workspaces/w")
	var ids []string
	for _, se := range list {
		ids = append(ids, se.Key.Session)
	}
	if len(ids) != 3 || ids[0] != "new" || ids[1] != "mid" || ids[2] != "old" {
		t.Fatalf("the workspace's own, newest first: %v", ids)
	}
	agents := []*nodev1.Agent{{Id: "claude", DefaultModel: "m", DefaultMode: "ask"}, {Id: "codex", DefaultModel: "g", DefaultMode: "auto", Models: []*nodev1.AgentModel{{Id: "g"}}}}
	room := session("room", 3, func(i *nodev1.Session) { i.Agent = "discussion" })
	codex := session("codex", 2, func(i *nodev1.Session) { i.Agent = "codex"; i.Model = "g"; i.Mode = "auto" })
	if got := NewChatChoice([]*state.Session{room, codex}, nil, agents); got.Agent != "codex" || got.Mode != "auto" {
		t.Fatalf("starts with whom the latest chat that is no discussion talks to: %+v", got)
	}
	prefs := &settings.NewSessionPrefs{Agent: "claude", Model: "m", Mode: "ask"}
	if got := NewChatChoice(nil, prefs, agents); got.Agent != "claude" {
		t.Fatalf("without chats, the node's choices: %+v", got)
	}
	gone := session("gone", 1, func(i *nodev1.Session) { i.Agent = "copilot" })
	if got := NewChatChoice([]*state.Session{gone}, prefs, agents); got.Agent != "claude" {
		t.Fatalf("the first usable agent when the latest is gone: %+v", got)
	}
}

func TestFitWidths(t *testing.T) {
	// Room for both: as dragged.
	if got := fitWidths(1200, true, true, 260, 420); got != (widths{260, 420}) {
		t.Fatalf("%+v", got)
	}
	// Too narrow for both: the sidebar gives way to its least first, then the chat.
	if got := fitWidths(800, true, true, 260, 420); got.sidebar != sidebarMin || got.aux != 800-editorMin-sidebarMin {
		t.Fatalf("%+v", got)
	}
	// No room at all: both shrink in step.
	if got := fitWidths(500, true, true, 260, 420); got.sidebar+got.aux > 500-editorMin || got.sidebar == 0 {
		t.Fatalf("%+v", got)
	}
	// One bar alone keeps the editor its room.
	if got := fitWidths(600, true, false, 400, 420); got.sidebar != 600-editorMin {
		t.Fatalf("%+v", got)
	}
	// Dragged past its bounds, a width is held to them; no measure is no fitting.
	if got := fitWidths(0, true, true, 9999, 1); got != (widths{sidebarMax, auxMin}) {
		t.Fatalf("%+v", got)
	}
}

func TestMatchSpans(t *testing.T) {
	text := func(spans []string) string {
		out := ""
		for _, s := range spans {
			out += s
		}
		return out
	}
	rng := func(a, b int) *nodev1.IntRange { return &nodev1.IntRange{Start: int32(a), End: int32(b)} }
	spans := matchSpans("    return foo(bar)", []*nodev1.IntRange{rng(11, 14)})
	var plain []string
	for _, sp := range spans {
		plain = append(plain, sp.Text)
	}
	if text(plain) != "return foo(bar)" || len(plain) != 3 || plain[1] != "foo" {
		t.Fatalf("the indentation is cut, the match is a span of its own: %q", plain)
	}
	long := "x0123456789012345678901234567890123456789 match here"
	spans = matchSpans(long, []*nodev1.IntRange{rng(42, 47)})
	if spans[0].Text != "…" {
		t.Fatalf("a first match far in cuts the line at its start: %q", spans[0].Text)
	}
}

func TestErrorLocationAndScriptPath(t *testing.T) {
	if got := workspaceModeScriptPath("../modes/./a.star"); got != "modes/a.star" {
		t.Fatalf("%q", got)
	}
	if got := workspaceModeScriptPath("modes/a.star"); got != ".trizano/modes/a.star" {
		t.Fatalf("%q", got)
	}
	line, col, ok := parseErrorLocation("modes/a.star:3:7: 括号没有闭合", ".trizano/modes/a.star")
	if !ok || line != 3 || col != 7 {
		t.Fatalf("%d:%d %v", line, col, ok)
	}
	if line, col, ok = parseErrorLocation("modes/a.star:9: 出错", ".trizano/modes/a.star"); !ok || line != 9 || col != 1 {
		t.Fatalf("a missing column is 1: %d:%d %v", line, col, ok)
	}
	if _, _, ok = parseErrorLocation("other.star:1:1: 出错", ".trizano/modes/a.star"); ok {
		t.Fatal("another file's error is not this file's")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
