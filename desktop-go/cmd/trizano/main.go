// Command trizano runs the MyGo desktop shell for Trizano: the native client
// in a window, with the tray, the notifications, the updates, the local
// endpoint and the port forwards around it.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/1molchuan/trizano/desktop-go/internal/forward"
	"github.com/1molchuan/trizano/desktop-go/internal/standalone"
	"github.com/1molchuan/trizano/desktop-go/internal/store"
	"github.com/1molchuan/trizano/native/app/browserpane"
	"github.com/1molchuan/trizano/native/app/diag"
	nativestore "github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/desktop"
)

const appName = "Trizano"

// windowBackgroundColor matches the default theme's --background (light and
// dark) so the window never flashes white before the client paints.
const windowBackgroundColor = "light-dark(#ffffff, #141518)"

func main() {
	// The child that renders diagrams is this program, started by it.
	if desktop.Subcommand() {
		return
	}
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
	// How MyGo draws, which it reads as it makes the first window.
	chosen, err := chosenDrawing(dataDir, runtime.GOOS)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取绘制方式失败：%v\n", err)
		os.Exit(1)
	}
	render := useDrawing(chosen, defaultDrawing(runtime.GOOS))
	// The client's own settings sit beside the rest of the app's data.
	nativestore.Path = filepath.Join(dataDir, "storage.json")
	diag.Dir = filepath.Join(dataDir, "diagnostics")

	mygo.Use(updater.New(updater.Options{
		Language: "zh-Hans",
	}))

	s := &shell{updateLabel: "检查更新…", updateEnabled: true, dataDir: dataDir, render: render}
	s.show, s.ask, s.saveFailed, s.quit = s.showWindow, askUnsaved, showUnsaved, mygo.App.Quit
	exitCode := 0

	// The window is never destroyed: closing it hides it, and the process
	// stays, in the system tray where there is one.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { s.showWindow() })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			s.showWindow()
		}
	})
	mygo.App.OnNotificationClick(s.onNotificationClick)
	mygo.App.OnBeforeQuit(s.beforeQuit)
	mygo.App.OnQuit(s.shutdown)

	desktop.Prepare()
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
	key, err := store.LoadOrCreateDeviceKey(filepath.Join(dataDir, "device_key.pem"))
	if err != nil {
		return fmt.Errorf("初始化设备密钥失败：%w", err)
	}
	hubs, err := store.LoadHubStore(filepath.Join(dataDir, "hubs.json"))
	if err != nil {
		return fmt.Errorf("加载 Hub 配置失败：%w", err)
	}
	if err := seedNotifications(nativestore.Path, hubs); err != nil {
		return fmt.Errorf("带过通知方式失败：%w", err)
	}
	s.hubs, s.key = hubs, key

	resourceDir, _ := mygo.App.Path(mygo.PathResources)
	s.standalone = standalone.New(dataDir, resourceDir)
	s.forwards = forward.New()
	s.updater = newShellUpdater(s)
	_, s.deviceTitle = detectDeviceNames()
	s.plan = planOf(hubs)
	s.connect, s.stopLocal = s.enterHub, s.standalone.Stop
	// The browser pane's forwards are the shell's, which stops them as it quits.
	browserpane.UseForwarder(s.startForward, s.stopForward)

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

	s.initTray()
	s.updater.syncMenus()
	s.createWindow()
	return nil
}

// windowOptions are those of a window of the app, with the title bar the
// client draws under the system's window buttons.
func windowOptions(width, height int) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:           appName,
		Width:           width,
		Height:          height,
		BackgroundColor: windowBackgroundColor,
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
	} else {
		opts.TitleBarStyle = mygo.TitleBarHidden
		// The height of the client's own headers' bar.
		opts.TitleBarHeight = 36
	}
	return opts
}

// createWindow makes the main window on the main thread, hidden until the
// client has painted, and restores its previous bounds via StateKey.
func (s *shell) createWindow() {
	opts := windowOptions(1340, 860)
	opts.MinWidth, opts.MinHeight = 900, 620
	opts.Hidden = true
	opts.StateKey = "main"
	win := desktop.NewWindow(opts, &desktop.Program{
		Saved: s.saved,
		Shell: s,
		Host:  &desktop.Host{Opened: s.opened, SignedOut: s.signedOut, Summary: s.updateTrayState},
		// A terminal's window is the web popup's size, and keeps no place.
		Popout: windowOptions(960, 640),
	})
	// MyGo fires OnReadyToShow once per window, so a tray hide never pops the
	// window back up.
	win.OnReadyToShow(func() {
		win.Show()
		win.Focus()
		mygo.App.Focus()
	})
	win.OnClose(func(e *mygo.CloseEvent) { s.closeMain(e, win.Hide) })
	theme.BindWindowButtons(win)
	s.win.Store(win)
}

// closeMain hides the main window as it is closed, unless the app quits, tray
// or not (without one a second launch or the Dock brings it back); it asks
// nothing, for the app and its editors stay.
func (s *shell) closeMain(e *mygo.CloseEvent, hide func()) {
	if !s.quitting {
		e.PreventDefault()
		hide()
		s.away(true)
	}
}

// quitAnswer is what the person says of the edits that are not saved as the
// app quits.
type quitAnswer int

const (
	quitCancel quitAnswer = iota
	quitDiscard
	quitSave
)

// beforeQuit is what a quit goes through, whether the tray's, the menu's or
// an update's: first the edits that are not saved, then the tasks that run.
func (s *shell) beforeQuit(e *mygo.QuitEvent) {
	// The system ends the session whatever is asked.
	if !e.SessionEnding && s.unsaved.Load() {
		switch s.answer() {
		case quitDiscard:
		case quitSave:
			// The quit goes on, if they are all saved, as a quit of its own.
			e.PreventDefault()
			s.show()
			s.saveThenQuit()
			return
		default:
			e.PreventDefault()
			s.explicitQuit.Store(false)
			s.show()
			return
		}
	}
	if s.updater != nil && s.updater.interceptQuit(e) {
		return
	}
	s.quitting = true
}

// answer asks what to do with the edits that are not saved. The dialog keeps
// the loop going, so a second quit may come in: it is a refusal.
func (s *shell) answer() quitAnswer {
	if s.asking {
		return quitCancel
	}
	s.asking = true
	defer func() { s.asking = false }()
	return s.ask()
}

// saveThenQuit has the window save every file with edits not saved, and quits
// once they all are; with some that could not be, the app stays and says which.
func (s *shell) saveThenQuit() {
	s.saveAll(func(unsaved []string) {
		if len(unsaved) > 0 {
			s.explicitQuit.Store(false)
			s.saveFailed(unsaved)
			return
		}
		s.quit()
	})
}

// askUnsaved is the dialog of that question: saving first is the default.
func askUnsaved() quitAnswer {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageWarning,
		Title:         "有未保存的修改，要先保存再退出吗？",
		Message:       "选择“不保存退出”，未保存的编辑内容将会丢失。",
		Buttons:       []string{"全部保存后退出", "不保存退出", "取消"},
		DefaultButton: 0,
		CancelButton:  2,
	})
	switch {
	case err != nil:
		return quitCancel
	case res.Button == 0:
		return quitSave
	case res.Button == 1:
		return quitDiscard
	}
	return quitCancel
}

// maxListed is how many files showUnsaved names: a dialog of a few lines, and
// the window has the rest.
const maxListed = 8

// showUnsaved says which files could not be saved, so that the app stays.
func showUnsaved(unsaved []string) {
	listed := unsaved[:min(len(unsaved), maxListed)]
	text := strings.Join(listed, "\n")
	if len(unsaved) > len(listed) {
		text += fmt.Sprintf("\n……共 %d 个", len(unsaved))
	}
	mygo.Dialog.Message(mygo.MessageOptions{
		Type:    mygo.MessageWarning,
		Title:   "有文件未能保存，已取消退出",
		Message: text + "\n\n这些标签已保留，请在编辑器里处理后再退出。",
		Buttons: []string{"好"},
	})
}

// showWindow shows and focuses the main window.
func (s *shell) showWindow() {
	mygo.RunOnMain(func() {
		win := s.win.Load()
		if s.quitting || win == nil {
			return
		}
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
		mygo.App.Focus()
		s.away(false)
	})
}

func (s *shell) shutdown() {
	s.shutdownOnce.Do(func() {
		if s.updater != nil {
			s.updater.close()
		}
		if s.forwards != nil {
			s.forwards.StopAll()
		}
		if s.standalone != nil {
			s.standalone.Stop()
		}
	})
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
