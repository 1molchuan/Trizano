package settingsui

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// defaultBackupDays is what turning the backup on keeps for, as the node's
// own default.
const defaultBackupDays = 7

// backupDays are the days the select offers, a day to three months.
var backupDays = []int{1, 3, 7, 14, 30, 90}

// hasDiscardBackup says whether the settings of a node tell how long it
// keeps discarded files: an older node leaves that unset.
func hasDiscardBackup(ns *nodev1.NodeSettings) bool { return ns.DiscardBackupDays != nil }

// discardBackup is the backup of the files a discard throws away
// (DiscardBackup): on or off, and for how many days. It is unified, shown
// once for the machines online that know it; 个性化 lists the machines, each
// with its own. 0 days is off.
func (p *page) discardBackup() {
	days := fleetSetting[int]{p, "无法保存丢弃备份设置",
		func(ns *nodev1.NodeSettings) int { return int(ns.GetDiscardBackupDays()) },
		func(ns *nodev1.NodeSettings, v int) { d := int32(v); ns.DiscardBackupDays = &d },
		hasDiscardBackup}
	open := ui.NewSignal(false)
	count := func() int {
		n := 0
		for _, node := range days.nodes() {
			if days.differs(node) {
				n++
			}
		}
		return n
	}
	p.foldSection(foldSection{id: "ide-scm", title: "源代码管理", desc: "丢弃改动前的备份",
		rows: []string{"ide-discard-backup"}, action: func() { p.personalizeAmong("源代码管理", days.nodes, open, count) }, body: func() {
			ui.Show(func() bool { return len(days.nodes()) == 0 }, func() { empty("没有在线的、支持这项的机器") }, func() {
				p.backupRow("ide-discard-backup", "丢弃改动前备份", "放弃改动或删除未跟踪文件前，先把它们备份在这台机器上，保留期内可在“恢复已丢弃的文件”里找回。",
					"", days.common, days.setAll, nil)
				ui.Show(open.Get, func() {
					nodes := ui.NewMemoFunc(days.nodes, slices.Equal)
					ui.For(nodes, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
						title := func() string { return n.Info.Get().GetTitle() }
						p.backupRow("ide-discard-backup-"+n.ID, title, "", ui.Untrack(title),
							func() int { return days.of(n) }, func(v int, done func(error)) { days.setOne(n, v, done) },
							func() {
								p.following(func() bool { return days.differs(n) }, func() { fleet{days}.follow(p, n, "无法保存丢弃备份设置") })
							})
					})
				})
			})
		}})
}

// backupRow is the switch of the backup and, while it is on, how many days it
// keeps; name is the machine's, "" for the unified row; before makes what
// stands before the controls, nil for none.
func (p *page) backupRow(id string, title any, desc, name string, days func() int, set func(v int, done func(error)), before func()) {
	label := func(words string) string {
		if name == "" {
			return words
		}
		return name + " " + words
	}
	// The switch shows the setting, and goes back to it when saving fails.
	on := controlled(func() bool { return days() > 0 }, func(v bool, done func(error)) {
		if v {
			set(defaultBackupDays, done)
		} else {
			set(0, done)
		}
	})
	kept := controlled(days, set)
	options := choices(backupDays, func() []string {
		out := make([]string, len(backupDays))
		for i, d := range backupDays {
			out[i] = strconv.Itoa(d) + " 天"
		}
		return out
	}()...)
	p.row(row{
		id: id, title: title, desc: desc, toggle: true,
		control: func() {
			if before != nil {
				before()
			}
			ui.Show(on.Get, func() { selectOf(p.shell, kept, options, label("丢弃备份保留天数")) })
			toggle(p.shell, on, "启用 "+label("丢弃改动前备份"))
		},
	})
}
