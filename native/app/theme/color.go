package theme

import s "github.com/egoist/mygo/style"

// pair is a color of index.css, light and dark.
func pair(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }

// The tokens of index.css that the window theme's palette has no place for.
// They follow the palette in use (preset and custom colors), as pairs written
// by apply, whose first values are the codex palette's.
var (
	Subtle                = prop("--text-secondary")
	Placeholder           = prop("--placeholder")
	Sidebar               = prop("--sidebar")
	SidebarSelected       = prop("--sidebar-selected")
	SidebarBorder         = prop("--sidebar-border")
	SidebarForeground     = prop("--sidebar-foreground")
	SidebarAccent         = prop("--sidebar-accent")
	Card                  = prop("--card")
	Popover               = prop("--popover")
	Muted                 = prop("--muted")
	CardFill              = prop("--card-fill")
	Message               = prop("--message-surface")
	MessageForeground     = prop("--message-foreground")
	Divider               = prop("--border-line")
	Input                 = prop("--input")
	Code                  = prop("--code-background")
	InlineCode            = prop("--inline-code")
	ClayEmphasized        = prop("--clay-emphasized")
	Clay                  = prop("--clay")
	ClayForeground        = prop("--clay-foreground")
	MessageAction         = prop("--message-action")
	MessageActionText     = prop("--message-action-foreground")
	Info                  = prop("--info")
	InfoForeground        = prop("--info-foreground")
	InfoSurface           = prop("--info-surface")
	DestructiveForeground = prop("--destructive-foreground")
	WarningForeground     = prop("--warning-foreground")
	SuccessForeground     = prop("--success-foreground")
	ErrorSurface          = prop("--error-surface")
	WarningSurface        = prop("--warning-surface")
	DiffAdd               = prop("--diff-addition-foreground")
	DiffDel               = prop("--diff-deletion-foreground")
	// codeFg is --code-foreground.
	codeFg = prop("--code-foreground")
	// ShadowXS is Tailwind's shadow-xs; ShadowColor is --shadow-color, the
	// shadows below a raised surface.
	ShadowXS    = s.RGBA(0, 0, 0, 0.05)
	ShadowColor = prop("--shadow-color")
	// ShadowLG is shadow-lg/5, below popovers, toasts and dialogs.
	ShadowLG = s.Shadow(s.BoxShadow{Y: 10, Blur: 15, Spread: -3, Color: s.RGBA(0, 0, 0, 0.05)}, s.BoxShadow{Y: 4, Blur: 6, Spread: -4, Color: s.RGBA(0, 0, 0, 0.05)})
	// ShadowSM is shadow-sm/5, below a switch's knob; Shadow2XL is
	// shadow-2xl/40, below the settings' dialog.
	ShadowSM  = s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.05)}, s.BoxShadow{Y: 1, Blur: 2, Spread: -1, Color: s.RGBA(0, 0, 0, 0.05)})
	Shadow2XL = s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.4)})
	// Scrim is bg-black/32, under the settings' dialog and a sheet; DialogScrim
	// is a dialog's, bg-white/48 (bg-black/28 in the dark); CommandScrim the
	// command palette's and file picker's, bg-black/16 (bg-black/32 in the dark).
	Scrim        = s.RGBA(0, 0, 0, 0.32)
	DialogScrim  = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	CommandScrim = s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.32))
	// ShadowCard is the faint shadow of a card (.surface-card).
	ShadowCard = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.04)})
)

// tw is a color of Tailwind v4's palette, which it gives in oklch: l in
// percent.
func tw(l, c, h float32) s.Color { return s.Oklch(l/100, c, h) }

// StatusColors are the colors of a state of a session, as STATUS in
// web/src/components/SessionBits.tsx has them: its words, and its dot.
type StatusColors struct{ Text, Dot s.Color }

// The states' colors: amber, indigo, violet, sky, red and emerald, 600 and
// 500 in light, 300 faded a little in dark.
var (
	amber   = StatusColors{s.LightDark(tw(66.6, 0.179, 58.318), tw(87.9, 0.169, 91.605).Alpha(0.9)), s.LightDark(tw(76.9, 0.188, 70.08), tw(87.9, 0.169, 91.605).Alpha(0.9))}
	indigo  = StatusColors{s.LightDark(tw(51.1, 0.262, 276.966), tw(78.5, 0.115, 274.713).Alpha(0.9)), s.LightDark(tw(58.5, 0.233, 277.117), tw(78.5, 0.115, 274.713).Alpha(0.9))}
	violet  = StatusColors{s.LightDark(tw(54.1, 0.281, 293.009), tw(81.1, 0.111, 293.571).Alpha(0.9)), s.LightDark(tw(60.6, 0.25, 292.717), tw(81.1, 0.111, 293.571).Alpha(0.9))}
	sky     = StatusColors{s.LightDark(tw(58.8, 0.158, 241.966), tw(82.8, 0.111, 230.318).Alpha(0.8)), s.LightDark(tw(68.5, 0.169, 237.323), tw(82.8, 0.111, 230.318).Alpha(0.8))}
	red     = StatusColors{s.LightDark(tw(57.7, 0.245, 27.325), tw(80.8, 0.114, 19.571).Alpha(0.9)), s.LightDark(tw(63.7, 0.237, 25.331), tw(80.8, 0.114, 19.571).Alpha(0.9))}
	emerald = StatusColors{s.LightDark(tw(59.6, 0.145, 163.225), tw(84.5, 0.143, 164.978).Alpha(0.9)), s.LightDark(tw(69.6, 0.17, 162.48), tw(84.5, 0.143, 164.978).Alpha(0.9))}
)

// The colors of the links in a message, written or shown
// (DelegationBadge): a delegation's violet-700 and violet-400, a session's
// emerald-700 and emerald-400.
var (
	Delegation  = s.LightDark(tw(49.1, 0.27, 292.581), tw(70.2, 0.183, 293.541))
	SessionLink = s.LightDark(tw(50.8, 0.118, 165.612), tw(76.5, 0.177, 163.223))
)

// Status is a state of a session that the sidebar and the header show.
type Status uint8

const (
	Waiting Status = iota + 1
	Approval
	Question
	Plan
	Working
	Failed
	Completed
	// ParentHandling is a session waiting on a running parent that answers
	// for it.
	ParentHandling
)

// Statuses are the states' words and colors.
var Statuses = map[Status]struct {
	Label string
	StatusColors
	// Pulse is whether its dot fades in and out, as of work going on.
	Pulse bool
}{
	Waiting:   {"待处理", amber, false},
	Approval:  {"待批准", amber, false},
	Question:  {"待回答", indigo, false},
	Plan:      {"计划待确认", violet, false},
	Working:   {"工作中", sky, true},
	Failed:    {"失败", red, false},
	Completed: {"已完成", emerald, false},
	// text-muted-foreground and a dot of it at 70%.
	ParentHandling: {"主代理审批中", StatusColors{s.Palette.TextMuted, s.Palette.TextMuted.Alpha(0.7)}, true},
}

// Tailwind's colors the timeline names: a discussion's done marks
// (emerald-500) and stalled ones (amber-500), and the words of its levels
// (emerald-700 and amber-700, 300 in dark).
var (
	Emerald     = tw(69.6, 0.17, 162.48)
	Amber       = tw(76.9, 0.188, 70.08)
	EmeraldText = s.LightDark(tw(50.8, 0.118, 165.612), tw(84.5, 0.143, 164.978))
	AmberText   = s.LightDark(tw(55.5, 0.163, 48.998), tw(87.9, 0.169, 91.605))
	// PanelSM is --shadow-panel-sm, below the timeline's floating pill.
	PanelSM = s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Border}, s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(11, 11, 11, 0.06)}, s.BoxShadow{Y: 2, Blur: 8, Color: ShadowColor})
)

// More tokens of the sidebar's: --info-surface; the undo bar's face,
// --sidebar-foreground at 7% over --sidebar; the "待更新" badge's,
// --warning at 8% (16% dark); and the count of a parent's children waiting,
// amber-500 at 18% (amber-300 dark).
var (
	SidebarUndo  = dyn(func(v Vars, _ bool) s.Color { return v.Color("--foreground").Alpha(0.07).Over(v.Color("--sidebar")) })
	WarningBadge = tint("--warning")
	WaitingBadge = s.LightDark(tw(76.9, 0.188, 70.08).Alpha(0.18), tw(87.9, 0.169, 91.605).Alpha(0.18))
)
