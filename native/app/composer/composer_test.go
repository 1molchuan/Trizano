package composer

// What the composer does, as the web's does it:
//
//  1. Enter sends the text trimmed and empties the input; Shift+Enter breaks
//     the line; nothing but space is not sent.                    TestEnterSends
//  2. With the setting "mod-enter", Enter breaks the line and Ctrl/⌘+Enter
//     sends, at once as the setting changes.                      TestModEnterSetting
//  3. In a narrow window Enter breaks the line; the button sends.  TestNarrowWindow
//  4. Enter while an input method composes confirms, and sends nothing.
//     TestEnterWhileComposing
//  5. # lists the agents and sessions over the input, as wide as it; typing
//     filters, the arrows move, Enter puts the chip in the text and does not
//     send; the text sent holds the link.                         TestHashMenu
//  6. Escape closes the menu for its word, the text and the focus kept;
//     typing on in the word keeps it closed, a new word opens it. TestEscapeClosesMenu
//  7. / at the start lists the session's commands and the skills; a click
//     puts "/name " in, the focus kept; / later in the text lists none.
//     TestSlashMenu
//  8. @ lists the workspace's files a moment after the word stops; Enter puts
//     the path in, plain.                                         TestAtMenu
//  9. Copying writes the raw text, links as written; pasting makes them chips
//     again; the context menu has cut, copy and paste.            TestClipboard
// 10. The editor's format keys run the window's commands and format nothing.
//     TestFormatKeys
// 11. While the agent works, Enter queues the message and Alt+Enter steers
//     the turn.                                                   TestRunningQueuesAndSteers
// 12. The stop button shows while the agent works and nothing is typed; it
//     stops the turn and takes back a message withdrawn.          TestStopButton
// 13. Escape in the input stops the turn at once; outside it a first press
//     says to press again, the second stops; in an idle input it keeps the
//     focus.                                                      TestEscapeStops
// 14. A send that fails keeps the text and says why.             TestFailedSend
// 15. The queued messages show over the input: editing takes one back into
//     the input, removing drops it, steering sends it now; the others' rows
//     stay as they were.                                          TestQueuedMessages
// 16. Each session keeps its draft as another is shown, and stores it.
//     TestDraftsPerSession
// 17. Files dropped in show uploading, then their name and size, and go with
//     the message; one removed goes.                              TestDroppedFiles
// 18. A file that fails to upload goes, with a toast.            TestFailedUpload
// 19. An image pasted is attached.                                TestPastedImage
// 20. A session or a file dragged in puts its reference at the caret.
//     TestDraggedReferences
// 21. ⌘⇧S sets the text aside; the stash lists it, and a click takes it
//     back; an empty stash says how to fill it.                   TestStash
// 22. The input is two lines high empty, grows with its lines, and stops at
//     208.                                                        TestHeight
// 23. The placeholder says what Enter does as the session runs or not, and
//     goes as text comes.                                         TestPlaceholder
// 24. While an input method composes in the empty input, the placeholder
//     makes way for it, and comes back as the composition goes empty.
//     TestPlaceholderMakesWayForComposing
// 25. A finger scrolling long text leaves the caret where it was.
//     TestFingerScroll
// 26. An attached image opens large, until its close button.
//     TestAttachedImageOpensLarge

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "composer-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s2 = state.SessionKey{Node: "mac-mini", Session: "s2"}
)

// recorder remembers what the composer asked of the session's node, and
// answers through the fixture, but as told: sends fail with failSend,
// stops withdraw withdrawn, and while hold the calls wait for release.
type recorder struct {
	state.Actions
	sent       []*nodev1.SendMessageRequest
	interrupts []*nodev1.InterruptRequest
	failSend   error
	withdrawn  *nodev1.UserMessage
	hold       bool
	held       []func()
}

func (r *recorder) Node(id string) *state.NodeClients {
	n := r.Actions.Node(id)
	n.Sessions = recorded{n.Sessions, r}
	return n
}

func (r *recorder) Scope() state.Scope { return heldScope{r.Actions.Scope(), r} }

func (r *recorder) release() {
	held := r.held
	r.held, r.hold = nil, false
	for _, call := range held {
		call()
	}
}

type heldScope struct {
	state.Scope
	r *recorder
}

func (s heldScope) Do(fn func(context.Context) error, done func(error)) func() {
	if !s.r.hold {
		return s.Scope.Do(fn, done)
	}
	s.r.held = append(s.r.held, func() { s.Scope.Do(fn, done) })
	return func() {}
}

type recorded struct {
	nodev1connect.SessionServiceClient
	r *recorder
}

func (s recorded) SendMessage(ctx context.Context, req *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	s.r.sent = append(s.r.sent, req)
	if s.r.failSend != nil {
		return nil, s.r.failSend
	}
	return s.SessionServiceClient.SendMessage(ctx, req)
}

func (s recorded) Interrupt(ctx context.Context, req *nodev1.InterruptRequest) (*nodev1.InterruptResponse, error) {
	s.r.interrupts = append(s.r.interrupts, req)
	res, err := s.SessionServiceClient.Interrupt(ctx, req)
	res.WithdrawnMessage = s.r.withdrawn
	return res, err
}

type harness struct {
	tt     *ui.Tester
	m      *state.App
	rec    *recorder
	key    *ui.Signal[state.SessionKey]
	drafts *Drafts
	set    *settings.Settings
	st     *store.Store
}

// setup shows the composer of the session key holds, s1 at first, made
// anew as it changes, at the foot of a window w wide, with extra made over
// it; the drafts and the stash start empty.
func setup(t *testing.T, w float32, extra func()) *harness {
	h := &harness{m: state.New(), rec: &recorder{}, key: ui.NewSignal(s1)}
	h.tt = ui.NewTester(func() {
		theme.Use()
		h.set = settings.Use()
		st := store.Use()
		h.st = st
		h.drafts = NewDrafts(new(store.Memory))
		drafts[st] = h.drafts
		delete(stashes, st)
		st.Local.Remove(stashKey)
		h.rec.Actions = fixture.NewInstant(h.m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
			if extra != nil {
				extra()
			}
			ui.DynamicOn(h.key.Get, func(k state.SessionKey) { View(h.m, h.rec, k, Slots{}, Hooks{Away: func() bool { return false }}) })
		})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, 700)
	h.tt.SetLocale(theme.Locale)
	t.Cleanup(h.tt.Close)
	return h
}

// show shows the composer of key.
func (h *harness) show(key state.SessionKey) {
	h.key.Set(key)
	h.tt.Frame()
}

// text is the raw text of the draft shown.
func (h *harness) text() string {
	return h.drafts.Of(scopeOf(h.key.Peek().Node, h.key.Peek().Session)).Text
}

func (h *harness) attachments() []*Attachment {
	return h.drafts.Of(scopeOf(h.key.Peek().Node, h.key.Peek().Session)).Attachments
}

func (h *harness) focus(t *testing.T) {
	t.Helper()
	if err := h.tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) field() ui.AccessInfo {
	a, _ := h.tt.AccessByRole(ui.RoleTextField, "消息")
	return a
}

func (h *harness) center() ui.Point {
	b := h.field().Bounds
	return ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

func (h *harness) sent() []string {
	var out []string
	for _, r := range h.rec.sent {
		out = append(out, r.GetText())
	}
	return out
}

// queued is the texts of the session's queue.
func (h *harness) queued(key state.SessionKey) []string {
	var out []string
	for _, q := range h.m.Session(key).Info.Peek().GetQueuedMessages() {
		out = append(out, q.GetText())
	}
	return out
}

func (h *harness) menu(name string) (ui.AccessInfo, bool) {
	// A list box is a list to the platforms.
	return h.tt.AccessByRole(ui.RoleList, name)
}

func TestEnterSends(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("  你好")
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.tt.Key(ui.Shift, ui.KeyEnter)
	h.tt.Type("第二行  ")
	if len(h.sent()) != 0 || h.text() != "  你好\n\n第二行  " {
		t.Fatalf("sent %q, text %q", h.sent(), h.text())
	}
	h.tt.Key(0, ui.KeyEnter)
	if !slices.Equal(h.sent(), []string{"你好\n\n第二行"}) || h.text() != "" {
		t.Fatalf("sent %q, text %q", h.sent(), h.text())
	}
	h.tt.Type("  ")
	h.tt.Key(0, ui.KeyEnter)
	if len(h.sent()) != 1 {
		t.Fatalf("blank text was sent: %q", h.sent())
	}
}

func TestModEnterSetting(t *testing.T) {
	h := setup(t, 800, nil)
	h.set.SendShortcut.Set(settings.SendOnModEnter)
	t.Cleanup(func() { h.set.SendShortcut.Set(settings.SendOnEnter) })
	h.focus(t)
	h.tt.Type("一")
	h.tt.Key(0, ui.KeyEnter)
	if len(h.sent()) != 0 || h.text() != "一\n" {
		t.Fatalf("Enter: sent %q, text %q", h.sent(), h.text())
	}
	h.tt.Key(ui.Cmd, ui.KeyEnter)
	if !slices.Equal(h.sent(), []string{"一"}) {
		t.Fatalf("mod+Enter: sent %q", h.sent())
	}
	h.set.SendShortcut.Set(settings.SendOnEnter)
	h.tt.Type("二")
	h.tt.Key(0, ui.KeyEnter)
	if !slices.Equal(h.sent(), []string{"一", "二"}) {
		t.Fatalf("the setting changed back: sent %q", h.sent())
	}
}

func TestNarrowWindow(t *testing.T) {
	h := setup(t, 390, nil)
	h.focus(t)
	h.tt.Type("一")
	h.tt.Key(0, ui.KeyEnter)
	if len(h.sent()) != 0 || h.text() != "一\n" {
		t.Fatalf("sent %q, text %q", h.sent(), h.text())
	}
	if err := h.tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.sent(), []string{"一"}) {
		t.Fatalf("sent %q", h.sent())
	}
}

func TestEnterWhileComposing(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Compose("nihao", 5)
	h.tt.Key(0, ui.KeyEnter)
	if len(h.sent()) != 0 {
		t.Fatalf("sent %q while composing", h.sent())
	}
	h.tt.Type("你好")
	h.tt.Key(0, ui.KeyEnter)
	if !slices.Equal(h.sent(), []string{"你好"}) {
		t.Fatalf("sent %q after the candidate was committed", h.sent())
	}
}

func TestHashMenu(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("让#co")
	menu, ok := h.menu("委派智能体与引用会话")
	field := h.field().Bounds
	if !ok || menu.Bounds.Y+menu.Bounds.H > field.Y || menu.Bounds.W < field.W {
		t.Fatalf("menu %+v over the field %+v", menu.Bounds, field)
	}
	// Claude Code first, its title has "co"; then Codex.
	h.tt.Key(0, ui.KeyDown)
	h.tt.Key(0, ui.KeyEnter)
	if want := "让[#Codex](trizano-delegate://local-self/codex) "; h.text() != want || len(h.sent()) != 0 {
		t.Fatalf("text %q, sent %q", h.text(), h.sent())
	}
	if _, ok := h.menu("委派智能体与引用会话"); ok {
		t.Fatal("the menu stays open")
	}
	h.tt.Type("看看")
	h.tt.Key(0, ui.KeyEnter)
	if !slices.Equal(h.sent(), []string{"让[#Codex](trizano-delegate://local-self/codex) 看看"}) {
		t.Fatalf("sent %q", h.sent())
	}
}

func TestEscapeClosesMenu(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("#cl")
	h.tt.Key(0, ui.KeyEscape)
	if _, ok := h.menu("委派智能体与引用会话"); ok || h.text() != "#cl" || !h.tt.Focused("消息") {
		t.Fatalf("menu open %v, text %q, focused %v", ok, h.text(), h.tt.Focused("消息"))
	}
	h.tt.Type("a")
	if _, ok := h.menu("委派智能体与引用会话"); ok {
		t.Fatal("the menu opened again in the word it was closed in")
	}
	h.tt.Type(" #")
	if _, ok := h.menu("委派智能体与引用会话"); !ok {
		t.Fatal("a new word opens no menu")
	}
}

func TestSlashMenu(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("/")
	if _, ok := h.menu("命令"); !ok || !h.tt.HasText("/compact") || !h.tt.HasText("[全局 Skill] 委派子任务给其他智能体") {
		t.Fatalf("menu %v, texts %q", ok, h.tt.Texts())
	}
	if err := h.tt.Click("/review"); err != nil {
		t.Fatal(err)
	}
	if h.text() != "/review " || !h.tt.Focused("消息") {
		t.Fatalf("text %q, focused %v", h.text(), h.tt.Focused("消息"))
	}
	h.tt.Type("看 /")
	if _, ok := h.menu("命令"); ok {
		t.Fatal("/ later in the text lists the commands")
	}
}

func TestAtMenu(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("看 @comp")
	h.tt.Advance(100 * time.Millisecond)
	if _, ok := h.menu("文件"); !ok || !h.tt.HasText("web/src/components/FilePicker.tsx") {
		t.Fatalf("menu %v, texts %q", ok, h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEnter)
	if h.text() != "看 @web/src/components/FilePicker.tsx " {
		t.Fatalf("text %q", h.text())
	}
}

func TestClipboard(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	link := "看 [@修复时间线滚动](trizano-session://mac-mini/sessions/s2) 吧"
	h.tt.SetClipboard(link)
	h.tt.Key(ui.Cmd, ui.KeyV)
	if h.text() != link || strings.Contains(h.field().Value, "trizano-session") {
		t.Fatalf("pasted %q, the field shows %q", h.text(), h.field().Value)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Key(ui.Cmd, ui.KeyX)
	if h.tt.Clipboard() != link || h.text() != "" {
		t.Fatalf("cut %q, left %q", h.tt.Clipboard(), h.text())
	}
	h.tt.Command("paste")
	if h.text() != link {
		t.Fatalf("pasted by the menu %q", h.text())
	}
	if err := h.tt.RightClick("消息"); err != nil {
		t.Fatal(err)
	}
	if m := h.tt.Menu(); !slices.Contains(m, "剪切") || !slices.Contains(m, "复制") || !slices.Contains(m, "粘贴") {
		t.Fatalf("context menu %q", m)
	}
}

func TestFormatKeys(t *testing.T) {
	toggled := 0
	h := setup(t, 800, func() { keys.Handle(keys.SidebarToggle, func() { toggled++ }) })
	h.focus(t)
	h.tt.Type("粗体")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Key(ui.Cmd, ui.KeyB)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyX)
	if toggled != 1 || h.text() != "粗体" {
		t.Fatalf("sidebar toggled %d times, text %q", toggled, h.text())
	}
	// Typing over the selection: nothing was formatted.
	h.tt.Type("细")
	if h.text() != "细" {
		t.Fatalf("text %q", h.text())
	}
}

func TestRunningQueuesAndSteers(t *testing.T) {
	h := setup(t, 800, nil)
	h.show(s2)
	h.focus(t)
	h.tt.Type("再加一条")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if len(h.rec.sent) != 1 || h.rec.sent[0].GetMode() != nodev1.SendMode_SEND_MODE_QUEUE || !h.tt.HasText("再加一条") || h.text() != "" {
		t.Fatalf("sent %v, texts %q", h.rec.sent, h.tt.Texts())
	}
	h.tt.Type("马上改")
	h.tt.Key(ui.Alt, ui.KeyEnter)
	if len(h.rec.sent) != 2 || h.rec.sent[1].GetMode() != nodev1.SendMode_SEND_MODE_STEER || h.rec.sent[1].GetText() != "马上改" {
		t.Fatalf("sent %v", h.rec.sent)
	}
}

func TestStopButton(t *testing.T) {
	h := setup(t, 800, nil)
	if _, ok := h.tt.Find("停止"); ok {
		t.Fatal("stop shows on an idle session")
	}
	h.show(s2)
	h.rec.withdrawn = &nodev1.UserMessage{Text: "撤回的提问"}
	if err := h.tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	if len(h.rec.interrupts) != 1 || !h.rec.interrupts[0].GetWithdrawIfOnlyThinking() || h.text() != "撤回的提问" {
		t.Fatalf("interrupts %v, text %q", h.rec.interrupts, h.text())
	}
}

func TestEscapeStops(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Key(0, ui.KeyEscape)
	if !h.tt.Focused("消息") {
		t.Fatal("Escape in an idle input took the focus away")
	}
	h.show(s2)
	// The harness's DynamicOn keeps the focus in the composer made anew,
	// as the app's session pages do not: a press beside it takes it away.
	h.tt.ClickAt(ui.Point{X: 4, Y: 4})
	h.tt.Key(0, ui.KeyEscape)
	if len(h.rec.interrupts) != 0 || !h.tt.HasText("再按一次 Esc 停止当前回复") {
		t.Fatalf("a first Escape outside the input: interrupts %d, texts %q", len(h.rec.interrupts), h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEscape)
	if len(h.rec.interrupts) != 1 {
		t.Fatalf("the second Escape: interrupts %d", len(h.rec.interrupts))
	}
	// Running again, Escape in the input stops it at once.
	h.show(s1)
	h.show(s2)
	h.m.Nodes.Peek()[0].PutSession(withState(h.m.Session(s2).Info.Peek(), nodev1.SessionState_SESSION_STATE_RUNNING))
	h.tt.Frame()
	h.focus(t)
	h.tt.Key(0, ui.KeyEscape)
	if len(h.rec.interrupts) != 2 {
		t.Fatalf("Escape in the input: interrupts %d", len(h.rec.interrupts))
	}
}

// withState is a session in another state, newer.
func withState(info *nodev1.Session, st nodev1.SessionState) *nodev1.Session {
	c := proto.Clone(info).(*nodev1.Session)
	c.State, c.UpdateTime = st, timestamppb.New(info.GetUpdateTime().AsTime().Add(time.Second))
	return c
}

func TestFailedSend(t *testing.T) {
	h := setup(t, 800, nil)
	h.rec.failSend = connect.NewError(connect.CodeUnavailable, "节点离线")
	h.focus(t)
	h.tt.Type("别丢")
	h.tt.Key(0, ui.KeyEnter)
	if len(h.rec.sent) != 1 || h.text() != "别丢" || !h.tt.HasText("发送失败") || !h.tt.HasText("节点离线") {
		t.Fatalf("sent %d, text %q, texts %q", len(h.rec.sent), h.text(), h.tt.Texts())
	}
}

func TestQueuedMessages(t *testing.T) {
	h := setup(t, 800, nil)
	h.show(s2)
	if !h.tt.HasText("排队中") || !h.tt.HasText("Claude Code") || !h.tt.HasText("日志.txt") {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	// The first goes; the row of the other stays.
	before := h.tt.Stats()
	if err := h.tt.Click("移出队列"); err != nil {
		t.Fatal(err)
	}
	if q := h.queued(s2); len(q) != 1 || q[0] != "" || h.tt.Stats().Made != before.Made {
		t.Fatalf("queue %q, made %d", q, h.tt.Stats().Made-before.Made)
	}
	// The one left, of an attachment alone, comes back to the input.
	if err := h.tt.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	if len(h.queued(s2)) != 0 || len(h.attachments()) != 1 || h.attachments()[0].Uploaded.ID != "a2" || !h.tt.Focused("消息") {
		t.Fatalf("queue %q, attachments %+v", h.queued(s2), h.attachments())
	}
	// One queued anew steers the turn now.
	h.tt.Type("插队")
	h.tt.Key(0, ui.KeyEnter)
	if err := h.tt.Click("立即插话"); err != nil {
		t.Fatal(err)
	}
	if items := h.m.Timeline(s2).Items.Peek(); len(h.queued(s2)) != 0 || items[len(items)-3].Value.Peek().GetUser().GetText() != "插队" {
		t.Fatalf("queue %q", h.queued(s2))
	}
}

func TestDraftsPerSession(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.Type("草稿")
	h.show(s2)
	if h.field().Value != "" {
		t.Fatalf("s2 shows %q", h.field().Value)
	}
	h.show(s1)
	if v := h.field().Value; v != "草稿" {
		t.Fatalf("s1 shows %q", v)
	}
	if raw, _ := h.drafts.area.Get("trizano:draft:mac-mini/sessions/s1"); raw != `{"text":"草稿","attachments":[]}` {
		t.Fatalf("stored %q", raw)
	}
}

// tempFile writes data to a file named name in a directory of the test's.
func tempFile(t *testing.T, name string, data []byte) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestDroppedFiles(t *testing.T) {
	h := setup(t, 800, nil)
	notes, shot := tempFile(t, "notes.txt", []byte("hello")), tempFile(t, "shot.png", pngOf(8, 8))
	h.rec.hold = true
	h.tt.DropFiles(h.center(), notes, shot)
	if !h.tt.HasText("上传中") || !h.tt.HasText("notes.txt") {
		t.Fatalf("uploading: texts %q", h.tt.Texts())
	}
	h.rec.release()
	h.tt.Frame()
	if h.tt.HasText("上传中") || !h.tt.HasText("5 B") || !h.tt.HasText("预览 shot.png") {
		t.Fatalf("uploaded: texts %q", h.tt.Texts())
	}
	if err := h.tt.Click("移除 notes.txt"); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	if len(h.rec.sent) != 1 || len(h.rec.sent[0].GetAttachments()) != 1 || len(h.attachments()) != 0 {
		t.Fatalf("sent %v, left %v", h.rec.sent, h.attachments())
	}
}

func TestFailedUpload(t *testing.T) {
	h := setup(t, 800, nil)
	h.tt.DropFiles(h.center(), tempFile(t, "fail.bin", []byte("x")))
	if len(h.attachments()) != 0 || !h.tt.HasText("上传失败") || !h.tt.HasText("附件太大") {
		t.Fatalf("attachments %v, texts %q", h.attachments(), h.tt.Texts())
	}
}

func TestPastedImage(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	h.tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngOf(4, 4)))))
	h.tt.Key(ui.Cmd, ui.KeyV)
	if a := h.attachments(); len(a) != 1 || !strings.HasPrefix(a[0].Name, "image-") || a[0].Uploaded == nil || a[0].Image == nil {
		t.Fatalf("attachments %+v", a)
	}
}

func TestAttachedImageOpensLarge(t *testing.T) {
	h := setup(t, 800, nil)
	h.tt.DropFiles(h.center(), tempFile(t, "shot.png", pngOf(8, 8)))
	h.tt.Frame()
	if err := h.tt.Click("预览 shot.png"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if !h.tt.HasText("8 × 8") {
		t.Fatalf("no image large in %q", h.tt.Texts())
	}
	if err := h.tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.tt.HasText("8 × 8") {
		t.Fatalf("still large: %q", h.tt.Texts())
	}
}

func TestDraggedReferences(t *testing.T) {
	h := setup(t, 800, func() {
		ui.Row().Children(func() {
			ui.Text("拖会话").Drag(dnd.Session{Key: s2})
			ui.Text("拖文件").Drag(dnd.File{Node: "mac-mini", Workspace: "workspaces/trizano", Path: "README.md"})
		})
	})
	h.focus(t)
	h.tt.Type("看")
	from, _ := h.tt.Find("拖会话")
	h.tt.Drag(ui.Point{X: from.X + 4, Y: from.Y + 4}, h.center())
	from, _ = h.tt.Find("拖文件")
	h.tt.Drag(ui.Point{X: from.X + 4, Y: from.Y + 4}, h.center())
	if want := "看 [@修复时间线滚动](trizano-session://mac-mini/sessions/s2) @README.md "; h.text() != want {
		t.Fatalf("text %q", h.text())
	}
}

func TestStash(t *testing.T) {
	h := setup(t, 800, nil)
	if err := h.tt.Click("草稿暂存箱"); err != nil {
		t.Fatal(err)
	}
	if !h.tt.HasText("暂无暂存草稿，按 Ctrl+Shift+S 可随时暂存。") {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEscape)
	h.focus(t)
	h.tt.Type("暂存这段")
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyS)
	if h.text() != "" || !h.tt.HasText("草稿已暂存") {
		t.Fatalf("text %q, texts %q", h.text(), h.tt.Texts())
	}
	if err := h.tt.Click("草稿暂存箱"); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.Click("暂存这段"); err != nil {
		t.Fatal(err)
	}
	if left := stashes[h.st].items.Peek(); h.text() != "暂存这段" || len(left) != 0 {
		t.Fatalf("text %q, stash %v", h.text(), left)
	}
}

func TestHeight(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	if got := h.field().Bounds.H; got != minHeight {
		t.Fatalf("empty: %v", got)
	}
	h.tt.Type("a")
	for range 3 {
		h.tt.Key(ui.Shift, ui.KeyEnter)
		h.tt.Type("a")
	}
	if got := h.field().Bounds.H; got != 4*lineHeight {
		t.Fatalf("four lines: %v", got)
	}
	for range 20 {
		h.tt.Key(ui.Shift, ui.KeyEnter)
		h.tt.Type("a")
	}
	if got := h.field().Bounds.H; got != maxHeight {
		t.Fatalf("24 lines: %v", got)
	}
}

func TestPlaceholder(t *testing.T) {
	h := setup(t, 800, nil)
	if !h.tt.HasText("继续对话") {
		t.Fatalf("idle: %q", h.tt.Texts())
	}
	h.show(s2)
	if !h.tt.HasText("继续输入（回车排队，Alt+Enter 立即插话）") {
		t.Fatalf("running: %q", h.tt.Texts())
	}
	h.focus(t)
	h.tt.Type("x")
	if h.tt.HasText("继续输入（回车排队，Alt+Enter 立即插话）") {
		t.Fatal("the placeholder stays over text")
	}
}

func TestPlaceholderMakesWayForComposing(t *testing.T) {
	h := setup(t, 800, nil)
	h.focus(t)
	shown := func() bool {
		h.tt.Frame()
		return h.tt.HasText("继续对话")
	}
	if !shown() {
		t.Fatal("no placeholder")
	}
	// A browser tells of the composition as it starts and ends.
	h.tt.Compose("hiq y", 5)
	if shown() {
		t.Fatal("the placeholder shows over the composition")
	}
	h.tt.Compose("", 0)
	if !shown() {
		t.Fatal("the placeholder stays away after the composition went")
	}
	// A desktop's input method composes in the editor itself.
	in := h.tt.TextInputState().Client
	in.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	if shown() {
		t.Fatal("the placeholder shows over a desktop's composition")
	}
	// The composition deleted to nothing, the placeholder is back.
	in.SetMarkedText(nil, "", ui.TextInputRange{})
	if !shown() {
		t.Fatal("the placeholder stays away after a desktop's composition went")
	}
	in.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	if shown() {
		t.Fatal("the placeholder shows over a desktop's second composition")
	}
	in.ReplaceText(nil, "你")
	if shown() || h.text() != "你" {
		t.Fatalf("committed %q", h.text())
	}
}

func TestFingerScroll(t *testing.T) {
	h := setup(t, 390, nil)
	h.focus(t)
	h.tt.Type(strings.Repeat("一行字\n", 30))
	h.tt.Key(ui.Cmd, ui.KeyHome)
	h.tt.Key(0, ui.KeyRight)
	h.tt.Key(0, ui.KeyRight)
	// A platform tells of the finger, and of the pointer it makes of it.
	c := h.center()
	h.tt.Touch(1, ui.TouchBegan, c)
	h.tt.FingerDown(c)
	for i := range 6 {
		p := ui.Point{X: c.X, Y: c.Y - float32(i+1)*15}
		h.tt.Touch(1, ui.TouchMoved, p)
		h.tt.FingerMove(p)
	}
	end := ui.Point{X: c.X, Y: c.Y - 90}
	h.tt.FingerUp(end)
	h.tt.Touch(1, ui.TouchEnded, end)
	h.tt.Advance(time.Second)
	// What is typed goes where the caret was.
	h.tt.Type("X")
	if !strings.HasPrefix(h.text(), "一行X字\n") {
		t.Fatalf("typed at %q", h.text()[:min(len(h.text()), 40)])
	}
}
