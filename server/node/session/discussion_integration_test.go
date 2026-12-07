package session

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/git"
	"github.com/1molchuan/trizano/server/node/store"
)

type discTestWS map[string]string

func (w discTestWS) Path(name string) (string, error) {
	if p, ok := w[name]; ok {
		return p, nil
	}
	return "", connect.Errorf(connect.CodeNotFound, "workspace %s not found", name)
}

type discTestAtt struct{}

func (discTestAtt) Resolve(id string) (driver.Attachment, error) {
	return driver.Attachment{ID: id}, nil
}
func (discTestAtt) Remove(string) error { return nil }

type discMockDriver struct {
	agentInfo *nodev1.Agent
	mu        sync.Mutex
	specs     []driver.Spec
	conns     []*discMockConn
	onSend    func(c *discMockConn, in driver.Input)
}

func (d *discMockDriver) Agent(context.Context) *nodev1.Agent {
	return proto.Clone(d.agentInfo).(*nodev1.Agent)
}
func (d *discMockDriver) Probe(context.Context) (*nodev1.Agent, error) {
	return proto.Clone(d.agentInfo).(*nodev1.Agent), nil
}
func (d *discMockDriver) Interactive() []string { return []string{d.agentInfo.Id} }
func (d *discMockDriver) Start(_ context.Context, spec driver.Spec) (driver.Conn, error) {
	c := &discMockConn{
		events: make(chan driver.Event, 32),
		spec:   spec,
		onSend: d.onSend,
		ansCh:  make(chan string, 4),
	}
	d.mu.Lock()
	d.specs = append(d.specs, spec)
	d.conns = append(d.conns, c)
	d.mu.Unlock()
	return c, nil
}

type discMockConn struct {
	events chan driver.Event
	spec   driver.Spec
	onSend func(c *discMockConn, in driver.Input)
	ansCh  chan string
	once   sync.Once
}

func (c *discMockConn) Events() <-chan driver.Event { return c.events }
func (c *discMockConn) Err() error                  { return nil }
func (c *discMockConn) Send(in driver.Input) error {
	if c.onSend != nil {
		go c.onSend(c, in)
	}
	return nil
}
func (c *discMockConn) Interrupt() error {
	c.events <- driver.TurnEnded{}
	return nil
}
func (c *discMockConn) Answer(_ *nodev1.Item, option, _ string) error {
	c.ansCh <- option
	return nil
}
func (c *discMockConn) Apply(driver.Settings) <-chan error {
	ch := make(chan error, 1)
	ch <- nil
	return ch
}
func (c *discMockConn) Resumable() bool { return true }
func (c *discMockConn) Close() error {
	c.once.Do(func() { close(c.events) })
	return nil
}

func TestResolveDiscussionMode(t *testing.T) {
	claude := &nodev1.Agent{
		Id:           "claude",
		SupportsPlan: true,
		DefaultMode:  "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "dontAsk", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		},
	}
	if mode, plan := ResolveDiscussionMode(claude, "", false); mode != "default" || plan {
		t.Fatalf("claude ResolveDiscussionMode = (%q, %v), want (default, false)", mode, plan)
	}

	codex := &nodev1.Agent{
		Id:           "codex",
		SupportsPlan: true,
		DefaultMode:  "default",
		Modes: []*nodev1.AgentMode{
			{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
		},
	}
	if mode, plan := ResolveDiscussionMode(codex, "", false); mode != "read-only" || plan {
		t.Fatalf("codex ResolveDiscussionMode = (%q, %v), want (read-only, false)", mode, plan)
	}

	acp := &nodev1.Agent{
		Id:           "opencode",
		SupportsPlan: false,
		DefaultMode:  "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		},
	}
	if mode, plan := ResolveDiscussionMode(acp, "", false); mode != "read-only" || plan {
		t.Fatalf("acp ResolveDiscussionMode = (%q, %v), want (read-only, false)", mode, plan)
	}
}

func TestDiscussionSessionLifecycleAndPitfalls(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "node.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	claudeDrv := &discMockDriver{
		agentInfo: &nodev1.Agent{
			Id:           "claude",
			Title:        "Claude",
			Version:      "1.0",
			SupportsPlan: true,
			DefaultModel: "default",
			DefaultMode:  "default",
			Modes: []*nodev1.AgentMode{
				{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
				{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			},
		},
	}
	codexDrv := &discMockDriver{
		agentInfo: &nodev1.Agent{
			Id:           "codex",
			Title:        "Codex",
			Version:      "1.0",
			SupportsPlan: true,
			DefaultModel: "gpt-5",
			DefaultMode:  "default",
			Modes: []*nodev1.AgentMode{
				{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
				{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			},
		},
	}

	var receivedPromptMu sync.Mutex
	var sawRawHashMention bool
	replyFn := func(c *discMockConn, in driver.Input) {
		receivedPromptMu.Lock()
		if strings.Contains(in.Text, "#claude") && !strings.Contains(in.Text, "[trizano orchestration]") {
			sawRawHashMention = true
		}
		receivedPromptMu.Unlock()
		c.events <- driver.Upsert{Item: &nodev1.Item{
			Id:   "txt-1",
			Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "分析结论\n<!-- discussion-meta -->\nSTANCE: 一致方案\nCONFIDENCE: high\nSTATUS: PASS"}},
		}}
		c.events <- driver.TurnEnded{Usage: driver.Usage{InputTokens: 100, OutputTokens: 50, CostUSD: 0.02}}
	}
	claudeDrv.onSend = replyFn
	codexDrv.onSend = replyFn

	mgr, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{"claude": claudeDrv, "codex": codexDrv}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	// 1. discussion must NOT appear in ListAgents / RefreshAgents or Interactive.
	for _, a := range mgr.RefreshAgents(context.Background(), false) {
		if a.Id == DiscussionAgentID {
			t.Fatal("discussion must not appear in ListAgents")
		}
	}
	if _, _, err := mgr.Interactive(DiscussionAgentID); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Interactive(discussion) err = %v, want FailedPrecondition", err)
	}

	// 2. Create discussion room and run a turn (including #claude to verify RewriteDelegationMentions is skipped).
	ctx := context.Background()
	room, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "架构讨论",
		Text:      "聊聊 #claude 和 codex 的只读模式",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "Claude"},
				{Agent: "codex", Name: "Codex"},
			},
			MaxRounds: 2,
		},
	})
	if err != nil {
		t.Fatalf("Create discussion: %v", err)
	}

	// Wait for room to return to IDLE.
	roomSess, _ := mgr.Get(room.Name)
	deadline := time.Now().Add(10 * time.Second)
	for {
		snap := roomSess.snapshot()
		if snap.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if snap.State == nodev1.SessionState_SESSION_STATE_FAILED {
				t.Fatalf("discussion failed: %s", snap.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for discussion room to finish")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Verify RewriteDelegationMentions was skipped.
	receivedPromptMu.Lock()
	rawOK := sawRawHashMention
	receivedPromptMu.Unlock()
	if !rawOK {
		t.Error("expected #claude to pass through without RewriteDelegationMentions")
	}

	// Verify participants were launched in read-only mode (plan=false).
	claudeDrv.mu.Lock()
	if len(claudeDrv.specs) == 0 || claudeDrv.specs[0].Settings.Plan || claudeDrv.specs[0].Settings.Mode != "default" {
		t.Errorf("claude participant settings = %+v, want Plan=false Mode=default", claudeDrv.specs)
	}
	claudeDrv.mu.Unlock()
	codexDrv.mu.Lock()
	if len(codexDrv.specs) == 0 || codexDrv.specs[0].Settings.Plan || codexDrv.specs[0].Settings.Mode != "read-only" {
		t.Errorf("codex participant settings = %+v, want Plan=false Mode=read-only", codexDrv.specs)
	}
	codexDrv.mu.Unlock()

	// Verify usage_records has NO record for agent == "discussion" (no double-counting).
	usageRecs, err := st.QueryUsage(0, time.Now().Add(time.Hour).UnixMilli(), "")
	if err != nil {
		t.Fatal(err)
	}
	var childUsageCount int
	for _, rec := range usageRecs {
		if rec.Agent == DiscussionAgentID {
			t.Fatalf("discussion room wrote to usage_records (double-counting!): %+v", rec)
		}
		childUsageCount++
	}
	if childUsageCount == 0 {
		t.Fatal("expected participant child sessions to record usage_records")
	}

	// Verify ExtractTurns + ReadSummary + BuildHandoff understand DiscussionEntry.
	sum, err := mgr.ReadSummary(ctx, &nodev1.ReadSessionSummaryRequest{Session: room.Name, IncludeMessages: true})
	if err != nil {
		t.Fatal(err)
	}
	if sum.TotalTurns != 1 || !strings.Contains(sum.LatestResult, "主席总结") {
		t.Fatalf("ReadSummary missing discussion content: %+v", sum)
	}
	if _, err := mgr.BuildHandoffContext(ctx, &nodev1.BuildHandoffContextRequest{
		Session:     room.Name,
		TargetAgent: "claude",
	}); err != nil {
		t.Fatalf("BuildHandoffContext on discussion failed: %v", err)
	}

	// Verify UpdateSession rejects model/mode/plan/options, allows title/pinned/archived.
	badModel := "gpt-5"
	if _, err := roomSess.Update(ctx, &nodev1.UpdateSessionRequest{Name: room.Name, Model: &badModel}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("UpdateSession(model) = %v, want InvalidArgument", err)
	}
	badMode := "default"
	if _, err := roomSess.Update(ctx, &nodev1.UpdateSessionRequest{Name: room.Name, Mode: &badMode}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("UpdateSession(mode) = %v, want InvalidArgument", err)
	}
	newTitle := "更新后的讨论室"
	updated, err := roomSess.Update(ctx, &nodev1.UpdateSessionRequest{Name: room.Name, Title: &newTitle})
	if err != nil || updated.Title != newTitle {
		t.Fatalf("UpdateSession(title) = (%+v, %v)", updated, err)
	}

	// Verify Fork and Rewind are explicitly rejected.
	if _, err := mgr.Fork(ctx, &nodev1.ForkSessionRequest{Session: room.Name}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Fork(discussion) = %v, want FailedPrecondition", err)
	}
	if _, _, err := roomSess.Rewind(ctx, 0); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Rewind(discussion) = %v, want FailedPrecondition", err)
	}

	// Capture bound participant child session names before deleting the room.
	snap := roomSess.snapshot()
	childNames := []string{snap.Discussion.Participants[0].Session, snap.Discussion.Participants[1].Session}

	// Verify DeleteSession archives participant child sessions instead of deleting them.
	if err := mgr.Delete(ctx, room.Name, false); err != nil {
		t.Fatalf("Delete discussion: %v", err)
	}
	for _, cn := range childNames {
		cs, err := mgr.Get(cn)
		if err != nil {
			t.Fatalf("participant %s was hard-deleted instead of archived: %v", cn, err)
		}
		if cs.snapshot().ArchiveTime == nil {
			t.Fatalf("participant %s was not archived when discussion room was deleted", cn)
		}
	}
}

func TestDiscussionNodeRestartRecovery(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "node.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	newMock := func(id string, hang bool) *discMockDriver {
		d := &discMockDriver{
			agentInfo: &nodev1.Agent{Id: id, Title: id, Version: "1.0", DefaultModel: "m1", DefaultMode: "default"},
		}
		if !hang {
			d.onSend = func(c *discMockConn, _ driver.Input) {
				c.events <- driver.Upsert{Item: &nodev1.Item{
					Id:   "t1",
					Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "重启后回复\n<!-- discussion-meta -->\nSTANCE: ok\nSTATUS: PASS"}},
				}}
				c.events <- driver.TurnEnded{}
			}
		}
		return d
	}

	// Run 1: participants hang while running, then node shuts down (simulating crash/restart).
	mgr1, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude", true), "codex": newMock("codex", true)}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	mgr1.SetLocalNodeID("local")
	mgr1.SetTitleGenerator(nil)

	room, err := mgr1.Create(context.Background(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "重启测试",
		Text:      "开始讨论",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "A"},
				{Agent: "codex", Name: "B"},
			},
			MaxRounds: 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Wait until both participant child sessions are persisted onto room.Discussion.
	roomSess1, _ := mgr1.Get(room.Name)
	var childSessions [2]string
	deadline := time.Now().Add(5 * time.Second)
	for {
		snap := roomSess1.snapshot()
		if snap.Discussion.Participants[0].Session != "" && snap.Discussion.Participants[1].Session != "" {
			childSessions[0] = snap.Discussion.Participants[0].Session
			childSessions[1] = snap.Discussion.Participants[1].Session
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for participant child sessions")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Close manager 1 while room & children are RUNNING.
	mgr1.Close()

	// Run 2: reopen manager on same SQLite DB.
	mgr2, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude", false), "codex": newMock("codex", false)}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr2.Close()
	defer st.Close()
	mgr2.SetLocalNodeID("local")
	mgr2.SetTitleGenerator(nil)

	roomSess2, err := mgr2.Get(room.Name)
	if err != nil {
		t.Fatalf("room missing after restart: %v", err)
	}
	snap2 := roomSess2.snapshot()
	if snap2.State != nodev1.SessionState_SESSION_STATE_IDLE || snap2.LastTurnOutcome != nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED {
		t.Fatalf("recovered room state=(%v, %v), want (IDLE, INTERRUPTED)", snap2.State, snap2.LastTurnOutcome)
	}

	// Sending a follow-up after restart must reuse the persisted participant child sessions.
	if err := roomSess2.Send(context.Background(), "重启后继续讨论", nil); err != nil {
		t.Fatalf("post-restart Send: %v", err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		s := roomSess2.snapshot()
		if s.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if s.State == nodev1.SessionState_SESSION_STATE_FAILED {
				t.Fatalf("post-restart discussion failed: %s", s.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for post-restart discussion")
		}
		time.Sleep(20 * time.Millisecond)
	}
	afterSnap := roomSess2.snapshot()
	if afterSnap.Discussion.Participants[0].Session != childSessions[0] || afterSnap.Discussion.Participants[1].Session != childSessions[1] {
		t.Fatalf("participants were not reused across restart: got %q/%q want %q/%q",
			afterSnap.Discussion.Participants[0].Session, afterSnap.Discussion.Participants[1].Session,
			childSessions[0], childSessions[1])
	}
}

func initDiscTestRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")
	return dir
}

func waitDiscussionIdle(t *testing.T, roomSess *Session) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s := roomSess.snapshot()
		if s.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if s.State == nodev1.SessionState_SESSION_STATE_FAILED {
				t.Fatalf("discussion failed: %s", s.Error)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for discussion to finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// 7. legacy can_edit role makes the room writable: worktree + non-read_only children
func TestDiscussionCanEditRoleChildSessionNotReadOnly(t *testing.T) {
	dir := initDiscTestRepo(t)
	modeDir := filepath.Join(dir, ".trizano")
	if err := os.MkdirAll(modeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modeDir, "edit.star"), []byte(`
def run(room):
    room.stage("实现与评审")
    room.ask(room.participants, "开始工作", see = "none")
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modeDir, "discussion-modes.json"), []byte(`{
  "modes": [{
    "id": "pair-edit",
    "title": "可写结对",
    "script": "edit.star",
    "roles": [
      { "id": "editor", "label": "实现者", "canEdit": true, "minCount": 1, "maxCount": 1 },
      { "id": "reviewer", "label": "评审者", "canEdit": false, "minCount": 1, "maxCount": 1 }
    ],
    "defaults": { "maxRounds": 1, "maxWallSeconds": 300 }
  }]
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	st := openStore(t)
	newMock := func(id string) *discMockDriver {
		return &discMockDriver{
			agentInfo: &nodev1.Agent{
				Id:           id,
				Title:        id,
				Version:      "1.0",
				DefaultModel: "m1",
				DefaultMode:  "default",
				Modes: []*nodev1.AgentMode{
					{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
					{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
				},
			},
			onSend: func(c *discMockConn, _ driver.Input) {
				c.events <- driver.Upsert{Item: &nodev1.Item{
					Id:   "t1",
					Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "完成"}},
				}}
				c.events <- driver.TurnEnded{}
			},
		}
	}

	mgr, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude"), "codex": newMock("codex")}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	room, err := mgr.Create(context.Background(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "可写角色测试",
		Text:      "实现特性",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "pair-edit",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "Editor", Role: "editor"},
				{Agent: "codex", Name: "Reviewer", Role: "reviewer"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	roomSess, _ := mgr.Get(room.Name)
	waitDiscussionIdle(t, roomSess)

	snap := roomSess.snapshot()
	if wantBranch := "discussion/" + idOf(room.Name); snap.WorktreeBranch != wantBranch || snap.WorktreePath == "" {
		t.Fatalf("room worktree = (%q, %q), want branch %q", snap.WorktreePath, snap.WorktreeBranch, wantBranch)
	}
	for _, p := range snap.Discussion.Participants {
		child, err := mgr.Get(p.Session)
		if err != nil {
			t.Fatalf("get child %s: %v", p.Id, err)
		}
		cs := child.snapshot()
		if cs.ReadOnly {
			t.Fatalf("writable room participant %s has ReadOnly=true, want false", p.Id)
		}
		// The legacy can_edit role defaults to write=True, so its last turn ran in the write posture.
		wantMode := map[string]string{"editor": "default", "reviewer": "read-only"}[p.Role]
		if cs.Mode != wantMode {
			t.Fatalf("writable room participant %s (%s) mode = %q, want %q", p.Id, p.Role, cs.Mode, wantMode)
		}
		if cs.WorktreePath != snap.WorktreePath {
			t.Fatalf("participant %s WorktreePath = %q, want %q", p.Id, cs.WorktreePath, snap.WorktreePath)
		}
	}
}

func TestPreviewDiscussionCommittee(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t)
	newMock := func(id, title string) *discMockDriver {
		return &discMockDriver{
			agentInfo: &nodev1.Agent{
				Id:           id,
				Title:        title,
				Version:      "1.0",
				DefaultModel: "m1",
				DefaultMode:  "default",
			},
		}
	}

	mgr, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{
			"claude":   newMock("claude", "Claude"),
			"codex":    newMock("codex", "Codex"),
			"opencode": newMock("opencode", "OpenCode"),
		},
		[]string{"claude", "codex", "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	graph, err := mgr.PreviewDiscussion(&nodev1.PreviewDiscussionRequest{
		Workspace: "workspaces/1",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "Claude"},
				{Agent: "codex", Name: "Codex"},
				{Agent: "opencode", Name: "OpenCode"},
			},
		},
	})
	if err != nil {
		t.Fatalf("PreviewDiscussion: %v", err)
	}
	if len(graph.Stages) < 2 {
		t.Fatalf("stages = %v, want at least 2", graph.Stages)
	}
	if graph.Stages[0] != "独立盲答" || graph.Stages[len(graph.Stages)-1] != "主席总结" {
		t.Fatalf("stages = %v, want 独立盲答 ... 主席总结", graph.Stages)
	}
	for _, n := range graph.Nodes {
		if n.ItemId != "" || n.Session != "" {
			t.Fatalf("preview node leaked item_id or session: %+v", n)
		}
	}
	t.Logf("committee 3-participant preview: stages=%v nodes=%d", graph.Stages, len(graph.Nodes))
}

func writeWritableMode(t *testing.T, wsDir string) {
	t.Helper()
	modeDir := filepath.Join(wsDir, ".trizano")
	if err := os.MkdirAll(modeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modeDir, "impl.star"), []byte(`
def run(room):
    room.stage("协作")
    room.ask(room.participants, "开始工作", see = "none")
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modeDir, "discussion-modes.json"), []byte(`{
  "modes": [{
    "id": "impl-mode",
    "title": "可写实现",
    "writable": true,
    "script": "impl.star",
    "roles": [
      { "id": "member", "label": "成员", "minCount": 2 }
    ],
    "defaults": { "maxRounds": 1, "maxWallSeconds": 300 }
  }]
}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscussionWritableWorktreeAndCleanup(t *testing.T) {
	ctx := context.Background()
	repo := initDiscTestRepo(t)
	writeWritableMode(t, repo)

	newMock := func(id string) *discMockDriver {
		return &discMockDriver{
			agentInfo: &nodev1.Agent{
				Id:           id,
				Title:        id,
				Version:      "1.0",
				DefaultModel: "m1",
				DefaultMode:  "default",
				Modes: []*nodev1.AgentMode{
					{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
					{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
					{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
				},
			},
			onSend: func(c *discMockConn, _ driver.Input) {
				c.events <- driver.Upsert{Item: &nodev1.Item{
					Id:   "t1",
					Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "完成"}},
				}}
				c.events <- driver.TurnEnded{}
			},
		}
	}
	claudeDrv, codexDrv := newMock("claude"), newMock("codex")
	mgr, err := NewManager(ctx, openStore(t), func(*nodev1.Event) {}, discTestWS{"workspaces/1": repo}, discTestAtt{},
		map[string]driver.Driver{"claude": claudeDrv, "codex": codexDrv}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	room, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "可写讨论",
		Text:      "开始",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "impl-mode",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "A", Mode: "acceptEdits"},
				{Agent: "codex", Name: "B"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	roomSess, _ := mgr.Get(room.Name)
	waitDiscussionIdle(t, roomSess)

	snap := roomSess.snapshot()
	wantBranch := "discussion/" + idOf(room.Name)
	if snap.WorktreeBranch != wantBranch || snap.WorktreePath == "" || snap.WorktreePath == filepath.ToSlash(repo) {
		t.Fatalf("room worktree = (%q, %q), want new worktree on branch %q", snap.WorktreePath, snap.WorktreeBranch, wantBranch)
	}
	for _, p := range snap.Discussion.Participants {
		cs, err := mgr.Get(p.Session)
		if err != nil {
			t.Fatalf("get child %s: %v", p.Id, err)
		}
		child := cs.snapshot()
		if child.WorktreePath != snap.WorktreePath || child.WorktreeBranch != wantBranch {
			t.Fatalf("child %s worktree = (%q, %q), want (%q, %q)", p.Id, child.WorktreePath, child.WorktreeBranch, snap.WorktreePath, wantBranch)
		}
		if child.ReadOnly {
			t.Fatalf("child %s ReadOnly = true, want false", p.Id)
		}
		if child.Mode != "read-only" {
			t.Fatalf("child %s initial mode = %q, want read-only", p.Id, child.Mode)
		}
	}
	// Verify remove_worktree works on discussion rooms.
	if err := mgr.Delete(ctx, room.Name, true); err != nil {
		t.Fatalf("Delete discussion with removeWorktree: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(snap.WorktreePath)); !os.IsNotExist(err) {
		t.Fatalf("worktree %s still exists after Delete(removeWorktree=true): %v", snap.WorktreePath, err)
	}
}

func TestDiscussionReadOnlyReusesWorktreePath(t *testing.T) {
	ctx := context.Background()
	repo := initDiscTestRepo(t)
	wt, err := git.CreateWorktree(ctx, repo, "feat/review-target", "")
	if err != nil {
		t.Fatal(err)
	}

	newMock := func(id string) *discMockDriver {
		return &discMockDriver{
			agentInfo: &nodev1.Agent{Id: id, Title: id, Version: "1.0", DefaultModel: "m1", DefaultMode: "default"},
			onSend: func(c *discMockConn, _ driver.Input) {
				c.events <- driver.Upsert{Item: &nodev1.Item{
					Id:   "t1",
					Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "ok\n<!-- discussion-meta -->\nSTANCE: ok\nSTATUS: PASS"}},
				}}
				c.events <- driver.TurnEnded{}
			},
		}
	}
	mgr, err := NewManager(ctx, openStore(t), func(*nodev1.Event) {}, discTestWS{"workspaces/1": repo}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude"), "codex": newMock("codex")}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	room, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace:    "workspaces/1",
		WorktreePath: wt.Path,
		Agent:        DiscussionAgentID,
		Title:        "复用 worktree",
		Text:         "评审这个分支",
		Discussion: &nodev1.DiscussionConfig{
			Preset:    "committee",
			MaxRounds: 1,
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "A"},
				{Agent: "codex", Name: "B"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	roomSess, _ := mgr.Get(room.Name)
	waitDiscussionIdle(t, roomSess)

	snap := roomSess.snapshot()
	wantPath := filepath.ToSlash(wt.Path)
	if snap.WorktreePath != wantPath || snap.WorktreeBranch != "feat/review-target" {
		t.Fatalf("room worktree = (%q, %q), want (%q, feat/review-target)", snap.WorktreePath, snap.WorktreeBranch, wantPath)
	}
	for _, p := range snap.Discussion.Participants {
		cs, err := mgr.Get(p.Session)
		if err != nil {
			t.Fatalf("get child %s: %v", p.Id, err)
		}
		child := cs.snapshot()
		if child.WorktreePath != wantPath || child.WorktreeBranch != "feat/review-target" || !child.ReadOnly {
			t.Fatalf("child %s = (wt=%q, branch=%q, ro=%v), want (%q, feat/review-target, true)",
				p.Id, child.WorktreePath, child.WorktreeBranch, child.ReadOnly, wantPath)
		}
	}
}

func TestDiscussionWritableNonGitWorkspaceFails(t *testing.T) {
	ctx := context.Background()
	nonGitDir := t.TempDir()
	writeWritableMode(t, nonGitDir)

	newMock := func(id string) *discMockDriver {
		return &discMockDriver{agentInfo: &nodev1.Agent{Id: id, Title: id, Version: "1.0", DefaultModel: "m1", DefaultMode: "default"}}
	}
	mgr, err := NewManager(ctx, openStore(t), func(*nodev1.Event) {}, discTestWS{"workspaces/1": nonGitDir}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude"), "codex": newMock("codex")}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")

	_, err = mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "非 git 可写",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "impl-mode",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "A"},
				{Agent: "codex", Name: "B"},
			},
		},
	})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Create writable discussion in non-git workspace = %v, want FailedPrecondition", err)
	}
}

func TestDiscussionDeleteRemovesRoomDir(t *testing.T) {
	ctx := context.Background()
	wsDir := t.TempDir()
	nodeRoot := t.TempDir()

	newMock := func(id string) *discMockDriver {
		return &discMockDriver{agentInfo: &nodev1.Agent{Id: id, Title: id, Version: "1.0", DefaultModel: "m1", DefaultMode: "default"}}
	}
	mgr, err := NewManager(ctx, openStore(t), func(*nodev1.Event) {}, discTestWS{"workspaces/1": wsDir}, discTestAtt{},
		map[string]driver.Driver{"claude": newMock("claude"), "codex": newMock("codex")}, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetNodeRoot(nodeRoot)

	room, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "删除清理测试",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "A"},
				{Agent: "codex", Name: "B"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	roomDir := room.Discussion.RoomDir
	if err := os.MkdirAll(roomDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roomDir, "notes.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := mgr.Delete(ctx, room.Name, false); err != nil {
		t.Fatalf("Delete discussion: %v", err)
	}
	if _, err := os.Stat(roomDir); !os.IsNotExist(err) {
		t.Fatalf("room_dir %s still exists after Delete: %v", roomDir, err)
	}
}

func TestDiscussionBackendDiff(t *testing.T) {
	ctx := context.Background()
	repo := initDiscTestRepo(t)
	wt, err := git.CreateWorktree(ctx, repo, "discussion/diff-test", "")
	if err != nil {
		t.Fatal(err)
	}
	backend := &localDiscussionBackend{}

	diff, err := backend.Diff(ctx, wt.Path)
	if err != nil {
		t.Fatalf("clean Diff: %v", err)
	}
	if diff != "" {
		t.Fatalf("clean Diff = %q, want empty", diff)
	}

	if err := os.WriteFile(filepath.Join(wt.Path, "hello.txt"), []byte("new file line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diff, err = backend.Diff(ctx, wt.Path)
	if err != nil {
		t.Fatalf("Diff with new file: %v", err)
	}
	if !strings.Contains(diff, "hello.txt") || !strings.Contains(diff, "+new file line") {
		t.Fatalf("Diff missing new file content:\n%s", diff)
	}

	big := strings.Repeat("中文行内容测试\n", 20000)
	if err := os.WriteFile(filepath.Join(wt.Path, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	diff, err = backend.Diff(ctx, wt.Path)
	if err != nil {
		t.Fatalf("Diff with oversized file: %v", err)
	}
	if !strings.HasSuffix(diff, "（diff 过长，已截断）") || !utf8.ValidString(diff) {
		t.Fatalf("oversized Diff should be valid UTF-8 truncated with notice, len=%d suffix=%q", len(diff), diff[max(0, len(diff)-60):])
	}
}

func TestDiscussionReadOnlyRiskNotice(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t)

	replyFn := func(c *discMockConn, _ driver.Input) {
		c.events <- driver.Upsert{Item: &nodev1.Item{
			Id:   "t1",
			Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "分析结论\n<!-- discussion-meta -->\nSTANCE: ok\nSTATUS: PASS"}},
		}}
		c.events <- driver.TurnEnded{}
	}
	claudeDrv := &discMockDriver{
		agentInfo: &nodev1.Agent{
			Id:           "claude",
			Title:        "Claude",
			Version:      "1.0",
			DefaultModel: "m1",
			DefaultMode:  "default",
			Modes: []*nodev1.AgentMode{
				{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			},
		},
		onSend: replyFn,
	}
	hermesDrv := &discMockDriver{
		agentInfo: &nodev1.Agent{
			Id:           "hermes",
			Title:        "Hermes Agent",
			Version:      "0.23.6",
			DefaultModel: "m1",
			DefaultMode:  "ask",
			Modes: []*nodev1.AgentMode{
				{Id: "ask", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
				{Id: "workspace_session", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
				{Id: "session", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
			},
		},
		onSend: replyFn,
	}

	mgr, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, discTestWS{"workspaces/1": dir}, discTestAtt{},
		map[string]driver.Driver{"claude": claudeDrv, "hermes": hermesDrv}, []string{"claude", "hermes"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	mgr.SetLocalNodeID("local")
	mgr.SetTitleGenerator(nil)

	room, err := mgr.Create(context.Background(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/1",
		Agent:     DiscussionAgentID,
		Title:     "只读风险提示测试",
		Text:      "讨论方案",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Agent: "claude", Name: "Claude"},
				{Agent: "hermes", Name: "Hermes"},
			},
			MaxRounds: 1,
		},
	})
	if err != nil {
		t.Fatalf("Create discussion: %v", err)
	}

	roomSess, _ := mgr.Get(room.Name)
	deadline := time.Now().Add(10 * time.Second)
	for {
		snap := roomSess.snapshot()
		if snap.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if snap.State == nodev1.SessionState_SESSION_STATE_FAILED {
				t.Fatalf("discussion failed: %s", snap.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for discussion room to finish")
		}
		time.Sleep(20 * time.Millisecond)
	}

	items, err := st.Items(roomSess.id)
	if err != nil {
		t.Fatal(err)
	}
	wantWarning := "Hermes Agent 没有只读模式，作为只读参与者时仍可能通过终端等方式修改文件"
	var foundHermesWarning bool
	for _, it := range items {
		n := it.GetNotice()
		if n == nil || n.Level != nodev1.NoticeLevel_NOTICE_LEVEL_WARNING {
			continue
		}
		if n.Text == wantWarning {
			foundHermesWarning = true
		}
		if strings.Contains(n.Text, "Claude 没有只读模式") {
			t.Errorf("unexpected read-only risk warning for ASK-mode participant Claude: %q", n.Text)
		}
	}
	if !foundHermesWarning {
		t.Fatalf("expected warning notice %q on discussion room timeline, got items=%v", wantWarning, items)
	}
}
