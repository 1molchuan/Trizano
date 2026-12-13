package settingsui

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// IDE → 语言服务: whether this device asks the machines' language servers
// at all, and, of the machines' own settings, how many servers run at once
// and how much memory one may hold, unified with 个性化 for the machines that
// differ. The table of servers stays in the machines' settings files.

const (
	// defaultServers and defaultMemory are what a machine takes for 0, as
	// the node's NodeSettings say.
	defaultServers = 4
	defaultMemory  = 4 << 30
)

var (
	// serverCounts and memoryLimits are the choices of the two, the
	// default among them.
	serverCounts = []int32{1, 2, 4, 6, 8}
	memoryLimits = []int64{512 << 20, 1 << 30, 2 << 30, 4 << 30, 8 << 30}
)

func (p *page) languageServices() {
	count := fleetSetting[int32]{p, "无法保存语言服务设置",
		func(ns *nodev1.NodeSettings) int32 {
			if n := ns.GetMaxLanguageServers(); n != 0 {
				return n
			}
			return defaultServers
		},
		func(ns *nodev1.NodeSettings, v int32) { ns.MaxLanguageServers = v }, nil}
	memory := fleetSetting[int64]{p, "无法保存语言服务设置",
		func(ns *nodev1.NodeSettings) int64 {
			if n := ns.GetLanguageServerMemoryLimit(); n != 0 {
				return n
			}
			return defaultMemory
		},
		func(ns *nodev1.NodeSettings, v int64) { ns.LanguageServerMemoryLimit = v }, nil}
	both := fleet{count, memory}
	open := ui.NewSignal(false)
	counts := make([]string, len(serverCounts))
	for i, n := range serverCounts {
		counts[i] = strconv.Itoa(int(n)) + " 个"
	}
	sizes := make([]string, len(memoryLimits))
	for i, n := range memoryLimits {
		sizes[i] = format.Bytes(n)
	}
	controls := func(name string, getCount func() int32, setCount func(int32, func(error)), getMemory func() int64, setMemory func(int64, func(error))) (func(), func()) {
		return func() {
				selectOf(p.shell, controlled(getCount, setCount), choices(serverCounts, counts...), name+"同时运行的语言服务器数")
			}, func() {
				selectOf(p.shell, controlled(getMemory, setMemory), choices(memoryLimits, sizes...), name+"单个语言服务器的内存上限")
			}
	}
	p.foldSection(foldSection{id: "ide-language", title: "语言服务", desc: "诊断、补全和跳转定义，以及语言服务器的数量和内存",
		rows:   []string{"editor-language-services", "editor-parameter-hints", "editor-inlay-hints", "language-server-count", "language-server-memory", "language-services"},
		action: func() { p.personalize("语言服务", open, func() int { return both.personal(p) }) }, body: func() {
			p.switchRow("editor-language-services", "启用语言服务", "IDE 打开工作区时，请机器上的语言服务器检查问题、显示悬停说明、跳到定义和补全代码。关掉后这台设备不再请求，机器上也不会为它启动语言服务器。",
				p.set.EditorLanguageServices)
			p.switchRow("editor-parameter-hints", "输入时显示参数提示", "输入左括号或逗号时，在当前行上方显示函数的参数和说明。",
				p.set.EditorParameterHints)
			p.switchRow("editor-inlay-hints", "显示内联提示", "在代码里用淡色小字标出没写出来的参数名和推断出的类型，只是显示，不写进文件。", p.set.EditorInlayHints)
			ui.Show(func() bool { return len(p.settled()) > 0 }, func() {
				countRow, memoryRow := controls("", count.common, count.setAll, memory.common, memory.setAll)
				p.row(row{id: "language-server-count", title: "同时运行的语言服务器数", desc: "每台机器上同时运行的语言服务器最多几个；满了先停掉最久没用的。", control: countRow})
				p.row(row{id: "language-server-memory", title: "单个语言服务器的内存上限", desc: "占用超过上限的语言服务器会被停掉，可在 IDE 状态栏里重启。", control: memoryRow})
				ui.Show(open.Get, func() {
					settled := ui.NewMemoFunc(p.settled, slices.Equal)
					ui.For(settled, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
						title := func() string { return n.Info.Get().GetTitle() }
						name := ui.Untrack(title) + " "
						countRow, memoryRow := controls(name, func() int32 { return count.of(n) }, func(v int32, done func(error)) { count.setOne(n, v, done) },
							func() int64 { return memory.of(n) }, func(v int64, done func(error)) { memory.setOne(n, v, done) })
						p.row(row{id: "language-services-" + n.ID, title: title, control: func() {
							p.following(func() bool { return both.differs(n) }, func() { both.follow(p, n, "无法保存语言服务设置") })
							countRow()
							memoryRow()
						}})
					})
				})
			})
		}})
}
