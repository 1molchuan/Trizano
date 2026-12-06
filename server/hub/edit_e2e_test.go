package hub_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestEditMessageThroughHub edits a Claude turn that changed a file, restoring
// the file and resuming Claude before that turn, then withdraws the new turn.
func TestEditMessageThroughHub(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	logPath := filepath.Join(t.TempDir(), "fakeclaude.jsonl")
	t.Setenv("FAKECLAUDE_LOG", logPath)
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))

	dir := t.TempDir()
	notesPath := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(notesPath, []byte("# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	sessions := nodev1connect.NewSessionServiceClient(api)
	created, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{Workspace: ws.Workspace.Name, Agent: "claude", Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	name := created.Session.Name
	waitFor(t, th.events, "first turn ends", turnEnded(name))
	waitFor(t, th.events, "idle after first turn", sessionIdle(name))
	if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{Session: name, Text: "please edit"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "edit turn ends", turnEnded(name))
	waitFor(t, th.events, "idle after edit turn", sessionIdle(name))

	users := func() []*nodev1.Item {
		view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: name})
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
	edited := users()[1]

	preview, err := sessions.PreviewEdit(th.ctx, &nodev1.PreviewEditRequest{Session: name, Item: edited.Id})
	if err != nil {
		t.Fatal(err)
	}
	if preview.DroppedTurns != 1 || preview.Truncation != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE ||
		preview.FilesAvailability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE ||
		len(preview.Files) != 1 || preview.Files[0].Path != "notes.md" {
		t.Fatalf("PreviewEdit = %+v", preview)
	}

	res, err := sessions.EditMessage(th.ctx, &nodev1.EditMessageRequest{Session: name, Item: edited.Id, Text: "hello again", RestoreFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.DroppedTurns != 1 || res.TurnSeq == 0 {
		t.Fatalf("EditMessage = %+v", res)
	}
	if got, _ := os.ReadFile(notesPath); string(got) != "# Notes\n" {
		t.Fatalf("notes.md after restoring = %q", got)
	}
	waitFor(t, th.events, "edited turn ends", turnEnded(name))
	waitFor(t, th.events, "idle after edited turn", sessionIdle(name))
	if log, _ := os.ReadFile(logPath); !strings.Contains(string(log), "--resume-session-at") {
		t.Fatalf("claude never resumed at a point:\n%s", log)
	}
	got := users()
	if len(got) != 2 || got[0].GetUser().Text != "hello" || got[1].GetUser().Text != "hello again" {
		t.Fatalf("users after editing = %v", got)
	}

	withdrawn, err := sessions.EditMessage(th.ctx, &nodev1.EditMessageRequest{Session: name, Item: got[1].Id})
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn.TurnSeq != 0 {
		t.Fatalf("withdrawing started turn %d", withdrawn.TurnSeq)
	}
	if got := users(); len(got) != 1 || got[0].GetUser().Text != "hello" {
		t.Fatalf("users after withdrawing = %v", got)
	}
}
