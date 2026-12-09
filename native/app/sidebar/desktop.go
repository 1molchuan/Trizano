//go:build !js

package sidebar

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The desktop app's mode, over the foot's rows: rounded-lg border
	// border-sidebar-border/70 bg-card/50 px-2 py-1, gap-1, text-[11px].
	modeBox = s.Of(s.Gap(4), s.Padding(4, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.SidebarBorder.Alpha(0.7)), s.Background(theme.Card.Alpha(0.5)), s.FontSize(11), s.FixedLineHeight(16))
	// Where it leads: gap-1.5, at 85% until hovered, its words cut.
	modeLink = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6), s.TextColor(s.Palette.Text.Alpha(0.85)), s.Cursor(s.CursorPointer), s.Hover(toneText))
	// The button of the local web client: size-5 rounded, muted.
	modeWeb = s.Of(theme.Ghost, s.Padding(0), s.BorderWidth(0), s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), toneMuted, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
)

// desktopInfo is the desktop app's release and how it reaches its hub.
func desktopInfo() (string, hubupdate.Mode) {
	if shell.Current == nil {
		return "", hubupdate.Browser
	}
	st := shell.Current.State()
	return st.Version, hubupdate.Mode(st.Mode)
}

// modeBar is how the desktop app reaches its hub (the desktop mode of
// SidebarFooter): its endpoint and port, or the hub it syncs with and, while
// the hub has several entries, the one in use; it leads to the settings'
// devices page, and to the local web client.
func (sb *side) modeBar() {
	if shell.Current == nil {
		return
	}
	st := shell.Follow()
	multi := func() bool {
		cur := st.Get()
		_, ok := cur.ActiveHub()
		return cur.Mode == shell.Remote && ok && len(sb.m.Entries.Get()) > 1
	}
	active := func() shell.Hub { h, _ := st.Get().ActiveHub(); return h }
	ui.Row().Style(modeBox).Label("桌面模式").Children(func() {
		hint(ui.Row().Style(modeLink).OnClick(func() { sb.openSettings("devices") }).Children(func() {
			ui.Show(func() bool { return st.Get().Mode == shell.Standalone }, func() {
				icon.Of(icon.Laptop, 12).Style(s.NoShrink(true), s.TextColor(s.Palette.Accent))
				ui.Text(func() string { return "本机端点 :" + strconv.Itoa(int(st.Get().Endpoint.Port)) }).Style(theme.Mono, one)
			}, func() {
				icon.Of(icon.Link2, 12).Style(s.NoShrink(true), s.TextColor(s.Palette.Accent))
				ui.Text(func() string {
					if multi() {
						return "同步 · " + active().OriginTitle
					}
					if h := active(); h.Title != "" {
						return "同步 · " + h.Title
					}
					return "同步 · 远端 Hub"
				}).Style(one)
			})
		}), func() string {
			if multi() {
				return active().Title + " · " + active().Origin
			}
			return "切换桌面模式或管理 Hub 连接"
		})
		ui.Show(func() bool { return st.Get().Mode == shell.Standalone && st.Get().Endpoint.Running }, func() {
			hint(ui.Button("").Label("打开本地 Web 端").Style(modeWeb).OnClick(func() { sb.c.OpenURL(st.Peek().Endpoint.WebURL) }).Children(func() {
				icon.Of(icon.ExternalLink, 12)
			}), func() string { return "在浏览器打开本地 Web 端 (" + st.Get().Endpoint.WebURL + ")" })
		})
	})
}

// streamHint is the connection's words, with the entry in use while the
// hub has several.
func (sb *side) streamHint(label string) string {
	if shell.Current == nil || sb.m.Stream.Get() != state.Live {
		return label
	}
	cur := shell.Current.State()
	h, ok := cur.ActiveHub()
	if cur.Mode == shell.Remote && ok && len(sb.m.Entries.Get()) > 1 {
		return "已连接 · 经 " + h.OriginTitle
	}
	return label
}
