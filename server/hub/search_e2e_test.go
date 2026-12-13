package hub_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestStreamSearchContentThroughHub streams a content search through the hub:
// the matches arrive in batches in path order, up to 20000 of them when the
// request names no limit, with the last message telling that more exist.
func TestStreamSearchContentThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))

	dir := t.TempDir()
	for name, content := range map[string]string{
		"a.txt":     "needle one\n",
		"z/many.go": strings.Repeat("needle\n", 20_001),
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	api := th.client("/nodes/" + th.local)
	created, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := nodev1connect.NewFileServiceClient(api).StreamSearchContent(th.ctx, &nodev1.StreamSearchContentRequest{
		Search: &nodev1.SearchContentRequest{Workspace: created.Workspace.Name, Query: "needle"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var paths []string
	matches, messages := 0, 0
	truncated := false
	for {
		msg, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		messages++
		truncated = msg.Truncated
		for _, g := range msg.Files {
			paths = append(paths, g.Path)
			for _, m := range g.Matches {
				matches += len(m.Ranges)
			}
		}
	}
	if len(paths) != 2 || paths[0] != "a.txt" || paths[1] != "z/many.go" || matches != 20_000 || !truncated || messages < 2 {
		t.Errorf("paths %v, %d matches in %d messages, truncated %v", paths, matches, messages, truncated)
	}
}
