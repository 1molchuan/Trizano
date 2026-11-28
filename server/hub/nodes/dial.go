package nodes

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Dialer opens a byte stream to a node daemon.
type Dialer interface {
	Dial(ctx context.Context) (net.Conn, error)
	// Transport describes the route for people, e.g. "local" or "ssh vps-hk".
	Transport() string
}

// CommandDialer reaches a node through a command whose stdio is attached to
// the daemon: `molchuan-node attach` locally, or the same over ssh.
type CommandDialer struct {
	Name        string
	Args        []string
	Description string
}

func (d CommandDialer) Transport() string { return d.Description }

func (d CommandDialer) Dial(ctx context.Context) (net.Conn, error) {
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		stdinR.Close()
		stdinW.Close()
		return nil, err
	}
	cmd := exec.Command(d.Name, d.Args...)
	cmd.Stdin, cmd.Stdout = stdinR, stdoutW
	stderr := &strings.Builder{}
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	stdinR.Close()
	stdoutW.Close()
	if err != nil {
		stdinW.Close()
		stdoutR.Close()
		return nil, err
	}
	c := &stdioConn{cmd: cmd, r: stdoutR, w: stdinW, stderr: stderr, exited: make(chan struct{})}
	go func() {
		c.waitErr = cmd.Wait()
		close(c.exited)
	}()
	return c, nil
}

// stdioConn is a net.Conn over a child process's stdout and stdin.
type stdioConn struct {
	cmd     *exec.Cmd
	r       *os.File
	w       *os.File
	stderr  *strings.Builder
	exited  chan struct{}
	waitErr error
}

func (c *stdioConn) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if err != nil {
		err = c.explain(err)
	}
	return n, err
}

func (c *stdioConn) Write(b []byte) (int, error) { return c.w.Write(b) }

// explain turns a read failure into the reason the command ended, once it has.
func (c *stdioConn) explain(err error) error {
	select {
	case <-c.exited:
	case <-time.After(time.Second):
		return err
	}
	if msg := strings.TrimSpace(c.stderr.String()); msg != "" {
		return errors.New(msg)
	}
	if c.waitErr != nil {
		return c.waitErr
	}
	return err
}

func (c *stdioConn) Close() error {
	c.w.Close()
	c.r.Close()
	syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM)
	<-c.exited
	return nil
}

func (c *stdioConn) LocalAddr() net.Addr                { return stdioAddr{} }
func (c *stdioConn) RemoteAddr() net.Addr               { return stdioAddr{} }
func (c *stdioConn) SetDeadline(t time.Time) error      { return errors.Join(c.r.SetDeadline(t), c.w.SetDeadline(t)) }
func (c *stdioConn) SetReadDeadline(t time.Time) error  { return c.r.SetReadDeadline(t) }
func (c *stdioConn) SetWriteDeadline(t time.Time) error { return c.w.SetWriteDeadline(t) }

type stdioAddr struct{}

func (stdioAddr) Network() string { return "stdio" }
func (stdioAddr) String() string  { return "stdio" }
