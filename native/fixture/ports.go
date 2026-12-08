package fixture

import (
	"context"
	"io"
	"net/http"
	"slices"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The nodes' listening ports and background tasks' output: what the
// services pane's watch streams, and what a task row's output shows.

// portSet is the listening ports of one node, which a stream follows.
type portSet struct {
	mu   sync.Mutex
	list []*nodev1.ListeningPort
	// failure ends the stream with it; changed closes as list or failure
	// changes, which wakes the streams.
	failure error
	changed chan struct{}
	// killed are the pids KillPort was asked to stop, and streams how many
	// streams follow the set.
	killed      []uint32
	streams     int
	killFailure error
}

// ports are the sets of the nodes, by id.
type ports struct {
	mu   sync.Mutex
	sets map[string]*portSet
}

func (p *ports) of(node string) *portSet {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sets == nil {
		p.sets = map[string]*portSet{}
	}
	if p.sets[node] == nil {
		p.sets[node] = &portSet{changed: make(chan struct{})}
	}
	return p.sets[node]
}

// set changes the set under its lock and wakes the streams.
func (s *portSet) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
	close(s.changed)
	s.changed = make(chan struct{})
}

// SetPorts replaces the listening ports of a node, which its streams tell
// at once.
func SetPorts(act state.Actions, node string, list ...*nodev1.ListeningPort) {
	s := act.(*actions).ports.of(node)
	s.set(func() { s.list, s.failure = list, nil })
}

// FailPorts ends the streams of a node's ports with err.
func FailPorts(act state.Actions, node string, err error) {
	s := act.(*actions).ports.of(node)
	s.set(func() { s.failure = err })
}

// FailKill makes the node refuse to stop a process with err.
func FailKill(act state.Actions, node string, err error) {
	s := act.(*actions).ports.of(node)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.killFailure = err
}

// Killed are the pids of a node that KillPort was asked to stop.
func Killed(act state.Actions, node string) []uint32 {
	s := act.(*actions).ports.of(node)
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.killed)
}

// PortStreams is how many streams follow a node's ports now.
func PortStreams(act state.Actions, node string) int {
	s := act.(*actions).ports.of(node)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.streams
}

// Async makes the actions' scopes run their calls off the main thread, as
// a hub's do, and the ports' streams stay open to tell each change: for
// the views that follow a stream. Without it a call runs at once on the
// main thread, where a stream that waited would never return, so a port
// stream tells what the node has and ends.
func Async(act state.Actions) state.Actions {
	act.(*actions).async = true
	return act
}

// portService is a node's PortService.
type portService struct {
	a *actions
	s *portSet
}

func (p portService) WatchPorts(ctx context.Context, _ *nodev1.WatchPortsRequest, stream nodev1connect.PortServiceWatchPortsServerStream) error {
	count := func(by int) {
		p.s.mu.Lock()
		defer p.s.mu.Unlock()
		p.s.streams += by
	}
	count(1)
	defer count(-1)
	for {
		p.s.mu.Lock()
		list, failure, changed := slices.Clone(p.s.list), p.s.failure, p.s.changed
		p.s.mu.Unlock()
		if failure != nil {
			return failure
		}
		if err := stream.Send(&nodev1.WatchPortsResponse{Ports: list}); err != nil {
			return err
		}
		if !p.a.async {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// KillPort ends the process of the port, which the node's next snapshot
// lacks.
func (p portService) KillPort(_ context.Context, req *nodev1.KillPortRequest) (*nodev1.KillPortResponse, error) {
	p.s.mu.Lock()
	failure := p.s.killFailure
	p.s.mu.Unlock()
	if failure != nil {
		return nil, failure
	}
	p.s.set(func() {
		p.s.killed = append(p.s.killed, req.GetPid())
		p.s.list = slices.DeleteFunc(slices.Clone(p.s.list), func(l *nodev1.ListeningPort) bool { return l.GetPid() == req.GetPid() })
	})
	return &nodev1.KillPortResponse{}, nil
}

// portsClient is the PortService of a node, served from memory.
func (a *actions) portsClient(node string) nodev1connect.PortServiceClient {
	server := connect.NewServer()
	nodev1connect.RegisterPortServiceHandler(server, portService{a: a, s: a.ports.of(node)})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	return nodev1connect.NewPortServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: inMemory{mux}}, hubURL)))
}

// inMemory carries requests to a handler without a network, its response a
// pipe a stream's messages go through.
type inMemory struct{ http.Handler }

func (m inMemory) RoundTrip(req *http.Request) (*http.Response, error) {
	pr, pw := io.Pipe()
	w := &pipeWriter{header: http.Header{}, pw: pw, started: make(chan struct{})}
	go func() {
		m.ServeHTTP(w, req)
		w.WriteHeader(http.StatusOK)
		pw.Close()
	}()
	select {
	case <-w.started:
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	return &http.Response{StatusCode: w.status, Status: http.StatusText(w.status), Header: w.header, Body: pr, Request: req}, nil
}

type pipeWriter struct {
	header  http.Header
	pw      *io.PipeWriter
	once    sync.Once
	status  int
	started chan struct{}
}

func (w *pipeWriter) Header() http.Header { return w.header }

func (w *pipeWriter) WriteHeader(status int) {
	w.once.Do(func() {
		w.status = status
		close(w.started)
	})
}

func (w *pipeWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.pw.Write(b)
}

// Flush has nothing to do: a pipe hands over what is written.
func (w *pipeWriter) Flush() {}

// taskOutput is what GetTaskOutput answers for a task, or its failure.
type taskOutput struct {
	text string
	err  error
}

// SetTaskOutput sets what a node's task answers GetTaskOutput with: the
// text, or with err the failure.
func SetTaskOutput(act state.Actions, task, text string, err error) {
	a := act.(*actions)
	if a.outputs == nil {
		a.outputs = map[string]taskOutput{}
	}
	a.outputs[task] = taskOutput{text, err}
}

// FailStop makes the nodes refuse to stop a task with err, or with nil
// stop it again.
func FailStop(act state.Actions, err error) { act.(*actions).stopFailure = err }

// Stopped are the tasks StopTask was asked to stop.
func Stopped(act state.Actions) []string { return slices.Clone(act.(*actions).stopped) }

func (s sessions) GetTaskOutput(_ context.Context, req *nodev1.GetTaskOutputRequest) (*nodev1.GetTaskOutputResponse, error) {
	out := s.a.outputs[req.GetName()]
	return &nodev1.GetTaskOutputResponse{Text: out.text}, out.err
}

// StopTask ends the task as stopped, as the node's event would tell.
func (s sessions) StopTask(_ context.Context, req *nodev1.StopTaskRequest) (*nodev1.StopTaskResponse, error) {
	if s.a.stopFailure != nil {
		return nil, s.a.stopFailure
	}
	s.a.stopped = append(s.a.stopped, req.GetName())
	for _, t := range s.n.Tasks.Peek() {
		if t.Name == req.GetName() {
			info := proto.Clone(t.Info.Peek()).(*nodev1.Task)
			info.State, info.EndTime = nodev1.TaskState_TASK_STATE_STOPPED, timestamppb.Now()
			t.Info.Set(info)
		}
	}
	return &nodev1.StopTaskResponse{}, nil
}

// WithdrawOnInterrupt makes an interrupt take back a message of text, as it
// does a turn that held nothing but thinking.
func WithdrawOnInterrupt(act state.Actions, text string) {
	act.(*actions).withdrawn = &nodev1.UserMessage{Text: text}
}
