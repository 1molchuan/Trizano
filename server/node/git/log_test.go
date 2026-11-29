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
	commits, err := Commits(ctx, dir, "HEAD", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("commits %v", commits)
	}
	c := commits[0]
	if c.Sha != gitT(t, dir, "rev-parse", "HEAD") || c.ShortSha != gitT(t, dir, "rev-parse", "--short", "HEAD") ||
		c.Subject != "second: with | odd ; chars" || c.Author != "t" || c.Time.AsTime().IsZero() {
		t.Errorf("commit %v", c)
	}
	if !slices.Equal(c.Refs, []string{"HEAD -> main", "tag: v1"}) || commits[1].Refs != nil || commits[1].Subject != "first" {
		t.Errorf("refs %v, %v", c.Refs, commits[1])
	}
	if commits, err := Commits(ctx, dir, "HEAD~1", 10); err != nil || len(commits) != 1 {
		t.Errorf("from HEAD~1: %v, %v", commits, err)
	}
	if commits, err := Commits(ctx, dir, "HEAD", 1); err != nil || len(commits) != 1 {
		t.Errorf("limit 1: %v, %v", commits, err)
	}
	if _, err := Commits(ctx, dir, "nope", 1); err == nil {
		t.Error("an unknown ref")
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
