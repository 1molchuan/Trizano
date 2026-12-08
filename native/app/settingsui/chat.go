package settingsui

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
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
	p.section("auto-title", "会话自动命名", nil, func() { p.online(p.autoTitle) })
}

// online makes a row for each machine online, in the sidebar's order, anew
// as they come and go, and says so while none is (useOnlineNodes).
func (p *page) online(row func(n *state.Node, first bool)) {
	ui.DynamicOn(func() string {
		var ids []string
		for _, n := range p.m.Nodes.Get() {
			if n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				ids = append(ids, n.ID)
			}
		}
		return strings.Join(ids, "\n")
	}, func(ids string) {
		if ids == "" {
			empty("没有在线的机器")
			return
		}
		first := true
		for _, n := range p.m.Nodes.Peek() {
			if n.Info.Peek().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				row(n, first)
				first = false
			}
		}
	})
}

// autoTitle is a machine's naming of new sessions (NodeAutoTitleSettings):
// on or off, and what its titles are made with; the first machine's row is
// the one the index names. It shows once the machine's settings are loaded.
func (p *page) autoTitle(n *state.Node, first bool) {
	id := "auto-title-" + n.ID
	if first {
		id = "auto-title-instructions"
	}
	ui.Show(func() bool { return n.Settings.Get() != nil }, func() {
		title := func() string { return n.Info.Get().GetTitle() }
		saved := func() string { return n.Settings.Get().GetTitleInstructions() }
		draft := ui.NewSignal(ui.Untrack(saved))
		ui.Watch(saved, func(v, _ string) { draft.Set(v) })
		saving := ui.NewSignal(false)
		// save puts the machine's settings with patch applied, as the web's
		// patchNodeSettings keeps the rest; done gets the outcome.
		save := func(patch func(*nodev1.NodeSettings), done func(error)) {
			next := proto.CloneOf(n.Settings.Peek())
			patch(next)
			var got *nodev1.NodeSettings
			p.scope.Do(func(ctx context.Context) error {
				res, err := p.act.Node(n.ID).System.UpdateSettings(ctx, &nodev1.UpdateSettingsRequest{Settings: next})
				got = res.GetSettings()
				return err
			}, func(err error) {
				if err != nil {
					toast.Show(p.c, toast.Toast{Title: "无法保存标题设置", Description: toast.Message(err), Tone: toast.Error})
				} else {
					n.Settings.Set(got)
				}
				done(err)
			})
		}
		saveText := func(text string) {
			saving.Set(true)
			save(func(ns *nodev1.NodeSettings) { ns.TitleInstructions = strings.TrimSpace(text) }, func(err error) {
				saving.Set(false)
				if err == nil {
					toast.Show(p.c, toast.Toast{Title: "自动命名指令已保存", Description: title(), Tone: toast.Success, Duration: savedTime})
				}
			})
		}
		// The switch shows the machine's setting, and goes back to it when
		// saving fails.
		enabled := func() bool { return !n.Settings.Get().GetDisableAutoTitle() }
		on := ui.NewSignal(ui.Untrack(enabled))
		ui.Watch(enabled, func(v, _ bool) { on.Set(v) })
		ui.Watch(on.Get, func(v, _ bool) {
			if v != ui.Untrack(enabled) {
				save(func(ns *nodev1.NodeSettings) { ns.DisableAutoTitle = !v }, func(err error) {
					if err != nil {
						on.Set(ui.Untrack(enabled))
					}
				})
			}
		})
		p.row(row{
			id: id, title: func() string { return title() + " · 新会话自动重命名" }, toggle: true,
			desc:    "仿照 T3code：新建会话发首条消息后在后台自动提炼简洁标题；若首句较模糊，首轮完成后还会自动二次精炼，且绝不覆盖手动重命名。",
			control: func() { toggle(p.shell, on, "启用 "+ui.Untrack(title)+" 新会话自动命名") },
			under: func() {
				ui.Column().Style(instructions).Children(func() {
					ui.Column().Style(fieldLabel).Children(func() {
						ui.Text("标题生成补充指令（可选）").Style(fieldWords)
						ui.TextArea(draft).Placeholder("例如：优先用简洁中文（8-14字），以动词开头，例如「修复登录态过期」").Label("标题生成补充指令（可选）").Style(area, pick(p.sm, areaWide, areaNarrow))
					})
					ui.Row().Style(buttons).Children(func() {
						ui.Show(func() bool { return saved() != "" }, func() {
							ui.Button("清空").Style(theme.Ghost, p.xs()).Disabled(saving.Get).OnClick(func() {
								draft.Set("")
								saveText("")
							})
						})
						ui.Button(func() string {
							if saving.Get() {
								return "保存中…"
							}
							return "保存指令"
						}).Style(theme.Outline, p.xs()).Disabled(func() bool {
							return saving.Get() || strings.TrimSpace(draft.Get()) == strings.TrimSpace(saved())
						}).OnClick(func() { saveText(draft.Peek()) })
					})
				})
			},
		})
	})
}
