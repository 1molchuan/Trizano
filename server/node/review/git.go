package review

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
)

// emptyTree is git's tree without files, used before the first commit.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

type gitTree struct {
	root   string
	prefix string // "" or ending in "/"
	head   string // full 40-char commit hash, or "" before first commit
}

func (t gitTree) relPath(repoPath string) (string, bool) {
	if t.prefix == "" {
		return repoPath, true
	}
	return strings.CutPrefix(repoPath, t.prefix)
}

func (t gitTree) repoPath(rel string) string {
	return t.prefix + rel
}

// runGit runs git in dir without taking optional locks and with permission bit
// comparison disabled. It deliberately leaves the user's line-ending config
// (core.autocrlf, .gitattributes) intact so diffs and cat-file --filters match
// the checked-out on-disk form.
func runGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	full := append([]string{"-c", "core.quotepath=false", "-c", "color.ui=false", "-c", "core.fileMode=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.ToValidUTF8(strings.TrimSpace(stderr.String()), "\uFFFD")
		return stdout.Bytes(), connect.NewError(connect.CodeFailedPrecondition, cmp.Or(msg, err.Error())).WithCause(err)
	}
	return stdout.Bytes(), nil
}

func gitExitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// findGit locates the git work tree containing dir. ok is false when dir is
// outside a git work tree or the git binary is not installed.
func findGit(ctx context.Context, dir string) (gitTree, bool, error) {
	out, err := runGit(ctx, dir, "rev-parse", "--show-toplevel", "--show-prefix", "--verify", "-q", "HEAD")
	if errors.Is(err, exec.ErrNotFound) || gitExitCode(err) == 128 {
		return gitTree{}, false, nil
	}
	if gitExitCode(err) == 1 {
		// Unborn HEAD (before first commit).
		err = nil
	}
	if err != nil {
		return gitTree{}, false, err
	}
	lines := strings.Split(string(out), "\n")
	return gitTree{
		root:   strings.TrimSuffix(lines[0], "\r"),
		prefix: strings.TrimSuffix(lines[1], "\r"),
		head:   strings.TrimSuffix(lines[2], "\r"),
	}, true, nil
}

func commitExists(ctx context.Context, root, commit string) bool {
	if commit == "" {
		return true
	}
	_, err := runGit(ctx, root, "rev-parse", "--verify", "-q", commit+"^{commit}")
	return err == nil
}

// gitStatusPaths returns all workspace-relative paths that currently differ
// from HEAD or are untracked (including both sides of renames).
func gitStatusPaths(ctx context.Context, dir string, gt gitTree) ([]string, error) {
	out, err := runGit(ctx, dir, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--", ".")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	var paths []string
	add := func(repoPath string) {
		rel, ok := gt.relPath(repoPath)
		if !ok || rel == "" {
			return
		}
		if _, dup := seen[rel]; !dup {
			seen[rel] = struct{}{}
			paths = append(paths, rel)
		}
	}
	records := strings.Split(string(out), "\x00")
	for i := 0; i < len(records); i++ {
		rec := records[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '1':
			f := strings.SplitN(rec, " ", 9)
			add(f[8])
		case '2':
			f := strings.SplitN(rec, " ", 10)
			add(f[9])
			i++
			if i < len(records) {
				add(records[i])
			}
		case 'u':
			f := strings.SplitN(rec, " ", 11)
			add(f[10])
		case '?':
			add(rec[2:])
		}
	}
	return paths, nil
}

type rawDiffEntry struct {
	srcMode string
	dstMode string
	srcOID  string
	status  byte
}

func gitDiffRaw(ctx context.Context, dir string, gt gitTree, baseCommit string) (map[string]rawDiffEntry, error) {
	base := cmp.Or(baseCommit, emptyTree)
	out, err := runGit(ctx, dir, "diff", "--raw", "-z", "--no-renames", base, "--", ".")
	if err != nil {
		return nil, err
	}
	entries := make(map[string]rawDiffEntry)
	records := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		meta := records[i]
		if !strings.HasPrefix(meta, ":") {
			break
		}
		fields := strings.Fields(meta[1:])
		if len(fields) < 5 {
			continue
		}
		if fields[0] == "160000" || fields[1] == "160000" {
			continue
		}
		rel, ok := gt.relPath(records[i+1])
		if !ok || rel == "" {
			continue
		}
		entries[rel] = rawDiffEntry{
			srcMode: fields[0],
			dstMode: fields[1],
			srcOID:  fields[2],
			status:  fields[4][0],
		}
	}
	return entries, nil
}

type numstatEntry struct {
	added   int32
	removed int32
	binary  bool
}

func gitDiffNumstat(ctx context.Context, dir string, gt gitTree, baseCommit string) (map[string]numstatEntry, error) {
	base := cmp.Or(baseCommit, emptyTree)
	out, err := runGit(ctx, dir, "diff", "--numstat", "-z", "--no-renames", "--no-textconv", base, "--", ".")
	if err != nil {
		return nil, err
	}
	stats := make(map[string]numstatEntry)
	records := strings.Split(string(out), "\x00")
	for i := 0; i < len(records)-1; i++ {
		ins, rest, ok := strings.Cut(records[i], "\t")
		if !ok {
			continue
		}
		del, repoPath, ok := strings.Cut(rest, "\t")
		if !ok {
			continue
		}
		rel, ok := gt.relPath(repoPath)
		if !ok || rel == "" {
			continue
		}
		if ins == "-" {
			stats[rel] = numstatEntry{binary: true}
		} else {
			a, _ := strconv.ParseInt(ins, 10, 32)
			r, _ := strconv.ParseInt(del, 10, 32)
			stats[rel] = numstatEntry{added: int32(a), removed: int32(r)}
		}
	}
	return stats, nil
}

func gitUntracked(ctx context.Context, dir string, gt gitTree) ([]string, error) {
	out, err := runGit(ctx, dir, "ls-files", "--others", "--exclude-standard", "--full-name", "-z", "--", ".")
	if err != nil {
		return nil, err
	}
	var paths []string
	records := strings.Split(string(out), "\x00")
	for i := 0; i < len(records)-1; i++ {
		if rel, ok := gt.relPath(records[i]); ok && rel != "" {
			paths = append(paths, rel)
		}
	}
	return paths, nil
}

// gitCatFile returns the checked-out on-disk form of relPath at baseCommit
// using `git cat-file --filters`.
func gitCatFile(ctx context.Context, gt gitTree, baseCommit, relPath string) ([]byte, bool, error) {
	if baseCommit == "" {
		return nil, false, nil
	}
	out, err := runGit(ctx, gt.root, "cat-file", "--filters", baseCommit+":"+gt.repoPath(relPath))
	if err != nil {
		if gitExitCode(err) == 128 {
			return nil, false, nil
		}
		return nil, false, err
	}
	return out, true, nil
}

// gitCatFileCapped is gitCatFile stopping after limit+1 bytes so GetReviewFile
// does not load huge blobs into memory.
func gitCatFileCapped(ctx context.Context, gt gitTree, baseCommit, relPath string, limit int) ([]byte, bool, error) {
	if baseCommit == "" {
		return nil, false, nil
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "core.quotepath=false", "-c", "color.ui=false", "-c", "core.fileMode=false",
		"cat-file", "--filters", baseCommit+":"+gt.repoPath(relPath))
	cmd.Dir = gt.root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C")
	out := &cappedBuf{limit: limit + 1}
	cmd.Stdout = out
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil && !out.full {
		if gitExitCode(err) == 128 {
			return nil, false, nil
		}
		msg := strings.ToValidUTF8(strings.TrimSpace(stderr.String()), "\uFFFD")
		return nil, false, connect.NewError(connect.CodeFailedPrecondition, cmp.Or(msg, err.Error())).WithCause(err)
	}
	return out.Bytes(), true, nil
}

type cappedBuf struct {
	bytes.Buffer
	limit int
	full  bool
}

var errCapped = errors.New("capped")

func (c *cappedBuf) Write(b []byte) (int, error) {
	if room := c.limit - c.Len(); len(b) > room {
		c.full = true
		c.Buffer.Write(b[:room])
		return room, errCapped
	}
	return c.Buffer.Write(b)
}
