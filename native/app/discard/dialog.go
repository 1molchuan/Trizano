package discard

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The two columns of the dialog: the backups, then the files of the one
	// shown; stacked under sm.
	columns    = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16))
	stacked    = s.Of(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12))
	backupBox  = s.Of(s.Gap(2), s.NoShrink(true))
	backupWide = s.Width(208)
	// A backup: rounded-lg px-3 py-2 text-sm; the one shown bg-accent/10.
	backupRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.Radius(theme.RadiusLG), theme.TextSM, s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	backupOn = s.Of(s.Background(s.Palette.Accent.Alpha(0.1)), s.FontWeight(s.Medium))
	// A file: a check, its path and what it was, py-1.5 text-sm.
	fileBox = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	fileRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 0), theme.TextSM)
	path    = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), theme.Mono, s.FontSize(12))
	kind    = s.Of(s.NoShrink(true), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	muted   = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// Nothing to restore: rounded-xl border bg-muted/35 px-4 py-8, centered.
	emptyBox = s.Of(s.Padding(32, 16), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.35)), s.Align(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// What a restore left alone: rounded-lg border bg-muted/40 p-3.
	leftBox = s.Of(s.Gap(4), s.Padding(12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS)
)

// shownBackup is the backup on show, and which of its files are to be restored.
type shownBackup struct {
	info  *nodev1.DiscardBackupInfo
	picks map[string]*ui.Signal[bool]
}

// when says when a backup was made: the time of day, with the day before
// unless it is today or yesterday.
func when(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	days := func(x time.Time) int {
		y, m, d := x.Date()
		return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
	}
	at := t.Format("15:04")
	switch days(now) - days(t) {
	case 0:
		return "今天 " + at
	case 1:
		return "昨天 " + at
	}
	return fmt.Sprintf("%d月%d日 %s", t.Month(), t.Day(), at)
}

// changeWords is what a discarded file was.
var changeWords = map[nodev1.GitChange]string{
	nodev1.GitChange_GIT_CHANGE_MODIFIED: "修改",
	nodev1.GitChange_GIT_CHANGE_ADDED:    "新增",
	nodev1.GitChange_GIT_CHANGE_DELETED:  "删除",
}

// Dialog lists the backups of the work tree, the newest first, and restores
// the files picked of one: a file changed since it was discarded stays as it
// is, and the dialog says so. A node too old for backups closes it with a
// message.
func Dialog(e Env, close func()) {
	scope := e.Act.Scope()
	backups := ui.NewSignalFunc[[]*nodev1.DiscardBackupInfo](nil, nil)
	loaded := ui.NewSignal(false)
	shown := ui.NewSignalFunc(&shownBackup{}, nil)
	left := ui.NewSignalFunc[[]*nodev1.DiscardFileNote](nil, nil)
	done := ui.NewSignal(-1)
	busy := ui.NewSignal(false)

	show := func(b *nodev1.DiscardBackupInfo) {
		v := &shownBackup{b, map[string]*ui.Signal[bool]{}}
		for _, f := range b.GetFiles() {
			v.picks[f.GetPath()] = ui.NewSignal(true)
		}
		left.Set(nil)
		done.Set(-1)
		shown.Set(v)
	}
	e.G.ListDiscardBackups(scope, e.Key, func(list []*nodev1.DiscardBackupInfo, err error) {
		switch {
		case Unimplemented(err):
			close()
			e.OldNode()
		case err != nil:
			close()
			toast.Show(e.C, toast.Toast{Title: "无法读取丢弃备份", Description: toast.Message(err), Tone: toast.Error})
		default:
			backups.Set(list)
			if len(list) > 0 {
				show(list[0])
			}
			loaded.Set(true)
		}
	})
	chosen := func() []string {
		var out []string
		v := shown.Get()
		for _, f := range v.info.GetFiles() {
			if v.picks[f.GetPath()].Get() {
				out = append(out, f.GetPath())
			}
		}
		return out
	}
	restore := func() {
		paths := ui.Untrack(chosen)
		busy.Set(true)
		e.RestoreQuietly(shown.Peek().info.GetId(), paths, func(r *nodev1.RestoreDiscardBackupResponse, err error) {
			busy.Set(false)
			if err == nil {
				done.Set(len(r.GetRestored()))
				left.Set(r.GetSkipped())
			}
		})
	}

	dialog.Frame(e.C, dialog.Options{Label: "恢复已丢弃的文件", MaxWidth: 704, Close: close}, func(wide func() bool) {
		dialog.Header(wide, func() { icon.Of(icon.Undo2, 16) }, "恢复已丢弃的文件", func() string {
			return fmt.Sprintf("丢弃改动前，节点会先备份，保留 %d 天。丢弃之后又改过的文件不会被覆盖。", Days(e.M, e.Key.Node))
		})
		dialog.Panel(s.Of(), func() {
			ui.Show(func() bool { return !loaded.Get() }, func() {
				ui.Column().Style(s.Height(96), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon.Spinner(16, "加载中") })
			}, func() {
				ui.Show(func() bool { return len(backups.Get()) == 0 }, func() {
					ui.Text("这个工作区没有可恢复的备份。").Style(emptyBox)
				}, func() {
					ui.Box().Style(dialog.Pick(wide, columns, stacked)).Children(func() {
						ui.Column().Style(backupBox, dialog.Pick(wide, backupWide, s.Of())).Children(func() {
							ui.For(backups.Get, func(b *nodev1.DiscardBackupInfo) string { return b.GetId() }, func(b *nodev1.DiscardBackupInfo) {
								ui.ButtonBase().Label(func() string { return when(b.GetCreateTime().AsTime(), time.Now()) }).
									Checked(func() bool { return shown.Get().info == b }).Style(backupRow, s.When(func() bool { return shown.Get().info == b }, backupOn)).
									OnClick(func() { show(b) }).Children(func() {
									ui.Text(func() string {
										return fmt.Sprintf("%s · %d 个文件", when(b.GetCreateTime().AsTime(), time.Now()), len(b.GetFiles()))
									}).Style(s.SingleLine(true))
								})
							})
						})
						ui.Column().Style(fileBox).Children(func() {
							ui.DynamicOn(shown.Get, func(v *shownBackup) {
								for _, f := range v.info.GetFiles() {
									on := v.picks[f.GetPath()]
									ui.Row().Style(fileRow).Children(func() {
										ui.Checkbox(on, "").Label("恢复 " + f.GetPath()).Disabled(busy.Get)
										ui.Text(f.GetPath()).Style(path)
										ui.Text(changeWords[f.GetChange()]).Style(kind)
									})
								}
							})
							ui.Show(func() bool { return done.Get() >= 0 }, func() {
								ui.Column().Style(leftBox, s.Margin(8, 0, 0, 0)).Children(func() {
									ui.Text(func() string { return fmt.Sprintf("已恢复 %d 个文件", done.Get()) }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
									ui.Show(func() bool { return len(left.Get()) > 0 }, func() {
										ui.Text(func() string {
											return fmt.Sprintf("有 %d 个文件没有恢复，它们和丢弃之后不一样了：", len(left.Get()))
										}).Style(muted)
										ui.For(left.Get, func(n *nodev1.DiscardFileNote) string { return n.GetPath() }, func(n *nodev1.DiscardFileNote) {
											ui.Text(n.GetPath()+"："+n.GetReason()).Style(muted, s.BreakAll(true))
										})
									})
								})
							})
						})
					})
				})
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("关闭").Style(theme.Outline, tall).OnClick(close)
			ui.Button("").Label("恢复所选").Style(theme.Primary, tall).Disabled(func() bool { return busy.Get() || len(chosen()) == 0 }).OnClick(restore).Children(func() {
				ui.Show(busy.Get, func() { icon.Spinner(14, "正在恢复") })
				ui.Text("恢复所选")
			})
		})
	})
}
