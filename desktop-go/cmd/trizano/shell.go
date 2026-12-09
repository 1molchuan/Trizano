package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"
	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/desktop-go/internal/forward"
	"github.com/1molchuan/trizano/desktop-go/internal/standalone"
	"github.com/1molchuan/trizano/desktop-go/internal/store"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/desktop"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// settingsKey is where the client keeps its device settings, and the key of
// the notification mode among them.
const (
	settingsKey      = "trizano:settings:v1"
	notificationsKey = "notifications"
)

// window is what the shell asks of the client's window, once its view is
// made (*desktop.Handle).
type window interface {
	SetHub(*client.Hub)
	Status(string)
	OpenSession(state.SessionKey)
	OpenTerminal(node, terminal string)
	Away(bool)
}

type shell struct {
	hubs        *store.HubStore
	key         *store.DeviceKey
	standalone  *standalone.Manager
	forwards    *forward.Manager
	updater     *shellUpdater
	deviceTitle string
	plan        startPlan
	// dataDir is the app's data directory, where the drawing chosen is kept.
	dataDir string

	win           atomic.Pointer[mygo.Window]
	tray          *mygo.Tray
	appUpdateItem *mygo.MenuItem
	// show brings the main window to the front; tests replace it.
	show func()

	// connect signs in to a kept hub, stopLocal stops the local endpoint;
	// tests replace them.
	connect   func(ctx context.Context, id string) (*client.Hub, error)
	stopLocal func()

	// watchers are told as what State says changes.
	watchMu  sync.Mutex
	watchers map[int]func()
	watchSeq int

	mu sync.Mutex
	// window drives the client's view, from the moment it is made.
	window window
	// notice and failure are why the connect page shows, until it takes them.
	notice, failure string
	// pending is the session a notification that launched the app names,
	// until the view is made.
	pending       *state.SessionKey
	summary       desktop.Summary
	webURL        string
	updateLabel   string
	updateEnabled bool
	// render is how the app draws, as it started and as chosen since.
	render appshell.Render

	explicitQuit atomic.Bool
	// quitting is read and written on the main thread only (OnBeforeQuit, OnClose).
	quitting bool
	// unsaved says an editor has edits that are not saved; it is set on the
	// main thread, and read by the update that waits for the tasks too.
	unsaved atomic.Bool
	// ask asks what to do with them, which tests replace; asking is true
	// while it does, on the main thread.
	ask    func() quitAnswer
	asking bool
	// saveAll is what the window saves them with (SetSaveAll), set and called
	// on the main thread; saveFailed tells which files could not be saved
	// and quit quits again once they were, which tests replace.
	saveAll      func(done func(unsaved []string))
	saveFailed   func(unsaved []string)
	quit         func()
	shutdownOnce sync.Once
}

type startKind int

const (
	// connectPage: no hub to enter, the page that pairs with one shows.
	connectPage startKind = iota
	// localMode: the shell starts its own endpoint and enters it.
	localMode
	// remoteMode: the shell enters the hub it entered last.
	remoteMode
)

// startPlan is where the app goes on launch.
type startPlan struct {
	kind  startKind
	hubID string
}

// planOf reads hubs.json: the mode the app was last in, and for a remote hub
// whether this device is signed in to it. A hub with no ticket, one that was
// left, or one never paired is the connect page's.
func planOf(hubs *store.HubStore) startPlan {
	switch hubs.Mode() {
	case store.ModeStandalone:
		return startPlan{kind: localMode}
	case store.ModeRemote:
		if route, ok := hubs.ActiveRoute(); ok && route.Token != "" {
			return startPlan{kind: remoteMode, hubID: route.HubID}
		}
	}
	return startPlan{kind: connectPage}
}

// saved is the hub the window opens with: the last remote one. The local
// endpoint's has to be started first.
func (s *shell) saved() *client.Hub {
	if s.plan.kind != remoteMode {
		return nil
	}
	hub, err := client.Open(store.NewVault(s.hubs, s.key, s.plan.hubID))
	if err != nil {
		panic(err)
	}
	return hub
}

// opened is called as the client's view is made: the local mode's endpoint
// starts.
func (s *shell) opened(w *desktop.Handle) {
	s.attach(w)
	if s.plan.kind == localMode {
		go s.enterLocal()
	}
}

// away tells the window, once it has its view, that the shell hid it or showed
// it again.
func (s *shell) away(away bool) {
	s.mu.Lock()
	w := s.window
	s.mu.Unlock()
	if w != nil {
		w.Away(away)
	}
}

// attach has the shell drive the window from now on, taking it to the session
// a notification named before.
func (s *shell) attach(w window) {
	s.mu.Lock()
	s.window = w
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	if pending != nil {
		w.OpenSession(*pending)
	}
}

// signedOut is called as the hub refuses this device: what signed it in is
// forgotten, and the connect page shows. The local endpoint is entered from
// there as the person asks: one who signed out of it would find the app
// signed in again.
func (s *shell) signedOut() {
	// The window is on the hub of the mode: a switch that failed restored it.
	if err := s.hubs.ClearHubToken(""); err != nil {
		s.report("无法清除登录信息", err)
	}
	s.notify()
}

// enterLocal starts the local endpoint the app was last in and signs the
// window in to it, as the app launches; if it cannot, the connect page says
// why.
func (s *shell) enterLocal() {
	s.mu.Lock()
	w := s.window
	s.mu.Unlock()
	w.Status("正在启动本机端点…")
	cfg := s.hubs.StandaloneConfig()
	hub, err := s.connectLocal(context.Background(), cfg.Port, cfg.ListenAll, s.deviceTitle)
	w.Status("")
	if err != nil {
		s.Leave(err)
		return
	}
	w.SetHub(hub)
}

// connectLocal starts the endpoint on port, and returns the hub signed in:
// with the ticket it kept, or the device key of an earlier pairing, or paired,
// the owner being this app, which approves the pairing itself.
func (s *shell) connectLocal(ctx context.Context, port uint16, listenAll bool, device string) (*client.Hub, error) {
	port, err := s.standalone.Start(ctx, port, listenAll)
	if err != nil {
		return nil, err
	}
	if err := s.hubs.UpdateStandaloneSettings(port, listenAll); err != nil {
		return nil, err
	}
	defer s.notify()
	vault := store.NewVault(s.hubs, s.key, store.StandaloneHubID)
	hub, err := s.signIn(ctx, vault)
	if !errors.Is(err, appshell.ErrNotPaired) {
		return hub, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var approval error
	hub, err = client.Pair(ctx, vault, fmt.Sprintf("http://127.0.0.1:%d", port), device, func(code string) {
		// The hub waits for the owner to approve, who is this app.
		if approval = s.standalone.AutoApprove(ctx, code); approval != nil {
			cancel()
		}
	})
	return hub, errors.Join(approval, err)
}

// signIn opens the hub of the vault and has it answer: signed in with the
// ticket the vault holds, or else with the device key of an earlier pairing.
// A hub that does not know this device is ErrNotPaired; one that does not
// answer is the error.
func (s *shell) signIn(ctx context.Context, v *store.Vault) (*client.Hub, error) {
	ticket, device, err := v.Ticket()
	if err != nil {
		return nil, err
	}
	if ticket == "" && device == "" {
		return nil, appshell.ErrNotPaired
	}
	hub, err := client.Open(v)
	if err != nil {
		return nil, err
	}
	auth := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(hub.HTTP, hub.BaseURL)))
	_, err = auth.Me(ctx, &hubv1.MeRequest{})
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated, connect.CodeNotFound, connect.CodePermissionDenied:
		return nil, appshell.ErrNotPaired
	}
	return hub, err
}

// enterHub makes the kept hub the app's mode and signs in to it.
func (s *shell) enterHub(ctx context.Context, id string) (*client.Hub, error) {
	if err := s.hubs.SelectHub(id); err != nil {
		return nil, err
	}
	defer s.notify()
	return s.signIn(ctx, store.NewVault(s.hubs, s.key, id))
}

// onNotificationClick takes the window to the session a notification names,
// whether the notification is of this run or of the one the click launched.
func (s *shell) onNotificationClick(id string) {
	if key, ok := desktop.SessionOfTag(id); ok {
		s.openSession(key)
	}
}

// openSession brings the window to the front, at the session.
func (s *shell) openSession(key state.SessionKey) {
	s.mu.Lock()
	w := s.window
	if w == nil {
		s.pending = &key
	}
	s.mu.Unlock()
	s.show()
	if w != nil {
		w.OpenSession(key)
	}
}

// startForward makes 127.0.0.1:port reach the same port of the node, through
// the hub the window is signed in to.
func (s *shell) startForward(act state.Actions, node string, port int) error {
	hub := act.Hub()
	h := &client.Hub{BaseURL: hub.URL, HTTP: hub.HTTP}
	_, err := s.forwards.Start(node, uint16(port), func(ctx context.Context, node string) (*websocket.Conn, error) {
		return h.DialWS(ctx, "/nodes/"+node+"/trizano.node.v1.PreviewService/Dial")
	})
	return err
}

func (s *shell) stopForward(port int) { s.forwards.Stop(uint16(port)) }

// report tells the person what went wrong; the dialog waits for them, so it
// has a goroutine of its own.
func (s *shell) report(what string, err error) {
	log.Printf("%s：%v", what, err)
	go mygo.Dialog.Error(what, err.Error())
}

// seedNotifications gives the client's settings, in the file at path, the
// notification mode hubs.json kept before the settings were its own, unless
// they have one: the person chose it in the old window and would find it
// changed. It does so once.
func seedNotifications(path string, hubs *store.HubStore) error {
	mode, err := hubs.TakeNotifyMode()
	if err != nil || mode == "" {
		return err
	}
	values := map[string]string{}
	switch data, err := os.ReadFile(path); {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &values); err != nil {
			return err
		}
	}
	settings := map[string]json.RawMessage{}
	if raw, ok := values[settingsKey]; ok {
		if err := json.Unmarshal([]byte(raw), &settings); err != nil {
			return err
		}
	}
	if _, ok := settings[notificationsKey]; ok {
		return nil
	}
	settings[notificationsKey], _ = json.Marshal(mode)
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	values[settingsKey] = string(raw)
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
