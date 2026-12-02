package node

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

func TestAdminCLIErrorsWhenDaemonNotRunning(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	err := RunAdminCLI(t.Context(), []string{"--root", root, "sessions"}, &buf)
	if err == nil {
		t.Fatal("RunAdminCLI succeeded without a running daemon")
	}
	if _, statErr := os.Stat(Layout{Root: root}.Socket()); !os.IsNotExist(statErr) {
		t.Fatalf("RunAdminCLI must not auto-start daemon, stat err=%v", statErr)
	}
}

func TestAdminCLIFlowWithFakeClaude(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("HOME", t.TempDir())

	binDir := t.TempDir()
	exeSuffix := ""
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}
	claudePath := filepath.Join(binDir, "claude"+exeSuffix)
	cmd := exec.Command("go", "build", "-o", claudePath, "../hub/testdata/fakeclaude")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fakeclaude: %v\n%s", err, out)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	layout := Layout{Root: t.TempDir()}
	serveCtx, serveCancel := context.WithCancel(t.Context())
	servedDone := make(chan struct{})
	var serveErr error
	go func() {
		defer close(servedDone)
		serveErr = Serve(serveCtx, layout)
	}()
	t.Cleanup(func() {
		serveCancel()
		<-servedDone
	})

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := dial(layout); err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not start")
		}
	}

	client, cleanup, err := dialOwnerClient(layout)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	wsRes, err := nodev1connect.NewWorkspaceServiceClient(client).CreateWorkspace(t.Context(), &nodev1.CreateWorkspaceRequest{
		Path: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	sessionsAPI := nodev1connect.NewSessionServiceClient(client)
	created, err := sessionsAPI.CreateSession(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: wsRes.Workspace.Name,
		Agent:     "claude",
		Text:      "please run it",
	})
	if err != nil {
		t.Fatal(err)
	}
	sessName := created.Session.Name

	// Wait until `admin prompts --json` reports the pending tool approval prompt.
	type promptEntry struct {
		Session string          `json:"session"`
		Item    json.RawMessage `json:"item"`
	}
	var itemID string
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var buf bytes.Buffer
		if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "--json", "prompts"}, &buf); err != nil {
			t.Fatalf("admin prompts --json: %v", err)
		}
		var entries []promptEntry
		if err := json.Unmarshal(buf.Bytes(), &entries); err != nil {
			t.Fatalf("decode prompts json: %v\n%s", err, buf.String())
		}
		if len(entries) == 1 && entries[0].Session == sessName {
			var it nodev1.Item
			if err := protojson.Unmarshal(entries[0].Item, &it); err != nil {
				t.Fatalf("unmarshal prompt item: %v", err)
			}
			itemID = it.Id
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if itemID == "" {
		t.Fatal("timed out waiting for pending prompt in admin prompts")
	}

	// Text output of prompts, sessions, and show must be readable and mention the session/item.
	var textBuf bytes.Buffer
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "prompts"}, &textBuf); err != nil {
		t.Fatalf("admin prompts: %v", err)
	}
	if !strings.Contains(textBuf.String(), sessName) || !strings.Contains(textBuf.String(), itemID) {
		t.Fatalf("admin prompts output missing session/item:\n%s", textBuf.String())
	}

	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "sessions"}, &textBuf); err != nil {
		t.Fatalf("admin sessions: %v", err)
	}
	if !strings.Contains(textBuf.String(), sessName) || !strings.Contains(textBuf.String(), "等待输入") {
		t.Fatalf("admin sessions output unexpected:\n%s", textBuf.String())
	}

	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "show", sessName, "--last", "10"}, &textBuf); err != nil {
		t.Fatalf("admin show: %v", err)
	}
	if !strings.Contains(textBuf.String(), itemID) {
		t.Fatalf("admin show output missing prompt item:\n%s", textBuf.String())
	}

	// Approve using `admin answer` without --option (uses default allow option).
	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "answer", sessName, itemID}, &textBuf); err != nil {
		t.Fatalf("admin answer: %v", err)
	}

	// Session must finish its turn and become idle.
	waitAdminSessionIdle(t, layout.Root, sessName)

	// Send another message via `admin send` and wait for completion.
	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "send", sessName, "--text", "hello from admin"}, &textBuf); err != nil {
		t.Fatalf("admin send: %v", err)
	}
	waitAdminSessionIdle(t, layout.Root, sessName)

	// Trigger another pending prompt and cancel it via `admin cancel`.
	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "send", sessName, "--text", "please run it"}, &textBuf); err != nil {
		t.Fatalf("admin send (prompt): %v", err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var buf bytes.Buffer
		_ = RunAdminCLI(t.Context(), []string{"--root", layout.Root, "--json", "prompts"}, &buf)
		var entries []promptEntry
		if json.Unmarshal(buf.Bytes(), &entries) == nil && len(entries) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "cancel", sessName}, &textBuf); err != nil {
		t.Fatalf("admin cancel: %v", err)
	}
	waitAdminSessionIdle(t, layout.Root, sessName)

	// Stop the daemon via `admin stop`.
	textBuf.Reset()
	if err := RunAdminCLI(t.Context(), []string{"--root", layout.Root, "stop"}, &textBuf); err != nil {
		t.Fatalf("admin stop: %v", err)
	}
	select {
	case <-servedDone:
		if serveErr != nil {
			t.Errorf("Serve returned %v", serveErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("daemon did not exit after admin stop")
	}
}

func waitAdminSessionIdle(t *testing.T, root, sessName string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var buf bytes.Buffer
		if err := RunAdminCLI(t.Context(), []string{"--root", root, "--json", "sessions"}, &buf); err != nil {
			t.Fatalf("admin sessions --json: %v", err)
		}
		var res nodev1.ListSessionsResponse
		if err := protojson.Unmarshal(buf.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal sessions json: %v", err)
		}
		for _, s := range res.Sessions {
			if s.Name == sessName && s.State == nodev1.SessionState_SESSION_STATE_IDLE {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("session %s did not become idle", sessName)
}
