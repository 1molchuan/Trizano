//go:build !windows && !js

package editor_test

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/live"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/hub"
	"github.com/1molchuan/trizano/server/hub/nodes"
)

// TestThroughARealNode opens a Go file in the editor of a window signed in to
// a real hub, whose local node runs the repository's fake language server as
// gopls: its problem shows at the end of its line, and its completion goes in.
func TestThroughARealNode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	bin := t.TempDir()
	for out, pkg := range map[string]string{"trizano-h3": "./cmd/trizano-h3", "gopls": "./hub/testdata/fakelsp"} {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, out), pkg)
		cmd.Dir, cmd.Stderr = filepath.Join("..", "..", "..", "server"), os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("build %s: %v", pkg, err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	h, err := hub.New(ctx, hub.Config{DataDir: t.TempDir(), Local: nodes.LocalDialer{Bin: filepath.Join(bin, "trizano-h3"), Root: root}})
	if err != nil {
		t.Fatal(err)
	}
	srv, admin := httptest.NewServer(h.Handler()), httptest.NewServer(h.AdminHandler())
	t.Cleanup(func() {
		cancel()
		admin.Close()
		srv.Close()
		h.Close()
		// The node's daemon outlives the hub: it is stopped as the node's
		// tests stop it, by the pid its lock holds.
		if b, err := os.ReadFile(filepath.Join(root, "run", "node.lock")); err == nil {
			pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			syscall.Kill(pid, syscall.SIGTERM)
			for deadline := time.Now().Add(10 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			}
		}
	})
	devices := hubv1connect.NewDeviceServiceClient(connect.NewClient(connecthttp.NewTransport(admin.Client(), admin.URL)))
	signedIn, err := client.Pair(t.Context(), client.DefaultVault(), srv.URL, "language test", func(code string) {
		if _, err := devices.DecidePairing(t.Context(), &hubv1.DecidePairingRequest{Pairing: code, Approve: true}); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	text := "package main\n\nfunc main() {\n\tERROR()\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	var m *state.App
	var act state.Actions
	var p *editor.Models
	var c *ui.Context
	tab := ui.NewSignal[*editor.Tab](nil)
	tt := ui.NewTester(func() {
		c = ui.Current()
		st := store.Use()
		st.Local.Remove("trizano:settings:v1")
		theme.Use()
		settings.Use()
		m = state.New()
		act = live.Start(m, signedIn)
		p = editor.Host(m, act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		ui.DynamicOn(tab.Get, func(tb *editor.Tab) {
			if tb != nil {
				lsp.For(m, act).Watch(tb.Node, tb.Workspace)
				editor.View(m, act, *tb)
			}
		})
		keys.Root()
	}, 900, 700)
	t.Cleanup(tt.Close)
	tt.SetLocale(theme.Locale)
	until := func(what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(60 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s never; texts %q", what, tt.Texts())
			}
			tt.Frame()
		}
	}
	var id string
	until("the local node online", func() bool {
		for _, n := range m.Nodes.Peek() {
			if n.Info.Peek().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				id = n.ID
			}
		}
		return id != ""
	})
	ws, err := act.Node(id).Workspaces.CreateWorkspace(t.Context(), &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	name := ws.GetWorkspace().GetName()
	c.Post(func() {
		tab.Set(&editor.Tab{
			Node: id, Workspace: name, WsKey: layout.WsKey(id, name), Path: "main.go",
			Line: func() editor.Reveal { return editor.Reveal{} }, RevealHunk: func() int { return 0 },
			Reviewing: func() bool { return false }, ReviewRev: func() uint64 { return 0 }, HasNextReviewFile: func() bool { return false },
			Fallback: func(bool) {}, OnQuote: func(editor.Quote) {}, OnNextReviewFile: func() {},
		})
	})
	h1 := func() *editor.Handle {
		var out *editor.Handle
		c.Post(func() { out = editor.Active() })
		tt.Frame()
		return out
	}()
	until("the file open", func() bool { _, ok := p.Text(layout.WsKey(id, name), "main.go"); return ok })
	c.Post(func() { h1.RevealPosition(4, 3) })
	until("the problem at the end of its line", func() bool { return strings.HasPrefix(p.LineEnd(layout.WsKey(id, name), "main.go"), "found ERROR") })

	c.Post(func() { h1.RevealPosition(5, 2) })
	tt.Frame()
	tt.Type("\n")
	tt.Type("al")
	until("the server's completion", func() bool { _, ok := tt.Find("alpha"); return ok })
	tt.Key(0, ui.KeyEnter)
	until("it went in", func() bool {
		got, _ := p.Text(layout.WsKey(id, name), "main.go")
		return strings.HasSuffix(got, "}\nalpha\n")
	})
}
