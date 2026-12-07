package plugin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/1molchuan/trizano/server/internal/sysproc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

const (
	closeTimeout = 3 * time.Second
	// stderrLines is how many last lines of a plugin's stderr say why it
	// exited.
	stderrLines = 5
)

// Process is a running plugin as the hub drives it: one channel. Its methods
// fail once the plugin exited.
type Process struct {
	Info Info

	name   string
	peer   *rpc.Peer
	host   Host
	stdin  io.WriteCloser
	group  *sysproc.Group
	stderr *stderrLog
	// ctx ends when the plugin exited; callbacks run under it.
	ctx    context.Context
	exited chan struct{}
	err    error
}

// Start runs the plugin at path, learns its Info and connects its callbacks
// to host; log gets every line the plugin writes to stderr. host may be nil
// for a plugin started only for its Info.
func Start(ctx context.Context, path string, host Host, log func(line string)) (*Process, error) {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &stderrLog{log: log}
	cmd.Stderr = stderr
	group, err := sysproc.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("启动插件 %s：%w", path, err)
	}
	exited := make(chan struct{})
	p := newProcess(filepath.Base(path), host, stdin, exited)
	p.group, p.stderr = group, stderr
	go func() {
		reason := "没有报错"
		if err := group.Wait(); err != nil {
			reason = err.Error()
		}
		p.exit(fmt.Errorf("插件 %s 退出了（%s）%s", p.name, reason, stderr.last()))
	}()
	go p.read(stdout)
	if err := p.initialize(ctx); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// Describe starts the plugin at path only to learn its Info.
func Describe(ctx context.Context, path string, log func(line string)) (Info, error) {
	p, err := Start(ctx, path, nil, log)
	if err != nil {
		return Info{}, err
	}
	p.Close()
	return p.Info, nil
}

func newProcess(name string, host Host, stdin io.WriteCloser, exited chan struct{}) *Process {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-exited
		cancel()
	}()
	return &Process{
		name:   name,
		peer:   rpc.New(&lineWriter{w: stdin}, exited, "2.0"),
		host:   host,
		stdin:  stdin,
		ctx:    ctx,
		exited: exited,
	}
}

func (p *Process) exit(err error) {
	p.err = err
	close(p.exited)
}

func (p *Process) read(stdout io.Reader) {
	in := bufio.NewReaderSize(stdout, 64<<10)
	for {
		line, err := in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			p.peer.Dispatch(line, p)
		}
		if err != nil {
			return
		}
	}
}

func (p *Process) initialize(ctx context.Context) error {
	var r initializeResult
	if err := p.call(ctx, methodInitialize, initializeParams{Protocol: Protocol}, &r); err != nil {
		return fmt.Errorf("插件 %s 不能初始化：%w", p.name, err)
	}
	if r.Protocol != Protocol {
		return fmt.Errorf("插件 %s 的协议版本是 %d，hub 用的是 %d", p.name, r.Protocol, Protocol)
	}
	p.Info = r.Info
	return nil
}

// call makes one request; error responses come back as plain errors with
// the plugin's message, ErrWindowClosed for a closed reply window.
func (p *Process) call(ctx context.Context, method string, params, out any) error {
	raw, err := p.peer.CallContext(ctx, method, params)
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.Code == codeWindowClosed:
		return ErrWindowClosed
	case errors.As(err, &re):
		return errors.New(re.Message)
	case errors.Is(err, rpc.ErrExited):
		return p.err
	case err != nil:
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Open makes the channel of the configuration in the plugin.
func (p *Process) Open(ctx context.Context, values map[string]string, state json.RawMessage) error {
	return p.call(ctx, methodOpen, openParams{Values: values, State: state}, nil)
}

func (p *Process) Check(ctx context.Context) (string, error) {
	var r checkResult
	err := p.call(ctx, methodCheck, struct{}{}, &r)
	return r.Bot, err
}

func (p *Process) Send(ctx context.Context, to string, n Notice, route int64) (Ref, error) {
	var ref Ref
	err := p.call(ctx, methodSend, sendParams{To: to, Notice: n, Route: route}, &ref)
	return ref, err
}

// Edit needs Info.Caps.Edit.
func (p *Process) Edit(ctx context.Context, ref Ref, n Notice) error {
	return p.call(ctx, methodEdit, editParams{Ref: ref, Notice: n}, nil)
}

// Receive runs the plugin's Receiver until ctx ends (then it returns nil)
// or the receiver fails for good. Needs Info.Caps.Receive.
func (p *Process) Receive(ctx context.Context) error {
	return p.longCall(ctx, methodReceive)
}

// BindQR runs one QR binding until the plugin called Host.Bound (nil), it
// failed, or ctx ended (nil). Needs Info.Caps.BindQR.
func (p *Process) BindQR(ctx context.Context) error {
	return p.longCall(ctx, methodBindQR)
}

func (p *Process) SubmitCode(ctx context.Context, code string) error {
	return p.call(ctx, methodSubmitCode, submitCodeParams{Code: code}, nil)
}

// longCall makes a request that runs until it returns or ctx sends the
// plugin a cancel for it.
func (p *Process) longCall(ctx context.Context, method string) error {
	stop := context.AfterFunc(ctx, func() { p.peer.Notify(methodCancel, cancelParams{Method: method}) })
	defer stop()
	err := p.call(context.Background(), method, struct{}{}, nil)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// Exited is closed once the plugin exited; Err tells why.
func (p *Process) Exited() <-chan struct{} { return p.exited }

// Err is why the plugin exited, with the last lines of its stderr; valid
// once Exited is closed.
func (p *Process) Err() error { return p.err }

// Close ends stdin so the plugin can exit on its own, then kills it if it
// is still running after a grace period.
func (p *Process) Close() error {
	p.stdin.Close()
	select {
	case <-p.exited:
	case <-time.After(closeTimeout):
		if p.group != nil {
			p.group.Kill()
		}
		<-p.exited
	}
	return nil
}

// Request runs each callback of the plugin on its own goroutine, as calls
// into the host may take a while (a node answering a prompt).
func (p *Process) Request(id json.RawMessage, method string, params json.RawMessage) error {
	go func() {
		result, err := p.callback(method, params)
		switch {
		case errors.Is(err, errNoMethod):
			p.peer.ReplyError(id, codeNoMethod, err.Error())
		case err != nil:
			p.peer.ReplyError(id, codeFailed, err.Error())
		default:
			p.peer.Reply(id, result)
		}
	}()
	return nil
}

func (p *Process) callback(method string, params json.RawMessage) (any, error) {
	switch method {
	case methodText:
		var c textParams
		if err := json.Unmarshal(params, &c); err != nil {
			return nil, err
		}
		return replyResult{Reply: p.host.Text(p.ctx, c.From, c.Quoted, c.Text)}, nil
	case methodPress:
		var c pressParams
		if err := json.Unmarshal(params, &c); err != nil {
			return nil, err
		}
		return replyResult{Reply: p.host.Press(p.ctx, c.From, c.Route, c.Index)}, nil
	case methodSaveState:
		var c saveStateParams
		if err := json.Unmarshal(params, &c); err != nil {
			return nil, err
		}
		return nil, p.host.SaveState(p.ctx, c.State)
	case methodBound:
		var c boundParams
		if err := json.Unmarshal(params, &c); err != nil {
			return nil, err
		}
		return nil, p.host.Bound(p.ctx, c.Secrets, c.Binding)
	}
	return nil, fmt.Errorf("%s: %w", method, errNoMethod)
}

func (p *Process) Notification(method string, params json.RawMessage) error {
	switch method {
	case methodState:
		var n stateParams
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		var err error
		if n.Error != "" {
			err = errors.New(n.Error)
		}
		p.host.State(n.State, err)
	case methodWindow:
		var w Window
		if err := json.Unmarshal(params, &w); err != nil {
			return err
		}
		p.host.Window(w)
	case methodProgress:
		var b BindProgress
		if err := json.Unmarshal(params, &b); err != nil {
			return err
		}
		p.host.BindProgress(b)
	}
	return nil
}

// stderrLog hands each line of a plugin's stderr to log and keeps the last
// few to tell why it exited.
type stderrLog struct {
	log func(string)

	mu    sync.Mutex
	part  []byte
	lines []string
}

func (s *stderrLog) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.part = append(s.part, b...)
	for {
		i := bytes.IndexByte(s.part, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(string(s.part[:i]), "\r")
		s.part = s.part[i+1:]
		s.log(line)
		s.lines = append(s.lines, line)
		if len(s.lines) > stderrLines {
			s.lines = s.lines[1:]
		}
	}
	return len(b), nil
}

func (s *stderrLog) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.lines) == 0 {
		return ""
	}
	return "\n" + strings.Join(s.lines, "\n")
}
