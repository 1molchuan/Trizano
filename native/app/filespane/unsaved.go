package filespane

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
)

// Closing tabs that hold unsaved edits: one question for all of them, which
// saves them, drops them or leaves the tabs open, unless the setting
// IDECloseUnsaved has answered it.

type closeChoice uint8

const (
	closeCancel closeChoice = iota
	closeDiscard
	closeSave
)

// closeAsk is the question shown: the files with unsaved edits, by path.
type closeAsk struct {
	files  []string
	choose func(closeChoice)
}

// closeHost is a window's question and the setting that may answer it.
type closeHost struct {
	set    *settings.Settings
	asking *ui.Signal[*closeAsk]
}

// closeHosts are the windows' questions, by their contexts.
var closeHosts = map[*ui.Context]*closeHost{}

// hostClose shows the window's question while it is asked. It is made by
// Host, in the window's view.
func (f *Files) hostClose() {
	h := &closeHost{set: settings.Use(), asking: ui.NewSignalFunc[*closeAsk](nil, nil)}
	closeHosts[f.c] = h
	keys.Handle(keys.FileSaveAll, func() { SaveAll(f.c, editor.For(f.m)) })
	ui.OnCleanup(func() { delete(closeHosts, f.c) })
	ui.DynamicOn(h.asking.Get, func(q *closeAsk) {
		if q != nil {
			closeDialog(f.c, q, func(ch closeChoice) {
				h.asking.Set(nil)
				q.choose(ch)
			})
		}
	})
}

var (
	// The files of a question of several: a bordered list, scrolling past
	// 224, its paths in mono.
	closeFiles = s.Of(s.Margin(8, 0, 0, 0), s.MaxHeight(224), s.Width(s.Fill), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.35)))
	closeFile  = s.Of(s.Padding(6, 12), theme.TextXS, theme.Mono, s.TextColor(s.Palette.Text), s.SingleLine(true), s.BorderColor(theme.Divider.Alpha(0.6)))
)

// closeDialog asks what to do with the edits of q's files: Enter saves,
// Escape leaves the tabs open. The buttons are in the order of the edit
// dialog's: cancel, the one that loses, the one that keeps.
func closeDialog(c *ui.Context, q *closeAsk, choose func(closeChoice)) {
	one := len(q.files) == 1
	title, drop, keep := "是否保存对「"+baseName(q.files[0])+"」的修改？", "放弃", "保存"
	if !one {
		title, drop, keep = "是否保存 "+itoa(len(q.files))+" 个文件的修改？", "全部放弃", "全部保存"
	}
	dialog.Frame(c, dialog.Options{Label: title, MaxWidth: 512, Close: func() { choose(closeCancel) }, Alert: true}, func(wide func() bool) {
		dialog.AlertHeader(wide, title, func() {
			ui.Text("如果不保存，这些修改将会丢失。").Style(dialog.Note(), dialog.AlertText(wide))
			if !one {
				ui.ScrollView().Style(closeFiles).Children(func() {
					for i, path := range q.files {
						ui.Text(path).Style(closeFile, s.When(i > 0, s.BorderWidth(1, 0, 0, 0))).Tooltip(path)
					}
				})
			}
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Ghost, tall).OnClick(func() { choose(closeCancel) })
			ui.Button(drop).Style(theme.Outline, tall).OnClick(func() { choose(closeDiscard) })
			ui.Button(keep).Style(theme.Primary, tall).AutoFocus().OnClick(func() { choose(closeSave) })
		})
	})
}

// CloseTabs closes the tabs of a workspace's files. Those with unsaved edits
// are asked about once, all together (or not at all, as the setting says): the
// edits are saved, then the tabs close but for those that could not be saved,
// which stay with what went wrong; or they are dropped; or no tab closes.
func CloseTabs(c *ui.Context, ed *editor.Models, ps *layout.Panes, wsKey string, paths []string) {
	unsaved := ed.DirtyPaths(wsKey)
	dirty := slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return IsExternal(path) || !slices.Contains(unsaved, path) })
	closeBut := func(kept []string) {
		for _, path := range paths {
			if slices.Contains(kept, path) {
				continue
			}
			if !IsExternal(path) {
				ed.Close(wsKey, path)
			}
			ps.CloseFile(wsKey, path)
		}
	}
	save := func() {
		ed.SavePaths(wsKey, dirty, func(left []string, err error) {
			closeBut(left)
			if len(left) > 0 {
				ps.SelectFile(wsKey, left[0])
				reportUnsaved(c, left, err)
			}
		})
	}
	if len(dirty) == 0 {
		closeBut(nil)
		return
	}
	h := closeHosts[c]
	switch way := h.set.IDECloseUnsaved.Peek(); {
	case way == settings.CloseDiscard:
		closeBut(nil)
	case way == settings.CloseSave:
		save()
	default:
		h.asking.Set(&closeAsk{dirty, func(ch closeChoice) {
			switch ch {
			case closeDiscard:
				closeBut(nil)
			case closeSave:
				save()
			}
		}})
	}
}

// CloseAllTabs closes every tab of a workspace's files, as CloseTabs does.
func CloseAllTabs(c *ui.Context, ed *editor.Models, ps *layout.Panes, wsKey string) {
	CloseTabs(c, ed, ps, wsKey, slices.Clone(ps.Files(wsKey).Tabs))
}

// SaveAll saves every file with unsaved edits in the window, whatever the
// workspace; the ones that cannot be saved are told of.
func SaveAll(c *ui.Context, ed *editor.Models) {
	ed.SaveAll(func(left []string, err error) {
		if len(left) > 0 {
			reportUnsaved(c, left, err)
		}
	})
}

// reportUnsaved tells that files could not be saved: the error of a write
// that failed, else that the disk's file was changed meanwhile, which the
// editor of the file shows as its conflict.
func reportUnsaved(c *ui.Context, left []string, err error) {
	title, why := "「"+baseName(left[0])+"」未能保存", "磁盘上的文件已被改动，请在编辑器里处理冲突。"
	if len(left) > 1 {
		title = itoa(len(left)) + " 个文件未能保存"
	}
	if err != nil {
		why = toast.Message(err)
	}
	toast.Show(c, toast.Toast{Title: title, Description: why, Tone: toast.Error})
}
