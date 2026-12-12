package sidebar

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

type cleanupRequest struct {
	node string
	ws   *nodev1.Workspace
}

func (sb *side) cleanupDialog(req *cleanupRequest) {
	closeDialog := func() { sb.cleanup.Set(nil) }
	now := sb.c.Now()
	candidates := func(nodes []model.NodeData) []model.Placed {
		return model.InactiveRoots(nodes, req.node, req.ws.GetName(), now)
	}
	rows := candidates(ui.Untrack(func() []model.NodeData { return model.Snapshot(sb.m.Nodes.Peek()) }))
	checked := map[state.SessionKey]*ui.Signal[bool]{}
	for _, p := range rows {
		checked[p.S.Key] = ui.NewSignal(true)
	}
	count := ui.NewMemo(func() int {
		n := 0
		for _, v := range checked {
			if v.Get() {
				n++
			}
		}
		return n
	})
	confirm := func() {
		nodes := model.Snapshot(sb.m.Nodes.Peek())
		var selected []model.Placed
		for _, p := range candidates(nodes) {
			if box, wasShown := checked[p.S.Key]; wasShown && box.Peek() {
				selected = append(selected, p)
			}
		}
		closeDialog()
		session.Archive(sb.c, model.PlanArchive(nodes, selected, model.ArchiveCleanup))
	}
	title := "归档 7 天没动静的会话"
	dialog.Frame(sb.c, dialog.Options{Label: title, MaxWidth: 512, Close: closeDialog}, func(wide func() bool) {
		dialog.Header(wide, nil, title, "「"+req.ws.GetTitle()+"」中勾选的会话会连同子会话一起归档。正在运行或待处理的子会话会保留。")
		dialog.Panel(s.Gap(4), func() {
			if len(rows) == 0 {
				ui.Text("没有符合条件的会话").Style(dialog.Note())
			}
			for _, p := range rows {
				info := p.Info
				label := info.GetTitle()
				if label == "" {
					label = "（未命名）"
				}
				box := checked[p.S.Key]
				ui.Row().Style(s.Gap(8), s.MinHeight(32), theme.TextSM).Children(func() {
					ui.Checkbox(box, "").Label(label)
					ui.Text(label).Style(grow, s.Cursor(s.CursorPointer)).OnClick(func() { box.Set(!box.Peek()) })
					ui.Text(format.RelativeTime(info.GetUpdateTime().AsTime(), now)).Style(theme.TextXS, toneMuted)
				})
			}
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Outline, tall).OnClick(closeDialog)
			ui.Button(func() string { return fmt.Sprintf("归档 %d 个会话", count.Get()) }).Style(theme.Primary, tall).Disabled(func() bool { return count.Get() == 0 }).OnClick(confirm)
		})
	})
}
