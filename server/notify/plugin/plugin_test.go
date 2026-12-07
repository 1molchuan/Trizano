package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeChannel implements every interface; it closes its window after the
// first send and calls back into the host the way real channels do.
type fakeChannel struct {
	values map[string]string
	state  json.RawMessage
	sent   int
	codes  chan string
}

func (f *fakeChannel) Check(context.Context) (string, error) { return "@" + f.values["token"], nil }

func (f *fakeChannel) Send(_ context.Context, to string, n Notice, route int64) (Ref, error) {
	f.sent++
	if f.sent > 1 {
		return Ref{}, ErrWindowClosed
	}
	return Ref{Chat: to, Message: n.Title}, nil
}

func (f *fakeChannel) Edit(_ context.Context, ref Ref, n Notice) error {
	if n.Handled == "" {
		return errors.New("编辑时没有 handled")
	}
	return nil
}

func (f *fakeChannel) Receive(ctx context.Context, h Host) error {
	h.State(Ready, nil)
	from := From{Chat: "c", User: "u"}
	reply := h.Text(ctx, from, "m1", "hi") + "|" + h.Press(ctx, from, 7, 1)
	if err := h.SaveState(ctx, json.RawMessage(`{"cursor":"`+reply+`"}`)); err != nil {
		return err
	}
	h.Window(Window{Sent: 1, Limit: 10})
	<-ctx.Done()
	return nil
}

func (f *fakeChannel) BindQR(ctx context.Context, h Host) error {
	h.BindProgress(BindProgress{QR: []byte{0x89, 'P'}, URL: "https://qr"})
	h.BindProgress(BindProgress{NeedsCode: true})
	code := <-f.codes
	return h.Bound(ctx, map[string]string{"token": "t-" + code}, Binding{Chat: "c", User: "u"})
}

func (f *fakeChannel) SubmitCode(_ context.Context, code string) error {
	f.codes <- code
	return nil
}

// recordingHost answers callbacks and records what it got.
type recordingHost struct {
	mu       sync.Mutex
	states   []State
	saved    string
	windows  []Window
	progress []BindProgress
	secrets  map[string]string
	saveDone chan struct{}
}

func (h *recordingHost) State(s State, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.states = append(h.states, s)
}

func (h *recordingHost) Text(_ context.Context, from From, quoted, text string) string {
	return from.User + ":" + quoted + ":" + text
}

func (h *recordingHost) Press(_ context.Context, _ From, route int64, idx int) string {
	if route == 7 && idx == 1 {
		return "pressed"
	}
	return "wrong"
}

func (h *recordingHost) SaveState(_ context.Context, state json.RawMessage) error {
	h.mu.Lock()
	h.saved = string(state)
	h.mu.Unlock()
	close(h.saveDone)
	return nil
}

func (h *recordingHost) Window(w Window) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.windows = append(h.windows, w)
}

func (h *recordingHost) BindProgress(p BindProgress) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.progress = append(h.progress, p)
}

func (h *recordingHost) Bound(_ context.Context, secrets map[string]string, _ Binding) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.secrets = secrets
	return nil
}

// connectPipes runs serve and a Process over in-memory pipes.
func connectPipes(t *testing.T, host Host, info Info, open Open) *Process {
	t.Helper()
	toPluginR, toPluginW := io.Pipe()
	toHubR, toHubW := io.Pipe()
	exited := make(chan struct{})
	p := newProcess("fake", host, toPluginW, exited)
	go func() {
		err := serve(toPluginR, toHubW, info, open)
		toHubW.Close()
		p.exit(err)
	}()
	go p.read(toHubR)
	t.Cleanup(func() { p.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := p.initialize(ctx); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return p
}

func TestRoundTrip(t *testing.T) {
	info := Info{
		Name: "fake", Title: "假渠道", Version: "1",
		Fields: []Field{{Key: "token", Label: "Token", Type: FieldSecret, ShowIfKey: "mode", ShowIfValues: []string{"a"}}},
		Caps:   Caps{Receive: true, Edit: true, BindQR: true, Window: true},
	}
	var ch *fakeChannel
	open := func(values map[string]string, state json.RawMessage) (Channel, error) {
		ch = &fakeChannel{values: values, state: state, codes: make(chan string, 1)}
		return ch, nil
	}
	host := &recordingHost{saveDone: make(chan struct{})}
	p := connectPipes(t, host, info, open)
	ctx := t.Context()

	if !reflect.DeepEqual(p.Info, info) {
		t.Fatalf("info = %+v, want %+v", p.Info, info)
	}
	if err := p.Open(ctx, map[string]string{"token": "bot"}, json.RawMessage(`{"cursor":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if string(ch.state) != `{"cursor":"x"}` {
		t.Fatalf("state = %s", ch.state)
	}
	if bot, err := p.Check(ctx); err != nil || bot != "@bot" {
		t.Fatalf("check = %q, %v", bot, err)
	}

	ref, err := p.Send(ctx, "chat", Notice{Kind: KindInput, Title: "t", Buttons: []string{"a", "b"}}, 3)
	if err != nil || ref != (Ref{Chat: "chat", Message: "t"}) {
		t.Fatalf("send = %+v, %v", ref, err)
	}
	if _, err := p.Send(ctx, "chat", Notice{Title: "t2"}, 4); !errors.Is(err, ErrWindowClosed) {
		t.Fatalf("second send err = %v, want ErrWindowClosed", err)
	}
	if err := p.Edit(ctx, ref, Notice{}); err == nil || err.Error() != "编辑时没有 handled" {
		t.Fatalf("edit err = %v, want the plugin's message", err)
	}

	// Receive calls back into the host, saves state, and ends on cancel.
	recvCtx, stopRecv := context.WithCancel(ctx)
	recvDone := make(chan error, 1)
	go func() { recvDone <- p.Receive(recvCtx) }()
	<-host.saveDone
	stopRecv()
	if err := <-recvDone; err != nil {
		t.Fatalf("receive: %v", err)
	}
	host.mu.Lock()
	if host.saved != `{"cursor":"u:m1:hi|pressed"}` || len(host.states) != 1 || host.states[0] != Ready {
		t.Fatalf("saved %q, states %v", host.saved, host.states)
	}
	host.mu.Unlock()

	// A QR binding reports progress, takes the code and ends with Bound.
	bindDone := make(chan error, 1)
	go func() { bindDone <- p.BindQR(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		host.mu.Lock()
		n := len(host.progress)
		host.mu.Unlock()
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no bind progress")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := p.SubmitCode(ctx, "42"); err != nil {
		t.Fatal(err)
	}
	if err := <-bindDone; err != nil {
		t.Fatalf("bindQR: %v", err)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if string(host.progress[0].QR) != "\x89P" || host.progress[0].URL != "https://qr" || !host.progress[1].NeedsCode {
		t.Fatalf("progress = %+v", host.progress)
	}
	if host.secrets["token"] != "t-42" || len(host.windows) != 1 || host.windows[0].Limit != 10 {
		t.Fatalf("secrets %v, windows %+v", host.secrets, host.windows)
	}
}

func TestProtocolMismatch(t *testing.T) {
	toPluginR, toPluginW := io.Pipe()
	toHubR, toHubW := io.Pipe()
	exited := make(chan struct{})
	p := newProcess("old", nil, toPluginW, exited)
	go func() {
		err := serve(toPluginR, toHubW, Info{Name: "old"}, nil)
		toHubW.Close()
		p.exit(err)
	}()
	go p.read(toHubR)
	defer p.Close()
	raw, err := p.peer.CallContext(t.Context(), methodInitialize, initializeParams{Protocol: Protocol + 1})
	if err == nil {
		t.Fatalf("initialize with another protocol = %s, want an error", raw)
	}
}

func TestStartProgram(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "echoplugin")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/echoplugin").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	var mu sync.Mutex
	var logged []string
	p, err := Start(t.Context(), bin, &recordingHost{}, func(line string) {
		mu.Lock()
		defer mu.Unlock()
		logged = append(logged, line)
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Info.Name != "echo" {
		t.Fatalf("info = %+v", p.Info)
	}
	if err := p.Open(t.Context(), map[string]string{"token": "abc"}, nil); err != nil {
		t.Fatal(err)
	}
	if bot, err := p.Check(t.Context()); err != nil || bot != "@abc" {
		t.Fatalf("check = %q, %v", bot, err)
	}
	p.Close()
	<-p.Exited()
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(logged, "opened abc") {
		t.Fatalf("stdout prints should reach the log, got %q", logged)
	}
	if _, err := p.Check(t.Context()); err == nil {
		t.Fatal("check after exit should fail")
	}
}
