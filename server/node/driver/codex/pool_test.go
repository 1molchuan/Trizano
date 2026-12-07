package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func setIdleGrace(t *testing.T, ttl time.Duration) {
	t.Helper()
	prev := pooledIdleGrace
	pooledIdleGrace = ttl
	t.Cleanup(func() { pooledIdleGrace = prev })
}

func setMaxPooledSessions(t *testing.T, n int) {
	t.Helper()
	prev := maxPooledSessions
	maxPooledSessions = n
	t.Cleanup(func() { maxPooledSessions = prev })
}

func parseEnvReply(t *testing.T, items map[string]*nodev1.Item) (pid int, sess string) {
	t.Helper()
	for _, it := range items {
		txt := it.GetText().GetText()
		if !strings.HasPrefix(txt, "pid=") {
			continue
		}
		fields := strings.Fields(txt)
		p, err := strconv.Atoi(strings.TrimPrefix(fields[0], "pid="))
		if err != nil {
			t.Fatalf("parse pid from %q: %v", txt, err)
		}
		return p, strings.TrimPrefix(fields[1], "sess=")
	}
	t.Fatalf("no env reply in %v", items)
	return 0, ""
}

func closeAndDrain(t *testing.T, c driver.Conn) {
	t.Helper()
	c.Close()
	done := make(chan struct{})
	go func() {
		for range c.Events() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Events() to close")
	}
}

func TestPoolShared(t *testing.T) {
	setIdleGrace(t, 80*time.Millisecond)
	d, logPath := fakeCodex(t)
	if !d.Shares() {
		t.Fatal("Driver.Shares() = false")
	}
	orchDir := t.TempDir()
	sharedEnv := []string{
		"TRIZANO_CLI=/fake/trizano",
		"TRIZANO_SOCKET=" + filepath.Join(orchDir, "orch.sock"),
		"TRIZANO_NODE=node-1",
	}
	c1, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		Pool:       "repo-1",
		Env:        sharedEnv,
		SessionEnv: []string{"TRIZANO_SESSION=sess-1", "TRIZANO_SESSION_TOKEN=tok-1"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		Pool:       "repo-1",
		Env:        sharedEnv,
		SessionEnv: []string{"TRIZANO_SESSION=sess-2", "TRIZANO_SESSION_TOKEN=tok-2"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := c1.(*conn).host
	if c2.(*conn).host != h {
		t.Fatal("same Pool specs created different hosts")
	}

	// Both sessions run in one process without SessionEnv in the process env.
	items1, _ := collect(t, c1, "env")
	items2, _ := collect(t, c2, "env")
	pid1, sess1 := parseEnvReply(t, items1)
	pid2, sess2 := parseEnvReply(t, items2)
	if pid1 != pid2 {
		t.Fatalf("pids differ: %d vs %d", pid1, pid2)
	}
	if sess1 != "" || sess2 != "" {
		t.Fatalf("pooled process env leaked TRIZANO_SESSION: %q / %q", sess1, sess2)
	}

	// Concurrent turns with different approval/question prompts must not cross.
	var wg sync.WaitGroup
	var err1, err2 error
	wg.Add(2)
	go func() {
		defer wg.Done()
		c1.Send(driver.Input{Text: "run ls"})
		var gotApproval, gotOutput bool
		for ev := range c1.Events() {
			switch ev := ev.(type) {
			case driver.Upsert:
				if p := ev.Item.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
					if p.Kind != nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
						err1 = errString("c1 got unexpected prompt kind: " + p.Kind.String())
						return
					}
					gotApproval = true
					if err := c1.Answer(ev.Item, "accept", ""); err != nil {
						err1 = err
						return
					}
				}
				if strings.Contains(ev.Item.GetText().GetText(), "file.txt") {
					gotOutput = true
				}
			case driver.TurnEnded:
				if ev.Err != nil {
					err1 = ev.Err
				} else if !gotApproval || !gotOutput {
					err1 = errString("c1 missing approval or output")
				}
				return
			}
		}
		err1 = errString("c1 closed early")
	}()
	go func() {
		defer wg.Done()
		c2.Send(driver.Input{Text: "ask"})
		var gotQuestion, gotAnswer bool
		for ev := range c2.Events() {
			switch ev := ev.(type) {
			case driver.Upsert:
				if p := ev.Item.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
					if p.Kind != nodev1.PromptKind_PROMPT_KIND_QUESTION {
						err2 = errString("c2 got unexpected prompt kind: " + p.Kind.String())
						return
					}
					gotQuestion = true
					p.Questions[0].Answer = []string{"红"}
					if err := c2.Answer(ev.Item, optionAnswer, ""); err != nil {
						err2 = err
						return
					}
				}
				if strings.Contains(ev.Item.GetText().GetText(), "你的回答") {
					gotAnswer = true
				}
			case driver.TurnEnded:
				if ev.Err != nil {
					err2 = ev.Err
				} else if !gotQuestion || !gotAnswer {
					err2 = errString("c2 missing question or answer")
				}
				return
			}
		}
		err2 = errString("c2 closed early")
	}()
	wg.Wait()
	if err1 != nil {
		t.Fatalf("c1: %v", err1)
	}
	if err2 != nil {
		t.Fatalf("c2: %v", err2)
	}

	// Verify initialize ran once and each thread/start carried its own identity env.
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `"method":"initialize"`); n != 1 {
		t.Fatalf("initialize sent %d times, want 1", n)
	}
	var foundS1, foundS2 bool
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var msg struct {
			Method string `json:"method"`
			Params struct {
				Config struct {
					Policy struct {
						Set map[string]string `json:"set"`
					} `json:"shell_environment_policy"`
				} `json:"config"`
			} `json:"params"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil || msg.Method != "thread/start" {
			continue
		}
		set := msg.Params.Config.Policy.Set
		if set["TRIZANO_CLI"] != "/fake/trizano" || set["TRIZANO_NODE"] != "node-1" || set["TRIZANO_SOCKET"] == "" {
			t.Fatalf("thread/start missing shared trizano env: %+v", set)
		}
		switch set["TRIZANO_SESSION"] {
		case "sess-1":
			if set["TRIZANO_SESSION_TOKEN"] == "tok-1" {
				foundS1 = true
			}
		case "sess-2":
			if set["TRIZANO_SESSION_TOKEN"] == "tok-2" {
				foundS2 = true
			}
		}
	}
	if !foundS1 || !foundS2 {
		t.Fatalf("thread/start env sets missing: s1=%v s2=%v\nlog:\n%s", foundS1, foundS2, data)
	}

	// Closing c1 leaves the shared process alive for c2.
	closeAndDrain(t, c1)
	after, _ := collect(t, c2, "still alive")
	var sawReply bool
	for _, it := range after {
		if it.GetText().GetText() == "收到：still alive" {
			sawReply = true
		}
	}
	if !sawReply {
		t.Fatalf("c2 did not complete after c1 closed: %v", after)
	}

	// Closing c2 starts the idle timer, after which the shared process exits.
	closeAndDrain(t, c2)
	select {
	case <-h.p.Exited():
	case <-time.After(3 * time.Second):
		t.Fatal("shared host did not exit after pooledIdleGrace")
	}
}

func TestPoolIsolation(t *testing.T) {
	setIdleGrace(t, 80*time.Millisecond)
	d, _ := fakeCodex(t)

	// Different Pools start separate processes.
	a, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		Pool:       "pool-a",
		SessionEnv: []string{"TRIZANO_SESSION=pa"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		Pool:       "pool-b",
		SessionEnv: []string{"TRIZANO_SESSION=pb"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pidA, sessA := parseEnvReply(t, collectItems(t, a, "env"))
	pidB, sessB := parseEnvReply(t, collectItems(t, b, "env"))
	if pidA == pidB {
		t.Fatalf("different pools shared pid %d", pidA)
	}
	if sessA != "" || sessB != "" {
		t.Fatalf("pooled process env leaked TRIZANO_SESSION: %q / %q", sessA, sessB)
	}
	closeAndDrain(t, a)
	closeAndDrain(t, b)

	// Empty Pool starts separate processes with SessionEnv in the process env.
	s1, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		SessionEnv: []string{"TRIZANO_SESSION=solo-1"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := d.Start(context.Background(), driver.Spec{
		Cwd:        t.TempDir(),
		SessionEnv: []string{"TRIZANO_SESSION=solo-2"},
		Settings:   driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pid1, env1 := parseEnvReply(t, collectItems(t, s1, "env"))
	pid2, env2 := parseEnvReply(t, collectItems(t, s2, "env"))
	if pid1 == pid2 {
		t.Fatalf("unpooled sessions shared pid %d", pid1)
	}
	if env1 != "solo-1" || env2 != "solo-2" {
		t.Fatalf("unpooled process env got %q and %q, want solo-1 and solo-2", env1, env2)
	}
	closeAndDrain(t, s1)
	closeAndDrain(t, s2)
}

func TestPoolProcessKilled(t *testing.T) {
	d, _ := fakeCodex(t)
	c1, err := d.Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Pool:     "kill-pool",
		Settings: driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := d.Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Pool:     "kill-pool",
		Settings: driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := parseEnvReply(t, collectItems(t, c1, "env"))
	// Wait until c2 also finished handshake before killing the process.
	for ev := range c2.Events() {
		if _, ok := ev.(driver.Handle); ok {
			break
		}
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	waitClosed := func(c driver.Conn, name string) {
		done := make(chan struct{})
		go func() {
			for range c.Events() {
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s Events() did not close after kill", name)
		}
		if c.Err() == nil {
			t.Fatalf("%s Err() = nil after process killed", name)
		}
	}
	waitClosed(c1, "c1")
	waitClosed(c2, "c2")
}

func TestPoolUnreadSiblingDoesNotBlock(t *testing.T) {
	setIdleGrace(t, 80*time.Millisecond)
	d, _ := fakeCodex(t)
	c1, err := d.Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Pool:     "slow-pool",
		Settings: driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := d.Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Pool:     "slow-pool",
		Settings: driver.Settings{Mode: "default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Overflow c1's buffered events channel without reading from it.
	c1.Send(driver.Input{Text: "burst 400"})
	deadline := time.Now().Add(5 * time.Second)
	for len(c1.Events()) < cap(c1.Events()) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(c1.Events()) < cap(c1.Events()) {
		t.Fatalf("c1.Events() len=%d cap=%d, expected full buffer", len(c1.Events()), cap(c1.Events()))
	}

	// While c1 is completely stalled on its full events channel, c2 completes a turn.
	done := make(chan map[string]*nodev1.Item, 1)
	go func() {
		items, _ := collect(t, c2, "fast sibling")
		done <- items
	}()
	select {
	case items := <-done:
		var ok bool
		for _, it := range items {
			if it.GetText().GetText() == "收到：fast sibling" {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("unexpected c2 items: %v", items)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("c2 blocked while c1 was not reading events")
	}

	closeAndDrain(t, c2)
	closeAndDrain(t, c1)
}

func TestPoolMaxSessions(t *testing.T) {
	setMaxPooledSessions(t, 2)
	setIdleGrace(t, 10*time.Second)
	d, _ := fakeCodex(t)
	spec := func() driver.Spec {
		return driver.Spec{
			Cwd:      t.TempDir(),
			Pool:     "cap-pool",
			Settings: driver.Settings{Mode: "default"},
		}
	}
	c1, err := d.Start(context.Background(), spec())
	if err != nil {
		t.Fatal(err)
	}
	c2, err := d.Start(context.Background(), spec())
	if err != nil {
		t.Fatal(err)
	}
	c3, err := d.Start(context.Background(), spec())
	if err != nil {
		t.Fatal(err)
	}
	h1 := c1.(*conn).host
	h2 := c3.(*conn).host
	if c2.(*conn).host != h1 {
		t.Fatal("first two sessions did not share host")
	}
	if h2 == h1 {
		t.Fatal("third session reused host past maxPooledSessions")
	}
	t.Cleanup(func() { h2.p.Close() })

	pid1, _ := parseEnvReply(t, collectItems(t, c1, "env"))
	pid2, _ := parseEnvReply(t, collectItems(t, c2, "env"))
	pid3, _ := parseEnvReply(t, collectItems(t, c3, "env"))
	if pid1 != pid2 || pid3 == pid1 {
		t.Fatalf("pids = %d, %d, %d; want first two equal and third different", pid1, pid2, pid3)
	}

	// Retired host exits immediately once its last session closes (well before pooledIdleGrace).
	closeAndDrain(t, c1)
	closeAndDrain(t, c2)
	select {
	case <-h1.p.Exited():
	case <-time.After(2 * time.Second):
		t.Fatal("retired host did not exit immediately after its last session closed")
	}
	closeAndDrain(t, c3)
}

func collectItems(t *testing.T, c driver.Conn, text string) map[string]*nodev1.Item {
	t.Helper()
	items, _ := collect(t, c, text)
	return items
}

type errString string

func (e errString) Error() string { return string(e) }
