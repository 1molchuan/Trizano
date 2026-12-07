// Command trizano runs the MyGo desktop shell for Trizano.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/1molchuan/trizano/desktop-go/internal/desktop"
	"github.com/1molchuan/trizano/desktop-go/internal/forward"
	"github.com/1molchuan/trizano/desktop-go/internal/notify"
	"github.com/1molchuan/trizano/desktop-go/internal/proxy"
	"github.com/1molchuan/trizano/desktop-go/internal/standalone"
	"github.com/1molchuan/trizano/desktop-go/internal/store"
)

const appName = "Trizano"

// windowBackgroundColor matches the default "codex" theme --background in
// web/src/index.css so the window never flashes white before the page paints.
const windowBackgroundColor = "light-dark(#ffffff, #141518)"

// buildVersion is the fallback version when running unpackaged (outside mygo build).
var buildVersion = "0.0.0-dev"

type shell struct {
	hubs       *store.HubStore
	standalone desktop.Standalone
	forwards   desktop.Forwards
	proxy      desktop.ProxyServer
	updater    *shellUpdater
	watcher    *notify.Watcher
	reaper     *windowReaper
	win        atomic.Pointer[mygo.Window]

	origin  string
	preload string

	tray          *mygo.Tray
	appUpdateItem *mygo.MenuItem

	mu             sync.Mutex
	webURL         string
	waiting        uint32
	running        uint32
	waitingItems   []notify.WaitingItem
	updateLabel    string
	updateEnabled  bool
	windowTheme    mygo.ThemeSource
	windowThemeSet bool
	notifs         map[string]*mygo.Notification

	explicitQuit atomic.Bool
	// quitting is read/written on the main thread only (OnBeforeQuit -> OnClose).
	quitting     bool
	shutdownOnce sync.Once
}

func main() {
	mygo.App.SetName(appName)

	dataDir, err := store.DataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法解析应用数据目录：%v\n", err)
		os.Exit(1)
	}
	mygo.App.SetPath(mygo.PathUserData, dataDir)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	mygo.Use(updater.New(updater.Options{
		Language: "zh-Hans",
	}))

	s := &shell{
		updateLabel:   "检查更新…",
		updateEnabled: true,
		notifs:        make(map[string]*mygo.Notification),
	}
	exitCode := 0

	// Keep the process alive in the system tray when the window is destroyed to reclaim WebView memory.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { s.openWindow("") })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			s.openWindow("")
		}
	})
	mygo.App.OnNotificationClick(func(id string) { s.openWindow(sessionRouteFromTag(id)) })
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if s.updater != nil && s.updater.interceptQuit(e) {
			return
		}
		s.quitting = true
	})
	mygo.App.OnQuit(s.shutdown)

	mygo.App.WhenReady(func() {
		if err := s.start(dataDir); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			mygo.Dialog.Error("无法启动 Trizano", err.Error())
			exitCode = 1
			mygo.App.Quit()
		}
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "启动 Trizano 失败：%v\n", err)
		s.shutdown()
		os.Exit(1)
	}
	s.shutdown()
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func (s *shell) start(dataDir string) error {
	if !mygo.WebViewAvailable() {
		return errors.New(missingWebViewMessage())
	}

	deviceKey, err := store.LoadOrCreateDeviceKey(filepath.Join(dataDir, "device_key.pem"))
	if err != nil {
		return fmt.Errorf("初始化设备密钥失败：%w", err)
	}
	hubs, err := store.LoadHubStore(filepath.Join(dataDir, "hubs.json"))
	if err != nil {
		return fmt.Errorf("加载 Hub 配置失败：%w", err)
	}
	s.hubs = hubs

	resourceDir, _ := mygo.App.Path(mygo.PathResources)
	s.standalone = standalone.New(dataDir, resourceDir)
	s.forwards = forward.New()
	s.updater = newShellUpdater(s, hubs)
	s.reaper = newWindowReaper(s.destroyHiddenWindow)

	if runtime.GOOS == "darwin" {
		s.appUpdateItem = updater.MenuItem()
		s.appUpdateItem.Click = func(*mygo.MenuItem, *mygo.Window) { s.updater.handleMenuClick() }
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: appName, Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				s.appUpdateItem,
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
	}

	host, deviceTitle := detectDeviceNames()
	secret := generateSecret()

	s.initTray()
	s.updater.syncMenus()
	hooks := &nativeHooks{shell: s}

	srv, err := proxy.Start(desktop.Runtime{
		Hubs:        hubs,
		DeviceKey:   deviceKey,
		Standalone:  s.standalone,
		Forwards:    s.forwards,
		Hostname:    host,
		DeviceTitle: deviceTitle,
		Secret:      secret,
		Native:      hooks,
		Updater:     s.updater,
		OnRouteChanged: func() {
			if s.watcher != nil {
				s.watcher.NotifyRouteChanged()
			}
		},
	})
	if err != nil {
		return fmt.Errorf("启动本地代理服务失败：%w", err)
	}
	s.proxy = srv
	s.watcher = notify.StartWatcher(hubs, srv.UpstreamClient(), srv.RefreshEntries, &notifySink{shell: s})

	if hubs.Mode() == store.ModeStandalone {
		cfg := hubs.StandaloneConfig()
		go func() {
			actualPort, err := s.standalone.Start(context.Background(), cfg.Port, cfg.ListenAll)
			if err != nil {
				log.Printf("auto-start standalone hub: %v", err)
				return
			}
			if err := hubs.UpdateStandaloneSettings(actualPort, cfg.ListenAll); err != nil {
				log.Printf("save standalone port: %v", err)
			}
			hooks.SyncTrayWebURL(fmt.Sprintf("http://localhost:%d", actualPort))
			s.watcher.NotifyRouteChanged()
		}()
	}

	s.origin = srv.Origin()
	s.preload = buildPreloadScript(desktop.DesktopInfo{
		Platform:       desktopPlatform(),
		Version:        appVersion(),
		Hostname:       host,
		DeviceTitle:    deviceTitle,
		Secret:         secret,
		CustomTitleBar: true,
	})

	s.createWindow(s.origin + "/")
	return nil
}

// createWindow builds the main WebView window on the main thread, hidden until
// OnReadyToShow fires, and restores its previous bounds via StateKey.
func (s *shell) createWindow(targetURL string) {
	opts := mygo.WindowOptions{
		Title:           appName,
		URL:             targetURL,
		Width:           1340,
		Height:          860,
		MinWidth:        900,
		MinHeight:       620,
		Hidden:          true,
		BackgroundColor: windowBackgroundColor,
		StateKey:        "main",
		Page: mygo.PageOptions{
			PreloadScript:  s.preload,
			TrustedOrigins: []string{s.origin},
		},
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
	} else {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TitleBarHeight = 36
	}

	win := mygo.NewWindow(opts)
	// MyGo fires OnReadyToShow once per window (guarded by Window.readyShow), so
	// reloads and tray hides never pop the window back up.
	win.OnReadyToShow(func() {
		win.Show()
		win.Focus()
		mygo.App.Focus()
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if !s.quitting && s.tray != nil {
			e.PreventDefault()
			win.Hide()
			s.reaper.OnHidden()
		}
	})
	win.OnClosed(func() {
		if s.win.CompareAndSwap(win, nil) {
			s.refreshTrayMenu()
		}
	})

	s.mu.Lock()
	theme, themeSet := s.windowTheme, s.windowThemeSet
	s.mu.Unlock()
	if themeSet {
		win.SetWindowButtonsTheme(theme)
	}

	s.win.Store(win)
	s.refreshTrayMenu()
}

// openWindow shows and focuses the main window (recreating it if it was
// destroyed while hidden in the tray) and navigates to route when non-empty.
func (s *shell) openWindow(route string) {
	mygo.RunOnMain(func() {
		if s.quitting || s.origin == "" {
			return
		}
		s.reaper.OnShown()
		if win := s.win.Load(); win != nil {
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			win.Focus()
			mygo.App.Focus()
			if route != "" {
				navigateWindow(win, route)
			}
			return
		}
		targetURL := s.origin + "/"
		if route != "" {
			targetURL = s.origin + route
		}
		s.createWindow(targetURL)
	})
}

func (s *shell) destroyHiddenWindow() {
	mygo.RunOnMain(func() {
		win := s.win.Load()
		if win == nil || s.quitting || win.IsVisible() {
			return
		}
		s.win.CompareAndSwap(win, nil)
		win.Destroy()
		s.refreshTrayMenu()
	})
}

func navigateWindow(win *mygo.Window, route string) {
	encoded, err := json.Marshal(route)
	if err != nil {
		return
	}
	js := fmt.Sprintf("((p)=>{if(window.__trizanoNavigate)window.__trizanoNavigate(p);else location.assign(p)})(%s)", encoded)
	go func() {
		_, _ = win.Page().Eval(js)
	}()
}

func sessionRoute(nodeID, sessionName string) string {
	id := strings.TrimPrefix(sessionName, "sessions/")
	return "/s/" + url.PathEscape(nodeID) + "/" + url.PathEscape(id)
}

func sessionRouteFromTag(tag string) string {
	nodeID, sessionID, ok := strings.Cut(tag, "/sessions/")
	if !ok || nodeID == "" || sessionID == "" {
		return ""
	}
	return "/s/" + url.PathEscape(nodeID) + "/" + url.PathEscape(sessionID)
}

func (s *shell) shutdown() {
	s.shutdownOnce.Do(func() {
		if s.reaper != nil {
			s.reaper.Stop()
		}
		if s.watcher != nil {
			s.watcher.Close()
		}
		if s.updater != nil {
			s.updater.close()
		}
		if s.forwards != nil {
			s.forwards.StopAll()
		}
		if s.standalone != nil {
			s.standalone.Stop()
		}
		if s.proxy != nil {
			_ = s.proxy.Close()
		}
	})
}

func buildPreloadScript(info desktop.DesktopInfo) string {
	raw, err := json.Marshal(info)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf(`window.__TRIZANO_DESKTOP_INFO__ = %s;
(() => {
  const css = '[data-drag-region]:not([data-drag-region="false"]) { --app-region: drag; }\n' +
    '[data-drag-region="false"], [role="button"], [role="menuitem"], [role="tab"] { --app-region: no-drag; }';
  const attach = () => {
    if (document.adoptedStyleSheets) {
      const sheet = new CSSStyleSheet();
      sheet.replaceSync(css);
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
      return;
    }
    const style = document.createElement('style');
    style.textContent = css;
    (document.head || document.documentElement).append(style);
  };
  if (document.head || document.documentElement) attach();
  else document.addEventListener('DOMContentLoaded', attach, { once: true });
})();`, raw)
}

func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return buildVersion
}

func generateSecret() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func rawHostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "Desktop"
	}
	h = strings.TrimSpace(strings.TrimSuffix(h, ".local"))
	if h == "" {
		return "Desktop"
	}
	return h
}

func missingWebViewMessage() string {
	switch runtime.GOOS {
	case "linux":
		return "未检测到系统 WebView 运行时（WebKitGTK），无法打开 Trizano 界面。请安装系统包后重试（Debian/Ubuntu：libwebkit2gtk-4.1-0；Fedora：webkit2gtk4.1）。"
	case "windows":
		return "未检测到 Microsoft Edge WebView2 运行时，无法打开 Trizano 界面。请安装 WebView2 Runtime 后重试。"
	default:
		return "当前系统缺少可用的 WebView 运行时，无法打开 Trizano 界面。"
	}
}
