package timeline

// What the timeline does, each tested below:
//
//  1. A session opens with its finished turns folded behind "已工作 1 分 23 秒",
//     the person's message and the closing reply showing (TestShowsTheSession).
//  2. A click on "已工作 …" opens the turn to its thoughts, groups and steps,
//     another closes it (TestFoldOpensTheTurn).
//  3. Tools of one kind make one line, verb and target ("探索了 timeline.go、
//     1 次搜索"), which opens to a line each (TestGroupOpensToEntries).
//  4. A command whose output is brief loads its whole as it opens, showing its
//     start, "… 省略 …，正在加载 …" and its end meanwhile, and then the whole
//     (TestBriefOutputLoadsWhole).
//  5. A load that fails shows why and 重试, which loads again
//     (TestFailedLoadRetries).
//  6. Files changed open to a card each, of the path, the lines and the diff;
//     a diff left out of the brief call shows once the whole loads
//     (TestFileChangesShowTheDiff).
//  7. A thought opens to its text; turning 显示思考 off takes thoughts away at
//     once, and on brings them back (TestShowReasoningSetting).
//  8. With 默认展开工作组 on, groups that show from then on start open
//     (TestExpandWorkGroupsSetting).
//  9. The time of a row follows 时间格式 at once (TestTimeFormatSetting).
// 10. A running turn stays unfolded: the command running says "正在运行 …", and
//     the turn ends with "正在规划下一步" (TestRunningTurn).
// 11. A reply streaming makes its own text alone, and the list follows the end
//     as it grows (TestDeltaMakesOnlyItsText).
// 12. An item that changes changes its own row alone, making no node
//     (TestItemChangeMakesNoNode).
// 13. An approval waiting is a line, "需要批准：…" and "等待批准 · 前往下方确认",
//     which leads to the prompt; answered on the card below, it becomes the
//     line of its answer (TestApproval).
// 14. A finished turn's line shows its cost and tokens on hover, 交接, which
//     hands off from its turn, and its lines, which show the changes
//     (TestTurnActions).
// 15. The closing reply copies itself, saying 已复制 for 2 s, and forks from its
//     turn (TestReplyFoot).
// 16. A message longer than 4 lines shows 4 until 展开, back with 收起; its
//     links show as names, and it copies as words (TestLongUserMessage).
// 17. Away from the end, a pill goes back to it, saying 需要你的决定 while the
//     agent waits; at the end it goes (TestBackToBottom).
// 18. The person's message stays at the top while the rest of its turn scrolls
//     under it (TestUserMessageSticks).
// 19. The turns before load above what shows, which stays in place
//     (TestLoadEarlierKeepsPlace).
// 20. A fold opened mid-list keeps the line clicked in place
//     (TestFoldKeepsClickedLine).
// 21. A subagent shows its title, kind and state; running, the step it takes
//     and 停止; a click opens it (TestSubagentCard).
// 22. A turn stopped says "你在 1 分 23 秒后停止了"; a failed one stays open with
//     its error (TestStoppedAndFailed).
// 23. A plan of a session at rest in plan mode carries itself out: plan mode
//     ends and "按这个计划执行" is sent (TestRunPlan).
// 24. The handoff heads the session and opens to its context; discussions,
//     a delegated subagent's watch and the compaction show as theirs
//     (TestShowcase).
// 25. A finger resting on long text and then moving scrolls rather than
//     selects, as on a phone (TestFingerScrollsFromText).
// 25a. A discussion room's reply has no button to fork it (TestRoomReplyHasNoFork).
// 26. An attached image opens large, named, with its size and a download;
//     Escape closes it (TestAttachedImageOpensLarge).
// 27. A button of an icon alone tells what it does as the pointer rests on
//     it, as the web's title does: the fork of a reply, the handoff and the
//     changes of a turn (TestIconButtonsTellWhatTheyDo).

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "timeline-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// probe passes the actions on to the fixture's, keeping what views asked;
// with hold, the calls of scopes wait for release, and with fail the loads
// of items' wholes fail.
type probe struct {
	state.Actions
	sent  []string
	loads int
	hold  bool
	held  []func()
	fail  error
}

func (p *probe) Send(key state.SessionKey, text string) {
	p.sent = append(p.sent, text)
	p.Actions.Send(key, text)
}

func (p *probe) Scope() state.Scope { return held{p.Actions.Scope(), p} }

// LoadEarlier loads after the frames of a call to the node, as live does.
func (p *probe) LoadEarlier(key state.SessionKey) {
	p.held = append(p.held, func() { p.Actions.LoadEarlier(key) })
}

func (p *probe) release() {
	h := p.held
	p.held = nil
	for _, f := range h {
		f()
	}
}

type held struct {
	state.Scope
	p *probe
}

func (h held) Do(fn func(ctx context.Context) error, done func(err error)) func() {
	if !h.p.hold {
		return h.Scope.Do(fn, done)
	}
	h.p.held = append(h.p.held, func() { h.Scope.Do(fn, done) })
	return func() {}
}

func (p *probe) Node(id string) *state.NodeClients {
	c := *p.Actions.Node(id)
	c.Sessions = loads{c.Sessions, p}
	return &c
}

type loads struct {
	nodev1connect.SessionServiceClient
	p *probe
}

func (l loads) GetItemDetails(ctx context.Context, req *nodev1.GetItemDetailsRequest) (*nodev1.GetItemDetailsResponse, error) {
	l.p.loads++
	if l.p.fail != nil {
		return nil, l.p.fail
	}
	return l.SessionServiceClient.GetItemDetails(ctx, req)
}

// h is a timeline being tested: its window, model, actions, and the hooks
// it called, as "name arguments".
type h struct {
	tt    *ui.Tester
	m     *state.App
	tl    *state.Timeline
	p     *probe
	set   *settings.Settings
	hooks []string
}

// open shows the timeline of a sample session, "node/session", in a window
// w by h.
func open(t *testing.T, session string, w, ht float32) *h {
	t.Helper()
	node, id, _ := strings.Cut(session, "/")
	key := state.SessionKey{Node: node, Session: id}
	x := &h{p: &probe{}}
	// Where earlier tests left the sessions is no concern of this one.
	anchors.keys, anchors.rows = nil, nil
	log := func(name string) func(args ...any) {
		return func(args ...any) { x.hooks = append(x.hooks, strings.TrimSpace(name+" "+fmt.Sprint(args...))) }
	}
	hooks := Hooks{
		OpenFile:    func(path string, line int) { log("OpenFile")(path, line) },
		RunCommand:  func(c string, _ bool) { log("RunCommand")(c) },
		Fork:        func(turn int) { log("Fork")(turn) },
		Handoff:     func(turn int) { log("Handoff")(turn) },
		ShowChanges: func() { log("ShowChanges")() },
		ShowPrompt:  func(item string) { log("ShowPrompt")(item) },
		OpenGraph:   func(*nodev1.DiscussionGraph) { log("OpenGraph")() },
		OpenPlan:    func(string, string) { log("OpenPlan")() },
	}
	x.tt = ui.NewTester(func() {
		theme.Use()
		x.set = settings.Use()
		x.m = state.New()
		x.p.Actions = fixture.NewInstant(x.m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { View(x.m, x.p, key, hooks) })
	}, w, ht)
	x.tt.SetLocale(theme.Locale)
	x.tt.Advance(time.Second)
	x.tl = x.m.Timeline(key)
	t.Cleanup(x.tt.Close)
	return x
}

func (x *h) click(t *testing.T, text string) {
	t.Helper()
	if err := x.tt.Click(text); err != nil {
		t.Fatalf("%v; texts %q", err, x.tt.Texts())
	}
	x.tt.Advance(time.Second)
}

func (x *h) has(t *testing.T, texts ...string) {
	t.Helper()
	for _, want := range texts {
		if !x.tt.HasText(want) {
			t.Errorf("no %q in %q", want, x.tt.Texts())
		}
	}
}

func (x *h) lacks(t *testing.T, texts ...string) {
	t.Helper()
	for _, unwanted := range texts {
		if x.tt.HasText(unwanted) {
			t.Errorf("%q shows: %q", unwanted, x.tt.Texts())
		}
	}
}

// item returns the item of the timeline whose value says so.
func (x *h) item(t *testing.T, is func(*nodev1.Item) bool) *state.Item {
	t.Helper()
	for _, it := range x.tl.Items.Peek() {
		if is(it.Value.Peek()) {
			return it
		}
	}
	t.Fatal("no such item")
	return nil
}

// change gives an item a value changed by fn, as the node sends it whole.
func change(it *state.Item, fn func(*nodev1.Item)) {
	v := proto.Clone(it.Value.Peek()).(*nodev1.Item)
	fn(v)
	it.Value.Set(v)
	it.Text.Set(state.StreamedText(v))
}

func setting[T any](t *testing.T, x *h, of func(*settings.Settings) *settings.Setting[T], v T) {
	st := of(x.set)
	def := st.Peek()
	st.Set(v)
	x.tt.Advance(time.Second)
	t.Cleanup(func() { st.Set(def) })
}

func TestShowsTheSession(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.has(t, "已工作 1 分 23 秒", "把时间线换成原生列表", "列表第一项")
	// Of the finished turns, only the person's message and the reply show:
	// three messages, two folds, and the work of the last turn alone.
	if n := strings.Count(strings.Join(x.tt.Texts(), "\n"), "已工作 1 分 23 秒"); n != 2 {
		t.Errorf("%d folds", n)
	}
	if n := strings.Count(strings.Join(x.tt.Texts(), "\n"), "已思考"); n != 1 {
		t.Errorf("%d thoughts showing", n)
	}
	if u := x.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestFoldOpensTheTurn(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	count := func(text string) int { return strings.Count(strings.Join(x.tt.Texts(), "\n"), text) }
	x.click(t, "已工作 1 分 23 秒")
	if count("已思考 2 秒") != 2 || count("修改了 2 个文件") != 2 || count("本轮步骤") != 2 {
		t.Fatalf("opened: %q", x.tt.Texts())
	}
	x.click(t, "已工作 1 分 23 秒")
	if count("已思考 2 秒") != 1 {
		t.Errorf("closed: %q", x.tt.Texts())
	}
}

func TestGroupOpensToEntries(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.has(t, "探索了 timeline.go、1 次搜索")
	x.lacks(t, "读取了 timeline.go")
	x.click(t, "探索了 timeline.go、1 次搜索")
	x.has(t, "读取了 timeline.go", "搜索了 ui.List")
}

func TestBriefOutputLoadsWhole(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.p.hold = true
	x.click(t, "运行了 go test ./...")
	x.has(t, "$ go test ./...", "--- PASS: TestTimeline", "… 省略 5.9 KB，正在加载 …", "PASS\nok")
	x.p.release()
	x.tt.Advance(time.Second)
	x.has(t, "--- PASS: TestRow")
	x.lacks(t, "正在加载 …")
	if x.p.loads != 1 {
		t.Errorf("%d loads", x.p.loads)
	}
}

func TestFailedLoadRetries(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.p.fail = connect.NewError(connect.CodeUnavailable, "节点不在线")
	x.click(t, "运行了 go test ./...")
	x.has(t, "节点不在线", "重试")
	x.p.fail = nil
	x.click(t, "重试")
	x.has(t, "--- PASS: TestRow")
	x.lacks(t, "节点不在线")
}

func TestFileChangesShowTheDiff(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.click(t, "修改了 2 个文件")
	x.has(t, "native/app/timeline/timeline.go", "native/fixture/fixture.go", "增加 2 行，删除 1 行", "增加 1200 行，删除 30 行")
	// The diff viewer paints its lines, which assistive technology reads: of
	// the change sent whole, and of the one loaded whole.
	var added, loaded bool
	for _, a := range x.tt.AccessAll() {
		added = added || a.Role == ui.RoleInsertion && strings.Contains(a.Name, "ui.List(items, key, row).")
		loaded = loaded || a.Role == ui.RoleInsertion && strings.Contains(a.Name, "package fixture // whole")
	}
	if !added || !loaded || x.p.loads != 1 {
		t.Errorf("added %v, loaded %v, %d loads", added, loaded, x.p.loads)
	}
}

func TestShowReasoningSetting(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.click(t, "已思考 2 秒")
	x.has(t, "先看现有的列表实现，再决定怎么换。")
	setting(t, x, func(s *settings.Settings) *settings.Setting[bool] { return s.ShowReasoning }, false)
	x.lacks(t, "已思考 2 秒", "先看现有的列表实现")
	setting(t, x, func(s *settings.Settings) *settings.Setting[bool] { return s.ShowReasoning }, true)
	x.has(t, "已思考 2 秒")
}

func TestExpandWorkGroupsSetting(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.lacks(t, "读取了 timeline.go")
	setting(t, x, func(s *settings.Settings) *settings.Setting[bool] { return s.ExpandWorkGroups }, true)
	// The group shown already keeps its state; those of the folded turn
	// show now, open.
	x.lacks(t, "读取了 timeline.go")
	x.click(t, "已工作 1 分 23 秒")
	x.has(t, "读取了 timeline.go")
}

func TestTimeFormatSetting(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	at := x.tl.Items.Peek()[0].Value.Peek().GetCreateTime().AsTime().Local()
	x.has(t, at.Format("15:04"))
	setting(t, x, func(s *settings.Settings) *settings.Setting[settings.TimeFormat] { return s.TimeFormat }, settings.Time12h)
	half := "上午"
	if at.Hour() >= 12 {
		half = "下午"
	}
	x.has(t, half+at.Format("3:04"))
}

func TestRunningTurn(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	x.has(t, "正在运行 go test -race ./...", "正在规划下一步", "测试还在跑")
}

func TestDeltaMakesOnlyItsText(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	items := x.tl.Items.Peek()
	reply := items[len(items)-1]
	before := x.tt.Stats()
	for range 30 {
		reply.Text.Update(func(s string) string { return s + "\n\n新的一段" })
		x.tt.Frame()
	}
	x.tt.Advance(time.Second)
	// A paragraph Markdown appends is 7 nodes, as the Markdown component
	// alone makes for this text: 30 paragraphs, and nothing else.
	if made := x.tt.Stats().Made - before.Made; made > 30*7 {
		t.Errorf("made %d nodes", made)
	}
	end, _ := x.tt.Find("正在规划下一步")
	if end.Y+end.H > 800 || end.Y < 400 {
		t.Errorf("the end is at %v, the list did not follow it", end)
	}
}

func TestItemChangeMakesNoNode(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	shell := x.item(t, func(v *nodev1.Item) bool { return v.GetTurn() == "t3" && v.GetTool().GetShell() != nil })
	before := x.tt.Stats()
	change(shell, func(v *nodev1.Item) { v.GetTool().Title = "go vet ./..." })
	x.tt.Advance(time.Second)
	x.has(t, "运行了 go vet ./...")
	if made := x.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
}

func TestApproval(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.has(t, "需要批准：运行命令", "等待批准 · 前往下方确认")
	x.click(t, "需要批准")
	approval := x.item(t, func(v *nodev1.Item) bool { return v.GetPrompt() != nil })
	if len(x.hooks) != 1 || x.hooks[0] != "ShowPrompt "+approval.ID {
		t.Fatalf("hooks %q", x.hooks)
	}
	// The composer answers it; the row then says how.
	x.p.Answer(state.SessionKey{Node: "mac-mini", Session: "s1"}, approval.ID, state.Answer{Option: "allow"})
	x.tt.Frame()
	x.has(t, "已允许 运行命令")
	x.lacks(t, "等待批准 · 前往下方确认", "始终允许")
}

func TestTurnActions(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.has(t, "$0.01 · 1.2k tokens")
	x.click(t, "从第 1 轮交接上下文")
	x.click(t, "在Git 窗格中查看本会话的改动")
	if strings.Join(x.hooks, ";") != "Handoff 1;ShowChanges" {
		t.Errorf("hooks %q", x.hooks)
	}
}

func TestReplyFoot(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	fork, _ := x.tt.Find("从第 1 轮分叉出新会话")
	x.tt.ClickAt(ui.Point{X: fork.X - 16, Y: fork.Y + fork.H/2})
	x.tt.Advance(time.Second)
	if x.tt.Clipboard() != fixture.Reply || !x.tt.HasText("已复制") {
		t.Fatalf("clipboard %q, texts %q", x.tt.Clipboard(), x.tt.Texts())
	}
	x.tt.Advance(copiedFor)
	x.lacks(t, "已复制")
	x.click(t, "从第 1 轮分叉出新会话")
	if strings.Join(x.hooks, ";") != "Fork 1" {
		t.Errorf("hooks %q", x.hooks)
	}
}

func TestIconButtonsTellWhatTheyDo(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	// The tip is one more of the words than the button's own name.
	told := func(tip string) int {
		return slices.Index(x.tt.Texts(), tip) + strings.Count(strings.Join(x.tt.Texts(), "\n"), tip)
	}
	for _, tip := range []string{"从第 1 轮分叉出新会话", "从第 1 轮交接上下文", "在Git 窗格中查看本会话的改动"} {
		before := told(tip)
		if err := x.tt.Hover(tip); err != nil {
			t.Fatal(err)
		}
		x.tt.Advance(time.Second)
		if told(tip) <= before {
			t.Errorf("%q is not told on hover", tip)
		}
	}
}

// A discussion room's reply is not forked into a session of an agent.
func TestRoomReplyHasNoFork(t *testing.T) {
	forkShown := func(agent string) bool {
		x := open(t, "mac-mini/s1", 900, 3000)
		key := state.SessionKey{Node: "mac-mini", Session: "s1"}
		info := proto.Clone(x.m.Session(key).Info.Peek()).(*nodev1.Session)
		info.Agent = agent
		x.m.Session(key).Info.Set(info)
		items := slices.Clone(x.tl.Items.Peek())
		items = append(items,
			state.NewItem(&nodev1.Item{Id: "zu", Turn: "z1", Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "再来一轮"}}}),
			state.NewItem(&nodev1.Item{Id: "zt", Turn: "z1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "主席的话"}}}),
			state.NewItem(&nodev1.Item{Id: "ze", Turn: "z1", Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED}}}))
		x.tl.Items.Set(items)
		x.tt.Advance(time.Second)
		if !x.tt.HasText("主席的话") {
			t.Fatalf("no reply in %q", x.tt.Texts())
		}
		_, ok := x.tt.Find("从第 4 轮分叉出新会话")
		return ok
	}
	if !forkShown("claude") || forkShown("discussion") {
		t.Errorf("fork of an agent's reply %v, of a room's %v", forkShown("claude"), forkShown("discussion"))
	}
}

func TestAttachedImageOpensLarge(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 800)
	x.click(t, "截图.png")
	x.has(t, "47.1 KB")
	if err := x.tt.Click("下载"); err != nil {
		t.Fatalf("%v; texts %q", err, x.tt.Texts())
	}
	x.tt.Key(0, ui.KeyEscape)
	x.tt.Frame()
	x.lacks(t, "47.1 KB")
}

func TestLongUserMessage(t *testing.T) {
	x := open(t, "home/s6", 900, 3000)
	x.has(t, "Codex", "部署脚本")
	x.lacks(t, "trizano-delegate", "trizano-session")
	// The button below the message moves down a line as it opens, and back.
	below := func(label string) float32 {
		r, _ := x.tt.Find(label)
		return r.Y
	}
	clamped := below("展开")
	x.click(t, "展开")
	// A line of Chinese is 22 or 23 high (the window's text).
	if open := below("收起"); open < clamped+22 || open > clamped+23 {
		t.Errorf("open, the button is at %v, was %v", open, clamped)
	}
	x.click(t, "收起")
	if y := below("展开"); y != clamped {
		t.Errorf("closed, the button is at %v, was %v", y, clamped)
	}
	// Its copy button is the one after its words.
	after := false
	for _, a := range x.tt.AccessAll() {
		after = after || strings.HasPrefix(a.Name, "第一行")
		if after && a.Name == "复制" {
			x.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			break
		}
	}
	if got := x.tt.Clipboard(); got != words(fixture.Long) || !strings.HasPrefix(got, "第一行：先看一下 #Codex 上次") || !strings.HasSuffix(got, "@部署脚本 的输出") {
		t.Errorf("copied %q", got)
	}
}

func TestBackToBottom(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	if _, ok := x.tt.Find("回到底部"); ok {
		t.Fatal("the pill shows at the end")
	}
	x.tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -3000, true, 0)
	x.tt.Advance(time.Second)
	x.has(t, "回到底部")
	x.lacks(t, "需要你的决定")
	se := x.m.Session(x.tl.Key)
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.Attention = true
	se.Info.Set(info)
	x.tt.Advance(time.Second)
	x.has(t, "需要你的决定")
	x.click(t, "回到底部")
	if _, ok := x.tt.Find("回到底部"); ok {
		t.Error("the pill stays at the end")
	}
}

// A notch of the wheel up a long reply, as a row comes at the end on its
// way, moves the reply by the notch: not back to the end.
func TestWheelKeepsPlaceAsRowsCome(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 600)
	var reply strings.Builder
	for i := range 80 {
		fmt.Fprintf(&reply, "第 %d 段的话。\n\n", i)
	}
	items := append(slices.Clone(x.tl.Items.Peek()),
		state.NewItem(&nodev1.Item{Id: "zu", Turn: "z1", Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "写长一点"}}}),
		state.NewItem(&nodev1.Item{Id: "zt", Turn: "z1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: reply.String()}}}),
		state.NewItem(&nodev1.Item{Id: "ze", Turn: "z1", Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED}}}),
		state.NewItem(&nodev1.Item{Id: "yu", Turn: "y1", Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "继续"}}}))
	x.tl.Items.Set(items)
	x.tt.Advance(time.Second)
	p := ui.Point{X: 450, Y: 300}
	x.tt.Wheel(p, 0, -900, true, 0)
	x.tt.Advance(time.Second)
	before, ok := x.tt.Find("第 60 段的话。")
	if !ok {
		t.Fatalf("no paragraph 60 in %q", x.tt.Texts())
	}
	x.tt.Wheel(p, 0, -100, false, 0)
	x.tt.Advance(48 * time.Millisecond)
	x.tl.Items.Set(append(items, state.NewItem(&nodev1.Item{Id: "yr", Turn: "y1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Kind: nodev1.ToolKind_TOOL_KIND_READ, Name: "Read", Title: "entry.go", Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
	}}})))
	x.tt.Advance(time.Second)
	if after, _ := x.tt.Find("第 60 段的话。"); after.Y != before.Y+100 {
		t.Errorf("paragraph 60 went from %v to %v", before.Y, after.Y)
	}
}

func TestUserMessageSticks(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 600)
	// At the end, inside the last turn, which is taller than the view.
	// Its image and its words, under pt-2, rather than far above the view.
	msg, ok := x.tt.Find("把时间线换成原生列表，然后跑一下测试。")
	if !ok || msg.Y < 0 || msg.Y > 100 {
		t.Errorf("the message is at %v", msg)
	}
}

// top is the place of the topmost element in view whose name starts so.
func (x *h) top(prefix string) float32 {
	at := float32(-1)
	for _, a := range x.tt.AccessAll() {
		if strings.HasPrefix(a.Name, prefix) && a.Bounds.Y >= 0 && a.Bounds.H > 0 && (at < 0 || a.Bounds.Y < at) {
			at = a.Bounds.Y
		}
	}
	return at
}

func TestLoadEarlierKeepsPlace(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	for range 200 {
		x.tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -2000, true, 0)
	}
	x.tt.Advance(time.Second)
	n := len(x.tl.Items.Peek())
	before := x.top("已工作")
	x.click(t, "显示更早的 3 轮对话")
	x.has(t, "正在加载更早的对话…")
	x.p.release()
	x.tt.Advance(time.Second)
	if got := len(x.tl.Items.Peek()); got <= n || x.tl.Earlier.Peek() != 0 {
		t.Fatalf("items %d (were %d), earlier %d", got, n, x.tl.Earlier.Peek())
	}
	x.lacks(t, "显示更早")
	// Held a hair below the top it was at (see headView).
	if after := x.top("已工作"); after != before && after != before-1 {
		t.Errorf("the first fold in view moved from %v to %v", before, after)
	}
}

func TestFoldKeepsClickedLine(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	x.tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -1500, true, 0)
	x.tt.Advance(time.Second)
	var at ui.Rect
	for _, a := range x.tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "已工作") && a.Bounds.Y > 200 && a.Bounds.Y < 600 {
			at = a.Bounds
			break
		}
	}
	if at.H == 0 {
		t.Fatalf("no fold in view: %q", x.tt.Texts())
	}
	thoughts := strings.Count(strings.Join(x.tt.Texts(), "\n"), "已思考")
	x.tt.ClickAt(ui.Point{X: at.X + 10, Y: at.Y + at.H/2})
	x.tt.Advance(time.Second)
	if strings.Count(strings.Join(x.tt.Texts(), "\n"), "已思考") <= thoughts {
		t.Fatalf("the fold did not open: %q", x.tt.Texts())
	}
	for _, a := range x.tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "已工作") && a.Bounds == at {
			return
		}
	}
	t.Errorf("no fold left at %v", at)
}

func TestSubagentCard(t *testing.T) {
	x := open(t, "mac-mini/s1", 900, 3000)
	x.has(t, "调研 MyGo 的虚拟列表", "Explore", "已完成")
	x.click(t, "调研 MyGo 的虚拟列表")
	sub := x.item(t, func(v *nodev1.Item) bool { return v.GetTool().GetKind() == nodev1.ToolKind_TOOL_KIND_TASK })
	if o := Overlay(x.tl.Key).Peek(); o == nil || o.Tool != sub.ID {
		t.Errorf("overlay %+v", o)
	}
	y := open(t, "mac-mini/s2", 900, 800)
	y.has(t, "检查滚动锚点", "正在读取 scroll.go", "停止")
}

func TestStoppedAndFailed(t *testing.T) {
	x := open(t, "mac-mini/s2", 900, 800)
	for range 200 {
		x.tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -2000, true, 0)
	}
	x.click(t, "显示更早的 3 轮对话")
	x.p.release()
	for range 200 {
		x.tt.Wheel(ui.Point{X: 450, Y: 400}, 0, -2000, true, 0)
	}
	x.tt.Advance(time.Second)
	x.has(t, "你在 1 分 23 秒后停止了", "上下文快满了，已自动压缩")
	y := open(t, "mac-mini/s4", 900, 3000)
	y.has(t, "智能体进程退出：exit status 1", "运行了 go build ./...")
	y.lacks(t, "已工作")
}

func TestRunPlan(t *testing.T) {
	x := open(t, "home/s6", 900, 3000)
	x.has(t, "计划", "按年份建目录")
	x.click(t, "按计划执行")
	if x.m.Session(x.tl.Key).Info.Peek().GetPlan() || len(x.p.sent) != 1 || x.p.sent[0] != "按这个计划执行" {
		t.Errorf("plan %v, sent %q", x.m.Session(x.tl.Key).Info.Peek().GetPlan(), x.p.sent)
	}
	x.lacks(t, "按计划执行")
}

func TestShowcase(t *testing.T) {
	x := open(t, "home/s6", 900, 3000)
	x.has(t, "已交接第 10/12 轮上下文（携带 6 轮，索引省略 4 轮）", "第 1 轮 · 独立盲答", "1/2 完成", "主席总结", "立场", "高置信",
		"3 个阶段 · 4 条发言", "INDEX.md", "已完成 1 个子代理", "上下文已压缩", "部署脚本跑完了。")
	x.click(t, "预览上下文")
	x.has(t, "整理周报的前十轮。")
	x.click(t, "查看讨论树")
	if strings.Join(x.hooks, ";") != "OpenGraph" {
		t.Errorf("hooks %q", x.hooks)
	}
}

func TestFingerScrollsFromText(t *testing.T) {
	x := open(t, "vps/s5", 390, 800)
	before, _ := x.tt.Find("列表第一项")
	x.tt.FingerDown(ui.Point{X: 195, Y: 300})
	// Longer than the delay after which a finger presses what it is on.
	x.tt.Advance(250 * time.Millisecond)
	for y := float32(320); y <= 500; y += 20 {
		x.tt.FingerMove(ui.Point{X: 195, Y: y})
		x.tt.Frame()
	}
	x.tt.FingerUp(ui.Point{X: 195, Y: 500})
	x.tt.Advance(time.Second)
	if after, _ := x.tt.Find("列表第一项"); after.Y <= before.Y {
		t.Errorf("the reply stayed at y=%v, was %v", after.Y, before.Y)
	}
}
