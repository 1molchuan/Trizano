package knowledgepane

import (
	"os"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "knowledge-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// bench is the knowledge of the sample trizano workspace as session s1's
// pane shows it, with s1's composer's pinned capsules above it.
type bench struct {
	t   *testing.T
	tt  *ui.Tester
	c   *ui.Context
	m   *state.App
	act state.Actions
	// fix are the fixture's own actions, which act may wrap.
	fix state.Actions
	nav *nav.Nav
	ps  *layout.Panes
	sh  *shell
	// sessions are the new sessions asked for, as "text|branch"; hub that
	// the hub's update was.
	sessions []string
	hub      int
}

var s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}

func open(t *testing.T, w, h float32, wrap func(state.Actions) state.Actions) *bench {
	b := &bench{t: t}
	b.tt = ui.NewTesterWith(func() {
		theme.Use()
		// Drafts of earlier tests stay out of this one.
		for _, k := range []string{"note", "todo", "plan"} {
			store.Use().Session.Remove("trizano:draft:knowledge:" + k + ":mac-mini/workspaces/trizano")
		}
		b.c, b.m, b.nav, b.ps = ui.Current(), state.New(), nav.Use(), panes.Use()
		b.act = fixture.NewInstant(b.m)
		b.fix = b.act
		if wrap != nil {
			b.act = wrap(b.act)
		}
		knowledge.Keep(b.m, b.act)
		se := ui.Untrack(func() *state.Session { return b.m.Session(s1) })
		ws := func() *nodev1.Workspace { return b.m.Nodes.Peek()[0].Workspaces.Get()[0] }
		hooks := Hooks{
			NewSession: func(node, workspace, text, branch string, done func(*nodev1.Session)) {
				b.sessions = append(b.sessions, text+"|"+branch)
				done(&nodev1.Session{Name: "sessions/n9", Workspace: workspace, Agent: "claude", State: nodev1.SessionState_SESSION_STATE_IDLE})
			},
			HubUpdate: func() { b.hub++ },
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			b.sh = newShell(b.m, b.act, hooks, s1.Node, ws, func() *nodev1.Session { return se.Info.Get() }, func() bool { return true })
			ui.Row().Style(s.Height(36), s.Padding(0, 8, 0, 6)).Children(func() {
				b.sh.tabs()
				ui.Button("").Label("搜索 trizano").OnClick(func() { b.sh.searchOpen.Set(!b.sh.searchOpen.Peek()) }).Children(func() { icon.Of(icon.Search, 14) })
			})
			ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(b.sh.body)
			ui.Column().Style(s.Padding(8)).Children(func() { Pinned(b.m, se) })
		})
		Host(b.m, b.act, hooks)
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h, ui.TesterOptions{Now: time.Now()})
	b.tt.SetLocale(theme.Locale)
	b.tt.SetSystemMenus(false)
	t.Cleanup(b.tt.Close)
	b.tt.Frame()
	return b
}

func (b *bench) click(label string) {
	b.t.Helper()
	if err := b.tt.Click(label); err != nil {
		b.t.Fatalf("click %q: %v; texts %q", label, err, b.tt.Texts())
	}
	b.tt.Frame()
}

// clickNth clicks the element labeled label that comes i-th in reading
// order, the last for -1.
func (b *bench) clickNth(label string, i int) {
	b.t.Helper()
	var at []ui.Rect
	for _, a := range b.tt.AccessAll() {
		if a.Name == label {
			at = append(at, a.Bounds)
		}
	}
	if i < 0 {
		i += len(at)
	}
	if i < 0 || i >= len(at) {
		b.t.Fatalf("no %q #%d among %d", label, i, len(at))
	}
	r := at[i]
	b.tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	b.tt.Frame()
}

// toastsGo moves the pointer off the toasts, which hold while it is over
// them, and lets them go.
func (b *bench) toastsGo() {
	b.tt.MoveTo(ui.Point{X: 600, Y: 500})
	b.tt.Advance(4 * time.Second)
}

func (b *bench) has(texts ...string) {
	b.t.Helper()
	for _, text := range texts {
		if !b.tt.HasText(text) {
			b.t.Fatalf("no %q in %q", text, b.tt.Texts())
		}
	}
}

func (b *bench) hasNot(texts ...string) {
	b.t.Helper()
	for _, text := range texts {
		if b.tt.HasExactText(text) {
			b.t.Fatalf("%q still in %q", text, b.tt.Texts())
		}
	}
}

// entry is the knowledge of the workspace as held.
func (b *bench) entry() *knowledge.Entry { return b.sh.w.Knowledge.Peek() }

func (b *bench) todo(name string) *nodev1.ProjectTodo {
	todos := b.entry().Todos
	return todos[slices.IndexFunc(todos, func(t *nodev1.ProjectTodo) bool { return t.Name == "workspaces/trizano/todos/"+name })]
}
