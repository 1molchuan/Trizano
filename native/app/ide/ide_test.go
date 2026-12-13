package ide

import (
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/discussion"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/terminal"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ide-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	trizanoWs = "mac-mini/workspaces/trizano"
)

// rig is the IDE window over the sample data.
type rig struct {
	t      *testing.T
	tt     *ui.Tester
	m      *state.App
	act    state.Actions
	n      *nav.Nav
	ps     *layout.Panes
	set    *settings.Settings
	lay    *layout.IDE
	st     *store.Store
	c      *ui.Context
	active *editor.Handle
	opened []string
}

// newRig is the IDE window w by h over the sample data; prepare, if any,
// changes the fixture's actions, as to answer off the main thread.
func newRig(t *testing.T, w, h float32, prepare ...func(state.Actions) state.Actions) *rig {
	r := &rig{t: t}
	lastAgents = nil
	var c *ui.Context
	r.tt = ui.NewTester(func() {
		c = ui.Current()
		r.c = c
		r.active = editor.Active()
		theme.Use()
		r.st = store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey, "trizano:ide-layout:v1", "trizano:ide-settings-extra:v1"} {
			r.st.Local.Remove(k)
		}
		r.set = settings.Use()
		r.set.Reset()
		r.m, r.n, r.ps = state.New(), nav.Use(), panes.Use()
		r.act = fixture.NewInstant(r.m)
		for _, p := range prepare {
			r.act = p(r.act)
		}
		scripts.Keep(r.m, r.act)
		editor.Host(r.m, r.act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		f := filespane.Host(r.m, r.act, filespane.Hooks{
			OpenIn: func(node, path string, line int, dir bool) { r.opened = append(r.opened, path) },
			Editor: func() (string, func(float32) ui.Element) {
				return "VS Code", func(float32) ui.Element { return ui.Box() }
			},
			CanOpenIn: func() bool { return true },
		})
		th := terminal.Hooks{Trigger: func() {}, OpenFile: func(panes.Props, string, int) {}, PopOut: func(string, string) {}}
		r.n.View(func() {
			View(r.m, r.act, f, Hooks{
				Outbox: composer.NewOutbox(r.act.Scope()),
				Timeline: func(key state.SessionKey) {
					ui.OnCleanup(r.act.Watch(key))
					ui.Text("时间线").Style(s.Grow(1))
				},
				Composer: func(key state.SessionKey) { ui.Text("输入框") },
				Terminal: func(p panes.Props) { terminal.Pane(p, th) },
				Graph: func(g *nodev1.DiscussionGraph, title string) {
					discussion.OpenGraph(c, g, discussion.Target{Title: title})
				},
			})
		})
		discussion.Host()
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	if w := windows[c]; w != nil {
		r.lay = w.lay
	}
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	return r
}

func (r *rig) settle() { r.tt.Advance(time.Second) }

func (r *rig) visit(to nav.Route) {
	r.n.Go(to)
	r.tt.Frame()
	r.settle()
}

func (r *rig) openProject() {
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano"})
}

func (r *rig) has(text string, want bool) {
	r.t.Helper()
	if r.tt.HasText(text) != want {
		r.t.Fatalf("%q shown: %v, want %v; texts %q", text, !want, want, r.tt.Texts())
	}
}

func TestSmoke(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE})
	r.has("最近的项目", true)
	r.openProject()
	r.has("资源管理器", true)
	t.Logf("%q", r.tt.Texts())
}

func stateKey(session string) state.SessionKey {
	return state.SessionKey{Node: "mac-mini", Session: session}
}
