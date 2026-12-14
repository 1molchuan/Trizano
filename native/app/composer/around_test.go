package composer

// What the parts around the composer do, as the web's do:
//
//  1. The model chip names the model and its effort, and Fast; as the
//     footer narrows it gives up the effort, then the model, keeping the
//     agent's icon.                                              TestModelChip
//  2. The picker lists the agent's models, the one in use checked, the
//     hidden ones behind 显示更多; the rail greys out an agent that cannot
//     run and offers the others as handoffs, which close it and hand off.
//     TestPickerLists
//  3. Typing searches the models; the arrows move the highlight, which the
//     column and the footer follow; Enter picks and closes, the pick showing
//     at once while the node applies it.                         TestPickerSearch
//  4. A pick the node refuses goes back to what the session has, with a
//     toast.                                                      TestPickerRefused
//  5. A level of the column, Fast and a switch of the footer set the option
//     of the model, the picker staying open.                      TestPickerOptions
//  6. ⌘⇧M opens and closes the picker; a catalog older than ten minutes is
//     probed again as it opens.                                   TestPickerShortcut
//  7. In a narrow window the levels stack under the list.        TestPickerNarrow
//  8. The mode chip names the mode; its popover describes the mode under
//     the pointer and sets the one clicked; ⌘⇧A opens it.        TestModeMenu
//  9. The plan chip says 执行 or 计划 and flips the session's plan; an agent
//     that does not plan has none.                                TestPlanToggle
// 10. A tool approval waits over the input: Enter away from the input
//     allows it once, Esc denies it, its buttons and 更多 answer; in the
//     input Enter sends the text as a message.                    TestApproval
// 11. An answer takes the panel and the text it answered with away; a prompt
//     answered elsewhere goes at once, the input's own placeholder back; the
//     timeline changing elsewhere leaves the panel as it was.     TestPromptGoes
// 12. A question shows its choices with 1–9; a single choice moves on after
//     a moment, once however often it changes meanwhile, and not once
//     skipped; 上一题 brings back what was typed; the last 提交 answers them
//     all.                                                        TestQuestionSteps
// 13. The choices of a question of several toggle and what is typed joins
//     them; its header folds it.                                  TestMultiSelect
// 14. A question with no questions takes the text as its answer, through
//     the node's default option; an empty one is not sent; 跳过 declines.
//     TestFreeAnswer
// 15. A plan executes, or the text sends it back as 按意见修改; a long one
//     shows its start until 查看完整计划.                          TestPlan
// 16. Of several prompts, oldest first, ‹ i / N › steps through them, and
//     answering one shows the one in its place.                   TestSeveralPrompts
// 17. A timeline row leading to a prompt shows it with the keyboard, so
//     that Enter allows it.                                       TestShowPrompt
// 18. While the timeline is away from its end the panel is one bar that
//     answers nothing and goes back to the end.                   TestCollapsedPrompt
// 19. The turn's steps show as 本轮步骤 d/n, which opens them; a new
//     message ends them.                                          TestTodosDock
// 20. 运行中 1 opens the subagent running; with several it lists them; it
//     goes as they end.                                           TestSubagentsDock
// 21. The ring tells how full the context is, warning at 75% and 90%, and
//     opens the context popover; the telemetry says what is known of the
//     context, the cache, speed and cost.                         TestContextAndTelemetry
// 22. Under the subagent overlay a delegated session takes follow-ups, as
//     its placeholder says, one gone says so, and a native subagent can only
//     be stopped, while it runs.                                  TestSubagentComposer
// 23. A discussion room's footer holds, in place of the agent's pickers, the
//     capsule of its mode and size and "立即总结", which sends /summarize,
//     steering the turn that runs; it waits while the room is idle with no
//     entry; a failure says so.                                    TestDiscussionFooter

import (
	"context"
	"errors"
	"image"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

var (
	s3 = state.SessionKey{Node: "mac-mini", Session: "s3"}
	s5 = state.SessionKey{Node: "vps", Session: "s5"}
)

// around records what the parts around the composer ask of the node, and
// answers through the fixture, but as told: updates fail with failUpdate.
type around struct {
	*recorder
	updates    []*nodev1.UpdateSessionRequest
	failUpdate error
	answers    []answered
	refreshes  int
}

type answered struct {
	item string
	a    state.Answer
}

func (a *around) Node(id string) *state.NodeClients {
	n := a.recorder.Node(id)
	n.Sessions, n.Agents = updating{n.Sessions, a}, listing{n.Agents, a}
	return n
}

func (a *around) Answer(key state.SessionKey, item string, ans state.Answer) {
	a.answers = append(a.answers, answered{item, ans})
	a.recorder.Actions.Answer(key, item, ans)
}

type updating struct {
	nodev1connect.SessionServiceClient
	a *around
}

func (u updating) UpdateSession(ctx context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.UpdateSessionResponse, error) {
	u.a.updates = append(u.a.updates, req)
	if u.a.failUpdate != nil {
		return nil, u.a.failUpdate
	}
	return u.SessionServiceClient.UpdateSession(ctx, req)
}

type listing struct {
	nodev1connect.AgentServiceClient
	a *around
}

func (l listing) ListAgents(ctx context.Context, req *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	l.a.refreshes++
	return l.AgentServiceClient.ListAgents(ctx, req)
}

type rig struct {
	tt     *ui.Tester
	m      *state.App
	a      *around
	key    *ui.Signal[state.SessionKey]
	drafts *Drafts
	// away is the timeline away from its end; ask the prompt the button
	// 前往下方确认 shows.
	away    *ui.Signal[bool]
	ask     string
	opened  []Subagent
	handoff []string
	context int
	toEnd   int
}

// rig shows the composer of key, s1 at first, with what this package puts
// around it, at the foot of a window w wide, its timeline loaded.
func setupAround(t *testing.T, w float32) *rig {
	r := &rig{m: state.New(), a: &around{recorder: &recorder{}}, key: ui.NewSignal(s1), away: ui.NewSignal(false)}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		r.drafts = NewDrafts(new(store.Memory))
		drafts[st] = r.drafts
		r.a.Actions = fixture.NewInstant(r.m)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button("前往下方确认").OnClick(func() { ShowPrompt(r.key.Peek(), r.ask) })
			ui.DynamicOn(r.key.Get, func(k state.SessionKey) {
				ui.OnCleanup(r.a.Watch(k))
				View(r.m, r.a, k, Around(r.m, r.a, AroundHooks{
					OpenSubagent: func(sub Subagent) { r.opened = append(r.opened, sub) },
					Handoff:      func(_ *state.Session, agent string) { r.handoff = append(r.handoff, agent) },
					ShowContext:  func(*state.Session) { r.context++ },
				}), Hooks{Away: r.away.Get, ToEnd: func() { r.toEnd++ }})
			})
		})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, 800)
	r.tt.SetLocale(theme.Locale)
	r.tt.Frame()
	t.Cleanup(r.tt.Close)
	return r
}

func (r *rig) show(key state.SessionKey) {
	r.key.Set(key)
	r.tt.Frame()
}

func (r *rig) click(t *testing.T, label string) {
	t.Helper()
	if err := r.tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// open opens a popover from its anchor, its field taking the keys as the
// frame after shows it.
func (r *rig) open(t *testing.T, anchor string) {
	t.Helper()
	r.click(t, anchor)
	r.tt.Frame()
}

// press clicks the middle of what shows label: the Tester takes it for
// covered by what an ancestor clips away, which the pointer is not.
func (r *rig) press(t *testing.T, label string) {
	t.Helper()
	b, ok := r.tt.Find(label)
	if !ok {
		t.Fatalf("no %q among %q", label, r.tt.Texts())
	}
	r.tt.ClickAt(b.Center())
}

func (r *rig) has(t *testing.T, texts ...string) {
	t.Helper()
	for _, x := range texts {
		if !r.tt.HasExactText(x) {
			t.Fatalf("no %q among %q", x, r.tt.Texts())
		}
	}
}

func (r *rig) hasNot(t *testing.T, texts ...string) {
	t.Helper()
	for _, x := range texts {
		if r.tt.HasExactText(x) {
			t.Fatalf("%q shows among %q", x, r.tt.Texts())
		}
	}
}

func (r *rig) node(id string) *state.Node { return nodeOf(r.m, id) }

// change changes a session as the node would tell.
func (r *rig) change(key state.SessionKey, f func(*nodev1.Session)) {
	se := r.m.Session(key)
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	f(info)
	se.Info.Set(info)
	r.tt.Frame()
}

// put makes items the timeline of key.
func (r *rig) put(key state.SessionKey, items ...*nodev1.Item) {
	var all []*state.Item
	for _, it := range items {
		all = append(all, state.NewItem(it))
	}
	r.m.Timeline(key).Items.Set(all)
	// What is measured to lay out comes a frame later.
	r.tt.Advance(50 * time.Millisecond)
}

func (r *rig) text(key state.SessionKey) string {
	return r.drafts.Of(scopeOf(key.Node, key.Session)).Text
}

func (r *rig) focusInput(t *testing.T) {
	t.Helper()
	if err := r.tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) answer(t *testing.T, i int) answered {
	t.Helper()
	if len(r.a.answers) <= i {
		t.Fatalf("answers %+v, want %d", r.a.answers, i+1)
	}
	return r.a.answers[i]
}

var (
	once   = &nodev1.PromptOption{Id: "once", Label: "允许一次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE}
	always = &nodev1.PromptOption{Id: "always", Label: "始终允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS}
	refuse = &nodev1.PromptOption{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY}
	submit = &nodev1.PromptOption{Id: "submit", Label: "提交", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE}
	skipIt = &nodev1.PromptOption{Id: "skip", Label: "跳过", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY}
)

func promptItem(id string, p *nodev1.Prompt) *nodev1.Item {
	p.State = nodev1.PromptState_PROMPT_STATE_PENDING
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Prompt{Prompt: p}}
}

func approvalItem(id string, options ...*nodev1.PromptOption) *nodev1.Item {
	return promptItem(id, &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL, Title: "Bash " + id, Body: "go test ./...", Options: options})
}

func questionItem(id string, options []*nodev1.PromptOption, qs ...*nodev1.PromptQuestion) *nodev1.Item {
	return promptItem(id, &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_QUESTION, Title: "问题", Body: "你的名字？", Options: options, Questions: qs})
}

func choicesOf(labels ...string) []*nodev1.PromptChoice {
	var out []*nodev1.PromptChoice
	for _, l := range labels {
		out = append(out, &nodev1.PromptChoice{Label: l})
	}
	return out
}

func answersOf(a state.Answer) [][]string {
	var out [][]string
	for _, q := range a.Answers {
		out = append(out, q.GetAnswer())
	}
	return out
}

func TestModelChip(t *testing.T) {
	r := setupAround(t, 1200)
	r.has(t, "模型：Claude Code · Opus 5.5", "Opus 5.5", "高")
	r.hasNot(t, "Fast")
	r.change(s1, func(i *nodev1.Session) { i.Options = map[string]string{"effort": "high", "fast": "true"} })
	r.has(t, "Fast")
	r.tt.Resize(390, 800)
	r.has(t, "Opus 5.5")
	r.hasNot(t, "高")
	r.tt.Resize(330, 800)
	r.hasNot(t, "Opus 5.5")
	r.has(t, "模型：Claude Code · Opus 5.5")
}

func TestPickerLists(t *testing.T) {
	r := setupAround(t, 1200)
	mac := r.node("mac-mini")
	mac.Agents.Set(append(slices.Clone(mac.Agents.Peek()), &nodev1.Agent{Id: "copilot", Title: "GitHub Copilot", UnavailableReason: "没有找到 copilot 命令"}))
	r.open(t, "模型：Claude Code · Opus 5.5")
	r.has(t, "Opus 5.5", "Sonnet 5.5", "Haiku 5.5", "显示更多（1）")
	r.hasNot(t, "Opus 4")
	r.click(t, "显示更多（1）")
	r.has(t, "Opus 4", "有新版", "收起")
	if a, ok := r.tt.AccessNamed("GitHub Copilot"); !ok || !a.Disabled {
		t.Errorf("an agent that cannot run: %+v", a)
	}
	r.click(t, "GitHub Copilot")
	r.has(t, "搜索模型")
	r.click(t, "交接给 Codex")
	if !slices.Equal(r.handoff, []string{"codex"}) || r.tt.HasExactText("搜索模型") || len(r.a.updates) != 0 {
		t.Fatalf("handoffs %q, updates %v, open %v", r.handoff, r.a.updates, r.tt.HasExactText("搜索模型"))
	}
}

func TestPickerSearch(t *testing.T) {
	r := setupAround(t, 1200)
	r.open(t, "模型：Claude Code · Opus 5.5")
	r.tt.Type("son")
	r.has(t, "Sonnet 5.5")
	r.hasNot(t, "Haiku 5.5", "Ultracode")
	r.tt.Type("x")
	r.has(t, "没有匹配的模型")
	for range 4 {
		r.tt.Key(0, ui.KeyBackspace)
	}
	r.has(t, "Ultracode")
	// With nothing highlighted, the first Down highlights the first row.
	r.tt.Key(0, ui.KeyDown)
	r.has(t, "Ultracode")
	r.tt.Key(0, ui.KeyDown)
	r.hasNot(t, "Ultracode")
	r.has(t, "扩展思考")
	r.tt.Key(0, ui.KeyDown)
	r.has(t, "这个模型没有力度档位")
	r.a.hold = true
	r.tt.Key(0, ui.KeyEnter)
	r.has(t, "Haiku 5.5", "加载中")
	r.hasNot(t, "搜索模型", "Opus 5.5")
	r.a.release()
	r.tt.Frame()
	r.hasNot(t, "加载中")
	req := r.a.updates[0]
	if req.GetModel() != "haiku" || !maps.Equal(req.GetOptions(), map[string]string{"effort": ""}) || r.m.Session(s1).Info.Peek().GetModel() != "haiku" {
		t.Fatalf("update %v", req)
	}
}

func TestPickerRefused(t *testing.T) {
	r := setupAround(t, 1200)
	r.a.failUpdate = connect.NewError(connect.CodeFailedPrecondition, "会话正在运行")
	r.open(t, "模型：Claude Code · Opus 5.5")
	r.click(t, "Sonnet 5.5")
	r.tt.Frame()
	r.has(t, "无法切换模型", "Opus 5.5")
	r.hasNot(t, "Sonnet 5.5")
}

func TestPickerOptions(t *testing.T) {
	r := setupAround(t, 1200)
	r.open(t, "模型：Claude Code · Opus 5.5")
	r.click(t, "低")
	r.click(t, "Fast")
	r.click(t, "扩展思考")
	var got []map[string]string
	for _, u := range r.a.updates {
		if u.Model != nil {
			t.Fatalf("an option changed the model: %v", u)
		}
		got = append(got, u.GetOptions())
	}
	want := []map[string]string{{"effort": "low"}, {"fast": "true"}, {"thinking": "false"}}
	if !slices.EqualFunc(got, want, maps.Equal) {
		t.Fatalf("options %v", got)
	}
	r.has(t, "搜索模型", "低", "Fast")
}

// Older nodes forward Codex's seventh effort with an ID and description
// but no title. It must be selectable and stay visible on the model chip.
func TestPickerPersistentFromOlderNode(t *testing.T) {
	r := setupAround(t, 1200)
	mac := r.node("mac-mini")
	a := proto.Clone(agentOf(mac.Agents.Peek(), "codex")).(*nodev1.Agent)
	effort := &nodev1.AgentOption{
		Id: "reasoningEffort", Title: "思考力度", Role: nodev1.OptionRole_OPTION_ROLE_REASONING, DefaultValue: "medium",
		Choices: []*nodev1.OptionChoice{
			{Id: "low", Title: "Low"}, {Id: "medium", Title: "Medium"}, {Id: "high", Title: "High"},
			{Id: "xhigh", Title: "Extra high"}, {Id: "max", Title: "Max"}, {Id: "ultra", Title: "Ultra"},
			{Id: "persistent", Description: "Keep working on long-running tasks"},
		},
	}
	a.DefaultModel, a.Options = "gpt-6.3-astra", nil
	a.Models = []*nodev1.AgentModel{{Id: a.DefaultModel, Title: "GPT-6.3 Astra", Options: []*nodev1.AgentOption{effort}}}
	mac.Agents.Set([]*nodev1.Agent{a})
	r.change(s2, func(s *nodev1.Session) {
		s.Model, s.Options = a.DefaultModel, map[string]string{effort.Id: "ultra"}
	})
	r.show(s2)
	const chip = "模型：Codex · GPT-6.3 Astra"
	r.open(t, chip)
	r.has(t, "Ultra", "Persistent")
	r.click(t, "Persistent")
	if len(r.a.updates) != 1 || !maps.Equal(r.a.updates[0].GetOptions(), map[string]string{"reasoningEffort": "persistent"}) {
		t.Fatalf("updates %v", r.a.updates)
	}
	r.tt.Key(0, ui.KeyEscape)
	r.hasNot(t, "搜索模型")
	r.has(t, "Persistent")
	r.open(t, chip)
	if row, ok := r.tt.AccessNamed("Persistent"); !ok || !row.Checked {
		t.Fatalf("persistent selection: %+v", row)
	}
}

func TestPickerShortcut(t *testing.T) {
	r := setupAround(t, 1200)
	mac := r.node("mac-mini")
	var old []*nodev1.Agent
	for _, a := range mac.Agents.Peek() {
		a = proto.Clone(a).(*nodev1.Agent)
		a.CatalogTime = timestamppb.New(time.Now().Add(-time.Hour))
		old = append(old, a)
	}
	mac.Agents.Set(old)
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	r.has(t, "搜索模型")
	if r.a.refreshes != 1 || stale(mac.Agents.Peek()) {
		t.Fatalf("refreshes %d, stale %v", r.a.refreshes, stale(mac.Agents.Peek()))
	}
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	r.hasNot(t, "搜索模型")
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	if r.a.refreshes != 1 {
		t.Fatalf("a fresh catalog was probed again: %d", r.a.refreshes)
	}
}

func TestPickerNarrow(t *testing.T) {
	for _, w := range []float32{1200, 390} {
		r := setupAround(t, w)
		r.open(t, "模型：Claude Code · Opus 5.5")
		list, _ := r.tt.Find("Haiku 5.5")
		level, _ := r.tt.Find("低")
		if under := level.Y > list.Y+list.H; under != (w < phoneMax) {
			t.Errorf("%v wide: the levels at %v, the list's last at %v", w, level, list)
		}
	}
}

func TestModeMenu(t *testing.T) {
	r := setupAround(t, 1200)
	r.open(t, "权限：每次询问")
	r.has(t, "改文件和运行命令前都先问你")
	if err := r.tt.Hover("完全放行"); err != nil {
		t.Fatal(err)
	}
	r.has(t, "什么都不问，包括联网和删除文件")
	r.click(t, "完全放行")
	if len(r.a.updates) != 1 || r.a.updates[0].GetMode() != "full" {
		t.Fatalf("updates %v", r.a.updates)
	}
	r.has(t, "权限：完全放行")
	r.hasNot(t, "什么都不问，包括联网和删除文件")
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	r.has(t, "什么都不问，包括联网和删除文件")
}

func TestPlanToggle(t *testing.T) {
	r := setupAround(t, 1200)
	r.has(t, "执行")
	r.click(t, "计划模式")
	if len(r.a.updates) != 1 || !r.a.updates[0].GetPlan() {
		t.Fatalf("updates %v", r.a.updates)
	}
	r.has(t, "计划")
	if a, _ := r.tt.AccessNamed("计划模式"); !a.Checked {
		t.Errorf("plan mode on: %+v", a)
	}
	mac := r.node("mac-mini")
	agents := slices.Clone(mac.Agents.Peek())
	agents[0] = proto.Clone(agents[0]).(*nodev1.Agent)
	agents[0].SupportsPlan = false
	mac.Agents.Set(agents)
	r.tt.Frame()
	r.hasNot(t, "计划模式")
}

func TestApproval(t *testing.T) {
	r := setupAround(t, 1200)
	r.has(t, "运行命令", "rm -rf build/", "等待你的批准", "拒绝", "始终允许", "允许一次")
	r.focusInput(t)
	r.tt.Type("下一条")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.a.answers) != 0 || !slices.Equal(sentTexts(r.a.recorder), []string{"下一条"}) {
		t.Fatalf("answers %v, sent %q", r.a.answers, sentTexts(r.a.recorder))
	}
	r.focusInput(t)
	r.tt.Key(0, ui.KeyEscape)
	if len(r.a.answers) != 0 {
		t.Fatalf("Esc in the input answered %v", r.a.answers)
	}
	r.click(t, "等待你的批准")
	r.tt.Key(0, ui.KeyEnter)
	if a := r.answer(t, 0); a.a.Option != "allow" {
		t.Fatalf("Enter answered %+v", a)
	}
	r.show(s5)
	more := &nodev1.PromptOption{Id: "explain", Label: "先解释一下"}
	r.put(s5, approvalItem("a", once, always, refuse, more), approvalItem("b", once, refuse), approvalItem("c", once, always, refuse, more))
	r.tt.Key(0, ui.KeyEscape)
	r.click(t, "允许一次")
	r.click(t, "更多")
	r.click(t, "先解释一下")
	var got []string
	for _, a := range r.a.answers[1:] {
		got = append(got, a.item+":"+a.a.Option)
	}
	if !slices.Equal(got, []string{"a:deny", "b:once", "c:explain"}) {
		t.Fatalf("answers %q", got)
	}
}

func sentTexts(rec *recorder) []string {
	var out []string
	for _, r := range rec.sent {
		out = append(out, r.GetText())
	}
	return out
}

func TestPromptGoes(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s3)
	r.has(t, "周报用哪种格式？", "选一个，或者直接写你的回答")
	before := r.tt.Stats()
	t3 := r.m.Timeline(s3)
	t3.Items.Set(append(slices.Clip(t3.Items.Peek()), state.NewItem(&nodev1.Item{Id: "late", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "再补一句"}}})))
	r.tt.Frame()
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("the timeline changing elsewhere made %d elements", made)
	}
	// Answered elsewhere.
	q := r.m.Timeline(s3).Items.Peek()
	it := q[slices.IndexFunc(q, func(it *state.Item) bool { return it.Value.Peek().GetPrompt() != nil })]
	answeredItem := proto.Clone(it.Value.Peek()).(*nodev1.Item)
	answeredItem.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_ANSWERED
	it.Value.Set(answeredItem)
	r.tt.Frame()
	r.hasNot(t, "周报用哪种格式？", "选一个，或者直接写你的回答")
	r.has(t, "继续对话")
	// Answered here, with the text.
	r.show(s5)
	r.put(s5, questionItem("q", []*nodev1.PromptOption{submit}, &nodev1.PromptQuestion{Question: "叫什么？"}))
	r.focusInput(t)
	r.tt.Type("小明")
	r.click(t, "提交")
	if a := r.answer(t, 0); !slices.Equal(answersOf(a.a)[0], []string{"小明"}) || r.text(s5) != "" || r.tt.HasExactText("叫什么？") {
		t.Fatalf("answer %+v, text %q", a, r.text(s5))
	}
}

func TestQuestionSteps(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	r.put(s5, questionItem("q", []*nodev1.PromptOption{submit, skipIt},
		&nodev1.PromptQuestion{Header: "认证", Question: "用哪种认证？", Choices: choicesOf("OAuth", "Token")},
		&nodev1.PromptQuestion{Question: "要测试吗？", Choices: choicesOf("要", "不要")}))
	r.has(t, "认证", "用哪种认证？", "1/2", "选一个，或者直接写你的回答", "下一题")
	r.hasNot(t, "上一题")
	r.tt.Key(0, ui.Key1)
	r.tt.Advance(100 * time.Millisecond)
	r.tt.Key(0, ui.Key2)
	r.tt.Advance(150 * time.Millisecond)
	r.has(t, "用哪种认证？")
	r.tt.Advance(100 * time.Millisecond)
	r.has(t, "要测试吗？", "2/2", "提交", "上一题")
	r.focusInput(t)
	r.tt.Type("以后再说")
	r.click(t, "上一题")
	if a, _ := r.tt.AccessNamed("Token"); !a.Checked || r.text(s5) != "" {
		t.Fatalf("Token %+v, text %q", a, r.text(s5))
	}
	r.click(t, "下一题")
	if r.text(s5) != "以后再说" {
		t.Fatalf("the typed answer came back as %q", r.text(s5))
	}
	r.click(t, "提交")
	if a := r.answer(t, 0); a.a.Option != "submit" || !slices.EqualFunc(answersOf(a.a), [][]string{{"Token"}, {"以后再说"}}, slices.Equal) {
		t.Fatalf("answer %+v", a)
	}
	// A choice skipped before it moves on stays where it was.
	r.put(s5, questionItem("q2", []*nodev1.PromptOption{submit, skipIt},
		&nodev1.PromptQuestion{Question: "一？", Choices: choicesOf("甲")}, &nodev1.PromptQuestion{Question: "二？"}))
	r.tt.Key(0, ui.Key1)
	r.click(t, "跳过")
	r.tt.Advance(time.Second)
	if a := r.answer(t, 1); a.a.Option != "skip" || r.drafts.Of(scopeOf("vps", "s5")).Prompt.Index != 0 {
		t.Fatalf("answer %+v, draft %+v", a, r.drafts.Of(scopeOf("vps", "s5")).Prompt)
	}
}

func TestMultiSelect(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	r.put(s5, questionItem("q", []*nodev1.PromptOption{submit}, &nodev1.PromptQuestion{Header: "范围", Question: "改哪些？", MultiSelect: true, Choices: choicesOf("甲", "乙", "丙")}))
	r.has(t, "可多选")
	r.click(t, "甲")
	r.click(t, "乙")
	r.click(t, "甲")
	r.tt.Advance(time.Second)
	r.has(t, "改哪些？")
	r.focusInput(t)
	r.tt.Type("丁")
	if a, _ := r.tt.AccessNamed("乙"); !a.Checked {
		t.Errorf("a choice of several unpicked by typing: %+v", a)
	}
	r.click(t, "范围")
	r.hasNot(t, "甲")
	if a, _ := r.tt.AccessNamed("范围"); a.Expanded {
		t.Errorf("folded: %+v", a)
	}
	r.focusInput(t)
	r.tt.Key(0, ui.KeyEnter)
	if a := r.answer(t, 0); !slices.Equal(answersOf(a.a)[0], []string{"乙", "丁"}) {
		t.Fatalf("answer %+v", a)
	}
}

func TestFreeAnswer(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	r.put(s5, questionItem("q", nil))
	r.has(t, "问题", "你的名字？", "写下你的回答")
	r.hasNot(t, "跳过")
	r.focusInput(t)
	r.tt.Type("   ")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.a.answers) != 0 {
		t.Fatalf("an empty answer went: %+v", r.a.answers)
	}
	r.tt.Type("小明  ")
	r.tt.Key(0, ui.KeyEnter)
	if a := r.answer(t, 0); a.a.Option != "" || a.a.Text != "小明" {
		t.Fatalf("answer %+v", a)
	}
	r.put(s5, questionItem("q2", []*nodev1.PromptOption{submit, skipIt}))
	r.click(t, "跳过")
	if a := r.answer(t, 1); a.a.Option != "skip" {
		t.Fatalf("answer %+v", a)
	}
}

func TestPlan(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	plan := func(id string, lines int) *nodev1.Item {
		return promptItem(id, &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_PLAN, Title: "计划", Body: strings.Repeat("- 一步\n", lines), Options: []*nodev1.PromptOption{
			{Id: "run", Label: "执行计划", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: "auto", Label: "执行并自动接受编辑", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS},
			{Id: "keep", Label: "继续完善", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		}})
	}
	r.put(s5, plan("p", 40))
	r.has(t, "OpenCode 提出了计划", "继续完善", "执行计划", "写下修改意见，或直接执行计划", "查看完整计划")
	r.press(t, "查看完整计划")
	r.has(t, "收起计划")
	r.focusInput(t)
	r.tt.Type("先别删文件")
	r.has(t, "按意见修改")
	r.tt.Key(0, ui.KeyEnter)
	if a := r.answer(t, 0); a.a.Option != "keep" || a.a.Text != "先别删文件" || r.text(s5) != "" {
		t.Fatalf("answer %+v, text %q", a, r.text(s5))
	}
	r.put(s5, plan("p2", 2))
	r.hasNot(t, "查看完整计划")
	r.click(t, "更多执行方式")
	r.click(t, "执行并自动接受编辑")
	r.put(s5, plan("p3", 2))
	r.click(t, "执行计划")
	if a, b := r.answer(t, 1), r.answer(t, 2); a.a.Option != "auto" || b.a.Option != "run" {
		t.Fatalf("answers %+v %+v", a, b)
	}
}

func TestSeveralPrompts(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	done := approvalItem("d", once)
	done.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_ANSWERED
	r.put(s5, approvalItem("a", once, refuse), done, approvalItem("b", once, refuse), approvalItem("c", once, refuse))
	r.has(t, "Bash a", "1 / 3")
	r.click(t, "下一项待处理")
	r.has(t, "Bash b", "2 / 3")
	r.click(t, "允许一次")
	r.has(t, "Bash c", "2 / 2")
	r.click(t, "上一项待处理")
	r.has(t, "Bash a", "1 / 2")
	if a := r.answer(t, 0); a.item != "b" {
		t.Fatalf("answered %+v", a)
	}
}

func TestShowPrompt(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s5)
	r.put(s5, approvalItem("a", once, refuse), approvalItem("b", once, refuse))
	r.ask = "b"
	r.click(t, "前往下方确认")
	r.has(t, "Bash b", "2 / 2")
	if !r.tt.Focused("Bash b") {
		t.Fatal("the prompt led to does not take the keyboard")
	}
	r.tt.Key(0, ui.KeyEnter)
	if a := r.answer(t, 0); a.item != "b" || a.a.Option != "once" {
		t.Fatalf("answered %+v", a)
	}
}

func TestCollapsedPrompt(t *testing.T) {
	r := setupAround(t, 1200)
	r.away.Set(true)
	r.tt.Frame()
	r.has(t, "待批准", "运行命令", "回到底部并展开")
	r.hasNot(t, "允许一次", "rm -rf build/")
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Key(0, ui.KeyEscape)
	if len(r.a.answers) != 0 {
		t.Fatalf("the bar answered %+v", r.a.answers)
	}
	r.click(t, "回到底部并展开")
	items := r.m.Timeline(s1).Items.Peek()
	r.ask = items[slices.IndexFunc(items, func(it *state.Item) bool { return isPending(it.Value.Peek()) })].ID
	r.click(t, "前往下方确认")
	if r.toEnd != 2 {
		t.Fatalf("back to the end %d times", r.toEnd)
	}
}

func TestTodosDock(t *testing.T) {
	r := setupAround(t, 1200)
	r.click(t, "本轮步骤 1/3")
	r.has(t, "换成原生列表", "跑测试", "量内存")
	items := r.m.Timeline(s1).Items.Peek()
	todos := items[slices.IndexFunc(items, func(it *state.Item) bool {
		return it.Value.Peek().GetTodos() != nil && it.Value.Peek().GetTurn() == "t3"
	})]
	all := proto.Clone(todos.Value.Peek()).(*nodev1.Item)
	for _, td := range all.GetTodos().GetTodos() {
		td.State = nodev1.TodoState_TODO_STATE_COMPLETED
	}
	todos.Value.Set(all)
	r.tt.Frame()
	r.has(t, "已完成 3/3")
	r.focusInput(t)
	r.tt.Type("下一步")
	r.tt.Key(0, ui.KeyEnter)
	r.hasNot(t, "已完成 3/3", "换成原生列表")
}

func TestSubagentsDock(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s2)
	mac := r.node("mac-mini")
	task := mac.Tasks.Peek()[slices.IndexFunc(mac.Tasks.Peek(), func(t *state.Task) bool { return t.Info.Peek().GetKind() == nodev1.TaskKind_TASK_KIND_AGENT })]
	r.has(t, "运行中 1")
	r.click(t, "检查滚动锚点")
	if !slices.Equal(r.opened, []Subagent{{Tool: task.Info.Peek().GetToolItem()}}) {
		t.Fatalf("opened %+v", r.opened)
	}
	child := state.NewSession(state.SessionKey{Node: "mac-mini", Session: "c1"}, &nodev1.Session{
		Name: "sessions/c1", Title: "审一遍改动", State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: &nodev1.SessionParent{Session: "sessions/s2"},
		CreateTime: timestamppb.Now(), UpdateTime: timestamppb.Now(),
	})
	mac.Sessions.Set(append(slices.Clip(mac.Sessions.Peek()), child))
	r.tt.Frame()
	r.has(t, "运行中 2")
	r.click(t, "查看 2 个运行中的子代理")
	r.has(t, "检查滚动锚点")
	r.click(t, "审一遍改动")
	if r.opened[1] != (Subagent{Node: "mac-mini", Session: "c1"}) || r.tt.HasExactText("审一遍改动") {
		t.Fatalf("opened %+v", r.opened)
	}
	ended := proto.Clone(task.Info.Peek()).(*nodev1.Task)
	ended.State = nodev1.TaskState_TASK_STATE_COMPLETED
	task.Info.Set(ended)
	r.change(child.Key, func(i *nodev1.Session) { i.State = nodev1.SessionState_SESSION_STATE_IDLE })
	r.hasNot(t, "运行中 1", "运行中 2")
}

func TestContextAndTelemetry(t *testing.T) {
	r := setupAround(t, 1200)
	r.has(t, "上下文 31%", "CH 80%", "42.5 tok/s", "$0.42")
	if a, _ := r.tt.AccessNamed("上下文"); a.Description != "上下文 6.1万 / 20万（30.6%）" {
		t.Errorf("the ring says %q", a.Description)
	}
	tone := func() string { return toneAt(r.tt.Image(), r.ring()) }
	if got := tone(); got != "grey" {
		t.Errorf("at 31%% the ring is %s", got)
	}
	for _, c := range []struct {
		used int64
		want string
	}{{160_000, "amber"}, {190_000, "red"}} {
		r.change(s1, func(i *nodev1.Session) { i.Context.UsedTokens = c.used })
		if got := tone(); got != c.want {
			t.Errorf("at %d the ring is %s", c.used, got)
		}
	}
	r.change(s1, func(i *nodev1.Session) {
		i.Context = &nodev1.ContextUsage{TotalInputTokens: 3_000_000, CacheReadTokens: 97_000_000, LastTokensPerSec: 123.4, CostUsd: 0.0042}
	})
	r.has(t, "CH 97%", "123 tok/s", "$0.0042")
	r.hasNot(t, "上下文 31%")
	r.change(s1, func(i *nodev1.Session) { i.Context = nil })
	r.hasNot(t, "会话遥测状态")
	if a, _ := r.tt.AccessNamed("上下文"); a.Description != "上下文" {
		t.Errorf("the ring says %q", a.Description)
	}
	r.click(t, "上下文")
	if r.context != 1 {
		t.Fatalf("context popover opened %d times", r.context)
	}
}

// ring is where the ring's pie is, right of its middle and above it.
func (r *rig) ring() image.Point {
	b, _ := r.tt.Find("上下文")
	return image.Point{X: int(b.X + b.W/2 + 2), Y: int(b.Y + b.H/2 - 2)}
}

// toneAt names the hue of a pixel: grey, amber or red.
func toneAt(img *image.RGBA, p image.Point) string {
	c := img.RGBAAt(p.X, p.Y)
	r, g, b := int(c.R), int(c.G), int(c.B)
	switch {
	case r-g > 120:
		return "red"
	case r-b > 120 && g > 80:
		return "amber"
	case max(r, g, b)-min(r, g, b) < 24:
		return "grey"
	}
	return "other"
}

func TestSubagentComposer(t *testing.T) {
	m, a := state.New(), &around{recorder: &recorder{}}
	sub := ui.NewSignal(Subagent{Node: "vps", Session: "s5"})
	tt := ui.NewTester(func() {
		theme.Use()
		drafts[store.Use()] = NewDrafts(new(store.Memory))
		a.Actions = fixture.NewInstant(m)
		// s2's timeline holds its subagent's task.
		ui.OnCleanup(a.Watch(s2))
		ui.DynamicOn(sub.Get, func(v Subagent) { SubagentComposer(m, a, s2, v, Slots{}, Hooks{Away: func() bool { return false }}) })
		toast.Viewport()
		toast.Host()
	}, 1200, 800)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasExactText("继续和子代理对话") {
		t.Fatalf("a delegated session: %q", tt.Texts())
	}
	sub.Set(Subagent{Node: "vps", Session: "gone"})
	tt.Frame()
	if !tt.HasExactText("子代理会话不可用，关闭浮层后可在主会话继续") {
		t.Fatalf("a session gone: %q", tt.Texts())
	}
	mac := nodeOf(m, "mac-mini")
	task := mac.Tasks.Peek()[slices.IndexFunc(mac.Tasks.Peek(), func(t *state.Task) bool { return t.Info.Peek().GetKind() == nodev1.TaskKind_TASK_KIND_AGENT })]
	// Another session's tool may share this id. Stop follows s2 only.
	other := proto.Clone(task.Info.Peek()).(*nodev1.Task)
	other.Name = "sessions/s1/tasks/other"
	mac.Tasks.Set(append([]*state.Task{state.NewNamed(other)}, mac.Tasks.Peek()...))
	sub.Set(Subagent{Tool: task.Info.Peek().GetToolItem()})
	tt.Frame()
	if !tt.HasExactText("原生子代理不支持直接追问，关闭浮层后可在主会话继续") {
		t.Fatalf("a native subagent: %q", tt.Texts())
	}
	a.hold = true
	if err := tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	if a, _ := tt.AccessNamed("停止"); !a.Disabled {
		t.Errorf("stopping: %+v", a)
	}
	ended := proto.Clone(task.Info.Peek()).(*nodev1.Task)
	ended.State = nodev1.TaskState_TASK_STATE_COMPLETED
	task.Info.Set(ended)
	tt.Frame()
	if tt.HasExactText("停止") {
		t.Fatal("a subagent ended can still be stopped")
	}
}

func TestDiscussionFooter(t *testing.T) {
	r := setupAround(t, 1200)
	room := fixture.Room(r.a.Actions, r.m)
	r.show(room)
	r.has(t, "圆桌会诊 · 2 人", "立即总结")
	if _, ok := r.tt.AccessNamed("权限：每次询问"); ok || r.tt.HasText("Claude") {
		t.Errorf("an agent's pickers in a room: %q", r.tt.Texts())
	}
	r.click(t, "立即总结")
	if len(r.a.sent) != 1 || r.a.sent[0].GetText() != "/summarize" || r.a.sent[0].GetSession() != "sessions/d1" || r.a.sent[0].GetMode() != nodev1.SendMode_SEND_MODE_UNSPECIFIED {
		t.Fatalf("sent %v", r.a.sent)
	}
	// A room at work is steered; one that has said nothing and rests is not asked.
	r.change(room, func(i *nodev1.Session) { i.State = nodev1.SessionState_SESSION_STATE_RUNNING })
	r.click(t, "立即总结")
	if len(r.a.sent) != 2 || r.a.sent[1].GetMode() != nodev1.SendMode_SEND_MODE_STEER {
		t.Fatalf("sent %v", r.a.sent)
	}
	r.change(room, func(i *nodev1.Session) { i.State = nodev1.SessionState_SESSION_STATE_IDLE })
	r.m.Timeline(room).Items.Set(nil)
	r.tt.Frame()
	if a, _ := r.tt.AccessNamed("立即总结"); !a.Disabled {
		t.Error("it asks for the summary of nothing")
	}
	r.m.Timeline(room).Items.Set(append(r.m.Timeline(room).Items.Peek(), state.NewItem(&nodev1.Item{Id: "x", Body: &nodev1.Item_Discussion{Discussion: &nodev1.DiscussionEntry{Text: "发言"}}})))
	r.tt.Frame()
	r.a.failSend = errors.New("节点忙")
	r.click(t, "立即总结")
	r.has(t, "发送失败", "节点忙")
}

func TestFocusInput(t *testing.T) {
	r := setupAround(t, 1200)
	r.show(s1)
	if r.tt.Focused("消息") {
		t.Fatal("the input has the keyboard before it is given")
	}
	FocusInput(scopeOf(s1.Node, s1.Session))
	r.tt.Frame()
	if !r.tt.Focused("消息") {
		t.Error("the input did not take the keyboard")
	}
	// A session showing no composer has none to give it to.
	FocusInput(scopeOf(s2.Node, s2.Session))
}
