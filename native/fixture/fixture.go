// Package fixture fills a model with sample data and answers actions from
// memory, to work on views and test them without a hub.
package fixture

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Reply is what the fixture's agent answers every message with.
const Reply = "收到。下面是一个 **示例回复**，用来看流式输出：\n\n" +
	"1. 列表第一项\n2. 列表第二项，带 `行内代码`\n\n" +
	"```go\nfunc main() {\n\tfmt.Println(\"你好，Trizano\")\n}\n```\n\n" +
	"| 平台 | 状态 |\n|---|---|\n| 桌面 | 可用 |\n| 浏览器 | 可用 |\n"

type actions struct {
	m    *state.App
	c    *ui.Context
	next int
	// Tick is the pause between the chunks of a streamed reply; zero sends
	// the reply whole, at once, as tests want.
	tick time.Duration
}

// New fills m with sample nodes, sessions and timelines, and returns actions
// that change them as a hub would. Replies stream in. Call it while a view is
// made.
func New(m *state.App) state.Actions { return fill(m, 30*time.Millisecond) }

// NewInstant is New with replies that arrive whole, before Send returns.
func NewInstant(m *state.App) state.Actions { return fill(m, 0) }

func fill(m *state.App, tick time.Duration) state.Actions {
	a := &actions{m: m, c: ui.Current(), tick: tick}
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
	session := func(node, id, workspace, agent, title string, st nodev1.SessionState, attention bool, age time.Duration) *state.Session {
		return state.NewSession(state.SessionKey{Node: node, Session: id}, &nodev1.Session{
			Name: "sessions/" + id, Workspace: "workspaces/" + workspace, Agent: agent, Title: title,
			State: st, Attention: attention,
			CreateTime: timestamppb.New(now.Add(-age - time.Hour)), UpdateTime: timestamppb.New(now.Add(-age)),
		})
	}
	mac.Sessions.Set([]*state.Session{
		session("mac-mini", "s1", "trizano", "claude", "原生界面原型", nodev1.SessionState_SESSION_STATE_IDLE, false, time.Minute),
		session("mac-mini", "s2", "trizano", "codex", "修复时间线滚动", nodev1.SessionState_SESSION_STATE_RUNNING, false, 5*time.Minute),
		session("mac-mini", "s3", "notes", "claude", "整理周报", nodev1.SessionState_SESSION_STATE_IDLE, true, 3*time.Hour),
		session("mac-mini", "s4", "notes", "antigravity", "", nodev1.SessionState_SESSION_STATE_FAILED, false, 30*time.Hour),
	})
	vps.Sessions.Set([]*state.Session{
		session("vps", "s5", "site", "opencode", "部署脚本", nodev1.SessionState_SESSION_STATE_IDLE, false, 2*time.Hour),
	})
	home.Sessions.Set([]*state.Session{
		session("home", "s6", "photos", "claude", "整理相册", nodev1.SessionState_SESSION_STATE_IDLE, false, 26*time.Hour),
	})
	m.Nodes.Set([]*state.Node{mac, vps, home})
	m.Stream.Set(state.Live)
	return a
}

func (a *actions) Open(key state.SessionKey) {
	a.m.Open.Set(key)
	t := a.m.Timeline(key)
	if t.Loaded.Peek() {
		return
	}
	var items []*state.Item
	// s2 is long, for scrolling, and still running; its first turns are not
	// loaded. s1 waits for an approval, s3 for an answer, and s4 failed.
	turns, end := 1, map[string]string{"s1": "approval", "s2": "running", "s3": "question", "s4": "failed"}[key.Session]
	if key.Session == "s2" {
		turns = 60
		t.Earlier.Set(3)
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
	t.Loaded.Set(true)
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
