package node

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func fileOpsNode(t *testing.T, dir string) (*Node, fileService, string) {
	t.Helper()
	n := openGitTestNode(t)
	ws, err := n.workspaces.create(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return n, fileService{n: n}, ws.Name
}

func putFile(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func present(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
	return err == nil
}

// pending lists what awaits review in the workspace, as "path:kind".
func pending(t *testing.T, s fileService, ws, dir string) []string {
	t.Helper()
	rev, err := s.n.review.GetReview(t.Context(), ws, dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range rev.Files {
		out = append(out, f.Path+":"+f.Kind.String()[len("FILE_CHANGE_KIND_"):])
	}
	return out
}

func TestTrashThroughTheNode(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	putFile(t, dir, "a.txt", "hello")
	putFile(t, dir, "d/x", "xx")
	putFile(t, dir, "d/sub/y", "y")
	n, s, ws := fileOpsNode(t, dir)

	del, err := s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{"a.txt", "d"}, Device: "laptop"})
	if err != nil || len(del.Ids) != 2 || present(dir, "a.txt") || present(dir, "d") {
		t.Fatalf("DeleteFiles: %v, %v", del, err)
	}
	list, err := s.ListTrash(ctx, &nodev1.ListTrashRequest{Workspace: ws})
	if err != nil || len(list.Entries) != 2 || list.TotalSize != 8 || list.RetentionDays != 7 {
		t.Fatalf("ListTrash: %v, %v", list, err)
	}
	for _, e := range list.Entries {
		switch e.Path {
		case "d":
			if !e.Directory || e.Items != 3 || e.Size != 3 || e.Device != "laptop" || e.Id != del.Ids[1] {
				t.Errorf("entry d: %v", e)
			}
		case "a.txt":
			if e.Directory || e.Size != 5 {
				t.Errorf("entry a.txt: %v", e)
			}
		default:
			t.Errorf("entry %v", e)
		}
	}
	if other, _ := s.ListTrash(ctx, &nodev1.ListTrashRequest{Workspace: "elsewhere"}); len(other.Entries) != 0 {
		t.Error("another workspace sees this trash")
	}

	// A taken place is skipped and said so, and the entry stays.
	putFile(t, dir, "a.txt", "new")
	res, err := s.RestoreFiles(ctx, &nodev1.RestoreFilesRequest{Ids: del.Ids})
	if err != nil || len(res.Restored) != 1 || res.Restored[0].Path != "d" || len(res.Skipped) != 1 || res.Skipped[0].Path != "a.txt" || res.Skipped[0].Reason == "" {
		t.Fatalf("RestoreFiles: %v, %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "new" || !present(dir, "d/sub/y") {
		t.Error("restore overwrote, or lost the directory")
	}
	if list, _ = s.ListTrash(ctx, &nodev1.ListTrashRequest{Workspace: ws}); len(list.Entries) != 1 || list.TotalSize != 5 {
		t.Fatalf("ListTrash after restore: %v", list)
	}

	// Its time up, it goes; before that it stays.
	if err := n.sweepTrash(time.Now().Add(6 * 24 * time.Hour)); err != nil || len(n.mustTrash(t, ws)) != 1 {
		t.Fatalf("sweep before the time is up: %v", err)
	}
	three := int32(3)
	n.settings.current = &nodev1.NodeSettings{TrashRetentionDays: &three}
	if err := n.sweepTrash(time.Now().Add(4 * 24 * time.Hour)); err != nil || len(n.mustTrash(t, ws)) != 0 {
		t.Fatalf("sweep after: %v", err)
	}
	if _, err := os.Stat(filepath.Join(n.layout.Trash(), list.Entries[0].Id)); !os.IsNotExist(err) {
		t.Errorf("the entry's files stay: %v", err)
	}

	// Emptied, by id or whole.
	del, _ = s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{"a.txt", "d/x"}})
	if e, err := s.EmptyTrash(ctx, &nodev1.EmptyTrashRequest{Workspace: ws, Ids: del.Ids[:1]}); err != nil || e.Removed != 1 || len(n.mustTrash(t, ws)) != 1 {
		t.Fatalf("EmptyTrash by id: %v, %v", e, err)
	}
	if e, err := s.EmptyTrash(ctx, &nodev1.EmptyTrashRequest{Workspace: ws}); err != nil || e.Removed != 1 || len(n.mustTrash(t, ws)) != 0 {
		t.Fatalf("EmptyTrash: %v, %v", e, err)
	}
	if _, err := s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{""}}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("deleting the workspace: %v", err)
	}
}

func (n *Node) mustTrash(t *testing.T, ws string) []string {
	t.Helper()
	items, err := n.store.TrashItems(ws)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}

func TestCountBeforeDeleting(t *testing.T) {
	dir := t.TempDir()
	putFile(t, dir, "d/x", "x")
	putFile(t, dir, "d/sub/y", "y")
	putFile(t, dir, "f", "f")
	_, s, ws := fileOpsNode(t, dir)
	res, err := s.CountFiles(t.Context(), &nodev1.CountFilesRequest{Workspace: ws, Paths: []string{"d", "f"}})
	if err != nil || res.Items != 3 || res.RetentionDays != 7 {
		t.Fatalf("CountFiles: %v, %v", res, err)
	}
}

func TestRetentionSettingNeedsADay(t *testing.T) {
	n := openGitTestNode(t)
	zero := int32(0)
	if _, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{TrashRetentionDays: &zero}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("0 days: %v", err)
	}
	ten := int32(10)
	if _, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{TrashRetentionDays: &ten}); err != nil || n.trashDays() != 10 {
		t.Errorf("10 days: %v, %d", err, n.trashDays())
	}
}

// What a person does to files is no change for review: it follows the files in
// a git work tree and in a directory without git, and what an agent changed
// and awaits review stays so.
func TestPersonsFileOpsAndReview(t *testing.T) {
	ctx := t.Context()
	dir := initGitRepo(t, filepath.Join(t.TempDir(), "repo"))
	putFile(t, dir, "src/one.go", "one\n")
	putFile(t, dir, "src/two.go", "two\n")
	putFile(t, dir, "src/inner/three.go", "three\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "more")
	_, s, ws := fileOpsNode(t, dir)
	want := func(what string, w ...string) {
		t.Helper()
		if got := pending(t, s, ws, dir); !slices.Equal(got, w) {
			t.Errorf("%s: awaiting review %v, want %v", what, got, w)
		}
	}
	want("at first")

	// A tracked file, renamed, moved, deleted and restored.
	if _, err := s.RenameFile(ctx, &nodev1.RenameFileRequest{Workspace: ws, Path: "src/one.go", NewName: "uno.go"}); err != nil {
		t.Fatal(err)
	}
	want("renamed")
	if _, err := s.MoveFiles(ctx, &nodev1.MoveFilesRequest{Workspace: ws, Paths: []string{"src/uno.go", "src/inner"}, DestDir: ""}); err != nil {
		t.Fatal(err)
	}
	want("moved")
	del, err := s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{"uno.go", "inner"}})
	if err != nil {
		t.Fatal(err)
	}
	want("deleted")
	if res, err := s.RestoreFiles(ctx, &nodev1.RestoreFilesRequest{Ids: del.Ids}); err != nil || len(res.Restored) != 2 {
		t.Fatalf("restore: %v, %v", res, err)
	}
	want("restored")
	if _, err := s.CopyFiles(ctx, &nodev1.CopyFilesRequest{Workspace: ws, Paths: []string{"uno.go", "inner"}, DestDir: "src"}); err != nil {
		t.Fatal(err)
	}
	want("copied")

	// What the agent changed goes with the file it changed, and a deleted one
	// stays deleted.
	putFile(t, dir, "src/two.go", "two, changed\n")
	want("agent edit", "src/two.go:UPDATE")
	if _, err := s.RenameFile(ctx, &nodev1.RenameFileRequest{Workspace: ws, Path: "src/two.go", NewName: "zwei.go"}); err != nil {
		t.Fatal(err)
	}
	want("edited, renamed", "src/zwei.go:UPDATE")
	del, err = s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{"src/zwei.go"}})
	if err != nil {
		t.Fatal(err)
	}
	want("edited, deleted", "src/zwei.go:DELETE")
	if _, err := s.RestoreFiles(ctx, &nodev1.RestoreFilesRequest{Ids: del.Ids}); err != nil {
		t.Fatal(err)
	}
	want("edited, restored", "src/zwei.go:UPDATE")

	// A file the agent made, moved and deleted.
	putFile(t, dir, "new.go", "new\n")
	want("agent made", "new.go:ADD", "src/zwei.go:UPDATE")
	if _, err := s.MoveFiles(ctx, &nodev1.MoveFilesRequest{Workspace: ws, Paths: []string{"new.go"}, DestDir: "src"}); err != nil {
		t.Fatal(err)
	}
	want("made, moved", "src/new.go:ADD", "src/zwei.go:UPDATE")
	if _, err := s.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: ws, Paths: []string{"src/new.go"}}); err != nil {
		t.Fatal(err)
	}
	want("made, deleted", "src/zwei.go:UPDATE")

	// Without git.
	plain := t.TempDir()
	putFile(t, plain, "a.txt", "a\n")
	putFile(t, plain, "d/b.txt", "b\n")
	putFile(t, plain, "e/keep", "k\n")
	ws2, err := s.n.workspaces.create(plain, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.n.review.GetReview(ctx, ws2.Name, plain); err != nil {
		t.Fatal(err)
	}
	putFile(t, plain, "d/b.txt", "b, changed\n")
	for _, op := range []func() error{
		func() error {
			_, err := s.RenameFile(ctx, &nodev1.RenameFileRequest{Workspace: ws2.Name, Path: "a.txt", NewName: "c.txt"})
			return err
		},
		func() error {
			_, err := s.MoveFiles(ctx, &nodev1.MoveFilesRequest{Workspace: ws2.Name, Paths: []string{"d"}, DestDir: "e"})
			return err
		},
		func() error {
			_, err := s.CopyFiles(ctx, &nodev1.CopyFilesRequest{Workspace: ws2.Name, Paths: []string{"c.txt"}, DestDir: ""})
			return err
		},
	} {
		if err := op(); err != nil {
			t.Fatal(err)
		}
	}
	rev, err := s.n.review.GetReview(ctx, ws2.Name, plain)
	if err != nil || len(rev.Files) != 1 || rev.Files[0].Path != "e/d/b.txt" || rev.Files[0].Kind != nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE {
		t.Errorf("without git: %v, %v", rev, err)
	}
}
