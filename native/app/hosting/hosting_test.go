package hosting

import (
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The links of each platform, from its remote written as https and as ssh,
// to a file with a space and Chinese in its name, with and without lines, and
// to a commit.
func TestLinks(t *testing.T) {
	const file = "docs/使用 指南.md"
	const escaped = "docs/%E4%BD%BF%E7%94%A8%20%E6%8C%87%E5%8D%97.md"
	for _, c := range []struct {
		name, https, ssh, base  string
		file, one, many, commit string
	}{
		{"GitHub", "https://github.com/acme/app.git", "git@github.com:acme/app.git", "https://github.com/acme/app",
			"/blob/feat/x/", "?plain=1#L10", "?plain=1#L10-L20", "/commit/abc"},
		{"GitLab", "https://gitlab.com/acme/team/app.git", "ssh://git@gitlab.com/acme/team/app.git", "https://gitlab.com/acme/team/app",
			"/-/blob/feat/x/", "#L10", "#L10-20", "/-/commit/abc"},
		{"Gitee", "https://gitee.com/acme/app.git", "git@gitee.com:acme/app.git", "https://gitee.com/acme/app",
			"/blob/feat/x/", "#L10", "#L10-20", "/commit/abc"},
		{"Bitbucket", "https://bitbucket.org/acme/app.git", "git@bitbucket.org:acme/app.git", "https://bitbucket.org/acme/app",
			"/src/feat%2Fx/", "#lines-10", "#lines-10:20", "/commits/abc"},
	} {
		for _, remote := range []string{c.https, c.ssh} {
			h, ok := Parse(remote)
			if !ok || h.Base != c.base || h.Kind.Name() != c.name {
				t.Fatalf("%s: %q is %+v", c.name, remote, h)
			}
			for _, sel := range []struct {
				first, last int
				fragment    string
			}{{0, 0, ""}, {10, 10, c.one}, {10, 20, c.many}} {
				want := c.base + c.file + escaped + sel.fragment
				if sel.fragment == "" {
					want = c.base + c.file + escaped
				}
				if got := h.FileURL("feat/x", file, sel.first, sel.last); got != want {
					t.Errorf("%s %q lines %d-%d: %q, want %q", c.name, remote, sel.first, sel.last, got, want)
				}
			}
			if got := h.CommitURL("abc"); got != c.base+c.commit {
				t.Errorf("%s: commit %q", c.name, got)
			}
		}
	}
}

func repo(upstream, upstreamRemote string, remotes ...*nodev1.GitRemote) *Repo {
	return NewRepo(&nodev1.GitStatus{Branch: "feat", Upstream: upstream, Files: []*nodev1.GitFile{
		{Path: "new.go", Staged: nodev1.GitChange_GIT_CHANGE_ADDED}, {Path: "loose.go", Unstaged: nodev1.GitChange_GIT_CHANGE_UNTRACKED},
		{Path: "old.go", Unstaged: nodev1.GitChange_GIT_CHANGE_MODIFIED},
	}}, &nodev1.GetGitHostingResponse{HeadSha: "0123456789012345678901234567890123456789", UpstreamRemote: upstreamRemote, Remotes: remotes})
}

func TestRepoLinks(t *testing.T) {
	github := &nodev1.GitRemote{Name: "origin", Url: "git@github.com:acme/app.git", DefaultBranch: "main"}
	fork := &nodev1.GitRemote{Name: "me", Url: "https://gitlab.com/me/app.git", DefaultBranch: "master"}
	r := repo("origin/feat", "origin", fork, github)
	// The upstream's remote, the branch as it is called there.
	if l, ok := r.File("old.go", 3, 4); !ok || l.URL != "https://github.com/acme/app/blob/feat/old.go#L3-L4" || l.Kind.Name() != "GitHub" {
		t.Errorf("file: %+v %v", l, ok)
	}
	if l, ok := r.Commit("abc"); !ok || l.URL != "https://github.com/acme/app/commit/abc" {
		t.Errorf("commit: %+v %v", l, ok)
	}
	// A file the remote has not got has no link.
	for _, path := range []string{"new.go", "loose.go"} {
		if l, ok := r.File(path, 0, 0); ok {
			t.Errorf("%s has link %q", path, l.URL)
		}
	}
	// Without an upstream, origin; an upstream on the other remote, that one.
	r = repo("", "", fork, github)
	if l, ok := r.File("old.go", 0, 0); !ok || l.URL != "https://github.com/acme/app/blob/feat/old.go" {
		t.Errorf("origin: %+v %v", l, ok)
	}
	r = repo("me/other", "me", github, fork)
	if l, ok := r.File("old.go", 0, 0); !ok || l.URL != "https://gitlab.com/me/app/-/blob/other/old.go" {
		t.Errorf("upstream on the fork: %+v %v", l, ok)
	}
	// A remote of an unknown host, or none, has no link at all.
	for _, r := range []*Repo{repo("", "", &nodev1.GitRemote{Name: "origin", Url: "git@git.example.com:acme/app.git"}), repo("", "")} {
		if _, ok := r.File("old.go", 0, 0); ok {
			t.Error("a file has a link")
		}
		if _, ok := r.Commit("abc"); ok {
			t.Error("a commit has a link")
		}
		if _, ok := r.PullRequest(); ok {
			t.Error("a pull request has a link")
		}
	}
}

func TestPullRequestLink(t *testing.T) {
	github := &nodev1.GitRemote{Name: "origin", Url: "git@github.com:acme/app.git", DefaultBranch: "main"}
	if l, ok := repo("origin/feat", "origin", github).PullRequest(); !ok || l.URL != "https://github.com/acme/app/compare/main...feat?expand=1" || l.PullRequestWord() != "拉取请求" {
		t.Errorf("a branch with an upstream: %+v %v", l, ok)
	}
	gitlab := &nodev1.GitRemote{Name: "origin", Url: "git@gitlab.com:acme/app.git", DefaultBranch: "main"}
	if l, ok := repo("origin/feat", "origin", gitlab).PullRequest(); !ok || l.PullRequestWord() != "合并请求" {
		t.Errorf("GitLab: %+v %v", l, ok)
	}
	if _, ok := repo("", "", github).PullRequest(); ok {
		t.Error("a branch without an upstream has one")
	}
	// The branch that is the default one, and a remote that has not said which.
	if _, ok := repo("origin/main", "origin", github).PullRequest(); ok {
		t.Error("the default branch has one")
	}
	bare := &nodev1.GitRemote{Name: "origin", Url: "git@github.com:acme/app.git"}
	if _, ok := repo("origin/feat", "origin", bare).PullRequest(); ok {
		t.Error("a remote with no default branch has one")
	}
}
