package ide

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	muted   = s.TextColor(s.Palette.TextMuted)
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))
	grow    = s.Of(s.Grow(1), s.MinWidth(0))
	row     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
	// bare is a button without the look of one: its own text color and no
	// box.
	bare = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.Cursor(s.CursorPointer))
	// hoverable is the accent a pointer or the keyboard brings under an
	// entry (hover:bg-accent focus-visible:bg-accent).
	hoverable = s.Hover(s.Background(s.Palette.SurfaceHover))
	// lit is a control that is on or open (aria-pressed, data-popup-open).
	lit = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	// A small icon button of the bars: rounded-md, muted, the accent and the
	// text color hovered.
	barButton = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Radius(theme.RadiusMD), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	size24    = s.Of(s.Width(24), s.Height(24))
	// A view's title row: h-9 ps-4 pe-2, its name in small capitals.
	viewHead  = s.Of(row, s.Height(36), s.NoShrink(true), s.Gap(2), s.Padding(0, 8, 0, 16))
	viewTitle = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Medium), s.FontSize(11), s.FixedLineHeight(16), muted)
	// A view's icon button: size-[22px] rounded.
	viewBtn = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Width(22), s.Height(22), s.Radius(theme.RadiusSM), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// iconButton is a bar's icon button of a size, named label, which its tooltip
// shows. Style it further as it needs.
func iconButton(ic *ui.SVG, label string, box, glyph float32) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(barButton, s.Width(box), s.Height(box)).Children(func() { icon.Of(ic, glyph) })
}

// viewHeader is a view's title row, its actions at the end.
func viewHeader(title string, actions func()) {
	ui.Row().Style(viewHead).Children(func() {
		ui.Text(title).Style(viewTitle)
		if actions != nil {
			actions()
		}
	})
}

// viewButton is a 22 DIP icon button of a view's title row.
func viewButton(ic *ui.SVG, label string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(viewBtn).OnClick(onClick).Children(func() { icon.Of(ic, 16) })
}

// notice is a view's line of muted text, px-4 text-xs.
func notice(text string) {
	ui.Text(text).Style(muted, theme.TextXS, s.Padding(0, 16))
}
