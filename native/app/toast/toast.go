// Package toast is the window's short messages and its questions: the web
// client's web/src/components/Toaster.tsx and state/toast.ts, and the
// confirming dialog of components/ui/confirm.tsx.
//
// The messages are MyGo's (Context.AddToast), drawn with the web's look
// under the header's right end (Viewport), so that a toast any package
// adds, as the store's failures, looks the same. Unlike the web's, the
// newest three show at once, and their time stops while the pointer is
// over them.
package toast

import (
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Tone is what kind of message a toast is: its dot's color.
type Tone string

const (
	Info    Tone = ""
	Success Tone = "success"
	Warning Tone = "warning"
	Error   Tone = "error"
)

// Toast is a message: a title, what it says beneath, and a button that
// does something and closes it.
type Toast struct {
	Title, Description string
	Tone               Tone
	Action             string
	OnAction           func()
	// Duration is how long it shows: six seconds when zero, until closed
	// when negative.
	Duration time.Duration
}

// duration is how long a toast shows unless it says otherwise, as the
// web's TOAST_MS.
const duration = 6 * time.Second

// Show shows a toast in c's window.
func Show(c *ui.Context, t Toast) {
	if t.Duration == 0 {
		t.Duration = duration
	}
	c.AddToast(ui.Toast{Title: t.Title, Description: t.Description, Type: string(t.Tone), Timeout: t.Duration, Action: t.Action, OnAction: t.OnAction})
}

// Message is what an error says to the person: a Connect error's message
// without its code, as the web's rawMessage.
func Message(err error) string {
	if ce := new(connect.Error); errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// The toasts' place: under the header (--workspace-topbar-height and 8),
// across a narrow window 16 from its sides and at most max-w-90 wide; from
// sm (640) at its right, w-80. The web's offset is 16 from md too.
const below, sm = theme.TopBar + 8, 640

var (
	stack  = s.Of(s.Position(s.Absolute), s.Gap(8))
	across = s.Of(s.Left(16), s.Right(16), s.MaxWidth(360), s.Margin(0, s.AutoMargin))
	right  = s.Of(s.Right(16), s.Width(320))
	// A toast: rounded-xl border bg-popover px-4 py-3 shadow-lg/5, its
	// parts in a row from the top, gap-3.
	card  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(12), s.Padding(12, 16), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
	dot   = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Margin(6, 0, 0, 0))
	words = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	title = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	about = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// The close button: mt-0.5, muted till hovered, its X size-3.5.
	shut = s.Of(s.Margin(2, 0, 0, 0), s.NoShrink(true), s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
	dots = map[string]s.Color{string(Info): theme.Info, string(Success): s.Palette.Success, string(Warning): s.Palette.Warning, string(Error): s.Palette.Danger}
)

// Viewport draws the window's toasts. Call it once in the window's view.
func Viewport() {
	c := ui.Current()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(stack, s.Top(func() s.Length { return s.Px(below + c.SafeArea().Get().Top) }), s.Dynamic(func() s.Attr {
			if c.Size().Get().Width >= sm {
				return right
			}
			return across
		}))
	}, func(t ui.ToastParts) {
		t.Root.Style(card)
		ui.Box().Style(dot, s.Background(dots[t.Type]))
		ui.Column().Style(words).Children(func() {
			if t.Title != "" {
				ui.Text(t.Title).Style(title)
			}
			if t.Description != "" {
				ui.Text(t.Description).Style(about)
			}
		})
		if t.Action != "" {
			t.ActionButton().Style(theme.Outline, theme.ButtonXS).Children(func() { ui.Text(t.Action) })
		}
		t.CloseButton().Label("关闭").Style(shut).Children(func() { icon.Of(icon.X, 14) })
	})
}

// Request is a question to confirm: its title, what it explains, and the
// confirming button's label, in the danger color for what cannot be undone.
type Request struct {
	Title, Description, Action string
	Destructive                bool
	// Option is a choice to tick beside the answer, nil for none.
	Option *Option
}

// Option is a choice a question offers as a check box under what it
// explains, Checked as it first shows.
type Option struct {
	Label, Description string
	Checked            bool
}

type question struct {
	Request
	done func(confirmed, checked bool)
}

// hosts are the windows' questions, by their contexts.
var hosts = map[*ui.Context]*ui.Signal[*question]{}

// Confirm asks r in a dialog over c's window, and calls done with whether
// the person confirmed. Enter confirms and Escape cancels. A question
// asked while another shows answers that one false.
func Confirm(c *ui.Context, r Request, done func(confirmed bool)) {
	ConfirmWithOption(c, r, func(yes, _ bool) { done(yes) })
}

// ConfirmWithOption is Confirm for a question with an Option: done is told
// whether it was ticked too, false unless confirmed.
func ConfirmWithOption(c *ui.Context, r Request, done func(confirmed, checked bool)) {
	q := hosts[c]
	if q == nil {
		// The window may have closed while the caller was waiting.
		done(false, false)
		return
	}
	if old := q.Peek(); old != nil {
		old.done(false, false)
	}
	q.Set(&question{r, done})
}

// The dialog: on bg-white/48 (bg-black/28 dark), p-4, a third of the room
// left above it as rows 1fr auto 3fr place it, max-w-lg rounded-2xl; under
// sm it sticks to the bottom, as wide as the window, rounded at the top.
var (
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.DialogScrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(48, 0, 0, 0)
	panel     = s.Of(s.Width(s.Fill), s.MinWidth(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed     = s.Of(s.MaxWidth(512), s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet     = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip      = s.Of(s.AlignSelf(s.Center), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 (pb-4 under sm, centered there), gap-2; its title
	// text-xl semibold, leading-none.
	head      = s.Of(s.Gap(8))
	headWide  = s.Padding(24)
	headSheet = s.Of(s.Padding(24, 24, 16, 24), s.Align(s.Center))
	heading   = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain   = s.Of(theme.TextSM, s.TextColor(s.Palette.TextMuted))
	// The option: mt-2, a label of its box and words, gap-2.5, rounded-xl,
	// bordered, bg-muted/45 (70 hovered), px-3 py-2.5, text-xs, its words
	// at the start whatever the header's.
	option = s.Of(s.Margin(8, 0, 0, 0), s.Align(s.Start), s.AlignSelf(s.Stretch), s.Gap(10), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Muted.Alpha(0.45)), s.Hover(s.Background(theme.Muted.Alpha(0.7))), s.Padding(10, 12), theme.TextXS, s.Cursor(s.CursorPointer))
	optionBox   = s.Of(s.Margin(2, 0, 0, 0), s.NoShrink(true))
	optionWords = s.Of(s.Gap(2), s.MinWidth(0), s.Grow(1))
	centered    = s.TextAlign(s.Center)
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	foot      = s.Of(s.Gap(8), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	footWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	footSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	tall      = s.MinHeight(44)
	none      = s.Of()
)

// Host shows the questions of Confirm. Call it once in the window's view.
func Host() {
	c := ui.Current()
	q := ui.NewSignal[*question](nil)
	hosts[c] = q
	ui.OnCleanup(func() {
		// A hub switch mounts the next view before disposing the old one.
		if hosts[c] == q {
			delete(hosts, c)
		}
	})
	wide := func() bool { return c.Size().Get().Width >= sm }
	pick := func(w, n s.Attr) func() s.Attr {
		return func() s.Attr {
			if wide() {
				return w
			}
			return n
		}
	}
	answer := func(yes, checked bool) {
		p := q.Peek()
		q.Set(nil)
		p.done(yes, yes && checked)
	}
	ui.DynamicOn(q.Get, func(p *question) {
		if p == nil {
			return
		}
		overlay.Cover()
		checked := ui.NewSignal(p.Option != nil && p.Option.Checked)
		ui.Overlay(func() {
			ui.Column().Style(backdrop, s.Dynamic(pick(padded, sheetRoom))).Modal().OverlayShortcut(0, ui.KeyEscape, func() { answer(false, false) }).Children(func() {
				ui.Spacer()
				ui.Column().Style(panel, s.Dynamic(pick(boxed, sheet))).Label(p.Title).Children(func() {
					ui.Box().Style(grip).Hidden(wide)
					ui.Column().Style(head, s.Dynamic(pick(headWide, headSheet))).Children(func() {
						ui.Text(p.Title).Style(heading, s.Dynamic(pick(none, centered)))
						if p.Description != "" {
							ui.Text(p.Description).Style(explain, s.Dynamic(pick(none, centered)))
						}
						if o := p.Option; o != nil {
							ui.Row().Style(option).OnClick(func() { checked.Set(!checked.Peek()) }).Children(func() {
								ui.Checkbox(checked, "").Label(o.Label).Style(optionBox)
								ui.Column().Style(optionWords).Children(func() {
									ui.Text(o.Label).Style(s.FontWeight(s.Medium))
									if o.Description != "" {
										ui.Text(o.Description).Style(s.TextColor(s.Palette.TextMuted))
									}
								})
							})
						}
					})
					ui.Row().Style(foot, s.Dynamic(pick(footWide, footSheet))).Children(func() {
						ui.Button("取消").Style(theme.Ghost, s.Dynamic(pick(none, tall))).OnClick(func() { answer(false, false) })
						look := theme.Primary
						if p.Destructive {
							look = theme.Destructive
						}
						ui.Button(p.Action).Style(look, s.Dynamic(pick(none, tall))).AutoFocus().OnClick(func() { answer(true, checked.Peek()) })
					})
				})
				ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
			})
		})
	})
}
