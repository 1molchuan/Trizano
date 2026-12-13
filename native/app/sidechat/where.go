package sidechat

import (
	"cmp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// The directory is a muted line over the input, text-2xs, the path mono.
	place     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.Margin(0, 0, 6, 0), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	placeText = s.Of(s.SingleLine(true), s.MinWidth(0), theme.Mono)
)

// dir is the directory the side agent runs in: the side session's own, or,
// before there is one, the session's, which a new side chat and a fork
// both take.
func (k *chat) dir() string {
	info := k.p.Session.Info.Get()
	if se := k.side.Get(); se != nil {
		info = se.Info.Get()
	}
	return cmp.Or(info.GetWorktreePath(), k.p.Workspace.Get().GetPath())
}

// where says the directory the side agent runs in, which the user sees
// before a side chat is made as after.
func (k *chat) where() {
	ui.Row().Style(place).Label(func() string { return "执行目录 " + k.dir() }).Tooltip(k.dir).Children(func() {
		icon.Of(icon.Folder, 12).Style(s.NoShrink(true))
		ui.Text(k.dir).Style(placeText)
	})
}
