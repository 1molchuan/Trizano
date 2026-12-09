// Adapted from github.com/Licoy/huncrow internal/format/run.go and
// run_command.go (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for
// Trizano 2026-12-09.

package format

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/sysproc"
)

// Timeout is how long a formatter may run: one that takes longer is stuck, or
// the file is too large to format on demand. A variable for the tests.
var Timeout = 10 * time.Second

const (
	// maxOutput caps what a formatter may write, so one gone wrong cannot
	// fill the node's memory.
	maxOutput = 64 << 20
	// stderrTail is how much of a formatter's stderr is kept, and stderrLines
	// how many of its last lines an error shows: enough for a syntax error's
	// place, little enough to read in a toast.
	stderrTail  = 4 << 10
	stderrLines = 8
	// waitDelay is how long output pipes may stay open after the formatter
	// exits, for a process it left behind that holds them.
	waitDelay = 250 * time.Millisecond
)

// Job is one run of a formatter.
type Job struct {
	// Name is the formatter's name, for messages.
	Name      string
	Formatter *nodev1.FormatterSettings
	// Workspace is the workspace's directory, where the formatter runs, and
	// File the file's path relative to it, with slashes.
	Workspace, File string
	Text            string
	TabSize         int
	InsertSpaces    bool
}

func (j Job) absFile() string { return filepath.Join(j.Workspace, filepath.FromSlash(j.File)) }

// expand is the command's elements with their variables replaced; file is
// what ${file} stands for.
func (j Job) expand(file string) []string {
	r := strings.NewReplacer(
		"${file}", file,
		"${fileBasename}", filepath.Base(file),
		"${fileDirname}", filepath.Dir(file),
		"${workspaceFolder}", j.Workspace,
		"${tabSize}", strconv.Itoa(j.TabSize),
		"${insertSpaces}", strconv.FormatBool(j.InsertSpaces),
	)
	args := make([]string, len(j.Formatter.Command))
	for i, a := range j.Formatter.Command {
		args[i] = r.Replace(a)
	}
	return args
}

// Look finds the program of the formatter's command, which ${workspaceFolder}
// may be part of: a name without a slash is looked for in the workspace's
// node_modules/.bin, then on PATH; a path with one, relative to the workspace
// unless absolute, is the program itself.
func Look(workspace string, f *nodev1.FormatterSettings) (string, error) {
	name := strings.ReplaceAll(f.Command[0], "${workspaceFolder}", workspace)
	if filepath.Base(name) != name {
		if !filepath.IsAbs(name) {
			name = filepath.Join(workspace, name)
		}
		return exec.LookPath(name)
	}
	if p, err := exec.LookPath(filepath.Join(workspace, "node_modules", ".bin", name)); err == nil {
		return p, nil
	}
	return exec.LookPath(name)
}

// Run formats the text of the job and returns it with LF line endings. The
// formatter runs in the workspace with the node's environment and the
// formatter's own variables, and is ended with everything it started when ctx
// ends or after Timeout.
func Run(ctx context.Context, j Job) (string, error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	file := j.absFile()
	inPlace := j.Formatter.Input == "file"
	if inPlace {
		dir, err := os.MkdirTemp("", "trizano-format-")
		if err != nil {
			return "", connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		defer os.RemoveAll(dir)
		file = filepath.Join(dir, filepath.Base(file))
		if err := os.WriteFile(file, []byte(j.Text), 0o600); err != nil {
			return "", connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
	}
	args := j.expand(file)
	program, err := Look(j.Workspace, j.Formatter)
	if err != nil {
		return "", connect.Errorf(connect.CodeFailedPrecondition, "这台机器上没有找到 %s（格式化器 %s 要用它）", j.Formatter.Command[0], j.Name)
	}
	cmd := exec.Command(program, args[1:]...)
	cmd.Dir, cmd.WaitDelay = j.Workspace, waitDelay
	cmd.Env = append(os.Environ(), j.Formatter.Env...)
	var out limited
	out.cancel, out.discard = cancel, inPlace
	var stderr tail
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if !inPlace {
		cmd.Stdin = strings.NewReader(j.Text)
	}
	group, err := sysproc.Start(cmd)
	if err != nil {
		return "", connect.Errorf(connect.CodeAborted, "格式化器 %s 没能启动：%v", j.Name, err)
	}
	done := make(chan error, 1)
	go func() { done <- group.Wait() }()
	select {
	case err = <-done:
	case <-ctx.Done():
		group.Kill()
		err = <-done
	}
	// What it left behind.
	group.Kill()
	switch {
	case parent.Err() != nil:
		return "", parent.Err()
	case out.exceeded:
		return "", connect.Errorf(connect.CodeAborted, "格式化器 %s 的输出超过了 %d MiB", j.Name, maxOutput>>20)
	case ctx.Err() != nil:
		return "", connect.Errorf(connect.CodeDeadlineExceeded, "格式化器 %s 超过 %d 秒还没结束，已停止", j.Name, int(Timeout/time.Second))
	case err != nil:
		return "", connect.Errorf(connect.CodeAborted, "格式化器 %s 失败（%v）：\n%s", j.Name, err, lastLines(stderr.String()))
	}
	text := out.buf.String()
	if inPlace {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
		}
		text = string(b)
	}
	switch {
	case !utf8.ValidString(text):
		return "", connect.Errorf(connect.CodeAborted, "格式化器 %s 的输出不是有效的 UTF-8", j.Name)
	case text == "" && strings.TrimSpace(j.Text) != "":
		return "", connect.Errorf(connect.CodeAborted, "格式化器 %s 的输出是空的，已放弃", j.Name)
	}
	return strings.ReplaceAll(text, "\r\n", "\n"), nil
}

// limited is a formatter's output, up to maxOutput bytes: a write past it
// ends the run.
type limited struct {
	buf      bytes.Buffer
	size     int
	discard  bool
	exceeded bool
	cancel   context.CancelFunc
}

func (l *limited) Write(p []byte) (int, error) {
	if l.size += len(p); l.size > maxOutput {
		l.exceeded = true
		l.cancel()
		return 0, errors.New("output too large")
	}
	if l.discard {
		return len(p), nil
	}
	return l.buf.Write(p)
}

// tail keeps the last stderrTail bytes written to it.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > stderrTail {
		t.b = t.b[len(t.b)-stderrTail:]
	}
	return len(p), nil
}

func (t *tail) String() string { return string(t.b) }

// lastLines is the last stderrLines lines of text, whole.
func lastLines(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > stderrLines {
		lines = lines[len(lines)-stderrLines:]
	}
	return strings.ToValidUTF8(strings.Join(lines, "\n"), "")
}
