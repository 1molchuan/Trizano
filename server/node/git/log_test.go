package git

import (
	"slices"
	"testing"
)

func TestCommits(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"a": "1"})
	commit(t, dir, "second: with | odd ; chars", map[string]string{"a": "2"})
	gitT(t, dir, "tag", "v1")
	commits, hasMore, err := Commits(ctx, dir, "HEAD", false, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || hasMore {
		t.Fatalf("commits %v, hasMore %v", commits, hasMore)
	}
	c := commits[0]
	if c.Sha != gitT(t, dir, "rev-parse", "HEAD") || c.ShortSha != gitT(t, dir, "rev-parse", "--short", "HEAD") ||
		c.Subject != "second: with | odd ; chars" || c.Author != "t" || c.Time.AsTime().IsZero() {
		t.Errorf("commit %v", c)
	}
	if !slices.Equal(c.Refs, []string{"HEAD -> main", "tag: v1"}) || commits[1].Refs != nil || commits[1].Subject != "first" {
		t.Errorf("refs %v, %v", c.Refs, commits[1])
	}
	if !slices.Equal(c.Parents, []string{commits[1].Sha}) || commits[1].Parents != nil {
		t.Errorf("parents %v, %v", c.Parents, commits[1].Parents)
	}
	if commits, hasMore, err := Commits(ctx, dir, "HEAD~1", false, 10, 0); err != nil || len(commits) != 1 || hasMore {
		t.Errorf("from HEAD~1: %v, %v, %v", commits, hasMore, err)
	}
	if commits, hasMore, err := Commits(ctx, dir, "HEAD", false, 1, 0); err != nil || len(commits) != 1 || !hasMore {
		t.Errorf("limit 1: %v, %v, %v", commits, hasMore, err)
	}
	if _, _, err := Commits(ctx, dir, "nope", false, 1, 0); err == nil {
		t.Error("an unknown ref")
	}
}

func TestCommitsGraphAndPaging(t *testing.T) {
	clone, pusher := upstream(t)
	rootSHA := gitT(t, clone, "rev-list", "--max-parents=0", "HEAD")

	// Remote-only branch on origin.
	gitT(t, pusher, "switch", "-q", "-c", "remote-topic")
	commit(t, pusher, "remote commit", map[string]string{"r.txt": "r\n"})
	gitT(t, pusher, "push", "-q", "origin", "remote-topic")
	gitT(t, clone, "fetch", "-q")
	remoteSHA := gitT(t, clone, "rev-parse", "origin/remote-topic")

	// Branch + merge commit (2 parents) + tag on side commit.
	gitT(t, clone, "switch", "-q", "-c", "side")
	commit(t, clone, "side commit", map[string]string{"s.txt": "s\n"})
	sideSHA := gitT(t, clone, "rev-parse", "HEAD")
	gitT(t, clone, "tag", "side-tag")
	gitT(t, clone, "switch", "-q", "main")
	commit(t, clone, "main commit", map[string]string{"m.txt": "m\n"})
	mainSHA := gitT(t, clone, "rev-parse", "HEAD")
	gitT(t, clone, "merge", "-q", "--no-ff", "side", "-m", "merge side")
	mergeSHA := gitT(t, clone, "rev-parse", "HEAD")

	// Detached HEAD commit not reachable from any branch or tag.
	gitT(t, clone, "checkout", "-q", "--detach", mergeSHA)
	commit(t, clone, "detached commit", map[string]string{"d.txt": "d\n"})
	detachedSHA := gitT(t, clone, "rev-parse", "HEAD")

	all, hasMore, err := Commits(ctx, clone, "", true, 20, 0)
	if err != nil {
		t.Fatalf("Commits all_refs: %v", err)
	}
	if hasMore {
		t.Fatalf("hasMore = true, want false")
	}
	bySHA := make(map[string]int, len(all))
	for i, c := range all {
		bySHA[c.Sha] = i
	}
	for _, want := range []string{rootSHA, remoteSHA, sideSHA, mainSHA, mergeSHA, detachedSHA} {
		if _, ok := bySHA[want]; !ok {
			t.Errorf("all_refs missing commit %s", want)
		}
	}
	if got := all[bySHA[rootSHA]].Parents; len(got) != 0 {
		t.Errorf("root parents = %v, want empty", got)
	}
	if got := all[bySHA[detachedSHA]].Parents; !slices.Equal(got, []string{mergeSHA}) {
		t.Errorf("detached parents = %v, want [%s]", got, mergeSHA)
	}
	if got := all[bySHA[mergeSHA]].Parents; !slices.Equal(got, []string{mainSHA, sideSHA}) {
		t.Errorf("merge parents = %v, want [%s %s]", got, mainSHA, sideSHA)
	}

	// Paging with skip + has_more matches the full list.
	page1Size := len(all) - 2
	p1, more1, err := Commits(ctx, clone, "", true, page1Size, 0)
	if err != nil || len(p1) != page1Size || !more1 {
		t.Fatalf("page 1: len=%d more=%v err=%v", len(p1), more1, err)
	}
	p2, more2, err := Commits(ctx, clone, "", true, page1Size, page1Size)
	if err != nil || len(p2) != 2 || more2 {
		t.Fatalf("page 2: len=%d more=%v err=%v", len(p2), more2, err)
	}
	var paged []string
	for _, c := range append(p1, p2...) {
		paged = append(paged, c.Sha)
	}
	var full []string
	for _, c := range all {
		full = append(full, c.Sha)
	}
	if !slices.Equal(paged, full) {
		t.Errorf("paged = %v, want %v", paged, full)
	}
}

func TestBranchesAndSwitch(t *testing.T) {
	clone, pusher := upstream(t)
	gitT(t, pusher, "switch", "-q", "-c", "topic")
	gitT(t, pusher, "push", "-q", "origin", "topic")
	gitT(t, clone, "fetch", "-q")

	if err := Switch(ctx, clone, "feature", true); err != nil {
		t.Fatal(err)
	}
	if st, _ := Status(ctx, clone); st.Branch != "feature" {
		t.Errorf("after creating feature: on %q", st.Branch)
	}
	if err := Switch(ctx, clone, "main", false); err != nil {
		t.Fatal(err)
	}
	if err := Switch(ctx, clone, "origin/topic", false); err != nil {
		t.Fatal(err)
	}
	st, _ := Status(ctx, clone)
	if st.Branch != "topic" || st.Upstream != "origin/topic" {
		t.Errorf("after switching to origin/topic: %v", st)
	}
	// A remote branch whose local one is there switches to the local one.
	if err := Switch(ctx, clone, "origin/main", false); err != nil {
		t.Fatal(err)
	}
	if st, _ := Status(ctx, clone); st.Branch != "main" {
		t.Errorf("after switching to origin/main: on %q", st.Branch)
	}
	if err := Switch(ctx, clone, "topic", false); err != nil {
		t.Fatal(err)
	}
	if err := Switch(ctx, clone, "missing", false); err == nil {
		t.Error("switched to a missing branch")
	}

	branches, err := Branches(ctx, clone)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range branches {
		names = append(names, b.Name)
		if b.Remote != (b.Name == "origin/main" || b.Name == "origin/topic") || b.Current != (b.Name == "topic") || b.CommitTime.AsTime().IsZero() {
			t.Errorf("branch %v", b)
		}
	}
	slices.Sort(names[:3])
	slices.Sort(names[3:])
	if want := []string{"feature", "main", "topic", "origin/main", "origin/topic"}; !slices.Equal(names, want) {
		t.Errorf("branches %v, want %v", names, want)
	}
	for _, b := range branches {
		if b.Name == "main" && b.Upstream != "origin/main" {
			t.Errorf("main's upstream %q", b.Upstream)
		}
	}
}
