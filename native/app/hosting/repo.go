package hosting

import (
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Repo is what the links of a work tree are built from: what the node says
// of its remotes, and where the work tree stands.
type Repo struct {
	// Head is the full commit of HEAD, "" before the first commit.
	Head string
	// Branch is the current branch, "" when HEAD is detached.
	Branch string
	// Upstream is the branch's, "origin/main", "" without one; its remote is
	// UpstreamRemote.
	Upstream, UpstreamRemote string
	Remotes                  []*nodev1.GitRemote
	// New are the files the remote cannot have yet: added or untracked, by
	// their paths from the top of the work tree.
	New map[string]bool
}

// Link is a link to a page of a platform.
type Link struct {
	URL  string
	Kind Kind
}

// NewRepo is a work tree at status, with the remotes the node listed.
func NewRepo(status *nodev1.GitStatus, res *nodev1.GetGitHostingResponse) *Repo {
	r := &Repo{
		Head: res.GetHeadSha(), Branch: status.GetBranch(), Upstream: status.GetUpstream(), UpstreamRemote: res.GetUpstreamRemote(),
		Remotes: res.GetRemotes(), New: map[string]bool{},
	}
	for _, f := range status.GetFiles() {
		if f.GetStaged() == nodev1.GitChange_GIT_CHANGE_ADDED || f.GetUnstaged() == nodev1.GitChange_GIT_CHANGE_UNTRACKED {
			r.New[f.GetPath()] = true
		}
	}
	return r
}

// remote is the remote links go to, and its hosting: the upstream's, else
// "origin", else the first of a platform it knows. A remote of a host it has
// no form for is none.
func (r *Repo) remote() (*nodev1.GitRemote, Hosting, bool) {
	var found, origin *nodev1.GitRemote
	hosts := map[*nodev1.GitRemote]Hosting{}
	for _, rm := range r.Remotes {
		h, ok := Parse(rm.GetUrl())
		if !ok || h.Kind == Unknown {
			continue
		}
		hosts[rm] = h
		if rm.GetName() == r.UpstreamRemote {
			return rm, h, true
		}
		if rm.GetName() == "origin" {
			origin = rm
		}
		if found == nil {
			found = rm
		}
	}
	if origin != nil {
		found = origin
	}
	return found, hosts[found], found != nil
}

// upstreamBranch is the name of the branch's upstream on its remote.
func (r *Repo) upstreamBranch() string { return strings.TrimPrefix(r.Upstream, r.UpstreamRemote+"/") }

// File is the link to a file at the work tree's branch, path from the top of
// the work tree, the selected lines first to last from 1 (0 for none). The
// branch is the upstream's name on the remote the upstream is on, else the
// current one; a detached HEAD gives its commit. A file the remote cannot
// have yet has no link. One with changes not pushed has: the page shows the
// file as the remote has it, and its lines may not be the ones selected.
func (r *Repo) File(path string, first, last int) (Link, bool) {
	rm, h, ok := r.remote()
	if !ok || r.New[path] || r.Head == "" {
		return Link{}, false
	}
	ref := r.Head
	if r.Branch != "" {
		ref = r.Branch
		if rm.GetName() == r.UpstreamRemote && r.Upstream != "" {
			ref = r.upstreamBranch()
		}
	}
	return Link{h.FileURL(ref, path, first, last), h.Kind}, true
}

// Commit is the link to a commit, by its full hash.
func (r *Repo) Commit(sha string) (Link, bool) {
	_, h, ok := r.remote()
	if !ok {
		return Link{}, false
	}
	return Link{h.CommitURL(sha), h.Kind}, true
}

// PullRequest is the link to the page that opens a pull request of the
// current branch into the remote's default branch: only for a branch that
// has an upstream and is not that default.
func (r *Repo) PullRequest() (Link, bool) {
	rm, h, ok := r.remote()
	if !ok || r.Branch == "" || r.Upstream == "" || rm.GetName() != r.UpstreamRemote || rm.GetDefaultBranch() == "" || r.upstreamBranch() == rm.GetDefaultBranch() {
		return Link{}, false
	}
	return Link{h.CompareURL(rm.GetDefaultBranch(), r.upstreamBranch()), h.Kind}, true
}

// PullRequestWord is what the link's platform calls a pull request.
func (l Link) PullRequestWord() string { return Hosting{Kind: l.Kind}.PullRequestWord() }
