package review_test

// The web's review.test.ts, case for case.

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	node      = "mac-mini"
	workspace = "workspaces/trizano"
	// hidden is a workspace no view shows.
	hidden = "workspaces/notes"
)

// window has the reviews of the sample nodes, the workspace trizano's
// watched while watching is on.
func window(t *testing.T) (tt *ui.Tester, act state.Actions, r *review.Reviews, watching *ui.Signal[bool]) {
	tt = ui.NewTester(func() {
		m := state.New()
		act = fixture.NewInstant(m)
		r = review.For(m, act)
		watching = ui.NewSignal(false)
		ui.Show(watching, func() { r.Watch(node, workspace) })
	}, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt, act, r, watching
}

func changed(act state.Actions, ws string, rev uint64, files, added, removed int32) {
	fixture.Emit(act, node, &nodev1.Event{Kind: &nodev1.Event_Review{Review: &nodev1.ReviewChanged{
		Workspace: ws, Rev: rev, Files: files, Added: added, Removed: removed,
	}}})
}

func paths(rv *nodev1.Review) []string {
	var out []string
	for _, f := range rv.GetFiles() {
		out = append(out, f.GetPath())
	}
	return out
}

// TestCountsAndWatchedFiles: ReviewChanged sets the counts and the rev, and
// loads the files only of a watched workspace.
func TestCountsAndWatchedFiles(t *testing.T) {
	tt, act, r, watching := window(t)
	e := r.Of(node, workspace)
	changed(act, workspace, 3, 2, 99, 98)
	if c := e.Counts.Peek(); *c != (review.Counts{Rev: 3, Files: 2, Added: 99, Removed: 98}) || e.Review.Peek() != nil {
		t.Fatalf("counts %+v, review %v", c, e.Review.Peek())
	}
	watching.Set(true)
	tt.Frame()
	if got := paths(e.Review.Peek()); len(got) != 2 || got[0] != "src/feature.go" || got[1] != "src/server.go" {
		t.Fatalf("files %q", got)
	}
	var sum review.Counts
	for _, f := range e.Review.Peek().GetFiles() {
		sum.Files, sum.Added, sum.Removed = sum.Files+1, sum.Added+f.GetAdded(), sum.Removed+f.GetRemoved()
	}
	if c := e.Counts.Peek(); *c != sum {
		t.Fatalf("counts %+v, the files sum to %+v", c, sum)
	}
	fixture.SetFile(act, node, workspace, "src/feature.go", "")
	act.Node(node).Review.AcceptFiles(t.Context(), &nodev1.AcceptFilesRequest{Workspace: workspace, Paths: []string{"src/feature.go"}})
	changed(act, workspace, 9, 1, 8, 5)
	if got := paths(e.Review.Peek()); len(got) != 1 || got[0] != "src/server.go" {
		t.Fatalf("files after the change %q", got)
	}
}

// TestReloadKeepsWatchedDropsOthers: a node that could not resume loads the
// files watched again and forgets the counts of the others.
func TestReloadKeepsWatchedDropsOthers(t *testing.T) {
	tt, act, r, watching := window(t)
	watching.Set(true)
	tt.Frame()
	changed(act, hidden, 2, 1, 5, 0)
	if r.Of(node, hidden).Counts.Peek() == nil {
		t.Fatal("no counts of the hidden workspace")
	}
	act.Node(node).Review.AcceptFiles(t.Context(), &nodev1.AcceptFilesRequest{Workspace: workspace, Paths: []string{"src/feature.go"}})
	fixture.Reload(act, node, false)
	if r.Of(node, hidden).Counts.Peek() != nil {
		t.Error("the hidden workspace's counts stayed")
	}
	if got := paths(r.Of(node, workspace).Review.Peek()); len(got) != 1 || got[0] != "src/server.go" {
		t.Fatalf("watched files %q", got)
	}
}
