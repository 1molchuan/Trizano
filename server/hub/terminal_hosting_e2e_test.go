package hub_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestTerminalTitleAndRemotesThroughHub runs a shell in a subdirectory of a
// workspace whose program sets a title, and reads the workspace's remotes.
func TestTerminalTitleAndRemotesThroughHub(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	api := th.client("/nodes/" + th.local)

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"remote", "add", "origin", "https://github.com/acme/app.git"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}

	hosting, err := nodev1connect.NewGitServiceClient(api).GetGitHosting(th.ctx, &nodev1.GetGitHostingRequest{Workspace: ws.Workspace.Name})
	if err != nil {
		t.Fatal(err)
	}
	if len(hosting.HeadSha) != 40 || len(hosting.Remotes) != 1 || hosting.Remotes[0].Name != "origin" || hosting.Remotes[0].Url != "https://github.com/acme/app.git" {
		t.Errorf("hosting = %v", hosting)
	}

	terminals := nodev1connect.NewTerminalServiceClient(api)
	for name, req := range map[string]*nodev1.CreateTerminalRequest{
		"outside":  {Workspace: ws.Workspace.Name, Directory: "../elsewhere"},
		"missing":  {Workspace: ws.Workspace.Name, Directory: "nowhere"},
		"a file":   {Workspace: ws.Workspace.Name, Directory: "f.txt"},
		"a script": {Workspace: ws.Workspace.Name, Directory: "sub", Script: "s"},
	} {
		if _, err := terminals.CreateTerminal(th.ctx, req); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("directory %s: %v", name, err)
		}
	}
	// The shell starts in the directory; the program titles the terminal with
	// where it is.
	if _, err := terminals.CreateTerminal(th.ctx, &nodev1.CreateTerminalRequest{
		Workspace: ws.Workspace.Name, Directory: "sub/deep", Size: &nodev1.TerminalSize{Cols: 80, Rows: 24},
		Command: `printf '\033]0;at-%s\007' "$(basename "$PWD")"`,
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "the program's title", func(ev *hubv1.Event) bool {
		return ev.GetNodeEvent().GetEvent().GetTerminal().GetTerminal().GetProgramTitle() == "at-deep"
	})
}
