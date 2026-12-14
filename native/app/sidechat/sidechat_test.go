package sidechat

// The side chat pane, as a user sees it (each test is a line):
//
//  1. Default to a static snapshot (TestFirstScreen).
//  2. A running session accepts side questions (TestSideWhileRunning).
//  3. The user can opt out of the snapshot (TestIndependentQuestion).
//  4. A first question makes a session with the session's workspace, agent,
//     model and mode, titled with the question, sends the question and empties the
//     input; the reply shows in the pane (TestFirstQuestionCreatesSession).
//  5. A second question goes to the same session (TestFollowUp).
//  6. Enter sends and Shift+Enter breaks the line; with "mod-enter" Enter breaks
//     the line and Cmd+Enter sends (TestSendKeys).
//  7. The send button waits for text; while the side agent runs it is a stop
//     button, which stops it and takes back a message that held nothing but
//     thinking (TestStopWhileRunning).
//  8. The shared timeline shows tool groups, tasks and replies (TestMessageKinds).
//  9. A running chat shows progress and queued messages (TestThinking).
// 10. Side conversations stay in the host panel (TestSideLink).
// 11. "新建侧栏对话" goes back to the first screen, and the pane forgets the
//     session (TestNewBlank).
// 12. The side session is remembered for this window, and what was typed and
//     not sent stays (TestRemembersSessionAndDraft).
// 13. A quote asked about folds into a chip that opens their list, each leading
//     back to where it was said, removed one by one or all; the question
//     goes with it as quoted text, and the quotes go (TestQuotes).
// 14. Asking about a quote takes the keyboard (TestAskTakesKeyboard).
// 15. What the side session says counts as seen (TestSeen).
// 16. What the side agent asks shows over the input, which joins it, takes
//     its placeholder and answers (TestPromptPanel).
// 17. A message that changes changes its own row, and makes nothing
//     (TestChangeMakesNothing).
// 18. On a phone the pane shows alone in a sheet (TestPhoneSheet).
// 19. The pane shown again shows the place it had been left scrolled up to
//     (TestScrollPlaceKept).
// 20. The files and images the messages name open as the side session's own
//     worktree names them (TestFilesOpenAsTheSideSessionNamesThem).

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sidechat-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const scope1 = "mac-mini/sessions/s1"

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s2 = state.SessionKey{Node: "mac-mini", Session: "s2"}
)

type rig struct {
	t      *testing.T
	tt     *ui.Tester
	m      *state.App
	act    state.Actions
	ps     *layout.Panes
	nav    *nav.Nav
	st     *store.Store
	set    *settings.Settings
	seen   *seen.Seen
	drafts *composer.Drafts
	// opened are the files the pane's Markdown opened, as the side session
	// they came of and the path; media the images it asked for.
	opened, media []string
}

// newRig is the stage over the sample data with the pane installed, showing
// key's session; bound is the side session it remembers, if any.
func newRig(t *testing.T, key state.SessionKey, w, h float32, bound string) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		r.st = store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			r.st.Local.Remove(k)
		}
		r.st.Session.Remove(sideKey(key.Node + "/sessions/" + key.Session))
		r.st.Session.Remove(sideKey(key.Node+"/sessions/"+key.Session) + ":recent")
		r.st.Session.Remove("trizano:draft:" + draftScope(key.Node+"/sessions/"+key.Session))
		if bound != "" {
			r.st.Session.Set(sideKey(key.Node+"/sessions/"+key.Session), bound)
		}
		r.m, r.nav = state.New(), nav.Use()
		r.act = fixture.NewInstant(r.m)
		r.ps, r.set, r.seen, r.drafts = panes.Use(), settings.Use(), seen.Use(), composer.UseDrafts()
		stage.Keep(r.m, r.act)
		Restore(r.m, r.act)
		Install(Hooks{
			Title: func(se *state.Session, _ func()) { ui.Text(func() string { return se.Info.Get().GetTitle() }) },
			Composer: func(m *state.App, act state.Actions, key state.SessionKey, h timeline.Hooks) {
				end := timeline.EndOf(key)
				slots := composer.Around(m, act, composer.AroundHooks{})
				slots.Above = func(se *state.Session) { timeline.DockIn(m, se, h.SideScope, timeline.Reassign{}) }
				composer.View(m, act, key, slots, composer.Hooks{
					SideScope: h.SideScope, Away: end.Away.Get, ToEnd: func() { end.ToEnd() },
				})
			},
			Timeline: func(_ panes.Props, side state.SessionKey) timeline.Hooks {
				return timeline.Hooks{
					OpenFile:   func(path string, _ int) { r.opened = append(r.opened, side.Session+":"+path) },
					RunCommand: func(string, bool) {},
					Media:      func(path string, _ bool) string { r.media = append(r.media, side.Session+":"+path); return "" },
				}
			},
		})
		hooks := stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{Away: func() bool { return true }, Open: func() bool { return false }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
				Pill:    func(*state.Session) {},
				OpenURL: func(panes.Props, string) {},
			},
			Header:     func(state.SessionKey, *stage.Pane, func()) { ui.Text("头部") },
			Timeline:   func(state.SessionKey) { ui.Text("时间线").Style(s.Grow(1)) },
			Composer:   func(state.SessionKey) {},
			NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
		}
		r.nav.View(func() { stage.View(r.m, r.act, hooks) })
		r.nav.Go(nav.SessionOf(key))
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	// What an earlier test left unsent is gone.
	r.drafts.Update(draftScope(key.Node+"/sessions/"+key.Session), func(composer.Draft) composer.Draft { return composer.Draft{} })
	annotations.Clear(draftScope(key.Node + "/sessions/" + key.Session))
	annotations.Clear(scope1)
	r.set.SendShortcut.Set(settings.SendOnEnter)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		// The fixture reuses session ids while the process keeps its draft store.
		for _, se := range r.m.Nodes.Peek()[0].Sessions.Peek() {
			scope := se.Key.Node + "/sessions/" + se.Key.Session
			r.drafts.Update(scope, func(composer.Draft) composer.Draft { return composer.Draft{} })
			annotations.Clear(scope)
		}
		r.tt.Close()
	})
	r.tt.Frame()
	return r
}

func (r *rig) show() {
	r.ps.Open(scope1, layout.Sidechat)
	r.tt.Frame()
	r.tt.Frame()
}

// placeholder checks what the input asks for.
func (r *rig) placeholder(want string) {
	r.t.Helper()
	if !r.has(want) {
		r.t.Errorf("want placeholder %q in %q", want, r.tt.Texts())
	}
}

func (r *rig) has(text string) bool { return r.tt.HasText(text) }

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

// ask types a question and sends it with Enter.
func (r *rig) ask(text string) {
	r.t.Helper()
	r.click("侧栏输入")
	r.tt.Type(text)
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Frame()
}

// side is the session the pane made, with the title ending in suffix.
func (r *rig) side(suffix string) *state.Session {
	for _, se := range r.m.Nodes.Peek()[0].Sessions.Peek() {
		if strings.HasSuffix(se.Info.Peek().GetTitle(), suffix) {
			return se
		}
	}
	return nil
}

func TestFirstScreen(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.placeholder("接着主会话提问…")
	if _, ok := r.tt.AccessNamed("带上主会话快照"); !ok || r.has("在主视图打开") {
		t.Fatalf("first screen: %q", r.tt.Texts())
	}
}

func TestSideWhileRunning(t *testing.T) {
	r := newRig(t, s2, 1400, 800, "")
	r.ps.Open("mac-mini/sessions/s2", layout.Sidechat)
	r.tt.Frame()
	r.ask("主会话在做什么")
	se := r.side("主会话在做什么")
	if se == nil || se.Info.Peek().GetSideSessionOf() != "sessions/s2" || se.Info.Peek().GetHandoff() == nil {
		t.Fatal("missing snapshot of running host")
	}
}

func TestIndependentQuestion(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.click("带上主会话快照")
	r.placeholder("输入独立问题…")
	r.ask("独立问题")
	se := r.side("独立问题")
	if se == nil || se.Info.Peek().GetSideSessionOf() != "sessions/s1" || se.Info.Peek().GetHandoff() != nil {
		t.Fatal("independent question lost its owner or received a snapshot")
	}
	r.click("新建侧栏对话")
	r.placeholder("接着主会话提问…")
}

func TestFirstQuestionCreatesSession(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.ask("这个函数是做什么的？")
	se := r.side("这个函数是做什么的？")
	if se == nil {
		t.Fatal("no session made")
	}
	info := se.Info.Peek()
	if !slices.Equal(info.GetKnowledgePins(), r.m.Session(s1).Info.Peek().GetKnowledgePins()) {
		t.Fatalf("side session pins = %v, host pins = %v", info.GetKnowledgePins(), r.m.Session(s1).Info.Peek().GetKnowledgePins())
	}
	if info.GetWorkspace() != "workspaces/trizano" || info.GetAgent() != "claude" || info.GetTitle() != "这个函数是做什么的？" {
		t.Errorf("session %+v", info)
	}
	if !r.has("这个函数是做什么的？") || !r.has("收到。下面是一个") {
		t.Errorf("the question and the reply show: %q", r.tt.Texts())
	}
	if r.tt.Focused("侧栏输入") && r.has("这个函数是做什么的？") {
		a, _ := r.tt.AccessNamed("侧栏输入")
		if a.Value != "" {
			t.Errorf("the input keeps %q", a.Value)
		}
	}
}

func TestFollowUp(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.ask("第一问")
	before := len(r.m.Nodes.Peek()[0].Sessions.Peek())
	r.ask("第二问")
	if got := len(r.m.Nodes.Peek()[0].Sessions.Peek()); got != before {
		t.Errorf("a second question made a session: %d sessions, was %d", got, before)
	}
	if !r.has("第二问") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.placeholder("继续对话")
}

func TestSendKeys(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.click("侧栏输入")
	r.tt.Type("第一行")
	r.tt.Key(ui.Shift, ui.KeyEnter)
	r.tt.Type("第二行")
	if r.side("第二行") != nil {
		t.Fatal("Shift+Enter sent")
	}
	r.set.SendShortcut.Set(settings.SendOnModEnter)
	r.tt.Key(0, ui.KeyEnter)
	if r.side("第二行") != nil {
		t.Fatal("Enter sent with mod-enter")
	}
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	r.tt.Frame()
	if r.side("第二行") == nil {
		t.Error("Cmd+Enter did not send")
	}
}

func TestStopWhileRunning(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "s2")
	r.show()
	// s2 is running: the button stops it, and its message that held only
	// thinking comes back to the input.
	if a, ok := r.tt.AccessNamed("停止侧栏对话"); !ok || a.Disabled {
		t.Fatalf("no stop button: %q", r.tt.Texts())
	}
	fixture.WithdrawOnInterrupt(r.act, "收回来的话")
	r.click("停止侧栏对话")
	if a, ok := r.tt.AccessNamed("发送"); !ok || a.Disabled {
		t.Errorf("after stopping, a send button with text to send: %q", r.tt.Texts())
	}
	if a, _ := r.tt.AccessNamed("侧栏输入"); a.Value != "收回来的话" {
		t.Errorf("the input holds %q", a.Value)
	}
}

func TestSendWaitsForText(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	if a, ok := r.tt.AccessNamed("发送"); !ok || !a.Disabled {
		t.Fatalf("send with nothing to send: %+v", a)
	}
	r.click("侧栏输入")
	r.tt.Type("你好")
	if a, _ := r.tt.AccessNamed("发送"); a.Disabled {
		t.Error("send waits with text to send")
	}
	r.click("发送")
	if r.side("你好") == nil {
		t.Error("the button did not send")
	}
}

func TestMessageKinds(t *testing.T) {
	// s3 holds a message, tool calls, a reply and a question waiting.
	r := newRig(t, s1, 1400, 1600, "s3")
	r.show()
	for _, text := range []string{"把时间线换成原生列表，然后跑一下测试。", "探索了 timeline.go", "运行了 go test ./...", "周报用哪种格式？", "示例回复", "本轮步骤", "跑测试", "引用到主会话"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	r.act.Answer(state.SessionKey{Node: "mac-mini", Session: "s3"}, lastPrompt(r.m), state.Answer{Option: "skip"})
	r.tt.Frame()
	if !r.has("未回答问题") {
		t.Errorf("an answered prompt: %q", r.tt.Texts())
	}
}

func lastPrompt(m *state.App) string {
	id := ""
	for _, it := range m.Timeline(state.SessionKey{Node: "mac-mini", Session: "s3"}).Items.Peek() {
		if it.Value.Peek().GetPrompt() != nil {
			id = it.ID
		}
	}
	return id
}

func TestThinking(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "s2")
	r.show()
	if !r.has("正在规划下一步") || !r.has("排队中") || !r.has("立即插话") {
		t.Fatalf("no thinking line: %q", r.tt.Texts())
	}
	tl := r.m.Timeline(state.SessionKey{Node: "mac-mini", Session: "s2"})
	ask := &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_QUESTION, State: nodev1.PromptState_PROMPT_STATE_PENDING, Title: "智能体有问题",
		Questions: []*nodev1.PromptQuestion{{Question: "要继续吗？"}}}
	tl.Items.Set(append(slices.Clone(tl.Items.Peek()), state.NewItem(&nodev1.Item{Id: "ask", Body: &nodev1.Item_Prompt{Prompt: ask}})))
	r.tt.Frame()
	if !r.has("要继续吗？") {
		t.Error("the pending question did not replace the queue input")
	}
}

func TestSideLink(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.ask("从链接回到侧栏")
	side := r.side("从链接回到侧栏")
	r.click("新建侧栏对话")
	r.ps.Close(scope1, layout.Sidechat)
	r.nav.Go(nav.SessionOf(side.Key))
	r.tt.Frame()
	r.tt.Frame()
	if r.nav.Current().String() != "/s/mac-mini/s1" || !r.ps.IsShown(scope1, layout.Sidechat) || r.ps.SideSession(scope1) != side.Info.Peek().GetName() {
		t.Fatalf("side link opened %s, binding %q", r.nav.Current(), r.ps.SideSession(scope1))
	}
}

func TestNewBlank(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "s3")
	r.show()
	r.click("新建侧栏对话")
	if !r.has("接着主会话提问…") || r.has("在主视图打开") {
		t.Errorf("after a blank one: %q", r.tt.Texts())
	}
	if _, ok := r.st.Session.Get(sideKey(scope1)); ok {
		t.Error("the session is still remembered")
	}
}

func TestRemembersSessionAndDraft(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.ask("记住我")
	r.click("侧栏输入")
	r.tt.Type("还没发的话")
	r.ps.Close(scope1, layout.Sidechat)
	r.tt.Frame()
	r.show()
	if !r.has("记住我") {
		t.Errorf("the side session is forgotten: %q", r.tt.Texts())
	}
	if a, _ := r.tt.AccessNamed("侧栏输入"); a.Value != "还没发的话" {
		t.Errorf("the draft is %q", a.Value)
	}
}

func TestQuotes(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	Ask(r.m, r.ps, scope1, "item-1", "第一段引用")
	Ask(r.m, r.ps, scope1, "item-2", "第二段\n引用")
	r.tt.Frame()
	if !r.has("2 个已选文本片段") {
		t.Fatalf("the chip: %q", r.tt.Texts())
	}
	r.placeholder("就所选片段提问…")
	r.click("已选文本片段")
	if !r.has("第二段 引用") {
		t.Fatalf("the list: %q", r.tt.Texts())
	}
	r.click("第一段引用")
	if j, ok := r.ps.TimelineJump(scope1); !ok || j.ItemID != "item-1" {
		t.Errorf("jump %+v %v", j, ok)
	}
	r.tt.Click("移除片段")
	r.tt.Frame()
	if !r.has("1 个已选文本片段") {
		t.Fatalf("after removing one: %q", r.tt.Texts())
	}
	r.ask("它们说了什么？")
	se := r.side("它们说了什么？")
	if se == nil {
		t.Fatal("no session made")
	}
	var sent string
	for _, it := range r.m.Timeline(se.Key).Items.Peek() {
		if u := it.Value.Peek().GetUser(); u != nil {
			sent = u.GetText()
		}
	}
	if sent != "[引用]\n> 第二段\n> 引用\n\n它们说了什么？" {
		t.Errorf("sent %q", sent)
	}
	if r.has("个已选文本片段") {
		t.Error("the quotes stay after the question went")
	}
	Ask(r.m, r.ps, scope1, "item-3", "又一段")
	r.tt.Frame()
	r.click("移除引用 #1")
	if r.has("又一段") {
		t.Error("removing all leaves some")
	}
}

func TestAskTakesKeyboard(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "")
	r.show()
	r.ps.Close(scope1, layout.Sidechat)
	Ask(r.m, r.ps, scope1, "item-1", "引用")
	r.tt.Frame()
	r.tt.Frame()
	if !r.tt.Focused("侧栏输入") {
		t.Error("the input has no keyboard")
	}
	if r.ps.View(scope1).Asked != "" {
		t.Error("the pane asked for stays asked for")
	}
}

func TestSeen(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "s3")
	se := r.m.Session(state.SessionKey{Node: "mac-mini", Session: "s3"})
	r.tt.Frame()
	r.seen.Mark(se.Key, 0)
	r.show()
	if r.seen.Unseen(se) {
		t.Error("what shows in the side chat is unseen")
	}
}

func TestPromptPanel(t *testing.T) {
	// s3 waits on a question, which the panel over the input asks.
	r := newRig(t, s1, 1400, 800, "s3")
	r.show()
	if !r.has("周报用哪种格式？") {
		t.Fatalf("no panel: %q", r.tt.Texts())
	}
	r.placeholder("选一个，或者直接写你的回答")
	r.click("表格")
	r.click("提交")
	if r.has("提交") || !r.has("已回答问题") {
		t.Errorf("after the answer: %q", r.tt.Texts())
	}
	r.placeholder("继续对话")
}

func TestScrollPlaceKept(t *testing.T) {
	r := newRig(t, s1, 1400, 600, "s3")
	tl := r.m.Timeline(state.SessionKey{Node: "mac-mini", Session: "s3"})
	var more []*state.Item
	for i := range 40 {
		more = append(more, state.NewItem(&nodev1.Item{Id: fmt.Sprintf("m%d", i), Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: fmt.Sprintf("第 %d 条", i)}}}))
	}
	r.show()
	tl.Items.Set(append(slices.Clone(tl.Items.Peek()), more...))
	r.tt.Frame()
	r.tt.Wheel(ui.Point{X: 1250, Y: 300}, 0, -700, true, 0)
	r.tt.Frame()
	// The message at the top of the list, under the pane's header.
	var top string
	var at ui.Rect
	for _, text := range r.tt.Texts() {
		if rc, ok := r.tt.Find(text); ok && strings.HasPrefix(text, "第 ") && rc.Y >= 90 && (top == "" || rc.Y < at.Y) {
			top, at = text, rc
		}
	}
	if top == "" || top == "第 39 条" {
		t.Fatalf("scrolled to %q", top)
	}
	r.ps.Close(scope1, layout.Sidechat)
	r.tt.Advance(panes.RetainFor + time.Second)
	r.show()
	// The row is back at the top, within a row's height of where it was.
	if rc, ok := r.tt.Find(top); !ok || rc.Y < at.Y-30 || rc.Y > at.Y+30 {
		t.Errorf("%q was at %v, now %v", top, at, rc)
	}
}

func TestFilesOpenAsTheSideSessionNamesThem(t *testing.T) {
	r := newRig(t, s1, 1400, 800, "s3")
	tl := r.m.Timeline(state.SessionKey{Node: "mac-mini", Session: "s3"})
	reply := "改了 [main.go](src/main.go)，见 ![图](shot.png)"
	r.show()
	tl.Items.Set(append(slices.Clone(tl.Items.Peek()), state.NewItem(&nodev1.Item{Id: "ref", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: reply}}})))
	r.tt.Frame()
	line, ok := r.tt.Find("改了 main.go，见 [图]")
	if !ok {
		t.Fatalf("no reply: %q", r.tt.Texts())
	}
	// The link is the text's second word, after the two characters and a space.
	r.tt.ClickAt(ui.Point{X: line.X + 50, Y: line.Y + line.H/2})
	r.tt.Frame()
	if !slices.Equal(r.opened, []string{"s3:src/main.go"}) || len(r.media) == 0 || slices.ContainsFunc(r.media, func(m string) bool { return !strings.HasPrefix(m, "s3:") }) {
		t.Errorf("opened %q, media %q", r.opened, r.media)
	}
}

func TestChangeMakesNothing(t *testing.T) {
	r := newRig(t, s1, 1400, 1600, "s3")
	r.show()
	r.click("探索了 timeline.go、1 次搜索")
	var call *state.Item
	for _, it := range r.m.Timeline(state.SessionKey{Node: "mac-mini", Session: "s3"}).Items.Peek() {
		if it.Value.Peek().GetTool().GetName() == "Grep" {
			call = it
		}
	}
	before := r.tt.Stats()
	changed := proto.Clone(call.Value.Peek()).(*nodev1.Item)
	changed.GetTool().Title = "换了名字的搜索"
	call.Value.Set(changed)
	r.tt.Frame()
	if !r.has("换了名字的搜索") {
		t.Fatalf("the line did not change: %q", r.tt.Texts())
	}
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a line changed and %d nodes were made", made)
	}
}

func TestPhoneSheet(t *testing.T) {
	r := newRig(t, s1, 390, 800, "")
	r.show()
	if !r.has("返回") || !r.has("接着主会话提问…") {
		t.Errorf("the sheet: %q", r.tt.Texts())
	}
}

func TestSideHistoryIsolatesDraftsAndQuotes(t *testing.T) {
	r := newRig(t, s1, 1400, 1000, "")
	r.show()
	r.ask("第一段对话")
	r.click("侧栏输入")
	r.tt.Type("稍后追问")
	r.click("引用到主会话")
	if quotes := annotations.Of(scope1).Peek(); len(quotes) != 1 || quotes[0].Source != "mac-mini/"+r.side("第一段对话").Info.Peek().GetName() {
		t.Fatalf("wrong quote origin: %+v", quotes)
	}
	r.click("新建侧栏对话")
	if input, _ := r.tt.AccessNamed("侧栏输入"); input.Value != "" {
		t.Errorf("blank draft inherited %q", input.Value)
	}
	r.click("侧栏输入")
	r.tt.Type("未发送的新问题")
	r.click("最近的侧栏对话")
	r.click("第一段对话")
	if input, _ := r.tt.AccessNamed("侧栏输入"); input.Value != "稍后追问" {
		t.Errorf("saved draft: %q", input.Value)
	}
	r.click("新建侧栏对话")
	if input, _ := r.tt.AccessNamed("侧栏输入"); input.Value != "未发送的新问题" {
		t.Errorf("lost new chat draft: %q", input.Value)
	}
}
