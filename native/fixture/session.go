package fixture

import (
	"context"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// What the session page's views ask of a node and of the hub: its title
// and forks, the agents' own sessions, handoffs, the workspace's scripts,
// branches and terminals.

// Context is s1's context window, as its agent last told: its categories,
// cost, cache and speed.
var Context = &nodev1.ContextUsage{
	UsedTokens: 61_200, WindowTokens: 200_000, CostUsd: 0.4213, CacheReadTokens: 48_000, CacheWriteTokens: 4_000, TotalInputTokens: 60_000, LastTokensPerSec: 42.5,
	Categories: []*nodev1.ContextCategory{
		{Id: "system_prompt", Name: "System prompt", Tokens: 3_100, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED},
		{Id: "system_tools", Name: "System tools", Tokens: 14_800, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED},
		{Id: "mcp_tools", Name: "MCP tools", Tokens: 2_300, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED, Count: 6},
		{Id: "memory_files", Name: "Memory files", Tokens: 1_900, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED, Count: 2, Files: []*nodev1.ContextFile{
			{Path: "/Users/me/trizano/CLAUDE.md", Tokens: 1_500}, {Path: "/Users/me/.claude/CLAUDE.md", Tokens: 400},
		}},
		{Id: "messages", Name: "Messages", Tokens: 39_100, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED},
		{Id: "autocompact_buffer", Name: "Autocompact buffer", Tokens: 33_000, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_BUFFER},
		{Id: "free_space", Name: "Free space", Tokens: 105_800, Kind: nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_FREE},
	},
}

// Scripts are trizano's project scripts: its own, and one of its
// repository's manifest.
var Scripts = []*nodev1.ProjectScript{
	{Id: "dev", Name: "dev", Command: "make dev", Icon: nodev1.ScriptIcon_SCRIPT_ICON_UNSPECIFIED},
	{Id: "test", Name: "test", Command: "go test ./...", Icon: nodev1.ScriptIcon_SCRIPT_ICON_TEST},
	{Id: "repo:lint", Name: "lint", Command: "gofmt -l .", Icon: nodev1.ScriptIcon_SCRIPT_ICON_LINT, Source: nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY},
}

// Natives are what the agents' own CLIs keep in a workspace: one imported
// already, one being written.
func natives(now time.Time) []*nodev1.NativeSession {
	return []*nodev1.NativeSession{
		{Agent: "claude", NativeId: "c-7f2a", Title: "重构同步层", TurnCount: 14, SizeBytes: 182_000, UpdateTime: timestamppb.New(now.Add(-2 * time.Hour)), AlreadyImported: true, ImportedSession: "sessions/s1"},
		{Agent: "codex", NativeId: "x-91bc", Title: "", TurnCount: 3, SizeBytes: 9_400, UpdateTime: timestamppb.New(now.Add(-5 * time.Minute)), ActiveWrite: true},
	}
}

// RegenerateSessionTitle gives the session a title of its first message.
func (s sessions) RegenerateSessionTitle(_ context.Context, req *nodev1.RegenerateSessionTitleRequest) (*nodev1.RegenerateSessionTitleResponse, error) {
	info := s.change(req.GetName(), func(i *nodev1.Session) { i.Title = "把时间线换成原生列表" })
	return &nodev1.RegenerateSessionTitleResponse{Session: info}, nil
}

// ForkSession makes a session of the same workspace and agent, forked from
// the one named.
func (s sessions) ForkSession(_ context.Context, req *nodev1.ForkSessionRequest) (*nodev1.ForkSessionResponse, error) {
	src := s.a.m.Session(state.KeyOf(s.n.ID, req.GetSession())).Info.Peek()
	s.a.next++
	now := timestamppb.Now()
	info := &nodev1.Session{
		Name: fmt.Sprintf("sessions/n%d", s.a.next), Workspace: src.GetWorkspace(), Agent: src.GetAgent(), Title: src.GetTitle() + "（分叉）",
		ForkedFrom: src.GetName(), ForkedAtTurn: req.GetCutoffTurn(), State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: now, UpdateTime: now,
	}
	s.n.PutSession(info)
	return &nodev1.ForkSessionResponse{Session: info}, nil
}

func (s sessions) DiscoverNativeSessions(context.Context, *nodev1.DiscoverNativeSessionsRequest) (*nodev1.DiscoverNativeSessionsResponse, error) {
	return &nodev1.DiscoverNativeSessionsResponse{Sessions: natives(time.Now())}, nil
}

// ImportNativeSession makes a session of the agent's own one; a refresh
// answers with the one imported before.
func (s sessions) ImportNativeSession(_ context.Context, req *nodev1.ImportNativeSessionRequest) (*nodev1.ImportNativeSessionResponse, error) {
	if req.GetRefresh() {
		return &nodev1.ImportNativeSessionResponse{Session: s.a.m.Session(state.KeyOf(s.n.ID, "sessions/s1")).Info.Peek(), ImportedItems: 2}, nil
	}
	s.a.next++
	now := timestamppb.Now()
	info := &nodev1.Session{
		Name: fmt.Sprintf("sessions/n%d", s.a.next), Workspace: req.GetWorkspace(), Agent: req.GetAgent(), Title: "导入的会话",
		State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: now, UpdateTime: now,
	}
	s.n.PutSession(info)
	return &nodev1.ImportNativeSessionResponse{Session: info, ImportedItems: 12}, nil
}

func (s sessions) ListSkills(context.Context, *nodev1.ListSkillsRequest) (*nodev1.ListSkillsResponse, error) {
	return &nodev1.ListSkillsResponse{Skills: []*nodev1.Skill{{Name: "trizano-delegation"}}}, nil
}

// change edits a session's info as the node would, and takes it.
func (s sessions) change(name string, edit func(*nodev1.Session)) *nodev1.Session {
	se := s.a.m.Session(state.KeyOf(s.n.ID, name))
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	edit(info)
	info.UpdateTime = timestamppb.Now()
	se.Info.Set(info)
	return info
}

// ListScripts lists the workspace's scripts, and trizano's manifest's.
func (w workspaces) ListScripts(_ context.Context, req *nodev1.ListScriptsRequest) (*nodev1.ListScriptsResponse, error) {
	for _, ws := range w.n.Workspaces.Peek() {
		if ws.GetName() == req.GetWorkspace() {
			return &nodev1.ListScriptsResponse{Scripts: ws.GetScripts()}, nil
		}
	}
	return &nodev1.ListScriptsResponse{}, nil
}

// UpdateWorkspace takes the workspace's scripts, as its title.
func (w workspaces) UpdateWorkspace(_ context.Context, req *nodev1.UpdateWorkspaceRequest) (*nodev1.UpdateWorkspaceResponse, error) {
	list := slices.Clone(w.n.Workspaces.Peek())
	i := slices.IndexFunc(list, func(ws *nodev1.Workspace) bool { return ws.GetName() == req.GetName() })
	ws := proto.Clone(list[i]).(*nodev1.Workspace)
	if req.Title != nil {
		ws.Title = req.GetTitle()
	}
	if req.Scripts != nil {
		ws.Scripts = req.GetScripts().GetScripts()
	}
	list[i] = ws
	w.n.Workspaces.Set(list)
	return &nodev1.UpdateWorkspaceResponse{Workspace: ws}, nil
}

// terminals is the TerminalService of a node of the fixture's.
type terminals struct {
	nodev1connect.TerminalServiceClient
	a *actions
	n *state.Node
}

// CreateTerminal makes a running terminal of the workspace.
func (t terminals) CreateTerminal(_ context.Context, req *nodev1.CreateTerminalRequest) (*nodev1.CreateTerminalResponse, error) {
	t.a.next++
	term := &nodev1.Terminal{
		Name: fmt.Sprintf("terminals/n%d", t.a.next), Workspace: req.GetWorkspace(), Title: "zsh", Shell: "zsh", Script: req.GetScript(), Docked: req.GetDocked(),
		State: nodev1.TerminalState_TERMINAL_STATE_RUNNING, CreateTime: timestamppb.Now(),
	}
	t.n.Terminals.Set(append(slices.Clip(t.n.Terminals.Peek()), state.NewNamed(term)))
	return &nodev1.CreateTerminalResponse{Terminal: term}, nil
}

// gitService is the GitService of a node of the fixture's: every work tree
// is on main, a commit ahead, with two files changed.
type gitService struct {
	nodev1connect.GitServiceClient
	branch *string
}

func (g gitService) status() *nodev1.GitStatus {
	return &nodev1.GitStatus{
		Repository: true, Root: "/Users/me/trizano", Branch: *g.branch, Head: "4f2c1a9", Upstream: "origin/" + *g.branch, Ahead: 1, Insertions: 12, Deletions: 3,
		Files: []*nodev1.GitFile{{Path: "native/app/app.go"}, {Path: "native/app/session/header.go"}},
	}
}

func (g gitService) GetGitStatus(context.Context, *nodev1.GetGitStatusRequest) (*nodev1.GetGitStatusResponse, error) {
	return &nodev1.GetGitStatusResponse{Status: g.status()}, nil
}

func (g gitService) ListBranches(context.Context, *nodev1.ListBranchesRequest) (*nodev1.ListBranchesResponse, error) {
	return &nodev1.ListBranchesResponse{Branches: []*nodev1.Branch{
		{Name: "main", Current: *g.branch == "main"}, {Name: "feat/native-ui", Current: *g.branch == "feat/native-ui"}, {Name: "origin/main", Remote: true},
	}}, nil
}

// SwitchBranch checks the branch out, a new one too.
func (g gitService) SwitchBranch(_ context.Context, req *nodev1.SwitchBranchRequest) (*nodev1.SwitchBranchResponse, error) {
	*g.branch = req.GetBranch()
	return &nodev1.SwitchBranchResponse{Status: g.status()}, nil
}

// orchestration is the hub's OrchestrationService.
type orchestration struct {
	hubv1connect.OrchestrationServiceClient
	a *actions
}

// HandoffSession makes a session of the target's agent and workspace.
func (o orchestration) HandoffSession(_ context.Context, req *hubv1.HandoffSessionRequest) (*hubv1.HandoffSessionResponse, error) {
	o.a.next++
	now := timestamppb.Now()
	info := &nodev1.Session{
		Name: fmt.Sprintf("sessions/n%d", o.a.next), Workspace: req.GetTargetWorkspace(), Agent: req.GetTargetAgent(), Model: req.GetTargetModel(),
		Title: "交接的会话", State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: now, UpdateTime: now,
	}
	return &hubv1.HandoffSessionResponse{TargetNode: req.GetTargetNode(), Session: info}, nil
}
