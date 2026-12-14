package timeline

// What the timeline's interactions do, each tested below:
//
//  1. mod+F opens the search with the focus in its field; what is typed
//     finds the loaded items holding it, counts "1/N", and goes to the
//     first, opening the turn and the group folding it
//     (TestSearchFindsAndOpens).
//  2. Enter and 下一处 go to the next hit, Shift+Enter and 上一处 to the one
//     before, round the ends (TestSearchSteps).
//  3. A hit in what a brief item cut comes from the node a moment after the
//     typing, and opens the item whole (TestSearchFindsWholeOutput).
//  4. Hits in the turns not loaded say "更早的轮次里还有 N 处", which loads
//     them and goes to the last of them (TestSearchLoadsEarlier).
//  5. Escape closes the search, and mod+F opens it again on its query
//     (TestSearchEscapeCloses).
//  6. Turning 显示思考 off leaves the thoughts out of the hits at once
//     (TestSearchFollowsShowReasoning).
//  7. A conversation of two turns or more with room beside it has the rail
//     of turns; hovering a tick previews "第 N 轮", its message and answer;
//     a narrow window has none (TestMinimapPreviewsTurns).
//  8. A tick clicked brings its turn to the top and is marked; the arrows
//     step the rail's turns (TestMinimapJumps).
//  9. A subagent clicked opens over the conversation, its steps as a
//     conversation of its own; Escape, its X and the page around close it
//     (TestSubagentOverlay).
// 10. A delegated subagent opens its session's timeline, whose 在会话页打开
//     goes to its page (TestDelegatedOverlay).
// 10a. The overlay's conversation tells the composer under it whether it is
//     away from its end, apart from the page's own (TestOverlayTellsWhereItShows).
// 11. 编辑 on a message opens it in the composer, "正在编辑第 1 轮的消息",
//     the rows after it fading; 取消 and Escape leave, back to the draft
//     there was (TestEditEntersAndCancels).
// 12. An edit dropping turns whose files changed asks "重发并回退文件？",
//     listing them; 回退文件 sends it with the files put back, the turns
//     after go and the composer leaves edit mode (TestEditRestoresFiles).
// 13. An edit of its turn alone goes at once; emptied, it withdraws the
//     message, as "撤回这条消息？" confirms, which Escape cancels, edit mode
//     staying (TestEditSendsAndWithdraws).
// 14. Text selected of a reply offers 批注并加入对话, whose card takes a
//     note that goes to the dock, and 在侧栏对话中提问
//     (TestSelectionQuotes).
// 15. The dock numbers the quotes; the pointer on one marks its reply,
//     making no node; a click brings the reply in view; × and 清空引用 let
//     them go (TestDock).
// 16. A message sent goes with the quotes before its words, which leave the
//     dock (TestQuotesGoWithTheMessage).
// 17. A pane asking for an item scrolls to it, opening its fold, and
//     closes the overlay (TestPaneJump).
// 18. 改派 hands a quote of a file, note and place with it, to another
//     session of the workspace, which shows, sending nothing and keeping
//     the draft; a quote of the conversation goes to the side chat alone;
//     the menu closed leaves the quote (TestReassign).

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// spy passes the actions on to the fixture's, keeping the edits sent.
type spy struct {
	state.Actions
	edits []*nodev1.EditMessageRequest
}

func (p *spy) Node(id string) *state.NodeClients {
	c := *p.Actions.Node(id)
	c.Sessions = spied{c.Sessions, p}
	return &c
}

type spied struct {
	nodev1connect.SessionServiceClient
	p *spy
}

func (s spied) EditMessage(ctx context.Context, req *nodev1.EditMessageRequest) (*nodev1.EditMessageResponse, error) {
	s.p.edits = append(s.p.edits, req)
	return s.SessionServiceClient.EditMessage(ctx, req)
}

// page is a session's page as the window has it: the timeline over its
// composer, wired as app.go wires them.
type page struct {
	tt     *ui.Tester
	m      *state.App
	act    *spy
	key    state.SessionKey
	scope  string
	tl     *state.Timeline
	drafts *composer.Drafts
	set    *settings.Settings
	n      *nav.Nav
	asked  []string
	h      float32
	ps     *layout.Panes
	// shown are the sessions the dock showed a quote handed on to, sided
	// the quotes it gave the side chat.
	shown []state.SessionKey
	sided []*annotations.Annotation
}

func openPage(t *testing.T, session string, w, ht float32) *page {
	t.Helper()
	node, id, _ := strings.Cut(session, "/")
	p := &page{key: state.SessionKey{Node: node, Session: id}, act: &spy{}, h: ht}
	p.scope = scopeOf(p.key)
	anchors.keys, anchors.rows = nil, nil
	annotations.Clear(p.scope)
	later := func(...any) {}
	p.tt = ui.NewTester(func() {
		theme.Use()
		p.set = settings.Use()
		p.m = state.New()
		p.act.Actions = fixture.NewInstant(p.m)
		editor.Host(p.m, p.act, editor.Hooks{Dirty: func(bool) {}})
		p.drafts = composer.UseDrafts()
		p.n = nav.Use()
		p.ps = panes.Use()
		hooks := Hooks{
			OpenFile: func(string, int) { later() }, RunCommand: func(string, bool) { later() }, Fork: func(int) { later() }, Handoff: func(int) { later() },
			ShowChanges: func() { later() }, ShowPrompt: func(string) { later() },
			OpenGraph: func(*nodev1.DiscussionGraph) { later() }, OpenPlan: func(string, string) { later() },
			Edit: func(key state.SessionKey, item string, turn int, msg *nodev1.UserMessage) {
				p.drafts.EnterEdit(scopeOf(key), item, turn, msg)
			},
			Editing: func(key state.SessionKey) string {
				if e := p.drafts.Signal(scopeOf(key)).Get().Edit; e != nil {
					return e.Item
				}
				return ""
			},
			AskSide: func(item, quote string) { p.asked = append(p.asked, quote) },
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			View(p.m, p.act, p.key, hooks)
			dock := func(se *state.Session) {
				Dock(p.m, se, Reassign{
					Show: func(k state.SessionKey) { p.shown = append(p.shown, k) },
					Side: func(a *annotations.Annotation) { p.sided = append(p.sided, a) },
				})
			}
			composer.View(p.m, p.act, p.key, composer.Slots{Above: dock}, composer.Hooks{
				Extra: func(se *state.Session) bool { return len(annotations.Of(scopeOf(se.Key)).Get()) > 0 },
				Outgoing: func(se *state.Session, text string) (string, func()) {
					return annotations.Outgoing(scopeOf(se.Key), text)
				},
				SubmitEdit: Editor(p.m, p.act),
				Away:       EndOf(p.key).Away.Get,
				ToEnd:      func() { EndOf(p.key).ToEnd() },
			})
		})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, ht)
	p.drafts.Update(p.scope, func(composer.Draft) composer.Draft { return composer.Draft{} })
	p.n.Go(nav.SessionOf(p.key))
	p.tt.SetLocale(theme.Locale)
	p.tt.Advance(time.Second)
	p.tl = p.m.Timeline(p.key)
	t.Cleanup(p.tt.Close)
	return p
}

func (p *page) click(t *testing.T, text string) {
	t.Helper()
	if err := p.tt.Click(text); err != nil {
		t.Fatalf("%v; texts %q", err, p.tt.Texts())
	}
	p.tt.Advance(time.Second)
}

func (p *page) has(t *testing.T, texts ...string) {
	t.Helper()
	for _, want := range texts {
		if !p.tt.HasText(want) {
			t.Errorf("no %q in %q", want, p.tt.Texts())
		}
	}
}

func (p *page) lacks(t *testing.T, texts ...string) {
	t.Helper()
	for _, unwanted := range texts {
		if p.tt.HasText(unwanted) {
			t.Errorf("%q shows: %q", unwanted, p.tt.Texts())
		}
	}
}

func (p *page) count(text string) int { return strings.Count(strings.Join(p.tt.Texts(), "\n"), text) }

// search opens the search and types query.
func (p *page) search(t *testing.T, query string) {
	t.Helper()
	p.tt.Key(ui.Cmd, ui.KeyF)
	p.tt.Advance(time.Second)
	if !p.tt.Focused("在当前会话中查找") {
		t.Fatalf("the search field has no focus: %q", p.tt.Texts())
	}
	p.tt.Type(query)
	p.tt.Advance(time.Second)
}

func (p *page) item(t *testing.T, is func(*nodev1.Item) bool) *state.Item {
	t.Helper()
	for _, it := range p.tl.Items.Peek() {
		if is(it.Value.Peek()) {
			return it
		}
	}
	t.Fatal("no such item")
	return nil
}

func (p *page) draft() composer.Draft { return p.drafts.Of(p.scope) }

// inView says the element named so shows within the window, h high.
func (p *page) inView(name string) bool {
	r, ok := p.tt.Find(name)
	return ok && r.Y >= 0 && r.Y+r.H <= p.h
}

func TestSearchFindsAndOpens(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	thoughts := p.count("已思考 2 秒")
	p.search(t, "先看现有的列表实现")
	p.has(t, "1/3")
	// The first turn opened, and its thought with it.
	if p.count("已思考 2 秒") <= thoughts || !p.inView("先看现有的列表实现，再决定怎么换。") {
		t.Errorf("not opened: %q", p.tt.Texts())
	}
}

func TestSearchSteps(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	p.search(t, "先看现有的列表实现")
	for _, st := range []struct {
		mods ui.Modifiers
		want string
	}{{0, "2/3"}, {ui.Shift, "1/3"}, {ui.Shift, "3/3"}, {0, "1/3"}} {
		p.tt.Key(st.mods, ui.KeyEnter)
		p.tt.Advance(time.Second)
		p.has(t, st.want)
	}
	p.click(t, "上一处")
	p.has(t, "3/3")
	p.click(t, "下一处")
	p.has(t, "1/3")
}

func TestSearchFindsWholeOutput(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	p.tt.Key(ui.Cmd, ui.KeyF)
	p.tt.Type("TestRow")
	p.tt.Advance(searchWait / 2)
	p.has(t, "0/0")
	p.tt.Advance(time.Second)
	p.has(t, "1/3", "--- PASS: TestRow")
}

func TestSearchLoadsEarlier(t *testing.T) {
	p := openPage(t, "mac-mini/s2", 1200, 800)
	p.search(t, "把时间线换成原生列表")
	p.has(t, "4/63", "更早的轮次里还有 3 处")
	p.click(t, "更早的轮次里还有 3 处")
	p.has(t, "3/63")
	p.lacks(t, "更早的轮次里还有")
	if p.tl.Earlier.Peek() != 0 {
		t.Errorf("earlier %d", p.tl.Earlier.Peek())
	}
}

func TestSearchEscapeCloses(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	p.search(t, "列表")
	p.tt.Key(0, ui.KeyEscape)
	p.tt.Advance(time.Second)
	p.lacks(t, "会话内搜索")
	p.tt.Key(ui.Cmd, ui.KeyF)
	p.tt.Advance(time.Second)
	if a, ok := p.tt.AccessByRole(ui.RoleTextField, "在当前会话中查找"); !ok || a.Value != "列表" {
		t.Errorf("the field: %+v", a)
	}
}

func TestSearchFollowsShowReasoning(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	p.search(t, "先看现有的列表实现")
	p.has(t, "1/3")
	def := p.set.ShowReasoning.Peek()
	t.Cleanup(func() { p.set.ShowReasoning.Set(def) })
	p.set.ShowReasoning.Set(false)
	p.tt.Advance(time.Second)
	p.has(t, "0/0")
	p.set.ShowReasoning.Set(true)
	p.tt.Advance(time.Second)
	p.has(t, "/3")
}

// tick is the middle of a tick of the rail.
func (p *page) tick(t *testing.T, i int) ui.Point {
	t.Helper()
	r, ok := p.tt.Find("跳转对话轮次")
	if !ok {
		t.Fatalf("no rail: %q", p.tt.Texts())
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + railPad + float32(i*(tickH+tickGap)) + tickH/2}
}

func TestMinimapPreviewsTurns(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	p.tt.MoveTo(p.tick(t, 1))
	p.tt.Advance(time.Second)
	p.has(t, "第 2 轮")
	p.tt.MoveTo(ui.Point{X: 600, Y: 10})
	p.tt.Advance(time.Second)
	p.lacks(t, "第 2 轮")
	q := openPage(t, "mac-mini/s1", 390, 800)
	q.lacks(t, "跳转对话轮次")
}

func TestMinimapJumps(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	rail := func() string { a, _ := p.tt.AccessByRole(ui.RoleSlider, "跳转对话轮次"); return a.Value }
	// The message at the top of the conversation, which sticks there.
	first := func() float32 {
		top := float32(-1)
		for _, a := range p.tt.AccessAll() {
			if a.Name == "把时间线换成原生列表，然后跑一下测试。" && a.Bounds.W > 300 && (top < 0 || a.Bounds.Y < top) {
				top = a.Bounds.Y
			}
		}
		return top
	}
	// The fold under the first turn's message.
	fold := func() float32 {
		for _, a := range p.tt.AccessAll() {
			if a.Name == "已工作 1 分 23 秒" {
				return a.Bounds.Y
			}
		}
		return -1
	}
	if rail() != "3/3" {
		t.Errorf("rail %q at the end", rail())
	}
	p.tt.ClickAt(p.tick(t, 0))
	p.tt.Advance(time.Second)
	if y, f := first(), fold(); rail() != "1/3" || y < 0 || y > 60 || f < y || f > 100 {
		t.Errorf("rail %q, the first message at %v, its fold at %v", rail(), y, f)
	}
	p.tt.Key(0, ui.KeyDown)
	p.tt.Advance(time.Second)
	if rail() != "2/3" {
		t.Errorf("rail %q after down", rail())
	}
}

func TestSubagentOverlay(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	open := func() {
		p.click(t, "调研 MyGo 的虚拟列表")
		if Overlay(p.key).Peek() == nil {
			t.Fatalf("no overlay: %q", p.tt.Texts())
		}
		// Its answer, and its step folded in its one turn.
		p.has(t, "关闭子代理详情", "ui.List 只创建视野里的行，FollowEnd 跟随末尾。", "已工作 1 秒")
	}
	closed := func(how string) {
		p.tt.Advance(time.Second)
		if Overlay(p.key).Peek() != nil || p.tt.HasText("关闭子代理详情") {
			t.Errorf("%s left it open", how)
		}
	}
	open()
	p.tt.Key(0, ui.KeyEscape)
	closed("Escape")
	open()
	p.click(t, "关闭子代理详情")
	closed("its X")
	open()
	p.tt.ClickAt(ui.Point{X: 20, Y: 400})
	closed("the page")
}

// Codex sends subAgentActivity without a prompt. The dock may receive its
// task first. The overlay should follow the task and the subsequent trace.
func TestCodexSubagentOverlay(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 900)
	node := p.m.Nodes.Peek()[0]
	task := state.NewNamed(&nodev1.Task{
		Name: "sessions/s1/tasks/thread", Kind: nodev1.TaskKind_TASK_KIND_AGENT, ToolItem: "spawn",
		Title: "audit", State: nodev1.TaskState_TASK_STATE_RUNNING, Summary: "正在检查入口",
	})
	node.Tasks.Set([]*state.Task{task})
	Overlay(p.key).Set(&Subagent{Tool: "spawn", Key: p.key})
	p.tt.Advance(time.Second)
	p.has(t, "关闭子代理详情", "audit", "正在检查入口")

	spawn := state.NewItem(&nodev1.Item{Id: "spawn", Turn: "current", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Kind: nodev1.ToolKind_TOOL_KIND_TASK, Name: "subAgentActivity", Title: "audit", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{SubagentId: "thread", SubagentType: "spawnAgent"}},
	}}})
	p.tl.Items.Set([]*state.Item{spawn})
	p.tt.Advance(time.Second)
	p.has(t, "audit", "spawnAgent", "正在检查入口")
	p.lacks(t, "等待子代理")

	step := state.NewItem(&nodev1.Item{Id: "read", Turn: "current", ParentToolId: spawn.ID, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Kind: nodev1.ToolKind_TOOL_KIND_READ, Name: "Read", Title: "entry.go", Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
	}}})
	p.tl.Items.Set([]*state.Item{spawn, step})
	p.tt.Advance(time.Second)
	p.has(t, "entry.go")
	p.lacks(t, "等待子代理")

	nested := state.NewItem(&nodev1.Item{Id: "sub-thread-nested", Turn: "current", ParentToolId: spawn.ID, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Kind: nodev1.ToolKind_TOOL_KIND_TASK, Name: "subAgentActivity", Title: "nested", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
	}}})
	p.tl.Items.Set([]*state.Item{spawn, step, nested})
	p.tt.Advance(time.Second)
	p.has(t, "nested", "等待子代理")
	done := proto.Clone(nested.Value.Peek()).(*nodev1.Item)
	done.GetTool().Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	nested.Value.Set(done)
	p.tt.Advance(time.Second)
	p.lacks(t, "等待子代理")

	reply := state.NewItem(&nodev1.Item{Id: "reply", Turn: "current", ParentToolId: spawn.ID, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Streaming: true}}})
	p.tl.Items.Set([]*state.Item{spawn, step, nested, reply})
	p.tt.Advance(time.Second)
	reply.Text.Set("检查结果已就绪")
	p.tt.Advance(time.Second)
	p.has(t, "检查结果已就绪")

	finished := proto.Clone(task.Info.Peek()).(*nodev1.Task)
	finished.State = nodev1.TaskState_TASK_STATE_COMPLETED
	task.Info.Set(finished)
	spawn.Text.Set(reply.Text.Peek())
	p.tt.Advance(time.Second)
	if n := p.count("检查结果已就绪"); n != 1 {
		t.Fatalf("the reply appeared %d times: %q", n, p.tt.Texts())
	}
	p.click(t, "关闭子代理详情")
	p.lacks(t, "检查结果已就绪", "entry.go")

	// A recovered card has no task or separate child items.
	node.Tasks.Set(nil)
	recovered := proto.Clone(spawn.Value.Peek()).(*nodev1.Item)
	recovered.GetTool().Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	recovered.GetTool().GetSubagent().Prompt = "检查终端日志"
	recovered.GetTool().Output = "终端日志检查完成"
	p.tl.Items.Set([]*state.Item{state.NewItem(recovered)})
	Overlay(p.key).Set(&Subagent{Tool: "spawn", Key: p.key})
	p.tt.Advance(time.Second)
	p.has(t, "检查终端日志", "终端日志检查完成")
}

func TestDelegatedOverlay(t *testing.T) {
	p := openPage(t, "home/s6", 1200, 800)
	sub := p.item(t, func(v *nodev1.Item) bool { return v.GetTool().GetSubagent().GetSession() != "" })
	var r ui.Rect
	for _, a := range p.tt.AccessAll() {
		if a.Name == "部署脚本" && a.Role == ui.RoleGroup || a.Name == "部署脚本" && r.H == 0 {
			r = a.Bounds
		}
	}
	p.tt.ClickAt(ui.Point{X: r.X + 10, Y: r.Y + r.H/2})
	p.tt.Advance(time.Second)
	if o := Overlay(p.key).Peek(); o == nil || o.Key != state.KeyOf("vps", sub.Value.Peek().GetTool().GetSubagent().GetSession()) {
		t.Fatalf("overlay %+v", o)
	}
	p.has(t, "在会话页打开", "这一段很长，用来在手机上试滑动")
	p.click(t, "在会话页打开")
	if got := p.n.Current().String(); got != "/s/vps/s5" || Overlay(p.key).Peek() != nil {
		t.Errorf("at %q, overlay %+v", got, Overlay(p.key).Peek())
	}
}

func TestOverlayTellsWhereItShows(t *testing.T) {
	p := openPage(t, "home/s6", 1200, 800)
	p.item(t, func(v *nodev1.Item) bool { return v.GetTool().GetSubagent().GetSession() != "" })
	var r ui.Rect
	for _, a := range p.tt.AccessAll() {
		if a.Name == "部署脚本" && a.Role == ui.RoleGroup || a.Name == "部署脚本" && r.H == 0 {
			r = a.Bounds
		}
	}
	p.tt.ClickAt(ui.Point{X: r.X + 10, Y: r.Y + r.H/2})
	p.tt.Advance(time.Second)
	over, page := OverlayEndOf(p.key), EndOf(p.key)
	if over.Away.Peek() {
		t.Fatal("away as it opens")
	}
	p.tt.Wheel(ui.Point{X: 600, Y: 400}, 0, -3000, true, 0)
	p.tt.Advance(time.Second)
	if !over.Away.Peek() || page.Away.Peek() {
		t.Errorf("scrolled up, the overlay is away %v and the page %v", over.Away.Peek(), page.Away.Peek())
	}
	over.ToEnd()
	p.tt.Advance(time.Second)
	if over.Away.Peek() {
		t.Error("away after going to the end")
	}
}

func TestEditEntersAndCancels(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 3000)
	p.drafts.Update(p.scope, func(d composer.Draft) composer.Draft { d.Text = "原来的草稿"; return d })
	p.click(t, "编辑")
	p.has(t, "正在编辑第 1 轮的消息")
	if d := p.draft(); d.Text != "把时间线换成原生列表，然后跑一下测试。" || d.Edit == nil {
		t.Fatalf("draft %+v", d)
	}
	p.click(t, "取消")
	p.lacks(t, "正在编辑第")
	if d := p.draft(); d.Text != "原来的草稿" || d.Edit != nil {
		t.Errorf("draft %+v", d)
	}
	p.click(t, "编辑")
	p.tt.Key(0, ui.KeyEscape)
	p.tt.Advance(time.Second)
	if d := p.draft(); d.Text != "原来的草稿" || d.Edit != nil {
		t.Errorf("after Escape, draft %+v", d)
	}
}

func TestEditRestoresFiles(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 3000)
	p.click(t, "编辑")
	p.drafts.Update(p.scope, func(d composer.Draft) composer.Draft { d.Text = "只换列表，先不跑测试"; return d })
	p.tt.Advance(time.Second)
	p.click(t, "发送")
	p.has(t, "重发并回退文件？", "将清掉之后的 2 轮对话", "native/app/timeline/timeline.go", "不回退文件")
	p.click(t, "回退文件")
	if len(p.act.edits) != 1 || !p.act.edits[0].GetRestoreFiles() || p.act.edits[0].GetText() != "只换列表，先不跑测试" {
		t.Fatalf("edits %+v", p.act.edits)
	}
	p.has(t, "已重新发送", "已回退相关文件改动")
	p.lacks(t, "正在编辑第", "把时间线换成原生列表")
	if u := p.item(t, func(v *nodev1.Item) bool { return v.GetUser() != nil }); u.Value.Peek().GetUser().GetText() != "只换列表，先不跑测试" {
		t.Errorf("the message is %q", u.Value.Peek().GetUser().GetText())
	}
}

func TestEditSendsAndWithdraws(t *testing.T) {
	p := openPage(t, "vps/s5", 1200, 3000)
	p.click(t, "编辑")
	p.drafts.Update(p.scope, func(d composer.Draft) composer.Draft { d.Text = "短一点"; return d })
	p.tt.Advance(time.Second)
	p.click(t, "发送")
	p.has(t, "已重新发送", "短一点")
	p.lacks(t, "这一段很长")
	p.click(t, "编辑")
	p.drafts.Update(p.scope, func(d composer.Draft) composer.Draft { d.Text = ""; return d })
	p.tt.Advance(time.Second)
	p.click(t, "撤回")
	p.has(t, "撤回这条消息？")
	p.tt.Key(0, ui.KeyEscape)
	p.tt.Advance(time.Second)
	p.lacks(t, "撤回这条消息？")
	p.has(t, "正在编辑第 1 轮的消息")
	p.click(t, "撤回")
	if err := p.tt.Click("撤回"); err != nil {
		t.Fatal(err)
	}
	p.tt.Advance(time.Second)
	p.has(t, "已撤回消息")
	if slices.ContainsFunc(p.tl.Items.Peek(), func(it *state.Item) bool { return it.Value.Peek().GetUser() != nil }) {
		t.Error("the message stays")
	}
	if last := p.act.edits[len(p.act.edits)-1]; last.GetText() != "" {
		t.Errorf("withdrew with %q", last.GetText())
	}
}

func TestSelectionQuotes(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 3000)
	r, _ := p.tt.Find("列表第一项")
	// The pointer drags over the line's words.
	sel := func() {
		y := r.Y + r.H/2
		p.tt.Press(ui.Point{X: r.X + 2, Y: y}, 0)
		p.tt.MoveTo(ui.Point{X: r.X + 60, Y: y})
		p.tt.Release(ui.Point{X: r.X + 90, Y: y})
		p.tt.Advance(time.Second)
	}
	sel()
	p.has(t, "批注并加入对话", "在侧栏对话中提问")
	p.click(t, "在侧栏对话中提问")
	if len(p.asked) != 1 || p.asked[0] == "" {
		t.Errorf("asked %q", p.asked)
	}
	sel()
	p.click(t, "批注并加入对话")
	if !p.tt.Focused("批注") {
		t.Fatalf("the note has no focus: %q", p.tt.Texts())
	}
	p.tt.Type("改成三项")
	p.click(t, "加入对话")
	anns := annotations.Of(p.scope).Peek()
	if len(anns) != 1 || anns[0].Note != "改成三项" || !strings.Contains("列表第一项", anns[0].Quote) {
		t.Fatalf("annotations %+v", anns)
	}
	p.has(t, "移除引用 #1")
	p.lacks(t, "划词操作")
}

func TestDock(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	reply := p.item(t, func(v *nodev1.Item) bool { return v.GetText() != nil && v.GetTurn() == "t3" })
	annotations.Add(p.scope, reply.ID, "下面是一个 示例回复", "改短", nil)
	annotations.Add(p.scope, reply.ID, "列表第二项", "", nil)
	p.tt.Advance(time.Second)
	p.has(t, "移除引用 #1", "移除引用 #2", "清空引用", "改短")
	// Away from the reply, the chip brings it back.
	for range 20 {
		p.tt.Wheel(ui.Point{X: 600, Y: 300}, 0, -2000, true, 0)
	}
	p.tt.Advance(time.Second)
	p.tt.Hover("下面是一个 示例回复")
	p.tt.Advance(time.Second)
	if annotations.Hovered(p.scope).Peek() != reply.ID {
		t.Errorf("hovered %q", annotations.Hovered(p.scope).Peek())
	}
	p.tt.MoveTo(ui.Point{X: 600, Y: 10})
	p.tt.Advance(time.Second)
	before := p.tt.Stats()
	annotations.Hovered(p.scope).Set(reply.ID)
	p.tt.Advance(time.Second)
	if made := p.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("marking the reply made %d nodes", made)
	}
	p.click(t, "下面是一个 示例回复")
	if !p.inView("列表第一项") {
		t.Errorf("the reply is not in view")
	}
	p.click(t, "移除引用 #2")
	p.lacks(t, "移除引用 #2", "清空引用")
	annotations.Add(p.scope, reply.ID, "列表第二项", "", nil)
	p.tt.Advance(time.Second)
	p.click(t, "清空引用")
	p.lacks(t, "移除引用 #1")
}

func TestQuotesGoWithTheMessage(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	reply := p.item(t, func(v *nodev1.Item) bool { return v.GetText() != nil && v.GetTurn() == "t3" })
	annotations.Add(p.scope, reply.ID, "列表第一项", "改成三项", nil)
	p.tt.Advance(time.Second)
	p.click(t, "发送")
	items := p.tl.Items.Peek()
	sent := items[len(items)-3].Value.Peek().GetUser().GetText()
	if sent != "[引用]\n> 列表第一项\n批注：改成三项" || len(annotations.Of(p.scope).Peek()) != 0 {
		t.Errorf("sent %q, left %+v", sent, annotations.Of(p.scope).Peek())
	}
}

func TestReassign(t *testing.T) {
	p := openPage(t, "mac-mini/s1", 1200, 800)
	s2 := state.SessionKey{Node: "mac-mini", Session: "s2"}
	t.Cleanup(func() { annotations.Clear(scopeOf(s2)) })
	reply := p.item(t, func(v *nodev1.Item) bool { return v.GetText() != nil && v.GetTurn() == "t3" })
	loc := &annotations.Location{Node: "mac-mini", Workspace: "workspaces/trizano", Path: "src/main.go", StartLine: 3, EndLine: 4, Dirty: true}
	annotations.Add(p.scope, "file:src/main.go:3-4", "unsavedSnapshot123", "改名", loc)
	annotations.Add(p.scope, reply.ID, "列表第一项", "", nil)
	p.drafts.Update(p.scope, func(d composer.Draft) composer.Draft { d.Text = "留着"; return d })
	p.tt.Advance(time.Second)
	items := len(p.tl.Items.Peek())
	p.click(t, "改派引用 #1")
	p.has(t, "侧栏对话", "修复时间线滚动")
	p.tt.Key(0, ui.KeyEscape)
	p.tt.Advance(time.Second)
	if len(annotations.Of(p.scope).Peek()) != 2 || len(p.shown)+len(p.sided) != 0 {
		t.Fatalf("closed without a pick: %+v, shown %v", annotations.Of(p.scope).Peek(), p.shown)
	}
	p.click(t, "改派引用 #1")
	p.click(t, "修复时间线滚动")
	if moved := annotations.Of(scopeOf(s2)).Peek(); len(moved) != 1 || moved[0].Note != "改名" || moved[0].Location != loc || moved[0].Quote != "unsavedSnapshot123" {
		t.Errorf("s2's quotes %+v", moved)
	}
	if left := annotations.Of(p.scope).Peek(); len(left) != 1 || left[0].Quote != "列表第一项" || !slices.Equal(p.shown, []state.SessionKey{s2}) {
		t.Errorf("left %+v, shown %v", left, p.shown)
	}
	if p.drafts.Of(p.scope).Text != "留着" || len(p.tl.Items.Peek()) != items {
		t.Errorf("draft %q, %d items, were %d", p.drafts.Of(p.scope).Text, len(p.tl.Items.Peek()), items)
	}
	p.click(t, "改派引用 #1")
	p.has(t, "对话里的引用只能改派到侧栏对话")
	p.lacks(t, "修复时间线滚动")
	p.click(t, "侧栏对话")
	if len(p.sided) != 1 || p.sided[0].ItemID != reply.ID || len(annotations.Of(p.scope).Peek()) != 0 {
		t.Errorf("sided %+v, left %+v", p.sided, annotations.Of(p.scope).Peek())
	}
}

func TestPaneJump(t *testing.T) {
	p := openPage(t, "mac-mini/s2", 1200, 800)
	thought := p.item(t, func(v *nodev1.Item) bool { return v.GetReasoning() != nil && v.GetTurn() == "t5" })
	Overlay(p.key).Set(&Subagent{Key: state.SessionKey{Node: "vps", Session: "s5"}})
	p.tt.Advance(time.Second)
	p.ps.ShowInTimeline(p.scope, thought.ID)
	p.tt.Advance(time.Second)
	if Overlay(p.key).Peek() != nil || !p.inView("先看现有的列表实现，再决定怎么换。") {
		t.Errorf("overlay %+v, texts %q", Overlay(p.key).Peek(), p.tt.Texts())
	}
	if _, ok := p.ps.TimelineJump(p.scope); ok {
		t.Error("the jump is not taken")
	}
}
