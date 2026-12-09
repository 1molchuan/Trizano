package fixture

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/client"
)

// Shell is a desktop app's shell that keeps its hubs in memory, for the
// screens that ask one: what they ask is in Calls, what the window was told in
// Entered and Left, and what fails is up to the Err fields.
type Shell struct {
	mu       sync.Mutex
	st       appshell.State
	watchers map[int]func()
	next     int
	// Calls are the calls the screens made, as "Enter h1", in order.
	Calls []string
	// Entered are the hubs the window signed in to, nil for the connect
	// screen; Left are the reasons it was taken there.
	Entered []*client.Hub
	Left    []error
	// Notice and Failure are what the connect screen shows when it opens.
	Notice, Failure string
	// EnterErr fails Enter, and so a switch to a kept hub; LocalErr fails
	// EnterLocal; PairErr fails Pair, after Code is shown (Code "" for none).
	// NotPaired makes Enter say the hub does not know this device.
	EnterErr, LocalErr, PairErr error
	NotPaired                   bool
	Code                        string
	// Tasks are the tasks the local endpoint runs.
	Tasks int
	// SaveAll is what the window saves its unsaved files with, nil while it
	// gave none.
	SaveAll func(done func(unsaved []string))
}

var _ appshell.Shell = (*Shell)(nil)

// Hub is the hub every sign-in gives.
var shellHub = &client.Hub{BaseURL: "https://hub.example.ts.net"}

// NewShell is the shell of an app that has run its local endpoint, with two
// hubs kept; mode says how it reaches its hub now.
func NewShell(mode appshell.Mode) *Shell {
	sh := &Shell{st: appshell.State{
		Mode: mode, Active: "mac-mini", DeviceTitle: "MacBook Pro · 桌面端", Version: "0.14.0", Platform: "macOS",
		Hubs: []appshell.Hub{
			{ID: "mac-mini", Title: "Mac mini", URL: "https://mac-mini.example.ts.net", Origin: "https://mac-mini.example.ts.net", OriginTitle: "Mac mini", Device: "MacBook Pro · 桌面端"},
			{ID: "vps", Title: "线上站点", URL: "https://code.example.com", Origin: "https://code.example.com", OriginTitle: "线上站点"},
		},
		Endpoint: appshell.Endpoint{Running: mode == appshell.Standalone, Port: 47910, WebURL: "http://localhost:47910", Bundled: true},
		Update:   appshell.Update{Status: appshell.UpToDate, Current: "0.14.0", AutoCheck: true, LastCheck: time.Now().Add(-3 * time.Hour)},
		Render:   appshell.Render{Chosen: appshell.DrawGPU, Default: appshell.DrawGPU, Using: appshell.DrawGPU},
	}}
	return sh
}

// SetState changes what the shell says, and tells the screens.
func (sh *Shell) SetState(change func(*appshell.State)) {
	sh.mu.Lock()
	change(&sh.st)
	sh.mu.Unlock()
	sh.notify()
}

func (sh *Shell) State() appshell.State {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	st := sh.st
	st.Hubs = append([]appshell.Hub(nil), st.Hubs...)
	return st
}

func (sh *Shell) Watch(fn func()) func() {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.watchers == nil {
		sh.watchers = map[int]func(){}
	}
	sh.next++
	id := sh.next
	sh.watchers[id] = fn
	return func() {
		sh.mu.Lock()
		defer sh.mu.Unlock()
		delete(sh.watchers, id)
	}
}

func (sh *Shell) notify() {
	sh.mu.Lock()
	var fns []func()
	for _, fn := range sh.watchers {
		fns = append(fns, fn)
	}
	sh.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// call records a call and changes the state by it.
func (sh *Shell) call(what string, change func(*appshell.State)) {
	sh.mu.Lock()
	sh.Calls = append(sh.Calls, what)
	if change != nil {
		change(&sh.st)
	}
	sh.mu.Unlock()
	sh.notify()
}

func (sh *Shell) EnterLocal(_ context.Context, port uint16, listenAll bool, device string) (*client.Hub, error) {
	sh.call("EnterLocal "+strconv.Itoa(int(port))+" "+strconv.FormatBool(listenAll)+" "+device, func(st *appshell.State) {
		if sh.LocalErr != nil {
			return
		}
		st.Mode = appshell.Standalone
		st.Endpoint.Running, st.Endpoint.Port, st.Endpoint.ListenAll = true, port, listenAll
		st.Endpoint.WebURL = "http://localhost:" + strconv.Itoa(int(port))
	})
	return shellHub, sh.LocalErr
}

func (sh *Shell) OpenTerminal(node, terminal string) { sh.call("OpenTerminal "+node+" "+terminal, nil) }

func (sh *Shell) SetUnsaved(unsaved bool) { sh.call("SetUnsaved "+strconv.FormatBool(unsaved), nil) }

func (sh *Shell) SetSaveAll(save func(done func(unsaved []string))) {
	sh.mu.Lock()
	sh.SaveAll = save
	sh.mu.Unlock()
}

func (sh *Shell) StopLocal() {
	sh.call("StopLocal", func(st *appshell.State) { st.Endpoint.Running = false })
}

func (sh *Shell) Save(title, url string) (string, error) {
	id := ""
	sh.call("Save "+title+" "+url, func(st *appshell.State) {
		for _, h := range st.Hubs {
			if h.URL == url {
				id = h.ID
			}
		}
		if id == "" {
			id = "hub" + strconv.Itoa(len(st.Hubs)+1)
			if title == "" {
				title = strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
			}
			st.Hubs = append(st.Hubs, appshell.Hub{ID: id, Title: title, URL: url, Origin: url, OriginTitle: title})
		}
		st.Active, st.Mode = id, appshell.Remote
	})
	return id, nil
}

func (sh *Shell) Remove(id string) error {
	var err error
	sh.call("Remove "+id, func(st *appshell.State) {
		if len(st.Hubs) <= 1 {
			err = errors.New("至少需要保留一个远端 Hub 配置")
			return
		}
		for i, h := range st.Hubs {
			if h.ID == id {
				st.Hubs = append(st.Hubs[:i:i], st.Hubs[i+1:]...)
				break
			}
		}
		if st.Active == id {
			st.Active = st.Hubs[0].ID
		}
	})
	return err
}

func (sh *Shell) Enter(_ context.Context, id string) (*client.Hub, error) {
	sh.call("Enter "+id, func(st *appshell.State) { st.Active, st.Mode = id, appshell.Remote })
	switch {
	case sh.EnterErr != nil:
		return nil, sh.EnterErr
	case sh.NotPaired:
		return nil, appshell.ErrNotPaired
	}
	return shellHub, nil
}

func (sh *Shell) Pair(ctx context.Context, id, device string, code func(string)) (*client.Hub, error) {
	sh.call("Pair "+id+" "+device, func(st *appshell.State) { st.Active, st.Mode = id, appshell.Remote })
	if sh.Code != "" {
		code(sh.Code)
	}
	if sh.PairErr != nil {
		return nil, sh.PairErr
	}
	if sh.Code != "" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return shellHub, nil
}

// SwitchFromLocal stops the endpoint once the hub answered.
func (sh *Shell) SwitchFromLocal(ctx context.Context, t appshell.Target) (*client.Hub, error) {
	id := t.ID
	if id == "" {
		id, _ = sh.Save(t.Title, t.URL)
	}
	hub, err := sh.Enter(ctx, id)
	if err != nil && !errors.Is(err, appshell.ErrNotPaired) {
		sh.SetState(func(st *appshell.State) { st.Mode = appshell.Standalone })
		return nil, err
	}
	sh.StopLocal()
	return hub, err
}

func (sh *Shell) SetHub(hub *client.Hub) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.Entered = append(sh.Entered, hub)
}

func (sh *Shell) Leave(reason error) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.Left = append(sh.Left, reason)
}

func (sh *Shell) TakeReason() (notice, failure string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	notice, failure = sh.Notice, sh.Failure
	sh.Notice, sh.Failure = "", ""
	return notice, failure
}

func (sh *Shell) CheckUpdate() {
	sh.call("CheckUpdate", func(st *appshell.State) { st.Update.LastCheck = time.Now() })
}

func (sh *Shell) SetAutoUpdate(checks, downloads *bool) {
	sh.call("SetAutoUpdate", func(st *appshell.State) {
		if checks != nil {
			st.Update.AutoCheck = *checks
		}
		if downloads != nil {
			st.Update.AutoDownload = *downloads
		}
	})
}

func (sh *Shell) Restart(how appshell.Restart) error {
	sh.call("Restart "+strconv.Itoa(int(how)), func(st *appshell.State) {
		switch how {
		case appshell.RestartWhenIdle:
			st.Update.PendingRestart, st.Update.Waiting = true, sh.Tasks
		case appshell.RestartCancel:
			st.Update.PendingRestart = false
		}
	})
	return nil
}

func (sh *Shell) RunningTasks(context.Context) int { return sh.Tasks }

func (sh *Shell) SetDrawing(d appshell.Drawing) error {
	sh.call("SetDrawing "+string(d), func(st *appshell.State) { st.Render.Chosen = d })
	return nil
}
