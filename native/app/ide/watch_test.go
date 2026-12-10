package ide

import (
	"context"
	"slices"
	"testing"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/fixture"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const trizanoName = "workspaces/trizano"

// TestAgentToolCallRefreshesWhatItChanged: as an agent's tool call that
// changed files ends, the file shown it changed is read again and the open
// folder it added a file to is listed again; the open file not shown, the
// file not open and the folders it left as they were are not asked about.
func TestAgentToolCallRefreshesWhatItChanged(t *testing.T) {
	// Tall enough for the tree's rows of both open folders.
	r := newRig(t, 1400, 1800)
	r.openProject()
	r.ps.ShowFile(trizanoWs, "src/long.go", 0)
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	filespane.For(r.m).Reveal(trizanoWs, "docs", true)
	r.settle()
	r.has("guide.md", true)
	fixture.SetFile(r.act, "mac-mini", trizanoName, "src/main.go", "package main\n\n// changed\n")
	fixture.SetFile(r.act, "mac-mini", trizanoName, "src/long.go", "package main\n")
	fixture.SetFile(r.act, "mac-mini", trizanoName, "src/added.go", "package main\n")
	fixture.SetFile(r.act, "mac-mini", trizanoName, "docs/guide.md", "# changed\n")
	fixture.ClearFileCalls(r.act)
	changes := []*nodev1.FileChange{
		{Path: "/Users/me/trizano/src/main.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE},
		{Path: "src/long.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE},
		{Path: "src/added.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD},
		{Path: "docs/guide.md", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE},
	}
	tool := func(status nodev1.ToolStatus) *nodev1.Event {
		return &nodev1.Event{Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{Session: "sessions/s1", Upsert: []*nodev1.Item{{Id: "edit-1",
			Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Title: "Edit", Status: status, Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: changes}}}}}}}}}
	}
	fixture.Emit(r.act, "mac-mini", tool(nodev1.ToolStatus_TOOL_STATUS_RUNNING))
	r.settle()
	if c := fixture.FileCalls(r.act); len(c) != 0 {
		t.Fatalf("asked while the tool runs: %q", c)
	}
	fixture.Emit(r.act, "mac-mini", tool(nodev1.ToolStatus_TOOL_STATUS_COMPLETED))
	r.settle()
	c := fixture.FileCalls(r.act)
	slices.Sort(c)
	if !slices.Equal(c, []string{"ListDirectory src", "ReadFile src/main.go"}) {
		t.Fatalf("asked %q", c)
	}
	if got, _ := editor.For(r.m).Text(trizanoWs, "src/main.go"); got != "package main\n\n// changed\n" {
		t.Fatalf("the file shown is %q", got)
	}
	r.has("added.go", true)
	// The same call told again asks nothing more.
	fixture.ClearFileCalls(r.act)
	fixture.Emit(r.act, "mac-mini", tool(nodev1.ToolStatus_TOOL_STATUS_COMPLETED))
	r.settle()
	if c := fixture.FileCalls(r.act); len(c) != 0 {
		t.Fatalf("asked again: %q", c)
	}
}

// TestCheckRefreshesBranchCountAndMarks: a file shown again found changed on
// disk, as after a branch switched in a terminal, has the branch, the count
// of source control and the file's marks fetched again.
func TestCheckRefreshesBranchCountAndMarks(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	r.ps.ShowFile(trizanoWs, "src/long.go", 0)
	r.settle()
	if !r.tt.HasExactText("feat/native") || !r.tt.HasExactText("6") {
		t.Fatalf("branch and count: %q", r.tt.Texts())
	}
	// Outside the window: a branch switched, a change discarded, the file
	// changed.
	ctx := context.Background()
	g := r.act.Node("mac-mini").Git
	if _, err := g.SwitchBranch(ctx, &nodev1.SwitchBranchRequest{Workspace: trizanoName, Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: trizanoName, Paths: []string{"notes.txt"}}); err != nil {
		t.Fatal(err)
	}
	fixture.SetFile(r.act, "mac-mini", trizanoName, "src/main.go", "package main\n\n// on main\n")
	reads, _ := fixture.GitRequests(r.act)
	r.ps.SelectFile(trizanoWs, "src/main.go")
	r.settle()
	if got, _ := editor.For(r.m).Text(trizanoWs, "src/main.go"); got != "package main\n\n// on main\n" {
		t.Fatalf("the file shown is %q", got)
	}
	if !r.tt.HasExactText("main") || r.tt.HasExactText("feat/native") || !r.tt.HasExactText("5") {
		t.Fatalf("branch and count not fetched again: %q", r.tt.Texts())
	}
	if now, _ := fixture.GitRequests(r.act); now <= reads {
		t.Fatal("the marks were not read again")
	}
}

// TestBackToTheEditorFromTheTerminalChecks: the keyboard going from the
// terminal panel back to the editor checks the files shown, once.
func TestBackToTheEditorFromTheTerminalChecks(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	// The explorer's row of the file has the editor's label too.
	r.lay.Sidebar.Set(false)
	r.lay.Panel.Set(true)
	r.settle()
	focus := func(label string) {
		t.Helper()
		if err := r.tt.Focus(label); err != nil {
			t.Fatalf("%v: %q", err, r.tt.Texts())
		}
		r.settle()
	}
	focus("收起面板")
	fixture.ClearFileCalls(r.act)
	focus("src/main.go")
	if c := fixture.FileCalls(r.act); !slices.Equal(c, []string{"StatFiles src/main.go"}) {
		t.Fatalf("asked %q", c)
	}
}
