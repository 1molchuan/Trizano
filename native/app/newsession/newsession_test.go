package newsession

// The page of a new session, as a user sees it in a pane of the stage:
//
//  1. The greeting follows the hour, and the header names the first
//     workspace of the first machine online, "新会话" with none
//     (TestGreetingAndHeader).
//  2. The machine chip lists the machines online alone; choosing one shows its
//     first workspace and its agent, and takes back a worktree
//     (TestMachineChoice).
//  3. The workspace chip lists the machine's workspaces; choosing one names it
//     in the header and takes back a worktree (TestWorkspaceChoice).
//  4. The route's machine, workspace and worktree are chosen at the start, the
//     worktree shown in a badge that its button takes back; a machine not
//     online gives way to the first (TestRouteHints).
//  5. With no machine online, no workspace or no usable agent the input says
//     so and takes no text, nothing sends, and what cannot be done has no
//     button (TestNothingToStartWith).
//  6. "添加工作区" opens the dialog of directories, and the workspace made is
//     the one chosen (TestAddWorkspace).
//  7. Enter makes the session with the workspace, the agent, model, mode, plan
//     and options, the text and the worktree; the pane shows it, and the
//     draft is empty (TestStartMakesTheSession).
//  8. A session that cannot be made keeps the text and says why
//     (TestFailedStartKeepsTheText).
//  9. Files attached upload to the machine and go with the first message
//     (TestAttachmentsGoWithTheMessage).
// 10. The text stays as the machine changes, the attachments stay with the
//     machine they were uploaded to, both stored as the web stores them
//     (TestDraftTextOutlivesTheMachine).
// 11. Choosing an agent, model, mode or plan keeps it for the machine; another
//     agent starts in its own mode; the next page starts with them
//     (TestPickersRememberTheChoice).
// 12. "原版 CLI" in the model picker opens the agent's own CLI in a terminal
//     and shows it (TestNativeCLI).
// 13. "讨论室" shows the setup of a discussion room in place of the agent's
//     pickers, the input waiting for a topic with the room's capsule in its
//     footer, "单智能体" gives the pickers back, and a route of kind discussion
//     starts in the room, on the mode it names (TestDiscussionKind).
// 13a. Enter in a room makes the session of the discussion agent, with the
//      title trimmed, the participants and the chair, the rounds and the worktree;
//      the pane shows it; a failure says "无法创建讨论室" and keeps the text; a
//      room the mode does not allow takes no input and says why (TestStartDiscussion).
// 14. The right panel follows the workspace and keeps the draft (TestTerminalPanel).
// 15. "导入会话" opens the dialog of the agents' own sessions
//     (TestImportButton).
// 16. "IDE" goes to the IDE window on the workspace (TestIdeButton).
// 17. The recent sessions are three, those at work or waiting first and the
//     rest by their last change; a click shows one; a session's change
//     remakes its card alone (TestRecentSessions).
// 18. A pane of a split holds the greeting, the target and the input alone,
//     with the machine in the header only while it is wide (TestSplitPaneIsCompact).
// 19. A phone's window stacks the cards, shortens the header's buttons to
//     their icons, narrows the gutters, and holds the sidebar's toggle while
//     the sidebar is away (TestPhoneLayout).
// 20. The chat width setting sets the width of the input as the setting
//     changes (TestChatWidthSetting).

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/discussion"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/terminal"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "newsession-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// recorder remembers what the page asked of the nodes, and answers through
// the fixture, but for a session that fails to be made while fail is set.
type recorder struct {
	state.Actions
	created   []*nodev1.CreateSessionRequest
	terminals []*nodev1.CreateTerminalRequest
	fail      error
}

func (r *recorder) Node(id string) *state.NodeClients {
	n := r.Actions.Node(id)
	n.Sessions = recordedSessions{n.Sessions, r}
	n.Terminals = recordedTerminals{n.Terminals, r}
	return n
}

type recordedSessions struct {
	nodev1connect.SessionServiceClient
	r *recorder
}

func (s recordedSessions) CreateSession(ctx context.Context, req *nodev1.CreateSessionRequest) (*nodev1.CreateSessionResponse, error) {
	s.r.created = append(s.r.created, req)
	if s.r.fail != nil {
		return nil, s.r.fail
	}
	return s.SessionServiceClient.CreateSession(ctx, req)
}

type recordedTerminals struct {
	nodev1connect.TerminalServiceClient
	r *recorder
}

func (t recordedTerminals) CreateTerminal(ctx context.Context, req *nodev1.CreateTerminalRequest) (*nodev1.CreateTerminalResponse, error) {
	t.r.terminals = append(t.r.terminals, req)
	return t.TerminalServiceClient.CreateTerminal(ctx, req)
}

// rig is the stage over the sample data, whose panes of a new session are
// this page.
type rig struct {
	t    *testing.T
	tt   *ui.Tester
	m    *state.App
	n    *nav.Nav
	sp   *layout.Split
	set  *settings.Settings
	rec  *recorder
	open *ui.Signal[bool]
}

// scopes are the drafts the page keeps.
var scopes = []string{"new", "new:", "new:mac-mini", "new:vps"}

func newRig(t *testing.T, w, h float32, route nav.Route, before func(m *state.App)) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey, "trizano:new-session:mac-mini", "trizano:new-session:vps"} {
			st.Local.Remove(k)
		}
		r.m, r.n = state.New(), nav.Use()
		r.rec = &recorder{Actions: fixture.NewInstant(r.m)}
		if before != nil {
			before(r.m)
		}
		drafts := composer.UseDrafts()
		for _, sc := range scopes {
			drafts.Update(sc, func(composer.Draft) composer.Draft { return composer.Draft{} })
		}
		r.sp, r.set = layout.UseSplit(), settings.Use()
		r.open = ui.NewSignal(true)
		stage.Keep(r.m, r.rec)
		hooks := stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{
					Away: func() bool { return !r.open.Get() }, Open: r.open.Get, Fold: r.open.Set, Drawer: func(bool) {},
					Trigger: func() { ui.Button("显示侧栏").OnClick(func() { r.open.Set(true) }) },
				},
				Pill:    func(*state.Session) {},
				OpenURL: func(panes.Props, string) {},
			},
			Header: func(key state.SessionKey, _ *stage.Pane, trailing func()) {
				ui.Text("头部 " + key.Session)
				trailing()
			},
			Timeline: func(key state.SessionKey) { ui.Text("时间线 " + key.Session) },
			Composer: func(state.SessionKey) {},
			NewSession: func(hints layout.Hints, pane *stage.Pane, made func(state.SessionKey)) {
				View(r.m, r.rec, hints, pane, made, Hooks{
					Sidebar:    panes.Sidebar{Away: func() bool { return !r.open.Get() }, Trigger: func() { ui.Button("显示侧栏").OnClick(func() { r.open.Set(true) }) }},
					Terminal:   func(p panes.Props) { terminal.Pane(p, terminal.Hooks{Draft: true}) },
					Discussion: discussion.Hooks{},
				})
			},
		}
		if route != (nav.Route{}) {
			r.n.Go(route)
		}
		r.n.View(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { stage.View(r.m, r.rec, hooks) })
		})
		workspace.Host(r.m, r.rec)
		discussion.Host()
		session.Host(r.m, r.rec, session.Hooks{
			Search: func(state.SessionKey) {}, OpenURL: func(string) {}, ShowTerminal: func(string, string, string) {}, OpenFile: func(state.SessionKey, string) {},
		})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	r.tt.Frame()
	return r
}

func (r *rig) has(text string, want bool) {
	r.t.Helper()
	if r.tt.HasExactText(text) != want {
		r.t.Fatalf("%q shown: %v, want %v; texts %q", text, !want, want, r.tt.Texts())
	}
}

// labelled reports whether an element carries the label.
func (r *rig) labelled(label string) bool {
	_, ok := r.tt.Find(label)
	return ok
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

// nodeIn is the node of the id in m.
func nodeIn(m *state.App, id string) *state.Node {
	for _, n := range m.Nodes.Peek() {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func (r *rig) node(id string) *state.Node { return nodeIn(r.m, id) }

// disabled reports whether the element of the label takes no input.
func (r *rig) disabled(label string) bool {
	r.t.Helper()
	a, ok := r.tt.AccessNamed(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return a.Disabled
}

func (r *rig) type_(text string) {
	r.t.Helper()
	if err := r.tt.Focus("消息"); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Type(text)
}

func (r *rig) draft(scope string) composer.Draft { return composer.UseDrafts().Of(scope) }

func (r *rig) at(want string) {
	r.t.Helper()
	if got := r.n.Current().String(); got != want {
		r.t.Fatalf("at %q, want %q", got, want)
	}
}

// online makes the machines of ids the only ones online.
func online(ids ...string) func(m *state.App) {
	return func(m *state.App) {
		for _, n := range m.Nodes.Peek() {
			info := proto.Clone(n.Info.Peek()).(*hubv1.Node)
			info.State = hubv1.NodeState_NODE_STATE_OFFLINE
			if slices.Contains(ids, n.ID) {
				info.State = hubv1.NodeState_NODE_STATE_ONLINE
			}
			n.Info.Set(info)
		}
	}
}

func TestGreetingAndHeader(t *testing.T) {
	t.Cleanup(func() { now = time.Now })
	for hour, want := range map[int]string{3: "夜深了，想构建点什么？", 8: "早上好，想构建点什么？", 15: "下午好，想构建点什么？", 21: "晚上好，想构建点什么？"} {
		now = func() time.Time { return time.Date(2026, 12, 8, hour, 0, 0, 0, time.Local) }
		r := newRig(t, 1200, 800, nav.Route{}, nil)
		r.has(want, true)
	}
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	for _, text := range []string{"trizano", "· Mac mini", "最近会话"} {
		r.has(text, true)
	}
	r = newRig(t, 1200, 800, nav.Route{}, func(m *state.App) { online("mac-mini")(m); nodeIn(m, "mac-mini").Workspaces.Set(nil) })
	r.has("新会话", true)
}

func TestMachineChoice(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{Node: "mac-mini", Workspace: "workspaces/trizano", Worktree: "/tmp/wt-a"}, nil)
	r.has("将在 Worktree 中新建：", true)
	r.click("选择机器")
	r.has("VPS", true)
	r.has("家里电脑", false)
	r.has("Windows 台式机", false)
	r.click("VPS")
	r.has("· VPS", true)
	r.has("site", true)
	r.has("将在 Worktree 中新建：", false)
	r.has("向 Claude Code 描述你的任务…（# 跨机委派 · @ 文件 · / 命令与 Skill）", true)
}

func TestWorkspaceChoice(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{Worktree: "/tmp/wt-a"}, nil)
	r.click("选择工作区")
	r.has("notes", true)
	r.click("notes")
	r.has("将在 Worktree 中新建：", false)
	r.has("· Mac mini", true)
	r.type_("写点什么")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 1 || r.rec.created[0].GetWorkspace() != "workspaces/notes" {
		t.Fatalf("created %v", r.rec.created)
	}
}

func TestTargetFitsLongNames(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, func(m *state.App) {
		n := nodeIn(m, "mac-mini")
		n.Info.Peek().Title = strings.Repeat("机器", 24)
		n.Workspaces.Peek()[0].Title = strings.Repeat("project-", 12)
	})
	for _, width := range []float32{1200, 390, 320} {
		r.tt.Resize(width, 800)
		r.tt.Advance(time.Second)
		machine, _ := r.tt.Find("选择机器")
		project, _ := r.tt.Find("选择工作区")
		add, _ := r.tt.Find("添加工作区")
		if machine.H < 32 || project.H < 32 || machine.X < 0 || machine.X+machine.W > project.X ||
			project.X+project.W > add.X || add.X+add.W > width || machine.Y != project.Y {
			t.Errorf("width %v: machine %v, workspace %v, add %v", width, machine, project, add)
		}
	}
}

func TestRouteHints(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{Node: "vps", Workspace: "workspaces/site", Worktree: "/srv/site-wt"}, nil)
	r.has("· VPS", true)
	r.has("/srv/site-wt", true)
	r.click("取消指定 Worktree")
	r.has("将在 Worktree 中新建：", false)
	// A machine not online gives way to the first one.
	r = newRig(t, 1200, 800, nav.Route{Node: "home", Workspace: "workspaces/photos"}, nil)
	r.has("· Mac mini", true)
}

func TestNothingToStartWith(t *testing.T) {
	t.Run("no machine online", func(t *testing.T) {
		r := newRig(t, 1200, 800, nav.Route{}, online())
		r.has("等待机器上线…", true)
		for _, label := range []string{"消息", "选择机器", "选择工作区"} {
			if !r.disabled(label) {
				t.Errorf("%q takes input", label)
			}
		}
		for _, label := range []string{"添加工作区", "导入会话", "打开右侧面板"} {
			if r.labelled(label) {
				t.Errorf("%q shows", label)
			}
		}
	})
	t.Run("no workspace", func(t *testing.T) {
		r := newRig(t, 1200, 800, nav.Route{}, func(m *state.App) { online("mac-mini")(m); nodeIn(m, "mac-mini").Workspaces.Set(nil) })
		r.has("先给这台机器添加一个工作区", true)
		if !r.disabled("消息") || r.disabled("添加工作区") || !r.disabled("选择工作区") || r.labelled("导入会话") || r.labelled("打开右侧面板") {
			t.Errorf("texts %q", r.tt.Texts())
		}
	})
	t.Run("no usable agent", func(t *testing.T) {
		r := newRig(t, 1200, 800, nav.Route{}, func(m *state.App) {
			n := nodeIn(m, "mac-mini")
			var all []*nodev1.Agent
			for _, a := range n.Agents.Peek() {
				a = proto.Clone(a).(*nodev1.Agent)
				a.UnavailableReason = "没有安装"
				all = append(all, a)
			}
			n.Agents.Set(all)
		})
		r.has("这台机器上没有可用的智能体", true)
		if !r.disabled("消息") || r.labelled("导入会话") || !r.labelled("打开右侧面板") || r.labelled("模型：Claude Code · Opus 5.5") {
			t.Errorf("texts %q", r.tt.Texts())
		}
		r.tt.Key(0, ui.KeyEnter)
		if len(r.rec.created) != 0 {
			t.Errorf("created %v", r.rec.created)
		}
	})
}

func TestAddWorkspace(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.click("添加工作区")
	if !r.tt.HasExactText("使用这个目录") {
		t.Fatalf("no dialog: %q", r.tt.Texts())
	}
	r.click("projects")
	r.click("使用这个目录")
	if !r.tt.HasExactText("projects") || r.tt.HasExactText("使用这个目录") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.type_("你好")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 1 || r.rec.created[0].GetWorkspace() != "workspaces/projects" {
		t.Fatalf("created %v", r.rec.created)
	}
}

func TestStartMakesTheSession(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{Worktree: "/tmp/wt-a"}, nil)
	r.set.SetPrefs("mac-mini", &settings.NewSessionPrefs{Agent: "claude", Model: "sonnet", Mode: "edits", Plan: true, Options: map[string]string{"effort": "high"}})
	r.tt.Frame()
	r.type_("  修一下登录  ")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 1 {
		t.Fatalf("created %v", r.rec.created)
	}
	got := r.rec.created[0]
	if got.GetWorkspace() != "workspaces/trizano" || got.GetAgent() != "claude" || got.GetModel() != "sonnet" || got.GetMode() != "edits" || !got.GetPlan() ||
		got.GetOptions()["effort"] != "high" || got.GetText() != "修一下登录" || got.GetWorktreePath() != "/tmp/wt-a" {
		t.Fatalf("request %v", got)
	}
	// The pane shows the session at once, and the draft is empty.
	key := r.sp.FocusedContent().SessionKey()
	if r.sp.FocusedContent().Kind != layout.KindSession || r.m.Session(key) == nil || !r.tt.HasText("头部 "+key.Session) {
		t.Fatalf("focused %v; texts %q", r.sp.FocusedContent(), r.tt.Texts())
	}
	r.at(nav.SessionOf(key).String())
	if d := r.draft("new"); d.Text != "" {
		t.Errorf("draft %q", d.Text)
	}
}

func TestFailedStartKeepsTheText(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.rec.fail = errors.New("没有磁盘空间")
	r.type_("修一下登录")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 1 || r.sp.FocusedContent().Kind != layout.KindNew || r.draft("new").Text != "修一下登录" {
		t.Fatalf("created %v, focused %v, draft %q", r.rec.created, r.sp.FocusedContent(), r.draft("new").Text)
	}
	if !r.tt.HasText("无法创建会话") || !r.tt.HasText("没有磁盘空间") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.rec.fail = nil
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 2 || r.sp.FocusedContent().Kind != layout.KindSession || r.rec.created[1].GetText() != "修一下登录" {
		t.Errorf("created %v, focused %v", r.rec.created, r.sp.FocusedContent())
	}
}

// file writes a file of the test's.
func file(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func center(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

func TestAttachmentsGoWithTheMessage(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	field, _ := r.tt.Find("消息")
	r.tt.DropFiles(center(field), file(t, "notes.txt", "hello"))
	r.has("notes.txt", true)
	atts := r.draft("new:mac-mini").Attachments
	if len(atts) != 1 || atts[0].Uploaded == nil {
		t.Fatalf("attachments %+v", atts)
	}
	// Files alone are something to send.
	r.click("发送")
	if len(r.rec.created) != 1 || !slices.Equal(r.rec.created[0].GetAttachments(), []string{atts[0].Uploaded.ID}) {
		t.Fatalf("created %v", r.rec.created)
	}
	if got := r.draft("new:mac-mini").Attachments; len(got) != 0 {
		t.Errorf("left %v", got)
	}
}

func TestDraftTextOutlivesTheMachine(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.type_("先写着")
	field, _ := r.tt.Find("消息")
	r.tt.DropFiles(center(field), file(t, "a.txt", "a"))
	r.click("选择机器")
	r.click("VPS")
	if r.draft("new").Text != "先写着" || len(r.draft("new:vps").Attachments) != 0 || len(r.draft("new:mac-mini").Attachments) != 1 || r.tt.HasText("a.txt") {
		t.Fatalf("text %q, vps %v, mac %v; texts %q", r.draft("new").Text, r.draft("new:vps").Attachments, r.draft("new:mac-mini").Attachments, r.tt.Texts())
	}
	// The text is the web's: under its own key, the attachments under the machine's.
	st := store.Use().Session
	if raw, _ := st.Get("trizano:draft:new"); !strings.Contains(raw, `"text":"先写着"`) {
		t.Errorf("stored %q", raw)
	}
	if raw, _ := st.Get("trizano:draft:new:mac-mini"); !strings.Contains(raw, `"text":""`) || !strings.Contains(raw, `"a.txt"`) {
		t.Errorf("stored %q", raw)
	}
	r.click("选择机器")
	r.click("Mac mini")
	r.has("a.txt", true)
}

func TestPickersRememberTheChoice(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	prefs := func() *settings.NewSessionPrefs { return r.set.Prefs("mac-mini").Peek() }
	// The permission mode and the plan are kept for the machine.
	r.click("权限：每次询问")
	r.click("自动接受编辑")
	r.click("计划模式")
	if p := prefs(); p == nil || p.Mode != "edits" || !p.Plan || p.Agent != "claude" {
		t.Fatalf("prefs %+v", p)
	}
	// Another agent starts in its own mode, planning off.
	r.click("模型：Claude Code · Opus 5.5")
	r.click("Codex")
	if p := prefs(); p.Agent != "codex" || p.Mode != "ask" || p.Plan {
		t.Fatalf("prefs %+v", p)
	}
	r.has("向 Codex 描述你的任务…（# 跨机委派 · @ 文件 · / 命令与 Skill）", true)
	// A page made later starts with them.
	r.sp.OpenNew(layout.Hints{})
	r.tt.Frame()
	r.sp.OpenNew(layout.Hints{NodeHint: "mac-mini"})
	r.tt.Frame()
	r.has("向 Codex 描述你的任务…（# 跨机委派 · @ 文件 · / 命令与 Skill）", true)
}

func TestNativeCLI(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.click("模型：Claude Code · Opus 5.5")
	r.click("原版 CLI")
	if len(r.rec.terminals) != 1 || r.rec.terminals[0].GetAgent() != "claude" || r.rec.terminals[0].GetWorkspace() != "workspaces/trizano" {
		t.Fatalf("terminals %v", r.rec.terminals)
	}
	if got := r.n.Current(); got.Page != nav.Terminal || got.Node != "mac-mini" {
		t.Errorf("at %v", got)
	}
}

func TestDiscussionKind(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.has("讨论室设置", false)
	r.click("讨论室")
	r.has("讨论室设置", true)
	r.has("输入讨论议题，发起「圆桌会诊」…", true)
	r.has("圆桌会诊 · 3 位 · 只读 · 最多 3 轮", true)
	if r.disabled("消息") || r.labelled("权限：每次询问") || !r.labelled("导入会话") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.click("单智能体")
	r.has("讨论室设置", false)
	if r.disabled("消息") || !r.labelled("权限：每次询问") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r = newRig(t, 1200, 800, nav.Route{Kind: "discussion", Mode: "oxford"}, nil)
	r.has("讨论室设置", true)
	r.has("输入讨论议题，发起「正反辩论」…", true)
}

func TestStartDiscussion(t *testing.T) {
	r := newRig(t, 1200, 1400, nav.Route{Kind: "discussion", Worktree: "/tmp/wt-a"}, nil)
	if err := r.tt.Focus("讨论标题"); err != nil {
		t.Fatal(err)
	}
	r.tt.Type("  我的讨论 ")
	r.click("每轮结束后由我决定")
	r.rec.fail = errors.New("没有磁盘空间")
	r.type_("要不要换原生列表")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 1 || r.sp.FocusedContent().Kind != layout.KindNew || r.draft("new").Text != "要不要换原生列表" {
		t.Fatalf("created %v, focused %v, draft %q", r.rec.created, r.sp.FocusedContent(), r.draft("new").Text)
	}
	if !r.tt.HasText("无法创建讨论室") || !r.tt.HasText("没有磁盘空间") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.rec.fail = nil
	r.tt.Key(0, ui.KeyEnter)
	if len(r.rec.created) != 2 {
		t.Fatalf("created %v", r.rec.created)
	}
	got := r.rec.created[1]
	d := got.GetDiscussion()
	if got.GetAgent() != "discussion" || got.GetTitle() != "我的讨论" || got.GetText() != "要不要换原生列表" || got.GetWorkspace() != "workspaces/trizano" || got.GetWorktreePath() != "/tmp/wt-a" ||
		d.GetPreset() != "committee" || len(d.GetParticipants()) != 3 || d.GetChairParticipantId() != "p1" || !d.GetHumanCheckpoints() || d.GetMaxRounds() != 16 ||
		d.GetParticipants()[1].GetAgent() != "codex" || d.GetParticipants()[1].GetRole() != "member" || d.GetParticipants()[1].GetName() != "Codex" {
		t.Fatalf("request %v", got)
	}
	key := r.sp.FocusedContent().SessionKey()
	if r.sp.FocusedContent().Kind != layout.KindSession || r.m.Session(key) == nil || r.m.Session(key).Info.Peek().GetAgent() != "discussion" {
		t.Fatalf("focused %v", r.sp.FocusedContent())
	}
	if r.draft("new").Text != "" {
		t.Errorf("draft %q", r.draft("new").Text)
	}
	// A room its mode does not allow takes no input, and says why.
	r = newRig(t, 1200, 1400, nav.Route{Kind: "discussion", Mode: "oxford"}, nil)
	r.click("参与者 3 角色")
	r.click("正方")
	r.has("「裁判」至少需要 1 位（当前 0 位）", true)
	if !r.disabled("消息") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestTerminalPanel(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.has("终端", false)
	r.type_("保留这段草稿")
	r.click("打开右侧面板")
	r.at("/")
	panel, ok := r.tt.Find("终端面板")
	composerBox, _ := r.tt.Find("消息")
	if !ok || panel.X < composerBox.X+composerBox.W || panel.W < layout.ColumnMin {
		t.Fatalf("terminal %v should dock beside the composer %v", panel, composerBox)
	}
	// The fixture has one docked shell in trizano and none in notes.
	if !r.labelled("terminals/t2") || len(r.rec.terminals) != 0 {
		t.Fatalf("expected the existing terminal, got %q", r.tt.Texts())
	}
	r.click("选择工作区")
	r.click("notes")
	if r.labelled("terminals/t2") || len(r.rec.terminals) != 1 || !r.rec.terminals[0].GetDocked() || r.rec.terminals[0].GetWorkspace() != "workspaces/notes" {
		t.Fatalf("terminals %v, showing %q", r.rec.terminals, r.tt.Texts())
	}
	r.click("收起右侧面板")
	r.has("终端", false)
	r.tt.Key(ui.Ctrl, ui.KeyBackquote)
	r.has("终端 1", true)
	r.click("选择机器")
	r.click("VPS")
	if len(r.rec.terminals) != 2 || r.rec.terminals[1].GetWorkspace() != "workspaces/site" {
		t.Fatalf("terminals %v", r.rec.terminals)
	}
	r.tt.Resize(390, 844)
	r.tt.Advance(time.Second)
	if box, ok := r.tt.Find("终端面板"); !ok || box.X != 0 || box.W != 390 {
		t.Fatalf("narrow terminal %v", box)
	}
	r.tt.Key(ui.Ctrl, ui.KeyBackquote)
	r.has("终端", false)
	if r.draft("new").Text != "保留这段草稿" || len(r.rec.created) != 0 {
		t.Fatalf("draft %q, created %v", r.draft("new").Text, r.rec.created)
	}
	r.at("/")
	r.click("打开右侧面板")
	online()(r.m)
	r.tt.Frame()
	if r.labelled("终端面板") || r.labelled("打开右侧面板") || r.labelled("收起右侧面板") {
		t.Fatalf("terminal still available after disconnect: %q", r.tt.Texts())
	}
}

func TestImportButton(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	r.click("导入会话")
	r.has("发现并导入本机 CLI 会话", true)
	r.has("扫描工作区「trizano」的本机原生会话，导入后可直接续聊。", true)
}

func TestIdeButton(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{Node: "vps", Workspace: "workspaces/site"}, nil)
	r.click("IDE")
	if got := r.n.Current(); got.Page != nav.IDE || got.Node != "vps" || got.Workspace != "site" {
		t.Errorf("at %v", got)
	}
	r = newRig(t, 1200, 800, nav.Route{}, online())
	r.click("IDE")
	if got := r.n.Current(); got.Page != nav.IDE || got.Node != "" {
		t.Errorf("at %v", got)
	}
}

func TestRecentSessions(t *testing.T) {
	r := newRig(t, 1200, 800, nav.Route{}, nil)
	// At work (s2) and waiting (s3) come first, then the latest change (s1).
	cards := func() []string {
		var out []string
		for _, title := range []string{"原生界面原型", "修复时间线滚动", "修好了时间线", "整理周报", "部署脚本", "整理相册"} {
			if r.labelled(title) {
				out = append(out, title)
			}
		}
		return out
	}
	if got := cards(); !slices.Equal(got, []string{"原生界面原型", "修复时间线滚动", "整理周报"}) {
		t.Fatalf("cards %q", got)
	}
	r.has("trizano · Mac mini", true)
	r.has("notes · Mac mini", true)
	r.has("5分前", true)
	r.has("3时前", true)
	// A session's change remakes its card alone.
	before := r.tt.Stats().Made
	s2 := r.node("mac-mini").Sessions.Peek()[1]
	info := proto.Clone(s2.Info.Peek()).(*nodev1.Session)
	info.Title = "修好了时间线"
	s2.Info.Set(info)
	r.tt.Frame()
	if made := r.tt.Stats().Made - before; made != 0 || !r.labelled("修好了时间线") {
		t.Errorf("made %d; texts %q", made, r.tt.Texts())
	}
	// An archived session leaves; the next latest comes.
	s3 := r.node("mac-mini").Sessions.Peek()[2]
	info = proto.Clone(s3.Info.Peek()).(*nodev1.Session)
	info.ArchiveTime = timestamppb.Now()
	s3.Info.Set(info)
	r.tt.Frame()
	if got := cards(); !slices.Equal(got, []string{"原生界面原型", "修好了时间线", "部署脚本"}) {
		t.Errorf("cards %q", got)
	}
	r.click("原生界面原型")
	r.at("/s/mac-mini/s1")
}

func TestSplitPaneIsCompact(t *testing.T) {
	r := newRig(t, 1600, 900, nav.Route{}, nil)
	r.sp.Split(r.sp.Focused.Peek(), layout.Row, layout.SplitOpts{})
	r.tt.Frame()
	if r.sp.Root.Peek().IsLeaf() {
		t.Fatal("not split")
	}
	for _, text := range []string{"最近会话", "命令面板"} {
		r.has(text, false)
	}
	for _, label := range []string{"IDE", "导入会话", "打开右侧面板"} {
		if r.labelled(label) {
			t.Errorf("%q shows", label)
		}
	}
	// A pane of 800 holds the machine in its header.
	r.has("· Mac mini", true)
}

func TestPhoneLayout(t *testing.T) {
	r := newRig(t, 390, 844, nav.Route{}, nil)
	r.open.Set(false)
	r.tt.Frame()
	r.has("· Mac mini", false)
	// The buttons keep their icons: the words are for a wider window.
	for _, label := range []string{"导入会话", "打开右侧面板"} {
		if b, ok := r.tt.Find(label); !ok || b.W > 40 {
			t.Errorf("%q is %v", label, b)
		}
	}
	if !r.labelled("显示侧栏") {
		t.Error("no toggle of the sidebar")
	}
	if r.labelled("IDE") {
		t.Error("IDE shows on a phone")
	}
	// The cards stack: each as wide as the lane.
	a, _ := r.tt.Find("原生界面原型")
	b, _ := r.tt.Find("修复时间线滚动")
	if a.W != b.W || a.Y == b.Y || a.W < 390-2*theme.LaneNarrow-1 {
		t.Errorf("cards %v %v", a, b)
	}
	r.click("显示侧栏")
	if !r.open.Peek() {
		t.Error("the toggle did nothing")
	}
}

func TestChatWidthSetting(t *testing.T) {
	r := newRig(t, 1600, 900, nav.Route{}, nil)
	width := func() float32 {
		f, _ := r.tt.Find("消息")
		return f.W
	}
	comfortable := width()
	r.set.ChatWidth.Set(settings.WidthWide)
	r.tt.Frame()
	if wide := width(); wide <= comfortable {
		t.Errorf("width %v then %v", comfortable, wide)
	}
	r.set.ChatWidth.Set(settings.WidthComfortable)
}
