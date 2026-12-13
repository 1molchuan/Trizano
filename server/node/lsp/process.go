// Ported from github.com/Licoy/huncrow internal/lsp/process.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/1molchuan/trizano/server/internal/sysproc"
)

// stderrTailSize is how much of a server's stderr a crash reports.
const stderrTailSize = 4 << 10

// process is a running language server: a process group (a job on Windows)
// whose processes all end with it.
type process struct {
	group  *sysproc.Group
	pid    int
	in     *os.File
	out    *os.File
	tail   *stderrTail
	exited chan struct{}
	// waitErr is set before exited closes.
	waitErr error
}

// startProcess starts a server in dir. The pipes are the parent's own, so
// waiting for the process does not close stdout before the reader is done,
// and a child holding them does not delay the wait.
func startProcess(executable string, args, env []string, dir string) (*process, error) {
	var pipes [3][2]*os.File
	for i := range pipes {
		r, w, err := os.Pipe()
		if err != nil {
			closePipes(pipes[:i])
			return nil, err
		}
		pipes[i] = [2]*os.File{r, w}
	}
	cmd := exec.Command(executable, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pipes[0][0], pipes[1][1], pipes[2][1]
	group, err := sysproc.Start(cmd)
	pipes[0][0].Close()
	pipes[1][1].Close()
	pipes[2][1].Close()
	if err != nil {
		pipes[0][1].Close()
		pipes[1][0].Close()
		pipes[2][0].Close()
		return nil, err
	}
	p := &process{group: group, pid: cmd.Process.Pid, in: pipes[0][1], out: pipes[1][0], tail: &stderrTail{}, exited: make(chan struct{})}
	stderr := pipes[2][0]
	go func() {
		io.Copy(p.tail, stderr)
		stderr.Close()
	}()
	go func() {
		p.waitErr = group.Wait()
		// Whatever it left behind holds the pipes open.
		group.Kill()
		p.in.Close()
		p.out.Close()
		close(p.exited)
	}()
	return p, nil
}

func closePipes(pipes [][2]*os.File) {
	for _, pipe := range pipes {
		pipe[0].Close()
		pipe[1].Close()
	}
}

// kill ends the server's processes; exited closes once they are gone.
func (p *process) kill() { p.group.Kill() }

// stderrTail keeps the last stderrTailSize bytes written to it.
type stderrTail struct {
	mu   sync.Mutex
	data []byte
}

func (t *stderrTail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(data) >= stderrTailSize {
		t.data = append(t.data[:0], data[len(data)-stderrTailSize:]...)
	} else {
		if excess := len(t.data) + len(data) - stderrTailSize; excess > 0 {
			t.data = t.data[:copy(t.data, t.data[excess:])]
		}
		t.data = append(t.data, data...)
	}
	return len(data), nil
}

func (t *stderrTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.ToValidUTF8(strings.TrimSpace(string(t.data)), "�")
}
