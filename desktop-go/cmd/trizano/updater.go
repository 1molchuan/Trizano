package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	appshell "github.com/1molchuan/trizano/native/app/shell"
)

// waitPoll is how often a restart that waits for the tasks looks at how many
// are left; they end in seconds to hours, and the count is a local call.
const waitPoll = 2 * time.Second

type shellUpdater struct {
	shell *shell
	// local says the app runs its own endpoint, whose tasks the restart may
	// wait for; turns counts them, looked at every poll; relaunch restarts
	// the app; changed is told when what the menus say changes.
	local    func() bool
	turns    func() int
	poll     time.Duration
	relaunch func()
	changed  func()
	// unsaved says an editor has edits that are not saved, which a restart
	// that nobody is there to confirm does not throw away.
	unsaved func() bool

	mu                sync.Mutex
	installed         bool
	installedVersion  string
	relaunchConfirmed bool
	prompting         bool
	waitCancel        context.CancelFunc
	waitTasks         int
	offChange         func()
	offInstalled      func()
}

func newShellUpdater(s *shell) *shellUpdater {
	u := &shellUpdater{
		shell: s,
		local: func() bool { return s.hubs.Mode() == store.ModeStandalone },
		turns: func() int {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return s.standalone.RunningTurns(ctx)
		},
		poll:     waitPoll,
		relaunch: func() { mygo.App.Relaunch() },
		unsaved:  s.unsaved.Load,
	}
	u.changed = func() {
		u.syncMenus()
		s.notify()
	}
	u.offChange = updater.OnChange(u.syncMenus)
	u.offInstalled = updater.OnInstalled(u.onInstalled)
	return u
}

func (u *shellUpdater) close() {
	u.cancelPendingRestart()
	u.offChange()
	u.offInstalled()
}

func (u *shellUpdater) onInstalled() {
	u.mu.Lock()
	u.installed = true
	u.installedVersion = updater.AvailableVersion()
	u.mu.Unlock()
	u.changed()
}

// pending says a restart waits for the tasks, and waitingFor how many are left.
func (u *shellUpdater) pending() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.waitCancel != nil
}

func (u *shellUpdater) waitingFor() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.waitTasks
}

// state is the update as the settings show it.
func (u *shellUpdater) state() appshell.Update {
	u.mu.Lock()
	installed, version, waiting := u.installed, u.installedVersion, u.waitTasks
	pending := u.waitCancel != nil
	u.mu.Unlock()
	st := appshell.Update{
		Current: mygo.App.Version(), AutoCheck: updater.AutomaticChecks(), AutoDownload: updater.AutomaticDownloads(),
		LastCheck: updater.LastCheck(), PendingRestart: pending, Waiting: waiting,
	}
	switch avail := updater.AvailableVersion(); {
	case !mygo.Updater.Enabled():
		st.Status = appshell.Unsupported
	case installed:
		st.Status, st.Version = appshell.Ready, version
	case avail != "":
		st.Status, st.Version = appshell.Available, avail
	default:
		st.Status = appshell.UpToDate
	}
	return st
}

// restart restarts onto the update that was downloaded, or stops waiting to.
func (u *shellUpdater) restart(how appshell.Restart) error {
	if how == appshell.RestartCancel {
		u.cancelPendingRestart()
		return nil
	}
	u.mu.Lock()
	installed := u.installed
	u.mu.Unlock()
	if !installed {
		return errors.New("当前没有已下载完成的更新")
	}
	if how == appshell.RestartWhenIdle && u.local() {
		if n := u.turns(); n > 0 {
			u.startWaitRestart(n)
			return nil
		}
	}
	u.forceRelaunch()
	return nil
}

func (u *shellUpdater) handleMenuClick() {
	u.mu.Lock()
	pending := u.waitCancel != nil
	installed := u.installed
	u.mu.Unlock()

	if pending {
		u.cancelPendingRestart()
		return
	}
	if installed {
		go u.requestRelaunchWithPrompt()
		return
	}
	updater.CheckForUpdates()
}

func (u *shellUpdater) requestRelaunchWithPrompt() {
	if u.local() {
		if n := u.turns(); n > 0 {
			u.showRelaunchDialog(n)
			return
		}
	}
	u.forceRelaunch()
}

// interceptQuit guards against relaunching from MyGo's native update window
// while local node sessions are still running.
func (u *shellUpdater) interceptQuit(e *mygo.QuitEvent) bool {
	if e.SessionEnding || u.shell.explicitQuit.Load() {
		return false
	}
	u.mu.Lock()
	if !u.installed || u.relaunchConfirmed || !u.local() {
		u.mu.Unlock()
		return false
	}
	if u.prompting {
		u.mu.Unlock()
		e.PreventDefault()
		return true
	}
	u.mu.Unlock()

	n := u.turns()
	if n == 0 {
		return false
	}
	e.PreventDefault()
	go u.showRelaunchDialog(n)
	return true
}

func (u *shellUpdater) showRelaunchDialog(n int) {
	u.mu.Lock()
	if u.prompting {
		u.mu.Unlock()
		return
	}
	u.prompting = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.prompting = false
		u.mu.Unlock()
	}()

	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        u.shell.win.Load(),
		Type:          mygo.MessageWarning,
		Title:         "重新启动以完成更新",
		Message:       fmt.Sprintf("本机还有 %d 个任务在运行，它们会在后台继续，界面会短暂重连", n),
		Buttons:       []string{"仍要重启", "等任务结束后重启", "取消"},
		DefaultButton: 1,
		CancelButton:  2,
	})
	if err != nil {
		return
	}
	switch res.Button {
	case 0:
		u.forceRelaunch()
	case 1:
		u.startWaitRestart(n)
	}
}

func (u *shellUpdater) forceRelaunch() {
	u.cancelPendingRestart()
	u.mu.Lock()
	u.relaunchConfirmed = true
	u.mu.Unlock()
	u.relaunch()
}

// startWaitRestart restarts as the last of the tasks, of which there are
// initial now, ends, telling the menus how many are left.
func (u *shellUpdater) startWaitRestart(initial int) {
	u.mu.Lock()
	if u.waitCancel != nil {
		u.waitCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.waitCancel = cancel
	u.waitTasks = initial
	u.mu.Unlock()
	u.changed()

	go func() {
		ticker := time.NewTicker(u.poll)
		defer ticker.Stop()
		for {
			n := u.turns()
			if ctx.Err() != nil {
				return
			}
			// The tasks are done, and the restart waits for the edits.
			if n == 0 && !u.unsaved() {
				u.forceRelaunch()
				return
			}
			u.mu.Lock()
			changed := u.waitTasks != n
			u.waitTasks = n
			u.mu.Unlock()
			if changed {
				u.changed()
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (u *shellUpdater) cancelPendingRestart() {
	u.mu.Lock()
	cancel := u.waitCancel
	u.waitCancel = nil
	u.waitTasks = 0
	u.mu.Unlock()
	if cancel != nil {
		cancel()
		u.changed()
	}
}

func (u *shellUpdater) syncMenus() {
	u.mu.Lock()
	installed := u.installed
	installedVer := u.installedVersion
	pending := u.waitCancel != nil
	waitTasks := u.waitTasks
	u.mu.Unlock()

	enabled := mygo.Updater.Enabled()
	pkgManaged := !enabled && !mygo.IsDev()
	avail := updater.AvailableVersion()

	trayLabel := "检查更新…"
	appLabel := "检查更新…"
	switch {
	case pending:
		trayLabel = fmt.Sprintf("等待 %d 个任务完成后重启（点击取消）", waitTasks)
		appLabel = trayLabel
	case installed:
		trayLabel = fmt.Sprintf("重启并更新到 %s", installedVer)
		appLabel = trayLabel
	case avail != "":
		trayLabel = fmt.Sprintf("有新版本 %s 可用…", avail)
		appLabel = fmt.Sprintf("检查更新…（%s 可用）", avail)
	}

	u.shell.setTrayUpdateMenu(trayLabel, !pkgManaged)
	mygo.RunOnMain(func() {
		if u.shell.appUpdateItem != nil {
			u.shell.appUpdateItem.SetLabel(appLabel)
			u.shell.appUpdateItem.SetEnabled(!pkgManaged)
		}
	})
}
