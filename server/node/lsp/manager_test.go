package lsp

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

// fakeLSP is the fake language server, built once for the package.
var fakeLSP string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakelsp")
	if err != nil {
		panic(err)
	}
	fakeLSP = filepath.Join(dir, "fakelsp")
	if out, err := exec.Command("go", "build", "-o", fakeLSP, "../../hub/testdata/fakelsp").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("build fakelsp: %v\n%s", err, out))
	}
	shutdownWait = 200 * time.Millisecond
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// fakeClock runs the timers due when the test moves it.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	c    *fakeClock
	at   time.Time
	d    time.Duration
	f    func()
	done bool
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, at: c.now.Add(d), d: d, f: f}
	c.timers = append(c.timers, t)
	return t
}

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	was := !t.done
	t.done = true
	return was
}

// pending are the durations of the timers not yet run, in the order set.
func (c *fakeClock) pending() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []time.Duration
	for _, t := range c.timers {
		if !t.done {
			out = append(out, t.d)
		}
	}
	return out
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	var due []*fakeTimer
	for _, t := range c.timers {
		if !t.done && !t.at.After(c.now) {
			t.done = true
			due = append(due, t)
		}
	}
	c.mu.Unlock()
	slices.SortStableFunc(due, func(a, b *fakeTimer) int { return a.at.Compare(b.at) })
	for _, t := range due {
		t.f()
	}
}

type harness struct {
	t     *testing.T
	m     *Manager
	clock *fakeClock
	root  string
	log   string
	mu    sync.Mutex
	ns    *nodev1.NodeSettings
	// meddle runs before the node writes a file, as another writer would.
	meddle func(path string)
}

// newHarness runs a manager whose servers are the fake: "fake" for .fk
// files and "fake2" for .fk2 files. env is the fake's.
func newHarness(t *testing.T, env ...string) *harness {
	t.Helper()
	h := &harness{t: t, clock: &fakeClock{now: time.Unix(1_000_000, 0)}, root: t.TempDir(), log: filepath.Join(t.TempDir(), "fakelsp.jsonl")}
	env = append(env, "FAKELSP_LOG="+h.log)
	h.ns = &nodev1.NodeSettings{LanguageServers: map[string]*nodev1.LanguageServerSettings{
		"fake":  {Command: fakeLSP, Languages: []string{"fakelang"}, FileTypes: []string{".fk"}, Env: env},
		"fake2": {Command: fakeLSP, Languages: []string{"fakelang2"}, FileTypes: []string{".fk2"}, Env: env},
	}}
	h.m = NewManager(h.settings, h.write, h.clock)
	t.Cleanup(h.m.Close)
	return h
}

func (h *harness) settings() *nodev1.NodeSettings {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ns
}

// write writes a file of the workspace as the node does for code actions.
func (h *harness) write(_ context.Context, _, path, text, sha string) error {
	if h.meddle != nil {
		h.meddle(path)
	}
	_, _, err := files.Write(h.root, path, text, "", sha, false)
	return err
}

func (h *harness) set(f func(*nodev1.NodeSettings)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f(h.ns)
}

type watcher struct {
	h      *harness
	lease  string
	events chan *nodev1.WatchLanguageResponse
}

func (h *harness) watch(enc nodev1.PositionEncoding) *watcher {
	h.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &watcher{h: h, events: make(chan *nodev1.WatchLanguageResponse, 1024)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.m.Watch(ctx, "workspaces/w", h.root, enc, func(ev *nodev1.WatchLanguageResponse) error {
			w.events <- ev
			return nil
		})
	}()
	h.t.Cleanup(func() {
		cancel()
		<-done
	})
	w.lease = w.next(func(ev *nodev1.WatchLanguageResponse) bool { return ev.GetLease() != "" }).GetLease()
	return w
}

// next is the first event from now on that match takes.
func (w *watcher) next(match func(*nodev1.WatchLanguageResponse) bool) *nodev1.WatchLanguageResponse {
	w.h.t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev := <-w.events:
			if match(ev) {
				return ev
			}
		case <-timeout:
			w.h.t.Fatal("timed out waiting for an event")
		}
	}
}

func (w *watcher) state(name string, state nodev1.LanguageServerState) *nodev1.LanguageServerStatus {
	w.h.t.Helper()
	return w.next(func(ev *nodev1.WatchLanguageResponse) bool {
		return ev.GetStatus().GetName() == name && ev.GetStatus().GetState() == state
	}).GetStatus()
}

func (w *watcher) diagnostics(path string) *nodev1.DocumentDiagnostics {
	w.h.t.Helper()
	return w.next(func(ev *nodev1.WatchLanguageResponse) bool {
		return ev.GetDiagnostics().GetPath() == path && len(ev.GetDiagnostics().GetItems()) > 0
	}).GetDiagnostics()
}

func (w *watcher) ref(path string) *nodev1.DocumentRef {
	return &nodev1.DocumentRef{Lease: w.lease, Path: path}
}

func (w *watcher) open(path, text string) *nodev1.OpenDocumentResponse {
	w.h.t.Helper()
	res, err := w.h.m.OpenDocument(context.Background(), &nodev1.OpenDocumentRequest{Doc: w.ref(path), Text: text})
	if err != nil {
		w.h.t.Fatal(err)
	}
	return res
}

func (w *watcher) close(path string) {
	w.h.t.Helper()
	if err := w.h.m.CloseDocument(context.Background(), &nodev1.CloseDocumentRequest{Doc: w.ref(path)}); err != nil {
		w.h.t.Fatal(err)
	}
}

func (w *watcher) hover(path string, version int64) (*nodev1.HoverResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return w.h.m.Hover(ctx, &nodev1.HoverRequest{Doc: w.ref(path), Version: version, Position: &nodev1.Position{}})
}

type logged struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// logged is what the fake servers got, in order.
func (h *harness) logged() []logged {
	h.t.Helper()
	f, err := os.Open(h.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	var out []logged
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var l logged
		if json.Unmarshal(scanner.Bytes(), &l) == nil {
			out = append(out, l)
		}
	}
	return out
}

func (h *harness) count(method string) int {
	n := 0
	for _, l := range h.logged() {
		if l.Method == method {
			n++
		}
	}
	return n
}

// waitLogged waits until the fakes got method n times.
func (h *harness) waitLogged(method string, n int) []logged {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var got []logged
		for _, l := range h.logged() {
			if l.Method == method {
				got = append(got, l)
			}
		}
		if len(got) >= n {
			return got
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("the fake got %s %d times, want %d", method, len(got), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// settle waits until the manager handled what was posted to it before.
func (h *harness) settle() {
	h.m.Serving(context.Background(), "")
}

// TestLazyStartSharedProcess: a server starts with the first document of
// its language, two clients share its process, and it is told a document
// closed only when the last client closed it.
func TestLazyStartSharedProcess(t *testing.T) {
	h := newHarness(t)
	a, b := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16), h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	if res := a.open("notes.txt", "x"); res.Server != "" {
		t.Fatalf("a file no server serves opened with %v", res)
	}
	if h.count("start") != 0 {
		t.Fatal("a server started before any document of its language opened")
	}
	if res := a.open("a.fk", "x"); res.Version != 1 || res.Server != "fake" || res.Language != "fakelang" {
		t.Fatalf("open %v", res)
	}
	a.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	if res := b.open("a.fk", "x"); res.Version != 1 {
		t.Fatalf("second open of the same text %v", res)
	}
	a.close("a.fk")
	if _, err := b.hover("a.fk", 1); err != nil {
		t.Fatal(err)
	}
	if n, closed := h.count("start"), h.count("textDocument/didClose"); n != 1 || closed != 0 {
		t.Fatalf("%d processes, %d closes with one client left", n, closed)
	}
	b.close("a.fk")
	h.waitLogged("textDocument/didClose", 1)
	if n := h.count("textDocument/didOpen"); n != 1 {
		t.Errorf("the document opened %d times for the server", n)
	}
}

// TestWriterRule: the last client to send text writes the document; another
// client's edits on an older version are refused until it sends its whole
// text; when the writer closes, the server sees the disk again.
func TestWriterRule(t *testing.T) {
	h := newHarness(t)
	if err := os.WriteFile(filepath.Join(h.root, "a.fk"), []byte("on disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, b := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16), h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	a.open("a.fk", "on disk")
	b.open("a.fk", "on disk")
	a.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	edit := []*nodev1.TextEdit{{Range: &nodev1.Range{Start: &nodev1.Position{Character: 0}, End: &nodev1.Position{Character: 2}}, Text: "in"}}
	res, err := h.m.ChangeDocument(context.Background(), &nodev1.ChangeDocumentRequest{Doc: a.ref("a.fk"), BaseVersion: 1, Edits: edit})
	if err != nil || res.Version != 2 {
		t.Fatalf("a's change: %v, %v", res, err)
	}
	_, err = h.m.ChangeDocument(context.Background(), &nodev1.ChangeDocumentRequest{Doc: b.ref("a.fk"), BaseVersion: 1, Edits: edit})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("b's change on version 1: %v", err)
	}
	text := "b's text"
	if res, err = h.m.ChangeDocument(context.Background(), &nodev1.ChangeDocumentRequest{Doc: b.ref("a.fk"), Text: &text}); err != nil || res.Version != 3 {
		t.Fatalf("b's whole text: %v, %v", res, err)
	}
	if _, err := a.hover("a.fk", 2); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("a asking about version 2: %v", err)
	}
	if _, err := b.hover("a.fk", 3); err != nil {
		t.Fatal(err)
	}
	b.close("a.fk")
	changes := h.waitLogged("textDocument/didChange", 3)
	var last struct {
		TextDocument struct {
			Version int64 `json:"version"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Text string `json:"text"`
		} `json:"contentChanges"`
	}
	json.Unmarshal(changes[2].Params, &last)
	if last.TextDocument.Version != 4 || len(last.ContentChanges) != 1 || last.ContentChanges[0].Text != "on disk" {
		t.Errorf("after the writer closed the server got %s", changes[2].Params)
	}
}

// TestDiagnosticsCarrySHA: diagnostics name the version and the SHA-256 of
// the text they are about, with positions in each lease's encoding.
func TestDiagnosticsCarrySHA(t *testing.T) {
	h := newHarness(t)
	u8, u16 := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8), h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	text := "中 ERROR\n"
	u8.open("a.fk", text)
	sum := sha256.Sum256([]byte(text))
	for _, c := range []struct {
		w          *watcher
		start, end int32
	}{{u8, 4, 9}, {u16, 2, 7}} {
		d := c.w.diagnostics("a.fk")
		item := d.Items[0]
		if d.Server != "fake" || d.Version != 1 || d.Sha256 != hex.EncodeToString(sum[:]) || item.Message != "found ERROR" ||
			item.Code != "7" || item.Severity != nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR ||
			item.Range.Start.Character != c.start || item.Range.End.Character != c.end {
			t.Errorf("diagnostics %v", d)
		}
	}
}

// TestIdleStop: a server stops idleStop after its last document closed and
// starts again with the next one.
func TestIdleStop(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	w.open("a.fk", "x")
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	w.close("a.fk")
	h.clock.advance(idleStop - time.Second)
	h.settle()
	if h.count("shutdown") != 0 {
		t.Fatal("stopped before idleStop")
	}
	h.clock.advance(time.Second)
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED)
	h.waitLogged("exit", 1)
	w.open("a.fk", "x")
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	if n := h.count("start"); n != 2 {
		t.Errorf("%d processes started, want 2", n)
	}
}

// TestCrashBackoff: a server that keeps exiting is restarted after 1, 2 and
// 4 seconds and then stays crashed.
func TestCrashBackoff(t *testing.T) {
	h := newHarness(t, "FAKELSP_CRASH=start")
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	w.open("a.fk", "x")
	for i, delay := range restartBackoff {
		st := w.next(func(ev *nodev1.WatchLanguageResponse) bool { return ev.GetStatus().GetRestarts() == int32(i+1) }).GetStatus()
		if st.State != nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING || !strings.Contains(st.Stderr, "crashing at start") {
			t.Fatalf("after crash %d: %v", i+1, st)
		}
		if pending := h.clock.pending(); !slices.Contains(pending, delay) {
			t.Fatalf("after crash %d the timers are %v, want one of %v", i+1, pending, delay)
		}
		h.clock.advance(delay)
	}
	st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED)
	if st.Restarts != 3 || !strings.Contains(st.Stderr, "crashing at start") || st.Error == "" {
		t.Errorf("crashed %v", st)
	}
	if n := h.count("start"); n != 4 {
		t.Errorf("%d processes started, want 4", n)
	}
	if _, err := w.hover("a.fk", 1); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("asking a crashed server: %v", err)
	}
}

// TestOverMemory: a server whose processes hold more than the limit is
// killed, even one that ignores shutdown, and says why.
func TestOverMemory(t *testing.T) {
	h := newHarness(t, "FAKELSP_HANG=1")
	h.set(func(ns *nodev1.NodeSettings) { ns.LanguageServerMemoryLimit = 32 << 20 })
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	w.open("a.fk", "EATMEM 64")
	w.next(func(ev *nodev1.WatchLanguageResponse) bool { return ev.GetMessage().GetText() == "ate 64 MiB" })
	h.clock.advance(memoryCheck)
	st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY)
	if st.ResidentBytes <= 32<<20 || st.MemoryLimitBytes != 32<<20 || !strings.Contains(st.Error, "超过上限") {
		t.Errorf("over memory %v", st)
	}
	var pid int
	json.Unmarshal(h.waitLogged("start", 1)[0].Params, &pid)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if rss, err := residentBytes(pid); err == nil && rss == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the server's processes were not killed")
		}
	}
}

// TestServerLimit: when as many servers run as allowed, the one idle longest
// stops for another; when none is idle, the other may not start.
func TestServerLimit(t *testing.T) {
	h := newHarness(t)
	h.set(func(ns *nodev1.NodeSettings) { ns.MaxLanguageServers = 1 })
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	w.open("a.fk", "x")
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	w.close("a.fk")
	h.clock.advance(time.Second)
	w.open("b.fk2", "x")
	st := w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED)
	if !strings.Contains(st.Error, "fake2") {
		t.Errorf("stopped %v", st)
	}
	w.state("fake2", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	_, err := h.m.OpenDocument(context.Background(), &nodev1.OpenDocumentRequest{Doc: w.ref("a.fk"), Text: "x"})
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Errorf("opening while the only server is busy: %v", err)
	}
}

// TestFilesChangedCoalesced: changed files reach each server of their
// workspace in one notification, a file's changes merged.
func TestFilesChangedCoalesced(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF16)
	w.open("a.fk", "x")
	w.state("fake", nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY)
	b, c := filepath.Join(h.root, "b.go"), filepath.Join(h.root, "c.go")
	h.m.FilesChanged([]FileChange{{Path: b, Kind: FileCreated}})
	h.m.FilesChanged([]FileChange{{Path: b, Kind: FileChanged}, {Path: c, Kind: FileDeleted}, {Path: filepath.Join(t.TempDir(), "elsewhere.go"), Kind: FileChanged}})
	h.settle()
	h.clock.advance(watchDelay)
	got := h.waitLogged("workspace/didChangeWatchedFiles", 1)
	var params struct {
		Changes []struct {
			URI  string `json:"uri"`
			Type int    `json:"type"`
		} `json:"changes"`
	}
	json.Unmarshal(got[0].Params, &params)
	want := fmt.Sprintf("[{%s %d} {%s %d}]", fileURI(b), FileCreated, fileURI(c), FileDeleted)
	if fmt.Sprint(params.Changes) != want {
		t.Errorf("changes %v, want %s", params.Changes, want)
	}
	h.settle()
	if n := h.count("workspace/didChangeWatchedFiles"); n != 1 {
		t.Errorf("%d notifications, want 1", n)
	}
}
