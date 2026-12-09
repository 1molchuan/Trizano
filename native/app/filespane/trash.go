package filespane

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The trash of a workspace as a dialog: what was deleted from it, to restore
// or to empty for good ("回收区…").

var (
	// An entry: gap-2.5 rounded-lg px-2.5 py-1.5, bg-accent hovered, ringed when chosen.
	trashRow    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	trashChosen = s.Of(s.Background(s.Palette.Text.Alpha(0.1)), s.Hover(s.Background(s.Palette.Text.Alpha(0.1))))
	trashName   = s.Of(theme.TextSM, s.SingleLine(true), s.MinWidth(0))
	trashNote   = s.Of(theme.TextXS, s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
	trashNone   = s.Of(s.Padding(24, 0), s.TextAlign(s.Center), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	trashMark   = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(s.Palette.Accent))
)

// OpenTrash shows the trash of a workspace.
func (f *Files) OpenTrash(node, wsKey, workspace string) {
	f.trashing.Set(&target{node, wsKey, workspace})
}

// hostTrash shows the window's trash dialog while it is asked for. It is
// made by Host, in the window's view.
func (f *Files) hostTrash() {
	f.trashing = ui.NewSignalFunc[*target](nil, nil)
	ui.DynamicOn(f.trashing.Get, func(t *target) {
		if t != nil {
			f.trashDialog(*t, func() { f.trashing.Set(nil) })
		}
	})
}

func (f *Files) trashDialog(t target, close func()) {
	entries := ui.NewSignalFunc[[]*nodev1.TrashEntry](nil, nil)
	total, days := ui.NewSignal(int64(0)), ui.NewSignal(int32(0))
	loaded := ui.NewSignal(false)
	chosen := ui.NewSignalFunc[[]string](nil, slices.Equal)
	list := func() {
		var res *nodev1.ListTrashResponse
		f.scope.Do(func(ctx context.Context) (err error) {
			res, err = f.act.Node(t.node).Files.ListTrash(ctx, &nodev1.ListTrashRequest{Workspace: t.workspace})
			return err
		}, func(err error) {
			if err != nil {
				f.failed("无法列出回收区", err)
				close()
				return
			}
			entries.Set(res.GetEntries())
			total.Set(res.GetTotalSize())
			days.Set(res.GetRetentionDays())
			loaded.Set(true)
			ids := slices.DeleteFunc(slices.Clone(chosen.Peek()), func(id string) bool {
				return !slices.ContainsFunc(res.GetEntries(), func(e *nodev1.TrashEntry) bool { return e.GetId() == id })
			})
			chosen.Set(ids)
		})
	}
	list()
	restore := func() {
		var res *nodev1.RestoreFilesResponse
		f.scope.Do(func(ctx context.Context) (err error) {
			res, err = f.act.Node(t.node).Files.RestoreFiles(ctx, &nodev1.RestoreFilesRequest{Ids: chosen.Peek()})
			return err
		}, func(err error) {
			if err != nil {
				f.failed("无法恢复", err)
				return
			}
			f.restored(t, res)
			list()
		})
	}
	empty := func() {
		toast.Confirm(f.c, toast.Request{Title: "清空回收区？", Description: fmt.Sprintf("其中 %d 项将被永久删除，无法恢复。", len(entries.Peek())), Action: "清空", Destructive: true}, func(yes bool) {
			if !yes {
				return
			}
			f.scope.Do(func(ctx context.Context) error {
				_, err := f.act.Node(t.node).Files.EmptyTrash(ctx, &nodev1.EmptyTrashRequest{Workspace: t.workspace})
				return err
			}, func(err error) {
				if err != nil {
					f.failed("无法清空回收区", err)
					return
				}
				list()
			})
		})
	}
	dialog.Frame(f.c, dialog.Options{Label: "回收区", MaxWidth: 560, Close: close}, func(wide func() bool) {
		dialog.Header(wide, nil, "回收区", func() string {
			if !loaded.Get() {
				return ""
			}
			return fmt.Sprintf("删除的文件在这里保留 %d 天，之后自动清理。", days.Get())
		})
		dialog.Panel(s.Gap(2), func() {
			ui.Show(func() bool { return loaded.Get() && len(entries.Get()) == 0 }, func() { ui.Text("回收区是空的").Style(trashNone) })
			ui.For(entries, func(e *nodev1.TrashEntry) string { return e.GetId() }, func(e *nodev1.TrashEntry) {
				on := func() bool { return slices.Contains(chosen.Get(), e.GetId()) }
				ui.Row().Style(trashRow, s.When(on, trashChosen)).Label(e.GetPath()).OnClick(func() {
					if slices.Contains(chosen.Peek(), e.GetId()) {
						chosen.Set(slices.DeleteFunc(slices.Clone(chosen.Peek()), func(id string) bool { return id == e.GetId() }))
					} else {
						chosen.Set(append(slices.Clone(chosen.Peek()), e.GetId()))
					}
				}).Children(func() {
					ui.Box().Style(rowIcon).Children(func() {
						if e.GetDirectory() {
							icon.Of(icon.Folder, 16)
						} else {
							icon.Seti(e.GetPath(), 16, 14)
						}
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(e.GetPath()).Style(trashName).Tooltip(e.GetPath())
						ui.Text(trashNoteOf(e)).Style(trashNote)
					})
					ui.Box().Style(trashMark).Children(func() { ui.Show(on, func() { icon.Of(icon.Check, 16) }) })
				})
			})
		})
		dialog.Footer(wide, func() {
			ui.Text(func() string { return "占用 " + format.Bytes(total.Get()) }).Style(trashNote)
		}, func(tall s.Attr) {
			ui.Button("清空回收区").Style(theme.Outline, tall).Hidden(func() bool { return len(entries.Get()) == 0 }).OnClick(empty)
			ui.Button("恢复所选").Style(theme.Primary, tall).Disabled(func() bool { return len(chosen.Get()) == 0 }).OnClick(restore)
		})
	})
}

// trashNoteOf is the line under an entry: how long ago, what size, and what
// device deleted it.
func trashNoteOf(e *nodev1.TrashEntry) string {
	parts := []string{format.RelativeTime(e.GetDeleteTime().AsTime(), time.Now())}
	if e.GetDirectory() {
		parts = append(parts, fmt.Sprintf("%d 项", e.GetItems()))
	}
	parts = append(parts, format.Bytes(e.GetSize()))
	if d := e.GetDevice(); d != "" {
		parts = append(parts, d)
	}
	return strings.Join(parts, " · ")
}
