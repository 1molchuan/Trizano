package git

import (
	"context"
	"net/url"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hosting reads what links to the web pages of the work tree's remotes are
// built from.
func Hosting(ctx context.Context, dir string) (*nodev1.GetGitHostingResponse, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil || !ok {
		return &nodev1.GetGitHostingResponse{}, err
	}
	resp := &nodev1.GetGitHostingResponse{}
	if out, err := run(ctx, wt.root, "rev-parse", "--verify", "-q", "HEAD"); err == nil {
		resp.HeadSha = strings.TrimSpace(string(out))
	}
	if out, err := run(ctx, wt.root, "symbolic-ref", "-q", "HEAD"); err == nil {
		out, err := run(ctx, wt.root, "for-each-ref", "--format=%(upstream:remotename)", strings.TrimSpace(string(out)))
		if err != nil {
			return nil, err
		}
		resp.UpstreamRemote = strings.TrimSpace(string(out))
	}
	names, err := run(ctx, wt.root, "remote")
	if err != nil {
		return nil, err
	}
	for name := range strings.FieldsSeq(string(names)) {
		raw, err := run(ctx, wt.root, "remote", "get-url", name)
		if err != nil {
			return nil, err
		}
		resp.Remotes = append(resp.Remotes, &nodev1.GitRemote{
			Name:          name,
			Url:           withoutCredentials(strings.TrimSpace(string(raw))),
			DefaultBranch: defaultBranch(ctx, wt.root, name),
		})
	}
	return resp, nil
}

// withoutCredentials is a remote's URL without the token or password an
// http(s) one may carry (https://<token>@host/…): links need none of it, and
// it stays on the node.
func withoutCredentials(remote string) string {
	u, err := url.Parse(remote)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return remote
	}
	u.User = nil
	return u.String()
}

// defaultBranch is the branch a remote's HEAD names as last fetched, else
// main or master when the remote has it.
func defaultBranch(ctx context.Context, dir, remote string) string {
	prefix := "refs/remotes/" + remote + "/"
	if out, err := run(ctx, dir, "symbolic-ref", "-q", prefix+"HEAD"); err == nil {
		return strings.TrimPrefix(strings.TrimSpace(string(out)), prefix)
	}
	for _, name := range []string{"main", "master"} {
		if exists(ctx, dir, prefix+name) {
			return name
		}
	}
	return ""
}
