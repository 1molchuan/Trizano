package review

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

func TestDecideReviewKeepsEarlierDecisionsAndMyEdit(t *testing.T) {
	ctx := t.Context()
	m, _ := openManager(t)
	dir := gitRepo(t, map[string]string{"B": "one\ncontext\ntwo\ngap\nthree\n"})
	m.OnTurnStart(ctx, "w", dir)
	const disk = "ONE\ncontext\nTWO\ngap\nTHREE\n"
	const mine = "ONE\nmy comment\nTWO\ngap\nTHREE\n"
	writeDisk(t, dir, "B", disk)
	writeDisk(t, dir, "A", "a")
	writeDisk(t, dir, "C", "c")
	if _, err := m.WriteFile(ctx, "w", dir, "B", mine, "", files.SHA256([]byte(disk)), false); err != nil {
		t.Fatal(err)
	}
	review, err := m.GetReview(ctx, "w", dir)
	if err != nil {
		t.Fatal(err)
	}
	decide := func(reject bool, result *string) string {
		t.Helper()
		pair, err := m.GetReviewFile(ctx, "w", dir, "B")
		if err != nil {
			t.Fatal(err)
		}
		cmd := &nodev1.DecideReviewRequest{
			Workspace: "w", Paths: []string{"B"}, ExpectedRev: review.Rev, Reject: reject,
			ExpectedBaseSha256: &pair.BaseSha256, ExpectedSha256: &pair.Sha256, ResultText: result,
		}
		resp, err := m.DecideReview(ctx, dir, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.DecideReview(ctx, dir, cmd); connect.CodeOf(err) != connect.CodeAborted {
			t.Fatalf("repeated decision: %v", err)
		}
		review = resp.Review
		return resp.UndoToken
	}
	first := "ONE\nmy comment\ntwo\ngap\nthree\n"
	second := "ONE\nmy comment\ntwo\ngap\nTHREE\n"
	decide(false, &first)
	if text, _ := readDiskText(t, dir, "B"); text != mine {
		t.Fatalf("keeping changed disk: %q", text)
	}
	decide(true, &second)
	undo := decide(true, nil)
	if text, _ := readDiskText(t, dir, "B"); text != first || len(review.Files) != 2 || review.Files[0].Path != "A" || review.Files[1].Path != "C" {
		t.Fatalf("after restoring remaining hunks: %q, %v", text, review)
	}
	if diff := gitT(t, dir, "diff", "--cached"); diff != "" {
		t.Fatalf("unexpected index change: %q", diff)
	}
	writeDisk(t, dir, "C", "another user")
	resp, err := m.UndoReview(ctx, dir, &nodev1.UndoReviewRequest{Workspace: "w", UndoToken: undo})
	if err != nil || len(resp.GetReview().GetFiles()) != 3 {
		t.Fatalf("undo: %v, %v", resp, err)
	}
	if text, _ := readDiskText(t, dir, "B"); text != second {
		t.Fatalf("undo should restore only the last decision, got %q", text)
	}
}

func TestReviewDecisionBatchUndo(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	m, _ := openManager(t)
	writeDisk(t, dir, "deleted", "")
	m.OnTurnStart(ctx, "w", dir)
	if err := os.Remove(filepath.Join(dir, "deleted")); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "binary", "\x00bin")
	rev, err := m.GetReview(ctx, "w", dir)
	if err != nil {
		t.Fatal(err)
	}
	cmd := &nodev1.DecideReviewRequest{Workspace: "w", ExpectedRev: rev.Rev, Reject: true}
	if _, err := m.DecideReview(ctx, dir, cmd); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("empty selection: %v", err)
	}
	cmd.Paths = []string{"binary", "deleted"}
	result, err := m.DecideReview(ctx, dir, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if text, ok := readDiskText(t, dir, "deleted"); !ok || text != "" {
		t.Fatalf("empty file: %q %v", text, ok)
	}
	if _, ok := readDiskText(t, dir, "binary"); ok {
		t.Fatal("new file still present")
	}
	if err := m.SweepBlobs(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	undo := &nodev1.UndoReviewRequest{Workspace: "w", UndoToken: result.UndoToken}
	writeDisk(t, dir, "deleted", "modified")
	if _, err := m.UndoReview(ctx, dir, undo); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("stale undo: %v", err)
	}
	if _, ok := readDiskText(t, dir, "binary"); ok {
		t.Fatal("partial undo")
	}
	writeDisk(t, dir, "deleted", "")
	if _, err := m.UndoReview(ctx, dir, undo); err != nil {
		t.Fatal(err)
	}
	if _, ok := readDiskText(t, dir, "deleted"); ok {
		t.Fatal("deletion was lost")
	}
	if text, ok := readDiskText(t, dir, "binary"); !ok || text != "\x00bin" {
		t.Fatalf("binary after undo: %q %v", text, ok)
	}
	if _, err := m.UndoReview(ctx, dir, undo); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("repeated undo: %v", err)
	}
}

func TestReviewDecisionRequiresMatchingPairAndManualConsent(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	m, _ := openManager(t)
	writeDisk(t, dir, "f", "base")
	m.OnTurnStart(ctx, "w", dir)
	writeDisk(t, dir, "f", "agent")
	if _, err := m.WriteFile(ctx, "w", dir, "f", "user", "", files.SHA256([]byte("agent")), false); err != nil {
		t.Fatal(err)
	}
	rev, err := m.GetReview(ctx, "w", dir)
	if err != nil || !fileMap(rev)["f"].GetManualConflict() {
		t.Fatalf("conflict: %v %v", rev, err)
	}
	cmd := &nodev1.DecideReviewRequest{Workspace: "w", ExpectedRev: rev.Rev, Paths: []string{"f"}, Reject: true}
	if _, err := m.DecideReview(ctx, dir, cmd); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("unconfirmed: %v", err)
	}
	if _, err := m.RejectFiles(ctx, "w", dir, nil); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("legacy overwrite: %v", err)
	}
	cmd.AllowManualConflict = true
	stale := files.SHA256([]byte("agent"))
	cmd.ExpectedSha256 = &stale
	if _, err := m.DecideReview(ctx, dir, cmd); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("stale pair: %v", err)
	}
	if text, _ := readDiskText(t, dir, "f"); text != "user" {
		t.Fatalf("lost manual text: %q", text)
	}
	cmd.ExpectedSha256 = nil
	result, err := m.DecideReview(ctx, dir, cmd)
	if err != nil {
		t.Fatal(err)
	}
	undone, err := m.UndoReview(ctx, dir, &nodev1.UndoReviewRequest{Workspace: "w", UndoToken: result.UndoToken})
	if err != nil || !fileMap(undone.Review)["f"].GetManualConflict() {
		t.Fatalf("conflict after undo: %v %v", undone, err)
	}
	if _, err := m.WriteFile(ctx, "w", dir, "f", "revised", "", files.SHA256([]byte("user")), false); err != nil {
		t.Fatal(err)
	}
	if err := m.SweepBlobs(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	pair, err := m.GetReviewFile(ctx, "w", dir, "f")
	if err != nil || pair.BaseText != "base" || pair.GetBeforeManualText() != "agent" || pair.Text != "revised" {
		t.Fatalf("lost manual comparison after further edits: %v, %v", pair, err)
	}
}

// A file changes after preflight but before a multi-file restore reaches it.
func TestReviewRestoreRollsBackEarlierWrites(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	m, _ := openManager(t)
	m.OnTurnStart(ctx, "w", dir)
	writeDisk(t, dir, "A", "first")
	writeDisk(t, dir, "B", "second")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, err = call(ctx, m, "w", dir, func(a *dirActor, ctx context.Context) (*nodev1.Review, error) {
		var changes []reviewChange
		for _, path := range []string{"A", "B"} {
			v, err := a.captureVersion(ctx, root, path)
			if err != nil {
				return nil, err
			}
			changes = append(changes, reviewChange{path: path, before: v})
		}
		if err := root.WriteFile("B", []byte("changed"), 0o644); err != nil {
			return nil, err
		}
		return a.applyDecision(ctx, root, changes)
	})
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("expected a version conflict: %v", err)
	}
	if text, _ := readDiskText(t, dir, "A"); text != "first" {
		t.Fatalf("first write not rolled back: %q", text)
	}
	if text, _ := readDiskText(t, dir, "B"); text != "changed" {
		t.Fatalf("external edit lost: %q", text)
	}
}
