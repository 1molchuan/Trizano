// Package proc runs an agent CLI that speaks newline-delimited JSON over stdio.
package proc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/1molchuan/trizano/server/internal/sysproc"
)

const (
	stderrTail   = 8 << 10
	closeTimeout = 3 * time.Second
)

// Process is a running CLI. Writes may come from any goroutine, the one
// reading stdout included, and none waits for the CLI to read: the CLI may
// itself be waiting for its stdout to be read. stdout is read by one
// goroutine through ReadLines.
type Process struct {
	name   string
	group  *sysproc.Group
	stdout *bufio.Reader
	// stdin belongs to the write goroutine.
	stdin io.WriteCloser

	// The lines WriteJSON left for the write goroutine, and why it takes no
	// more: a write failed, or Close or the CLI's exit ended them.
	writeMu  sync.Mutex
	queued   *sync.Cond
	lines    [][]byte
	writeErr error

	stderr *tail
	exited chan struct{}
	err    error
}

// Start launches name with args in dir, in its own process group so Close
// also stops the tools the agent spawned.
func Start(dir, name string, args ...string) (*Process, error) {
	return StartWithEnv(dir, nil, name, args...)
}

// StartWithEnv is Start with extra KEY=VALUE environment entries appended to
// the current process environment. An entry prefixed with "-" (e.g. "-FOO")
// removes that variable from the child environment. On Windows the
// process and those it starts run in a job (sysproc.Start).
func StartWithEnv(dir string, extraEnv []string, name string, args ...string) (*Process, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if len(extraEnv) > 0 {
		scrub := make(map[string]bool)
		var add []string
		for _, kv := range extraEnv {
			if k, ok := strings.CutPrefix(kv, "-"); ok && k != "" {
				scrub[envKey(k)] = true
				continue
			}
			if k, _, ok := strings.Cut(kv, "="); ok {
				scrub[envKey(k)] = true
			}
			add = append(add, kv)
		}
		base := os.Environ()
		env := make([]string, 0, len(base)+len(add))
		for _, kv := range base {
			if k, _, ok := strings.Cut(kv, "="); ok && scrub[envKey(k)] {
				continue
			}
			env = append(env, kv)
		}
		cmd.Env = append(env, add...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p := &Process{
		name:   name,
		stdin:  stdin,
		stdout: bufio.NewReaderSize(stdout, 64<<10),
		stderr: &tail{max: stderrTail},
		exited: make(chan struct{}),
	}
	p.queued = sync.NewCond(&p.writeMu)
	cmd.Stderr = p.stderr
	if p.group, err = sysproc.Start(cmd); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}
	go p.write()
	go p.wait()
	return p, nil
}

func (p *Process) wait() {
	err := p.group.Wait()
	if err != nil {
		err = fmt.Errorf("%s exited: %w%s", p.name, err, p.stderr.suffix())
	}
	p.err = err
	close(p.exited)
	p.endWrites()
}

// WriteJSON queues v as one line for the CLI, in the order of the calls. It
// fails once a write to the CLI failed, or Close or the CLI's exit ended
// them.
func (p *Process) WriteJSON(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if p.writeErr != nil {
		return p.writeErr
	}
	p.lines = append(p.lines, append(line, '\n'))
	p.queued.Signal()
	return nil
}

// write is the write goroutine: it writes the queued lines to stdin, and
// closes it once no more come and those queued are written.
func (p *Process) write() {
	defer p.stdin.Close()
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	for {
		for len(p.lines) == 0 && p.writeErr == nil {
			p.queued.Wait()
		}
		if len(p.lines) == 0 {
			return
		}
		lines := p.lines
		p.lines = nil
		p.writeMu.Unlock()
		var err error
		for _, line := range lines {
			if _, err = p.stdin.Write(line); err != nil {
				break
			}
		}
		p.writeMu.Lock()
		if err != nil {
			p.writeErr, p.lines = err, nil
			return
		}
	}
}

// endWrites has WriteJSON take no more lines.
func (p *Process) endWrites() {
	p.writeMu.Lock()
	if p.writeErr == nil {
		p.writeErr = os.ErrClosed
	}
	p.writeMu.Unlock()
	p.queued.Signal()
}

// ReadLines calls fn with every stdout line until stdout closes or fn fails.
func (p *Process) ReadLines(fn func(line []byte) error) error {
	for {
		line, err := p.stdout.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if ferr := fn(line); ferr != nil {
				return ferr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Wait blocks until the process exits and returns why, including the tail
// of its stderr when it failed.
func (p *Process) Wait() error {
	<-p.exited
	return p.err
}

// Exited is closed once the process has exited.
func (p *Process) Exited() <-chan struct{} { return p.exited }

// Close ends stdin after the lines queued so the CLI can exit on its own,
// then kills the process group if it is still running after a grace period.
func (p *Process) Close() error {
	p.endWrites()
	select {
	case <-p.exited:
	case <-time.After(closeTimeout):
		p.group.Kill()
		<-p.exited
	}
	return nil
}

// Version runs `name --version` and returns its first output line.
func Version(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, "--version").Output()
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.ToValidUTF8(first, "\uFFFD"), nil
}

// Unavailable says, for people, why the CLI name cannot run.
func Unavailable(name string, err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Sprintf("没有安装 %s（PATH 里找不到）", name)
	}
	return fmt.Sprintf("无法运行 %s：%v", name, err)
}

// tail keeps the last max bytes written to it.
type tail struct {
	max int
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(b), nil
}

// suffix is the kept stderr for an error message. It is made UTF-8: the
// CLI may write a legacy code page, and the cut to max bytes may split a
// character.
func (t *tail) suffix() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.ToValidUTF8(strings.TrimSpace(string(t.buf)), "\uFFFD")
	if s == "" {
		return ""
	}
	return ": " + s
}

// envKey is the name of an environment variable as the system compares it:
// on Windows, ignoring case (Path is PATH).
func envKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}
