package hub_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestReviewThroughHub drives an agent edit through the hub and verifies
// the event, a versioned decision and its undo, then the legacy restore.
func TestReviewThroughHub(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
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
	workspace := ws.Workspace.Name

	sessions := nodev1connect.NewSessionServiceClient(api)
	reviewClient := nodev1connect.NewReviewServiceClient(api)
	if _, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{
		Workspace: workspace,
		Agent:     "claude",
		Text:      "please edit",
	}); err != nil {
		t.Fatal(err)
	}

	// Wait for the ReviewChanged event pushed after fakeclaude edits notes.md.
	waitFor(t, th.events, "review changed", func(ev *hubv1.Event) bool {
		rc := ev.GetNodeEvent().GetEvent().GetReview()
		return rc != nil && rc.Workspace == workspace && rc.Files == 1 && rc.Added == 1 && rc.Removed == 0
	})

	rev, err := reviewClient.GetReview(th.ctx, &nodev1.GetReviewRequest{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if len(rev.Review.Files) != 1 || rev.Review.Files[0].Path != "notes.md" ||
		rev.Review.Files[0].Kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE ||
		rev.Review.Files[0].Added != 1 || rev.Review.Files[0].Removed != 0 {
		t.Fatalf("GetReview = %+v", rev.Review)
	}

	kept, err := reviewClient.DecideReview(th.ctx, &nodev1.DecideReviewRequest{
		Workspace: workspace, Paths: []string{"notes.md"}, ExpectedRev: rev.Review.Rev,
	})
	if err != nil || len(kept.GetReview().GetFiles()) != 0 || kept.GetUndoToken() == "" {
		t.Fatalf("DecideReview = %v, %v", kept, err)
	}
	undone, err := reviewClient.UndoReview(th.ctx, &nodev1.UndoReviewRequest{
		Workspace: workspace, UndoToken: kept.UndoToken,
	})
	if err != nil || len(undone.GetReview().GetFiles()) != 1 || undone.GetReview().GetRev() <= kept.Review.Rev {
		t.Fatalf("UndoReview = %v, %v", undone, err)
	}
	rejected, err := reviewClient.RejectFiles(th.ctx, &nodev1.RejectFilesRequest{
		Workspace: workspace,
		Paths:     []string{"notes.md"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected.Review.Files) != 0 {
		t.Fatalf("after RejectFiles: %+v", rejected.Review)
	}
	got, err := os.ReadFile(notesPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# Notes\n" {
		t.Fatalf("notes.md after reject = %q, want %q", string(got), "# Notes\n")
	}
}
