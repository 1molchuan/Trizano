package git

import "testing"

func TestHosting(t *testing.T) {
	dir := repo(t)
	resp, err := Hosting(ctx, dir)
	if err != nil || resp.HeadSha != "" || len(resp.Remotes) != 0 || resp.UpstreamRemote != "" {
		t.Fatalf("no commit, no remote: %v, %v", resp, err)
	}
	commit(t, dir, "first", map[string]string{"f.txt": "a\n"})
	gitT(t, dir, "remote", "add", "origin", "git@github.com:acme/app.git")
	// The token an https remote carries stays on the node.
	gitT(t, dir, "remote", "add", "mirror", "https://oauth2:secret@gitlab.com/acme/app.git")
	gitT(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitT(t, dir, "update-ref", "refs/remotes/origin/work", "HEAD")
	gitT(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/work")
	gitT(t, dir, "update-ref", "refs/remotes/mirror/master", "HEAD")

	resp, err = Hosting(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if resp.HeadSha != gitT(t, dir, "rev-parse", "HEAD") {
		t.Errorf("head = %q", resp.HeadSha)
	}
	if len(resp.Remotes) != 2 {
		t.Fatalf("remotes = %v", resp.Remotes)
	}
	got := map[string][2]string{}
	for _, r := range resp.Remotes {
		got[r.Name] = [2]string{r.Url, r.DefaultBranch}
	}
	if got["origin"] != [2]string{"git@github.com:acme/app.git", "work"} || got["mirror"] != [2]string{"https://gitlab.com/acme/app.git", "master"} {
		t.Errorf("remotes = %v", got)
	}
	if resp.UpstreamRemote != "" {
		t.Errorf("upstream remote %q without an upstream", resp.UpstreamRemote)
	}
	gitT(t, dir, "branch", "--set-upstream-to=mirror/master")
	if resp, _ = Hosting(ctx, dir); resp.UpstreamRemote != "mirror" {
		t.Errorf("upstream remote = %q", resp.UpstreamRemote)
	}
}
