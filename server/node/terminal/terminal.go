// Package terminal runs shells on pseudo-terminals for the node's clients.
package terminal

import (
	"bytes"
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/creack/pty"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
)

const (
	// scrollback is how much recent output a newly attached client gets.
	scrollback = 256 << 10
	// viewerBacklog is how many chunks a client may fall behind before it is
	// dropped; it then reattaches and starts from a snapshot.
	viewerBacklog = 512
	killGrace     = 3 * time.Second
)

// Manager holds the node's terminals.
type Manager struct {
	publish func(*nodev1.Event)

	mu    sync.Mutex
	terms map[string]*Terminal
}

func NewManager(publish func(*nodev1.Event)) *Manager {
	return &Manager{publish: publish, terms: make(map[string]*Terminal)}
}

// Terminal is a shell on a pseudo-terminal.
type Terminal struct {
	id        string
	workspace string
	agent     string
	script    string
	created   time.Time
	cmd       *exec.Cmd
	pty       *os.File
	// spoke closes once the shell first prints, done once it is gone.
	spoke chan struct{}
	done  chan struct{}

	mu       sync.Mutex
	title    string
	output   []byte
	viewers  map[chan []byte]struct{}
	exited   bool
	exitCode int32
}

// Spec is what a terminal runs.
type Spec struct {
	Workspace, Dir string
	Size           *nodev1.TerminalSize
	// Agent, when set, runs Argv: that agent's own interactive CLI.
	Agent *nodev1.Agent
	Argv  []string
	// Script, when set, is typed into the login shell as if the person did.
	Script *nodev1.ProjectScript
}

// Create starts the user's login shell in spec.Dir, or the agent's CLI, and
// types the script into the shell.
func (m *Manager) Create(spec Spec) (*nodev1.Terminal, error) {
	shell := cmp.Or(os.Getenv("SHELL"), "/bin/sh")
	title := filepath.Base(shell)
	cmd := exec.Command(shell, "-l")
	if spec.Agent != nil {
		title = spec.Agent.Title
		cmd = exec.Command(spec.Argv[0], spec.Argv[1:]...)
	}
	if spec.Script != nil {
		title = spec.Script.Name
	}
	cmd.Dir = spec.Dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	f, err := pty.StartWithSize(cmd, winsize(spec.Size))
	if err != nil {
		return nil, err
	}
	t := &Terminal{
		id:        ids.New(),
		workspace: spec.Workspace,
		agent:     spec.Agent.GetId(),
		script:    spec.Script.GetId(),
		title:     title,
		created:   time.Now(),
		cmd:       cmd,
		pty:       f,
		spoke:     make(chan struct{}),
		done:      make(chan struct{}),
		viewers:   make(map[chan []byte]struct{}),
	}
	m.mu.Lock()
	m.terms[t.id] = t
	m.mu.Unlock()
	go m.run(t)
	if spec.Script != nil {
		// Typed before the shell's prompt, the line would be echoed by the
		// tty and again by the shell's line editor. The shell runs it and
		// stays when it ends. A write fails only once the terminal is gone,
		// which run reports.
		go func() {
			select {
			case <-t.spoke:
				t.Write([]byte(spec.Script.Command + "\n"))
			case <-t.done:
			}
		}()
	}
	snapshot := t.proto()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Terminal{Terminal: &nodev1.TerminalChanged{Terminal: snapshot}}})
	return snapshot, nil
}

// Rename gives the terminal a title.
func (m *Manager) Rename(name, title string) (*nodev1.Terminal, error) {
	if title == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "终端名不能为空")
	}
	t, err := m.Get(name)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	t.title = title
	t.mu.Unlock()
	snapshot := t.proto()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Terminal{Terminal: &nodev1.TerminalChanged{Terminal: snapshot}}})
	return snapshot, nil
}

// run copies the shell's output to the terminal until the shell and every
// process holding the terminal are gone.
func (m *Manager) run(t *Terminal) {
	buf := make([]byte, 32<<10)
	spoke := t.spoke
	for {
		n, err := t.pty.Read(buf)
		if n > 0 {
			t.emit(bytes.Clone(buf[:n]))
			if spoke != nil {
				close(spoke)
				spoke = nil
			}
		}
		if err != nil {
			break
		}
	}
	t.cmd.Wait()
	t.pty.Close()
	t.mu.Lock()
	t.exited, t.exitCode = true, int32(t.cmd.ProcessState.ExitCode())
	for v := range t.viewers {
		close(v)
	}
	clear(t.viewers)
	t.mu.Unlock()
	close(t.done)
	m.mu.Lock()
	_, listed := m.terms[t.id]
	m.mu.Unlock()
	if listed {
		m.publish(&nodev1.Event{Kind: &nodev1.Event_Terminal{Terminal: &nodev1.TerminalChanged{Terminal: t.proto()}}})
	}
}

func (t *Terminal) emit(chunk []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.output = append(t.output, chunk...)
	if over := len(t.output) - scrollback; over > 0 {
		// Start the kept output on a line, not inside an escape sequence.
		if i := bytes.IndexByte(t.output[over:], '\n'); i >= 0 {
			over += i + 1
		}
		t.output = t.output[over:]
	}
	for v := range t.viewers {
		select {
		case v <- chunk:
		default:
			close(v)
			delete(t.viewers, v)
		}
	}
}

// Attach returns the recent output and a channel of what follows. The
// channel closes when the shell exits, or early when the caller falls too
// far behind; Exited tells which.
func (t *Terminal) Attach() (snapshot []byte, out <-chan []byte, detach func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v := make(chan []byte, viewerBacklog)
	if t.exited {
		close(v)
	} else {
		t.viewers[v] = struct{}{}
	}
	return bytes.Clone(t.output), v, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if _, ok := t.viewers[v]; ok {
			delete(t.viewers, v)
			close(v)
		}
	}
}

// Exited reports whether the shell exited, and its exit code.
func (t *Terminal) Exited() (bool, int32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.exited, t.exitCode
}

func (t *Terminal) Write(input []byte) error {
	_, err := t.pty.Write(input)
	return err
}

func (t *Terminal) Resize(size *nodev1.TerminalSize) error {
	return pty.Setsize(t.pty, winsize(size))
}

func (t *Terminal) proto() *nodev1.Terminal {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := nodev1.TerminalState_TERMINAL_STATE_RUNNING
	if t.exited {
		state = nodev1.TerminalState_TERMINAL_STATE_EXITED
	}
	return &nodev1.Terminal{
		Name:       "terminals/" + t.id,
		Workspace:  t.workspace,
		Agent:      t.agent,
		Title:      t.title,
		State:      state,
		ExitCode:   t.exitCode,
		CreateTime: timestamppb.New(t.created),
		Script:     t.script,
	}
}

func (m *Manager) Get(name string) (*Terminal, error) {
	id, ok := ids.ID("terminals", name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not a terminal name", name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.terms[id]
	if !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "%s not found", name)
	}
	return t, nil
}

// List returns the terminals, oldest first.
func (m *Manager) List() []*nodev1.Terminal {
	m.mu.Lock()
	terms := make([]*Terminal, 0, len(m.terms))
	for _, t := range m.terms {
		terms = append(terms, t)
	}
	m.mu.Unlock()
	slices.SortFunc(terms, func(a, b *Terminal) int { return a.created.Compare(b.created) })
	out := make([]*nodev1.Terminal, 0, len(terms))
	for _, t := range terms {
		out = append(out, t.proto())
	}
	return out
}

// InWorkspace tells whether any terminal runs in the workspace.
func (m *Manager) InWorkspace(workspace string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.terms {
		if t.workspace == workspace {
			return true
		}
	}
	return false
}

// Kill hangs up the terminal's processes, kills those that linger, and
// forgets the terminal.
func (m *Manager) Kill(name string) error {
	t, err := m.Get(name)
	if err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.terms, t.id)
	m.mu.Unlock()
	t.hangUp()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_TerminalRemoved{TerminalRemoved: &nodev1.TerminalRemoved{Name: name}}})
	return nil
}

func (t *Terminal) hangUp() {
	// The shell leads its own process group, which its jobs share unless
	// they made their own.
	pgid := -t.cmd.Process.Pid
	if err := syscall.Kill(pgid, syscall.SIGHUP); errors.Is(err, syscall.ESRCH) {
		<-t.done
		return
	}
	select {
	case <-t.done:
	case <-time.After(killGrace):
		syscall.Kill(pgid, syscall.SIGKILL)
		<-t.done
	}
}

// Close kills every terminal.
func (m *Manager) Close() {
	m.mu.Lock()
	terms := make([]*Terminal, 0, len(m.terms))
	for _, t := range m.terms {
		terms = append(terms, t)
	}
	clear(m.terms)
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, t := range terms {
		wg.Go(t.hangUp)
	}
	wg.Wait()
}

func winsize(size *nodev1.TerminalSize) *pty.Winsize {
	return &pty.Winsize{Cols: uint16(cmp.Or(size.GetCols(), 80)), Rows: uint16(cmp.Or(size.GetRows(), 24))}
}
