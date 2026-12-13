package newsession

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/discussion"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The centerpiece: items-center text-center, mb-7 gap-3; mb-5 gap-2 in a
	// split.
	centerBox   = s.Of(s.Align(s.Center), s.Gap(12), s.Margin(0, 0, 28, 0))
	centerSplit = s.Of(s.Gap(8), s.Margin(0, 0, 20, 0))
	// The logo: size-10 rounded-2xl border border-border/80 bg-card
	// shadow-xs, its mark size-6.
	logoBox = s.Of(s.Width(40), s.Height(40), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}), s.Align(s.Center), s.Justify(s.Center))
	// The greeting: font-medium, text-[26px] (text-[30px] leading-tight from
	// sm); text-xl in a split.
	greetingText = s.Of(s.FontSize(26), s.FixedLineHeight(20), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	greetingSM   = s.Of(s.FontSize(30), s.FixedLineHeight(37.5))
	greetingXL   = s.Of(s.FontSize(20), s.FixedLineHeight(28))
	// Keep the controls together, letting long names shrink in narrow panes.
	targetBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(2), s.Padding(3, 6), s.Radius(999), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.75)), s.Background(theme.Card.Alpha(0.7)), theme.TextBase, s.MaxWidth(s.Percent(100)))
	slash   = s.Of(s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.4)))
	chipBox = s.Of(theme.Ghost, s.Height(32), s.Padding(0, 8), s.Gap(6), s.Radius(999), theme.TextBase, s.MinWidth(80),
		s.TextColor(s.Palette.Text.Alpha(0.9)), s.Hover(s.TextColor(s.Palette.Text)))
	chipCompact = s.Of(s.Padding(0, 4), s.Gap(4), theme.TextSM)
	chipName    = s.Of(oneLine, s.MaxWidth(224))
	addBtn      = s.Of(theme.Ghost, s.Width(32), s.Height(32), s.Padding(0), s.NoShrink(true), s.Radius(16), muted, s.Hover(s.TextColor(s.Palette.Text)))
	// The worktree: inline-flex rounded-full border-primary/30
	// bg-primary/8 px-2.5 py-1 text-xs.
	treeBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.3)),
		s.Background(s.Palette.Accent.Alpha(0.08)), theme.TextXS, s.TextColor(s.Palette.Text), s.MaxWidth(s.Percent(100)))
	treePath  = s.Of(oneLine, s.MaxWidth(448), theme.Mono, s.FontSize(11))
	treeClear = s.Of(s.Width(16), s.Height(16), s.Padding(0), s.Radius(8), s.Margin(0, -4, 0, 0), s.NoShrink(true), s.BorderWidth(0), s.Background(s.Transparent), muted,
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// The kind switch: inline-flex rounded-full border-border/80
	// bg-card/70 p-0.5 text-xs, gap-1; each side rounded-full px-3 py-1.
	kindBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(2), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Card.Alpha(0.7)), theme.TextXS)
	kindSide = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 12), s.Radius(999), s.BorderWidth(0), s.Background(s.Transparent), muted, s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Text)))
	kindOn   = s.Of(s.Background(s.Palette.Background), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	kindRoom = s.Of(s.Background(theme.Clay.Alpha(0.15)), s.FontWeight(s.Medium), s.TextColor(theme.Clay), s.Hover(s.TextColor(theme.Clay)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// The keys' line: mt-3 text-center text-[11px] muted/70; a key rounded
	// bg-accent px-1 py-0.5 text-[10px] in mono.
	keysLine = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Margin(12, 0, 0, 0), s.FontSize(11), s.FixedLineHeight(16),
		s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
	keyCap = s.Of(s.Padding(2, 4), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), theme.Mono, s.FontSize(10), s.FixedLineHeight(16))
)

// greeting is the page's welcome by the hour.
func greeting() string {
	switch hour := now().Hour(); {
	case hour < 6:
		return "夜深了，想构建点什么？"
	case hour < 12:
		return "早上好，想构建点什么？"
	case hour < 18:
		return "下午好，想构建点什么？"
	}
	return "晚上好，想构建点什么？"
}

// body is what the page holds under its header, in the chat's lane.
func (p *page) body() {
	scroll := ui.ScrollView().Style(bodyView).DragAxis(s.Vertical)
	size := scroll.Size()
	p.bodyWidth = func() float32 { return size.Get().Width }
	// The lane's room above (before:basis): 38% of the page less 6rem, and
	// at least 2rem; in a split 30% less 5rem, at least 1rem. The percent is
	// of the lane's content box, which its pb-10 takes 40 DIPs from.
	above := func() s.Length {
		room := size.Get().Height - laneBottom
		if p.embedded() {
			return s.Px(max(16, 0.30*room-80))
		}
		return s.Px(max(32, 0.38*room-96))
	}
	scroll.Children(func() {
		ui.Column().Style(laneBox, s.Dynamic(func() s.Attr {
			if p.bodyWidth() >= theme.LaneBreak {
				return s.Padding(0, theme.LaneWide, laneBottom, theme.LaneWide)
			}
			return s.Padding(0, theme.LaneNarrow, laneBottom, theme.LaneNarrow)
		})).Children(func() {
			ui.Box().Style(s.NoShrink(true), s.Height(above))
			ui.Column().Style(content).Children(func() {
				p.centerpiece()
				ui.Show(p.discussion.Get, func() { discussion.Setup(p.room) })
				ui.DynamicOn(p.composerKey, p.composer)
				ui.Show(func() bool { return !p.embedded() }, p.keyHints)
				ui.Show(func() bool { return !p.embedded() && len(p.recents.Get()) > 0 }, p.recent)
			})
		})
	})
}

// composerKey is what a composer is made for: it is made anew with the
// machine and the kind, as the web keys it, and where the workspace appears.
type composerKey struct {
	node       string
	discussion bool
	workspace  bool
}

func (p *page) composerKey() composerKey {
	return composerKey{p.nodeID(), p.discussion.Get(), p.workspace.Get() != nil}
}

// nodeID is the machine shown, "" with none.
func (p *page) nodeID() string {
	if n := p.node.Get(); n != nil {
		return n.ID
	}
	return ""
}

// centerpiece is the greeting over the machine and workspace to work in.
func (p *page) centerpiece() {
	ui.Column().Style(centerBox, s.When(p.embedded, centerSplit)).Children(func() {
		ui.Show(func() bool { return !p.embedded() }, func() {
			ui.Box().Style(logoBox).Children(func() { ui.Image(icon.Logo).Style(s.Width(24), s.Height(24)) })
		})
		ui.Text(greeting()).Style(greetingText, s.Dynamic(func() s.Attr {
			switch {
			case p.embedded():
				return greetingXL
			case p.bodyWidth() >= windowSM:
				return greetingSM
			}
			return s.Of()
		}))
		p.target()
		ui.Show(func() bool { return p.worktree.Get() != "" }, p.treeBadge)
		p.kinds()
	})
}

// option is a choice of a chip: its id and what it says.
type option struct{ id, title string }

// target is the capsule choosing the machine and the workspace, and adding a
// workspace.
func (p *page) target() {
	ui.Row().Style(targetBox).Children(func() {
		p.chip(icon.Server, "选择机器", p.nodeID, func() []option {
			var out []option
			for _, n := range p.online.Get() {
				out = append(out, option{n.ID, n.Info.Get().GetTitle()})
			}
			return out
		}, func(id string) {
			p.nodeChoice.Set(id)
			p.workspaceChoice.Set("")
			p.worktree.Set("")
		})
		ui.Text("/").Style(slash)
		p.chip(icon.Folder, "选择工作区", func() string { return p.workspace.Get().GetName() }, func() []option {
			if p.node.Get() == nil {
				return nil
			}
			var out []option
			for _, w := range p.node.Get().Workspaces.Get() {
				out = append(out, option{w.GetName(), w.GetTitle()})
			}
			return out
		}, func(w string) {
			p.workspaceChoice.Set(w)
			p.worktree.Set("")
		})
		ui.Show(func() bool { return p.node.Get() != nil }, func() {
			ui.Button("").Label("添加工作区").Tooltip("添加新的工作区目录").Style(addBtn).OnClick(func() {
				workspace.Directory(p.c, p.node.Peek().ID, func(w string) {
					p.workspaceChoice.Set(w)
					p.worktree.Set("")
				})
			}).Children(func() { icon.Of(icon.Plus, 16) })
		})
	})
}

// chip is a capsule choosing one of options, naming it, or label while none
// is chosen.
func (p *page) chip(ic *ui.SVG, label string, value func() string, options func() []option, choose func(string)) {
	current := func() string {
		if i := slices.IndexFunc(options(), func(o option) bool { return o.id == value() }); i >= 0 {
			return options()[i].title
		}
		return label
	}
	compact := func() bool { return p.embedded() || p.bodyWidth() < 360 }
	ui.Button("").Label(label).Tooltip(current).Style(chipBox, s.When(compact, chipCompact)).Disabled(func() bool { return len(options()) == 0 }).
		PopoverMenuButton(func(m *ui.Menu) {
			for _, o := range options() {
				m.Item(o.title).Checked(o.id == value()).OnClick(func() { choose(o.id) })
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}}).
		Children(func() {
			icon.Of(ic, 18)
			ui.Text(current).Style(chipName)
			icon.Of(icon.ChevronDown, 14).Style(muted)
		})
}

// treeBadge says the session will be made in a new worktree, which a click on
// its end takes back.
func (p *page) treeBadge() {
	ui.Row().Style(treeBox).Tooltip(p.worktree.Get).Children(func() {
		icon.Of(icon.GitBranch, 14).Style(s.TextColor(s.Palette.Accent))
		ui.Text("将在 Worktree 中新建：").Style(muted, s.NoShrink(true))
		ui.Text(p.worktree.Get).Style(treePath)
		ui.Button("").Label("取消指定 Worktree").Style(treeClear).OnClick(func() { p.worktree.Set("") }).Children(func() { icon.Of(icon.X, 12) })
	})
}

// kinds switches between a single agent and a discussion room.
func (p *page) kinds() {
	side := func(label string, ic *ui.SVG, discussion bool, on s.Attr) {
		ui.Button("").Label(label).Style(kindSide, s.When(func() bool { return p.discussion.Get() == discussion }, on)).
			OnClick(func() { p.discussion.Set(discussion) }).Children(func() {
			icon.Of(ic, 14)
			ui.Text(label)
		})
	}
	ui.Row().Style(kindBox).Children(func() {
		side("单智能体", icon.MessageSquare, false, kindOn)
		side("讨论室", icon.Users, true, kindRoom)
	})
}

// composer is the input of the first message, with the pickers of the agent
// to start with in its footer. Its draft is the web's: the text kept for all
// machines, the attachments for the one they were uploaded to.
func (p *page) composer(k composerKey) {
	node := p.node.Peek()
	scope := "new:" + k.node
	composer.UseDrafts().Link(scope, "new")
	var slots composer.Slots
	if k.discussion {
		slots = composer.Slots{Model: func(*state.Session, composer.Footer) { composer.DiscussionPill(p.room.Summary) }}
	} else if node != nil {
		slots = p.pickers(node, k.workspace)
	}
	composer.StartView(p.m, p.act, &composer.Start{
		Node: k.node, Scope: scope,
		Workspace: func() string { return p.workspace.Get().GetName() },
		Agent: func() string {
			if p.discussion.Get() || p.choice.Get() == nil {
				return ""
			}
			return p.choice.Get().Agent
		},
		Placeholder: p.hint, Disabled: func() bool { return !p.ready.Get() }, Send: p.start,
	}, slots)
}

// hint is what the empty input says: what is missing, or what to write.
func (p *page) hint() string {
	switch {
	case p.node.Get() == nil:
		return "等待机器上线…"
	case len(p.node.Get().Workspaces.Get()) == 0:
		return "先给这台机器添加一个工作区"
	case p.discussion.Get():
		return p.room.Hint()
	case p.agent.Get() == nil:
		return "这台机器上没有可用的智能体"
	}
	return fmt.Sprintf("向 %s 描述你的任务…（# 跨机委派 · @ 文件 · / 命令与 Skill）", p.agent.Get().GetTitle())
}

// pickers are the footer's agent and model, permission and plan, which keep
// what the node's next session starts with.
func (p *page) pickers(node *state.Node, withWorkspace bool) composer.Slots {
	idle := func() bool { return false }
	choose := func(change func(*settings.NewSessionPrefs)) {
		v := *p.choice.Peek()
		change(&v)
		p.set.SetPrefs(node.ID, &v)
	}
	var cli func(*nodev1.Agent)
	if withWorkspace {
		cli = func(a *nodev1.Agent) { p.terminal(a.GetId()) }
	}
	return composer.Slots{
		Model: func(_ *state.Session, f composer.Footer) {
			ui.Show(func() bool { return p.agent.Get() != nil }, func() {
				composer.ModelPicker(p.act, node, func() composer.Choice {
					v := p.choice.Get()
					return composer.Choice{Agent: v.Agent, Model: v.Model, Options: v.Options}
				}, func(next composer.Choice) {
					choose(func(v *settings.NewSessionPrefs) {
						if next.Agent != v.Agent {
							// Another agent starts in its own default mode, not planning.
							a := node.Agents.Peek()[slices.IndexFunc(node.Agents.Peek(), func(a *nodev1.Agent) bool { return a.GetId() == next.Agent })]
							v.Mode, v.Plan = a.GetDefaultMode(), false
						}
						v.Agent, v.Model, v.Options = next.Agent, next.Model, next.Options
					})
				}, composer.PickerOptions{Busy: idle, Footer: f, NativeCLI: cli})
			})
		},
		Mode: func(_ *state.Session, f composer.Footer) {
			ui.DynamicOn(p.agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					composer.ModeMenu(a, func() string { return p.choice.Get().Mode }, func(mode string) {
						choose(func(v *settings.NewSessionPrefs) { v.Mode = mode })
					}, idle, f)
				}
			})
		},
		Plan: func(_ *state.Session, f composer.Footer) {
			ui.DynamicOn(p.agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					composer.PlanToggle(a, func() bool { return p.choice.Get().Plan }, func(plan bool) {
						choose(func(v *settings.NewSessionPrefs) { v.Plan = plan })
					}, idle, f)
				}
			})
		},
	}
}

// keyHint is the line naming the keys the input answers to.
func (p *page) keyHints() {
	ui.Row().Style(keysLine).Children(func() {
		for _, h := range []struct{ key, words string }{{"#", "跨机委派 ·"}, {"@", "文件引用 ·"}, {"/", "命令与 Skill"}} {
			ui.Text(h.key).Style(keyCap)
			ui.Text(h.words)
		}
		palette := func() string { return keys.Label(keys.KeysOf(keys.PaletteToggle)) }
		ui.Show(func() bool { return palette() != "" }, func() {
			ui.Text("·")
			ui.Text(palette).Style(keyCap)
			ui.Text("命令面板")
		})
	})
}
