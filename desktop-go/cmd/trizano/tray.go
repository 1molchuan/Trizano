package main

import (
	_ "embed"
	"fmt"
	"log"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/desktop-go/internal/notify"
)

//go:embed tray_icon.png
var trayIconPNG []byte

// maxTrayWaitingItems caps dynamic waiting-session entries so the OS tray menu stays compact.
const maxTrayWaitingItems = 5

// maxTrayTitleRunes trims long session titles so tray menu items remain readable.
const maxTrayTitleRunes = 32

func (s *shell) initTray() {
	opts := mygo.TrayOptions{
		ID:      "main-tray",
		Icon:    trayIconPNG,
		ToolTip: appName,
	}
	if runtime.GOOS != "darwin" {
		opts.Menu = s.buildTrayMenu()
	}

	tray, err := mygo.NewTray(opts)
	if err != nil {
		log.Printf("tray unavailable: %v", err)
		return
	}
	s.tray = tray

	switch runtime.GOOS {
	case "darwin":
		tray.OnClick(func() { s.openWindow("") })
		tray.OnRightClick(func() {
			menu := s.buildTrayMenu()
			tray.SetMenu(menu)
			tray.PopUpMenu()
			tray.SetMenu(nil)
		})
	case "windows":
		tray.OnClick(func() { s.openWindow("") })
	}
}

func (s *shell) buildTrayMenu() *mygo.Menu {
	s.mu.Lock()
	waiting := s.waiting
	running := s.running
	waitingItems := append([]notify.WaitingItem(nil), s.waitingItems...)
	webURL := s.webURL
	updateLabel := s.updateLabel
	updateEnabled := s.updateEnabled
	s.mu.Unlock()

	items := []*mygo.MenuItem{
		{ID: "show", Label: "打开 Trizano", Click: func(*mygo.MenuItem, *mygo.Window) { s.openWindow("") }},
		{ID: "status", Label: formatTrayStatus(waiting, running), Disabled: true},
	}

	if len(waitingItems) > 0 {
		items = append(items,
			mygo.Separator(),
			&mygo.MenuItem{ID: "waiting_header", Label: "等你处理", Disabled: true},
		)
		shown := min(len(waitingItems), maxTrayWaitingItems)
		for i := range shown {
			it := waitingItems[i]
			route := sessionRoute(it.NodeID, it.SessionName)
			items = append(items, &mygo.MenuItem{
				ID:    fmt.Sprintf("waiting_%d", i),
				Label: formatWaitingMenuItem(it),
				Click: func(*mygo.MenuItem, *mygo.Window) { s.openWindow(route) },
			})
		}
		if extra := len(waitingItems) - shown; extra > 0 {
			items = append(items, &mygo.MenuItem{
				ID:    "waiting_more",
				Label: fmt.Sprintf("还有 %d 个待处理会话…", extra),
				Click: func(*mygo.MenuItem, *mygo.Window) { s.openWindow("") },
			})
		}
	}

	webLabel := "本地 Web 端（未启动）"
	if webURL != "" {
		webLabel = fmt.Sprintf("打开本地 Web 端 (%s)", webURL)
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			ID:       "open_web",
			Label:    webLabel,
			Disabled: webURL == "",
			Click:    func(*mygo.MenuItem, *mygo.Window) { s.openTrayWebURL() },
		},
		&mygo.MenuItem{
			ID:       "check_updates",
			Label:    updateLabel,
			Disabled: !updateEnabled,
			Click:    func(*mygo.MenuItem, *mygo.Window) { s.updater.handleMenuClick() },
		},
		&mygo.MenuItem{
			ID:       "reload",
			Label:    "重新加载界面",
			Disabled: s.win.Load() == nil,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if w := s.win.Load(); w != nil {
					w.Page().Reload()
				}
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{
			ID:    "quit",
			Label: "退出 Trizano",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				s.explicitQuit.Store(true)
				mygo.App.Quit()
			},
		},
	)
	return mygo.NewMenu(items)
}

func (s *shell) refreshTrayMenu() {
	if s.tray == nil || runtime.GOOS == "darwin" {
		return
	}
	mygo.RunOnMain(func() {
		if s.tray != nil {
			s.tray.SetMenu(s.buildTrayMenu())
		}
	})
}

func (s *shell) openTrayWebURL() {
	s.mu.Lock()
	u := s.webURL
	s.mu.Unlock()
	if u != "" {
		_ = mygo.Shell.OpenExternal(u)
	}
}

func (s *shell) updateTrayState(waiting, running uint32, items []notify.WaitingItem) {
	s.mu.Lock()
	s.waiting = waiting
	s.running = running
	s.waitingItems = append([]notify.WaitingItem(nil), items...)
	s.mu.Unlock()
	if s.tray == nil {
		return
	}
	s.tray.SetToolTip(formatTrayToolTip(waiting, running))
	s.refreshTrayMenu()
}

func (s *shell) setTrayWebURL(webURL string) {
	s.mu.Lock()
	changed := s.webURL != webURL
	s.webURL = webURL
	s.mu.Unlock()
	if changed {
		s.refreshTrayMenu()
	}
}

func (s *shell) setTrayUpdateMenu(label string, enabled bool) {
	s.mu.Lock()
	s.updateLabel = label
	s.updateEnabled = enabled
	s.mu.Unlock()
	s.refreshTrayMenu()
}

func formatTrayStatus(waiting, running uint32) string {
	switch {
	case waiting == 0 && running == 0:
		return "状态：空闲"
	case running == 0:
		return fmt.Sprintf("待确认：%d", waiting)
	case waiting == 0:
		return fmt.Sprintf("运行中：%d", running)
	default:
		return fmt.Sprintf("待确认：%d · 运行中：%d", waiting, running)
	}
}

func formatTrayToolTip(waiting, running uint32) string {
	switch {
	case waiting > 0:
		return fmt.Sprintf("Trizano（%d 个待确认）", waiting)
	case running > 0:
		return fmt.Sprintf("Trizano（%d 个运行中）", running)
	default:
		return appName
	}
}

func formatWaitingMenuItem(it notify.WaitingItem) string {
	title := it.Title
	if title == "" {
		title = it.SessionName
	}
	runes := []rune(title)
	if len(runes) > maxTrayTitleRunes {
		title = string(runes[:maxTrayTitleRunes-1]) + "…"
	}
	if it.NodeTitle != "" {
		return fmt.Sprintf("%s · %s", title, it.NodeTitle)
	}
	return title
}
