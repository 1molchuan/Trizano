//go:build !windows

package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func TestSessionCLIWrapper(t *testing.T) {
	fakeCLI := filepath.Join(t.TempDir(), "fake-cli")
	script := "#!/bin/sh\n" +
		"printf 'CLI=%s\\nSOCK=%s\\nNODE=%s\\nSESS=%s\\nTOK=%s\\n' \"$TRIZANO_CLI\" \"$TRIZANO_SOCKET\" \"$TRIZANO_NODE\" \"$TRIZANO_SESSION\" \"$TRIZANO_SESSION_TOKEN\"\n" +
		"for a in \"$@\"; do printf 'ARG=%s\\n' \"$a\"; done\n"
	if err := os.WriteFile(fakeCLI, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	shareFD := &fakeDriver{catalog: testCatalog()}
	m, err := NewManager(t.Context(), openStore(t), func(*nodev1.Event) {}, dirs(t.TempDir()), nil, map[string]driver.Driver{
		"share": &sharingFakeDriver{fakeDriver: shareFD, id: "share"},
	}, []string{"share"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.SetNodeRoot(t.TempDir())
	m.SetLocalNodeID("node-1")
	m.SetCLIEnv(fakeCLI, "/tmp/test-orch.sock")

	sess, err := m.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w",
		Agent:     "share",
		Text:      "hi",
	})
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, sess.Name)

	spec := shareFD.spec(0)
	if spec.Pool == "" || spec.SessionCLI == "" {
		t.Fatalf("got Pool=%q SessionCLI=%q, want both non-empty", spec.Pool, spec.SessionCLI)
	}
	info, err := os.Stat(spec.SessionCLI)
	if err != nil {
		t.Fatalf("stat wrapper: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("wrapper perm = %#o, want 0700", perm)
	}

	cmd := exec.Command(spec.SessionCLI, "thread", "read", "two words", "it's")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run wrapper: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	want := []string{
		"CLI=" + fakeCLI,
		"SOCK=/tmp/test-orch.sock",
		"NODE=node-1",
		"SESS=" + sess.Name,
		"TOK=" + envVal(spec.SessionEnv, "TRIZANO_SESSION_TOKEN"),
		"ARG=thread",
		"ARG=read",
		"ARG=two words",
		"ARG=it's",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("wrapper output:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	// Closing the agent connection removes the per-session wrapper directory.
	wrapperDir := filepath.Dir(spec.SessionCLI)
	shareFD.conn(0).Close()
	eventually(t, "wrapper dir removed on connExited", func() bool {
		_, err := os.Stat(wrapperDir)
		return os.IsNotExist(err)
	})

	// Sending another turn recreates the wrapper; deleting the session triggers closeConn and removes it.
	s, err := m.Get(sess.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), "again", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, sess.Name)
	spec2 := shareFD.spec(1)
	if _, err := os.Stat(spec2.SessionCLI); err != nil {
		t.Fatalf("second wrapper missing: %v", err)
	}
	if err := m.Delete(t.Context(), sess.Name, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(spec2.SessionCLI)); !os.IsNotExist(err) {
		t.Fatalf("wrapper dir still exists after closeConn, stat err = %v", err)
	}
}
