package lsp_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lsp-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	node      = "mac-mini"
	workspace = "workspaces/trizano"
	path      = "src/main.go"
)

// rig is a window holding the lease of the workspace trizano while shown,
// over the sample nodes, which answer off the main thread.
type rig struct {
	t     *testing.T
	tt    *ui.Tester
	m     *state.App
	act   state.Actions
	sp    *lsp.Space
	shown *ui.Signal[bool]
}

func newRig(t *testing.T, before func(act state.Actions)) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		store.Use()
		settings.Use().Reset()
		r.m = state.New()
		r.act = fixture.Async(fixture.NewInstant(r.m))
		if before != nil {
			before(r.act)
		}
		r.shown = ui.NewSignal(true)
		cl := lsp.For(r.m, r.act)
		r.sp = cl.Of(node, workspace)
		ui.Show(r.shown.Get, func() { cl.Watch(node, workspace) })
	}, 800, 600)
	t.Cleanup(r.tt.Close)
	return r
}

// until runs frames, as the node's answers come, until cond holds.
func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	for range 1000 {
		r.tt.Frame()
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	calls, _ := fixture.LanguageCalls(r.act, node)
	r.t.Fatalf("%s never; calls %q", what, calls)
}

// open opens the sample's main.go in a buffer of its own, and waits for gopls
// to serve it.
func (r *rig) open(text string) (*lsp.Doc, *editor.Buffer) {
	r.t.Helper()
	buf := editor.NewBuffer(text)
	d := r.sp.Open(path, buf)
	r.until("gopls serves the file", func() bool { return d.Server.Peek() == "gopls" })
	return d, buf
}

func (r *rig) type_(buf *editor.Buffer, d *lsp.Doc, at int, text string) {
	buf.Edit(editor.Edit{Start: at, End: at, Text: text})
	d.Changed()
}

// synced waits for the node to hold the buffer's text.
func (r *rig) synced(buf *editor.Buffer) {
	r.t.Helper()
	r.until("the node holds the text", func() bool {
		text, _ := fixture.DocumentText(r.act, node, workspace, path)
		return text == buf.String()
	})
}

func count(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// The lease is taken as the workspace is watched; the node going ends it, and
// the next lease opens the documents again with their whole text, what was
// typed meanwhile in it.
func TestLeaseAndReopenAfterDrop(t *testing.T) {
	r := newRig(t, nil)
	r.until("a lease", func() bool { return r.sp.Lease.Peek() != "" })
	first := r.sp.Lease.Peek()
	d, buf := r.open("package main\n")

	fixture.DropLanguage(r.act, node)
	r.until("the lease ends", func() bool { return r.sp.Lease.Peek() == "" })
	if d.Server.Peek() != "" {
		t.Fatalf("server %q without a lease", d.Server.Peek())
	}
	r.type_(buf, d, len("package main\n"), "func ERROR() {}\n")
	fixture.Reload(r.act, node, false)
	r.until("a new lease", func() bool { return r.sp.Lease.Peek() != "" && r.sp.Lease.Peek() != first })
	r.until("gopls serves the file again", func() bool { return d.Server.Peek() == "gopls" })
	r.synced(buf)
	calls, _ := fixture.LanguageCalls(r.act, node)
	if count(calls, "open "+path) != 2 || count(calls, "change") != 0 {
		t.Fatalf("calls %q, want the file opened twice, whole", calls)
	}
	r.until("the diagnostics of the text typed", func() bool { return len(r.sp.DiagnosticsOf(path)) == 1 })

	// Leaving the workspace lets the lease go.
	r.shown.Set(false)
	r.tt.Frame()
	if r.sp.Lease.Peek() != "" {
		t.Fatal("the lease outlived the view")
	}
}

// Changes go one after the other, what was typed while one was under way in
// the next; a change the node refuses, as another client wrote the document
// since, sends the whole text.
func TestChangesInTurnAndWholeTextOnRefusal(t *testing.T) {
	r := newRig(t, func(act state.Actions) { fixture.SlowChanges(act, node, 20*time.Millisecond) })
	d, buf := r.open("package main\n")
	for i := range 5 {
		r.type_(buf, d, buf.Len(), strings.Repeat("x", i+1)+"\n")
		r.tt.Frame()
	}
	r.synced(buf)
	calls, most := fixture.LanguageCalls(r.act, node)
	if most != 1 {
		t.Fatalf("%d changes at once, want 1", most)
	}
	changes := slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return !strings.HasPrefix(c, "change") })
	if len(changes) >= 5 || changes[0] != "change src/main.go 1" {
		t.Fatalf("changes %q, want the first on version 1 and the rest gathered", changes)
	}

	fixture.RefuseChange(r.act, node)
	r.type_(buf, d, 0, "// refused\n")
	r.synced(buf)
	calls, _ = fixture.LanguageCalls(r.act, node)
	if last := calls[len(calls)-1]; last != "change src/main.go text" {
		t.Fatalf("calls %q, want the whole text after the refusal", calls)
	}
}

// Each of the node's versions is the buffer's text it was; diagnostics of a
// version are placed in it, those of no version kept in the buffer's text if
// it hashes as theirs.
func TestVersionsAgainstTheBuffer(t *testing.T) {
	r := newRig(t, nil)
	d, buf := r.open("package main\n")
	opened := buf.Version()
	r.type_(buf, d, buf.Len(), "var x = 1\n")
	r.synced(buf)
	_, last := fixture.DocumentText(r.act, node, workspace, path)
	r.until("the answer", func() bool { _, ok := d.Snapshot(last); return ok })
	for _, c := range []struct {
		node int64
		buf  uint64
		text string
	}{{last - 1, opened, "package main\n"}, {last, buf.Version(), "package main\nvar x = 1\n"}} {
		snap, ok := d.Snapshot(c.node)
		if !ok || snap.Version() != c.buf || snap.String() != c.text {
			t.Fatalf("node version %d is buffer %d %q (%v), want %d %q", c.node, snap.Version(), snap.String(), ok, c.buf, c.text)
		}
	}
	if _, ok := d.Snapshot(last + 1); ok {
		t.Fatal("a version the node never told")
	}
	if snap, ok := d.Place(&nodev1.DocumentDiagnostics{Version: last - 1}); !ok || snap.Version() != opened {
		t.Fatalf("diagnostics of the opened text placed in %d (%v)", snap.Version(), ok)
	}
	if snap, ok := d.Place(&nodev1.DocumentDiagnostics{Sha256: lsp.Sha(buf.String())}); !ok || snap.Version() != buf.Version() {
		t.Fatalf("diagnostics of the text now placed in %d (%v)", snap.Version(), ok)
	}
	if _, ok := d.Place(&nodev1.DocumentDiagnostics{Sha256: lsp.Sha("another text")}); ok {
		t.Fatal("diagnostics of another text placed")
	}
}

// A node without the service answers Unimplemented: no lease, nothing said,
// nothing asked again as the node comes back.
func TestOldNodeIsQuiet(t *testing.T) {
	r := newRig(t, func(act state.Actions) { fixture.NoLanguageService(act, node) })
	d := r.sp.Open(path, editor.NewBuffer("package main\n"))
	r.until("the node answered", func() bool { calls, _ := fixture.LanguageCalls(r.act, node); return len(calls) > 0 })
	// The answer comes back to the window.
	for range 100 {
		r.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	fixture.Reload(r.act, node, false)
	r.shown.Set(false)
	r.tt.Frame()
	r.shown.Set(true)
	for range 20 {
		r.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	calls, _ := fixture.LanguageCalls(r.act, node)
	if len(calls) != 1 || r.sp.Lease.Peek() != "" || d.Server.Peek() != "" || r.m.Failure.Peek() != nil {
		t.Fatalf("calls %q, lease %q, failure %v", calls, r.sp.Lease.Peek(), r.m.Failure.Peek())
	}
}
