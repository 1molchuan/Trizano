package theme

import s "github.com/egoist/mygo/style"

// The session page's colors.
var (
	// The context window's categories (--ctx-*), as the popover over the
	// composer colors its bar and legend; CtxTrack is the bar's free space.
	CtxMessages = prop("--ctx-messages")
	CtxMCP      = prop("--ctx-mcp")
	CtxTools    = prop("--ctx-tools")
	CtxSystem   = prop("--ctx-system")
	CtxOther    = prop("--ctx-other")
	CtxBuffer   = prop("--ctx-buffer")
	CtxTrack    = prop("--ctx-track")
	// DelegateText and SessionLinkText are the delegation badges' words:
	// text-violet-700 dark:text-violet-400, and emerald's.
	DelegateText    = s.LightDark(tw(49.1, 0.27, 292.581), tw(70.2, 0.183, 293.541))
	SessionLinkText = s.LightDark(tw(50.8, 0.118, 165.612), tw(76.5, 0.177, 163.223))
)
