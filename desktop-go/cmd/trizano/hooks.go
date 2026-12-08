package main

import (
	"errors"
	"fmt"
	"log"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/desktop-go/internal/desktop"
	"github.com/1molchuan/trizano/desktop-go/internal/notify"
	"github.com/1molchuan/trizano/desktop-go/internal/store"
)

type nativeHooks struct {
	shell *shell
}

var _ desktop.NativeHooks = (*nativeHooks)(nil)

func (h *nativeHooks) OpenExternal(url string) error {
	if err := mygo.Shell.OpenExternal(url); err != nil {
		return fmt.Errorf("无法打开外部链接：%w", err)
	}
	return nil
}

func (h *nativeHooks) OpenPath(path string) error {
	if err := mygo.Shell.OpenPath(path); err != nil {
		return fmt.Errorf("无法打开文件：%w", err)
	}
	return nil
}

func (h *nativeHooks) ShowItemInFolder(path string) {
	mygo.Shell.ShowItemInFolder(path)
}

func (h *nativeHooks) OpenWith(path string) error {
	return openWith(path)
}

func (h *nativeHooks) SetBadge(waiting, running uint32) {
	mygo.App.SetBadgeCount(int(waiting))
	h.shell.updateTrayState(waiting, running, nil)
}

func (h *nativeHooks) Notify(title, body, tag string, silent bool) error {
	if !mygo.NotificationsSupported() {
		return errors.New("当前运行环境不支持系统通知")
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:     tag,
		Title:  title,
		Body:   body,
		Silent: silent,
	})
	if err := n.Show(); err != nil {
		if errors.Is(err, mygo.ErrNotificationsDenied) {
			return errors.New("系统已关闭 Trizano 的通知权限，请在系统设置中允许通知")
		}
		return fmt.Errorf("发送系统通知失败：%w", err)
	}
	if tag != "" {
		h.shell.mu.Lock()
		h.shell.notifs[tag] = n
		h.shell.mu.Unlock()
	}
	return nil
}

func (h *nativeHooks) DismissNotification(tag string) {
	if tag == "" {
		return
	}
	h.shell.mu.Lock()
	n := h.shell.notifs[tag]
	delete(h.shell.notifs, tag)
	h.shell.mu.Unlock()
	if n != nil {
		n.Close()
	}
}

func (h *nativeHooks) NotificationPermission() (desktop.NotificationPermission, error) {
	return queryNotificationPermission()
}

func (h *nativeHooks) RequestNotificationPermission() (desktop.NotificationPermission, error) {
	return requestNotificationPermission()
}

func (h *nativeHooks) FocusWindow() {
	h.shell.openWindow("")
}

func (h *nativeHooks) SetDirty(dirty bool) {
	h.shell.reaper.SetDirty(dirty)
}

func (h *nativeHooks) SetWindowButtonsTheme(theme string) {
	var src mygo.ThemeSource
	switch theme {
	case "dark":
		src = mygo.ThemeDark
	case "light":
		src = mygo.ThemeLight
	default:
		src = mygo.ThemeSystem
	}
	h.shell.mu.Lock()
	h.shell.windowTheme = src
	h.shell.windowThemeSet = true
	h.shell.mu.Unlock()
	if win := h.shell.win.Load(); win != nil {
		win.SetWindowButtonsTheme(src)
	}
}

func (h *nativeHooks) SyncTrayWebURL(webURL string) {
	h.shell.setTrayWebURL(webURL)
}

type notifySink struct {
	shell *shell
}

var _ notify.Sink = (*notifySink)(nil)

func (s *notifySink) WindowFocused() bool {
	win := s.shell.win.Load()
	return win != nil && win.IsVisible() && win.IsFocused()
}

func (s *notifySink) NotifyMode() store.NotifyMode {
	return s.shell.hubs.NotifyMode()
}

func (s *notifySink) Notify(n notify.Notification) {
	if err := (&nativeHooks{shell: s.shell}).Notify(n.Title, n.Body, n.Tag, n.Silent); err != nil {
		log.Printf("desktop notification failed: %v", err)
	}
}

func (s *notifySink) Dismiss(tag string) {
	(&nativeHooks{shell: s.shell}).DismissNotification(tag)
}

func (s *notifySink) UpdateStatus(waiting, running uint32, items []notify.WaitingItem) {
	mygo.App.SetBadgeCount(int(waiting))
	s.shell.updateTrayState(waiting, running, items)
}
