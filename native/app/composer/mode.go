package composer

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// modeWords and planWords are the footer's widths below which the mode
	// and plan chips keep their icons alone (@max-[32rem], @max-[36rem]).
	modeWords, planWords = 512, 576
	// modeWidth is the mode popover's w-72.
	modeWidth = 288
)

// levelIcons are the modes' icons by level, from most careful to least.
var levelIcons = map[nodev1.ModeLevel]*ui.SVG{
	nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED:  icon.Shield,
	nodev1.ModeLevel_MODE_LEVEL_READ_ONLY:    icon.Lock,
	nodev1.ModeLevel_MODE_LEVEL_ASK:          icon.Hand,
	nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS: icon.PenLine,
	nodev1.ModeLevel_MODE_LEVEL_AUTO:         icon.ShieldCheck,
	nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS:  icon.ShieldOff,
}

var (
	modePanel = s.Of(theme.PanelBox, s.Width(modeWidth), s.Radius(theme.RadiusMenu), s.Padding(16), s.Gap(8))
	// A mode's segment takes its share of the row; the preview keeps two
	// lines free (min-h-8) so that previewing another does not move the
	// popover.
	modeSegs = s.Of(segGroup, s.Width(s.Fill))
	modeSeg  = s.Of(segItem, s.Grow(1), s.Basis(0))
	modeDesc = s.Of(s.MaxLines(2), s.MinHeight(32), theme.TextXS, s.FixedLineHeight(16), muted)
	// planOn is bg-accent-selected over the chip.
	planOn = s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfacePressed)))
)

// levelColor is a mode chip's color: asking in the warning's, full access
// in the destructive one's.
func levelColor(l nodev1.ModeLevel) s.Color {
	switch l {
	case nodev1.ModeLevel_MODE_LEVEL_ASK:
		return theme.WarningForeground
	case nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS:
		return theme.DestructiveForeground
	}
	return s.Palette.Text.Alpha(0.8)
}

// ModeMenu is the permission mode (ModeMenu.tsx): a chip naming it, which
// opens the modes as icons from most careful to least. An agent with no
// modes shows none.
func ModeMenu(a *nodev1.Agent, value func() string, change func(string), busy func() bool, f Footer) {
	if len(a.GetModes()) == 0 {
		return
	}
	modes := slices.Clone(a.GetModes())
	slices.SortStableFunc(modes, func(x, y *nodev1.AgentMode) int { return cmp.Compare(x.GetLevel(), y.GetLevel()) })
	current := ui.NewMemo(func() *nodev1.AgentMode {
		if i := slices.IndexFunc(modes, func(m *nodev1.AgentMode) bool { return m.GetId() == value() }); i >= 0 {
			return modes[i]
		}
		return modes[0]
	})
	// byKeys says the keyboard opened it, which rings the mode it focuses:
	// MyGo rings whatever its code focuses, where a browser rings it only
	// after the keyboard was used.
	open, byKeys := ui.NewSignal(false), false
	toggle := func() {
		byKeys = false
		open.Set(!open.Peek())
	}
	// Through the shortcut table: one menu answers it.
	ui.Show(func() bool { return f.Focused == nil || f.Focused() }, func() {
		keys.Handle(keys.ComposerMode, func() {
			toggle()
			byKeys = true
		})
	})
	words := func() string { return "权限：" + current.Get().GetTitle() }
	anchor := ui.Button("").Label(words).Tooltip(words).OnClick(toggle).
		Style(chipButton, s.When(open.Get, chipOpen), s.TextColor(func() s.Color { return levelColor(current.Get().GetLevel()) }))
	anchor.Children(func() {
		ui.DynamicOn(current.Get, func(m *nodev1.AgentMode) { icon.Of(levelIcons[m.GetLevel()], 16) })
		ui.Text(func() string { return current.Get().GetTitle() }).Style(oneLine).Hidden(func() bool { return f.Width() < modeWords })
		ui.Show(busy, func() { icon.Spinner(12, "加载中") })
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Style(modePanel)
		preview := ui.NewSignal("")
		shown := func() *nodev1.AgentMode {
			if i := slices.IndexFunc(modes, func(m *nodev1.AgentMode) bool { return m.GetId() == preview.Get() }); i >= 0 {
				return modes[i]
			}
			return current.Get()
		}
		ui.Text("权限").Style(theme.TextXS, s.FontWeight(s.Medium), muted)
		// The arrows move among the modes, which their focus previews, as
		// a toggle group's do; a click or Enter chooses one.
		ui.Row().Style(modeSegs).Role(ui.RoleRadioGroup).Label("权限").FocusGroup(ui.Horizontal).Children(func() {
			for _, m := range modes {
				el := ui.ButtonBase().Role(ui.RoleRadio).Label(m.GetTitle()).Checked(m == current.Peek()).Style(modeSeg).FocusRing(byKeys).
					OnHover(func(in bool) { previewIf(preview, m.GetId(), in) }).
					OnFocus(func(in bool) { previewIf(preview, m.GetId(), in) }).
					OnClick(func() {
						change(m.GetId())
						open.Set(false)
					}).
					Children(func() { icon.Of(levelIcons[m.GetLevel()], 14) })
				// It opens on the current mode, so focusing it describes the
				// mode in use.
				if m == current.Peek() {
					el.AutoFocus()
				}
			}
		})
		ui.Column().Style(s.Gap(2)).PassThrough(true).Children(func() {
			ui.Text(func() string { return shown().GetTitle() }).Style(theme.TextSM, s.TextColor(func() s.Color {
				if shown() == current.Get() {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			}))
			ui.Text(func() string { return shown().GetDescription() }).Style(modeDesc)
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
}

func previewIf(preview *ui.Signal[string], id string, in bool) {
	if in {
		preview.Set(id)
	} else if preview.Peek() == id {
		preview.Set("")
	}
}

// PlanToggle is plan first or act (PlanToggle.tsx), a second axis beside
// the permission mode, for agents that plan.
func PlanToggle(a *nodev1.Agent, value func() bool, change func(bool), busy func() bool, f Footer) {
	if !a.GetSupportsPlan() {
		return
	}
	ui.Button("").Label("计划模式").Checked(value).
		Tooltip(func() string {
			if value() {
				return "计划模式：先出计划，确认后才改动"
			}
			return "执行模式：直接动手，点击进入计划模式"
		}).
		Style(chipButton, s.Dynamic(func() s.Attr {
			if value() {
				return planOn
			}
			return muted
		})).
		OnClick(func() { change(!value()) }).
		Children(func() {
			ui.DynamicOn(value, func(on bool) {
				if on {
					icon.Of(icon.PencilRuler, 16)
				} else {
					icon.Of(icon.Bot, 16)
				}
			})
			// The first label a narrow footer gives up; the tooltip still
			// says which.
			ui.Text(func() string {
				if value() {
					return "计划"
				}
				return "执行"
			}).Hidden(func() bool { return f.Width() < planWords })
			ui.Show(busy, func() { icon.Spinner(12, "加载中") })
		})
}
