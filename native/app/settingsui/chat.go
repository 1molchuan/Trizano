package settingsui

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// savedTime is how long the toast of saved instructions shows, the web's
// 2000 ms.
const savedTime = 2 * time.Second

var (
	// Under a node's row: mt-2.5 gap-2; the instructions' label gap-1.5,
	// its words text-xs muted; the buttons at the end, gap-2.
	instructions = s.Of(s.Margin(10, 0, 0, 0), s.Gap(8))
	fieldLabel   = s.Of(s.Gap(6))
	fieldWords   = s.Of(theme.TextXS, muted)
	// The field: min-h-17.5 (min-h-20.5 under sm), px-[11px] py-[5px], its
	// text-xs giving way to the textarea's own sm:text-sm.
	area       = s.Of(theme.Field, s.Height(s.Auto), s.Padding(5, 11))
	areaWide   = s.Of(s.MinHeight(70), theme.TextSM)
	areaNarrow = s.Of(s.MinHeight(82), theme.TextXS)
	buttons    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8))
)

func chat(p *page) {
	set := p.set
	p.section("", "聊天", nil, func() {
		selectRow(p, "send-shortcut", "发送方式", "所有输入框都照它。习惯用 Enter 换行（手机、中文输入法）时选后一种。", set.SendShortcut,
			"Enter 发送（Shift+Enter 换行）", keys.Label("mod+enter")+" 发送（Enter 换行）")
		p.switchRow("show-reasoning", "显示思考过程", "关掉后时间线里不显示智能体的思考条目。", set.ShowReasoning)
		p.switchRow("expand-work-groups", "工作过程默认展开", "时间线里已结束的工作过程（工具调用、思考）一开始就展开。", set.ExpandWorkGroups)
	})
	p.autoTitle()
}

// titleEditor is what the controls of the naming edit: the machines'
// unified values, or one machine's own.
type titleEditor struct {
	// name is what the toasts and the controls' names call the machine, ""
	// for the unified values.
	name            string
	enabled         func() bool
	instructions    func() string
	setEnabled      func(v bool, done func(error))
	setInstructions func(text string, done func(error))
}

// autoTitle is how the machines name new sessions (NodeAutoTitleSettings):
// on or off, and what their titles are made with. They are unified, shown
// once for all the machines online; 个性化 lists the machines, each with its
// own. A machine shows once its settings are loaded.
func (p *page) autoTitle() {
	on := fleetSetting[bool]{p, "无法保存标题设置",
		func(ns *nodev1.NodeSettings) bool { return !ns.GetDisableAutoTitle() },
		func(ns *nodev1.NodeSettings, v bool) { ns.DisableAutoTitle = !v }, nil}
	text := fleetSetting[string]{p, "无法保存标题设置",
		func(ns *nodev1.NodeSettings) string { return ns.GetTitleInstructions() },
		func(ns *nodev1.NodeSettings, v string) { ns.TitleInstructions = v }, nil}
	both := fleet{on, text}
	open := ui.NewSignal(false)
	count := func() int { return both.personal(p) }
	p.section("auto-title", "会话自动命名", func() { p.personalize("会话自动命名", open, count) }, func() {
		ui.Show(func() bool { return len(p.online()) == 0 }, func() { empty("没有在线的机器") }, func() {
			ui.Show(func() bool { return len(p.settled()) > 0 }, func() {
				p.titleRow("auto-title-instructions", "新会话自动重命名",
					"仿照 T3code：新建会话发首条消息后在后台自动提炼简洁标题；若首句较模糊，首轮完成后还会自动二次精炼，且绝不覆盖手动重命名。",
					titleEditor{
						name: "", enabled: on.common, instructions: text.common, setEnabled: on.setAll, setInstructions: text.setAll,
					}, nil)
				ui.Show(open.Get, func() {
					settled := ui.NewMemoFunc(p.settled, slices.Equal)
					ui.For(settled, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
						title := func() string { return n.Info.Get().GetTitle() }
						p.titleRow("auto-title-"+n.ID, title, "", titleEditor{
							name: ui.Untrack(title), enabled: func() bool { return on.of(n) }, instructions: func() string { return text.of(n) },
							setEnabled:      func(v bool, done func(error)) { on.setOne(n, v, done) },
							setInstructions: func(t string, done func(error)) { text.setOne(n, t, done) },
						}, func() {
							p.following(func() bool { return both.differs(n) }, func() { both.follow(p, n, "无法保存标题设置") })
						})
					})
				})
			})
		})
	})
}

// titleRow is the switch of the naming and the instructions under it, of
// the editor's values; before makes what stands before the switch, nil for
// none.
func (p *page) titleRow(id string, title any, desc string, ed titleEditor, before func()) {
	label := func(words string) string {
		if ed.name == "" {
			return words
		}
		return ed.name + " " + words
	}
	where := "所有在线机器"
	if ed.name != "" {
		where = ed.name
	}
	draft := ui.NewSignal(ui.Untrack(ed.instructions))
	ui.Watch(ed.instructions, func(v, _ string) { draft.Set(v) })
	saving := ui.NewSignal(false)
	saveText := func(text string) {
		saving.Set(true)
		ed.setInstructions(strings.TrimSpace(text), func(err error) {
			saving.Set(false)
			if err == nil {
				toast.Show(p.c, toast.Toast{Title: "自动命名指令已保存", Description: where, Tone: toast.Success, Duration: savedTime})
			}
		})
	}
	// The switch shows the setting, and goes back to it when saving fails.
	on := controlled(ed.enabled, ed.setEnabled)
	p.row(row{
		id: id, title: title, desc: desc, toggle: true,
		control: func() {
			if before != nil {
				before()
			}
			toggle(p.shell, on, "启用 "+label("新会话自动命名"))
		},
		under: func() {
			ui.Column().Style(instructions).Children(func() {
				ui.Column().Style(fieldLabel).Children(func() {
					ui.Text("标题生成补充指令（可选）").Style(fieldWords)
					ui.TextArea(draft).Placeholder("例如：优先用简洁中文（8-14字），以动词开头，例如「修复登录态过期」").Label(label("标题生成补充指令（可选）")).Style(area, pick(p.sm, areaWide, areaNarrow))
				})
				ui.Row().Style(buttons).Children(func() {
					ui.Show(func() bool { return ed.instructions() != "" }, func() {
						ui.Button("清空").Label(label("清空指令")).Style(theme.Ghost, p.xs()).Disabled(saving.Get).OnClick(func() {
							draft.Set("")
							saveText("")
						})
					})
					ui.Button(func() string {
						if saving.Get() {
							return "保存中…"
						}
						return "保存指令"
					}).Label(label("保存指令")).Style(theme.Outline, p.xs()).Disabled(func() bool {
						return saving.Get() || strings.TrimSpace(draft.Get()) == strings.TrimSpace(ed.instructions())
					}).OnClick(func() { saveText(draft.Peek()) })
				})
			})
		},
	})
}
