package discussion

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// windowSM is Tailwind's sm, from which the modes share two columns.
const windowSM = dialog.Sm

var (
	// The setup: mb-3 rounded-card p-3.5, and .surface-card, whose border,
	// face and shadow win over the utilities beside it.
	setupBox = s.Of(s.Margin(0, 0, 12, 0), s.Padding(14), theme.CardBox, theme.ShadowCard, s.MinWidth(0))
	// Its title: a clay tile of size-6, and the words text-sm medium.
	tile = s.Of(s.Width(24), s.Height(24), s.Radius(theme.RadiusLG), s.Background(theme.Clay.Alpha(0.12)), s.TextColor(theme.Clay), s.Align(s.Center), s.Justify(s.Center))
	// A mode: rounded-lg border; the one chosen in the clay, a broken one
	// faded.
	modeBox    = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.MinWidth(0))
	modeIdle   = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.6)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	modeOn     = s.Of(s.BorderColor(theme.Clay.Alpha(0.5)), s.Background(theme.Clay.Alpha(0.1)))
	modeBroken = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Muted.Alpha(0.4)), s.Opacity(0.75))
	modeFace   = s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Align(s.Start), s.Gap(4), s.Padding(8, 10), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(theme.RadiusLG), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Hover(), s.Pressed())
	modeName   = s.Of(theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	// A pill beside the name: rounded-full border px-1.5 py-0.5 text-[10px].
	modePill  = s.Of(s.Padding(2, 6), s.Radius(999), s.BorderWidth(1), s.FontSize(10), s.FixedLineHeight(14))
	pillIdle  = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), muted)
	pillClay  = s.Of(s.BorderColor(theme.Clay.Alpha(0.35)), s.Background(theme.Clay.Alpha(0.1)), s.TextColor(theme.Clay))
	pillWrite = s.Of(s.BorderColor(theme.Amber.Alpha(0.35)), s.Background(theme.Amber.Alpha(0.12)), s.TextColor(theme.AmberText))
	// The ⋯ of a mode: size-6 at top-1.5 end-1.5, faint until the pointer is
	// on the mode.
	modeMore = s.Of(s.Position(s.Absolute), s.Top(6), s.Right(6), s.Width(24), s.Height(24), s.Padding(0), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0), s.Background(s.Transparent), muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)))
	// The tile that makes a mode: rounded-lg, dashed.
	newMode = s.Of(s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Center), s.Gap(4), s.Padding(8, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.Cursor(s.CursorPointer), s.MinWidth(0))
	// A field of the setup: rounded-lg border border-border/80
	// bg-background/70 px-2.5 py-1 text-xs.
	field = s.Of(s.Height(28), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)),
		theme.TextXS, s.TextColor(s.Palette.Text), s.PlaceholderColor(theme.Placeholder), s.Focused(s.BorderColor(theme.Clay.Alpha(0.5))))
	// A participant: rounded-lg border border-border/70 bg-background/60
	// px-2 py-1.5 text-xs, gap-1.5.
	partBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Padding(6, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
		s.Background(s.Palette.Background.Alpha(0.6)), theme.TextXS)
	crown   = s.Of(s.Width(24), s.Height(24), s.Padding(0), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer))
	crownOn = s.Of(s.Background(theme.Clay.Alpha(0.15)), s.TextColor(theme.Clay))
	crownOf = s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted.Alpha(0.45)), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// An agent's option: its title (max-w-14) and its select, in a small
	// frame of their own.
	optionBox   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(2, 6), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Card), theme.TextXS, s.FocusWithin(s.BorderColor(theme.Clay.Alpha(0.5))))
	optionTitle = s.Of(s.SingleLine(true), s.MaxWidth(56), s.FontSize(11), s.FixedLineHeight(16), muted)
	// The switch's row: rounded-lg border border-border/70 bg-background/60
	// px-2.5 py-2.
	checkpoints = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Margin(0, 0, 12, 0), s.Padding(8, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(s.Palette.Background.Alpha(0.6)), s.Cursor(s.CursorPointer))
	addButton = s.Of(theme.Outline, theme.ButtonXS, s.Gap(4), s.BorderColor(theme.Clay.Alpha(0.3)), s.TextColor(theme.Clay), s.Hover(s.Background(theme.Clay.Alpha(0.1))))
)

// Setup draws the setup of a discussion room (DiscussionSetup): the modes,
// the title and rounds, whether the person decides after each round, the
// participants and the flow they make.
func Setup(r *Room) {
	wide := func() bool { return r.c.Size().Get().Width >= windowSM }
	// The workspace's pending review stays loaded, so that a mode made or
	// deleted accepts only the files it touched.
	ui.DynamicOn(func() [2]string { return [2]string{r.nodeID(), r.env.Workspace()} }, func(t [2]string) {
		if t[0] != "" && t[1] != "" {
			r.rv.Watch(t[0], t[1])
		}
	})
	ui.Column().Style(setupBox).Label("讨论室设置").Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 0, 10, 0)).Children(func() {
			ui.Box().Style(tile).Children(func() { icon.Of(icon.Users, 14) })
			ui.Text("多智能体讨论室").Style(theme.TextSM, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
		})
		ui.Show(func() bool { return r.loading.Get() && len(r.modes.Get()) == 0 }, func() {
			ui.Box().Style(s.Padding(12, 0), s.Align(s.Center)).Children(func() {
				ui.Text("正在加载讨论模式…").Style(theme.TextXS, muted)
			})
		}, func() { r.modeGrid(wide) })
		ui.DynamicOn(r.draft.Get, func(d *live) {
			if d != nil {
				r.room(d)
			}
		})
	})
	ui.DynamicOn(r.create.Get, func(req *createRequest) {
		if req != nil {
			r.createDialog(req)
		}
	})
}

// modeGrid lists the modes, with the tile that makes another.
func (r *Room) modeGrid(wide func() bool) {
	ui.Box().Style(s.Margin(0, 0, 12, 0), s.Gap(6), s.Dynamic(func() s.Attr {
		if wide() {
			return s.Columns(s.Repeat(2, s.Fr(1)))
		}
		return s.Columns(s.Repeat(1, s.Fr(1)))
	})).Children(func() {
		ui.For(r.modes.Get, func(m *nodev1.DiscussionModeInfo) *nodev1.DiscussionModeInfo { return m }, r.modeCard)
		r.newModeTile()
	})
}

// modeCard is a mode of the workspace: a button that chooses it, a menu of
// what can be done to it, or why it is broken.
func (r *Room) modeCard(info *nodev1.DiscussionModeInfo) {
	m := info.GetMode()
	broken := info.GetError() != ""
	active := func() bool { return !broken && m != nil && m.GetId() == r.selected.Get().GetId() }
	title := m.GetTitle()
	if title == "" {
		title = m.GetId()
	}
	if title == "" {
		title = info.GetPath()
	}
	if title == "" {
		title = "清单解析失败"
	}
	node, ws := r.target()
	where := node != "" && ws != ""
	ui.Column().Style(modeBox, s.Dynamic(func() s.Attr {
		switch {
		case broken:
			return modeBroken
		case active():
			return modeOn
		}
		return modeIdle
	})).Group().Children(func() {
		face := ui.Button("").Label(title).Style(modeFace, s.When(func() bool { return !broken && where }, s.Padding(8, 32, 8, 10)))
		if broken {
			face.Disabled(true)
		} else {
			face.OnClick(func() { r.Choose(m) })
		}
		face.Children(func() {
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(title).Style(modeName, s.Dynamic(func() s.Attr {
					switch {
					case broken:
						return s.TextColor(s.Palette.TextMuted)
					case active():
						return s.TextColor(theme.Clay)
					}
					return s.Of()
				}))
				custom := info.GetSource() == "workspace" && info.GetOverridesBuiltin()
				ui.Text(SourceLabel(info.GetSource(), info.GetOverridesBuiltin())).Style(modePill, s.When(func() bool { return custom }, pillClay), s.When(func() bool { return !custom }, pillIdle))
				switch {
				case m != nil && Writable(m):
					ui.Text("可写（独立分支）").Style(modePill, pillWrite).Tooltip(WritableHint)
				case m != nil:
					ui.Text("只读").Style(modePill, pillIdle).Tooltip("成员只读，不改动工作区文件")
				}
			})
			switch {
			case broken:
				ui.Row().Style(s.Align(s.Start), s.Gap(4), s.TextColor(s.Palette.Danger)).Children(func() {
					icon.Of(icon.CircleAlert, 12).Style(s.Margin(2, 0, 0, 0))
					ui.Text(info.GetError()).Style(s.FontSize(11), s.FixedLineHeight(16), s.BreakAll(true))
				})
			case m.GetDescription() != "":
				ui.Text(m.GetDescription()).Style(s.FontSize(11), s.FixedLineHeight(16), muted, s.MaxLines(2))
			}
		})
		if broken && info.GetSource() == "workspace" && where {
			ui.Row().Style(s.Padding(0, 10, 8, 10)).Children(func() {
				ui.Button("在 IDE 中修复").Style(theme.Outline, theme.ButtonXS, s.Height(24), s.Padding(0, 8), s.FontSize(11), underSM(), s.BorderColor(s.Palette.Danger.Alpha(0.35)), s.TextColor(s.Palette.Danger),
					s.Hover(s.Background(s.Palette.Danger.Alpha(0.1)))).OnClick(func() { r.repair(info) })
			})
		}
		if !broken && m != nil && where {
			r.modeMenu(info, title, active)
		}
	})
}

// modeMenu is the ⋯ of a mode: what can be done to it by where it comes from.
func (r *Room) modeMenu(info *nodev1.DiscussionModeInfo, title string, active func() bool) {
	m := info.GetMode()
	ui.Button("").Label(title+" 更多操作").Style(modeMore, s.Dynamic(func() s.Attr {
		if active() {
			return s.Opacity(0.9)
		}
		return s.Of(s.Opacity(0.4), s.GroupHover(s.Opacity(1)))
	})).PopoverMenuButton(func(menu *ui.Menu) {
		fresh := func() { r.create.Set(&createRequest{tab: "manual", template: m.GetId()}) }
		switch info.GetSource() {
		case "builtin":
			menu.Item("自定义此模式").OnClick(func() { r.override(m, false) })
			menu.Item("基于此新建模式").OnClick(fresh)
		case "workspace":
			menu.Item("在 IDE 中编辑").OnClick(func() { r.editor(m) })
			menu.Item("基于此新建模式").OnClick(fresh)
			menu.Separator()
			if info.GetOverridesBuiltin() {
				menu.Item("恢复默认").Danger().OnClick(func() { r.restoreDefault(m) })
			} else {
				menu.Item("删除模式").Danger().OnClick(func() { r.deleteCustom(m) })
			}
		case "user":
			menu.Item("复制到当前仓库以编辑").OnClick(func() { r.override(m, true) })
			menu.Separator()
			menu.Item("用户级配置位于工作区外").Disabled(true)
		}
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}, Panel: s.MinWidth(192)}).Children(func() { icon.Of(icon.Ellipsis, 14) })
}

// newModeTile is the dashed tile that makes a mode of the workspace.
func (r *Room) newModeTile() {
	where := func() bool { return r.nodeID() != "" && r.env.Workspace() != "" }
	ui.Button("").Label("新建自定义模式").Style(newMode, s.Dynamic(func() s.Attr {
		if where() {
			return s.Of(s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.4)), s.Hover(s.BorderColor(theme.Clay.Alpha(0.5)), s.Background(theme.Clay.Alpha(0.05))))
		}
		return s.Of(s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Muted.Alpha(0.3)), s.Opacity(0.6), s.Cursor(s.CursorNotAllowed))
	})).Tooltip(func() string {
		if r.env.Workspace() == "" {
			return "请先选择工作区"
		}
		return ""
	}).Disabled(func() bool { return !where() }).OnClick(func() { r.create.Set(&createRequest{tab: "agent"}) }).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text)).Children(func() {
			icon.Of(icon.Plus, 14).Style(s.TextColor(theme.Clay))
			ui.Text("新建自定义模式")
		})
		ui.Text(func() string {
			if r.env.Workspace() != "" {
				return "让智能体编写，或在 IDE 手动创建"
			}
			return "请先选择工作区"
		}).Style(s.FontSize(11), s.FixedLineHeight(16), muted)
	})
}

// room is the room of the mode chosen: its title and rounds, the switch,
// the participants and the flow.
func (r *Room) room(d *live) {
	mode := r.selected
	cap := func() int32 { return max(16, mode.Get().GetDefaults().GetMaxRounds()) }
	ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
		ui.TextInput(r.title).Placeholder("讨论标题（留空按首条议题自动命名）").Label("讨论标题").Style(field, s.Grow(1), s.Basis(0), s.MinWidth(176))
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(0, 10), s.Height(28), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
			s.Background(s.Palette.Background.Alpha(0.7)), theme.TextXS, muted).Children(func() {
			ui.Text("轮次上限")
			// The rounds are typed as a number, 1 to the cap: what is not one is 1.
			text := bridge(func() string { return strconv.Itoa(int(d.maxRounds.Get())) }, func(v string) {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					n = 1
				}
				d.maxRounds.Set(int32(max(1, min(int(cap()), n))))
			})
			ui.TextInput(text).Label("轮次上限数值").Style(s.Width(40), s.Height(24), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.TextAlign(s.Center),
				codeFont, s.TextColor(s.Palette.Text), theme.TextXS)
		})
	})
	ui.Row().Style(checkpoints).Label("每轮结束后由我决定").OnClick(func() { r.setCheckpoints(d, !d.checkpoints.Peek()) }).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Grow(1)).Children(func() {
			ui.Text("每轮结束后由我决定").Style(theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			ui.Text("每轮结束后暂停，可以继续、追问指定成员或直接总结").Style(s.FontSize(11), s.FixedLineHeight(16), muted)
		})
		toggle(bridge(d.checkpoints.Get, func(on bool) { r.setCheckpoints(d, on) }), "每轮结束后由我决定")
	})
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.For(d.parts.Get, func(p *part) *part { return p }, func(p *part) { r.participant(d, p) })
	})
	ui.Show(func() bool { return r.Error() != "" }, func() {
		ui.Text(r.Error).Style(s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.Danger), s.Margin(8, 0, 0, 0))
	})
	ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Margin(10, 0, 0, 0)).Children(func() {
		ui.Text(func() string {
			return "点选皇冠指定主席 · 当前 " + strconv.Itoa(len(d.parts.Get())) + " 位参与者"
		}).Style(s.FontSize(11), s.FixedLineHeight(16), muted)
		ui.Show(func() bool { top := Max(mode.Get()); return top == 0 || len(d.parts.Get()) < top }, func() {
			ui.Button("").Label("添加参与者").Style(addButton, underSM()).Disabled(func() bool { return len(Enabled(r.agents())) == 0 }).OnClick(r.addParticipant).Children(func() {
				icon.Of(icon.Plus, 12)
				ui.Text("添加参与者")
			})
		})
	})
	ui.DynamicOn(r.preview.Get, func(p preview) {
		Card{Graph: p.graph, Error: p.err, Loading: p.loading, Title: "流程预览", Note: "示意，实际以讨论为准", Button: "查看流程图",
			Open:  func(g *nodev1.DiscussionGraph) { OpenGraph(r.c, g, Target{Title: "流程预览（示意）"}) },
			Style: s.Of(s.Margin(12, 0, 0, 0), s.Background(s.Palette.Background.Alpha(0.6)))}.Show()
	})
}

// setCheckpoints turns on that the person decides after each round: every
// round may then be taken, so the rounds go to the most; off, to the mode's.
func (r *Room) setCheckpoints(d *live, on bool) {
	d.checkpoints.Set(on)
	if on {
		d.maxRounds.Set(max(16, r.selected.Peek().GetDefaults().GetMaxRounds()))
	} else {
		d.maxRounds.Set(r.selected.Peek().GetDefaults().GetMaxRounds())
	}
}

// participant is a participant's row: the crown that makes the chair, the
// agent, model and options it runs with, its role and name.
func (r *Room) participant(d *live, p *part) {
	n := func() int { return indexOf(d.parts.Get(), p) + 1 }
	label := func(what string) func() string {
		return func() string { return "参与者 " + strconv.Itoa(n()) + " " + what }
	}
	chair := func() bool { return d.chair.Get() == p.id }
	ui.Row().Style(partBox).Children(func() {
		ui.Button("").Label(func() string {
			if chair() {
				return "当前主席（负责总结）"
			}
			return "设为主席"
		}).Style(crown, s.Dynamic(func() s.Attr {
			if chair() {
				return crownOn
			}
			return crownOf
		})).OnClick(func() { d.chair.Set(p.id) }).Children(func() { icon.Of(icon.Crown, 14) })
		ui.Box().Children(func() {
			ui.DynamicOn(p.agent.Get, func(id string) { icon.Agent(id, 16) })
		})
		agentChoice := bridge(p.agent.Get, func(id string) { r.setAgent(p, id) })
		ui.DynamicOn(func() string { return agentKey(Enabled(r.agents())) }, func(string) {
			var opts []option
			for _, a := range Enabled(ui.Untrack(r.agents)) {
				opts = append(opts, option{a.GetId(), a.GetTitle()})
			}
			pick(agentChoice, opts, label("智能体"))
		})
		ui.DynamicOn(func() *nodev1.Agent { return agentOf(Enabled(r.agents()), p.agent.Get()) }, func(a *nodev1.Agent) {
			modelChoice := bridge(p.model.Get, func(v string) { r.setModel(p, v) })
			opts := []option{{"", "默认模型"}}
			for _, m := range a.GetModels() {
				opts = append(opts, option{m.GetId(), m.GetTitle()})
				if m.GetTitle() == "" {
					opts[len(opts)-1].label = m.GetId()
				}
			}
			pick(modelChoice, opts, label("模型"), s.MaxWidth(160))
			if a == nil {
				return
			}
			ui.DynamicOn(func() string { return r.modelOf(p) }, func(model string) {
				for _, o := range agentoptions.OptionsOf(a, model) {
					r.optionPick(p, a, o, label)
				}
			})
		})
		roleChoice := bridge(p.role.Get, p.role.Set)
		ui.DynamicOn(r.selected.Get, func(mode *nodev1.DiscussionMode) {
			var roles []option
			for _, role := range mode.GetRoles() {
				l := role.GetLabel()
				if l == "" {
					l = role.GetId()
				}
				if role.GetCanEdit() {
					l += "（可写）"
				}
				roles = append(roles, option{role.GetId(), l})
			}
			pick(roleChoice, roles, label("角色"))
		})
		ui.TextInput(p.name).Placeholder("显示名（用于 @）").Label(label("名称")).Style(field, s.Height(26), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderColor(s.Palette.Border.Alpha(0.7)),
			s.Background(theme.Card), s.Grow(1), s.Basis(0), s.MinWidth(96))
		ui.Show(func() bool { return len(d.parts.Get()) > Min(r.selected.Get()) }, func() {
			ui.Button("").Label("移除参与者").Style(theme.Ghost, theme.ButtonIconXS, s.NoShrink(true), muted, s.Hover(s.TextColor(s.Palette.Danger))).OnClick(func() { r.removeParticipant(p) }).
				Children(func() { icon.Of(icon.Trash2, 14) })
		})
	})
}

// optionPick is a select of an agent's option for a participant: its
// default as the participant's settings delegate it, or on, off or a choice.
func (r *Room) optionPick(p *part, a *nodev1.Agent, o *nodev1.AgentOption, label func(string) func() string) {
	title := o.GetTitle()
	if title == "" {
		title = o.GetId()
	}
	value := bridge(func() string { return p.options.Get()[o.GetId()] }, func(v string) { r.setOption(p, o.GetId(), v) })
	ui.Row().Style(optionBox).Tooltip(title).Children(func() {
		ui.Text(title).Style(optionTitle)
		ui.DynamicOn(func() string {
			return agentoptions.ValueTitle(o, OptionDefault(o, r.settingsOf(a.GetId()).GetDelegationOptions()))
		}, func(def string) {
			opts := []option{{"", "默认（" + def + "）"}}
			if agentoptions.IsBoolean(o) {
				opts = append(opts, option{"true", "开"}, option{"false", "关"})
			}
			for _, c := range o.GetChoices() {
				l := c.GetTitle()
				if l == "" {
					l = c.GetId()
				}
				opts = append(opts, option{c.GetId(), l})
			}
			pick(value, opts, label(title), bareSelect, s.MaxWidth(96))
		})
	})
}

// agentKey is what changes as the agents a participant may have do.
func agentKey(agents []*nodev1.Agent) string {
	var b strings.Builder
	for _, a := range agents {
		b.WriteString(a.GetId() + "\x00" + a.GetTitle() + "\x00")
	}
	return b.String()
}

func indexOf(ps []*part, p *part) int {
	for i, o := range ps {
		if o == p {
			return i
		}
	}
	return -1
}
