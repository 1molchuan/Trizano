// Package git reads the git work tree a directory lies in, through the git
// CLI.
package git

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"connectrpc.com/connect/v2"
)

// emptyTree is git's tree without files, which HEAD stands for before the
// first commit.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// run runs git in dir. It takes no optional locks, so reading a status never
// makes an agent's own git command fail on index.lock. Pathspecs are
// literal: a path is a path, never a pattern.
func run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=false", "-c", "color.ui=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, connect.NewError(connect.CodeFailedPrecondition, cmp.Or(strings.TrimSpace(stderr.String()), err.Error())).WithCause(err)
	}
	return out, nil
}

// exitCode is the exit status of the git that failed with err, or -1.
func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// workTree is the work tree a directory lies in.
type workTree struct {
	// root is the top of the work tree; prefix the directory relative to it,
	// "" or ending in "/".
	root, prefix string
	// head is HEAD's abbreviated commit, "" before the first commit.
	head string
}

// base is what HEAD stands for in a diff.
func (t workTree) base() string {
	if t.head == "" {
		return emptyTree
	}
	return "HEAD"
}

// find finds the work tree dir lies in; ok is false when there is none.
func find(ctx context.Context, dir string) (t workTree, ok bool, err error) {
	out, err := run(ctx, dir, "rev-parse", "--show-toplevel", "--show-prefix", "--verify", "-q", "--short", "HEAD")
	switch exitCode(err) {
	case 128:
		return t, false, nil
	case 1:
		// HEAD names no commit yet.
		err = nil
	}
	if err != nil {
		return t, false, err
	}
	lines := strings.Split(string(out), "\n")
	return workTree{root: lines[0], prefix: lines[1], head: lines[2]}, true, nil
}
