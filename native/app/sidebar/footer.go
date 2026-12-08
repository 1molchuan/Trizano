package sidebar

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// sm is Tailwind's sm, from which the connection says its state in words.
const sm = 640

var (
	// The foot: border-t border-sidebar-border/80, px-2 py-1.5, gap-1.
	foot = s.Of(s.NoShrink(true), s.Gap(4), s.Padding(6, 8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.SidebarBorder.Alpha(0.8)))
	// 设置: h-8 gap-2 rounded-lg px-2.5 text-[13px], at 85% until hovered.
	settingsRow = s.Of(s.Height(32), s.Grow(1), s.Gap(8), s.Radius(theme.RadiusLG), s.Padding(0, inset), s.FontSize(13), s.TextColor(s.Palette.Text.Alpha(0.85)),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
	streamBox = s.Of(s.Height(32), s.NoShrink(true), s.Gap(6), s.Padding(0, 8), s.FontSize(11), toneMuted)
	// The undo bar over the settings row: rounded-lg, opaque, ps-2.5 pe-1,
	// text-[13px].
	undoBar = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Radius(theme.RadiusLG), s.Background(theme.SidebarUndo), s.Padding(0, 4, 0, inset), s.FontSize(13), toneText)
	undoButton = s.Of(s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.NoShrink(true), s.FontWeight(s.Medium), theme.TextXS,
		s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Sidebar)))
	// The hub's update: rounded-lg border px-2.5 py-1.5 text-xs.
	pillBase = s.Of(s.Gap(6), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.Padding(6, 10), theme.TextXS, toneText, s.Cursor(s.CursorPointer))
	pillWarn = s.Of(pillBase, s.BorderColor(theme.WarningForeground.Alpha(0.35)), s.Background(theme.WarningSurface), s.Hover(s.Background(s.Palette.Warning.Alpha(0.16))))
	pillInfo = s.Of(pillBase, s.BorderColor(theme.Info.Alpha(0.35)), s.Background(theme.InfoSurface), s.Hover(s.Background(theme.Info.Alpha(0.16))))
)

// streams are the connection's words and dot.
var streams = map[state.StreamState]struct {
	label string
	dot   s.Color
}{
	state.Live:         {"已连接", s.Palette.Success},
	state.Connecting:   {"连接中…", s.Palette.TextMuted},
	state.Reconnecting: {"重连中…", s.Palette.Warning},
}

// footer is the hub's update, the settings, the connection, and the undo of
// the archive made last over them.
func (sb *side) footer() {
	stream := func() state.StreamState { return sb.m.Stream.Get() }
	ui.Column().Style(foot).Children(func() {
		sb.hubPill()
		ui.Row().Style(s.Gap(4)).Children(func() {
			hint(ui.Row().Style(settingsRow).Label("设置").OnClick(func() { sb.openSettings("general") }).Children(func() {
				icon.Of(icon.Settings2, 16).Style(toneMuted)
				ui.Text("设置")
			}), "打开设置 "+keys.Label("mod+,"))
			hint(ui.Row().Style(streamBox).Label(func() string { return streams[stream()].label }).Children(func() {
				ui.Box().Style(theme.Dot, s.Background(func() s.Color { return streams[stream()].dot }))
				ui.Text(func() string { return streams[stream()].label }).Hidden(func() bool {
					return stream() == state.Live || sb.c.Size().Get().Width < sm
				})
			}), func() string { return streams[stream()].label })
			ui.Show(func() bool { return sb.undo.Pending.Get() != nil }, func() {
				ui.Row().Style(undoBar).Children(func() {
					icon.Of(icon.Archive, 14).Style(toneMuted)
					ui.Text(func() string { return "已归档“" + sb.undo.Pending.Get().Session.GetTitle() + "”" }).Style(grow)
					hint(ui.Button("撤销").Style(undoButton).OnClick(func() { session.UndoArchive(sb.c) }), "撤销归档 "+keys.Label("mod+z"))
				})
			})
		})
	})
	// It counts as on screen for the undo while the sidebar shows.
	ui.Show(sb.hooks.Shown, func() { ui.OnCleanup(sb.undo.Show()) })
}

// hubPill is the hub's upgrade, while it can be had, runs or is needed,
// opening the settings' about; as the web's deriveHubUpdate, for a hub this
// client does not run itself.
func (sb *side) hubPill() {
	notice := func() (warn bool, label string) {
		u, to := sb.m.HubUpdate.Get(), sb.m.UpgradingTo.Get()
		switch {
		case sb.m.Stream.Get() != state.Live && (u.GetUpgrading() || to != ""):
			return false, "Hub 正在重启…"
		case u.GetUpgrading() && u.GetTotalBytes() > 0:
			return false, fmt.Sprintf("Hub 升级中 %d%%", int(min(100, math.Round(float64(u.GetDownloadedBytes())/float64(u.GetTotalBytes())*100))))
		case u.GetUpgrading():
			return false, "Hub 升级中…"
		case sb.m.HubTooOld.Get():
			return true, "Hub 版本过旧，需要升级"
		case u.GetAvailableVersion() != "":
			return false, "Hub 可升级到 " + u.GetAvailableVersion()
		}
		return false, ""
	}
	warn := func() bool { w, _ := notice(); return w }
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if warn() {
			return pillWarn
		}
		return pillInfo
	})).Hidden(func() bool { _, l := notice(); return l == "" }).OnClick(func() { sb.openSettings("about") }).Children(func() {
		ui.Show(warn, func() {
			icon.Of(icon.CircleAlert, 14).Style(s.TextColor(theme.WarningForeground))
		}, func() {
			icon.Of(icon.ArrowUp, 14).Style(s.TextColor(theme.InfoForeground))
		})
		ui.Text(func() string { _, l := notice(); return l }).Style(grow)
		icon.Of(icon.ChevronRight, 14).Style(toneMuted)
	})
}
