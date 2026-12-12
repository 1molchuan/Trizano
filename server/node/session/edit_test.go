package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/claude"
	"github.com/1molchuan/trizano/server/node/review"
	"github.com/1molchuan/trizano/server/node/store"
)

type fakeReviewer struct {
	mu          sync.Mutex
	checkpoints []checkpointCall
	preview     review.RestorePreview
	restoreErr  error
	restored    [][]string
	dropped     [][]string
}

type checkpointCall struct {
	workspace, dir, sessionID, turn string
	end                             bool
}

func (r *fakeReviewer) OnTurnStart(context.Context, string, string) {}
func (r *fakeReviewer) NotifyFileChange(string, string)             {}
func (r *fakeReviewer) OnTurnEnd(string, string)                    {}

func (r *fakeReviewer) Checkpoint(_ context.Context, workspace, dir, sessionID, turn string, end bool) error {
	r.mu.Lock()
	r.checkpoints = append(r.checkpoints, checkpointCall{workspace, dir, sessionID, turn, end})
	r.mu.Unlock()
	return nil
}

func (r *fakeReviewer) PreviewRestore(context.Context, string, string, string, []string) (review.RestorePreview, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.preview.Availability == nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNSPECIFIED {
		return review.RestorePreview{Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE}, nil
	}
	return r.preview, nil
}

func (r *fakeReviewer) RestoreTurns(_ context.Context, _, _, _ string, turns []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.restoreErr != nil {
		return r.restoreErr
	}
	r.restored = append(r.restored, slices.Clone(turns))
	return nil
}

func (r *fakeReviewer) DropCheckpoints(_ string, turns []string) error {
	r.mu.Lock()
	r.dropped = append(r.dropped, slices.Clone(turns))
	r.mu.Unlock()
	return nil
}

type editFakeConn struct {
	mu           sync.Mutex
	events       chan driver.Event
	sent         []driver.Input
	steered      []driver.Input
	interrupted  int
	closed       bool
	autoEndOnInt bool
	rolledBack   []int
	rollbackErr  error
	closeOnce    sync.Once
}

func newEditFakeConn(autoEndOnInt bool) *editFakeConn {
	return &editFakeConn{
		events:       make(chan driver.Event, 64),
		autoEndOnInt: autoEndOnInt,
	}
}

func (c *editFakeConn) Events() <-chan driver.Event { return c.events }
func (c *editFakeConn) Err() error                  { return nil }
func (c *editFakeConn) Send(in driver.Input) error {
	c.mu.Lock()
	c.sent = append(c.sent, in)
	c.mu.Unlock()
	return nil
}
func (c *editFakeConn) Interrupt() error {
	c.mu.Lock()
	c.interrupted++
	auto := c.autoEndOnInt
	c.mu.Unlock()
	if auto {
		c.events <- driver.TurnEnded{}
	}
	return nil
}
func (c *editFakeConn) Answer(*nodev1.Item, string, string) error { return nil }
func (c *editFakeConn) Apply(driver.Settings) <-chan error {
	ch := make(chan error, 1)
	ch <- nil
	return ch
}
func (c *editFakeConn) Resumable() bool { return true }
func (c *editFakeConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.closeOnce.Do(func() { close(c.events) })
	return nil
}

type editRollbackConn struct{ *editFakeConn }

func (c *editRollbackConn) Steer(in driver.Input) error {
	c.mu.Lock()
	c.steered = append(c.steered, in)
	c.mu.Unlock()
	return nil
}

func (c *editRollbackConn) Rollback(_ context.Context, n int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rollbackErr != nil {
		return c.rollbackErr
	}
	c.rolledBack = append(c.rolledBack, n)
	return nil
}

type editFakeDriver struct {
	id           string
	rollbackable bool
	autoEndOnInt bool
	handle       string

	mu          sync.Mutex
	rollbackErr error
	specs       []driver.Spec
	conns       []*editFakeConn
}

func (d *editFakeDriver) Agent(context.Context) *nodev1.Agent {
	return &nodev1.Agent{Id: d.id, Title: d.id, Version: "1.0"}
}
func (d *editFakeDriver) Probe(context.Context) (*nodev1.Agent, error) {
	return d.Agent(context.Background()), nil
}
func (d *editFakeDriver) Interactive() []string { return []string{d.id} }
func (d *editFakeDriver) Start(_ context.Context, spec driver.Spec) (driver.Conn, error) {
	fc := newEditFakeConn(d.autoEndOnInt)
	d.mu.Lock()
	fc.rollbackErr = d.rollbackErr
	d.specs = append(d.specs, spec)
	d.conns = append(d.conns, fc)
	h := d.handle
	d.mu.Unlock()
	if h != "" && spec.Resume == "" {
		fc.events <- driver.Handle{Value: h}
	}
	if d.rollbackable {
		return &editRollbackConn{fc}, nil
	}
	return fc, nil
}

func (d *editFakeDriver) latestConn() *editFakeConn {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conns[len(d.conns)-1]
}

func openEditMgr(t *testing.T, st *store.Store, wsDir string, drivers map[string]driver.Driver, order []string) *Manager {
	t.Helper()
	mgr, err := NewManager(t.Context(), st, func(*nodev1.Event) {}, wave2WS(wsDir), fakeAttachments{}, drivers, order)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)
	return mgr
}

func userItemsOf(t *testing.T, s *Session) []*nodev1.Item {
	t.Helper()
	view, err := s.View(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []*nodev1.Item
	for _, it := range view.Items {
		if it.GetUser() != nil {
			out = append(out, it)
		}
	}
	return out
}

func buildFakeClaudeForSession(t *testing.T) (bin, logPath string) {
	t.Helper()
	dir := t.TempDir()
	bin = filepath.Join(dir, "claude")
	cmd := exec.Command("go", "build", "-o", bin, "../../hub/testdata/fakeclaude")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build fakeclaude: %v", err)
	}
	logPath = filepath.Join(dir, "fakeclaude.jsonl")
	t.Setenv("FAKECLAUDE_LOG", logPath)
	return bin, logPath
}

func fakeClaudeArgvs(t *testing.T, logPath string) [][]string {
	t.Helper()
	f, err := os.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		raw, ok := rec["argv"].([]any)
		if !ok {
			continue
		}
		argv := make([]string, len(raw))
		for i, v := range raw {
			argv[i], _ = v.(string)
		}
		out = append(out, argv)
	}
	return out
}

// Acceptance ①: editing while running (with both queued messages and pendingSteer)
// never deadlocks or lets queued/steered messages hijack, supports both resend and
// withdraw, and completes cleanly after a secondary stop forces process exit.
func TestEditWhileRunningAndSecondaryStop(t *testing.T) {
	t.Run("running edit clears queue and steer without deadlock or hijack", func(t *testing.T) {
		drv := &editFakeDriver{id: "acp", autoEndOnInt: false}
		st := openStore(t)
		wsDir := t.TempDir()
		mgr := openEditMgr(t, st, wsDir, map[string]driver.Driver{"acp": drv}, []string{"acp"})
		rev := &fakeReviewer{}
		mgr.SetReviewer(rev)

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "acp", Text: "first"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		firstUser := userItemsOf(t, sess)[0]

		// Queue a message and set a pendingSteer (fallback steer on non-Steerer).
		if _, err := sess.SendWithMode(t.Context(), "queued msg", nil, nodev1.SendMode_SEND_MODE_QUEUE); err != nil {
			t.Fatal(err)
		}
		if _, err := sess.SendWithMode(t.Context(), "steered msg", nil, nodev1.SendMode_SEND_MODE_STEER); err != nil {
			t.Fatal(err)
		}

		// PreviewEdit while running reports running=true and queued_messages=1.
		prev, err := sess.PreviewEdit(t.Context(), firstUser.Id)
		if err != nil {
			t.Fatal(err)
		}
		if !prev.Running || prev.QueuedMessages != 1 || prev.DroppedTurns != 1 || prev.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET {
			t.Fatalf("preview = %+v", prev)
		}

		conn1 := drv.latestConn()
		editDone := make(chan *nodev1.EditMessageResponse, 1)
		editErr := make(chan error, 1)
		go func() {
			res, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
				Session: created.Name,
				Item:    firstUser.Id,
				Text:    "first edited",
			})
			editErr <- err
			editDone <- res
		}()

		// Give EditMessage phase 1 time to attach pendingEdit, then emit TurnEnded.
		waitUntil(t, func() bool {
			var attached bool
			_ = sess.look(t.Context(), func() error {
				attached = sess.pendingEdit != nil
				return nil
			})
			return attached
		})
		conn1.events <- driver.TurnEnded{}

		if err := <-editErr; err != nil {
			t.Fatalf("EditMessage: %v", err)
		}
		res := <-editDone
		if !res.Session.LastPromptTime.AsTime().After(created.LastPromptTime.AsTime()) {
			t.Fatal("resending an edited prompt did not advance last_prompt_time")
		}
		if res.DroppedTurns != 1 || res.TurnSeq <= created.TurnSeq {
			t.Fatalf("EditMessage resp = %+v", res)
		}
		if len(res.Session.QueuedMessages) != 0 {
			t.Fatalf("queued messages not cleared: %v", res.Session.QueuedMessages)
		}
		// New conn received only the edited prompt — neither queued nor steered hijacked.
		conn2 := drv.latestConn()
		if conn2 == conn1 {
			t.Fatal("expected new conn after truncation closeConn")
		}
		conn2.mu.Lock()
		sent := slices.Clone(conn2.sent)
		conn2.mu.Unlock()
		if len(sent) != 1 || sent[0].Text != "first edited" || sent[0].ID == "" {
			t.Fatalf("conn2.sent = %+v", sent)
		}

		// Now pure withdraw while turn 2 is running.
		editedUser := userItemsOf(t, sess)[0]
		withdrawErr := make(chan error, 1)
		withdrawRes := make(chan *nodev1.EditMessageResponse, 1)
		go func() {
			r, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
				Session: created.Name,
				Item:    editedUser.Id,
			})
			withdrawErr <- err
			withdrawRes <- r
		}()
		waitUntil(t, func() bool {
			conn2.mu.Lock()
			defer conn2.mu.Unlock()
			return conn2.interrupted == 1
		})
		conn2.events <- driver.TurnEnded{}
		if err := <-withdrawErr; err != nil {
			t.Fatalf("withdraw EditMessage: %v", err)
		}
		wr := <-withdrawRes
		if wr.TurnSeq != 0 || wr.Session.State != nodev1.SessionState_SESSION_STATE_IDLE {
			t.Fatalf("withdraw resp = %+v", wr)
		}
		if len(userItemsOf(t, sess)) != 0 {
			t.Fatalf("expected empty timeline after withdraw")
		}
	})

	t.Run("secondary stop forces closeConn and lets waiting edit finish", func(t *testing.T) {
		drv := &editFakeDriver{id: "acp", autoEndOnInt: false}
		st := openStore(t)
		mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{"acp": drv}, []string{"acp"})

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "acp", Text: "stuck turn"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		firstUser := userItemsOf(t, sess)[0]
		conn1 := drv.latestConn()

		editErr := make(chan error, 1)
		editRes := make(chan *nodev1.EditMessageResponse, 1)
		go func() {
			r, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
				Session: created.Name,
				Item:    firstUser.Id,
				Text:    "after force stop",
			})
			editErr <- err
			editRes <- r
		}()

		// Wait until first Interrupt reached the stuck conn (which never emits TurnEnded).
		waitUntil(t, func() bool {
			conn1.mu.Lock()
			defer conn1.mu.Unlock()
			return conn1.interrupted == 1
		})

		// Second Interrupt forcefully closes the process and returns immediately.
		if withdrawn, err := sess.Interrupt(t.Context(), false); err != nil || withdrawn != nil {
			t.Fatalf("secondary Interrupt = (%v, %v)", withdrawn, err)
		}
		conn1.mu.Lock()
		wasClosed := conn1.closed
		conn1.mu.Unlock()
		if !wasClosed {
			t.Fatal("secondary stop did not force closeConn")
		}
		if err := <-editErr; err != nil {
			t.Fatalf("waiting EditMessage failed: %v", err)
		}
		res := <-editRes
		if res.TurnSeq == 0 {
			t.Fatalf("expected new turn started after secondary stop, got %+v", res)
		}
		conn2 := drv.latestConn()
		conn2.mu.Lock()
		sent := slices.Clone(conn2.sent)
		conn2.mu.Unlock()
		if len(sent) != 1 || sent[0].Text != "after force stop" {
			t.Fatalf("conn2.sent = %+v", sent)
		}
	})
}

// Acceptance ②: RESET / NATIVE / REBUILD selection & preview, Claude deterministic
// UUID + --resume-session-at launch, Codex cold-start revert and direct error on failure.
func TestEditTruncationSelectionAndPreview(t *testing.T) {
	t.Run("ACP RESET vs REBUILD (packing interrupted turn) and file restore errors", func(t *testing.T) {
		drv := &editFakeDriver{id: "acp", autoEndOnInt: true}
		st := openStore(t)
		mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{"acp": drv}, []string{"acp"})
		rev := &fakeReviewer{
			preview: review.RestorePreview{
				Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE,
				Files:        []*nodev1.ReviewFile{{Path: "a.go", Added: 3}},
			},
		}
		mgr.SetReviewer(rev)

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "acp", Text: "interrupted first"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		conn1 := drv.latestConn()
		conn1.events <- driver.Upsert{Item: &nodev1.Item{Id: "a1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "partial reply"}}}}
		// Interrupt turn 1 so its outcome is INTERRUPTED (verifies BuildHandoff packs it).
		if _, err := sess.Interrupt(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		if err := sess.Send(t.Context(), "second question", nil); err != nil {
			t.Fatal(err)
		}
		conn1.events <- driver.Upsert{Item: &nodev1.Item{Id: "a2", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "answer 2"}}}}
		conn1.events <- driver.TurnEnded{}
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		users := userItemsOf(t, sess)
		p0, err := sess.PreviewEdit(t.Context(), users[0].Id)
		if err != nil || p0.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET || p0.DroppedTurns != 2 || len(p0.Files) != 1 {
			t.Fatalf("preview turn 1 = %+v, err=%v", p0, err)
		}
		p1, err := sess.PreviewEdit(t.Context(), users[1].Id)
		if err != nil || p1.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD || p1.DroppedTurns != 1 {
			t.Fatalf("preview turn 2 = %+v, err=%v", p1, err)
		}

		// Unavailable checkpoint rejects restore_files=true with FAILED_PRECONDITION.
		rev.mu.Lock()
		rev.preview = review.RestorePreview{
			Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE,
			Reason:       "快照已过期",
		}
		rev.mu.Unlock()
		if _, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
			Session:      created.Name,
			Item:         users[1].Id,
			Text:         "retry",
			RestoreFiles: true,
		}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Fatalf("unavailable restore_files err = %v, want FailedPrecondition", err)
		}

		// Restore available -> REBUILD succeeds, restores files, drops checkpoints, injects handoff of interrupted turn 1.
		rev.mu.Lock()
		rev.preview = review.RestorePreview{Availability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE}
		rev.mu.Unlock()
		if _, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
			Session:      created.Name,
			Item:         users[1].Id,
			Text:         "second edited",
			RestoreFiles: true,
		}); err != nil {
			t.Fatalf("EditMessage REBUILD: %v", err)
		}
		conn2 := drv.latestConn()
		conn2.mu.Lock()
		sent := slices.Clone(conn2.sent)
		conn2.mu.Unlock()
		if len(sent) != 1 || !strings.Contains(sent[0].Text, "<handoff_context>") || !strings.Contains(sent[0].Text, "interrupted first") || !strings.Contains(sent[0].Text, "second edited") {
			t.Fatalf("REBUILD prompt = %+v", sent)
		}
		rev.mu.Lock()
		restoredCount, droppedCount := len(rev.restored), len(rev.dropped)
		rev.mu.Unlock()
		if restoredCount != 1 || droppedCount != 1 {
			t.Fatalf("restored=%d dropped=%d, want 1, 1", restoredCount, droppedCount)
		}
	})

	t.Run("Claude NATIVE vs REBUILD preview and --resume-session-at launch", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		bin, logPath := buildFakeClaudeForSession(t)
		st := openStore(t)
		wsDir := t.TempDir()
		mgr := openEditMgr(t, st, wsDir, map[string]driver.Driver{"claude": claude.New(bin)}, []string{"claude"})
		eventually(t, "claude catalog", func() bool {
			a, err := mgr.agent("claude")
			return err == nil && len(a.Models) > 0
		})

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "claude", Text: "turn one"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		if err := sess.Send(t.Context(), "turn two", nil); err != nil {
			t.Fatal(err)
		}
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		users := userItemsOf(t, sess)
		p0, err := sess.PreviewEdit(t.Context(), users[0].Id)
		if err != nil || p0.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET {
			t.Fatalf("claude turn 1 preview = %+v, err=%v", p0, err)
		}
		p1, err := sess.PreviewEdit(t.Context(), users[1].Id)
		if err != nil || p1.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE {
			t.Fatalf("claude turn 2 preview = %+v, err=%v", p1, err)
		}

		// Edit turn 2 -> launches fakeclaude with --resume-session-at.
		if _, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
			Session: created.Name,
			Item:    users[1].Id,
			Text:    "turn two edited",
		}); err != nil {
			t.Fatalf("claude EditMessage: %v", err)
		}
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		argvs := fakeClaudeArgvs(t, logPath)
		last := argvs[len(argvs)-1]
		if !slices.Contains(last, "--resume-session-at") {
			t.Fatalf("expected --resume-session-at in %v", last)
		}

		// Missing anchor (simulating pre-upgrade message) previews as REBUILD.
		if err := os.RemoveAll(filepath.Join(home, ".claude", "projects")); err != nil {
			t.Fatal(err)
		}
		users = userItemsOf(t, sess)
		pMiss, err := sess.PreviewEdit(t.Context(), users[1].Id)
		if err != nil || pMiss.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD {
			t.Fatalf("claude missing anchor preview = %+v, err=%v", pMiss, err)
		}
	})

	t.Run("Codex cold-start revert when conn is absent and error without fallback", func(t *testing.T) {
		st := openStore(t)
		wsDir := t.TempDir()
		drv1 := &editFakeDriver{id: "codex", rollbackable: true, handle: "codex-th-1"}
		mgr1 := openEditMgr(t, st, wsDir, map[string]driver.Driver{"codex": drv1}, []string{"codex"})

		created, err := mgr1.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "codex", Text: "q1"})
		if err != nil {
			t.Fatal(err)
		}
		sess1, _ := mgr1.Get(created.Name)
		c1 := drv1.latestConn()
		c1.events <- driver.Upsert{Item: &nodev1.Item{Id: "a1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "r1"}}}}
		c1.events <- driver.TurnEnded{}
		waitState(t, sess1, nodev1.SessionState_SESSION_STATE_IDLE)

		if err := sess1.Send(t.Context(), "q2", nil); err != nil {
			t.Fatal(err)
		}
		c1.events <- driver.Upsert{Item: &nodev1.Item{Id: "a2", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "r2"}}}}
		c1.events <- driver.TurnEnded{}
		waitState(t, sess1, nodev1.SessionState_SESSION_STATE_IDLE)

		// Simulate idle eviction / node restart: s.conn == nil, s.handle == "codex-th-1".
		mgr1.Close()

		drv2 := &editFakeDriver{id: "codex", rollbackable: true}
		mgr2 := openEditMgr(t, st, wsDir, map[string]driver.Driver{"codex": drv2}, []string{"codex"})
		sess2, err := mgr2.Get(created.Name)
		if err != nil {
			t.Fatal(err)
		}
		users := userItemsOf(t, sess2)
		prev, err := sess2.PreviewEdit(t.Context(), users[1].Id)
		if err != nil || prev.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE {
			t.Fatalf("cold codex preview = %+v, err=%v", prev, err)
		}

		// Failure during cold-start revert returns error directly without falling back to REBUILD.
		drv2.mu.Lock()
		drv2.rollbackErr = errors.New("revert rejected")
		drv2.mu.Unlock()
		if _, err := sess2.EditMessage(t.Context(), &nodev1.EditMessageRequest{
			Session: created.Name,
			Item:    users[1].Id,
			Text:    "q2 edited",
		}); err == nil || !strings.Contains(err.Error(), "revert rejected") {
			t.Fatalf("expected revert error without fallback, got %v", err)
		}
		if len(userItemsOf(t, sess2)) != 2 {
			t.Fatalf("failed revert mutated timeline")
		}

		// Clear failure: cold-start launches with Resume handle, calls Rollback(1), closes conn, then starts new turn.
		drv2.mu.Lock()
		drv2.rollbackErr = nil
		drv2.mu.Unlock()
		if _, err := sess2.EditMessage(t.Context(), &nodev1.EditMessageRequest{
			Session: created.Name,
			Item:    users[1].Id,
			Text:    "q2 edited",
		}); err != nil {
			t.Fatalf("cold codex EditMessage: %v", err)
		}
		drv2.mu.Lock()
		specs := slices.Clone(drv2.specs)
		conns := slices.Clone(drv2.conns)
		drv2.mu.Unlock()
		// conns[0] failed revert, conns[1] succeeded revert and closed, conns[2] started edited turn.
		if len(conns) != 3 || specs[1].Resume != "codex-th-1" || !slices.Equal(conns[1].rolledBack, []int{1}) || !conns[1].closed {
			t.Fatalf("cold codex specs=%+v conns=%d rb=%v closed=%v", specs, len(conns), conns[1].rolledBack, conns[1].closed)
		}
		if specs[2].Resume != "codex-th-1" || len(conns[2].sent) != 1 || conns[2].sent[0].Text != "q2 edited" {
			t.Fatalf("post-revert start spec=%+v sent=%+v", specs[2], conns[2].sent)
		}
	})
}

// Acceptance ③: Claude pure withdraw -> simulated node restart (reload store) ->
// next message still launches with --resume-session-at, then clears it.
func TestClaudeWithdrawSurvivesRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bin, logPath := buildFakeClaudeForSession(t)
	st := openStore(t)
	wsDir := t.TempDir()

	mgr1 := openEditMgr(t, st, wsDir, map[string]driver.Driver{"claude": claude.New(bin)}, []string{"claude"})
	eventually(t, "claude catalog", func() bool {
		a, err := mgr1.agent("claude")
		return err == nil && len(a.Models) > 0
	})

	created, err := mgr1.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "claude", Text: "first"})
	if err != nil {
		t.Fatal(err)
	}
	s1, _ := mgr1.Get(created.Name)
	waitState(t, s1, nodev1.SessionState_SESSION_STATE_IDLE)
	if err := s1.Send(t.Context(), "second to withdraw", nil); err != nil {
		t.Fatal(err)
	}
	waitState(t, s1, nodev1.SessionState_SESSION_STATE_IDLE)

	users := userItemsOf(t, s1)
	if res, err := s1.EditMessage(t.Context(), &nodev1.EditMessageRequest{
		Session: created.Name,
		Item:    users[1].Id,
	}); err != nil || res.TurnSeq != 0 {
		t.Fatalf("pure withdraw = (%+v, %v)", res, err)
	}

	// Simulate node restart by closing manager and reloading from the same store.
	mgr1.Close()

	mgr2 := openEditMgr(t, st, wsDir, map[string]driver.Driver{"claude": claude.New(bin)}, []string{"claude"})
	eventually(t, "claude catalog 2", func() bool {
		a, err := mgr2.agent("claude")
		return err == nil && len(a.Models) > 0
	})
	s2, err := mgr2.Get(created.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Send(t.Context(), "after restart", nil); err != nil {
		t.Fatal(err)
	}
	waitState(t, s2, nodev1.SessionState_SESSION_STATE_IDLE)

	argvs := fakeClaudeArgvs(t, logPath)
	afterRestart := argvs[len(argvs)-1]
	if !slices.Contains(afterRestart, "--resume") || !slices.Contains(afterRestart, "--resume-session-at") {
		t.Fatalf("after restart argv = %v, want --resume and --resume-session-at", afterRestart)
	}

	// Confirm resume_at was cleared in store once Send succeeded.
	stored, err := st.Sessions()
	if err != nil || len(stored) != 1 || stored[0].ResumeAt != "" {
		t.Fatalf("stored ResumeAt = %q, err=%v", stored[0].ResumeAt, err)
	}
}

type fakeKnowledge struct {
	mu    sync.Mutex
	notes map[string]PinnedItem
}

func (k *fakeKnowledge) ValidatePins(string, []string) error { return nil }
func (k *fakeKnowledge) ResolvePins(_ string, names []string) ([]PinnedItem, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []PinnedItem
	for _, n := range names {
		if it, ok := k.notes[n]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// Acceptance ④: §6 side effects — pinned re-injection, handoff pending_context
// recovery at turn 0, dropped delegation watch canceled, usage records kept,
// turn 0 title reset, discussion room rejected.
func TestEditSideEffects(t *testing.T) {
	drv := &editFakeDriver{id: "codex", rollbackable: true, handle: "h-side"}
	st := openStore(t)
	wsDir := t.TempDir()
	mgr := openEditMgr(t, st, wsDir, map[string]driver.Driver{"codex": drv}, []string{"codex"})
	know := &fakeKnowledge{notes: map[string]PinnedItem{
		"notes/a": {Name: "notes/a", Kind: "note", Title: "Note A", Body: "secret pinned fact"},
	}}
	mgr.SetKnowledge(know)

	// 1. Pinned note re-injection + watch cancellation + usage preservation.
	created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "codex", Text: "turn one"})
	if err != nil {
		t.Fatal(err)
	}
	sess, _ := mgr.Get(created.Name)
	c := drv.latestConn()
	c.events <- driver.Upsert{Item: &nodev1.Item{Id: "a1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "reply 1"}}}}
	c.events <- driver.Context{UsedTokens: 4000, WindowTokens: 100000}
	c.events <- driver.TurnEnded{Usage: driver.Usage{InputTokens: 120, OutputTokens: 30, CostUSD: 0.05}}
	waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

	// Pin Note A for turn 2, delegate child session with watch.
	if _, err := sess.Update(t.Context(), &nodev1.UpdateSessionRequest{
		Name:          created.Name,
		KnowledgePins: &nodev1.KnowledgePins{Names: []string{"notes/a"}},
	}); err != nil {
		t.Fatal(err)
	}
	childCreated, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "codex", Text: "child task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Send(t.Context(), "turn two", nil); err != nil {
		t.Fatal(err)
	}
	if err := sess.RecordDelegation(t.Context(), "", childCreated.Name, "child", "codex", "", "child task"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Watch(t.Context(), &nodev1.WatchSessionRequest{
		Session:       childCreated.Name,
		NotifySession: created.Name,
		ArmedTurn:     1,
	}); err != nil {
		t.Fatal(err)
	}
	c.events <- driver.Upsert{Item: &nodev1.Item{Id: "a2", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "reply 2"}}}}
	c.events <- driver.TurnEnded{Usage: driver.Usage{InputTokens: 200, OutputTokens: 50, CostUSD: 0.08}}
	waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

	if len(mgr.ListWatches(created.Name)) != 1 {
		t.Fatalf("expected 1 watch before edit")
	}

	// Edit turn 2 -> drops turn 2, cancels watch, keeps usage, re-injects Note A!
	users := userItemsOf(t, sess)
	if _, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
		Session: created.Name,
		Item:    users[1].Id,
		Text:    "turn two resent",
	}); err != nil {
		t.Fatalf("EditMessage turn 2: %v", err)
	}
	if ws := mgr.ListWatches(created.Name); len(ws) != 0 {
		t.Fatalf("watch not canceled after dropping delegating turn: %v", ws)
	}
	// Child session itself must remain untouched.
	if _, err := mgr.Get(childCreated.Name); err != nil {
		t.Fatalf("child session unexpectedly removed: %v", err)
	}
	// Note A re-injected into the resent turn 2 prompt.
	cNext := drv.latestConn()
	cNext.mu.Lock()
	sentText := cNext.sent[0].Text
	cNext.mu.Unlock()
	if !strings.Contains(sentText, "<trizano-pinned>") || !strings.Contains(sentText, "secret pinned fact") {
		t.Fatalf("Note A not re-injected after truncation: %q", sentText)
	}
	// Usage records preserved in store; context window cleared while cumulative totals kept.
	records, err := st.QueryUsage(0, time.Now().Add(time.Minute).UnixMilli(), "")
	if err != nil || len(records) < 2 {
		t.Fatalf("usage_records = %d, err=%v, want >= 2 preserved", len(records), err)
	}
	snap := sess.snapshot()
	if snap.Context.UsedTokens != 0 || snap.Context.TotalInputTokens != 320 {
		t.Fatalf("context = %+v, want UsedTokens=0 TotalInputTokens=320", snap.Context)
	}
	// Finish resent turn so we can test turn-0 title reset.
	cNext.events <- driver.TurnEnded{}
	waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

	// 2. Turn 0 title reset (unlocked auto-title resets to "新会话" on withdraw and re-titles on resend).
	users = userItemsOf(t, sess)
	if _, err := sess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
		Session: created.Name,
		Item:    users[0].Id,
	}); err != nil {
		t.Fatalf("withdraw turn 0: %v", err)
	}
	if got := sess.snapshot().Title; got != "新会话" {
		t.Fatalf("title after turn-0 withdraw = %q, want 新会话", got)
	}
	// Verify no "已回滚至" notice was added.
	view, _ := sess.View(t.Context(), 0)
	if len(view.Items) != 0 {
		t.Fatalf("expected clean empty timeline after turn-0 withdraw, got %d items", len(view.Items))
	}

	// 3. Handoff session reset to turn 0 restores pending_context from Handoff.Preview.
	const handoffBlock = "<handoff_context>\nprevious work\n</handoff_context>"
	hCreated, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace:      "workspaces/w",
		Agent:          "codex",
		Text:           "start handoff",
		PendingContext: handoffBlock,
		Handoff:        &nodev1.SessionHandoff{Preview: handoffBlock},
	})
	if err != nil {
		t.Fatal(err)
	}
	hSess, _ := mgr.Get(hCreated.Name)
	hc := drv.latestConn()
	hc.events <- driver.TurnEnded{}
	waitState(t, hSess, nodev1.SessionState_SESSION_STATE_IDLE)

	hUsers := userItemsOf(t, hSess)
	if _, err := hSess.EditMessage(t.Context(), &nodev1.EditMessageRequest{
		Session: hCreated.Name,
		Item:    hUsers[0].Id,
		Text:    "restart handoff",
	}); err != nil {
		t.Fatalf("handoff turn-0 edit: %v", err)
	}
	hc2 := drv.latestConn()
	hc2.mu.Lock()
	hSent := hc2.sent[0].Text
	hc2.mu.Unlock()
	if !strings.Contains(hSent, handoffBlock) || !strings.Contains(hSent, "restart handoff") {
		t.Fatalf("handoff pending_context not restored: %q", hSent)
	}

	// 4. Discussion room rejects PreviewEdit and EditMessage with FAILED_PRECONDITION.
	discSess := newSession(mgr, &nodev1.Session{
		Name:      "sessions/disc1",
		Workspace: "workspaces/w",
		Agent:     DiscussionAgentID,
		State:     nodev1.SessionState_SESSION_STATE_IDLE,
	}, "", "", nil)
	go discSess.run()
	t.Cleanup(discSess.stop)
	if _, err := discSess.PreviewEdit(t.Context(), "user-1"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("discussion PreviewEdit = %v, want FailedPrecondition", err)
	}
	if _, err := discSess.EditMessage(t.Context(), &nodev1.EditMessageRequest{Session: discSess.data.Name, Item: "user-1"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("discussion EditMessage = %v, want FailedPrecondition", err)
	}
}

// Acceptance ⑤: withdraw-on-stop (InterruptRequest.withdraw_if_only_thinking).
func TestInterruptWithdrawIfOnlyThinking(t *testing.T) {
	t.Run("0 reasoning on RESET withdraws and keeps queued messages", func(t *testing.T) {
		drv := &editFakeDriver{id: "acp", autoEndOnInt: true}
		st := openStore(t)
		mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{"acp": drv}, []string{"acp"})

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "acp", Text: "just sent"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		if _, err := sess.SendWithMode(t.Context(), "keep me queued", nil, nodev1.SendMode_SEND_MODE_QUEUE); err != nil {
			t.Fatal(err)
		}
		withdrawn, err := sess.Interrupt(t.Context(), true)
		if err != nil {
			t.Fatalf("Interrupt(true): %v", err)
		}
		if withdrawn == nil || withdrawn.Text != "just sent" {
			t.Fatalf("withdrawn = %+v, want 'just sent'", withdrawn)
		}
		if view, _ := sess.View(t.Context(), 0); len(view.Items) != 0 {
			t.Fatalf("expected 0 items after withdraw, got %d", len(view.Items))
		}
		if q := sess.snapshot().QueuedMessages; len(q) != 1 || q[0].Text != "keep me queued" {
			t.Fatalf("queued messages altered: %v", q)
		}
		if title := sess.snapshot().Title; title != "新会话" {
			t.Fatalf("title = %q, want 新会话", title)
		}
	})

	t.Run("reasoning + blank text + notice on NATIVE turn 2 withdraws and keeps queue", func(t *testing.T) {
		drv := &editFakeDriver{id: "codex", rollbackable: true, autoEndOnInt: true, handle: "codex-w"}
		st := openStore(t)
		mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{"codex": drv}, []string{"codex"})

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "codex", Text: "turn 1"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		c := drv.latestConn()
		c.events <- driver.Upsert{Item: &nodev1.Item{Id: "a1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "done 1"}}}}
		c.events <- driver.TurnEnded{}
		waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)

		if err := sess.Send(t.Context(), "turn 2 thinking", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := sess.SendWithMode(t.Context(), "queued behind", nil, nodev1.SendMode_SEND_MODE_QUEUE); err != nil {
			t.Fatal(err)
		}
		c.events <- driver.Upsert{Item: &nodev1.Item{Id: "r2", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "hmm..."}}}}
		c.events <- driver.Upsert{Item: &nodev1.Item{Id: "t2", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "  \n"}}}}
		c.events <- driver.Upsert{Item: &nodev1.Item{Id: "n2", Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: nodev1.NoticeLevel_NOTICE_LEVEL_INFO, Text: "retrying"}}}}
		eventually(t, "items applied", func() bool {
			v, _ := sess.View(t.Context(), 0)
			return len(v.Items) >= 7
		})

		withdrawn, err := sess.Interrupt(t.Context(), true)
		if err != nil || withdrawn == nil || withdrawn.Text != "turn 2 thinking" {
			t.Fatalf("Interrupt(true) = (%+v, %v)", withdrawn, err)
		}
		if len(userItemsOf(t, sess)) != 1 {
			t.Fatalf("expected turn 2 withdrawn leaving turn 1")
		}
		if q := sess.snapshot().QueuedMessages; len(q) != 1 || q[0].Text != "queued behind" {
			t.Fatalf("queued messages = %v", q)
		}
	})

	t.Run("tool call, non-empty text, steer, ACP turn 2+, and flag=false do not withdraw", func(t *testing.T) {
		cases := []struct {
			name      string
			driverID  string
			rollback  bool
			secondTrn bool
			flag      bool
			setup     func(s *Session, c *editFakeConn)
		}{
			{
				name:     "tool call",
				driverID: "codex", rollback: true, flag: true,
				setup: func(_ *Session, c *editFakeConn) {
					c.events <- driver.Upsert{Item: &nodev1.Item{Id: "tool1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Bash", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING}}}}
				},
			},
			{
				name:     "non-empty assistant text",
				driverID: "codex", rollback: true, flag: true,
				setup: func(_ *Session, c *editFakeConn) {
					c.events <- driver.Upsert{Item: &nodev1.Item{Id: "txt1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "real output"}}}}
				},
			},
			{
				name:     "mid-turn steer",
				driverID: "codex", rollback: true, flag: true,
				setup: func(s *Session, _ *editFakeConn) {
					if _, err := s.SendWithMode(t.Context(), "steered follow-up", nil, nodev1.SendMode_SEND_MODE_STEER); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name:     "ACP turn 2 REBUILD",
				driverID: "acp", rollback: false, secondTrn: true, flag: true,
				setup: func(_ *Session, c *editFakeConn) {
					c.events <- driver.Upsert{Item: &nodev1.Item{Id: "r2", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "thinking"}}}}
				},
			},
			{
				name:     "flag false",
				driverID: "codex", rollback: true, flag: false,
				setup: func(_ *Session, c *editFakeConn) {
					c.events <- driver.Upsert{Item: &nodev1.Item{Id: "r1", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "thinking"}}}}
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				drv := &editFakeDriver{id: tc.driverID, rollbackable: tc.rollback, autoEndOnInt: true, handle: "h-" + tc.driverID}
				st := openStore(t)
				mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{tc.driverID: drv}, []string{tc.driverID})

				created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: tc.driverID, Text: "turn 1"})
				if err != nil {
					t.Fatal(err)
				}
				sess, _ := mgr.Get(created.Name)
				c := drv.latestConn()
				if tc.secondTrn {
					c.events <- driver.Upsert{Item: &nodev1.Item{Id: "a1", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "reply 1"}}}}
					c.events <- driver.TurnEnded{}
					waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)
					if err := sess.Send(t.Context(), "turn 2", nil); err != nil {
						t.Fatal(err)
					}
				}
				beforeCount := len(userItemsOf(t, sess))
				tc.setup(sess, c)
				if tc.name != "mid-turn steer" {
					// Ensure the driver event above was applied before Interrupt.
					eventually(t, "event applied", func() bool {
						v, _ := sess.View(t.Context(), 0)
						return len(v.Items) > beforeCount
					})
				}

				withdrawn, err := sess.Interrupt(t.Context(), tc.flag)
				if err != nil {
					t.Fatalf("Interrupt(%v): %v", tc.flag, err)
				}
				if withdrawn != nil {
					t.Fatalf("unexpected withdrawal: %+v", withdrawn)
				}
				waitState(t, sess, nodev1.SessionState_SESSION_STATE_IDLE)
				if got := len(userItemsOf(t, sess)); got < beforeCount {
					t.Fatalf("turn was unexpectedly dropped: users=%d want>=%d", got, beforeCount)
				}
			})
		}
	})

	t.Run("secondary stop while withdraw-on-stop is waiting completes withdrawal", func(t *testing.T) {
		drv := &editFakeDriver{id: "acp", autoEndOnInt: false}
		st := openStore(t)
		mgr := openEditMgr(t, st, t.TempDir(), map[string]driver.Driver{"acp": drv}, []string{"acp"})

		created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "acp", Text: "hung thinking"})
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := mgr.Get(created.Name)
		c := drv.latestConn()

		firstRes := make(chan *nodev1.UserMessage, 1)
		firstErr := make(chan error, 1)
		go func() {
			u, err := sess.Interrupt(t.Context(), true)
			firstErr <- err
			firstRes <- u
		}()
		waitUntil(t, func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.interrupted == 1
		})

		// Second stop returns immediately with nil, while first stop receives withdrawn_message.
		if second, err := sess.Interrupt(t.Context(), true); err != nil || second != nil {
			t.Fatalf("secondary Interrupt = (%v, %v)", second, err)
		}
		if err := <-firstErr; err != nil {
			t.Fatalf("first Interrupt error: %v", err)
		}
		if u := <-firstRes; u == nil || u.Text != "hung thinking" {
			t.Fatalf("first Interrupt withdrawn = %+v", u)
		}
	})
}
