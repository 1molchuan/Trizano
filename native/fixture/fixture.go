// Package fixture fills a model with sample data and answers actions from
// memory, to work on views and test them without a hub.
package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// Reply is what the fixture's agent answers every message with.
const Reply = "收到。下面是一个 **示例回复**，用来看流式输出：\n\n" +
	"1. 列表第一项\n2. 列表第二项，带 `行内代码`\n\n" +
	"```go\nfunc main() {\n\tfmt.Println(\"你好，Trizano\")\n}\n```\n\n" +
	"| 平台 | 状态 |\n|---|---|\n| 桌面 | 可用 |\n| 浏览器 | 可用 |\n"

type actions struct {
	m    *state.App
	c    *ui.Context
	ctx  context.Context
	next int
	// Tick is the pause between the chunks of a streamed reply; zero sends
	// the reply whole, at once, as tests want.
	tick time.Duration
	// stored are the attachments uploaded, by id.
	stored map[string]stored
}

// stored is an attachment uploaded to the fixture's nodes.
type stored struct {
	name, mimeType string
	data           []byte
}

// New fills m with sample nodes, sessions and timelines, and returns actions
// that change them as a hub would. Replies stream in. Call it while a view is
// made; the model holds the samples as it returns.
func New(m *state.App) state.Actions { return fill(m, 30*time.Millisecond) }

// NewInstant is New with replies that arrive whole, before Send returns.
func NewInstant(m *state.App) state.Actions { return fill(m, 0) }

func fill(m *state.App, tick time.Duration) state.Actions {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	a := &actions{m: m, c: ui.Current(), ctx: ctx, tick: tick, stored: map[string]stored{}}
	// A hub's samples arrive as the stream connects. A watch's apply, which
	// runs at once, writes them, as a view's body may not.
	ui.Watch(func() bool { return m.Stream.Get() == state.Connecting }, func(connecting, _ bool) {
		if connecting {
			a.connect()
		}
	})
	return a
}

var (
	effort = &nodev1.AgentOption{
		Id: "effort", Title: "思考力度", Role: nodev1.OptionRole_OPTION_ROLE_REASONING, DefaultValue: "medium",
		Choices: []*nodev1.OptionChoice{{Id: "low", Title: "低"}, {Id: "medium", Title: "中"}, {Id: "high", Title: "高"}},
	}
	fast = &nodev1.AgentOption{
		Id: "fast", Title: "Fast", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: "off",
		Choices: []*nodev1.OptionChoice{{Id: "off", Title: "关"}, {Id: "on", Title: "开"}},
	}
	modes = []*nodev1.AgentMode{
		{Id: "ask", Title: "每次询问", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
		{Id: "edits", Title: "自动接受编辑", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
		{Id: "full", Title: "完全放行", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
	}
	commands = []*nodev1.SlashCommand{
		{Name: "compact", Description: "压缩上下文"},
		{Name: "review", Description: "审阅当前改动"},
		{Name: "init", Description: "生成 AGENTS.md"},
	}
	claude      = agent("claude", "Claude Code", []string{"opus", "sonnet", "haiku"}, effort)
	codex       = agent("codex", "Codex", []string{"gpt-5.5", "gpt-5.5-mini"}, effort, fast)
	antigravity = agent("antigravity", "Antigravity", []string{"gemini-3-pro", "gemini-3-flash"})
	opencode    = agent("opencode", "OpenCode", []string{"anthropic/claude-sonnet", "openai/gpt-5.5"})
)

// agent is a sample agent of the models given, the first the default, and
// of the options.
func agent(id, title string, models []string, options ...*nodev1.AgentOption) *nodev1.Agent {
	a := &nodev1.Agent{
		Id: id, Title: title, Version: "1.0.0", Modes: modes, DefaultModel: models[0], DefaultMode: modes[0].Id,
		Options: options, SupportsPlan: true, Commands: commands,
	}
	for _, m := range models {
		a.Models = append(a.Models, &nodev1.AgentModel{Id: m, Title: m})
	}
	return a
}

// connect fills the model as a hub answers a window that connects.
func (a *actions) connect() {
	m := a.m
	mac := state.NewNode("mac-mini", &hubv1.Node{Name: "nodes/mac-mini", Title: "Mac mini", State: hubv1.NodeState_NODE_STATE_ONLINE})
	vps := state.NewNode("vps", &hubv1.Node{Name: "nodes/vps", Title: "VPS", State: hubv1.NodeState_NODE_STATE_ONLINE})
	mac.Workspaces.Set([]*nodev1.Workspace{
		{Name: "workspaces/trizano", Title: "trizano", Path: "/Users/me/trizano"},
		{Name: "workspaces/notes", Title: "notes", Path: "/Users/me/notes"},
	})
	vps.Workspaces.Set([]*nodev1.Workspace{{Name: "workspaces/site", Title: "site", Path: "/srv/site"}})
	home := state.NewNode("home", &hubv1.Node{Name: "nodes/home", Title: "家里电脑", State: hubv1.NodeState_NODE_STATE_OFFLINE})
	home.Workspaces.Set([]*nodev1.Workspace{{Name: "workspaces/photos", Title: "photos", Path: "/data/photos"}})
	now := time.Now()
	session := func(node, id, workspace, agent, title string, st nodev1.SessionState, attention bool, age time.Duration, queued ...*nodev1.QueuedMessage) *state.Session {
		return state.NewSession(state.SessionKey{Node: node, Session: id}, &nodev1.Session{
			Name: "sessions/" + id, Workspace: "workspaces/" + workspace, Agent: agent, Title: title,
			State: st, Attention: attention, QueuedMessages: queued,
			CreateTime: timestamppb.New(now.Add(-age - time.Hour)), UpdateTime: timestamppb.New(now.Add(-age)),
		})
	}
	mac.Sessions.Set([]*state.Session{
		session("mac-mini", "s1", "trizano", "claude", "原生界面原型", nodev1.SessionState_SESSION_STATE_IDLE, false, time.Minute),
		// s2 holds two messages for its turn's end.
		session("mac-mini", "s2", "trizano", "codex", "修复时间线滚动", nodev1.SessionState_SESSION_STATE_RUNNING, false, 5*time.Minute,
			&nodev1.QueuedMessage{Id: "q1", Text: "跑完测试后请 [#Claude Code](trizano-delegate://local-self/claude) 审一遍改动", Mode: nodev1.SendMode_SEND_MODE_QUEUE},
			&nodev1.QueuedMessage{Id: "q2", Attachments: []*nodev1.Attachment{{Id: "a2", Name: "日志.txt", MimeType: "text/plain", Size: 2048}}, Mode: nodev1.SendMode_SEND_MODE_QUEUE}),
		session("mac-mini", "s3", "notes", "claude", "整理周报", nodev1.SessionState_SESSION_STATE_IDLE, true, 3*time.Hour),
		session("mac-mini", "s4", "notes", "antigravity", "", nodev1.SessionState_SESSION_STATE_FAILED, false, 30*time.Hour),
	})
	vps.Sessions.Set([]*state.Session{
		session("vps", "s5", "site", "opencode", "部署脚本", nodev1.SessionState_SESSION_STATE_IDLE, false, 2*time.Hour),
	})
	home.Sessions.Set([]*state.Session{
		session("home", "s6", "photos", "claude", "整理相册", nodev1.SessionState_SESSION_STATE_IDLE, false, 26*time.Hour),
	})
	mac.Agents.Set([]*nodev1.Agent{claude, codex, antigravity})
	vps.Agents.Set([]*nodev1.Agent{claude, opencode})
	home.Agents.Set([]*nodev1.Agent{claude, codex})
	mac.Terminals.Set([]*state.Terminal{state.NewNamed(&nodev1.Terminal{
		Name: "terminals/t1", Workspace: "workspaces/trizano", Title: "zsh", Shell: "zsh",
		State: nodev1.TerminalState_TERMINAL_STATE_RUNNING, CreateTime: timestamppb.New(now.Add(-time.Hour)),
	})})
	// s2's test run, in the background.
	mac.Tasks.Set([]*state.Task{state.NewNamed(&nodev1.Task{
		Name: "sessions/s2/tasks/k1", Kind: nodev1.TaskKind_TASK_KIND_SHELL, Title: "go test -race ./...",
		State: nodev1.TaskState_TASK_STATE_RUNNING, Background: true, Stoppable: true, CreateTime: timestamppb.New(now.Add(-2 * time.Minute)),
	})})
	window := func(id, name string, minutes int32, used float64, reset time.Duration) *nodev1.RateLimitWindow {
		return &nodev1.RateLimitWindow{Id: id, Name: name, WindowMinutes: minutes, UsedPercent: used, ResetTime: timestamppb.New(now.Add(reset))}
	}
	mac.RateLimits.Set(map[string]*nodev1.AgentRateLimits{
		"claude": {Agent: "claude", Plan: "Max", Status: nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK, UpdateTime: timestamppb.New(now),
			Windows: []*nodev1.RateLimitWindow{window("five_hour", "5 小时", 300, 42, 2*time.Hour), window("weekly", "每周", 7*24*60, 18, 4*24*time.Hour)}},
		"codex": {Agent: "codex", Plan: "Pro", Status: nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK, UpdateTime: timestamppb.New(now),
			Windows: []*nodev1.RateLimitWindow{window("five_hour", "5 小时", 300, 12, 3*time.Hour)}},
	})
	m.Nodes.Set([]*state.Node{mac, vps, home})
	m.Me.Set(&hubv1.Device{Name: "devices/d1", Title: "Trizano Native", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY})
	m.Pairings.Set([]*hubv1.Pairing{{
		Pairing: "p1", Title: "Safari · iPad", Kind: hubv1.DeviceKind_DEVICE_KIND_PASSKEY, Code: "482913", Proven: true,
		ExpireTime: timestamppb.New(now.Add(5 * time.Minute)),
	}})
	m.NotifyChannels.Set([]*hubv1.NotifyChannel{{
		Name: "channels/c1", Title: "Telegram", Enabled: true, Plugin: "telegram", Bot: "@trizano_bot",
		Events: []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_FAILED},
	}})
	m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.13.0"})
	m.Stream.Set(state.Live)
}

// Watch loads the timeline as the frame ends, so that a view's body may
// call it. The fixture's timelines stay loaded.
func (a *actions) Watch(key state.SessionKey) func() {
	a.c.Post(func() { a.load(key) })
	return func() {}
}

// load fills a session's timeline unless it is loaded.
func (a *actions) load(key state.SessionKey) *state.Timeline {
	t := a.m.Timeline(key)
	if t.Loaded.Peek() {
		return t
	}
	var items []*state.Item
	// s2 is long, for scrolling, and still running; its first turns are not
	// loaded. s1 waits for an approval, s3 for an answer, and s4 failed.
	turns, end := 1, map[string]string{"s1": "approval", "s2": "running", "s3": "question", "s4": "failed"}[key.Session]
	if key.Session == "s2" {
		turns = 60
		t.Earlier.Set(3)
		t.EarlierChanges.Set(&nodev1.FileChangeTotals{Paths: []string{"native/app/timeline/timeline.go", "native/state/state.go"}, Additions: 120, Deletions: 31})
	}
	for turn := range turns {
		e := end
		if turn < turns-1 {
			e = ""
		}
		for _, it := range a.turn(fmt.Sprintf("t%d", turn+1), e) {
			items = append(items, state.NewItem(it))
		}
	}
	if key.Session == "s5" {
		// Texts taller than a phone is wide, which a finger must still scroll.
		long := strings.Repeat("这一段很长，用来在手机上试滑动：手指按在大段文字上往上推，应该是滚动而不是选字。\n\n", 12)
		items = []*state.Item{
			state.NewItem(a.item("long", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: long}}})),
			state.NewItem(a.item("long", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: long + Reply + long}}})),
		}
	}
	t.Items.Set(items)
	t.Commands.Set(commands)
	t.Loaded.Set(true)
	return t
}

// turn is one turn: a message, thinking, tools and a reply, ended as end
// says: "approval" and "question" leave a prompt waiting for its answer,
// "failed" and "interrupted" end the turn so, "running" is still going, and
// anything else ends it.
func (a *actions) turn(turn, end string) []*nodev1.Item {
	exit, failed := int32(0), int32(1)
	items := []*nodev1.Item{
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "把时间线换成原生列表，然后跑一下测试。"}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "先看现有的列表实现，再决定怎么换。"}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Read", Kind: nodev1.ToolKind_TOOL_KIND_READ, Title: "native/app/timeline/timeline.go",
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: "package timeline\n\n// ...\n",
		}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Edit", Kind: nodev1.ToolKind_TOOL_KIND_EDIT, Title: "native/app/timeline/timeline.go",
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: []*nodev1.FileChange{{
				Path: "native/app/timeline/timeline.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE,
				UnifiedDiff: "@@ -10,3 +10,4 @@\n func View() {\n-\tui.Text(\"timeline\")\n+\tui.List(items, key, row).\n+\t\tFollowEnd()\n }\n",
				Additions:   2, Deletions: 1,
			}, {
				// Too large for a brief item: its diff was left out.
				Path: "native/fixture/fixture.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE,
				Additions: 1200, Deletions: 30, DiffBytes: 98304,
			}}}},
		}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "go test ./...",
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			// A brief output: the start and the end of 6 KiB.
			Output: "=== RUN   TestTimeline\n--- PASS: TestTimeline (0.01s)\n", OutputTail: "PASS\nok  \tgithub.com/1molchuan/trizano/native/app/timeline\t0.412s\n", OutputTotalBytes: 6144,
			Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "go test ./...", Cwd: "/Users/me/trizano/native", ExitCode: &exit}},
		}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Todos{Todos: &nodev1.TodoList{Todos: []*nodev1.Todo{
			{Text: "换成原生列表", State: nodev1.TodoState_TODO_STATE_COMPLETED},
			{Text: "跑测试", State: nodev1.TodoState_TODO_STATE_IN_PROGRESS},
			{Text: "量内存", State: nodev1.TodoState_TODO_STATE_PENDING},
		}}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: Reply}}}),
	}
	outcome := nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED
	switch end {
	case "approval":
		items[0].GetUser().Attachments = []*nodev1.Attachment{{Id: "a1", Name: "截图.png", MimeType: "image/png", Size: 48213}}
		sub := a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Task", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Title: "调研 MyGo 的虚拟列表",
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: "ui.List 只创建视野里的行，FollowEnd 跟随末尾。",
			Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{SubagentType: "Explore"}},
		}}})
		// A step of the subagent, which clients show inside it.
		child := a.item(turn, &nodev1.Item{ParentToolId: sub.Id, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Grep", Kind: nodev1.ToolKind_TOOL_KIND_SEARCH, Title: "子智能体内部的搜索", Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
		}}})
		return append(items, sub, child, a.item(turn, &nodev1.Item{Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind: nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL, State: nodev1.PromptState_PROMPT_STATE_PENDING,
			Title: "运行命令", Body: "rm -rf build/",
			Options: []*nodev1.PromptOption{
				{Id: "allow", Label: "允许一次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: "always", Label: "始终允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS},
				{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
		}}}))
	case "question":
		return append(items, a.item(turn, &nodev1.Item{Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind: nodev1.PromptKind_PROMPT_KIND_QUESTION, State: nodev1.PromptState_PROMPT_STATE_PENDING, Title: "智能体有问题",
			Options: []*nodev1.PromptOption{
				{Id: "submit", Label: "提交", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: "skip", Label: "不回答", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
			Questions: []*nodev1.PromptQuestion{{Header: "格式", Question: "周报用哪种格式？", Choices: []*nodev1.PromptChoice{
				{Label: "Markdown"}, {Label: "表格"}, {Label: "纯文本"},
			}}},
		}}}))
	case "running":
		return append(items,
			a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
				Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "go test -race ./...", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
				Output: "=== RUN   TestTimeline\n", Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "go test -race ./..."}},
			}}}),
			a.item(turn, &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "测试还在跑，", Streaming: true}}}))
	case "failed":
		items = append(items,
			a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
				Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "go build ./...", Status: nodev1.ToolStatus_TOOL_STATUS_FAILED,
				Output: "./main.go:12:2: undefined: ui.Lsit\n", Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "go build ./...", ExitCode: &failed}},
			}}}),
			a.item(turn, &nodev1.Item{Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, Text: "智能体进程退出：exit status 1"}}}))
		outcome = nodev1.TurnOutcome_TURN_OUTCOME_FAILED
	case "interrupted":
		items = append(items, a.item(turn, &nodev1.Item{Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, Text: "上下文快满了，已自动压缩"}}}))
		outcome = nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED
	}
	return append(items, a.item(turn, &nodev1.Item{Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: outcome}}}))
}

// item gives a body its place in the timeline.
func (a *actions) item(turn string, it *nodev1.Item) *nodev1.Item {
	a.next++
	it.Id, it.Turn, it.CreateTime = fmt.Sprintf("i%d", a.next), turn, timestamppb.Now()
	return it
}

func (a *actions) LoadEarlier(key state.SessionKey) {
	t := a.m.Timeline(key)
	var earlier []*state.Item
	for turn := range t.Earlier.Peek() {
		end := ""
		if turn == 0 {
			end = "interrupted"
		}
		for _, it := range a.turn(fmt.Sprintf("e%d", turn+1), end) {
			earlier = append(earlier, state.NewItem(it))
		}
	}
	t.Items.Set(append(earlier, t.Items.Peek()...))
	t.Earlier.Set(0)
}

func (a *actions) Send(key state.SessionKey, text string) {
	t := a.m.Timeline(key)
	a.next++
	turn := fmt.Sprintf("n%d", a.next)
	reply := state.NewItem(a.item(turn, &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Streaming: true}}}))
	t.Items.Set(append(t.Items.Peek(),
		state.NewItem(a.item(turn, &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: text}}})), reply))
	a.setState(key, nodev1.SessionState_SESSION_STATE_RUNNING)
	finish := func() {
		done := proto.Clone(reply.Value.Peek()).(*nodev1.Item)
		done.GetText().Text, done.GetText().Streaming = Reply, false
		reply.Text.Set(Reply)
		reply.Value.Set(done)
		t.Items.Set(append(t.Items.Peek(), state.NewItem(a.item(turn, &nodev1.Item{Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED}}}))))
		a.setState(key, nodev1.SessionState_SESSION_STATE_IDLE)
	}
	if a.tick == 0 {
		finish()
		return
	}
	go func() {
		for _, word := range strings.SplitAfter(Reply, " ") {
			time.Sleep(a.tick)
			a.c.Post(func() { reply.Text.Update(func(s string) string { return s + word }) })
		}
		a.c.Post(finish)
	}()
}

func (a *actions) Interrupt(key state.SessionKey) {
	a.setState(key, nodev1.SessionState_SESSION_STATE_IDLE)
}

func (a *actions) Answer(key state.SessionKey, item string, answer state.Answer) {
	for _, it := range a.m.Timeline(key).Items.Peek() {
		if it.ID != item {
			continue
		}
		answered := proto.Clone(it.Value.Peek()).(*nodev1.Item)
		p := answered.GetPrompt()
		p.State, p.AnswerOption, p.AnswerText = nodev1.PromptState_PROMPT_STATE_ANSWERED, answer.Option, answer.Text
		it.Value.Set(answered)
	}
}

func (a *actions) setState(key state.SessionKey, st nodev1.SessionState) {
	for _, n := range a.m.Nodes.Peek() {
		for _, se := range n.Sessions.Peek() {
			if se.Key != key {
				continue
			}
			info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
			info.State, info.UpdateTime = st, timestamppb.Now()
			se.Info.Set(info)
		}
	}
}

// hubURL is where the fixture's hub is, which no network reaches: its
// HTTP client answers from memory.
const hubURL = "http://fixture"

// Hub has an HTTP client alone, which stores attachments in memory (see
// RoundTrip); calling one of its clients panics, as this is a test double.
func (a *actions) Hub() *state.HubClients {
	return &state.HubClients{URL: hubURL, HTTP: &http.Client{Transport: a}}
}

// Node answers the calls views make of a node's sessions, workspaces and
// files from the model, changing it as the node's events would. The other
// clients, and the other methods of these, panic when called.
func (a *actions) Node(id string) *state.NodeClients {
	n := a.m.Nodes.Peek()[slices.IndexFunc(a.m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
	return &state.NodeClients{URL: hubURL + "/nodes/" + id, Sessions: sessions{a: a, n: n}, Workspaces: workspaces{n: n}, Files: files{}}
}

// RoundTrip is the hub's HTTP for the nodes' attachments: a POST to
// /nodes/{node}/attachments?name= stores one and answers as a node does,
// a GET of /nodes/{node}/attachments/{id} reads it. A file whose name
// starts with "fail" is refused, for the views' failed uploads.
func (a *actions) RoundTrip(req *http.Request) (*http.Response, error) {
	answer := func(status int, body []byte) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: req}, nil
	}
	if req.Method == http.MethodGet {
		at := strings.LastIndex(req.URL.Path, "/")
		return answer(http.StatusOK, a.stored[req.URL.Path[at+1:]].data)
	}
	name := req.URL.Query().Get("name")
	if strings.HasPrefix(name, "fail") {
		return answer(http.StatusRequestEntityTooLarge, []byte("附件太大\n"))
	}
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	a.next++
	id := fmt.Sprintf("att-%d", a.next)
	a.stored[id] = stored{name, req.Header.Get("Content-Type"), data}
	body, _ := json.Marshal(map[string]any{"id": id, "name": name, "mimeType": req.Header.Get("Content-Type"), "size": len(data)})
	return answer(http.StatusOK, body)
}

// scope is the Scope of a component: fn runs at once, on the main thread,
// as the fixture's clients answer from memory, and done right after it.
type scope struct {
	a   *actions
	ctx context.Context
}

func (a *actions) Scope() state.Scope {
	ctx, cancel := context.WithCancel(a.ctx)
	ui.OnCleanup(cancel)
	return scope{a, ctx}
}

func (s scope) Do(fn func(ctx context.Context) error, done func(err error)) func() {
	ctx, cancel := context.WithCancel(s.ctx)
	err := fn(ctx)
	if done != nil {
		done(err)
	} else if err != nil {
		s.a.m.Report(err)
	}
	return cancel
}

func (s scope) Post(fn func()) {
	s.a.c.Post(func() {
		if s.ctx.Err() == nil {
			fn()
		}
	})
}

func (a *actions) PutSession(node string, s *nodev1.Session) {
	for _, n := range a.m.Nodes.Peek() {
		if n.ID == node {
			n.PutSession(s)
		}
	}
}

// The fixture's nodes tell no events and are not reloaded.
func (a *actions) OnNodeEvent(func(string, *nodev1.Event)) func() { return func() {} }
func (a *actions) OnNodeReloaded(func(string, bool)) func()       { return func() {} }

// sessions is the SessionService of a node of the fixture's.
type sessions struct {
	nodev1connect.SessionServiceClient
	a *actions
	n *state.Node
}

func (s sessions) ListSessions(context.Context, *nodev1.ListSessionsRequest) (*nodev1.ListSessionsResponse, error) {
	res := &nodev1.ListSessionsResponse{}
	for _, se := range s.n.Sessions.Peek() {
		res.Sessions = append(res.Sessions, se.Info.Peek())
	}
	return res, nil
}

// CreateSession makes a session whose timeline holds its first turn alone.
func (s sessions) CreateSession(_ context.Context, req *nodev1.CreateSessionRequest) (*nodev1.CreateSessionResponse, error) {
	s.a.next++
	now := timestamppb.Now()
	info := &nodev1.Session{
		Name: fmt.Sprintf("sessions/n%d", s.a.next), Workspace: req.GetWorkspace(), Agent: req.GetAgent(), Title: req.GetTitle(),
		Model: req.GetModel(), Mode: req.GetMode(), Options: req.GetOptions(), Plan: req.GetPlan(),
		State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: now, UpdateTime: now,
	}
	s.n.PutSession(info)
	key := state.KeyOf(s.n.ID, info.Name)
	s.a.m.Timeline(key).Loaded.Set(true)
	if req.GetText() != "" {
		s.a.Send(key, req.GetText())
	}
	return &nodev1.CreateSessionResponse{Session: info}, nil
}

func (s sessions) UpdateSession(_ context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.UpdateSessionResponse, error) {
	se := s.a.m.Session(state.KeyOf(s.n.ID, req.GetName()))
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	if req.Title != nil {
		info.Title = req.GetTitle()
	}
	if req.Model != nil {
		info.Model = req.GetModel()
	}
	if req.Mode != nil {
		info.Mode = req.GetMode()
	}
	if req.Plan != nil {
		info.Plan = req.GetPlan()
	}
	if req.Pinned != nil {
		info.Pinned = req.GetPinned()
	}
	if req.Archived != nil {
		info.ArchiveTime = nil
		if req.GetArchived() {
			info.ArchiveTime = timestamppb.Now()
		}
	}
	if len(req.GetOptions()) > 0 && info.Options == nil {
		info.Options = map[string]string{}
	}
	for k, v := range req.GetOptions() {
		info.Options[k] = v
		if v == "" {
			delete(info.Options, k)
		}
	}
	info.UpdateTime = timestamppb.Now()
	se.Info.Set(info)
	return &nodev1.UpdateSessionResponse{Session: info}, nil
}

// DeleteSession takes the session out, with its tasks.
func (s sessions) DeleteSession(_ context.Context, req *nodev1.DeleteSessionRequest) (*nodev1.DeleteSessionResponse, error) {
	key := state.KeyOf(s.n.ID, req.GetName())
	s.n.Sessions.Set(slices.DeleteFunc(slices.Clone(s.n.Sessions.Peek()), func(se *state.Session) bool { return se.Key == key }))
	s.n.Tasks.Set(slices.DeleteFunc(slices.Clone(s.n.Tasks.Peek()), func(t *state.Task) bool {
		return strings.HasPrefix(t.Name, req.GetName()+"/tasks/")
	}))
	return &nodev1.DeleteSessionResponse{}, nil
}

// GetSessionView answers with the timeline as Watch loads it.
func (s sessions) GetSessionView(_ context.Context, req *nodev1.GetSessionViewRequest) (*nodev1.GetSessionViewResponse, error) {
	se := s.a.m.Session(state.KeyOf(s.n.ID, req.GetName()))
	t := s.a.load(se.Key)
	res := &nodev1.GetSessionViewResponse{
		Session: se.Info.Peek(), EarlierTurns: int32(t.Earlier.Peek()), EarlierChanges: t.EarlierChanges.Peek(), Commands: t.Commands.Peek(),
	}
	for _, it := range t.Items.Peek() {
		res.Items = append(res.Items, it.Value.Peek())
	}
	return res, nil
}

// SendMessage sends as Send does, or with a turn running holds the message
// in the session's queue unless it steers the turn.
func (s sessions) SendMessage(_ context.Context, req *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	se := s.a.m.Session(state.KeyOf(s.n.ID, req.GetSession()))
	if se.Info.Peek().GetState() != nodev1.SessionState_SESSION_STATE_RUNNING || req.GetMode() == nodev1.SendMode_SEND_MODE_STEER {
		s.a.Send(se.Key, req.GetText())
		return &nodev1.SendMessageResponse{}, nil
	}
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	s.a.next++
	q := &nodev1.QueuedMessage{Id: fmt.Sprintf("q-%d", s.a.next), Text: req.GetText(), Mode: nodev1.SendMode_SEND_MODE_QUEUE}
	for _, id := range req.GetAttachments() {
		f := s.a.stored[id]
		q.Attachments = append(q.Attachments, &nodev1.Attachment{Id: id, Name: f.name, MimeType: f.mimeType, Size: int64(len(f.data))})
	}
	info.QueuedMessages, info.UpdateTime = append(info.QueuedMessages, q), timestamppb.Now()
	se.Info.Set(info)
	return &nodev1.SendMessageResponse{}, nil
}

// Interrupt stops the turn and keeps it.
func (s sessions) Interrupt(_ context.Context, req *nodev1.InterruptRequest) (*nodev1.InterruptResponse, error) {
	s.a.Interrupt(state.KeyOf(s.n.ID, req.GetSession()))
	return &nodev1.InterruptResponse{}, nil
}

// unqueue takes a message out of a session's queue, and returns it and
// the session as it is then.
func (s sessions) unqueue(session, id string) (*nodev1.QueuedMessage, *nodev1.Session) {
	se := s.a.m.Session(state.KeyOf(s.n.ID, session))
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	i := slices.IndexFunc(info.QueuedMessages, func(q *nodev1.QueuedMessage) bool { return q.GetId() == id })
	q := info.QueuedMessages[i]
	info.QueuedMessages, info.UpdateTime = slices.Delete(info.QueuedMessages, i, i+1), timestamppb.Now()
	se.Info.Set(info)
	return q, info
}

func (s sessions) DeleteQueuedMessage(_ context.Context, req *nodev1.DeleteQueuedMessageRequest) (*nodev1.DeleteQueuedMessageResponse, error) {
	_, info := s.unqueue(req.GetSession(), req.GetId())
	return &nodev1.DeleteQueuedMessageResponse{Session: info}, nil
}

// UpdateQueuedMessage steers the turn with the message, out of the queue.
func (s sessions) UpdateQueuedMessage(_ context.Context, req *nodev1.UpdateQueuedMessageRequest) (*nodev1.UpdateQueuedMessageResponse, error) {
	q, _ := s.unqueue(req.GetSession(), req.GetId())
	key := state.KeyOf(s.n.ID, req.GetSession())
	s.a.Send(key, q.GetText())
	return &nodev1.UpdateQueuedMessageResponse{Session: s.a.m.Session(key).Info.Peek()}, nil
}

// ListSkills answers a skill of every workspace's.
func (s sessions) ListSkills(context.Context, *nodev1.ListSkillsRequest) (*nodev1.ListSkillsResponse, error) {
	return &nodev1.ListSkillsResponse{Skills: []*nodev1.Skill{{Name: "trizano-delegation", Description: "委派子任务给其他智能体", Source: "global"}}}, nil
}

// files is the FileService of a node of the fixture's, whose workspaces
// all hold sampleFiles.
type files struct {
	nodev1connect.FileServiceClient
}

var sampleFiles = []string{"README.md", "native/app/composer/composer.go", "native/app/timeline/timeline.go", "native/state/state.go", "web/src/lib/composerDoc.ts", "docs/设计说明.md"}

// SearchFiles matches the paths holding the query's runes in order, as a
// node's fuzzy match does, with the bytes of the runes matched.
func (files) SearchFiles(_ context.Context, req *nodev1.SearchFilesRequest) (*nodev1.SearchFilesResponse, error) {
	res := &nodev1.SearchFilesResponse{}
	for _, p := range sampleFiles {
		q := []rune(strings.ToLower(req.GetQuery()))
		var at []int32
		for b, r := range strings.ToLower(p) {
			if len(at) < len(q) && r == q[len(at)] {
				at = append(at, int32(b))
			}
		}
		if len(at) == len(q) && len(res.Matches) < int(req.GetLimit()) {
			res.Matches = append(res.Matches, &nodev1.FileMatch{Path: p, Positions: at})
		}
	}
	return res, nil
}

// workspaces is the WorkspaceService of a node of the fixture's.
type workspaces struct {
	nodev1connect.WorkspaceServiceClient
	n *state.Node
}

func (w workspaces) ListWorkspaces(context.Context, *nodev1.ListWorkspacesRequest) (*nodev1.ListWorkspacesResponse, error) {
	return &nodev1.ListWorkspacesResponse{Workspaces: w.n.Workspaces.Peek()}, nil
}
