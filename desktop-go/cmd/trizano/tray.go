package main

import (
	_ "embed"
	"fmt"
	"log"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/desktop"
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
		tray.OnClick(s.showWindow)
		tray.OnRightClick(func() {
			menu := s.buildTrayMenu()
			tray.SetMenu(menu)
			tray.PopUpMenu()
			tray.SetMenu(nil)
		})
	case "windows":
		tray.OnClick(s.showWindow)
	}
}

func (s *shell) buildTrayMenu() *mygo.Menu {
	s.mu.Lock()
	sum := s.summary
	webURL := s.webURL
	updateLabel := s.updateLabel
	updateEnabled := s.updateEnabled
	s.mu.Unlock()

	items := []*mygo.MenuItem{
		{ID: "show", Label: "打开 Trizano", Click: func(*mygo.MenuItem, *mygo.Window) { s.showWindow() }},
		{ID: "status", Label: formatTrayStatus(sum.Waiting, sum.Running), Disabled: true},
	}

	if len(sum.Items) > 0 {
		items = append(items,
			mygo.Separator(),
			&mygo.MenuItem{ID: "waiting_header", Label: "等你处理", Disabled: true},
		)
		shown, extra := trayWaiting(sum.Items)
		for i, it := range shown {
			items = append(items, &mygo.MenuItem{
				ID:    fmt.Sprintf("waiting_%d", i),
				Label: formatWaitingMenuItem(it),
				Click: func(*mygo.MenuItem, *mygo.Window) { s.openSession(it.Key) },
			})
		}
		if extra > 0 {
			items = append(items, &mygo.MenuItem{
				ID:    "waiting_more",
				Label: fmt.Sprintf("还有 %d 个待处理会话…", extra),
				Click: func(*mygo.MenuItem, *mygo.Window) { s.showWindow() },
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

// trayWaiting is the sessions the tray lists, the first few of those that
// wait, and how many more wait.
func trayWaiting(waiting []desktop.Waiting) (shown []desktop.Waiting, extra int) {
	shown = waiting[:min(len(waiting), maxTrayWaitingItems)]
	return shown, len(waiting) - len(shown)
}

func (s *shell) refreshTrayMenu() {
	if s.tray == nil || runtime.GOOS == "darwin" {
		return
	}
	mygo.RunOnMain(func() { s.tray.SetMenu(s.buildTrayMenu()) })
}

func (s *shell) openTrayWebURL() {
	s.mu.Lock()
	u := s.webURL
	s.mu.Unlock()
	if u != "" {
		_ = mygo.Shell.OpenExternal(u)
	}
}

// updateTrayState is the model's sessions that wait and run, as they change.
func (s *shell) updateTrayState(sum desktop.Summary) {
	s.mu.Lock()
	s.summary = sum
	s.mu.Unlock()
	if s.tray == nil {
		return
	}
	s.tray.SetToolTip(formatTrayToolTip(sum.Waiting, sum.Running))
	s.refreshTrayMenu()
}

func (s *shell) setWebURL(webURL string) {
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

func formatTrayStatus(waiting, running int) string {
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

func formatTrayToolTip(waiting, running int) string {
	switch {
	case waiting > 0:
		return fmt.Sprintf("Trizano（%d 个待确认）", waiting)
	case running > 0:
		return fmt.Sprintf("Trizano（%d 个运行中）", running)
	default:
		return appName
	}
}

func formatWaitingMenuItem(it desktop.Waiting) string {
	title := it.Title
	if title == "" {
		title = it.Key.Session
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
