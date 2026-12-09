// Package shell is what a desktop app's shell gives the client's screens:
// the hubs it keeps and the local endpoint it runs, how the window signs in
// to them, and the updates of the app itself. The screens only ask whether
// there is one (Current): a browser has none, and neither has the prototype,
// which keeps no hubs but its own, so they show as they always did.
//
// Its calls may block, and are made off the main thread (state.Scope.Do);
// State and Watch may be called from any goroutine.
package shell

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/client"
)

// Current is the desktop app's shell, nil where there is none.
var Current Shell

// ErrNotPaired says a hub answered but does not know this device: it has to
// pair first (the web's connectDesktopHub returning null).
var ErrNotPaired = errors.New("已连上这个 Hub，但当前设备还没有配对（或配对已被移除），请在下方配对。")

// Mode is how the app reaches its hub.
type Mode string

const (
	// Unset is before the person chose.
	Unset Mode = "unset"
	// Standalone is the endpoint the app runs itself, with its own node.
	Standalone Mode = "standalone"
	// Remote is a hub the app keeps.
	Remote Mode = "remote"
)

// Hub is a hub the app keeps (DesktopHub).
type Hub struct {
	ID, Title, URL string
	// Origin and OriginTitle are the entry of its group in use.
	Origin, OriginTitle string
	// Device is the name this device pairs under there, "" before it paired.
	Device string
}

// Endpoint is the local endpoint (StandaloneStatus).
type Endpoint struct {
	Running   bool
	Port      uint16
	ListenAll bool
	// WebURL is where the endpoint serves the web client.
	WebURL string
	// Bundled says the app carries the endpoint's programs.
	Bundled bool
}

// UpdateStatus is where the app's update is.
type UpdateStatus string

const (
	UpToDate    UpdateStatus = "idle"
	Available   UpdateStatus = "available"
	Ready       UpdateStatus = "ready"
	Unsupported UpdateStatus = "unsupported"
)

// Update is the app's own update (DesktopUpdateState).
type Update struct {
	Status                  UpdateStatus
	Current, Version        string
	AutoCheck, AutoDownload bool
	LastCheck               time.Time
	PendingRestart          bool
	// Waiting is how many tasks a restart that waits still waits for.
	Waiting int
}

// Restart is what to do with an update that is ready.
type Restart int

const (
	// RestartNow restarts at once.
	RestartNow Restart = iota
	// RestartWhenIdle restarts as the last task of the local endpoint ends.
	RestartWhenIdle
	// RestartCancel stops waiting.
	RestartCancel
)

// Drawing is how the app draws its windows.
type Drawing string

const (
	// DrawCPU draws on the CPU (MYGO_GPU=0), without the GPU's device and
	// driver, which keep tens of MB more.
	DrawCPU Drawing = "cpu"
	// DrawGPU draws with the GPU, as MyGo does unless told otherwise.
	DrawGPU Drawing = "gpu"
)

// Render is how the app draws. Chosen is how it draws from its next start:
// as the person chose, else Default, the system's. Using is how this run
// draws, as it started; Forced says MYGO_GPU, set in its environment,
// decides that over the choice.
type Render struct {
	Chosen, Default, Using Drawing
	Forced                 bool
}

// State is what the screens show of the shell (DesktopState).
type State struct {
	Mode     Mode
	Active   string
	Hubs     []Hub
	Endpoint Endpoint
	// DeviceTitle is what this device is called to a hub; Version and
	// Platform are the app's.
	DeviceTitle, Version, Platform string
	Update                         Update
	Render                         Render
}

// ActiveHub is the hub the app syncs with in Remote mode.
func (s State) ActiveHub() (Hub, bool) {
	for _, h := range s.Hubs {
		if h.ID == s.Active {
			return h, true
		}
	}
	return Hub{}, false
}

// Target is a hub to go to: a kept one by ID, or else a new one by Title
// and URL.
type Target struct{ ID, Title, URL string }

// Shell is the desktop app's.
type Shell interface {
	State() State
	// Watch calls fn, from any goroutine, as the state changes, until stop.
	Watch(fn func()) (stop func())

	// EnterLocal starts the local endpoint on port, and signs in to it, or
	// pairs, the app being its owner; it is the app's mode from then on.
	EnterLocal(ctx context.Context, port uint16, listenAll bool, device string) (*client.Hub, error)
	// StopLocal stops the endpoint and its node.
	StopLocal()
	// Save keeps the hub at url under title and returns its ID; it is the
	// one the app syncs with from now on.
	Save(title, url string) (string, error)
	// Remove forgets a hub.
	Remove(id string) error
	// Enter makes the kept hub the app's mode and signs in to it: with the
	// ticket it kept, or its device key. ErrNotPaired says the hub does not
	// know this device.
	Enter(ctx context.Context, id string) (*client.Hub, error)
	// Pair pairs with the kept hub, showing the code through code.
	Pair(ctx context.Context, id, device string, code func(string)) (*client.Hub, error)
	// SwitchFromLocal goes from the local endpoint to the hub of target,
	// stopping the endpoint once the hub answered; one that does not leaves
	// the endpoint the app's mode. With ErrNotPaired the endpoint is
	// stopped nevertheless, and the app is on the hub.
	SwitchFromLocal(ctx context.Context, target Target) (*client.Hub, error)

	// SetHub has the window sign in to the hub; Leave takes it back to the
	// connect screen, saying why (nil or ErrNotPaired are no failure).
	SetHub(*client.Hub)
	Leave(reason error)
	// TakeReason is what Leave said, once: the notice (ErrNotPaired) or the
	// failure the connect screen shows.
	TakeReason() (notice, failure string)

	// OpenTerminal shows the node's terminal in a window of its own, the
	// one it is already shown in if it is; it may be called from any
	// goroutine.
	OpenTerminal(node, terminal string)

	// SetUnsaved tells whether any editor has edits that are not saved, as it
	// changes; the shell asks before the app quits with them.
	SetUnsaved(bool)
	// SetSaveAll gives the shell what saves every file with unsaved edits,
	// nil to take it back: the shell calls it on the main thread, as it asks
	// to quit with edits not saved and is told to save them first, and done
	// says which files are still unsaved once every write ended.
	SetSaveAll(save func(done func(unsaved []string)))

	// CheckUpdate looks for an update; SetAutoUpdate sets the automatic
	// checks and downloads that are not nil; Restart restarts onto an update
	// that is ready, as asked.
	CheckUpdate()
	SetAutoUpdate(checks, downloads *bool)
	Restart(how Restart) error
	// RunningTasks is how many tasks the local endpoint runs.
	RunningTasks(ctx context.Context) int

	// SetDrawing keeps how the app draws from its next start.
	SetDrawing(Drawing) error
}

// Follow is the shell's state as a signal, made in a view: it follows the
// shell until the view goes. It is nil where there is no shell.
func Follow() *ui.Signal[State] {
	if Current == nil {
		return nil
	}
	c := ui.Current()
	sig := ui.NewSignalFunc(Current.State(), nil)
	stop := Current.Watch(func() { c.Post(func() { sig.Set(Current.State()) }) })
	ui.OnCleanup(stop)
	return sig
}
