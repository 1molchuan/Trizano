package git

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// maxDiff is how long a patch gets; it is cut after the last whole file
// that fits. Git is stopped once it printed more.
const maxDiff = 4 << 20

// Diff makes a patch of the work tree dir lies in: the changes in scope, or
// the change a commit made.
func Diff(ctx context.Context, dir string, req *nodev1.GetGitDiffRequest) (*nodev1.GetGitDiffResponse, error) {
	t, ok, err := find(ctx, dir)
	if err == nil && !ok {
		err = connect.Errorf(connect.CodeFailedPrecondition, "%s 不在 git 工作树内", dir)
	}
	if err != nil {
		return nil, err
	}
	// The patch reads the same whatever the user configured: a/ and b/
	// prefixes, the files' own bytes.
	flags := []string{"--no-ext-diff", "--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "-M"}
	if req.IgnoreWhitespace {
		flags = append(flags, "-w")
	}
	paths := []string{"--"}
	if req.Path != "" {
		paths = append(paths, req.Path)
	}
	var p patch
	if req.Commit != "" {
		out, err := runCapped(ctx, t.root, maxDiff+1, slices.Concat([]string{"show", "--format=", "--patch"}, flags, []string{"--end-of-options", req.Commit}, paths)...)
		if err != nil {
			return nil, err
		}
		p.add(out)
		return p.response(), nil
	}
	args := append([]string{"diff"}, flags...)
	switch req.Scope {
	case nodev1.GitDiffScope_GIT_DIFF_SCOPE_UNSPECIFIED:
		args = append(args, t.base())
	case nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED:
		args = append(args, "--cached")
	}
	out, err := runCapped(ctx, t.root, maxDiff+1, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	p.add(out)
	if req.Scope == nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED {
		return p.response(), nil
	}
	out, err = run(ctx, t.root, append([]string{"ls-files", "-z", "--others", "--exclude-standard"}, paths...)...)
	if err != nil {
		return nil, err
	}
	for f := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if f == "" || p.truncated {
			break
		}
		// Exit status 1 means the files differ, which they do.
		out, err := runCapped(ctx, t.root, maxDiff+1, slices.Concat([]string{"diff", "--no-index"}, flags, []string{"--", "/dev/null", f})...)
		if err != nil && exitCode(err) != 1 {
			return nil, err
		}
		p.add(out)
	}
	return p.response(), nil
}

// patch gathers the "diff --git" sections of patches, up to maxDiff bytes.
type patch struct {
	b         bytes.Buffer
	truncated bool
}

func (p *patch) add(out []byte) {
	for len(out) > 0 && !p.truncated {
		end := len(out)
		if i := bytes.Index(out[1:], []byte("\ndiff --git ")); i >= 0 {
			end = i + 2
		}
		if p.b.Len()+end > maxDiff {
			p.truncated = true
			return
		}
		p.b.Write(out[:end])
		out = out[end:]
	}
}

func (p *patch) response() *nodev1.GetGitDiffResponse {
	return &nodev1.GetGitDiffResponse{UnifiedDiff: p.b.String(), Truncated: p.truncated}
}
