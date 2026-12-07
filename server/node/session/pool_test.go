package session

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

type mapWS map[string]string

func (w mapWS) Path(name string) (string, error) { return w[name], nil }

type sharingFakeDriver struct {
	*fakeDriver
	id string
}

func (d *sharingFakeDriver) Agent(ctx context.Context) *nodev1.Agent {
	return &nodev1.Agent{Id: d.id, Title: d.id, Version: "1.0"}
}

func (*sharingFakeDriver) Shares() bool { return true }

var _ driver.Sharer = (*sharingFakeDriver)(nil)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

func initTestRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "init")
}

func envVal(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, prefix); ok {
			return v
		}
	}
	return ""
}

func TestPoolScope(t *testing.T) {
	base := t.TempDir()
	repoA := filepath.Join(base, "repo-a")
	repoB := filepath.Join(base, "repo-b")
	wt1 := filepath.Join(base, "wt-1")
	wt2 := filepath.Join(base, "wt-2")
	initTestRepo(t, repoA)
	initTestRepo(t, repoB)
	runGit(t, repoA, "worktree", "add", "-b", "b1", wt1)
	runGit(t, repoA, "worktree", "add", "-b", "b2", wt2)

	shareFD := &fakeDriver{catalog: testCatalog()}
	plainFD := &fakeDriver{catalog: testCatalog()}
	ws := mapWS{"workspaces/a": repoA, "workspaces/b": repoB}
	m, err := NewManager(t.Context(), openStore(t), func(*nodev1.Event) {}, ws, nil, map[string]driver.Driver{
		"share": &sharingFakeDriver{fakeDriver: shareFD, id: "share"},
		"fake":  plainFD,
	}, []string{"share", "fake"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	root := t.TempDir()
	m.SetNodeRoot(root)
	m.SetLocalNodeID("node-1")
	m.SetCLIEnv("/usr/bin/trizano-h3", "/tmp/orch.sock")

	start := func(agent, workspace, worktree string) (*nodev1.Session, driver.Spec) {
		t.Helper()
		fd := shareFD
		if agent == "fake" {
			fd = plainFD
		}
		fd.mu.Lock()
		idx := len(fd.specs)
		fd.mu.Unlock()
		s, err := m.Create(t.Context(), &nodev1.CreateSessionRequest{
			Workspace:    workspace,
			WorktreePath: worktree,
			Agent:        agent,
			Text:         "hi",
		})
		if err != nil {
			t.Fatal(err)
		}
		waitIdle(t, m, s.Name)
		return s, fd.spec(idx)
	}

	// Default (UNSPECIFIED -> REPO): two worktrees of repoA share a pool; repoB gets a different one.
	_, specWT1 := start("share", "workspaces/a", wt1)
	_, specWT2 := start("share", "workspaces/a", wt2)
	_, specRepoB := start("share", "workspaces/b", "")
	if specWT1.Pool == "" || specWT1.Pool != specWT2.Pool {
		t.Fatalf("same-repo worktrees got pools %q and %q, want identical non-empty", specWT1.Pool, specWT2.Pool)
	}
	if specRepoB.Pool == "" || specRepoB.Pool == specWT1.Pool {
		t.Fatalf("different repo got pool %q, want non-empty != %q", specRepoB.Pool, specWT1.Pool)
	}

	// NONE: empty Pool, no wrapper script written, SessionEnv still carries identity vars.
	m.ApplySettings(&nodev1.NodeSettings{AgentPoolScope: nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE})
	sessNone, specNone := start("share", "workspaces/a", wt1)
	if specNone.Pool != "" || specNone.SessionCLI != "" {
		t.Fatalf("NONE scope got Pool=%q SessionCLI=%q, want empty", specNone.Pool, specNone.SessionCLI)
	}
	if _, err := os.Stat(filepath.Join(root, "orch", "s", idOf(sessNone.Name))); !os.IsNotExist(err) {
		t.Fatalf("wrapper dir should not exist under NONE scope, stat err = %v", err)
	}
	if got := envVal(specNone.SessionEnv, "TRIZANO_SESSION"); got != sessNone.Name {
		t.Fatalf("SessionEnv TRIZANO_SESSION = %q, want %q", got, sessNone.Name)
	}
	if envVal(specNone.SessionEnv, "TRIZANO_SESSION_TOKEN") == "" {
		t.Fatalf("SessionEnv missing TRIZANO_SESSION_TOKEN: %v", specNone.SessionEnv)
	}
	if slices.ContainsFunc(specNone.Env, func(kv string) bool { return strings.HasPrefix(kv, "TRIZANO_SESSION") }) {
		t.Fatalf("process Env must not contain session vars: %v", specNone.Env)
	}

	// ALL: different repos get the same Pool.
	m.ApplySettings(&nodev1.NodeSettings{AgentPoolScope: nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL})
	_, specAllA := start("share", "workspaces/a", wt1)
	_, specAllB := start("share", "workspaces/b", "")
	if specAllA.Pool == "" || specAllA.Pool != specAllB.Pool {
		t.Fatalf("ALL scope got pools %q and %q, want identical non-empty", specAllA.Pool, specAllB.Pool)
	}

	// Non-sharing driver always gets empty Pool even under ALL and REPO.
	_, specPlainAll := start("fake", "workspaces/a", wt1)
	m.ApplySettings(&nodev1.NodeSettings{AgentPoolScope: nodev1.AgentPoolScope_AGENT_POOL_SCOPE_REPO})
	_, specPlainRepo := start("fake", "workspaces/a", wt1)
	if specPlainAll.Pool != "" || specPlainRepo.Pool != "" {
		t.Fatalf("non-sharer got Pool ALL=%q REPO=%q, want empty", specPlainAll.Pool, specPlainRepo.Pool)
	}
}

func TestWatchNoticeCLI(t *testing.T) {
	shareFD := &fakeDriver{catalog: testCatalog()}
	plainFD := &fakeDriver{catalog: testCatalog()}
	m, err := NewManager(t.Context(), openStore(t), func(*nodev1.Event) {}, dirs(t.TempDir()), nil, map[string]driver.Driver{
		"share": &sharingFakeDriver{fakeDriver: shareFD, id: "share"},
		"fake":  plainFD,
	}, []string{"share", "fake"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.SetNodeRoot(t.TempDir())
	m.SetLocalNodeID("node-1")
	m.SetCLIEnv("/usr/bin/trizano-h3", "/tmp/orch.sock")

	cb := []*nodev1.WatchCallback{{
		Session: "sessions/child",
		Title:   "child",
		Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED,
	}}

	pooled, err := m.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "share", Text: "start"})
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, pooled.Name)
	pooledSpec := shareFD.spec(0)
	if pooledSpec.SessionCLI == "" {
		t.Fatalf("expected pooled SessionCLI, got empty")
	}
	ps, err := m.Get(pooled.Name)
	if err != nil {
		t.Fatal(err)
	}
	if busy, err := ps.SendWatchNotice(t.Context(), cb); err != nil || busy {
		t.Fatalf("pooled SendWatchNotice: busy=%v err=%v", busy, err)
	}
	waitIdle(t, m, pooled.Name)
	shareFD.mu.Lock()
	pooledNotice := shareFD.conns[0].sent[1].Text
	shareFD.mu.Unlock()
	if !strings.Contains(pooledNotice, `"`+pooledSpec.SessionCLI+`"`) || strings.Contains(pooledNotice, `"$TRIZANO_CLI"`) {
		t.Fatalf("pooled watch notice = %q, want quoted wrapper %q", pooledNotice, pooledSpec.SessionCLI)
	}

	plain, err := m.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w", Agent: "fake", Text: "start"})
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, plain.Name)
	ns, err := m.Get(plain.Name)
	if err != nil {
		t.Fatal(err)
	}
	if busy, err := ns.SendWatchNotice(t.Context(), cb); err != nil || busy {
		t.Fatalf("plain SendWatchNotice: busy=%v err=%v", busy, err)
	}
	waitIdle(t, m, plain.Name)
	plainFD.mu.Lock()
	plainNotice := plainFD.conns[0].sent[1].Text
	plainFD.mu.Unlock()
	if !strings.Contains(plainNotice, `"$TRIZANO_CLI"`) {
		t.Fatalf("non-pooled watch notice = %q, want \"$TRIZANO_CLI\"", plainNotice)
	}
}
