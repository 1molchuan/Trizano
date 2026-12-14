// Package fixture fills a model with sample data and answers actions from
// memory, to work on views and test them without a hub.
package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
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
	// started are the directories the terminals were asked to start in, by name.
	started map[string]string
	// prices are the hub's price list: the built-in ones, and the custom
	// ones SetPricing took.
	prices []*hubv1.ModelPrice
	// fs is what the nodes' directories hold (workspace.go).
	fs filesystem
	// disk is the workspaces' files and their review (files.go).
	disk disk
	// events and reloads are the hooks of OnNodeEvent and OnNodeReloaded,
	// which Emit and Reload call.
	events  []*func(string, *nodev1.Event)
	reloads []*func(string, bool)
	// modes are the workspace's discussion modes (discussion.go).
	modes []*nodev1.DiscussionModeInfo
	// watched counts the views that watch each timeline.
	watched map[state.SessionKey]int
	// systems are the nodes' SystemServices, by node id (machines.go).
	systems map[string]*System
	// Tick is the pause between the chunks of a streamed reply; zero sends
	// the reply whole, at once, as tests want.
	tick time.Duration
	// whole are the items the timelines hold in brief, whole, by id, as
	// GetItemDetails answers.
	whole map[string]*nodev1.Item
	// stored are the attachments uploaded, by id.
	stored map[string]stored
	// earlier are the turns of the timelines not loaded yet, which
	// LoadEarlier loads and SearchItems searches.
	earlier map[state.SessionKey][]*state.Item
	// sh runs the terminals, made as first needed.
	sh         *Shells
	shellsOnce sync.Once
	// devices are the hub's devices (DeviceService), plugins its
	// notification plugins (NotifyService), and signedOut whether this
	// device signed out or was removed, which the hub's next answer tells.
	devices   []*hubv1.Device
	plugins   []*hubv1.NotifyPlugin
	signedOut bool
	// lores are the nodes' project knowledge (knowledge.go).
	lores map[string]*lore
	// ports are the nodes' listening ports (ports.go), and async whether
	// calls run off the main thread (Async).
	ports ports
	async bool
	// langs are the nodes' language services (language.go).
	langs langs
	// formats are the nodes' format services (format.go).
	formats formats
	// outputs are what GetTaskOutput answers, and stopped the tasks StopTask
	// was asked to stop.
	outputs     map[string]taskOutput
	stopped     []string
	stopFailure error
	// withdrawn is the message an interrupt takes back, if any.
	withdrawn *nodev1.UserMessage
	// repo is Mac mini's trizano repository, made as it is first asked
	// (git.go).
	repo *repo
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
	a := &actions{m: m, c: ui.Current(), ctx: ctx, tick: tick, prices: slices.Clone(builtinPrices), watched: map[state.SessionKey]int{}, whole: map[string]*nodev1.Item{}, stored: map[string]stored{}, earlier: map[state.SessionKey][]*state.Item{}, disk: newDisk(),
		devices: sampleDevices(time.Now()), plugins: samplePlugins()}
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
		Choices: []*nodev1.OptionChoice{{Id: "low", Title: "低"}, {Id: "medium", Title: "中"}, {Id: "high", Title: "高", Description: "想得更久，更慢"}},
	}
	// tier is Codex's speed: Standard, or the priority tier.
	tier = &nodev1.AgentOption{
		Id: "service_tier", Title: "速度", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: "default",
		Choices: []*nodev1.OptionChoice{{Id: "default", Title: "Standard"}, {Id: "priority", Title: "Fast", Description: "更快，消耗更多额度"}},
	}
	// fast, thinking and ultracode are Claude's: a speed switch, thinking
	// the agent restarts for, and a toggle of a workflow.
	fast      = &nodev1.AgentOption{Id: "fast", Title: "Fast", Description: "更快的输出速度", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: "false"}
	thinking  = &nodev1.AgentOption{Id: "thinking", Title: "扩展思考", Role: nodev1.OptionRole_OPTION_ROLE_THINKING, DefaultValue: "true", Restarts: true}
	ultracode = &nodev1.AgentOption{Id: "ultracode", Title: "Ultracode", Description: "xhigh 力度 + 多智能体工作流编排", DefaultValue: "false"}
	modes     = []*nodev1.AgentMode{
		{Id: "ask", Title: "每次询问", Description: "改文件和运行命令前都先问你", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
		{Id: "edits", Title: "自动接受编辑", Description: "改文件不问，运行命令前问你", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
		{Id: "full", Title: "完全放行", Description: "什么都不问，包括联网和删除文件", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
	}
	commands = []*nodev1.SlashCommand{
		{Name: "compact", Description: "压缩上下文"},
		{Name: "review", Description: "审阅当前改动"},
		{Name: "init", Description: "生成 AGENTS.md"},
	}
	// Claude's models: opus with every kind of option, an older one behind
	// "more", which a newer supersedes.
	claude = agent("claude", "Claude Code", []*nodev1.AgentModel{
		{Id: "opus", Title: "Claude Opus 5.5", Description: "最强的模型，适合复杂任务", Options: []*nodev1.AgentOption{effort, fast, ultracode, thinking}},
		{Id: "sonnet", Title: "Claude Sonnet 5.5", Description: "日常任务的均衡之选", Options: []*nodev1.AgentOption{effort, thinking}},
		{Id: "haiku", Title: "Claude Haiku 5.5", Description: "最快的模型"},
		{Id: "opus-4", Title: "Claude Opus 4", Hidden: true, Upgrade: "opus"},
	})
	codex       = agent("codex", "Codex", models("gpt-5.5", "gpt-5.5-mini"), effort, tier)
	antigravity = agent("antigravity", "Antigravity", models("gemini-3-pro", "gemini-3-flash"))
	opencode    = agent("opencode", "OpenCode", models("anthropic/claude-sonnet", "openai/gpt-5.5"))
)

// agent is a sample agent of the models given, the first the default, and
// of the options, probed as the process started.
func agent(id, title string, models []*nodev1.AgentModel, options ...*nodev1.AgentOption) *nodev1.Agent {
	return &nodev1.Agent{
		Id: id, Title: title, Version: "1.0.0", Modes: modes, DefaultModel: models[0].Id, DefaultMode: modes[0].Id,
		Models: models, Options: options, SupportsPlan: true, Commands: commands, CatalogTime: timestamppb.Now(),
	}
}

// models are models of the ids given, titled by them.
func models(ids ...string) []*nodev1.AgentModel {
	var out []*nodev1.AgentModel
	for _, m := range ids {
		out = append(out, &nodev1.AgentModel{Id: m, Title: m})
	}
	return out
}

// connect fills the model as a hub answers a window that connects.
func (a *actions) connect() {
	m := a.m
	mac := state.NewNode("mac-mini", &hubv1.Node{Name: "nodes/mac-mini", Title: "Mac mini", State: hubv1.NodeState_NODE_STATE_ONLINE})
	vps := state.NewNode("vps", &hubv1.Node{Name: "nodes/vps", Title: "VPS", State: hubv1.NodeState_NODE_STATE_ONLINE, Kind: hubv1.NodeKind_NODE_KIND_SSH, SshHost: "vps"})
	mac.Workspaces.Set([]*nodev1.Workspace{
		{Name: "workspaces/trizano", Title: "trizano", Path: "/Users/me/trizano", Scripts: Scripts},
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
	album := session("home", "s6", "photos", "claude", "整理相册", nodev1.SessionState_SESSION_STATE_IDLE, false, 26*time.Hour)
	// A session handed off from another, at rest in plan mode.
	album.Info.Peek().Plan = true
	album.Info.Peek().Handoff = &nodev1.SessionHandoff{
		SourceNodeId: "mac-mini", SourceSession: "sessions/s3", SourceAgent: "codex", TargetAgent: "claude",
		SourceTotalTurns: 12, CutoffTurn: 10, IncludedTurns: 6, OmittedTurns: 4, Preview: "## 交接的上下文\n\n整理周报的前十轮。",
	}
	home.Sessions.Set([]*state.Session{album})
	// s1 runs Opus thinking hard and told its context; s2's turn has run a
	// while.
	s1, s2 := mac.Sessions.Peek()[0].Info.Peek(), mac.Sessions.Peek()[1]
	s1.Model, s1.Mode, s1.Options, s1.Context = "opus", "ask", map[string]string{"effort": "high"}, Context
	s2.Info.Peek().TurnStartTime = timestamppb.New(now.Add(-134 * time.Second))
	// s1 has a note and a plan of its workspace pinned, and a note since
	// deleted, which shows nowhere.
	mac.Sessions.Peek()[0].Info.Peek().KnowledgePins = []string{trizn + "/notes/n1", trizn + "/plans/native-ui", trizn + "/notes/gone"}
	mac.Agents.Set([]*nodev1.Agent{claude, codex, antigravity})
	vps.Agents.Set([]*nodev1.Agent{claude, opencode})
	home.Agents.Set([]*nodev1.Agent{claude, codex})
	mac.Terminals.Set([]*state.Terminal{state.NewNamed(&nodev1.Terminal{
		Name: "terminals/t1", Workspace: "workspaces/trizano", Title: "zsh", Shell: "zsh",
		State: nodev1.TerminalState_TERMINAL_STATE_RUNNING, CreateTime: timestamppb.New(now.Add(-time.Hour)),
	}), state.NewNamed(&nodev1.Terminal{
		// The terminal pane's, docked beside the chat.
		Name: "terminals/t2", Workspace: "workspaces/trizano", Title: "zsh", Shell: "zsh", Docked: true,
		State: nodev1.TerminalState_TERMINAL_STATE_RUNNING, CreateTime: timestamppb.New(now.Add(-30 * time.Minute)),
	})})
	// s2's test run, in the background.
	mac.Tasks.Set([]*state.Task{state.NewNamed(&nodev1.Task{
		Name: "sessions/s2/tasks/k1", Kind: nodev1.TaskKind_TASK_KIND_SHELL, Title: "go test -race ./...",
		State: nodev1.TaskState_TASK_STATE_RUNNING, Background: true, Stoppable: true, CreateTime: timestamppb.New(now.Add(-2 * time.Minute)),
	})})
	mac.Settings.Set(&nodev1.NodeSettings{TitleInstructions: "用简洁中文，以动词开头", DiscardBackupDays: proto.Int32(7)})
	vps.Settings.Set(&nodev1.NodeSettings{DisableAutoTitle: true, DiscardBackupDays: proto.Int32(7)})
	// What s2 ran before: a test that passed, one that failed and a server
	// stopped by hand, with the output the first one left.
	mac.Tasks.Set(append(mac.Tasks.Peek(),
		state.NewNamed(&nodev1.Task{
			Name: "sessions/s2/tasks/k3", Kind: nodev1.TaskKind_TASK_KIND_SHELL, Title: "go vet ./...", Summary: "没有发现问题",
			State: nodev1.TaskState_TASK_STATE_COMPLETED, Background: true, CreateTime: timestamppb.New(now.Add(-20 * time.Minute)), EndTime: timestamppb.New(now.Add(-19 * time.Minute)),
		}),
		state.NewNamed(&nodev1.Task{
			Name: "sessions/s2/tasks/k4", Kind: nodev1.TaskKind_TASK_KIND_SHELL, Title: "pnpm build", Summary: "构建失败：退出码 1",
			State: nodev1.TaskState_TASK_STATE_FAILED, Background: true, CreateTime: timestamppb.New(now.Add(-15 * time.Minute)), EndTime: timestamppb.New(now.Add(-14*time.Minute - 30*time.Second)),
		}),
		state.NewNamed(&nodev1.Task{
			Name: "sessions/s2/tasks/k5", Kind: nodev1.TaskKind_TASK_KIND_SHELL, Title: "vite dev server",
			State: nodev1.TaskState_TASK_STATE_STOPPED, Background: true, CreateTime: timestamppb.New(now.Add(-40 * time.Minute)), EndTime: timestamppb.New(now.Add(-30 * time.Minute)),
		})))
	a.outputs = map[string]taskOutput{
		"sessions/s2/tasks/k1": {text: "=== RUN   TestSession\n\x1b[32m--- PASS\x1b[0m: TestSession (0.12s)\n=== RUN   TestSync\n"},
		"sessions/s2/tasks/k3": {text: "ok  \tgithub.com/1molchuan/trizano/server/hub\t0.8s\n"},
	}
	// The servers the nodes listen with.
	a.ports.of("mac-mini").list = []*nodev1.ListeningPort{
		{Port: 5733, Pid: 4821, Process: "node", Cwd: "/Users/me/trizano/web", Workspace: "workspaces/trizano", Name: "Trizano · Vite"},
		{Port: 47900, Pid: 4790, Process: "trizano-carbon", Cwd: "/Users/me/trizano", Workspace: "workspaces/trizano", Name: ":47900"},
		{Port: 8080, Pid: 5110, Process: "python3", Cwd: "/Users/me/projects/alpha/", Name: "alpha"},
	}
	mac.RateLimits.Set(macLimits(now))
	vps.RateLimits.Set(vpsLimits(now))
	m.Nodes.Set(append([]*state.Node{mac, vps, home}, a.machines(mac, vps, home, now)...))
	m.Me.Set(&hubv1.Device{Name: "devices/d1", Title: "Trizano Native", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY})
	m.NotifyChannels.Set(sampleChannels(now))
	m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.13.0"})
	m.Entries.Set([]*hubv1.Entry{
		{Name: "entries/mac-mini", Title: "Mac mini", Origin: "https://mac-mini.example.net"},
		{Name: "entries/vps", Title: "VPS", Origin: "https://vps.example.com:8443"},
	})
	m.Stream.Set(state.Live)
}

// Watch loads the timeline as the frame ends, so that a view's body may
// call it. The fixture's timelines stay loaded.
func (a *actions) Watch(key state.SessionKey) func() {
	a.c.Post(func() { a.load(key) })
	a.watched[key]++
	return func() { a.watched[key]-- }
}

func (a *actions) Watching(key state.SessionKey) bool { return a.watched[key] > 0 }

// MathReply is the last reply of s6's, with math in it: inline and display formulas,
// and one that is wrong, which keeps its TeX.
const MathReply = "按拍摄时间排序，复杂度是 $O(n\\log n)$，其中 $n$ 是照片数。\n\n" +
	"去重用哈希表，期望的比较次数是：\n\n$$\n\\sum_{i=1}^{n} \\frac{1}{i} \\approx \\ln n + \\gamma\n$$\n\n" +
	"写错的公式保留源码：$\\frac{1}{$。"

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
	if key.Session == "s1" {
		turns = 3
	}
	if key.Session == "s2" {
		turns = 60
		t.Earlier.Set(3)
		for turn := range 3 {
			end := ""
			if turn == 0 {
				end = "interrupted"
			}
			for _, it := range a.turn(fmt.Sprintf("e%d", turn+1), end) {
				a.earlier[key] = append(a.earlier[key], state.NewItem(it))
			}
		}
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
	if key.Session == "s2" {
		// The subagent of the running turn runs as a task that can be stopped.
		sub := items[len(items)-4].Value.Peek()
		n := a.m.Nodes.Peek()[0]
		n.Tasks.Set(append(slices.Clip(n.Tasks.Peek()), state.NewNamed(&nodev1.Task{
			Name: "sessions/s2/tasks/k2", Kind: nodev1.TaskKind_TASK_KIND_AGENT, Title: sub.GetTool().GetTitle(), ToolItem: sub.Id,
			State: nodev1.TaskState_TASK_STATE_RUNNING, Stoppable: true, Summary: "对照网页的 scrollAnchor.ts",
		})))
	}
	if key.Session == "s6" {
		items = nil
		for _, it := range a.showcase() {
			items = append(items, state.NewItem(it))
		}
	}
	t.Items.Set(items)
	t.Commands.Set(commands)
	t.Loaded.Set(true)
	return t
}

// Long is a message of the fixture's longer than four lines, with a link to
// a delegation and one to a session.
const Long = "第一行：先看一下 [#Codex](trizano-delegate://mac-mini/codex) 上次的结论\n第二行\n第三行\n第四行\n第五行：再对照 [@部署脚本](trizano-session://vps/sessions/s5) 的输出"

// showcase is s6's timeline: a plan, a discussion, a delegated session and
// its watch, and the context compacted.
func (a *actions) showcase() []*nodev1.Item {
	end := func(turn string) *nodev1.Item {
		return a.item(turn, &nodev1.Item{Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED, Duration: durationpb.New(12 * time.Second)}}})
	}
	user := func(turn, text string) *nodev1.Item {
		return a.item(turn, &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: text}}})
	}
	return []*nodev1.Item{
		user("p1", "先出个整理相册的计划。"),
		a.item("p1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Plan: true, Text: "## 整理相册\n\n1. 按年份建目录\n2. 去掉重复的照片\n3. 生成索引页"}}}),
		end("p1"),
		user("p2", Long),
		a.item("p2", &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "delegate", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Title: "部署脚本", Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{NodeId: "vps", Session: "sessions/s5"}},
		}}}),
		a.item("p2", &nodev1.Item{Body: &nodev1.Item_DiscussionProgress{DiscussionProgress: &nodev1.DiscussionProgress{Round: 1, PhaseName: "独立盲答", Participants: []*nodev1.ParticipantProgress{
			{ParticipantId: "a", ParticipantName: "架构师", Agent: "claude", State: "done"},
			{ParticipantId: "b", ParticipantName: "审稿人", Agent: "codex", State: "running"},
		}}}}),
		a.item("p2", &nodev1.Item{Body: &nodev1.Item_Discussion{Discussion: &nodev1.DiscussionEntry{
			ParticipantId: "a", ParticipantName: "架构师", Agent: "claude", Kind: nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS,
			Text: "按年份分目录最稳妥。", Stance: "赞成", Confidence: "high", DurationMs: 8200,
		}}}),
		a.item("p2", &nodev1.Item{Body: &nodev1.Item_DiscussionGraph{DiscussionGraph: &nodev1.DiscussionGraph{
			Stages: []string{"独立盲答", "交叉质询", "主席总结"}, ActiveStage: 1, EntryCount: 4, Artifacts: []string{"/data/photos/INDEX.md"},
		}}}),
		end("p2"),
		a.item("p3", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "[trizano watch]", WatchCallbacks: []*nodev1.WatchCallback{{
			NodeId: "vps", Session: "sessions/s5", Title: "部署脚本", Agent: "opencode", Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED,
		}}}}}),
		a.item("p3", &nodev1.Item{Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: nodev1.NoticeLevel_NOTICE_LEVEL_INFO, Text: "上下文已压缩"}}}),
		a.item("p3", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "部署脚本跑完了。"}}}),
		end("p3"),
		user("p4", "去重大概要比较多少次？"),
		a.item("p4", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: MathReply}}}),
		end("p4"),
	}
}

// turn is one turn: a message, thinking, tools and a reply, ended as end
// says: "approval" and "question" leave a prompt waiting for its answer,
// "failed" and "interrupted" end the turn so, "running" is still going, and
// anything else ends it.
func (a *actions) turn(turn, end string) []*nodev1.Item {
	exit, failed := int32(0), int32(1)
	items := []*nodev1.Item{
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "把时间线换成原生列表，然后跑一下测试。"}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "先看现有的列表实现，再决定怎么换。", Duration: durationpb.New(2400 * time.Millisecond)}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Read", Kind: nodev1.ToolKind_TOOL_KIND_READ, Title: "native/app/timeline/timeline.go",
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: "package timeline\n\n// ...\n",
		}}}),
		a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Grep", Kind: nodev1.ToolKind_TOOL_KIND_SEARCH, Title: "ui.List", Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Output: "native/app/timeline/timeline.go:88: ui.List(shown, key, row)\n",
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
	// The whole of what the brief items cut.
	edit, shell := items[4], items[5]
	whole := proto.Clone(edit).(*nodev1.Item)
	big := whole.GetTool().GetFileChanges().GetChanges()[1]
	big.DiffBytes, big.UnifiedDiff = 0, "@@ -1,2 +1,3 @@\n // Package fixture fills a model with sample data.\n-package fixture\n+package fixture // whole\n+\n"
	a.whole[edit.Id] = whole
	whole = proto.Clone(shell).(*nodev1.Item)
	wt := whole.GetTool()
	wt.Output, wt.OutputTail, wt.OutputTotalBytes = wt.Output+strings.Repeat("=== RUN   TestRow\n--- PASS: TestRow (0.00s)\n", 140)+wt.OutputTail, "", 0
	a.whole[shell.Id] = whole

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
		sub := a.item(turn, &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Task", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Title: "检查滚动锚点", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
			Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{SubagentType: "Explore"}},
		}}})
		return append(items, sub,
			a.item(turn, &nodev1.Item{ParentToolId: sub.Id, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
				Name: "Read", Kind: nodev1.ToolKind_TOOL_KIND_READ, Title: "native/app/timeline/scroll.go", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
			}}}),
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
	return append(items, a.item(turn, &nodev1.Item{Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{
		Outcome: outcome, Duration: durationpb.New(83 * time.Second), CostUsd: 0.0123, InputTokens: 900, OutputTokens: 300,
	}}}))
}

// item gives a body its place in the timeline.
func (a *actions) item(turn string, it *nodev1.Item) *nodev1.Item {
	a.next++
	it.Id, it.Turn, it.CreateTime = fmt.Sprintf("i%d", a.next), turn, timestamppb.Now()
	return it
}

func (a *actions) LoadEarlier(key state.SessionKey) {
	t := a.m.Timeline(key)
	t.Items.Set(append(a.earlier[key], t.Items.Peek()...))
	delete(a.earlier, key)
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

// Hub has the UsageService, the DeviceService and the AuthService of the
// settings (settings.go), the decisions of the NodeService, the
// NotifyService, the HubService's checks and upgrades, the
// OrchestrationService's handoff, and an HTTP client that keeps attachments
// in memory (see RoundTrip); calling another client panics, as this is a
// test double.
func (a *actions) Hub() *state.HubClients {
	return &state.HubClients{URL: HubURL, HTTP: &http.Client{Transport: a}, Usage: usage{a: a, prices: &a.prices}, Devices: devices{a: a}, Nodes: hubNodes{a: a},
		Orchestration: orchestration{a: a}, Auth: auth{a: a}, Notify: notifier{a: a}, Hub: hubUpdates{a: a}}
}

// images answers every request with an image, as an attachment's.
type images struct{}

func (images) RoundTrip(req *http.Request) (*http.Response, error) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(120 + y), B: 200, A: 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(&b), Request: req}, nil
}

// Node answers the calls views make of a node's sessions, workspaces,
// files and knowledge from the model, changing it as the node's events would, those of
// its usage service that tell its agents' limits, and the update of its
// settings. The other clients, and the other methods of these, panic when
// called.
func (a *actions) Node(id string) *state.NodeClients {
	n := a.m.Nodes.Peek()[slices.IndexFunc(a.m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
	return &state.NodeClients{URL: HubURL + "/nodes/" + id, Agents: agents{n: n}, Sessions: sessions{a: a, n: n}, Workspaces: workspaces{a: a, n: n}, Files: files{a: a, n: n}, Knowledge: knowledge{a: a, n: n}, Review: review{a: a, n: n}, Usage: nodeUsage{n: n}, Terminals: terminals{a: a, n: n}, Browser: a.browserClient(n), Ports: a.portsClient(id), Language: a.languageClient(id), Format: a.formatClient(n), Git: gitService{a: a, n: n}, System: system{SystemServiceClient: a.systems[id].client, n: n}}
}

// RoundTrip is the hub's HTTP for the nodes' attachments: a POST to
// /nodes/{node}/attachments?name= stores one and answers as a node does,
// a GET of /nodes/{node}/attachments/{id} reads it, or for one not stored,
// as those of the sample timelines, answers an image. A file whose name
// starts with "fail" is refused, for the views' failed uploads.
func (a *actions) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("Upgrade") == "websocket" {
		// The pipes carry no TLS, whatever the hub's address says.
		plain := req.Clone(req.Context())
		plain.URL.Scheme = "http"
		return a.shells().transport.RoundTrip(plain)
	}
	answer := func(status int, body []byte) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}, Request: req}, nil
	}
	if strings.HasPrefix(req.URL.Path, "/nodes/") && (strings.HasSuffix(req.URL.Path, "/raw") || strings.HasSuffix(req.URL.Path, "/media")) {
		return a.serveRaw(req)
	}
	if req.Method == http.MethodGet {
		f, ok := a.stored[req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]]
		if !ok {
			return images{}.RoundTrip(req)
		}
		return answer(http.StatusOK, f.data)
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
// as the fixture's clients answer from memory, and done right after it
// unless the answer signed the model out; after Async, off the main thread
// as a hub's do.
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
	epoch := s.a.m.Epoch.Peek()
	if s.a.async {
		go func() {
			err := fn(ctx)
			s.a.c.Post(func() {
				switch {
				case ctx.Err() != nil:
				case done != nil:
					done(err)
				case err != nil:
					s.a.m.Report(err)
				}
				cancel()
			})
		}()
		return cancel
	}
	err := fn(ctx)
	// The call is over, as a hub's ends: its context leaves the component's,
	// which would hold it as long as the component lives.
	cancel()
	switch {
	case s.a.m.Epoch.Peek() != epoch:
		// The answer signed the model out: it goes nowhere.
	case done != nil:
		done(err)
	case err != nil:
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

// The fixture's nodes tell the events Emit sends, and are reloaded as Reload
// says.
func (a *actions) OnNodeEvent(fn func(string, *nodev1.Event)) func() { return hook(&a.events, fn) }
func (a *actions) OnNodeReloaded(fn func(string, bool)) func()       { return hook(&a.reloads, fn) }

// RetryNodes loads the nodes whose load failed, as the hub's would at their
// hello: the fixture's are loaded once it takes the error off.
func (a *actions) RetryNodes() {
	for _, n := range a.m.Nodes.Peek() {
		n.LoadError.Set(nil)
	}
}

// hook adds fn to hooks, and returns what takes it out.
func hook[F any](hooks *[]*F, fn F) func() {
	p := &fn
	*hooks = append(*hooks, p)
	return func() { *hooks = slices.DeleteFunc(slices.Clone(*hooks), func(q *F) bool { return q == p }) }
}

// Emit tells the hooks of OnNodeEvent a node's event, as the hub would.
func Emit(act state.Actions, node string, ev *nodev1.Event) {
	for _, fn := range slices.Clone(act.(*actions).events) {
		(*fn)(node, ev)
	}
}

// Reload tells the hooks of OnNodeReloaded that a node was loaded whole again,
// or went.
func Reload(act state.Actions, node string, gone bool) {
	for _, fn := range slices.Clone(act.(*actions).reloads) {
		(*fn)(node, gone)
	}
}

// agents is the AgentService of a node of the fixture's.
type agents struct {
	nodev1connect.AgentServiceClient
	n *state.Node
}

// ListAgents answers the node's agents, probed now when asked to refresh.
func (s agents) ListAgents(_ context.Context, req *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	res := &nodev1.ListAgentsResponse{}
	for _, a := range s.n.Agents.Peek() {
		if req.GetRefresh() {
			a = proto.Clone(a).(*nodev1.Agent)
			a.CatalogTime = timestamppb.Now()
		}
		res.Agents = append(res.Agents, a)
	}
	return res, nil
}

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
		KnowledgePins: slices.Clone(req.GetKnowledgePins()),
		SideSessionOf: req.GetSideSessionOf(),
		State:         nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: now, UpdateTime: now,
	}
	if info.SideSessionOf != "" && !req.GetSkipSideContext() {
		info.Handoff = &nodev1.SessionHandoff{SourceSession: info.SideSessionOf, CutoffTurn: 1, SourceTotalTurns: 1, IncludedTurns: 1}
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
	if req.KnowledgePins != nil {
		info.KnowledgePins = req.GetKnowledgePins().GetNames()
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

// RegenerateSessionTitle names the session after its first message.
func (s sessions) RegenerateSessionTitle(_ context.Context, req *nodev1.RegenerateSessionTitleRequest) (*nodev1.RegenerateSessionTitleResponse, error) {
	se := s.a.m.Session(state.KeyOf(s.n.ID, req.GetName()))
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.Title, info.UpdateTime = "把时间线换成原生列表", timestamppb.Now()
	se.Info.Set(info)
	return &nodev1.RegenerateSessionTitleResponse{Session: info}, nil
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

// GetItemDetails answers with the whole of the items held in brief, and
// the others as they are held.
func (s sessions) GetItemDetails(_ context.Context, req *nodev1.GetItemDetailsRequest) (*nodev1.GetItemDetailsResponse, error) {
	res := &nodev1.GetItemDetailsResponse{}
	for _, it := range s.a.m.Timeline(state.KeyOf(s.n.ID, req.GetSession())).Items.Peek() {
		if !slices.Contains(req.GetItemIds(), it.ID) {
			continue
		}
		whole, ok := s.a.whole[it.ID]
		if !ok {
			whole = it.Value.Peek()
		}
		res.Items = append(res.Items, whole)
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
	return &nodev1.InterruptResponse{WithdrawnMessage: s.a.withdrawn}, nil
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

// DeleteWorkspace refuses a workspace that has sessions, as a node does.
func (w workspaces) DeleteWorkspace(_ context.Context, req *nodev1.DeleteWorkspaceRequest) (*nodev1.DeleteWorkspaceResponse, error) {
	for _, se := range w.n.Sessions.Peek() {
		if se.Info.Peek().GetWorkspace() == req.GetName() {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "工作区里还有会话")
		}
	}
	w.n.Workspaces.Set(slices.DeleteFunc(slices.Clone(w.n.Workspaces.Peek()), func(ws *nodev1.Workspace) bool { return ws.GetName() == req.GetName() }))
	return &nodev1.DeleteWorkspaceResponse{}, nil
}

// Sidebar adds to the samples what else the sidebar shows: a child that s1
// delegated, running for 95 s; a branch of s1's own; six older sessions in
// the VPS's site, for its 更多; a revision of s5's, for the test to mark
// seen before it, and its making 50 hours ago, for a sort by creation; and when the offline machine was last seen, today at
// 09:05; all of it as of now. Call it as the samples arrived, outside a
// view's body.
func Sidebar(m *state.App, now time.Time) {
	nodes := m.Nodes.Peek()
	mac, vps, home := nodes[0], nodes[1], nodes[2]
	s1 := mac.Sessions.Peek()[0]
	info := proto.Clone(s1.Info.Peek()).(*nodev1.Session)
	info.WorktreeBranch, info.WorktreePath = "feat/native", "/Users/me/trizano-native"
	s1.Info.Set(info)
	mac.PutSession(&nodev1.Session{
		Name: "sessions/c1", Workspace: "workspaces/trizano", Agent: "codex", Title: "调研虚拟列表",
		State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: &nodev1.SessionParent{Session: "sessions/s1"},
		CreateTime: timestamppb.New(now.Add(-2 * time.Minute)), UpdateTime: timestamppb.New(now.Add(-30 * time.Second)), TurnStartTime: timestamppb.New(now.Add(-95 * time.Second)),
	})
	for i := range 6 {
		age := time.Duration(i+3) * time.Hour
		vps.PutSession(&nodev1.Session{
			Name: fmt.Sprintf("sessions/o%d", i+1), Workspace: "workspaces/site", Agent: "claude", Title: fmt.Sprintf("旧会话 %d", i+1),
			State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: timestamppb.New(now.Add(-age - time.Hour)), UpdateTime: timestamppb.New(now.Add(-age)),
		})
	}
	s5 := vps.Sessions.Peek()[0]
	info = proto.Clone(s5.Info.Peek()).(*nodev1.Session)
	info.Rev, info.CreateTime = 5, timestamppb.New(now.Add(-50*time.Hour))
	s5.Info.Set(info)
	seen := proto.Clone(home.Info.Peek()).(*hubv1.Node)
	seen.LastSeenTime = timestamppb.New(time.Date(now.Year(), now.Month(), now.Day(), 9, 5, 0, 0, time.Local))
	home.Info.Set(seen)
}

// system is the SystemService of a node of the fixture's: its health is the
// System's (machines.go).
type system struct {
	nodev1connect.SystemServiceClient
	n *state.Node
}

// UpdateSettings takes the node's settings whole, as SettingsChanged tells,
// refusing a custom agent's id as the node does.
func (s system) UpdateSettings(_ context.Context, req *nodev1.UpdateSettingsRequest) (*nodev1.UpdateSettingsResponse, error) {
	for _, c := range req.GetSettings().GetCustomAgents() {
		if !customAgentID.MatchString(c.GetId()) {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("自定义智能体 ID %q 格式无效，只能包含小写字母、数字和 -", c.GetId()))
		}
	}
	s.n.Settings.Set(req.GetSettings())
	return &nodev1.UpdateSettingsResponse{Settings: req.GetSettings()}, nil
}
