// Package notify tells the person when a session on any machine waits for
// them, finishes or fails: the web client's NotificationCoordinator and
// lib/notifications.ts.
//
// It follows the model's sessions, not the events: a session's Info that
// changed while the stream was live is a change worth a look, as the web's
// store subscription sees it, whether an event or a node's reload brought
// it. What it makes of one (rules.go) goes out by the exits the device
// settings and the window allow: a toast in a window in front that shows
// another session, a system notification while the window is hidden or
// unfocused, a beep unless the person looks at the session. The count of
// sessions waiting is the page's title, or the app icon's badge.
package notify

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the window's other pages answer.
type Hooks struct {
	// Shown reports whether a view beside the page shows the session's
	// timeline: the split's other side or a side chat. A session shown is
	// one the person is looking at.
	Shown func(state.SessionKey) bool
}

// permissionPromptKey is where the web remembers, for the browser session,
// that it offered the permission.
const permissionPromptKey = "trizano:notify-permission-prompted"

// permissionPromptTime is how long the offer of the permission stays, as
// the web's 10 seconds.
const permissionPromptTime = 10 * time.Second

var toastTone = map[Kind]toast.Tone{Input: toast.Warning, Completed: toast.Success, Failed: toast.Error}

// view is what the main watch reads of the model: whether the stream is
// live, every session as it is, and how many wait.
type view struct {
	live    bool
	all     Snapshot
	waiting int
}

// View mounts the notifications of the window, once. Call it in the view of
// the signed-in window.
func View(m *state.App, act state.Actions, hooks Hooks) {
	c := ui.Current()
	n, set := nav.Use(), settings.Use()
	e := newEnv(c)
	active, hidden := c.WindowActive(), screen.Hidden(c)
	// shown are the system notifications on screen, by session.
	shown := map[state.SessionKey]func(){}
	dismiss := func(key state.SessionKey) {
		if remove, ok := shown[key]; ok {
			remove()
			delete(shown, key)
		}
	}

	offerPermission(c, set, store.Use(), e)

	// A session in front, or its window coming back, takes its notification
	// away.
	ui.Watch(func() state.SessionKey { return n.Current().Key() }, func(key, _ state.SessionKey) { dismiss(key) })
	ui.Watch(active.Get, func(now, _ bool) {
		if now {
			dismiss(n.Current().Key())
		}
	})
	// Signing out, or going to another hub, takes along what was stopped here.
	ui.Watch(m.Epoch.Get, func(int, int) { ResetInterrupted() })

	// last is each session as the model last had it.
	last := map[state.SessionKey]*nodev1.Session{}
	present := func(kind Kind, node string, se *nodev1.Session) {
		key := state.KeyOf(node, se.GetName())
		var items []*state.Item
		if tl := m.Opened(key); tl != nil {
			items = tl.Items.Peek()
		}
		text, body := Text(kind, se, items), Body(kind, se, items, location(m, node, se.GetWorkspace()))
		to := WhereTo(Delivery{
			Visible: !hidden.Peek(), Focused: focused(c),
			OnScreen: n.Current().Key() == key || hooks.Shown(key),
			Mode:     string(set.Notifications.Peek()), InApp: set.InAppNotifications.Peek(), Permission: e.permission(),
		})
		open := func() { n.Go(nav.SessionOf(key)) }
		if to.Sound {
			e.sound(kind)
		}
		if to.Toast {
			toast.Show(c, toast.Toast{Title: text, Description: body, Tone: toastTone[kind], Action: "打开", OnAction: open})
		}
		if to.System {
			dismiss(key)
			shown[key] = e.notify(node+"/"+se.GetName(), text, body, func() { delete(shown, key); open() }, m.Report)
		}
	}

	ui.WatchFunc(func() view {
		v := view{live: m.Stream.Get() == state.Live, all: Snapshot{}}
		for _, nd := range m.Nodes.Get() {
			sessions := map[string]*nodev1.Session{}
			for _, se := range nd.Sessions.Get() {
				info := se.Info.Get()
				sessions[info.GetName()] = info
			}
			v.all[nd.ID] = sessions
		}
		v.waiting = CountWaiting(v.all)
		return v
	}, func(v, prev view) {
		if v.waiting != prev.waiting {
			e.setCount(v.waiting)
		}
		// The sessions as the model has them now are what the next events
		// change them from; one that waits no more takes its notification
		// away.
		clear(last)
		for node, sessions := range v.all {
			for name, se := range sessions {
				key := state.KeyOf(node, name)
				last[key] = se
				if prev.all[node][name].GetAttention() && !se.GetAttention() {
					dismiss(key)
				}
			}
		}
	}, nil)

	// A notice is what one event changed a session from and to. The model
	// alone would not tell: the events the main thread finds waiting are
	// applied in one go, and a turn begun and ended among them would show as
	// a session that never ran. Only the live stream's events count: loading
	// everything again tells nothing new.
	ui.OnCleanup(act.OnNodeEvent(func(node string, ev *nodev1.Event) {
		se := ev.GetSession().GetSession()
		if se == nil {
			return
		}
		key := state.KeyOf(node, se.GetName())
		old := last[key]
		last[key] = se
		if m.Stream.Peek() != state.Live {
			return
		}
		kind := NoticeOf(old, se)
		stopped := old.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING &&
			se.GetState() != nodev1.SessionState_SESSION_STATE_RUNNING && takeInterrupted(key)
		if kind != "" && !(stopped && kind == Completed) {
			present(kind, node, se)
		}
	}))

	ui.OnCleanup(func() {
		for _, remove := range shown {
			remove()
		}
		e.setCount(0)
	})
}

// location is where a session is: its node and its workspace, as the web's
// "node / workspace".
func location(m *state.App, node, workspace string) string {
	for _, nd := range m.Nodes.Peek() {
		if nd.ID != node {
			continue
		}
		title := workspace
		for _, w := range nd.Workspaces.Peek() {
			if w.GetName() == workspace {
				title = w.GetTitle()
			}
		}
		return nd.Info.Peek().GetTitle() + " / " + title
	}
	return ""
}

// offerPermission, once a browser session and while the settings ask for
// system notifications, offers in a toast to ask the browser for the
// permission, as the web does: it is not asked for unprompted.
func offerPermission(c *ui.Context, set *settings.Settings, st *store.Store, e env) {
	mode := set.Notifications.Peek()
	if mode != settings.NotifySystem && mode != settings.NotifyBoth || e.permission() != "default" {
		return
	}
	if _, offered := st.Session.Get(permissionPromptKey); offered {
		return
	}
	st.Session.Set(permissionPromptKey, "1")
	toast.Show(c, toast.Toast{
		Title: "开启浏览器系统通知", Description: "后台时可及时收到权限确认和对话完成提醒。",
		Duration: permissionPromptTime, Action: "开启通知",
		OnAction: func() {
			e.request(func(permission string) {
				switch permission {
				case "granted":
					toast.Show(c, toast.Toast{Title: "已开启系统通知", Tone: toast.Success})
				case "denied":
					toast.Show(c, toast.Toast{Title: "浏览器已拒绝通知权限", Description: "可在浏览器地址栏网站权限中重新开启。", Tone: toast.Warning})
				}
			})
		},
	})
}
