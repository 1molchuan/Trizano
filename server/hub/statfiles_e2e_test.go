package hub_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestStatFilesThroughHub checks files shown against the disk the way a
// client does: one as it read it, one changed since and one gone.
func TestStatFilesThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	dir := t.TempDir()
	sha := func(text string) string { sum := sha256.Sum256([]byte(text)); return hex.EncodeToString(sum[:]) }
	for name, text := range map[string]string{"a.txt": "a\n", "b.txt": "b\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	api := th.client("/nodes/" + th.local)
	created, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b, changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := nodev1connect.NewFileServiceClient(api).StatFiles(th.ctx, &nodev1.StatFilesRequest{Workspace: created.Workspace.Name, Files: []*nodev1.FileStamp{
		{Path: "a.txt", Sha256: sha("a\n")}, {Path: "b.txt", Sha256: sha("b\n")}, {Path: "c.txt", Sha256: sha("c\n")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := res.Files
	if len(f) != 3 || !f[0].Exists || f[0].Sha256 != sha("a\n") || !f[1].Exists || f[1].Sha256 != sha("b, changed\n") || f[2].Exists || f[2].Sha256 != "" {
		t.Errorf("StatFiles %v", f)
	}
}
