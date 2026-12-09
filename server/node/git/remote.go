package git

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// fetchTimeout bounds a fetch: it only reads, so one that has not finished
// by then is a remote that does not answer.
const fetchTimeout = 60 * time.Second

// remoteOps holds the repositories running a remote operation, by git dir.
var remoteOps sync.Map

// lockRemote claims the repository of dir for one remote operation: a second
// one is refused instead of queued, since a person who sees "fetching" does
// not want a pull to start behind it unseen. Work trees of a repository
// share it.
func lockRemote(ctx context.Context, dir string) (unlock func(), err error) {
	out, err := run(ctx, dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	common := strings.TrimSpace(string(out))
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	if _, busy := remoteOps.LoadOrStore(common, struct{}{}); busy {
		return nil, connect.NewError(connect.CodeAborted, "已有一个远程操作在进行，等它结束后再试")
	}
	return func() { remoteOps.Delete(common) }, nil
}

// Fetch updates the remote-tracking branches of remote, of the branch's
// upstream remote when empty, and forgets those the remote deleted.
func Fetch(ctx context.Context, dir, remote string) (*nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	args := []string{"fetch", "--prune"}
	if remote != "" {
		remotes, err := run(ctx, wt.root, "remote")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(strings.Split(string(remotes), "\n"), remote) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "没有名为 %q 的远程", remote)
		}
		args = append(args, remote)
	}
	unlock, err := lockRemote(ctx, wt.root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	timed, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	if _, err := runWrite(timed, wt.root, nil, args...); err != nil {
		if timed.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return nil, remoteFailure(connect.CodeDeadlineExceeded, "获取超时（60 秒），远程没有响应，检查节点的网络后再试",
				&nodev1.GitRemoteFailure{Kind: nodev1.GitRemoteFailure_KIND_NETWORK}, err)
		}
		return nil, classify(err, wt.root, args)
	}
	return Status(ctx, dir)
}

// Pull moves the branch to its upstream when that is ahead of it, and does
// nothing else: a branch that has diverged is refused. serialize runs the
// pull the way the node runs every change of the work tree.
func Pull(ctx context.Context, dir string, serialize func(fn func() error) error) (string, *nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	st, err := Status(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	if st.Upstream == "" {
		return "", nil, connect.NewError(connect.CodeFailedPrecondition,
			"当前没有上游分支，无法拉取。分支还没发布的话，先点“发布分支”；也可以在终端里执行 git branch --set-upstream-to=origin/<分支名> 指定上游")
	}
	unlock, err := lockRemote(ctx, wt.root)
	if err != nil {
		return "", nil, err
	}
	defer unlock()
	args := []string{"pull", "--ff-only", "--no-rebase"}
	var out []byte
	if err := serialize(func() (err error) {
		out, err = runWrite(ctx, wt.root, nil, args...)
		return err
	}); err != nil {
		return "", nil, classifyPull(err, wt.root, args, st.Upstream)
	}
	st, err = Status(ctx, dir)
	return strings.TrimSpace(string(out)), st, err
}

// remoteFailure is a failed remote operation: msg with the failure as a
// detail, and cause underneath.
func remoteFailure(code connect.Code, msg string, failure *nodev1.GitRemoteFailure, cause error) error {
	detail, err := connectproto.NewErrorDetail(failure)
	if err != nil {
		return err
	}
	return connect.NewError(code, msg).WithDetail(detail).WithCause(cause)
}

// classify turns the failure of a git command that talked to the remote into
// one that says what to do about it. A failure it does not know stays git's
// own message. dir and args are the command, for the line to run in a
// terminal.
func classify(err error, dir string, args []string) error {
	stderr := message(err)
	cause := "（git：" + lastLine(stderr) + "）"
	command := terminalCommand(dir, args)
	var (
		code    connect.Code
		msg     string
		failure = &nodev1.GitRemoteFailure{}
	)
	switch lower := strings.ToLower(stderr); {
	case containsAny(lower, "host key verification failed", "remote host identification has changed"):
		code, msg = connect.CodePermissionDenied, "无法确认远程主机的密钥。请在这台机器的终端里执行 "+command+"，核对并确认主机密钥后再试"+cause
		failure.Kind, failure.TerminalCommand = nodev1.GitRemoteFailure_KIND_HOST_KEY, command
	case containsAny(lower, "could not read username", "could not read password", "authentication failed", "terminal prompts disabled",
		"permission denied (publickey", "requested url returned error: 401", "invalid username or password"):
		code, msg = connect.CodeUnauthenticated, "远程仓库需要认证，这台机器上的 git 没有可用的凭据（节点不会弹出输入框）。请在这台机器的终端里执行 "+command+"，按提示登录或配置凭据后再试"+cause
		failure.Kind, failure.TerminalCommand = nodev1.GitRemoteFailure_KIND_AUTH, command
	case containsAny(lower, "could not resolve host", "failed to connect", "connection timed out", "connection refused", "connection reset",
		"network is unreachable", "operation timed out", "could not resolve hostname", "no route to host"):
		code, msg = connect.CodeUnavailable, "无法连接远程仓库，检查这台机器的网络后再试"+cause
		failure.Kind = nodev1.GitRemoteFailure_KIND_NETWORK
	default:
		return err
	}
	return remoteFailure(code, msg, failure, err)
}

// classifyPull is classify for a pull, which also fails for reasons of the
// work tree and the branch, as git words them: upstream is the branch's.
func classifyPull(err error, dir string, args []string, upstream string) error {
	lower := strings.ToLower(message(err))
	switch {
	case containsAny(lower, "not possible to fast-forward", "diverging branches"):
		return connect.NewError(connect.CodeAborted, fmt.Sprintf("本地分支和 %s 已经分叉，只能快进拉取。请在终端里用 git rebase %s 或 git merge %s 合并后再试", upstream, upstream, upstream)).WithCause(err)
	case strings.Contains(lower, "would be overwritten by"):
		return connect.NewError(connect.CodeFailedPrecondition, "拉取会覆盖本地的改动。先提交这些改动，或用 git stash 收起来，再拉取").WithCause(err)
	}
	return classify(err, dir, args)
}

// terminalCommand is the line that runs the git command again in a terminal.
func terminalCommand(dir string, args []string) string {
	return "git -C " + shellQuote(dir) + " " + strings.Join(args, " ")
}

// shellQuote quotes a path for the shell of the node's terminals: single
// quotes for sh, double quotes for PowerShell and cmd on Windows.
func shellQuote(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool {
		return !strings.ContainsRune(safePath, r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		return s
	}
	if runtime.GOOS == "windows" {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// safePath is the punctuation a path can have and need no quoting.
const safePath = "_./:@%+=,-\\"

// message is what a failure says: a Connect error's message, else its text.
func message(err error) string {
	if ce := new(connect.Error); errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

func containsAny(s string, subs ...string) bool {
	return slices.ContainsFunc(subs, func(sub string) bool { return strings.Contains(s, sub) })
}

// lastLine is the last line of git's complaint, which says what failed.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
