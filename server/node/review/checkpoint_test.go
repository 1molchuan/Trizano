package review

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/store"
)

func openManagerWithEvents(t *testing.T) (*Manager, *store.Store, func() []*nodev1.ReviewChanged) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var mu sync.Mutex
	var events []*nodev1.ReviewChanged
	mgr := NewManager(st, filepath.Join(root, "review", "blobs"), func(ev *nodev1.Event) {
		if r := ev.GetReview(); r != nil {
			mu.Lock()
			events = append(events, r)
			mu.Unlock()
		}
	})
	t.Cleanup(mgr.Close)
	drain := func() []*nodev1.ReviewChanged {
		mu.Lock()
		defer mu.Unlock()
		out := events
		events = nil
		return out
	}
	return mgr, st, drain
}

// Scenario 1: multi-turn edits in a git repo with an external edit between
// turns; restoring dropped turns reverts only files those turns changed (and
// removes files they created), leaves external edits and HEAD alone, and emits
// ReviewChanged.
func TestCheckpointGitMultiTurnRestore(t *testing.T) {
	ctx := context.Background()
	dir := gitRepo(t, map[string]string{
		"keep.txt": "k1\n",
		"mod.txt":  "m1\n",
		"del.txt":  "d1\n",
		"ext.txt":  "e1\n",
	})
	mgr, _, drain := openManagerWithEvents(t)
	if _, err := mgr.GetReview(ctx, "workspaces/w1", dir); err != nil {
		t.Fatal(err)
	}

	// Turn 1 (kept): modifies keep.txt.
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t1", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "keep.txt", "k2\n")
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t1", true); err != nil {
		t.Fatal(err)
	}

	// Turn 2 (dropped): modifies mod.txt and commits it (moves HEAD).
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t2", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "mod.txt", "m1\nm2\n")
	gitT(t, dir, "add", "mod.txt")
	gitT(t, dir, "commit", "-q", "-m", "turn2")
	headAfterT2 := gitT(t, dir, "rev-parse", "HEAD")
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t2", true); err != nil {
		t.Fatal(err)
	}

	// External edit between turns: must not be touched by restore.
	writeDisk(t, dir, "ext.txt", "e2\n")

	// Turn 3 (dropped, no end checkpoint): creates created.txt, deletes del.txt.
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t3", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "created.txt", "c1\nc2\n")
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}

	mgr.OnTurnEnd("workspaces/w1", dir)
	drain()

	// History compares the actual endpoints. The live disk is only an
	// endpoint for the restore preview below.
	history, err := mgr.TurnChanges(ctx, "s1", "t2", "mod.txt")
	if err != nil || history.GetFile().GetBaseText() != "m1\n" || history.GetFile().GetText() != "m1\nm2\n" {
		t.Fatalf("turn 2 history %v: %v", history, err)
	}
	history, err = mgr.TurnChanges(ctx, "s1", "t3", "")
	if err != nil || history.GetUnavailableReason() == "" {
		t.Fatalf("missing end checkpoint %v: %v", history, err)
	}

	prev, err := mgr.PreviewRestore(ctx, "workspaces/w1", dir, "s1", []string{"t2", "t3"})
	if err != nil {
		t.Fatal(err)
	}
	if prev.Availability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE {
		t.Fatalf("availability = %v (%q), want AVAILABLE", prev.Availability, prev.Reason)
	}
	if len(prev.Files) != 3 {
		t.Fatalf("preview files = %v, want 3", prev.Files)
	}
	byPath := make(map[string]*nodev1.ReviewFile, len(prev.Files))
	for _, f := range prev.Files {
		byPath[f.Path] = f
	}
	if f := byPath["created.txt"]; f == nil || f.Kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE || f.Removed != 2 {
		t.Errorf("created.txt = %v", f)
	}
	if f := byPath["del.txt"]; f == nil || f.Kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD || f.Added != 1 {
		t.Errorf("del.txt = %v", f)
	}
	if f := byPath["mod.txt"]; f == nil || f.Kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE || f.Removed != 1 {
		t.Errorf("mod.txt = %v", f)
	}

	if err := mgr.RestoreTurns(ctx, "workspaces/w1", dir, "s1", []string{"t2", "t3"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := readDiskText(t, dir, "mod.txt"); !ok || got != "m1\n" {
		t.Errorf("mod.txt = %q (%v)", got, ok)
	}
	if got, ok := readDiskText(t, dir, "del.txt"); !ok || got != "d1\n" {
		t.Errorf("del.txt = %q (%v)", got, ok)
	}
	if _, ok := readDiskText(t, dir, "created.txt"); ok {
		t.Errorf("created.txt still exists")
	}
	if got, ok := readDiskText(t, dir, "keep.txt"); !ok || got != "k2\n" {
		t.Errorf("keep.txt = %q (%v), want k2", got, ok)
	}
	if got, ok := readDiskText(t, dir, "ext.txt"); !ok || got != "e2\n" {
		t.Errorf("ext.txt = %q (%v), want e2", got, ok)
	}
	if head := gitT(t, dir, "rev-parse", "HEAD"); head != headAfterT2 {
		t.Errorf("HEAD moved from %s to %s", headAfterT2, head)
	}

	evs := drain()
	if len(evs) == 0 || evs[len(evs)-1].Workspace != "workspaces/w1" {
		t.Fatalf("expected ReviewChanged for workspaces/w1, got %v", evs)
	}

	// Disk now matches target: preview lists no files.
	after, err := mgr.PreviewRestore(ctx, "workspaces/w1", dir, "s1", []string{"t2", "t3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Files) != 0 {
		t.Fatalf("after restore preview files = %v, want empty", after.Files)
	}
}

// Scenario 2: non-git restore, TOO_LARGE past snapshot limits, and UNAVAILABLE
// when a git checkpoint's commit has been pruned.
func TestCheckpointNonGitTooLargeAndMissingCommit(t *testing.T) {
	ctx := context.Background()

	// Non-git restore.
	dir := t.TempDir()
	writeDisk(t, dir, "a.txt", "a1\n")
	writeDisk(t, dir, "del.txt", "d1\n")
	writeDisk(t, dir, "ext.txt", "e1\n")
	mgr, _ := openManager(t)

	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t1", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "a.txt", "a2\n")
	writeDisk(t, dir, "new.txt", "n1\n")
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t1", true); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "ext.txt", "e2\n")

	if err := mgr.RestoreTurns(ctx, "workspaces/w1", dir, "s1", []string{"t1"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := readDiskText(t, dir, "a.txt"); !ok || got != "a1\n" {
		t.Errorf("a.txt = %q (%v)", got, ok)
	}
	if got, ok := readDiskText(t, dir, "del.txt"); !ok || got != "d1\n" {
		t.Errorf("del.txt = %q (%v)", got, ok)
	}
	if _, ok := readDiskText(t, dir, "new.txt"); ok {
		t.Errorf("new.txt still exists")
	}
	if got, ok := readDiskText(t, dir, "ext.txt"); !ok || got != "e2\n" {
		t.Errorf("ext.txt = %q (%v)", got, ok)
	}

	// Non-git exceeding snapshot limits -> TOO_LARGE.
	prevMax := maxSnapshotFiles
	maxSnapshotFiles = 2
	t.Cleanup(func() { maxSnapshotFiles = prevMax })

	bigDir := t.TempDir()
	writeDisk(t, bigDir, "f1.txt", "1")
	writeDisk(t, bigDir, "f2.txt", "2")
	writeDisk(t, bigDir, "f3.txt", "3")
	if err := mgr.Checkpoint(ctx, "workspaces/w2", bigDir, "s2", "t1", false); err != nil {
		t.Fatal(err)
	}
	prev, err := mgr.PreviewRestore(ctx, "workspaces/w2", bigDir, "s2", []string{"t1"})
	if err != nil {
		t.Fatal(err)
	}
	if prev.Availability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_TOO_LARGE || prev.Reason == "" {
		t.Fatalf("bigDir preview = %+v, want TOO_LARGE with reason", prev)
	}
	if err := mgr.RestoreTurns(ctx, "workspaces/w2", bigDir, "s2", []string{"t1"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("bigDir RestoreTurns err = %v, want FailedPrecondition", err)
	}

	// Pruned git commit -> UNAVAILABLE.
	repo := gitRepo(t, map[string]string{"x.txt": "v0\n"})
	writeDisk(t, repo, "x.txt", "v1\n")
	gitT(t, repo, "commit", "-qam", "c1")
	if err := mgr.Checkpoint(ctx, "workspaces/w3", repo, "s3", "t1", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, repo, "x.txt", "v2\n")
	if err := mgr.Checkpoint(ctx, "workspaces/w3", repo, "s3", "t1", true); err != nil {
		t.Fatal(err)
	}
	gitT(t, repo, "reset", "-q", "--hard", "HEAD~1")
	gitT(t, repo, "reflog", "expire", "--expire=now", "--all")
	gitT(t, repo, "gc", "-q", "--prune=now")

	prev, err = mgr.PreviewRestore(ctx, "workspaces/w3", repo, "s3", []string{"t1"})
	if err != nil {
		t.Fatal(err)
	}
	if prev.Availability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE || prev.Reason == "" {
		t.Fatalf("pruned preview = %+v, want UNAVAILABLE with reason", prev)
	}
	if err := mgr.RestoreTurns(ctx, "workspaces/w3", repo, "s3", []string{"t1"}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("pruned RestoreTurns err = %v, want FailedPrecondition", err)
	}
}

// Scenario 3: worktree session (workspace == "") restores its files without
// emitting ReviewChanged or creating a review baseline.
func TestCheckpointWorktreeIsolatedFromReview(t *testing.T) {
	ctx := context.Background()
	repo := gitRepo(t, map[string]string{"a.txt": "orig\n"})
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, repo, "worktree", "add", "-q", "-b", "wt-branch", wt)

	mgr, st, drain := openManagerWithEvents(t)
	if _, err := mgr.GetReview(ctx, "workspaces/w1", repo); err != nil {
		t.Fatal(err)
	}
	drain()

	if err := mgr.Checkpoint(ctx, "", wt, "s1", "t1", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, wt, "a.txt", "edited\n")
	writeDisk(t, wt, "added.txt", "new\n")
	if err := mgr.Checkpoint(ctx, "", wt, "s1", "t1", true); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RestoreTurns(ctx, "", wt, "s1", []string{"t1"}); err != nil {
		t.Fatal(err)
	}

	if got, ok := readDiskText(t, wt, "a.txt"); !ok || got != "orig\n" {
		t.Errorf("wt a.txt = %q (%v)", got, ok)
	}
	if _, ok := readDiskText(t, wt, "added.txt"); ok {
		t.Errorf("wt added.txt still exists")
	}
	if evs := drain(); len(evs) != 0 {
		t.Fatalf("unexpected ReviewChanged for worktree: %v", evs)
	}
	if _, ok, err := st.ReviewBaseline(filepath.ToSlash(filepath.Clean(wt))); err != nil || ok {
		t.Fatalf("worktree review baseline exists = %v (err=%v), want none", ok, err)
	}
}

// Scenario 4: SweepBlobs removes old orphan blobs and stale temp files while
// keeping blobs referenced by review baselines or checkpoints, recent blobs,
// and blobs whose mtime was refreshed by put.
func TestSweepBlobs(t *testing.T) {
	ctx := context.Background()
	dir := gitRepo(t, map[string]string{"base.txt": "committed\n"})
	writeDisk(t, dir, "base.txt", "baseline-override\n")

	mgr, _ := openManager(t)
	if _, err := mgr.GetReview(ctx, "workspaces/w1", dir); err != nil {
		t.Fatal(err)
	}

	writeDisk(t, dir, "cp.txt", "checkpoint-referenced\n")
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t1", false); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "orphan.txt", "checkpoint-dropped\n")
	if err := mgr.Checkpoint(ctx, "workspaces/w1", dir, "s1", "t2", false); err != nil {
		t.Fatal(err)
	}
	if err := mgr.DropCheckpoints("s1", []string{"t2"}); err != nil {
		t.Fatal(err)
	}

	baseSHA, err := mgr.blobs.put([]byte("baseline-override\n"))
	if err != nil {
		t.Fatal(err)
	}
	cpSHA, err := mgr.blobs.put([]byte("checkpoint-referenced\n"))
	if err != nil {
		t.Fatal(err)
	}
	orphanSHA, err := mgr.blobs.put([]byte("checkpoint-dropped\n"))
	if err != nil {
		t.Fatal(err)
	}
	refreshedSHA, err := mgr.blobs.put([]byte("refreshed-orphan\n"))
	if err != nil {
		t.Fatal(err)
	}
	recentSHA, err := mgr.blobs.put([]byte("recent-unreferenced\n"))
	if err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-20 * time.Minute)
	for _, sha := range []string{baseSHA, cpSHA, orphanSHA, refreshedSHA} {
		if err := os.Chtimes(mgr.blobs.path(sha), old, old); err != nil {
			t.Fatal(err)
		}
	}
	// Re-putting refreshedSHA refreshes its mtime so it survives sweep.
	if _, err := mgr.blobs.put([]byte("refreshed-orphan\n")); err != nil {
		t.Fatal(err)
	}

	// Stale leftover temp file in a shard dir.
	staleTmp := filepath.Join(filepath.Dir(mgr.blobs.path(orphanSHA)), ".tmp-stale")
	if err := os.WriteFile(staleTmp, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(staleTmp, old, old); err != nil {
		t.Fatal(err)
	}

	if err := mgr.SweepBlobs(time.Now().Add(-10 * time.Minute)); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(mgr.blobs.path(orphanSHA)); !os.IsNotExist(err) {
		t.Errorf("orphan blob still exists: err=%v", err)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Errorf("stale temp file still exists: err=%v", err)
	}
	for name, sha := range map[string]string{
		"baseline":   baseSHA,
		"checkpoint": cpSHA,
		"refreshed":  refreshedSHA,
		"recent":     recentSHA,
	} {
		if _, err := os.Stat(mgr.blobs.path(sha)); err != nil {
			t.Errorf("%s blob missing after sweep: %v", name, err)
		}
	}
}
