package discussion

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/shellro"
	"github.com/1molchuan/trizano/server/node/driver"
)

func TestParseMeta(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		wantBody       string
		wantStance     string
		wantConfidence string
		wantStatus     nodev1.DiscussionVoteStatus
	}{
		{
			name: "standard marker",
			input: "我赞成虚拟 Conn 方案。\n\n<!-- discussion-meta -->\n" +
				"STANCE: 方案B-虚拟Conn\nCONFIDENCE: high\nSTATUS: CONTINUE",
			wantBody:       "我赞成虚拟 Conn 方案。",
			wantStance:     "方案B-虚拟Conn",
			wantConfidence: "high",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
		},
		{
			name: "chinese colons and fenced code block",
			input: "没有补充意见。\n\n```text\n<!-- discussion-meta -->\n" +
				"立场：方案B\n置信度：高\n状态：通过\n```",
			wantBody:       "没有补充意见。",
			wantStance:     "方案B",
			wantConfidence: "high",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS,
		},
		{
			name: "multiple markers picks last",
			input: "模板示例：\n<!-- discussion-meta -->\nSTANCE: <placeholder>\nSTATUS: CONTINUE|PASS|BLOCKED\n\n" +
				"正式回答：已确认无问题。\n\n<!-- discussion-meta -->\nSTANCE: 保持现状\nCONFIDENCE: medium\nSTATUS: PASS",
			wantBody: "模板示例：\n<!-- discussion-meta -->\nSTANCE: <placeholder>\nSTATUS: CONTINUE|PASS|BLOCKED\n\n" +
				"正式回答：已确认无问题。",
			wantStance:     "保持现状",
			wantConfidence: "medium",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS,
		},
		{
			name:           "standalone trailing PASS",
			input:          "同意上面的分析，没有新观点。\nPASS",
			wantBody:       "同意上面的分析，没有新观点。",
			wantStance:     "",
			wantConfidence: "",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS,
		},
		{
			name:           "unparseable falls back to CONTINUE",
			input:          "这是一个完全没有按格式输出元信息的回答。",
			wantBody:       "这是一个完全没有按格式输出元信息的回答。",
			wantStance:     "",
			wantConfidence: "",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
		},
		{
			name: "placeholder echoed by fake CLI falls back to CONTINUE",
			input: "echo: 规则\n<!-- discussion-meta -->\n" +
				"STANCE: <15字以内立场>\nCONFIDENCE: high|medium|low\nSTATUS: CONTINUE|PASS|BLOCKED",
			wantBody:       "echo: 规则",
			wantStance:     "",
			wantConfidence: "",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_CONTINUE,
		},
		{
			name: "blocked status with bullet decorators",
			input: "存在并发竞态。\n\n<!-- discussion-meta -->\n" +
				"- **STANCE**: 修复锁顺序\n- **CONFIDENCE**: low\n- **STATUS**: BLOCKED",
			wantBody:       "存在并发竞态。",
			wantStance:     "修复锁顺序",
			wantConfidence: "low",
			wantStatus:     nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_BLOCKED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseMeta(tc.input)
			if got.Body != tc.wantBody {
				t.Errorf("Body = %q, want %q", got.Body, tc.wantBody)
			}
			if got.Stance != tc.wantStance {
				t.Errorf("Stance = %q, want %q", got.Stance, tc.wantStance)
			}
			if got.Confidence != tc.wantConfidence {
				t.Errorf("Confidence = %q, want %q", got.Confidence, tc.wantConfidence)
			}
			if got.Status != tc.wantStatus {
				t.Errorf("Status = %v, want %v", got.Status, tc.wantStatus)
			}
		})
	}

	if NormalizeStance("方案 B - 虚拟 Conn！") != NormalizeStance("方案b虚拟conn") {
		t.Errorf("NormalizeStance mismatch: %q vs %q", NormalizeStance("方案 B - 虚拟 Conn！"), NormalizeStance("方案b虚拟conn"))
	}
}

func TestParseMentions(t *testing.T) {
	ps := []*nodev1.DiscussionParticipant{
		{Id: "p1", Name: "Claude (架构师)"},
		{Id: "p2", Name: "Codex"},
	}
	if got := ParseMentions("请 @Claude (架构师) 看一下，不要联系 foo@Codex.com", ps); len(got) != 1 || got[0] != "p1" {
		t.Fatalf("ParseMentions = %v, want [p1]", got)
	}
	if got := ParseMentions("＠p2 你觉得呢？@Codex", ps); len(got) != 1 || got[0] != "p2" {
		t.Fatalf("ParseMentions dedupe = %v, want [p2]", got)
	}
}

func TestPresetValidation(t *testing.T) {
	resolve := func(id string) (string, error) {
		switch id {
		case "claude":
			return "Claude Code", nil
		case "codex":
			return "Codex", nil
		case "opencode":
			return "OpenCode", nil
		default:
			return "", connect.Errorf(connect.CodeInvalidArgument, "unknown agent %q", id)
		}
	}

	// Default committee with 2 participants gets ids, names, roles, and chair.
	cfg, err := NormalizeAndValidateConfig(&nodev1.DiscussionConfig{
		Participants: []*nodev1.DiscussionParticipant{
			{Agent: "claude"},
			{Agent: "codex"},
		},
	}, mustBuiltinMode(t, "committee"), "local", resolve)
	if err != nil {
		t.Fatalf("committee valid: %v", err)
	}
	if cfg.ModeSnapshot.Id != "committee" || cfg.ChairParticipantId != "p1" || cfg.Participants[0].Role != "member" {
		t.Fatalf("unexpected normalized committee: %+v", cfg)
	}

	// Oxford requires pro + con + judge, and sets judge as chair.
	oxCfg, err := NormalizeAndValidateConfig(&nodev1.DiscussionConfig{
		Preset: "oxford",
		Participants: []*nodev1.DiscussionParticipant{
			{Agent: "claude"},
			{Agent: "codex"},
			{Agent: "opencode"},
		},
	}, mustBuiltinMode(t, "oxford"), "local", resolve)
	if err != nil {
		t.Fatalf("oxford valid: %v", err)
	}
	if oxCfg.ChairParticipantId != "p3" || oxCfg.Participants[2].Role != "judge" {
		t.Fatalf("unexpected oxford chair/roles: %+v", oxCfg)
	}

	// Review P1 roles must all have CanEdit == false.
	revMode := mustBuiltinMode(t, "review")
	for _, r := range revMode.Roles {
		if r.CanEdit {
			t.Fatalf("P1 review role %q must be read-only (CanEdit=false)", r.Id)
		}
	}

	// Reject remote participant in P1.
	if _, err := NormalizeAndValidateConfig(&nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Agent: "claude", NodeId: "remote-box"},
			{Agent: "codex"},
		},
	}, mustBuiltinMode(t, "committee"), "local", resolve); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("expected InvalidArgument for remote node, got %v", err)
	}

	// Reject nested discussion participant.
	if _, err := NormalizeAndValidateConfig(&nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Agent: "discussion"},
			{Agent: "codex"},
		},
	}, mustBuiltinMode(t, "committee"), "local", resolve); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("expected InvalidArgument for nested discussion, got %v", err)
	}

	// Explicit duplicate names are deduplicated without colliding with existing #n names.
	dupCfg, err := NormalizeAndValidateConfig(&nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Agent: "claude", Name: "X"},
			{Agent: "codex", Name: "X"},
			{Agent: "opencode", Name: "X #2"},
			{Agent: "claude", Name: "X"},
		},
	}, mustBuiltinMode(t, "committee"), "local", resolve)
	if err != nil {
		t.Fatalf("duplicate names valid: %v", err)
	}
	gotNames := make([]string, len(dupCfg.Participants))
	for i, p := range dupCfg.Participants {
		gotNames[i] = p.Name
	}
	if want := []string{"X", "X #3", "X #2", "X #4"}; !slices.Equal(gotNames, want) {
		t.Fatalf("deduped names = %v, want %v", gotNames, want)
	}
}

func mustBuiltinMode(t *testing.T, id string) *nodev1.DiscussionMode {
	t.Helper()
	mode, ok := BuiltinMode(id)
	if !ok {
		t.Fatalf("builtin mode %q not found", id)
	}
	return mode
}

func newTestConn(t *testing.T, opts Options) (*Conn, error) {
	t.Helper()
	if opts.Config.ModeSnapshot == nil {
		id := opts.Config.Preset
		if id == "" {
			id = "committee"
		}
		opts.Config = proto.Clone(opts.Config).(*nodev1.DiscussionConfig)
		opts.Config.ModeSnapshot = mustBuiltinMode(t, id)
	}
	return NewConn(opts)
}

// fakeBackend drives discussion.Conn deterministically in unit tests.
type setWriteCall struct {
	participantID string
	write         bool
}

type fakeBackend struct {
	mu           sync.Mutex
	conn         *Conn
	nextSess     int
	sessions     map[string]*fakeParticipant
	onSend       func(p *fakeParticipant, text string, turnSeq int64)
	unwatched    []string
	interrupted  []string
	answered     []string
	createErrFor map[string]error
	setWrites    []setWriteCall
	diffText     string
	diffDirs     []string
}

type fakeParticipant struct {
	spec         CreateParticipantSpec
	session      string
	turnSeq      int64
	promptsSent  []string
	turnResults  map[int64]string
	deniedByTurn map[int64][]DeniedOp
	latestResult string
	pending      []*nodev1.WatchPrompt
	usage        *nodev1.ContextUsage
	running      bool
	errMsg       string
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		sessions:     make(map[string]*fakeParticipant),
		createErrFor: make(map[string]error),
	}
}

func (b *fakeBackend) LocalNodeID() string { return "local" }

func (b *fakeBackend) SessionExists(_ context.Context, _, session string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.sessions[session]
	return ok
}

func (b *fakeBackend) CreateParticipant(_ context.Context, spec CreateParticipantSpec) (ParticipantSession, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.createErrFor[spec.ParticipantID]; err != nil {
		return ParticipantSession{}, err
	}
	b.nextSess++
	name := fmt.Sprintf("sessions/child-%d", b.nextSess)
	b.sessions[name] = &fakeParticipant{
		spec:         spec,
		session:      name,
		turnResults:  make(map[int64]string),
		deniedByTurn: make(map[int64][]DeniedOp),
		usage:        &nodev1.ContextUsage{},
	}
	return ParticipantSession{NodeID: "local", Session: name, Model: spec.Model, Mode: "plan"}, nil
}

func (b *fakeBackend) Send(_ context.Context, _, session, text string, _ []driver.Attachment) (int64, error) {
	b.mu.Lock()
	p := b.sessions[session]
	p.turnSeq++
	p.running = true
	p.promptsSent = append(p.promptsSent, text)
	seq := p.turnSeq
	onSend := b.onSend
	b.mu.Unlock()
	if onSend != nil {
		go onSend(p, text, seq)
	}
	return seq, nil
}

func (b *fakeBackend) Watch(_ context.Context, _, session, _ string, armedTurn int64, _ string) (string, error) {
	return fmt.Sprintf("watch-%s-%d", session, armedTurn), nil
}

func (b *fakeBackend) Unwatch(_ context.Context, _, session, _, watchID string) error {
	b.mu.Lock()
	b.unwatched = append(b.unwatched, session+":"+watchID)
	b.mu.Unlock()
	return nil
}

func (b *fakeBackend) ReadUsage(_ context.Context, _, session string) (*nodev1.ContextUsage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.sessions[session]
	return proto.Clone(p.usage).(*nodev1.ContextUsage), nil
}

func (b *fakeBackend) ReadTurnResult(_ context.Context, _, session string, turnSeq int64) (TurnResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.sessions[session]
	denied := slices.Clone(p.deniedByTurn[turnSeq])
	return TurnResult{
		Text:         p.turnResults[turnSeq],
		SessionError: p.errMsg,
		Context:      proto.Clone(p.usage).(*nodev1.ContextUsage),
		AutoDenied:   len(denied),
		Denied:       denied,
	}, nil
}

func (b *fakeBackend) ReadPendingPrompts(_ context.Context, _, session string) ([]*nodev1.WatchPrompt, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.sessions[session]
	var out []*nodev1.WatchPrompt
	for _, pq := range p.pending {
		out = append(out, proto.Clone(pq).(*nodev1.WatchPrompt))
	}
	return out, nil
}

func (b *fakeBackend) AnswerPrompt(_ context.Context, _, session, itemID, option, text string, _ []*nodev1.QuestionAnswer) error {
	b.mu.Lock()
	p := b.sessions[session]
	found := false
	var rest []*nodev1.WatchPrompt
	for _, pq := range p.pending {
		if pq.ItemId == itemID {
			found = true
			continue
		}
		rest = append(rest, pq)
	}
	if !found {
		b.mu.Unlock()
		return connect.NewError(connect.CodeFailedPrecondition, "这个请求已经处理过了")
	}
	p.pending = rest
	b.answered = append(b.answered, fmt.Sprintf("%s:%s:%s:%s", session, itemID, option, text))
	conn := b.conn
	seq := p.turnSeq
	cleared := len(rest) == 0
	b.mu.Unlock()
	// Mirror watchManager event delivery when all pending prompts are cleared.
	if cleared && conn != nil {
		conn.DeliverWatch([]*nodev1.WatchCallback{{
			NodeId:  "local",
			Session: session,
			Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_INPUT_CLEARED,
			TurnSeq: seq,
		}})
	}
	return nil
}

func (b *fakeBackend) Interrupt(_ context.Context, _, session string) error {
	b.mu.Lock()
	if p := b.sessions[session]; p != nil {
		p.running = false
	}
	b.interrupted = append(b.interrupted, session)
	b.mu.Unlock()
	return nil
}

func (b *fakeBackend) WaitIdle(_ context.Context, _, session string, _ time.Duration) error {
	return nil
}

func (b *fakeBackend) SetWrite(_ context.Context, _, session string, write bool) error {
	b.mu.Lock()
	if p := b.sessions[session]; p != nil {
		b.setWrites = append(b.setWrites, setWriteCall{participantID: p.spec.ParticipantID, write: write})
	}
	b.mu.Unlock()
	return nil
}

func (b *fakeBackend) Diff(_ context.Context, dir string) (string, error) {
	b.mu.Lock()
	b.diffDirs = append(b.diffDirs, dir)
	out := b.diffText
	b.mu.Unlock()
	return out, nil
}

func (b *fakeBackend) complete(p *fakeParticipant, reply string, tokens int64, cost float64) {
	b.completeWithDenied(p, reply, tokens, cost, nil)
}

func (b *fakeBackend) completeWithDenied(p *fakeParticipant, reply string, tokens int64, cost float64, denied []DeniedOp) {
	b.mu.Lock()
	p.latestResult = reply
	p.turnResults[p.turnSeq] = reply
	p.deniedByTurn[p.turnSeq] = slices.Clone(denied)
	p.running = false
	p.usage.TotalInputTokens += tokens
	p.usage.TotalOutputTokens += tokens / 2
	p.usage.CostUsd += cost
	seq := p.turnSeq
	conn := b.conn
	b.mu.Unlock()
	conn.DeliverWatch([]*nodev1.WatchCallback{{
		NodeId:  "local",
		Session: p.session,
		Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED,
		TurnSeq: seq,
	}})
}

func (b *fakeBackend) fail(p *fakeParticipant, msg string) {
	b.mu.Lock()
	p.errMsg = msg
	p.latestResult = ""
	p.running = false
	seq := p.turnSeq
	conn := b.conn
	b.mu.Unlock()
	conn.DeliverWatch([]*nodev1.WatchCallback{{
		NodeId:  "local",
		Session: p.session,
		Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_FAILED,
		TurnSeq: seq,
	}})
}

func (b *fakeBackend) needsInput(p *fakeParticipant, pq *nodev1.WatchPrompt) {
	b.mu.Lock()
	p.pending = append(p.pending, pq)
	var list []*nodev1.WatchPrompt
	for _, x := range p.pending {
		list = append(list, proto.Clone(x).(*nodev1.WatchPrompt))
	}
	seq := p.turnSeq
	conn := b.conn
	b.mu.Unlock()
	conn.DeliverWatch([]*nodev1.WatchCallback{{
		NodeId:         "local",
		Session:        p.session,
		Outcome:        nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT,
		TurnSeq:        seq,
		PendingPrompts: list,
	}})
}

func collectUntilTurnEnd(t *testing.T, conn *Conn) (events []driver.Event, end driver.TurnEnded) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case ev := <-conn.Events():
			events = append(events, ev)
			if te, ok := ev.(driver.TurnEnded); ok {
				return events, te
			}
		case <-timeout:
			t.Fatal("timed out waiting for TurnEnded")
		}
	}
}

func TestStateMachineCommitteeAndDeltaCursor(t *testing.T) {
	fb := newFakeBackend()
	cfg := &nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
			{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
		},
		ChairParticipantId: "p1",
		MaxRounds:          3,
	}

	fb.onSend = func(p *fakeParticipant, text string, turnSeq int64) {
		switch {
		case strings.Contains(text, `phase="独立盲答"`):
			fb.complete(p, fmt.Sprintf("Blind-%s\n<!-- discussion-meta -->\nSTANCE: %s-opt\nCONFIDENCE: high\nSTATUS: CONTINUE", p.spec.ParticipantID, p.spec.ParticipantID), 100, 0.01)
		case strings.Contains(text, `phase="交叉质询"`):
			if strings.Contains(text, `round="2"`) {
				fb.complete(p, fmt.Sprintf("Cross2-%s\n<!-- discussion-meta -->\nSTANCE: %s-v2\nCONFIDENCE: medium\nSTATUS: CONTINUE", p.spec.ParticipantID, p.spec.ParticipantID), 120, 0.02)
			} else {
				fb.complete(p, fmt.Sprintf("Cross3-%s\n<!-- discussion-meta -->\nSTANCE: %s-v3\nCONFIDENCE: high\nSTATUS: CONTINUE", p.spec.ParticipantID, p.spec.ParticipantID), 120, 0.02)
			}
		case strings.Contains(text, `phase="主席总结"`):
			fb.complete(p, "最终总结：综合共识与分歧。", 200, 0.03)
		}
	}

	conn, err := newTestConn(t, Options{
		RoomSession: "sessions/room1",
		Workspace:   "workspaces/1",
		Config:      cfg,
		Backend:     fb,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fb.conn = conn

	if err := conn.Send(driver.Input{Text: "选哪套架构方案？"}); err != nil {
		t.Fatal(err)
	}
	events, end := collectUntilTurnEnd(t, conn)
	if end.Err != nil {
		t.Fatalf("unexpected error: %v", end.Err)
	}

	var entries []*nodev1.DiscussionEntry
	for _, ev := range events {
		if u, ok := ev.(driver.Upsert); ok {
			if e := u.Item.GetDiscussion(); e != nil {
				entries = append(entries, e)
			}
		}
	}
	// Round 1 blind (2) + Round 2 cross (2) + Round 3 cross (2) + Synthesis (1) = 7.
	if len(entries) != 7 {
		t.Fatalf("got %d entries, want 7", len(entries))
	}
	last := entries[len(entries)-1]
	if last.Kind != nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS || last.ParticipantId != "p1" {
		t.Fatalf("unexpected synthesis entry: %+v", last)
	}

	// Verify strict delta cursor isolation on Alice (p1):
	// Prompt 1 (Blind): sees neither Blind-p1 nor Blind-p2.
	// Prompt 2 (Cross r2): sees Blind-p2, NOT Blind-p1.
	// Prompt 3 (Cross r3): sees Cross2-p2, NOT Blind-p2 again and NOT Cross2-p1.
	// Prompt 4 (Synthesis): sees full transcript including Blind-p1, Blind-p2, Cross3-p2.
	fb.mu.Lock()
	var alice *fakeParticipant
	for _, p := range fb.sessions {
		if p.spec.ParticipantID == "p1" {
			alice = p
		}
	}
	fb.mu.Unlock()
	if alice == nil || len(alice.promptsSent) != 4 {
		t.Fatalf("expected 4 prompts to Alice, got %+v", alice)
	}
	if !strings.Contains(alice.promptsSent[0], shellro.Summary()) {
		t.Errorf("read-only prompt missing shellro.Summary(): %s", alice.promptsSent[0])
	}
	if strings.Contains(alice.promptsSent[0], "沙箱") {
		t.Errorf("read-only prompt should not mention sandbox: %s", alice.promptsSent[0])
	}
	if strings.Contains(alice.promptsSent[0], "Blind-p2") {
		t.Errorf("blind round leaked other participant: %s", alice.promptsSent[0])
	}
	if !strings.Contains(alice.promptsSent[1], "Blind-p2") || strings.Contains(alice.promptsSent[1], "Blind-p1") {
		t.Errorf("round 2 delta wrong: %s", alice.promptsSent[1])
	}
	if !strings.Contains(alice.promptsSent[2], "Cross2-p2") || strings.Contains(alice.promptsSent[2], "Blind-p2") || strings.Contains(alice.promptsSent[2], "Cross2-p1") {
		t.Errorf("round 3 delta repeated old entries or self: %s", alice.promptsSent[2])
	}
	if !strings.Contains(alice.promptsSent[3], "Blind-p1") || !strings.Contains(alice.promptsSent[3], "Cross3-p2") {
		t.Errorf("synthesis missing full transcript: %s", alice.promptsSent[3])
	}
}

func TestStoppingConditions(t *testing.T) {
	t.Run("all PASS stops early", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			switch {
			case strings.Contains(text, `phase="独立盲答"`):
				fb.complete(p, "观点\n<!-- discussion-meta -->\nSTANCE: X\nSTATUS: CONTINUE", 50, 0.01)
			case strings.Contains(text, `phase="交叉质询"`):
				fb.complete(p, "无补充\n<!-- discussion-meta -->\nSTANCE: X\nSTATUS: PASS", 50, 0.01)
			default:
				fb.complete(p, "总结完成", 50, 0.01)
			}
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "议题"})
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatal(end.Err)
		}
		// Blind (2) + Cross r2 (2) + Synthesis (1) = 5 (did NOT run r3).
		count := 0
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok && u.Item.GetDiscussion() != nil {
				count++
			}
		}
		if count != 5 {
			t.Fatalf("got %d entries, want 5 (early stop on all PASS)", count)
		}
	})

	t.Run("stance agreement stops only after cross-examine", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			switch {
			case strings.Contains(text, `phase="独立盲答"`):
				// Same stance in blind round must NOT skip cross-examine!
				fb.complete(p, "盲答\n<!-- discussion-meta -->\nSTANCE: 方案B\nCONFIDENCE: high\nSTATUS: CONTINUE", 50, 0.01)
			case strings.Contains(text, `phase="交叉质询"`):
				stance := "方案 B！"
				if p.spec.ParticipantID == "p2" {
					stance = "方案b"
				}
				fb.complete(p, "质询\n<!-- discussion-meta -->\nSTANCE: "+stance+"\nCONFIDENCE: high\nSTATUS: CONTINUE", 50, 0.01)
			default:
				fb.complete(p, "一致结论", 50, 0.01)
			}
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "议题"})
		events, _ := collectUntilTurnEnd(t, conn)
		var crossCount int
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok {
				if e := u.Item.GetDiscussion(); e != nil && e.Kind == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_CROSS_EXAMINE {
					crossCount++
				}
			}
		}
		if crossCount != 2 {
			t.Fatalf("crossCount = %d, want 2 (1 cross round before converging)", crossCount)
		}
	})

	t.Run("cost budget stops early", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxCostUsd:         0.05,
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			if strings.Contains(text, `phase="主席总结"`) {
				fb.complete(p, "预算触发总结", 50, 0.01)
				return
			}
			fb.complete(p, "发言\n<!-- discussion-meta -->\nSTANCE: "+p.spec.ParticipantID+"\nSTATUS: CONTINUE", 50, 0.04)
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "议题"})
		events, _ := collectUntilTurnEnd(t, conn)
		// Blind (2, cost=0.08 >= 0.05) -> straight to Synthesis (1) = 3 entries.
		count := 0
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok && u.Item.GetDiscussion() != nil {
				count++
			}
		}
		if count != 3 {
			t.Fatalf("got %d entries, want 3 (stopped after cost cap)", count)
		}
	})
}

func TestApprovalBubblingAndDirectChildAnswer(t *testing.T) {
	fb := newFakeBackend()
	cfg := &nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
			{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
		},
		ChairParticipantId: "p1",
		MaxRounds:          1,
	}

	p1Ready := make(chan *fakeParticipant, 2)
	p2Ready := make(chan *fakeParticipant, 2)

	fb.onSend = func(p *fakeParticipant, text string, _ int64) {
		if strings.Contains(text, `phase="主席总结"`) {
			fb.complete(p, "最终总结", 50, 0.01)
			return
		}
		if p.spec.ParticipantID == "p1" {
			fb.needsInput(p, &nodev1.WatchPrompt{
				ItemId: "tool-1",
				Kind:   nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
				Title:  "执行只读查询",
				Body:   "git status",
				Options: []*nodev1.PromptOption{
					{Id: "allow", Label: "允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
					{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
				},
			})
			p1Ready <- p
		} else {
			fb.needsInput(p, &nodev1.WatchPrompt{
				ItemId: "tool-2",
				Kind:   nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
				Title:  "读取日志",
				Body:   "cat app.log",
				Options: []*nodev1.PromptOption{
					{Id: "allow", Label: "允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				},
			})
			p2Ready <- p
		}
	}

	conn, err := newTestConn(t, Options{
		RoomSession: "sessions/room",
		Workspace:   "workspaces/1",
		Config:      cfg,
		Backend:     fb,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fb.conn = conn

	_ = conn.Send(driver.Input{Text: "分析问题"})

	// Wait until both proxy prompts appear.
	var proxy1, proxy2 *nodev1.Item
	deadline := time.After(5 * time.Second)
	for proxy1 == nil || proxy2 == nil {
		select {
		case ev := <-conn.Events():
			if u, ok := ev.(driver.Upsert); ok && u.Item.GetPrompt() != nil {
				if u.Item.Id == "proxy-p1-tool-1" {
					proxy1 = u.Item
				}
				if u.Item.Id == "proxy-p2-tool-2" {
					proxy2 = u.Item
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for proxy prompts (proxy1=%v, proxy2=%v)", proxy1 != nil, proxy2 != nil)
		}
	}

	// Answer proxy1 FROM the discussion room -> forwarded to p1 child session.
	if err := conn.Answer(proxy1, "allow", ""); err != nil {
		t.Fatalf("conn.Answer(proxy1): %v", err)
	}
	p1 := <-p1Ready
	p2 := <-p2Ready

	// Answer tool-2 DIRECTLY in p2's child session -> proxy2 must auto-cancel!
	if err := fb.AnswerPrompt(context.Background(), "local", p2.session, "tool-2", "allow", "", nil); err != nil {
		t.Fatalf("direct child AnswerPrompt: %v", err)
	}

	// Wait for proxy2 to be upserted as CANCELED by proxy reconciler.
	var proxy2Canceled bool
	deadline = time.After(3 * time.Second)
	for !proxy2Canceled {
		select {
		case ev := <-conn.Events():
			if u, ok := ev.(driver.Upsert); ok && u.Item.Id == "proxy-p2-tool-2" {
				if u.Item.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_CANCELED {
					proxy2Canceled = true
				}
			}
		case <-deadline:
			t.Fatal("proxy2 was not auto-canceled after direct child answer")
		}
	}

	// Complete both participants so synthesis finishes cleanly.
	fb.complete(p1, "p1 done", 50, 0.01)
	fb.complete(p2, "p2 done", 50, 0.01)
	_, end := collectUntilTurnEnd(t, conn)
	if end.Err != nil {
		t.Fatalf("unexpected TurnEnded err: %v", end.Err)
	}
}

func TestSingleFailureContinuesAndAllFailureAborts(t *testing.T) {
	t.Run("single participant fails, other continues to synthesis", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          1,
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			if strings.Contains(text, `phase="主席总结"`) {
				fb.complete(p, "单人结论汇总", 40, 0.01)
				return
			}
			if p.spec.ParticipantID == "p2" {
				fb.fail(p, "API rate limit")
				return
			}
			fb.complete(p, "正常输出", 40, 0.01)
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "议题"})
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("expected success despite 1 failure, got %v", end.Err)
		}
		var sawSynth, sawWarn bool
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok {
				if e := u.Item.GetDiscussion(); e != nil && e.Kind == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS {
					sawSynth = true
				}
				if n := u.Item.GetNotice(); n != nil && n.Level == nodev1.NoticeLevel_NOTICE_LEVEL_WARNING {
					sawWarn = true
				}
			}
		}
		if !sawSynth || !sawWarn {
			t.Fatalf("sawSynth=%v sawWarn=%v, want both true", sawSynth, sawWarn)
		}
	})

	t.Run("all participants fail aborts run", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
		}
		fb.onSend = func(p *fakeParticipant, _ string, _ int64) {
			fb.fail(p, "boom")
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "议题"})
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err == nil {
			t.Fatal("expected error when all participants fail")
		}
	})
}

func TestSteerSummarizeAndInterrupt(t *testing.T) {
	t.Run("steer summarize jumps straight to chair synthesis", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
		}
		inCross := make(chan struct{}, 2)
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			switch {
			case strings.Contains(text, `phase="独立盲答"`):
				fb.complete(p, "盲答内容-"+p.spec.ParticipantID, 30, 0.01)
			case strings.Contains(text, `phase="交叉质询"`):
				// Hang in cross-examine until user clicks "立即总结".
				inCross <- struct{}{}
			case strings.Contains(text, `phase="主席总结"`):
				fb.complete(p, "提前总结完成", 30, 0.01)
			}
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "讨论主题"})
		<-inCross
		<-inCross
		if err := conn.Steer(driver.Input{Text: "/summarize"}); err != nil {
			t.Fatal(err)
		}
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("unexpected error: %v", end.Err)
		}
		var gotSynth string
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok {
				if e := u.Item.GetDiscussion(); e != nil && e.Kind == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS {
					gotSynth = e.Text
				}
			}
		}
		if gotSynth != "提前总结完成" {
			t.Fatalf("got synthesis %q, want 提前总结完成", gotSynth)
		}
	})

	t.Run("interrupt cancels active speakers and unwatches", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
		}
		started := make(chan struct{}, 2)
		fb.onSend = func(_ *fakeParticipant, _ string, _ int64) {
			started <- struct{}{}
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "讨论主题"})
		<-started
		<-started
		if err := conn.Interrupt(); err != nil {
			t.Fatal(err)
		}
		_, _ = collectUntilTurnEnd(t, conn)
		fb.mu.Lock()
		defer fb.mu.Unlock()
		if len(fb.interrupted) != 2 || len(fb.unwatched) != 2 {
			t.Fatalf("interrupted=%v unwatched=%v, want 2 each", fb.interrupted, fb.unwatched)
		}
	})

	t.Run("steer text is injected into next round", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "B", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          2,
		}
		releaseBlind := make(chan struct{})
		blindEntered := make(chan struct{}, 2)
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			switch {
			case strings.Contains(text, `phase="独立盲答"`):
				blindEntered <- struct{}{}
				<-releaseBlind
				fb.complete(p, "盲答-"+p.spec.ParticipantID, 20, 0.01)
			case strings.Contains(text, `phase="交叉质询"`):
				fb.complete(p, "质询-"+p.spec.ParticipantID, 20, 0.01)
			default:
				fb.complete(p, "总结", 20, 0.01)
			}
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/r", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "讨论主题"})
		<-blindEntered
		<-blindEntered
		_ = conn.Steer(driver.Input{Text: "补充约束：必须兼容 Windows"})
		close(releaseBlind)
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatal(end.Err)
		}
		fb.mu.Lock()
		defer fb.mu.Unlock()
		for _, p := range fb.sessions {
			if len(p.promptsSent) < 2 || !strings.Contains(p.promptsSent[1], "必须兼容 Windows") {
				t.Errorf("participant %s round 2 missed steer text: %v", p.spec.ParticipantID, p.promptsSent)
			}
		}
	})
}

func TestOxfordAndReviewPresets(t *testing.T) {
	t.Run("oxford runs pro/con blind+cross and judge synthesis", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "oxford",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "正方", Agent: "claude", Role: "pro"},
				{Id: "p2", Name: "反方", Agent: "codex", Role: "con"},
				{Id: "p3", Name: "裁判", Agent: "opencode", Role: "judge"},
			},
			ChairParticipantId: "p3",
			MaxRounds:          2,
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			if p.spec.ParticipantID == "p3" {
				fb.complete(p, "裁判最终裁决", 30, 0.01)
				return
			}
			fb.complete(p, p.spec.ParticipantID+" 论点\n<!-- discussion-meta -->\nSTANCE: "+p.spec.ParticipantID+"\nSTATUS: CONTINUE", 30, 0.01)
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/ox", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "是否采用微服务"})
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatal(end.Err)
		}
		var judgeEntries int
		for _, ev := range events {
			if u, ok := ev.(driver.Upsert); ok {
				if e := u.Item.GetDiscussion(); e != nil && e.ParticipantId == "p3" {
					judgeEntries++
					if e.Kind != nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS {
						t.Errorf("judge should only speak in synthesis, got %v", e.Kind)
					}
				}
			}
		}
		if judgeEntries != 1 {
			t.Fatalf("judgeEntries = %d, want 1", judgeEntries)
		}
	})

	t.Run("review runs author -> blind reviewers -> cross -> synthesis", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "review",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "主讲", Agent: "claude", Role: "author"},
				{Id: "p2", Name: "评审1", Agent: "codex", Role: "reviewer"},
				{Id: "p3", Name: "评审2", Agent: "opencode", Role: "reviewer"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          3,
		}
		fb.onSend = func(p *fakeParticipant, text string, _ int64) {
			if strings.Contains(text, `phase="评审结论"`) {
				fb.complete(p, "评审结论清单", 30, 0.01)
				return
			}
			if strings.Contains(text, `phase="答辩复审"`) {
				fb.complete(p, "无阻塞项\n<!-- discussion-meta -->\nSTANCE: 通过\nSTATUS: PASS", 30, 0.01)
				return
			}
			fb.complete(p, "发言-"+p.spec.ParticipantID+"\n<!-- discussion-meta -->\nSTANCE: 待复核\nSTATUS: CONTINUE", 30, 0.01)
		}
		conn, _ := newTestConn(t, Options{RoomSession: "sessions/rev", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		defer conn.Close()
		fb.conn = conn
		_ = conn.Send(driver.Input{Text: "评审讨论室方案"})
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatal(end.Err)
		}
		// Verify reviewers saw author's proposal in phase 2, NOT each other.
		fb.mu.Lock()
		defer fb.mu.Unlock()
		for _, p := range fb.sessions {
			if p.spec.ParticipantID == "p2" {
				if !strings.Contains(p.promptsSent[0], "发言-p1") || strings.Contains(p.promptsSent[0], "发言-p3") {
					t.Errorf("reviewer p2 blind review visibility wrong: %s", p.promptsSent[0])
				}
			}
		}
	})
}

func TestSingleMentionDirect(t *testing.T) {
	fb := newFakeBackend()
	cfg := &nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
			{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
		},
		ChairParticipantId: "p1",
	}
	fb.onSend = func(p *fakeParticipant, _ string, _ int64) {
		fb.complete(p, "仅回复 Bob 的部分", 20, 0.01)
	}
	conn, _ := newTestConn(t, Options{RoomSession: "sessions/m", Workspace: "workspaces/1", Config: cfg, Backend: fb})
	defer conn.Close()
	fb.conn = conn

	_ = conn.Send(driver.Input{Text: "@Bob 请单独解释一下这部分"})
	events, end := collectUntilTurnEnd(t, conn)
	if end.Err != nil {
		t.Fatal(end.Err)
	}
	var entries []*nodev1.DiscussionEntry
	for _, ev := range events {
		if u, ok := ev.(driver.Upsert); ok && u.Item.GetDiscussion() != nil {
			entries = append(entries, u.Item.GetDiscussion())
		}
	}
	if len(entries) != 1 || entries[0].ParticipantId != "p2" {
		t.Fatalf("expected 1 direct reply from p2, got %+v", entries)
	}
	_ = errors.New("")
}

func TestDeniedRetry(t *testing.T) {
	t.Run("retries once on empty reply with Denied and does not double-count usage", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          1,
		}
		fb.onSend = func(p *fakeParticipant, text string, turnSeq int64) {
			if strings.Contains(text, `phase="主席总结"`) {
				fb.complete(p, "最终总结", 40, 0.01)
				return
			}
			if p.spec.ParticipantID == "p2" {
				if turnSeq == 1 {
					fb.completeWithDenied(p, "", 100, 0.01, []DeniedOp{
						{Tool: "shell", Target: "ls -la /tmp/{a,b}", Reason: "禁止的命令"},
					})
					return
				}
				fb.complete(p, "改用只读工具后的分析", 80, 0.02)
				return
			}
			fb.complete(p, "Alice 盲答", 50, 0.01)
		}

		conn, err := newTestConn(t, Options{RoomSession: "sessions/retry-ok", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fb.conn = conn

		if err := conn.Send(driver.Input{Text: "分析架构"}); err != nil {
			t.Fatal(err)
		}
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("unexpected error: %v", end.Err)
		}

		var bobEntry *nodev1.DiscussionEntry
		var infoNotices, warnNotices []string
		for _, ev := range events {
			u, ok := ev.(driver.Upsert)
			if !ok {
				continue
			}
			if e := u.Item.GetDiscussion(); e != nil && e.ParticipantId == "p2" {
				bobEntry = e
			}
			if n := u.Item.GetNotice(); n != nil {
				if n.Level == nodev1.NoticeLevel_NOTICE_LEVEL_INFO {
					infoNotices = append(infoNotices, n.Text)
				} else if n.Level == nodev1.NoticeLevel_NOTICE_LEVEL_WARNING {
					warnNotices = append(warnNotices, n.Text)
				}
			}
		}
		if bobEntry == nil || bobEntry.Text != "改用只读工具后的分析" {
			t.Fatalf("bob entry = %+v, want normal reply after retry", bobEntry)
		}
		if len(warnNotices) != 0 {
			t.Fatalf("unexpected warnings: %v", warnNotices)
		}
		wantInfo := "已拦截 Bob 的操作：`ls -la /tmp/{a,b}`（禁止的命令），已提示它换用允许的方式继续"
		if !slices.Contains(infoNotices, wantInfo) {
			t.Fatalf("info notices = %v, want %q", infoNotices, wantInfo)
		}

		fb.mu.Lock()
		var bobPrompts []string
		for _, p := range fb.sessions {
			if p.spec.ParticipantID == "p2" {
				bobPrompts = slices.Clone(p.promptsSent)
			}
		}
		fb.mu.Unlock()
		if len(bobPrompts) != 2 {
			t.Fatalf("bob received %d prompts, want 2", len(bobPrompts))
		}
		if !strings.Contains(bobPrompts[1], "ls -la /tmp/{a,b}") || !strings.Contains(bobPrompts[1], shellro.Summary()) {
			t.Fatalf("retry prompt missing denied command or rules:\n%s", bobPrompts[1])
		}

		// p1: 50+40=90 in, 25+20=45 out, $0.02; p2: 100+80=180 in, 50+40=90 out, $0.03.
		if end.Usage.InputTokens != 270 || end.Usage.OutputTokens != 135 || math.Abs(end.Usage.CostUSD-0.05) > 1e-9 {
			t.Fatalf("usage = %+v, want input=270 output=135 cost=0.05", end.Usage)
		}
	})

	t.Run("marks failed when retry still returns empty", func(t *testing.T) {
		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          1,
		}
		fb.onSend = func(p *fakeParticipant, text string, turnSeq int64) {
			if strings.Contains(text, `phase="主席总结"`) {
				fb.complete(p, "单人总结", 40, 0.01)
				return
			}
			if p.spec.ParticipantID == "p2" {
				if turnSeq == 1 {
					fb.completeWithDenied(p, "", 100, 0.01, []DeniedOp{
						{Tool: "shell", Target: "rm -rf /tmp/x", Reason: "写操作"},
						{Tool: "edit", Target: "a.go", Reason: "只读"},
					})
					return
				}
				fb.completeWithDenied(p, "", 20, 0.005, []DeniedOp{
					{Tool: "edit", Target: "b.go", Reason: "只读"},
				})
				return
			}
			fb.complete(p, "Alice 盲答", 50, 0.01)
		}

		conn, err := newTestConn(t, Options{RoomSession: "sessions/retry-fail", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fb.conn = conn

		if err := conn.Send(driver.Input{Text: "分析架构"}); err != nil {
			t.Fatal(err)
		}
		events, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("unexpected error: %v", end.Err)
		}

		var infoNotices, warnNotices []string
		for _, ev := range events {
			u, ok := ev.(driver.Upsert)
			if !ok {
				continue
			}
			if e := u.Item.GetDiscussion(); e != nil && e.ParticipantId == "p2" {
				t.Fatalf("unexpected entry recorded for failed p2: %+v", e)
			}
			if n := u.Item.GetNotice(); n != nil {
				if n.Level == nodev1.NoticeLevel_NOTICE_LEVEL_INFO {
					infoNotices = append(infoNotices, n.Text)
				} else if n.Level == nodev1.NoticeLevel_NOTICE_LEVEL_WARNING {
					warnNotices = append(warnNotices, n.Text)
				}
			}
		}

		fb.mu.Lock()
		var bobPromptCount int
		for _, p := range fb.sessions {
			if p.spec.ParticipantID == "p2" {
				bobPromptCount = len(p.promptsSent)
			}
		}
		fb.mu.Unlock()
		if bobPromptCount != 2 {
			t.Fatalf("bob received %d prompts, want 2 (at most 1 retry)", bobPromptCount)
		}

		wantInfo1 := "已拦截 Bob 的操作：`rm -rf /tmp/x`（写操作）等 2 项，已提示它换用允许的方式继续"
		wantInfo2 := "已拦截 Bob 的操作：`b.go`（只读）"
		wantWarn := "参与者 Bob 本轮未完成（返回内容为空）"
		if !slices.Contains(infoNotices, wantInfo1) || !slices.Contains(infoNotices, wantInfo2) {
			t.Fatalf("info notices = %v, want %q and %q", infoNotices, wantInfo1, wantInfo2)
		}
		if !slices.Contains(warnNotices, wantWarn) {
			t.Fatalf("warn notices = %v, want %q", warnNotices, wantWarn)
		}
	})
}

// Q2 #1, #2, #3: ask(write=) error in read-only room, SetWrite & legacy canEdit defaults,
// and write-step vs read-step prompt rules.
func TestWritableRoomDispatchAndPrompts(t *testing.T) {
	const writeRule = "本步可以修改当前讨论分支（独立 worktree）里的文件并运行命令，其他成员会看到你的改动。"

	t.Run("read-only room rejects ask(write=True)", func(t *testing.T) {
		mode := customScriptMode("ro-write-err", `
def run(room):
    room.stage("非法写")
    room.ask(room.chair, "尝试修改", write = True)
`, []*nodev1.DiscussionRole{{Id: "member", Label: "成员", MinCount: 2}}, 2)

		fb := newFakeBackend()
		cfg := &nodev1.DiscussionConfig{
			Preset: "ro-write-err",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          2,
			ModeSnapshot:       mode,
		}
		conn, err := NewConn(Options{RoomSession: "sessions/ro-w", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "测试只读报错"})
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err == nil || !strings.Contains(end.Err.Error(), "writable") {
			t.Fatalf("expected writable error in read-only room, got: %v", end.Err)
		}
		fb.mu.Lock()
		gotSetWrites := slices.Clone(fb.setWrites)
		fb.mu.Unlock()
		if len(gotSetWrites) != 0 {
			t.Fatalf("read-only room must not call SetWrite, got %+v", gotSetWrites)
		}
	})

	t.Run("writable room toggles SetWrite and prompt rules across write and read steps", func(t *testing.T) {
		mode := customScriptMode("impl-review", `
def run(room):
    coder = room.by_role("coder")
    reviewer = room.by_role("reviewer")
    room.stage("代码实现")
    room.ask(coder, "实现改动", see = "none", write = True)
    room.stage("代码评审")
    room.ask(coder + reviewer, "评审改动", see = "new", parallel = False)
`, []*nodev1.DiscussionRole{
			{Id: "coder", Label: "实现者", MinCount: 1, MaxCount: 1, IsChair: true},
			{Id: "reviewer", Label: "评审者", MinCount: 1, MaxCount: 2},
		}, 4)
		mode.Writable = true

		fb := newFakeBackend()
		fb.onSend = func(p *fakeParticipant, _ string, _ int64) {
			fb.complete(p, "完成", 20, 0.01)
		}
		cfg := &nodev1.DiscussionConfig{
			Preset: "impl-review",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Coder", Agent: "claude", Role: "coder"},
				{Id: "p2", Name: "Reviewer", Agent: "codex", Role: "reviewer"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          4,
			ModeSnapshot:       mode,
		}
		conn, err := NewConn(Options{RoomSession: "sessions/w-toggle", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "实现并评审"})
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("unexpected error: %v", end.Err)
		}

		wantCalls := []setWriteCall{
			{participantID: "p1", write: true},
			{participantID: "p1", write: false},
			{participantID: "p2", write: false},
		}
		fb.mu.Lock()
		gotCalls := slices.Clone(fb.setWrites)
		var coderPrompts, reviewerPrompts []string
		for _, p := range fb.sessions {
			switch p.spec.ParticipantID {
			case "p1":
				coderPrompts = slices.Clone(p.promptsSent)
			case "p2":
				reviewerPrompts = slices.Clone(p.promptsSent)
			}
		}
		fb.mu.Unlock()

		if !slices.Equal(gotCalls, wantCalls) {
			t.Fatalf("SetWrite calls = %+v, want %+v", gotCalls, wantCalls)
		}
		if len(coderPrompts) != 2 || len(reviewerPrompts) != 1 {
			t.Fatalf("prompt counts coder=%d reviewer=%d, want 2 and 1", len(coderPrompts), len(reviewerPrompts))
		}
		// Write step prompt has write rule and not read-only rule.
		if !strings.Contains(coderPrompts[0], writeRule) || strings.Contains(coderPrompts[0], shellro.Summary()) {
			t.Fatalf("write-step prompt mismatch:\n%s", coderPrompts[0])
		}
		// Read step prompts have read-only rule and not write rule.
		for _, pr := range []string{coderPrompts[1], reviewerPrompts[0]} {
			if !strings.Contains(pr, shellro.Summary()) || strings.Contains(pr, writeRule) {
				t.Fatalf("read-step prompt mismatch:\n%s", pr)
			}
		}
	})

	t.Run("legacy canEdit role defaults to write=True when write omitted", func(t *testing.T) {
		mode := customScriptMode("legacy-edit", `
def run(room):
    room.stage("默认步")
    room.ask(room.participants, "默认权限", see = "none", parallel = False)
    room.stage("显式只读")
    room.ask(room.by_role("editor"), "只读复核", see = "new", write = False)
`, []*nodev1.DiscussionRole{
			{Id: "editor", Label: "编辑者", CanEdit: true, MinCount: 1, MaxCount: 1, IsChair: true},
			{Id: "reader", Label: "审阅者", CanEdit: false, MinCount: 1, MaxCount: 1},
		}, 4)

		fb := newFakeBackend()
		fb.onSend = func(p *fakeParticipant, _ string, _ int64) {
			fb.complete(p, "完成", 20, 0.01)
		}
		cfg := &nodev1.DiscussionConfig{
			Preset: "legacy-edit",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Editor", Agent: "claude", Role: "editor"},
				{Id: "p2", Name: "Reader", Agent: "codex", Role: "reader"},
			},
			ChairParticipantId: "p1",
			MaxRounds:          4,
			ModeSnapshot:       mode,
		}
		conn, err := NewConn(Options{RoomSession: "sessions/legacy", Workspace: "workspaces/1", Config: cfg, Backend: fb})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fb.conn = conn

		_ = conn.Send(driver.Input{Text: "旧版 canEdit 默认测试"})
		_, end := collectUntilTurnEnd(t, conn)
		if end.Err != nil {
			t.Fatalf("unexpected error: %v", end.Err)
		}

		wantCalls := []setWriteCall{
			{participantID: "p1", write: true},
			{participantID: "p2", write: false},
			{participantID: "p1", write: false},
		}
		fb.mu.Lock()
		gotCalls := slices.Clone(fb.setWrites)
		fb.mu.Unlock()
		if !slices.Equal(gotCalls, wantCalls) {
			t.Fatalf("SetWrite calls = %+v, want %+v", gotCalls, wantCalls)
		}
	})
}

// Q2 #6: writable room strips PROMPT_OPTION_KIND_ALLOW_ALWAYS from proxied approvals.
func TestWritableRoomProxyStripsAllowAlways(t *testing.T) {
	mode := customScriptMode("w-proxy", `
def run(room):
    room.stage("修改")
    room.ask(room.chair, "运行测试", see = "none", write = True)
`, []*nodev1.DiscussionRole{{Id: "member", Label: "成员", MinCount: 2}}, 2)
	mode.Writable = true

	fb := newFakeBackend()
	pReady := make(chan *fakeParticipant, 1)
	fb.onSend = func(p *fakeParticipant, _ string, _ int64) {
		fb.needsInput(p, &nodev1.WatchPrompt{
			ItemId: "cmd-1",
			Kind:   nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
			Title:  "运行命令",
			Body:   "go test ./...",
			Options: []*nodev1.PromptOption{
				{Id: "once", Label: "允许一次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: "always", Label: "本会话总是允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS},
				{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
		})
		pReady <- p
	}
	cfg := &nodev1.DiscussionConfig{
		Preset: "w-proxy",
		Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
			{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
		},
		ChairParticipantId: "p1",
		MaxRounds:          2,
		ModeSnapshot:       mode,
	}
	conn, err := NewConn(Options{RoomSession: "sessions/w-proxy", Workspace: "workspaces/1", Config: cfg, Backend: fb})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fb.conn = conn

	_ = conn.Send(driver.Input{Text: "测试代理审批过滤"})

	var proxyItem *nodev1.Item
	deadline := time.After(3 * time.Second)
	for proxyItem == nil {
		select {
		case ev := <-conn.Events():
			if u, ok := ev.(driver.Upsert); ok && u.Item.Id == "proxy-p1-cmd-1" {
				proxyItem = u.Item
			}
		case <-deadline:
			t.Fatal("timed out waiting for proxy prompt")
		}
	}

	opts := proxyItem.GetPrompt().GetOptions()
	var gotIDs []string
	for _, o := range opts {
		if o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS {
			t.Fatalf("writable room proxy prompt must not include ALLOW_ALWAYS: %+v", opts)
		}
		gotIDs = append(gotIDs, o.Id)
	}
	if !slices.Equal(gotIDs, []string{"once", "deny"}) {
		t.Fatalf("proxy options = %v, want [once deny]", gotIDs)
	}

	if err := conn.Answer(proxyItem, "once", ""); err != nil {
		t.Fatalf("conn.Answer: %v", err)
	}
	p := <-pReady
	fb.complete(p, "完成", 10, 0.01)
	_, end := collectUntilTurnEnd(t, conn)
	if end.Err != nil {
		t.Fatalf("unexpected error: %v", end.Err)
	}
}
