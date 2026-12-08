package notify

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// These are the cases of web/src/lib/notifications.test.ts, one test for
// each of its tests that has a counterpart here (the audio context's own
// life is the browser's).

const (
	idle    = nodev1.SessionState_SESSION_STATE_IDLE
	running = nodev1.SessionState_SESSION_STATE_RUNNING
	failed  = nodev1.SessionState_SESSION_STATE_FAILED
)

func session(st nodev1.SessionState, more ...func(*nodev1.Session)) *nodev1.Session {
	se := &nodev1.Session{Name: "sessions/s1", State: st}
	for _, f := range more {
		f(se)
	}
	return se
}

func attention(se *nodev1.Session) { se.Attention = true }
func archived(se *nodev1.Session)  { se.ArchiveTime = timestamppb.New(time.UnixMilli(1)) }
func titled(title string) func(*nodev1.Session) {
	return func(se *nodev1.Session) { se.Title = title }
}
func errored(msg string) func(*nodev1.Session) { return func(se *nodev1.Session) { se.Error = msg } }
func child(node, parent string) func(*nodev1.Session) {
	return func(se *nodev1.Session) { se.Parent = &nodev1.SessionParent{NodeId: node, Session: parent} }
}
func named(name string) func(*nodev1.Session) { return func(se *nodev1.Session) { se.Name = name } }

func TestNoticeOfNamesEachTransitionWorthANotice(t *testing.T) {
	for _, c := range []struct {
		prev, next *nodev1.Session
		want       Kind
	}{
		{session(running), session(running, attention), Input},
		{session(running), session(idle), Completed},
		{session(running), session(failed, errored("boom")), Failed},
		{session(idle), session(failed), Failed},
	} {
		if got := NoticeOf(c.prev, c.next); got != c.want {
			t.Errorf("%v -> %v: %q, want %q", c.prev, c.next, got, c.want)
		}
	}
}

func TestNoticeOfSaysNothingAboutTheRest(t *testing.T) {
	for _, c := range []struct{ prev, next *nodev1.Session }{
		{nil, session(idle)},
		{session(idle), session(running)},
		{session(running, attention), session(running, attention)},
		{session(running, attention), session(running)},
		{session(failed), session(failed)},
		{session(failed), session(idle)},
		{session(idle), session(idle, titled("renamed"))},
		// Archived sessions are quiet.
		{session(running, archived), session(idle, archived)},
	} {
		if got := NoticeOf(c.prev, c.next); got != "" {
			t.Errorf("%v -> %v: %q", c.prev, c.next, got)
		}
	}
}

func TestNoticeOfKeepsDelegatedChildrenQuietAboutInputOnly(t *testing.T) {
	parent := child("n1", "sessions/p1")
	if IsDelegated(session(running)) || IsDelegated(session(running, child("n1", ""))) || !IsDelegated(session(running, parent)) {
		t.Error("IsDelegated")
	}
	if got := NoticeOf(session(running, parent), session(running, parent, attention)); got != "" {
		t.Errorf("a child waiting for its parent: %q", got)
	}
	if got := NoticeOf(session(running, parent), session(failed, parent, errored("boom"))); got != Failed {
		t.Errorf("a child's failure: %q", got)
	}
	if got := NoticeOf(session(running, parent), session(idle, parent)); got != Completed {
		t.Errorf("a child's completion: %q", got)
	}
	if got := NoticeOf(session(running), session(running, attention)); got != Input {
		t.Errorf("a top-level session waiting: %q", got)
	}
}

func TestCountWaitingCountsTopLevelAndOrphanedSessions(t *testing.T) {
	waiting := func(name string, more ...func(*nodev1.Session)) *nodev1.Session {
		return session(running, append([]func(*nodev1.Session){named(name), attention}, more...)...)
	}
	all := Snapshot{"n1": {}, "n2": {}}
	put := func(node string, se *nodev1.Session) *nodev1.Session { all[node][se.Name] = se; return se }
	put("n1", session(running, named("sessions/p-run")))
	put("n1", session(idle, named("sessions/p-idle")))
	put("n1", session(failed, named("sessions/p-fail")))
	put("n1", session(idle, named("sessions/p-arch"), archived))
	put("n1", waiting("sessions/top"))
	put("n1", waiting("sessions/arch", archived))
	managedByRunning := put("n1", waiting("sessions/c-run", child("n1", "sessions/p-run")))
	managedByIdle := put("n1", waiting("sessions/c-idle", child("", "sessions/p-idle")))
	remoteManaged := put("n2", waiting("sessions/c-remote", child("n1", "sessions/p-run")))
	orphanMissing := put("n1", waiting("sessions/c-missing", child("n1", "sessions/gone")))
	orphanFailedParent := put("n1", waiting("sessions/c-pfail", child("n1", "sessions/p-fail")))
	orphanArchivedParent := put("n1", waiting("sessions/c-parch", child("n1", "sessions/p-arch")))

	for _, c := range []struct {
		node string
		se   *nodev1.Session
		want bool
	}{
		{"n1", managedByRunning, true}, {"n1", managedByIdle, true}, {"n2", remoteManaged, true},
		{"n1", orphanMissing, false}, {"n1", orphanFailedParent, false}, {"n1", orphanArchivedParent, false},
	} {
		if got := HasActiveParent(c.node, c.se, all); got != c.want {
			t.Errorf("HasActiveParent(%s, %s) = %v", c.node, c.se.Name, got)
		}
	}
	// top + the three orphans.
	if got := CountWaiting(all); got != 4 {
		t.Errorf("CountWaiting = %d, want 4", got)
	}
}

func prompt(kind nodev1.PromptKind, title, question string) []*state.Item {
	p := &nodev1.Prompt{Kind: kind, State: nodev1.PromptState_PROMPT_STATE_PENDING, Title: title}
	if question != "" {
		p.Questions = []*nodev1.PromptQuestion{{Question: question}}
	}
	return []*state.Item{state.NewItem(&nodev1.Item{Id: "p", Body: &nodev1.Item_Prompt{Prompt: p}})}
}

func TestTextTellsQuestionsPlansAndApprovalsApart(t *testing.T) {
	se := session(idle, titled("修复登录"))
	for _, c := range []struct {
		kind  Kind
		items []*state.Item
		want  string
	}{
		{Input, prompt(nodev1.PromptKind_PROMPT_KIND_QUESTION, "", ""), "修复登录 有问题要问你"},
		{Input, prompt(nodev1.PromptKind_PROMPT_KIND_PLAN, "", ""), "修复登录 提出了计划，等你确认"},
		{Input, prompt(nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL, "", ""), "修复登录 需要权限确认"},
		{Input, nil, "修复登录 需要权限确认"},
		{Completed, nil, "修复登录 已完成"},
		{Failed, nil, "修复登录 失败了"},
	} {
		if got := Text(c.kind, se, c.items); got != c.want {
			t.Errorf("Text(%s) = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestBodyIncludesThePendingPromptsDetails(t *testing.T) {
	se := session(idle, titled("修复登录"))
	for _, c := range []struct {
		kind  Kind
		se    *nodev1.Session
		items []*state.Item
		want  string
	}{
		{Input, se, prompt(nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL, "允许运行 git status？", ""), "允许运行 git status？ · mac / repo"},
		{Input, se, prompt(nodev1.PromptKind_PROMPT_KIND_QUESTION, "提问", "选择认证方式？"), "选择认证方式？ · mac / repo"},
		{Completed, se, nil, "mac / repo"},
		{Failed, session(failed, errored("网络断开")), nil, "网络断开"},
	} {
		if got := Body(c.kind, c.se, c.items, "mac / repo"); got != c.want {
			t.Errorf("Body(%s) = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestDesktopsAlwaysSupportSystemNotifications(t *testing.T) {
	if !SystemSupported() {
		t.Error("a desktop does not support system notifications")
	}
}

func TestWhereToFollowsTheWindowTheModeAndThePermission(t *testing.T) {
	base := Delivery{Visible: true, Focused: true, Mode: "both", InApp: true, Permission: "granted"}
	at := func(f func(*Delivery)) Where { d := base; f(&d); return WhereTo(d) }
	for _, c := range []struct {
		name string
		got  Where
		want Where
	}{
		{"toasts in a window in front showing another session", at(func(*Delivery) {}), Where{Sound: true, Toast: true}},
		{"no toast with in-app notifications off", at(func(d *Delivery) { d.InApp = false }), Where{Sound: true}},
		{"quiet about the session on screen", at(func(d *Delivery) { d.OnScreen = true }), Where{}},
		{"the system while hidden", at(func(d *Delivery) { d.Visible, d.OnScreen = false, true }), Where{System: true, Sound: true}},
		{"the system while unfocused", at(func(d *Delivery) { d.Focused = false }), Where{System: true, Sound: true}},
		{"no system without the permission asked", at(func(d *Delivery) { d.Focused, d.Permission = false, "default" }), Where{Sound: true}},
		{"nothing with it denied and the sound off", at(func(d *Delivery) { d.Focused, d.Permission, d.Mode = false, "denied", "system" }), Where{}},
		{"system mode is silent", at(func(d *Delivery) { d.Focused, d.Mode = false, "system" }), Where{System: true}},
		{"sound mode is the sound alone", at(func(d *Delivery) { d.Focused, d.Mode = false, "sound" }), Where{Sound: true}},
		{"off still toasts", at(func(d *Delivery) { d.Mode = "off" }), Where{Toast: true}},
	} {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, c.got, c.want)
		}
	}
}

func TestInterruptedAnswersOncePerStop(t *testing.T) {
	key := state.SessionKey{Node: "n", Session: "s1"}
	MarkInterrupted(key)
	if !takeInterrupted(key) || takeInterrupted(key) {
		t.Error("a stop answers once")
	}
}

func TestInterruptedForgetsAStopTheSessionNeverAnswered(t *testing.T) {
	key := state.SessionKey{Node: "n", Session: "s1"}
	at := time.Now()
	now = func() time.Time { return at }
	t.Cleanup(func() { now = time.Now })
	MarkInterrupted(key)
	at = at.Add(interruptTTL)
	if takeInterrupted(key) {
		t.Error("a stop of 15 seconds ago explains the turn")
	}
	MarkInterrupted(key)
	at = at.Add(interruptTTL - time.Millisecond)
	if !takeInterrupted(key) {
		t.Error("a stop just inside the time does not")
	}
}

func TestResetInterruptedForgetsEveryStop(t *testing.T) {
	key := state.SessionKey{Node: "n", Session: "s1"}
	MarkInterrupted(key)
	ResetInterrupted()
	if takeInterrupted(key) {
		t.Error("a stop outlived the sign-out")
	}
}
