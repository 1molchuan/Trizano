package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

var pidTagRe = regexp.MustCompile(`\[pid:(\d+)\]`)

func fakeSharingDriver(t *testing.T) (*Driver, string) {
	t.Helper()
	bin := buildFakeACPBin(t)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "log.jsonl")
	a := agentByID("antigravity")
	a.Command = bin
	a.Env = append(append([]string(nil), a.Env...), "FAKEACP_LOG="+logPath)
	return New(a, filepath.Join(dir, "probe"), "").(*antigravityDriver).Driver, logPath
}

func extractPID(t *testing.T, text string) int {
	t.Helper()
	m := pidTagRe.FindStringSubmatch(text)
	if len(m) != 2 {
		t.Fatalf("missing [pid:N] in %q", text)
	}
	pid, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatalf("parse pid %q: %v", m[1], err)
	}
	return pid
}

func runTurnWithApproval(t *testing.T, c driver.Conn, text, approveOpt string) (reply string, prompts []*nodev1.Item) {
	t.Helper()
	if err := c.Send(driver.Input{Text: text}); err != nil {
		t.Fatalf("Send(%q): %v", text, err)
	}
	timeout := time.After(15 * time.Second)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("events closed before TurnEnded (err=%v)", c.Err())
			}
			switch ev := ev.(type) {
			case driver.Upsert:
				if p := ev.Item.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
					prompts = append(prompts, ev.Item)
					if err := c.Answer(ev.Item, approveOpt, ""); err != nil {
						t.Fatalf("Answer: %v", err)
					}
				}
				if txt := ev.Item.GetText(); txt != nil {
					reply = txt.Text
				}
			case driver.TurnEnded:
				if ev.Err != nil {
					t.Fatalf("TurnEnded err: %v", ev.Err)
				}
				return reply, prompts
			}
		case <-timeout:
			t.Fatalf("timeout waiting for turn %q", text)
		}
	}
}

func waitHandle(t *testing.T, c driver.Conn) string {
	t.Helper()
	timeout := time.After(15 * time.Second)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("events closed before Handle (err=%v)", c.Err())
			}
			if h, ok := ev.(driver.Handle); ok {
				return h.Value
			}
		case <-timeout:
			t.Fatal("timeout waiting for Handle")
		}
	}
}

func drainClosed(t *testing.T, c driver.Conn) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		for range c.Events() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for Events() to close")
	}
}

func TestPoolSharedProcess(t *testing.T) {
	prev := pooledIdleGrace
	pooledIdleGrace = 80 * time.Millisecond
	t.Cleanup(func() { pooledIdleGrace = prev })

	d, logPath := fakeSharingDriver(t)
	if !d.Shares() {
		t.Fatal("antigravity driver should report Shares()=true")
	}
	c1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "shared-1"})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "shared-1"})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	exited := c2.(*conn).host.p.Exited()

	var wg sync.WaitGroup
	var reply1, reply2 string
	var prompts1, prompts2 []*nodev1.Item
	wg.Add(2)
	go func() {
		defer wg.Done()
		reply1, prompts1 = runTurnWithApproval(t, c1, "shell-ro report-pid alpha", "allow_once")
	}()
	go func() {
		defer wg.Done()
		reply2, prompts2 = runTurnWithApproval(t, c2, "edit-file report-pid beta", "allow_once")
	}()
	wg.Wait()

	pid1, pid2 := extractPID(t, reply1), extractPID(t, reply2)
	if pid1 != pid2 {
		t.Fatalf("expected same process pid, got %d vs %d", pid1, pid2)
	}
	if !strings.Contains(reply1, "[shell-ro:allow_once]") || !strings.Contains(reply1, "alpha") || strings.Contains(reply1, "beta") {
		t.Errorf("session 1 reply crossed or wrong: %q", reply1)
	}
	if !strings.Contains(reply2, "[edit-file:allow_once]") || !strings.Contains(reply2, "beta") || strings.Contains(reply2, "alpha") {
		t.Errorf("session 2 reply crossed or wrong: %q", reply2)
	}
	if len(prompts1) != 1 || !strings.HasPrefix(prompts1[0].GetPrompt().GetToolItem(), "tc-ro-") {
		t.Errorf("session 1 prompts = %v", prompts1)
	}
	if len(prompts2) != 1 || !strings.HasPrefix(prompts2[0].GetPrompt().GetToolItem(), "tc-edit-") {
		t.Errorf("session 2 prompts = %v", prompts2)
	}

	var initCount int
	for _, m := range methods(t, logPath) {
		if m == "initialize" {
			initCount++
		}
	}
	if initCount != 1 {
		t.Fatalf("initialize sent %d times, want 1", initCount)
	}

	// Closing one session leaves the shared process alive for the other.
	if err := c1.Close(); err != nil {
		t.Fatal(err)
	}
	drainClosed(t, c1)

	reply2b, _ := runTurnWithApproval(t, c2, "report-pid after-close", "allow_once")
	if extractPID(t, reply2b) != pid1 || !strings.Contains(reply2b, "after-close") {
		t.Fatalf("session 2 after c1.Close reply = %q, want pid %d", reply2b, pid1)
	}

	// Closing the last session lets the shared process exit after pooledIdleGrace.
	if err := c2.Close(); err != nil {
		t.Fatal(err)
	}
	drainClosed(t, c2)

	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("shared process did not exit after idle grace")
	}
}

func TestPoolSeparation(t *testing.T) {
	prev := pooledIdleGrace
	pooledIdleGrace = 50 * time.Millisecond
	t.Cleanup(func() { pooledIdleGrace = prev })

	d, _ := fakeSharingDriver(t)

	// Different Pool keys start separate processes.
	p1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "pool-a"})
	if err != nil {
		t.Fatal(err)
	}
	defer p1.Close()
	p2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "pool-b"})
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Close()

	r1, _ := runTurnWithApproval(t, p1, "report-pid a", "allow_once")
	r2, _ := runTurnWithApproval(t, p2, "report-pid b", "allow_once")
	if extractPID(t, r1) == extractPID(t, r2) {
		t.Fatalf("different pools shared pid %d", extractPID(t, r1))
	}

	// Empty Pool starts a separate process per session.
	e1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer e1.Close()
	e2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()

	re1, _ := runTurnWithApproval(t, e1, "report-pid e1", "allow_once")
	re2, _ := runTurnWithApproval(t, e2, "report-pid e2", "allow_once")
	if extractPID(t, re1) == extractPID(t, re2) {
		t.Fatalf("empty pool sessions shared pid %d", extractPID(t, re1))
	}
}

func TestPoolProcessKilled(t *testing.T) {
	d, _ := fakeSharingDriver(t)
	c1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "kill-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "kill-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	r1, _ := runTurnWithApproval(t, c1, "report-pid k1", "allow_once")
	r2, _ := runTurnWithApproval(t, c2, "report-pid k2", "allow_once")
	pid := extractPID(t, r1)
	if pid != extractPID(t, r2) {
		t.Fatalf("expected shared pid, got %d vs %d", pid, extractPID(t, r2))
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}

	drainClosed(t, c1)
	drainClosed(t, c2)
	if c1.Err() == nil {
		t.Error("c1.Err() = nil after process kill")
	}
	if c2.Err() == nil {
		t.Error("c2.Err() = nil after process kill")
	}
}

func TestPoolFullBufferDoesNotBlockSibling(t *testing.T) {
	prev := pooledIdleGrace
	pooledIdleGrace = 50 * time.Millisecond
	t.Cleanup(func() { pooledIdleGrace = prev })

	d, _ := fakeSharingDriver(t)
	c1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "buf-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "buf-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	waitHandle(t, c1)
	waitHandle(t, c2)

	// Flood c1 while never reading c1.Events(), filling its 256-event channel.
	if err := c1.Send(driver.Input{Text: "flood"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(c1.(*conn).events) < cap(c1.(*conn).events) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(c1.(*conn).events) < cap(c1.(*conn).events) {
		t.Fatalf("c1 events len = %d, want full (%d)", len(c1.(*conn).events), cap(c1.(*conn).events))
	}

	// c2 on the same host must still complete its turn normally.
	reply, _ := runTurnWithApproval(t, c2, "report-pid sibling-ok", "allow_once")
	if !strings.Contains(reply, "sibling-ok") {
		t.Fatalf("c2 reply = %q", reply)
	}
}

func TestPoolCloseMidTurnCancels(t *testing.T) {
	prev := pooledIdleGrace
	pooledIdleGrace = 50 * time.Millisecond
	t.Cleanup(func() { pooledIdleGrace = prev })

	d, logPath := fakeSharingDriver(t)
	c1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "cancel-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "cancel-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	h1 := waitHandle(t, c1)
	waitHandle(t, c2)

	// Start a turn on c1 that blocks on a permission request so it is guaranteed
	// to be mid-turn (inPrompt=true) when Close is called.
	if err := c1.Send(driver.Input{Text: "shell-ro mid-turn"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(15 * time.Second)
	for {
		select {
		case ev, ok := <-c1.Events():
			if !ok {
				t.Fatalf("c1 closed before permission prompt (err=%v)", c1.Err())
			}
			if up, ok := ev.(driver.Upsert); ok && up.Item.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				goto closeC1
			}
		case <-deadline:
			t.Fatal("timeout waiting for c1 permission prompt")
		}
	}

closeC1:
	if err := c1.Close(); err != nil {
		t.Fatal(err)
	}
	drainClosed(t, c1)

	// c2 on the same host must still finish a turn normally.
	reply, _ := runTurnWithApproval(t, c2, "report-pid survived", "allow_once")
	if !strings.Contains(reply, "survived") {
		t.Fatalf("c2 reply = %q", reply)
	}

	// Verify fakeacp received session/cancel for c1's sessionId.
	f, err := os.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var sawCancel bool
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var m struct {
			Method string `json:"method"`
			Params struct {
				SessionID string `json:"sessionId"`
			} `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Method == "session/cancel" && m.Params.SessionID == h1 {
			sawCancel = true
			break
		}
	}
	if !sawCancel {
		t.Fatalf("fakeacp did not receive session/cancel for %q", h1)
	}
}

func TestPoolMaxSessionsRetiresHost(t *testing.T) {
	prevMax := maxPooledSessions
	maxPooledSessions = 2
	t.Cleanup(func() { maxPooledSessions = prevMax })

	// Keep idle grace long so the test proves the retired host exits immediately
	// rather than waiting for pooledIdleGrace.
	d, _ := fakeSharingDriver(t)
	c1, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "cap-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "cap-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c3, err := d.Start(context.Background(), driver.Spec{Cwd: t.TempDir(), Pool: "cap-pool"})
	if err != nil {
		t.Fatal(err)
	}
	defer c3.Close()

	exited1 := c1.(*conn).host.p.Exited()

	r1, _ := runTurnWithApproval(t, c1, "report-pid one", "allow_once")
	r2, _ := runTurnWithApproval(t, c2, "report-pid two", "allow_once")
	r3, _ := runTurnWithApproval(t, c3, "report-pid three", "allow_once")
	pid1, pid2, pid3 := extractPID(t, r1), extractPID(t, r2), extractPID(t, r3)
	if pid1 != pid2 {
		t.Fatalf("first two sessions did not share host: %d vs %d", pid1, pid2)
	}
	if pid3 == pid1 {
		t.Fatalf("third session reused retired host pid %d", pid1)
	}

	if err := c1.Close(); err != nil {
		t.Fatal(err)
	}
	drainClosed(t, c1)
	if err := c2.Close(); err != nil {
		t.Fatal(err)
	}
	drainClosed(t, c2)

	select {
	case <-exited1:
	case <-time.After(5 * time.Second):
		t.Fatal("retired host did not exit immediately after its last session closed")
	}

	// Clean up c3's host after closing c3.
	prevIdle := pooledIdleGrace
	pooledIdleGrace = 50 * time.Millisecond
	t.Cleanup(func() { pooledIdleGrace = prevIdle })
	_ = c3.Close()
	drainClosed(t, c3)
}
