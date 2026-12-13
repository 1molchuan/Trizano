package settingsui

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// defaultTrashDays is what the node keeps deleted files for when its settings
// say nothing.
const defaultTrashDays = 7

// trashDays are the days the select offers, a day to three months.
var trashDays = []int{1, 3, 7, 14, 30, 90}

// fileOps is the settings of deleting files in the explorer: whether it asks
// first (this device's), and how many days the trash keeps what was deleted
// (the machines'). The days are unified, shown once for the machines online;
// 个性化 lists the machines, each with its own.
func (p *page) fileOps() {
	days := fleetSetting[int]{p: p, failure: "无法保存回收区设置",
		get: func(ns *nodev1.NodeSettings) int {
			if ns.TrashRetentionDays == nil {
				return defaultTrashDays
			}
			return int(*ns.TrashRetentionDays)
		},
		put: func(ns *nodev1.NodeSettings, v int) { d := int32(v); ns.TrashRetentionDays = &d }}
	open := ui.NewSignal(false)
	count := func() int { return fleet{days}.personal(p) }
	p.foldSection(foldSection{id: "ide-files", title: "文件", desc: "删除文件前的确认和回收区保留天数",
		rows: []string{"ide-confirm-file-delete", "ide-trash-days"}, action: func() { p.personalize("文件", open, count) }, body: func() {
			p.switchRow("ide-confirm-file-delete", "删除前确认", "在文件树里删除文件或文件夹前先问一下。删除的内容进回收区，保留期内可以恢复。", p.set.IDEConfirmFileDelete)
			ui.Show(func() bool { return len(p.settled()) > 0 }, func() {
				p.trashDaysRow("ide-trash-days", "回收区保留天数", "删除的文件在机器上的回收区保留多久，之后自动清理。", "", days.common, days.setAll, nil)
				ui.Show(open.Get, func() {
					settled := ui.NewMemoFunc(p.settled, slices.Equal)
					ui.For(settled, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
						title := func() string { return n.Info.Get().GetTitle() }
						p.trashDaysRow("ide-trash-days-"+n.ID, title, "", ui.Untrack(title),
							func() int { return days.of(n) }, func(v int, done func(error)) { days.setOne(n, v, done) },
							func() {
								p.following(func() bool { return days.differs(n) }, func() { fleet{days}.follow(p, n, "无法保存回收区设置") })
							})
					})
				})
			})
		}})
}

// trashDaysRow is the select of how many days the trash keeps; name is the
// machine's, "" for the unified row; before makes what stands before the
// select, nil for none.
func (p *page) trashDaysRow(id string, title any, desc, name string, days func() int, set func(v int, done func(error)), before func()) {
	label := "回收区保留期"
	if name != "" {
		label = name + " " + label
	}
	kept := controlled(days, set)
	labels := make([]string, len(trashDays))
	for i, d := range trashDays {
		labels[i] = strconv.Itoa(d) + " 天"
	}
	p.row(row{id: id, title: title, desc: desc, control: func() {
		if before != nil {
			before()
		}
		selectOf(p.shell, kept, choices(trashDays, labels...), label)
	}})
}
