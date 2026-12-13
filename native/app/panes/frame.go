package panes

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// PaneButton's look: a 28 DIP ghost icon button, text-subtle.
	paneButton = s.Of(theme.Ghost, theme.ButtonIconSM, s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault)))
	section    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	body       = s.Of(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
	// A pane's own tabs, in a row of their own under its column's header:
	// h-9, ps-1.5 pe-1.
	tabsRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Padding(0, 4, 0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// A sheet's header: ps-3 pe-2, gap-1.
	sheetHead  = s.Of(header, s.Padding(0, 8, 0, 12))
	sheetTitle = s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.FontWeight(s.Medium), s.SingleLine(true))
	actionsBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(4), s.MinWidth(0), s.Overflow(s.ClipX))
	// PaneEmpty: centered, gap-3, p-6, muted text-sm.
	empty      = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	emptyIcon  = s.Opacity(0.6)
	emptyLabel = s.TextAlign(s.Center)
)

// Button is a pane header's icon button (PaneButton), named label, which
// its tooltip shows.
func Button(ic *ui.SVG, label string) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(paneButton).Children(func() { icon.Of(ic, 16) })
}

// Empty is a pane's centered message (PaneEmpty), with an icon above it
// unless nil, and a button below it unless action is "".
func Empty(ic *ui.SVG, text, action string, run func()) {
	ui.Column().Style(empty).Children(func() {
		if ic != nil {
			icon.Of(ic, 24).Style(emptyIcon)
		}
		ui.Text(text).Style(emptyLabel)
		if action != "" {
			ui.Button(action).Style(theme.Outline, theme.ButtonXS).OnClick(run)
		}
	})
}

// FrameOptions are what a pane draws around its content.
type FrameOptions struct {
	// Title is the sheet header's title, the pane's own when "".
	Title string
	// Tabs are the pane's own tabs (open files, terminals), as Tabs makes
	// them; Actions its actions, in its column's header beside its tab, or
	// in its sheet's header; Toolbar a row over its content.
	Tabs, Actions, Toolbar func()
}

// Frame is what every pane draws (PaneFrame). In a column, the column's
// header carries the pane's tab, so its actions go there, its own tabs in a
// row of their own under it, then the toolbar and the content, flat on the
// page. In a phone's sheet it draws a header of its own with a way back,
// the title or tabs, the actions and close.
func Frame(p Props, kind layout.Kind, o FrameOptions, content func()) {
	title := Panes[kind].Title
	ui.Column().Style(section).Label(title).Children(func() {
		if p.Place.Sheet {
			sheetHeader(p, kind, o)
		} else {
			if o.Actions != nil {
				p.Place.actions.Set(&actions{o.Actions})
			}
			if o.Tabs != nil {
				ui.Row().Style(tabsRow).Children(o.Tabs)
			}
		}
		if o.Toolbar != nil {
			o.Toolbar()
		}
		ui.Column().Style(body).Children(content)
	})
}

// sheetHeader is a sheet's: closing its pane goes back to the chat, not on
// to the next.
func sheetHeader(p Props, kind layout.Kind, o FrameOptions) {
	ui.Row().Style(sheetHead).Children(func() {
		Button(icon.ChevronLeft, "返回").Style(s.Margin(0, 0, 0, -6)).OnClick(p.Place.Back)
		if o.Tabs != nil {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.ClipX)).Children(o.Tabs)
		} else {
			title := o.Title
			if title == "" {
				title = Panes[kind].Title
			}
			ui.Text(title).Style(sheetTitle)
		}
		ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(4), s.MinWidth(0)).Children(func() {
			if o.Actions != nil {
				ui.Row().Style(actionsBox).Children(o.Actions)
			}
			Button(icon.X, "关闭窗格").OnClick(func() {
				Use().Close(p.Scope, kind)
				p.Place.Back()
			})
		})
	})
}
