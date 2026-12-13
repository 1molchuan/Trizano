package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/store"
)

// discardTree is a repository with a workspace on it and the files the
// backup tests discard.
func discardTree(t *testing.T) (svc gitService, ws, root string) {
	t.Helper()
	n := openGitTestNode(t)
	root = initGitRepo(t, filepath.Join(t.TempDir(), "repo"))
	if err := os.WriteFile(filepath.Join(root, "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "script")
	w, err := n.workspaces.create(root, "")
	if err != nil {
		t.Fatal(err)
	}
	return gitService{n: n}, w.Name, root
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDiscardBackupRestoresModifiedDeletedAndUntracked(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	writeFile(t, filepath.Join(root, "a.txt"), "mine\n", 0o644)
	if err := os.Remove(filepath.Join(root, "run.sh")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "tool.sh"), "#!/bin/sh\necho hi\n", 0o755)
	writeFile(t, filepath.Join(root, "newdir", "x.txt"), "x\n", 0o644)
	writeFile(t, filepath.Join(root, "newdir", "sub", "y.txt"), "y\n", 0o600)
	if err := os.Symlink("a.txt", filepath.Join(root, "newlink")); err != nil {
		t.Fatal(err)
	}

	res, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"a.txt", "run.sh", "tool.sh", "newdir", "newlink"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Backup.GetFiles() != 6 || len(res.Backup.Unbacked) != 0 {
		t.Fatalf("backup = %v, want 6 files", res.Backup)
	}
	if readText(t, filepath.Join(root, "a.txt")) != "hello\n" {
		t.Fatal("a.txt was not discarded")
	}
	for _, gone := range []string{"tool.sh", "newdir", "newlink"} {
		if _, err := os.Lstat(filepath.Join(root, gone)); err == nil {
			t.Fatalf("%s is still there", gone)
		}
	}

	list, err := svc.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: ws})
	if err != nil || len(list.Backups) != 1 || list.Backups[0].Id != res.Backup.Id {
		t.Fatalf("list = %v, %v", list, err)
	}
	changes := map[string]nodev1.GitChange{}
	for _, f := range list.Backups[0].Files {
		changes[f.Path] = f.Change
	}
	if changes["a.txt"] != nodev1.GitChange_GIT_CHANGE_MODIFIED || changes["run.sh"] != nodev1.GitChange_GIT_CHANGE_DELETED || changes["tool.sh"] != nodev1.GitChange_GIT_CHANGE_ADDED {
		t.Fatalf("changes = %v", changes)
	}

	back, err := svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: res.Backup.Id})
	if err != nil || len(back.Restored) != 6 || len(back.Skipped) != 0 {
		t.Fatalf("restore = %v, %v", back, err)
	}
	if readText(t, filepath.Join(root, "a.txt")) != "mine\n" {
		t.Error("a.txt is not what it was")
	}
	if _, err := os.Lstat(filepath.Join(root, "run.sh")); err == nil {
		t.Error("run.sh was deleted before the discard and is back")
	}
	for path, want := range map[string]struct {
		text string
		mode os.FileMode
	}{"tool.sh": {"#!/bin/sh\necho hi\n", 0o755}, "newdir/x.txt": {"x\n", 0o644}, "newdir/sub/y.txt": {"y\n", 0o600}} {
		p := filepath.Join(root, path)
		info, err := os.Stat(p)
		if err != nil || readText(t, p) != want.text || info.Mode().Perm() != want.mode {
			t.Errorf("%s: %v, %v", path, info, err)
		}
	}
	if target, err := os.Readlink(filepath.Join(root, "newlink")); err != nil || target != "a.txt" {
		t.Errorf("newlink = %q, %v", target, err)
	}
}

func TestDiscardBackupSkipsFilesChangedSince(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	writeFile(t, filepath.Join(root, "a.txt"), "mine\n", 0o644)
	writeFile(t, filepath.Join(root, "new.txt"), "new\n", 0o644)
	writeFile(t, filepath.Join(root, "other.txt"), "other\n", 0o644)
	res, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"a.txt", "new.txt", "other.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "newer\n", 0o644)
	writeFile(t, filepath.Join(root, "new.txt"), "again\n", 0o644)

	back, err := svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: res.Backup.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Restored) != 1 || back.Restored[0] != "other.txt" || len(back.Skipped) != 2 || back.Skipped[0].Path != "a.txt" || back.Skipped[0].Reason == "" {
		t.Fatalf("restore = %v", back)
	}
	if readText(t, filepath.Join(root, "a.txt")) != "newer\n" || readText(t, filepath.Join(root, "new.txt")) != "again\n" || readText(t, filepath.Join(root, "other.txt")) != "other\n" {
		t.Error("a file changed since was overwritten, or one untouched was not restored")
	}

	// Only the paths asked for.
	res, err = svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"a.txt", "other.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	back, err = svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: res.Backup.Id, Paths: []string{"other.txt"}})
	if err != nil || len(back.Restored) != 1 || readText(t, filepath.Join(root, "a.txt")) != "hello\n" {
		t.Fatalf("restore = %v, %v", back, err)
	}
}

func TestDiscardBackupLeavesOutFilesOverTenMiB(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	writeFile(t, filepath.Join(root, "big.bin"), strings.Repeat("x", 10<<20+1), 0o644)
	writeFile(t, filepath.Join(root, "small.txt"), "s\n", 0o644)
	res, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"big.bin", "small.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Backup.Files != 1 || len(res.Backup.Unbacked) != 1 || res.Backup.Unbacked[0].Path != "big.bin" || res.Backup.Unbacked[0].Reason == "" {
		t.Fatalf("backup = %v", res.Backup)
	}
	if _, err := os.Stat(filepath.Join(root, "big.bin")); err == nil {
		t.Error("big.bin was not discarded")
	}
}

func TestDiscardBackupOffKeepsNothing(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	if _, err := svc.n.UpdateSettings(ctx, &nodev1.NodeSettings{DiscardBackupDays: proto.Int32(0)}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "mine\n", 0o644)
	res, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"a.txt"}})
	if err != nil || res.Backup != nil {
		t.Fatalf("backup = %v, %v", res.Backup, err)
	}
	if list, err := svc.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: ws}); err != nil || len(list.Backups) != 0 {
		t.Fatalf("list = %v, %v", list, err)
	}
}

func TestDiscardBackupExpiresWithItsBlobs(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	n := svc.n
	writeFile(t, filepath.Join(root, "a.txt"), "mine\n", 0o644)
	live, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Paths: []string{"a.txt"}})
	if err != nil {
		t.Fatal(err)
	}

	sha, err := n.review.PutBlob([]byte("old work\n"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := n.store.PutDiscardBackup(&store.DiscardBackup{
		ID: "old", Workspace: ws, Time: now.AddDate(0, 0, -8), Expire: now.AddDate(0, 0, -1),
		Files: []store.DiscardBackupFile{{Path: "gone.txt", Existed: true, Mode: 0o644, BlobSHA: sha}},
	}); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: ws}); len(list.Backups) != 1 {
		t.Fatalf("an expired backup is listed: %v", list)
	}
	if _, err := svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: "old"}); err == nil {
		t.Fatal("an expired backup was restored")
	}

	if err := n.review.SweepBlobs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := n.review.Blob(sha); err == nil {
		t.Error("the blob of an expired backup is still stored")
	}
	if b, _ := n.store.DiscardBackup(live.Backup.Id); b == nil {
		t.Fatal("the live backup was swept")
	}
	back, err := svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: live.Backup.Id})
	if err != nil || len(back.Restored) != 1 || readText(t, filepath.Join(root, "a.txt")) != "mine\n" {
		t.Fatalf("restore after the sweep = %v, %v", back, err)
	}
}

func TestDiscardBackupInLinkedWorktree(t *testing.T) {
	ctx := t.Context()
	svc, ws, root := discardTree(t)
	linked := filepath.ToSlash(filepath.Join(filepath.Dir(root), "wt-linked"))
	runGit(t, root, "worktree", "add", "-q", "-b", "feat", linked)
	writeFile(t, filepath.Join(linked, "a.txt"), "in the worktree\n", 0o644)
	writeFile(t, filepath.Join(linked, "fresh.txt"), "fresh\n", 0o644)

	res, err := svc.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: ws, Worktree: linked, Paths: []string{"a.txt", "fresh.txt"}})
	if err != nil || res.Backup.GetFiles() != 2 {
		t.Fatalf("discard = %v, %v", res, err)
	}
	if list, _ := svc.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: ws}); len(list.Backups) != 0 {
		t.Errorf("the worktree's backup is listed for the workspace: %v", list)
	}
	list, err := svc.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: ws, Worktree: linked})
	if err != nil || len(list.Backups) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if _, err := svc.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: res.Backup.Id}); err != nil {
		t.Fatal(err)
	}
	if readText(t, filepath.Join(linked, "a.txt")) != "in the worktree\n" || readText(t, filepath.Join(linked, "fresh.txt")) != "fresh\n" {
		t.Error("the worktree's files are not back")
	}
}
