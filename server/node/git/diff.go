package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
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
	flags := []string{"--no-ext-diff", "--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/"}
	if req.IgnoreWhitespace {
		flags = append(flags, "-w")
	}
	paths := []string{"--"}
	if req.Path != "" {
		paths = append(paths, req.Path)
	}
	p := patch{seen: make(map[string]bool)}
	if req.Commit != "" {
		out, err := runCapped(ctx, t.root, maxDiff+1, slices.Concat([]string{"show", "--format=", "--patch", "-M"}, flags, []string{"--end-of-options", req.Commit}, paths)...)
		if err != nil {
			return nil, err
		}
		p.add(out)
		return p.response(), nil
	}
	args := slices.Concat([]string{"diff", "-M"}, flags)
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
	if req.Scope == nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED || p.truncated {
		return p.response(), nil
	}
	out, err = untrackedPatch(ctx, t, flags, paths)
	if err != nil {
		return nil, err
	}
	p.add(out)
	return p.response(), nil
}

// untrackedPatch diffs the files git does not track as new files, in one git run
// however many there are: a copy of the index takes them in with intent to
// add (git add -N), and git diffs the work tree against the copy. The work
// tree's own index stays as it was. Nested repositories are left out.
func untrackedPatch(ctx context.Context, t workTree, flags, paths []string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "molchuan-index-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	index := filepath.Join(tmp, "index")
	// A work tree that never had a file added has no index yet, which git
	// reads as an empty one.
	switch b, err := os.ReadFile(t.index); {
	case err == nil:
		if err := os.WriteFile(index, b, 0o600); err != nil {
			return nil, err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	// Exit status 1 means some files could not be taken in, like a nested
	// repository without commits; the others are.
	_, err = runEnv(ctx, t.root, env, math.MaxInt, "-c", "core.splitIndex=false", "add", "--intent-to-add", "--ignore-errors", "--", ".")
	if err != nil && exitCode(err) != 1 {
		return nil, err
	}
	return runEnv(ctx, t.root, env, maxDiff+1, slices.Concat([]string{"diff", "--no-renames", "--diff-filter=A", "--ignore-submodules=all"}, flags, paths)...)
}

// patch gathers the "diff --git" sections of patches, up to maxDiff bytes,
// each once: a file the user added with intent to add is the same new file
// in the diff of tracked files and in the one of untracked files.
type patch struct {
	b         bytes.Buffer
	truncated bool
	seen      map[string]bool
}

func (p *patch) add(out []byte) {
	for len(out) > 0 && !p.truncated {
		end := len(out)
		if i := bytes.Index(out[1:], []byte("\ndiff --git ")); i >= 0 {
			end = i + 2
		}
		section := out[:end]
		out = out[end:]
		if p.seen[string(section)] {
			continue
		}
		if p.b.Len()+len(section) > maxDiff {
			p.truncated = true
			return
		}
		p.b.Write(section)
		p.seen[string(section)] = true
	}
}

// response shows the patch as text: lines of files in another encoding than
// UTF-8, like GBK sources, show replacement characters.
func (p *patch) response() *nodev1.GetGitDiffResponse {
	return &nodev1.GetGitDiffResponse{UnifiedDiff: strings.ToValidUTF8(p.b.String(), "\uFFFD"), Truncated: p.truncated}
}
