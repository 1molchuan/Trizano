package hub_test

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
)

// TestFilesThroughHub reads a workspace's files and git state the way the
// web client does, and its bytes the way an <img> does.
func TestFilesThroughHub(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))

	dir := t.TempDir()
	for name, content := range map[string]string{
		"README.md":  "# hello\n",
		"docs/a.png": "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"page.html":  "<script>alert(1)</script>",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "first"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	api := th.client("/nodes/local")
	created, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	workspace := created.Workspace.Name
	fileClient := nodev1connect.NewFileServiceClient(api)
	gitClient := nodev1connect.NewGitServiceClient(api)

	list, err := fileClient.ListDirectory(th.ctx, &nodev1.ListDirectoryRequest{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if e := list.Entries; len(e) != 4 || e[0].Path != ".git" || !e[0].Ignored || e[1].Path != "docs" || !e[1].Directory {
		t.Errorf("entries %v", e)
	}
	read, err := fileClient.ReadFile(th.ctx, &nodev1.ReadFileRequest{Workspace: workspace, Path: filepath.Join(dir, "README.md")})
	if err != nil {
		t.Fatal(err)
	}
	if read.Text != "# hello\nworld\n" || read.File.Path != "README.md" || read.Binary {
		t.Errorf("ReadFile %v", read)
	}
	if _, err := fileClient.ReadFile(th.ctx, &nodev1.ReadFileRequest{Workspace: workspace, Path: "../outside"}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("ReadFile outside the workspace: %v", err)
	}
	status, err := gitClient.GetGitStatus(th.ctx, &nodev1.GetGitStatusRequest{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if st := status.Status; !st.Repository || st.Branch != "main" || len(st.Files) != 1 || st.Files[0].Path != "README.md" || st.Insertions != 1 {
		t.Errorf("status %v", st)
	}

	t.Run("raw bytes", func(t *testing.T) {
		rawURL := th.url + "/nodes/local/raw?" + url.Values{"workspace": {workspace}, "path": {"docs/a.png"}}.Encode()
		get := func(header http.Header) *http.Response {
			t.Helper()
			req, err := http.NewRequest("GET", rawURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header = header
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode == http.StatusOK && len(body) != 16 {
				t.Errorf("%d bytes", len(body))
			}
			return res
		}
		if res := get(http.Header{}); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("signed out: %d", res.StatusCode)
		}
		for name, header := range map[string]http.Header{
			"bearer": {"Authorization": {"Bearer " + th.token}},
			"cookie": {"Cookie": {"molchuan_session=" + th.token}},
		} {
			res := get(header)
			if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" ||
				res.Header.Get("Content-Disposition") != "inline; filename*=UTF-8''a.png" ||
				res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("ETag") == "" {
				t.Errorf("%s: %d %v", name, res.StatusCode, res.Header)
			}
		}
	})

	t.Run("no branch switch while a session works", func(t *testing.T) {
		sessions := nodev1connect.NewSessionServiceClient(api)
		created, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{Workspace: workspace, Agent: "claude", Text: "please run it"})
		if err != nil {
			t.Fatal(err)
		}
		name := created.Session.Name
		var promptID string
		waitFor(t, th.events, "pending prompt", func(ev *hubv1.Event) bool {
			for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
				if it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
					promptID = it.Id
					return true
				}
			}
			return false
		})
		_, err = gitClient.SwitchBranch(th.ctx, &nodev1.SwitchBranchRequest{Workspace: workspace, Branch: "feature", Create: true})
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("switching while the agent works: %v", err)
		}
		// Nor from another workspace in the same work tree.
		docs, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: filepath.Join(dir, "docs")})
		if err != nil {
			t.Fatal(err)
		}
		_, err = gitClient.SwitchBranch(th.ctx, &nodev1.SwitchBranchRequest{Workspace: docs.Workspace.Name, Branch: "feature", Create: true})
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("switching another workspace of the work tree while the agent works: %v", err)
		}
		if _, err := sessions.AnswerPrompt(th.ctx, &nodev1.AnswerPromptRequest{Session: name, Item: promptID, Option: "allow"}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, th.events, "turn end", turnEnded(name))
		waitFor(t, th.events, "idle session", sessionIdle(name))
		switched, err := gitClient.SwitchBranch(th.ctx, &nodev1.SwitchBranchRequest{Workspace: workspace, Branch: "feature", Create: true})
		if err != nil || switched.Status.Branch != "feature" {
			t.Errorf("switching once idle: %v, %v", switched, err)
		}
	})
}
