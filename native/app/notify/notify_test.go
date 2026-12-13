package notify

import (
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Behaviors of the notifications, over the fixture's sessions (s1 "原生界面原型"
// idle, s2 "修复时间线滚动" running, s3 "整理周报" idle and waiting with a
// question, all on mac-mini), each a test below. A window "in front" is
// visible and active; "away" is unfocused or hidden.
//
//  1. A session finishing in a window in front that shows another session
//     toasts "<title> 已完成" over "<node> / <workspace>" with the beep, and
//     the toast's 打开 goes to the session.
//  2. The session the page shows toasts and beeps nothing.
//  3. A session another view shows (Hooks.Shown) counts as shown too.
//  4. Away, a finished session is a system notification, tagged by the
//     session, with the beep and no toast; clicking it goes to the session.
//  5. A hidden window is away as an unfocused one is.
//  6. The settings apply as they change: mode off toasts alone, in-app off
//     toasts nothing, system is silent, sound is the beep alone.
//  7. A session asking for the person names its prompt: a question, a plan or
//     a tool approval, with the prompt's detail when its timeline is loaded.
//  8. A failure toasts "<title> 失败了" over its error.
//  9. A delegated child waiting for its parent notifies nothing and is not
//     counted as waiting.
//  10. A stop made here (MarkInterrupted) explains the turn ending, not a
//     failure; signing out forgets it.
//  11. What the model took while the stream was not live notifies nothing.
//  12. The count of waiting sessions follows the sessions, archived ones left out.
//  13. Showing the session takes its system notification away.
//  14. The window coming back takes the shown session's notification away.
//  15. A new notice of a session replaces its earlier notification.
//  16. The prompt answered takes its notification away.
//  17. An archived session says nothing.
//  18. A browser offers the system permission once a session, and says what
//     the answer was.
//  19. Without the permission, no system notification, but the beep.
//  20. A change that is no notice makes no nodes.

// TestMain keeps the store the settings are in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "notify-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// note is a system notification shown.
type note struct{ id, title, body string }

// out is the outside of a window the tests watch.
type out struct {
	permission, answer string
	requests           int
	notes              []note
	removed            []string
	counts             []int
	beeps              []Kind
	click              map[string]func()
}

func (o *out) env() env {
	return env{
		permission: func() string { return o.permission },
		request:    func(done func(string)) { o.requests++; done(o.answer) },
		notify: func(id, title, body string, click func(), _ func(error)) func() {
			o.notes = append(o.notes, note{id, title, body})
			o.click[id] = click
			return func() { o.removed = append(o.removed, id) }
		},
		setCount: func(n int) { o.counts = append(o.counts, n) },
		sound:    func(k Kind) { o.beeps = append(o.beeps, k) },
	}
}

// room is a window over the fixture with the notifications mounted.
type room struct {
	t     *testing.T
	tt    *ui.Tester
	c     *ui.Context
	m     *state.App
	act   state.Actions
	n     *nav.Nav
	set   *settings.Settings
	out   *out
	shown map[state.SessionKey]bool
}

func open(t *testing.T) *room {
	return openWith(t, &out{permission: "granted", click: map[string]func(){}})
}

func openWith(t *testing.T, o *out) *room {
	r := &room{t: t, out: o, shown: map[state.SessionKey]bool{}}
	newEnv = func(*ui.Context) env { return r.out.env() }
	t.Cleanup(func() { newEnv = func(c *ui.Context) env { return platformEnv(c) } })
	r.tt = ui.NewTester(func() {
		theme.Use()
		r.c, r.m = ui.Current(), state.New()
		r.act = fixture.NewInstant(r.m)
		r.n, r.set = nav.Use(), settings.Use()
		r.set.Notifications.Set(settings.NotifyBoth)
		r.set.InAppNotifications.Set(true)
		r.n.View(func() {})
		toast.Viewport()
		toast.Host()
		View(r.m, r.act, Hooks{Shown: func(k state.SessionKey) bool { return r.shown[k] }})
	}, 900, 600)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(r.tt.Close)
	return r
}

func key(id string) state.SessionKey { return state.SessionKey{Node: "mac-mini", Session: id} }

// change sets what a session of the model is and tells its event, as the
// stream does, once the window is as the test left it.
func (r *room) change(id string, f func(*nodev1.Session)) {
	r.tt.Frame()
	r.arrive(func() { r.event(id, f) })
}

// arrive applies events as the stream's arrive: those the main thread finds
// waiting together in one go, and what follows the model after them.
func (r *room) arrive(events func()) {
	r.c.Post(events)
	r.tt.Frame()
}

// event sets what a session of the model is and tells the event's hooks.
func (r *room) event(id string, f func(*nodev1.Session)) {
	info := proto.Clone(r.m.Session(key(id)).Info.Peek()).(*nodev1.Session)
	f(info)
	r.m.Session(key(id)).Info.Set(info)
	fixture.Emit(r.act, "mac-mini", &nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: info}}})
}

func setState(st nodev1.SessionState) func(*nodev1.Session) {
	return func(se *nodev1.Session) { se.State = st }
}

func (r *room) finish(id string) { r.change(id, setState(idle)) }

// nothing fails the test if anything went out.
func (r *room) nothing() {
	r.t.Helper()
	o := r.out
	if len(o.notes) > 0 || len(o.beeps) > 0 || r.tt.HasText("已完成") || r.tt.HasText("失败了") || r.tt.HasText("需要权限确认") {
		r.t.Errorf("notes %v, beeps %v, texts %q", o.notes, o.beeps, r.tt.Texts())
	}
}

func (r *room) at(want string) {
	r.t.Helper()
	if got := r.n.Current().String(); got != want {
		r.t.Fatalf("at %q, want %q", got, want)
	}
}

func TestTurnWithinOneFrameStillNotifies(t *testing.T) {
	r := open(t)
	r.arrive(func() {
		r.event("s1", setState(running))
		r.event("s1", setState(idle))
	})
	if !r.tt.HasText("原生界面原型 已完成") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
}

func TestFinishedSessionToastsInAWindowInFrontAndOpensIt(t *testing.T) {
	r := open(t)
	r.finish("s2")
	if !r.tt.HasText("修复时间线滚动 已完成") || !r.tt.HasText("Mac mini / trizano") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	if !slices.Equal(r.out.beeps, []Kind{Completed}) || len(r.out.notes) != 0 {
		t.Errorf("beeps %v, notes %v", r.out.beeps, r.out.notes)
	}
	if err := r.tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	r.at("/s/mac-mini/s2")
}

func TestSessionOnScreenSaysNothing(t *testing.T) {
	r := open(t)
	r.n.Go(nav.SessionOf(key("s2")))
	r.tt.Frame()
	r.finish("s2")
	r.nothing()
}

func TestSessionAnotherViewShowsSaysNothing(t *testing.T) {
	r := open(t)
	r.shown[key("s2")] = true
	r.finish("s2")
	r.nothing()
}

func TestAwayFinishedSessionIsASystemNotificationThatOpensIt(t *testing.T) {
	r := open(t)
	r.tt.SetWindowActive(false)
	r.finish("s2")
	want := []note{{"mac-mini/sessions/s2", "修复时间线滚动 已完成", "Mac mini / trizano"}}
	if !slices.Equal(r.out.notes, want) || r.tt.HasText("修复时间线滚动 已完成") || !slices.Equal(r.out.beeps, []Kind{Completed}) {
		t.Fatalf("notes %v, beeps %v, texts %q", r.out.notes, r.out.beeps, r.tt.Texts())
	}
	r.out.click["mac-mini/sessions/s2"]()
	r.at("/s/mac-mini/s2")
}

func TestHiddenWindowIsAway(t *testing.T) {
	r := open(t)
	r.tt.SetWindowHidden(true)
	r.n.Go(nav.SessionOf(key("s2")))
	r.tt.Frame()
	r.finish("s2")
	if len(r.out.notes) != 1 {
		t.Errorf("notes %v", r.out.notes)
	}
}

func TestSettingsApplyAsTheyChange(t *testing.T) {
	r := open(t)
	r.set.Notifications.Set(settings.NotifyOff)
	r.finish("s2")
	if !r.tt.HasText("修复时间线滚动 已完成") || len(r.out.beeps) != 0 {
		t.Errorf("off: beeps %v, texts %q", r.out.beeps, r.tt.Texts())
	}

	r.set.InAppNotifications.Set(false)
	r.set.Notifications.Set(settings.NotifyBoth)
	r.change("s1", setState(running))
	r.finish("s1")
	if r.tt.HasText("原生界面原型 已完成") || len(r.out.beeps) != 1 {
		t.Errorf("in-app off: beeps %v, texts %q", r.out.beeps, r.tt.Texts())
	}

	r.tt.SetWindowActive(false)
	r.set.Notifications.Set(settings.NotifySystem)
	r.change("s1", setState(running))
	r.finish("s1")
	if len(r.out.notes) != 1 || len(r.out.beeps) != 1 {
		t.Errorf("system: notes %v, beeps %v", r.out.notes, r.out.beeps)
	}

	r.set.Notifications.Set(settings.NotifySound)
	r.change("s1", setState(running))
	r.finish("s1")
	if len(r.out.notes) != 1 || len(r.out.beeps) != 2 {
		t.Errorf("sound: notes %v, beeps %v", r.out.notes, r.out.beeps)
	}
}

func TestInputNoticeNamesThePrompt(t *testing.T) {
	r := open(t)
	// s1's timeline is not loaded: the notice says the default.
	r.change("s1", func(se *nodev1.Session) { se.Attention = true })
	if !r.tt.HasText("原生界面原型 需要权限确认") || !r.tt.HasText("Mac mini / trizano") {
		t.Fatalf("not loaded: texts %q", r.tt.Texts())
	}
	// s3's ends with a question.
	r.act.Watch(key("s3"))
	r.tt.Frame()
	r.change("s3", func(se *nodev1.Session) { se.Attention = false })
	r.change("s3", func(se *nodev1.Session) { se.Attention = true })
	if !r.tt.HasText("整理周报 有问题要问你") || !r.tt.HasText(" · Mac mini / notes") {
		t.Errorf("loaded: texts %q", r.tt.Texts())
	}
}

func TestFailureToastsItsError(t *testing.T) {
	r := open(t)
	r.change("s2", func(se *nodev1.Session) { se.State, se.Error = failed, "boom" })
	if !r.tt.HasText("修复时间线滚动 失败了") || !r.tt.HasText("boom") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestDelegatedChildWaitingForItsParentIsQuietAndNotCounted(t *testing.T) {
	r := open(t)
	before := len(r.out.counts)
	r.change("s1", func(se *nodev1.Session) {
		se.Parent, se.Attention = &nodev1.SessionParent{NodeId: "mac-mini", Session: "sessions/s2"}, true
	})
	r.nothing()
	if len(r.out.counts) != before {
		t.Errorf("counts %v", r.out.counts)
	}
}

func TestStopMadeHereExplainsTheTurnEndingUntilSignOut(t *testing.T) {
	r := open(t)
	MarkInterrupted(key("s2"))
	r.finish("s2")
	r.nothing()
	// Only the completion is explained.
	r.change("s2", setState(running))
	MarkInterrupted(key("s2"))
	r.change("s2", func(se *nodev1.Session) { se.State = failed })
	if !r.tt.HasText("修复时间线滚动 失败了") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	// A reset of the model forgets the stop.
	r.change("s2", setState(running))
	MarkInterrupted(key("s2"))
	r.m.Epoch.Set(r.m.Epoch.Peek() + 1)
	r.tt.Frame()
	r.finish("s2")
	if !r.tt.HasText("修复时间线滚动 已完成") {
		t.Errorf("after the reset: texts %q", r.tt.Texts())
	}
}

func TestChangesWhileNotLiveTellNothing(t *testing.T) {
	r := open(t)
	r.m.Stream.Set(state.Reconnecting)
	r.tt.Frame()
	r.finish("s2")
	r.m.Stream.Set(state.Live)
	r.tt.Frame()
	r.nothing()
	r.change("s2", setState(running))
	r.finish("s2")
	if !r.tt.HasText("修复时间线滚动 已完成") {
		t.Errorf("live again: texts %q", r.tt.Texts())
	}
}

func TestWaitingCountFollowsTheSessions(t *testing.T) {
	r := open(t)
	last := func() int { return r.out.counts[len(r.out.counts)-1] }
	if last() != 1 {
		t.Fatalf("counts %v: s3 waits", r.out.counts)
	}
	r.change("s1", func(se *nodev1.Session) { se.Attention = true })
	if last() != 2 {
		t.Errorf("counts %v after s1 asks", r.out.counts)
	}
	r.change("s3", func(se *nodev1.Session) { se.ArchiveTime = timestamppb.Now() })
	if last() != 1 {
		t.Errorf("counts %v after s3 is archived", r.out.counts)
	}
	r.change("s1", func(se *nodev1.Session) { se.Attention = false })
	if last() != 0 {
		t.Errorf("counts %v after s1 is answered", r.out.counts)
	}
}

func TestShowingTheSessionTakesItsNotificationAway(t *testing.T) {
	r := open(t)
	r.tt.SetWindowActive(false)
	r.finish("s2")
	r.n.Go(nav.SessionOf(key("s2")))
	r.tt.Frame()
	if !slices.Equal(r.out.removed, []string{"mac-mini/sessions/s2"}) {
		t.Errorf("removed %v", r.out.removed)
	}
}

func TestWindowComingBackTakesTheShownSessionsNotificationAway(t *testing.T) {
	r := open(t)
	r.n.Go(nav.SessionOf(key("s2")))
	r.tt.SetWindowActive(false)
	r.tt.Frame()
	r.finish("s2")
	if len(r.out.notes) != 1 || len(r.out.removed) != 0 {
		t.Fatalf("notes %v, removed %v", r.out.notes, r.out.removed)
	}
	r.tt.SetWindowActive(true)
	r.tt.Frame()
	if len(r.out.removed) != 1 {
		t.Errorf("removed %v", r.out.removed)
	}
}

func TestNewNoticeReplacesTheSessionsEarlierNotification(t *testing.T) {
	r := open(t)
	r.tt.SetWindowActive(false)
	r.finish("s2")
	r.change("s2", setState(running))
	r.finish("s2")
	if len(r.out.notes) != 2 || !slices.Equal(r.out.removed, []string{"mac-mini/sessions/s2"}) {
		t.Errorf("notes %v, removed %v", r.out.notes, r.out.removed)
	}
}

func TestAnsweredPromptTakesItsNotificationAway(t *testing.T) {
	r := open(t)
	r.tt.SetWindowActive(false)
	r.change("s1", func(se *nodev1.Session) { se.Attention = true })
	if len(r.out.notes) != 1 {
		t.Fatalf("notes %v", r.out.notes)
	}
	r.change("s1", func(se *nodev1.Session) { se.Attention = false })
	if !slices.Equal(r.out.removed, []string{"mac-mini/sessions/s1"}) {
		t.Errorf("removed %v", r.out.removed)
	}
}

func TestArchivedSessionSaysNothing(t *testing.T) {
	r := open(t)
	r.change("s2", func(se *nodev1.Session) { se.State, se.ArchiveTime = idle, timestamppb.Now() })
	r.nothing()
}

func TestBrowserOffersThePermissionOnceASession(t *testing.T) {
	for _, answer := range []string{"granted", "denied"} {
		store.Use().Session.Remove(permissionPromptKey)
		o := &out{permission: "default", answer: answer, click: map[string]func(){}}
		r := openWith(t, o)
		if !r.tt.HasText("开启浏览器系统通知") {
			t.Fatalf("%s: texts %q", answer, r.tt.Texts())
		}
		if err := r.tt.Click("开启通知"); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"granted": "已开启系统通知", "denied": "浏览器已拒绝通知权限"}[answer]
		if o.requests != 1 || !r.tt.HasText(want) {
			t.Errorf("%s: requests %d, texts %q", answer, o.requests, r.tt.Texts())
		}
		// A window opened in the same browser session is not asked again.
		if again := openWith(t, &out{permission: "default", click: map[string]func(){}}); again.tt.HasText("开启浏览器系统通知") {
			t.Errorf("%s: asked again", answer)
		}
	}
}

func TestWithoutThePermissionThereIsNoSystemNotificationButTheBeep(t *testing.T) {
	r := open(t)
	r.out.permission = "denied"
	r.tt.SetWindowActive(false)
	r.finish("s2")
	if len(r.out.notes) != 0 || len(r.out.beeps) != 1 {
		t.Errorf("notes %v, beeps %v", r.out.notes, r.out.beeps)
	}
}

func TestChangeThatIsNoNoticeMakesNoNodes(t *testing.T) {
	r := open(t)
	before := r.tt.Stats()
	r.change("s2", func(se *nodev1.Session) { se.Title = "改了名" })
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
	r.nothing()
}
