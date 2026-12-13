package main

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/client"
)

// The shell as the client's screens see it (appshell.Shell).
var _ appshell.Shell = (*shell)(nil)

func (s *shell) State() appshell.State {
	snap := s.hubs.Snapshot(s.standalone.Status(s.hubs.StandaloneConfig()), "", "", s.deviceTitle)
	st := appshell.State{
		Mode:        appshell.Mode(snap.Mode),
		Active:      snap.ActiveID,
		DeviceTitle: s.deviceTitle,
		Version:     mygo.App.Version(),
		Platform:    platformName(),
		Update:      s.updater.state(),
		Endpoint: appshell.Endpoint{
			Running: snap.Standalone.Running, Port: snap.Standalone.Port, ListenAll: snap.Standalone.ListenAll,
			WebURL: snap.Standalone.WebURL, Bundled: snap.Standalone.BundledAvailable,
		},
	}
	for _, h := range snap.Hubs {
		st.Hubs = append(st.Hubs, appshell.Hub{ID: h.ID, Title: h.Title, URL: h.URL, Origin: h.CurrentOrigin, OriginTitle: h.CurrentTitle, Device: h.DeviceName})
	}
	s.mu.Lock()
	st.Render = s.render
	s.mu.Unlock()
	return st
}

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return "Linux"
}

func (s *shell) Watch(fn func()) func() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.watchers == nil {
		s.watchers = map[int]func(){}
	}
	s.watchSeq++
	id := s.watchSeq
	s.watchers[id] = fn
	return func() {
		s.watchMu.Lock()
		defer s.watchMu.Unlock()
		delete(s.watchers, id)
	}
}

// notify tells the watchers that what State says changed.
func (s *shell) notify() {
	s.watchMu.Lock()
	fns := make([]func(), 0, len(s.watchers))
	for _, fn := range s.watchers {
		fns = append(fns, fn)
	}
	s.watchMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (s *shell) EnterLocal(ctx context.Context, port uint16, listenAll bool, device string) (*client.Hub, error) {
	return s.connectLocal(ctx, port, listenAll, device)
}

func (s *shell) StopLocal() {
	s.stopLocal()
	s.notify()
}

func (s *shell) Save(title, url string) (string, error) {
	if err := s.hubs.SaveHub("", title, url); err != nil {
		return "", err
	}
	defer s.notify()
	route, _ := s.hubs.ActiveRoute()
	return route.HubID, nil
}

func (s *shell) Remove(id string) error {
	defer s.notify()
	return s.hubs.RemoveHub(id)
}

func (s *shell) Enter(ctx context.Context, id string) (*client.Hub, error) { return s.connect(ctx, id) }

func (s *shell) Pair(ctx context.Context, id, device string, code func(string)) (*client.Hub, error) {
	route, ok := s.hubs.HubRoute(id)
	if !ok {
		return nil, errors.New("指定的 Hub 不存在")
	}
	if err := s.hubs.SelectHub(id); err != nil {
		return nil, err
	}
	defer s.notify()
	return client.Pair(ctx, store.NewVault(s.hubs, s.key, id), route.Entries[0].Origin, device, code)
}

// SwitchFromLocal goes to the hub once it answers, and only then stops the
// endpoint: one that does not answer leaves the app on the endpoint.
func (s *shell) SwitchFromLocal(ctx context.Context, target appshell.Target) (*client.Hub, error) {
	id := target.ID
	if id == "" {
		var err error
		if id, err = s.Save(target.Title, target.URL); err != nil {
			return nil, err
		}
	}
	hub, err := s.connect(ctx, id)
	if err != nil && !errors.Is(err, appshell.ErrNotPaired) {
		// The endpoint stays the app's mode.
		defer s.notify()
		return nil, errors.Join(err, s.hubs.SetMode(store.ModeStandalone))
	}
	s.StopLocal()
	return hub, err
}

func (s *shell) SetHub(hub *client.Hub) {
	s.mu.Lock()
	w := s.window
	s.mu.Unlock()
	w.SetHub(hub)
}

func (s *shell) Leave(reason error) {
	s.mu.Lock()
	s.notice, s.failure = "", ""
	switch {
	case errors.Is(reason, appshell.ErrNotPaired):
		s.notice = reason.Error()
	case reason != nil:
		s.failure = reason.Error()
	}
	w := s.window
	s.mu.Unlock()
	w.SetHub(nil)
	s.notify()
}

func (s *shell) TakeReason() (notice, failure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	notice, failure = s.notice, s.failure
	s.notice, s.failure = "", ""
	return notice, failure
}

func (s *shell) OpenTerminal(node, terminal string) {
	s.mu.Lock()
	w := s.window
	s.mu.Unlock()
	w.OpenTerminal(node, terminal)
}

func (s *shell) SetUnsaved(unsaved bool) { s.unsaved.Store(unsaved) }

func (s *shell) SetSaveAll(save func(done func(unsaved []string))) { s.saveAll = save }

func (s *shell) CheckUpdate() {
	updater.CheckForUpdates()
	s.notify()
}

func (s *shell) SetAutoUpdate(checks, downloads *bool) {
	if checks != nil {
		updater.SetAutomaticChecks(*checks)
	}
	if downloads != nil {
		updater.SetAutomaticDownloads(*downloads)
	}
	s.notify()
}

func (s *shell) Restart(how appshell.Restart) error { return s.updater.restart(how) }

func (s *shell) RunningTasks(ctx context.Context) int {
	if s.hubs.Mode() != store.ModeStandalone {
		return 0
	}
	return s.standalone.RunningTurns(ctx)
}

// SetDrawing keeps d in the data directory, for the next start.
func (s *shell) SetDrawing(d appshell.Drawing) error {
	if err := keepDrawing(s.dataDir, d); err != nil {
		return err
	}
	s.mu.Lock()
	s.render.Chosen = d
	s.mu.Unlock()
	s.notify()
	return nil
}
