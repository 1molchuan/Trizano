// Package composer is where the user writes to a session: the core of the
// web's Composer and SessionComposer (web/src/components/session/composer).
// The text is a rich text editor whose delegation and session links show as
// chips, with the raw text the only truth (web/src/lib/composerDoc.ts); over
// it the /, @ and # menus, the attachments, the messages queued and the
// prompts set aside; drafts are kept per session (web/src/state/drafts.ts).
// What other packages put around it comes as Slots, what it asks of them as
// Hooks.
package composer

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Outbox owns sends for the signed-in window. A remounted composer sees
// the same pending request even after the user switches projects.
type Outbox struct {
	state.Scope
	pending map[string]*ui.Signal[bool]
}

func NewOutbox(scope state.Scope) *Outbox {
	return &Outbox{Scope: scope, pending: make(map[string]*ui.Signal[bool])}
}

// Hooks are what the composer asks of the packages it does not import.
type Hooks struct {
	// Outbox shares pending sends across views. Standalone inputs use their own scope.
	Outbox    *Outbox
	SideScope string
	// Extra says that something goes with a message besides its words, as
	// the quotes taken of the conversation, so that it sends with none
	// written; Outgoing makes the words a message sends of those written,
	// and returns sent, which lets what went with them go once the message
	// went. Nil, nothing goes besides.
	Extra    func(se *state.Session) bool
	Outgoing func(se *state.Session, text string) (words string, sent func())
	// Attach is the ids of the attachments that go before the draft's own,
	// which the words Outgoing makes name by their order (a web note's
	// screenshots); nil for none.
	Attach func(se *state.Session) []string
	// SubmitEdit sends text and the attachments in place of the message
	// edited, item, the first of the turn numbered turn, withdrawing it
	// when both are empty, as the person confirms what it drops; done
	// hears whether it went, the composer leaving edit mode if so.
	SubmitEdit func(se *state.Session, item string, turn int, text string, attachments []string, done func(ok bool))
	// Markdown is what the Markdown of a prompt waiting opens, as the
	// timeline's (MarkdownHandlers); the composer gives it App and Act.
	Markdown markdown.Options
	// Away says the timeline is away from its end, where the prompt
	// waiting folds to a bar; ToEnd brings it back there.
	Away  func() bool
	ToEnd func()
	// Placeholder is what the empty input says in place of the
	// composer's own, "" for those.
	Placeholder string
}

// Slots are the parts other packages make around the composer, where the
// web's SessionComposer puts them, each given the session; a nil one takes
// no room.
type Slots struct {
	// Above is over the composer and its queue: the docks (subagents,
	// to-dos, changes, back to the end), the annotations, the knowledge
	// pinned.
	Above func(se *state.Session)
	// Attached is a panel over the input that continues into it, as a
	// question waiting for its answer.
	Attached func(se *state.Session)
	// Model, Mode and Plan are the pickers in the footer after the
	// attachment and stash buttons, and Context the ring at its end.
	Model, Mode, Plan, Context func(se *state.Session, f Footer)
	// Primary takes the place of the send button.
	Primary func(se *state.Session)
	// Below is under the composer, as the telemetry bar.
	Below func(se *state.Session)
}

const (
	// fontSize and lineHeight are the input's text-[15px] leading-[21px].
	fontSize, lineHeight = 15, 21
	// minHeight is two lines (min-h-[calc(2lh)]), maxHeight max-h-52,
	// past which the text scrolls inside the input.
	minHeight, maxHeight = 2 * lineHeight, 208
	// escArm is ESC_ARM_MS: how long a first Escape away from the input
	// waits for the second that stops the turn.
	escArm = 1500 * time.Millisecond
	// stashedFor is how long the toast of a prompt set aside shows.
	stashedFor = 2200 * time.Millisecond
	// steerWords is the footer's width (@max-[30rem]) below which the
	// steer button shows its icon alone.
	steerWords = 480
)

var (
	// The composer keeps to the chat's column in the lane's gutters, pb-2.5
	// above the window's edge.
	lane   = s.Align(s.Center)
	column = s.Of(s.Width(s.Fill), s.MaxWidth(theme.ChatMax))
	// A composer that is off (Start.Disabled) is at 60%: opacity-60.
	off   = theme.Veil(0.6)
	muted = s.TextColor(s.Palette.TextMuted)
	// card is the frame (rounded-composer, shadow-composer), cardTop the
	// part of it above, cardJoined the frame under such a part, and
	// cardOver the frame while something is dragged over it (ring-2
	// ring-primary/60).
	card       = s.Of(theme.ComposerBox, s.Gap(0))
	cardJoined = s.Of(card, s.Radius(0, 0, theme.RadiusComposer, theme.RadiusComposer))
	cardOver   = s.Of(card, s.BorderWidth(2), s.BorderColor(s.Palette.Accent.Alpha(0.6)))
	cardTop    = s.Of(s.Radius(theme.RadiusComposer, theme.RadiusComposer, 0, 0), s.BorderWidth(1, 1, 0, 1), s.BorderColor(theme.Input),
		s.Background(theme.Card), s.Padding(0, 0, 8, 0))
	field = s.Of(s.Padding(14, 16, 8, 16))
	box   = s.Of(s.Width(s.Fill), s.MinHeight(minHeight), s.MaxHeight(maxHeight))
	// placeholder lies over the editor's first line, and wraps as a long one does.
	placeholder = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.FontSize(fontSize), s.FixedLineHeight(lineHeight),
		s.TextColor(theme.Placeholder))
	// dropping covers the frame while something is dragged over it.
	dropping = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(10), s.Radius(theme.RadiusComposer),
		s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Background.Alpha(0.85)), theme.TextSM, s.FontWeight(s.Medium))
	footer = s.Of(s.Gap(4), s.Padding(0, 8, 8, 8), s.Align(s.Center))
	slot   = s.Of(s.Gap(2), s.Grow(1), s.MinWidth(0), s.Align(s.Center))
	tool   = s.Of(theme.Ghost, theme.ButtonIconXS, muted, s.Hover(s.TextColor(s.Palette.Text)))
	// steer is an outline button in clay (border-clay/40 text-clay).
	steer = s.Of(theme.Outline, theme.ButtonXS, s.NoShrink(true), s.Gap(4), s.BorderColor(theme.Clay.Alpha(0.4)), s.TextColor(theme.Clay),
		s.Hover(s.Background(theme.Clay.Alpha(0.1)), s.TextColor(theme.Clay)))
	// The send and stop buttons are round, size-8.
	round = s.Of(s.Width(32), s.Height(32), s.Radius(16), s.Padding(0), s.BorderWidth(0), s.NoShrink(true), s.Cursor(s.CursorPointer))
	send  = s.Of(round, s.Background(theme.ClayEmphasized), s.TextColor(theme.White), s.Hover(s.Background(theme.Clay)), s.Pressed(s.Background(theme.Clay)),
		s.Disabled(s.Background(s.LightDark(theme.ClayEmphasized.Alpha(0.4), s.Palette.Text.Alpha(0.1))), s.TextColor(s.LightDark(theme.White, s.Palette.Text.Alpha(0.4))), s.Cursor(s.CursorDefault)))
	stop = s.Of(round, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))))
	// hint is the pill over the composer while a second Escape stops the
	// turn.
	hint = s.Of(s.Attach(s.AnchorTop, s.AnchorBottom), s.Top(-8), s.ZIndex(10), s.Padding(4, 12), s.Radius(999), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(theme.Popover.Alpha(0.95)), s.TextColor(s.Palette.Text), theme.TextXS, s.NoWrap(true))
)

// pulse is the stop button's animate-pulse while it stops.
func pulse() s.Attr {
	return ui.LiveOpacity(theme.Loop(nil, 1, theme.Wave(2*time.Second, 0.5, 0)))
}

// inputs are the composers shown, by the scope of their drafts.
var inputs = map[string]*composer{}

// Sending is for controls that move a quote out of the current draft.
func Sending(scope string) bool {
	k := inputs[scope]
	return k != nil && k.sending.Get()
}

// FocusInput gives the keyboard to the input of the composer shown for the
// session whose panes have scope, "<node>/sessions/<id>": what a panel does
// after it has put something in the draft (focusSessionComposer). It does
// nothing while the session shows no composer.
func FocusInput(scope string) {
	if k, ok := inputs[scope]; ok {
		k.ed.Focus()
	}
}

// View makes the composer of a session.
func View(m *state.App, act state.Actions, key state.SessionKey, slots Slots, hooks Hooks) {
	c := ui.Current()
	size := c.Size()
	gutter := func() s.Edges {
		if hooks.SideScope == "" && size.Get().Width >= theme.LaneBreak {
			return s.Pad(0, theme.LaneWide, 10, theme.LaneWide)
		}
		return s.Pad(0, theme.LaneNarrow, 10, theme.LaneNarrow)
	}
	// The session may be gone while its key is shown, deleted from another
	// client, or not have arrived yet.
	session := ui.NewMemo(func() *state.Session { return m.Session(key) })
	ui.DynamicOn(session.Get, func(se *state.Session) {
		if se == nil {
			return
		}
		ui.Column().Style(lane, s.Padding(gutter)).Children(func() { panel(m, act, se, slots, hooks, nil) })
	})
}

// raw is the editor's text as the raw text, and the caret in it.
type raw struct {
	text  string
	caret int
}

// composer is the state of a session's composer.
type composer struct {
	sideFocus *ui.Signal[string]
	m         *state.App
	act       state.Actions
	se        *state.Session
	c         *ui.Context
	scope     state.Scope
	hooks     Hooks
	// box shows the attached images large.
	box    *markdown.Lightbox
	drafts *Drafts
	// draft is the session's draft, which the editor and the attachments
	// write as they change, and follow as others change it.
	draft    ui.Reader[Draft]
	scopeKey string
	doc      *richtext.Document
	ed       ui.Element
	raw      *ui.Memo[raw]
	running  *ui.Memo[bool]
	// sending says a message is on its way; inFlight is it at once, so
	// that a second Enter before the frame does not send twice.
	sending  *ui.Signal[bool]
	inFlight bool
	// stops counts the stops on their way; armed says a first Escape away
	// from the input waits for the second.
	stops *ui.Signal[int]
	armed *ui.Signal[bool]
	// narrow says that Enter breaks the line: a narrow window, or a finger
	// used last (touch).
	narrow func() bool
	touch  *ui.Signal[bool]
	// prompt is the prompt the session waits on, over the input.
	prompt *prompts
	menu   *menu
	stash  *stash
	// stashOpen says the stash's popover shows.
	stashOpen *ui.Signal[bool]
	// start is set for the composer of a session still to be made.
	start *Start
}

func panel(m *state.App, act state.Actions, se *state.Session, slots Slots, hooks Hooks, start *Start) {
	c := ui.Current()
	size := c.Size()
	set := settings.Use()
	touch := ui.NewSignal(false)
	k := &composer{
		sideFocus: keys.SideFocus(),
		m:         m, act: act, se: se, c: c, scope: act.Scope(), hooks: hooks, box: markdown.NewLightbox(act), drafts: UseDrafts(),
		scopeKey: scopeOf(se.Key.Node, se.Key.Session),
		running:  ui.NewMemo(func() bool { return se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING }),
		stops:    ui.NewSignal(0), armed: ui.NewSignal(false),
		narrow: func() bool { return size.Peek().Width < screen.WideMin || touch.Peek() }, touch: touch,
		stash: useStash(), stashOpen: ui.NewSignal(false), start: start,
	}
	if start != nil {
		k.scopeKey = start.Scope
	}
	if k.hooks.Outbox == nil {
		k.hooks.Outbox = NewOutbox(k.scope)
	}
	k.sending = k.hooks.Outbox.pending[k.scopeKey]
	if k.sending == nil {
		k.sending = ui.NewSignal(false)
	}
	k.draft = k.drafts.Reader(k.scopeKey)
	text := rawToText(k.draft.Peek().Text)
	k.doc = richtext.NewDocument(text)
	k.doc.SetSelection(text.Len(), text.Len())
	k.raw = ui.NewMemo(func() raw {
		t := k.doc.Text()
		_, caret := k.doc.Selection()
		r, at := textToRaw(t, 0, t.Len(), caret)
		return raw{r, at}
	})
	// The draft follows the text, and the text a draft changed elsewhere,
	// as a queued message taken back or a turn withdrawn.
	ui.Watch(func() string { return k.raw.Get().text }, func(t, _ string) {
		if t != k.draft.Peek().Text {
			k.drafts.Update(k.scopeKey, func(d Draft) Draft { d.Text = t; return d })
		}
	})
	ui.Watch(func() string { return k.draft.Get().Text }, func(t, _ string) {
		if t != k.raw.Peek().text {
			nt := rawToText(t)
			k.doc.SetText(nt)
			k.doc.SetSelection(nt.Len(), nt.Len())
		}
	})
	k.menu = newMenu(k)
	k.prompt = newPrompts(k, hooks)
	ui.Show(func() bool { return k.focused() && !k.prompt.takesSubmit() }, func() { keys.Handle(keys.ComposerStash, k.stashCurrent) })
	ui.Watch(func() bool { return k.running.Get() && !k.editing() }, func(on, _ bool) {
		if !on {
			k.armed.Set(false)
		}
	})

	over := ui.NewSignal("")
	topped := func() bool { return slots.Attached != nil || k.editing() || k.prompt.kind.Get() != noPrompt }
	ui.Column().Style(column).Disabled(k.off).Children(func() {
		ui.Show(func() bool { return k.armed.Get() || k.running.Get() && k.stops.Get() > 0 }, func() {
			ui.Text(func() string {
				if k.running.Get() && k.stops.Get() > 0 {
					return "正在停止… 再按一次强制结束"
				}
				return "再按一次 Esc 停止当前回复"
			}).Style(hint).Role(ui.RoleStatus).PassThrough(true)
		})
		k.menu.popup()
		put(slots.Above, se)
		k.queue()
		ui.Show(topped, func() {
			ui.Column().Style(cardTop).Children(func() {
				ui.Show(k.editing, k.editBanner, func() {
					put(slots.Attached, se)
					k.prompt.panel()
				})
			})
		})
		frame := ui.Column().Style(s.Dynamic(func() s.Attr {
			switch {
			case over.Get() != "":
				return cardOver
			case topped():
				return cardJoined
			}
			return card
		}))
		frame.Children(func() {
			ui.Show(func() bool { return over.Get() != "" }, func() {
				ui.Box().Style(dropping).PassThrough(true).Children(func() { ui.Text(over) })
			})
			k.attachments()
			ui.Column().Style(field).Children(func() {
				ui.Box().Style(box).Children(func() {
					inputLabel := "消息"
					if hooks.SideScope != "" {
						inputLabel = "侧栏输入"
					}
					k.ed = richtext.EditorBase(k.doc, richtext.EditorOptions{
						Label: inputLabel, FontSize: fontSize, LineHeight: float32(lineHeight) / fontSize, NoMarkdown: true,
						OnKey:     func(key ui.Key, mods ui.Modifiers) bool { return k.key(key, mods, set) },
						OnCommand: k.command, Menu: k.contextMenu,
					}).Style(s.Width(s.Fill), s.MinHeight(minHeight))
					inputs[k.scopeKey] = k
					ui.OnCleanup(func() {
						if inputs[k.scopeKey] == k {
							delete(inputs, k.scopeKey)
						}
					})
					// The placeholder makes way for text, and for what an input
					// method composes in the empty input, which is no text of
					// the draft yet.
					ui.Text(k.placeholder).Style(placeholder).PassThrough(true).Hidden(func() bool { return k.raw.Get().text != "" || k.doc.Composing() })
				})
			})
			k.footer(slots, set)
		})
		// MyGo keeps an element's OnTouch handler after the element went,
		// until its node is reused by another that hears fingers: the
		// handler reaches the composer only while it shows.
		fingers := k.fingers(touch)
		ui.OnCleanup(func() { fingers = nil })
		frame.ObserveInput(observe(touch)).OnTouch(func(t ui.Touch) { fingers(t) }).
			OnFileDragOver(func(in bool) { over.Set(dropWords(in, "松开以添加图片或文件")) }).
			OnFileDrop(func(paths []string) {
				over.Set("")
				k.addPaths(paths)
			}).
			OnDragOver(func(_ dnd.Session, in bool) { over.Set(dropWords(in, "松开以引用到输入框")) }).
			OnDrop(func(v dnd.Session, _ ui.Point) {
				over.Set("")
				title := m.Session(v.Key).Info.Peek().GetTitle()
				if title == "" {
					title = "sessions/" + v.Key.Session
				}
				k.insertAtCaret(fmt.Sprintf("[@%s](trizano-session://%s/sessions/%s) ", cleanTitle(title), v.Key.Node, v.Key.Session))
			}).
			OnDragOver(func(_ dnd.File, in bool) { over.Set(dropWords(in, "松开以引用到输入框")) }).
			OnDrop(func(v dnd.File, _ ui.Point) {
				over.Set("")
				k.insertAtCaret("@" + v.Path + " ")
			})
		put(slots.Below, se)
		ui.Show(k.off, func() { ui.Box().Style(off).PassThrough(true) })
	})
	overlay.Use(overlay.Composer, k.escape, func() bool { return k.focused() && (k.editing() || k.running.Get() || k.ed.Focused()) })
	k.followEdit()
	listenPaste(c, k.ed.Focused, k.addFiles)
}

func (k *composer) focused() bool {
	return k.sideFocus.Get() == k.hooks.SideScope
}

func put(fn func(*state.Session), se *state.Session) {
	if fn != nil {
		fn(se)
	}
}

func dropWords(in bool, words string) string {
	if in {
		return words
	}
	return ""
}

// cleanTitle is a title without what would end a link's label.
func cleanTitle(t string) string {
	return strings.NewReplacer("[", "", "]", "", "(", "", ")", "").Replace(t)
}

// placeholder is what the empty input says.
func (k *composer) placeholder() string {
	if k.start != nil {
		return k.start.Placeholder()
	}
	if p := k.prompt.placeholder(); p != "" {
		return p
	}
	if p := k.prompt.hooks.Placeholder; p != "" {
		return p
	}
	info := k.se.Info.Get()
	switch {
	case k.editing():
		return "修改消息，清空发送即撤回"
	case info.GetAgent() == "discussion" && k.running.Get():
		return "输入插话（Enter 排队，Alt+Enter 注入下一轮 · @ 参与者）"
	case info.GetAgent() == "discussion":
		return "向讨论室发言（@ 参与者定向提问 · /summarize 立即总结）"
	case k.running.Get():
		return "继续输入（回车排队，Alt+Enter 立即插话）"
	}
	return "继续对话"
}

// hasContent says there is something to send: text, or an attachment
// uploaded.
func (k *composer) hasContent() bool {
	return strings.TrimSpace(k.raw.Get().text) != "" || slices.ContainsFunc(k.draft.Get().Attachments, func(a *Attachment) bool { return a.Uploaded != nil }) ||
		k.hooks.Extra != nil && k.hooks.Extra(k.se)
}

func (k *composer) uploading() bool {
	return slices.ContainsFunc(k.draft.Get().Attachments, func(a *Attachment) bool { return a.Uploaded == nil })
}

// off says a composer of a session to be made is not ready: it takes no
// input, no attachments and sends nothing.
func (k *composer) off() bool { return k.start != nil && k.start.Disabled() }

// canSend and canSteer are the web's, of a composer that queues.
func (k *composer) canSend() bool {
	return k.hasContent() && !k.uploading() && !k.sending.Get() && !k.off()
}

func (k *composer) canSteer() bool {
	return k.running.Get() && k.canSend() && !k.editing() && !k.prompt.takesSubmit()
}

// key takes the keys of the menu, sending, the clipboard and the window's
// shortcuts the editor would take for its formats.
func (k *composer) key(key ui.Key, mods ui.Modifiers, set *settings.Settings) bool {
	if k.menu.key(key) {
		return true
	}
	switch {
	case key == ui.KeyEnter && mods == ui.Alt && k.canSteer():
		k.deliver(nodev1.SendMode_SEND_MODE_STEER)
		return true
	case key == ui.KeyEnter && mods&ui.Shift == 0 && (mods&ui.Cmd != 0 || set.SendShortcut.Peek() == settings.SendOnEnter && !(mods == 0 && k.narrow())):
		k.submit()
		return true
	case mods == ui.Cmd && (key == ui.KeyC || key == ui.KeyX):
		k.copy(key == ui.KeyX)
		return true
	case key == ui.KeyV && (mods == ui.Cmd || mods == ui.Cmd|ui.Shift || mods == ui.Cmd|ui.Shift|ui.Alt):
		k.paste()
		return true
	case formatChord(key, mods):
		// Never the editor's: the window's, or nothing.
		keys.Dispatch(ui.KeyEvent{Key: key, Mods: mods})
		return true
	}
	return false
}

// formatChord reports whether a key is one of the editor's format
// shortcuts, both platforms' (richtext's shortcut).
func formatChord(k ui.Key, m ui.Modifiers) bool {
	switch m {
	case ui.Cmd:
		return slices.Contains([]ui.Key{ui.KeyB, ui.KeyI, ui.KeyU, ui.KeyK, ui.KeyE, ui.KeyL, ui.KeyR, ui.KeyBracketLeft, ui.KeyBracketRight}, k)
	case ui.Cmd | ui.Shift:
		return slices.Contains([]ui.Key{ui.KeyX, ui.Key7, ui.Key8, ui.KeyL, ui.KeyE, ui.KeyBracketLeft, ui.KeyBracketRight, ui.KeyBackslash}, k)
	case ui.Cmd | ui.Alt:
		return k >= ui.Key0 && k <= ui.Key6
	}
	return false
}

// command takes the Edit menu's clipboard commands and drops its formats.
func (k *composer) command(name string) bool {
	switch name {
	case "copy", "cut":
		k.copy(name == "cut")
	case "paste", "pasteAndMatchStyle":
		k.paste()
	case "undo", "redo", "selectAll", "delete":
		return false
	}
	return true
}

func (k *composer) contextMenu(menu *ui.Menu) {
	a, z := k.selection()
	menu.Item("剪切").Shortcut(ui.Cmd, ui.KeyX).Disabled(a == z).OnClick(func() { k.copy(true) })
	menu.Item("复制").Shortcut(ui.Cmd, ui.KeyC).Disabled(a == z).OnClick(func() { k.copy(false) })
	menu.Item("粘贴").Shortcut(ui.Cmd, ui.KeyV).OnClick(k.paste)
	menu.Separator()
	menu.Item("全选").Shortcut(ui.Cmd, ui.KeyA).OnClick(func() { k.doc.SetSelection(0, k.doc.Text().Len()) })
}

func (k *composer) selection() (int, int) {
	a, z := k.doc.Selection()
	return min(a, z), max(a, z)
}

// replace puts t in place of the selection, as one step of undo.
func (k *composer) replace(t richtext.Text) {
	a, z := k.selection()
	k.doc.Edit(func(e *richtext.Edit) {
		e.Replace(a, z, t)
		e.Select(a+t.Len(), a+t.Len())
	})
}

// copy writes the selection's raw text, its links as they are written, as
// the web's clipboardTextSerializer does.
func (k *composer) copy(cut bool) {
	a, z := k.selection()
	if a == z {
		return
	}
	r, _ := textToRaw(k.doc.Text(), a, z, 0)
	k.c.Clipboard().SetText(r)
	if cut {
		k.replace(richtext.Text{})
	}
}

// paste takes the clipboard's plain text, its links made chips, and the
// images and files on it as attachments, as handlePaste does: HTML, RTF
// and the editor's own format are never read.
func (k *composer) paste() {
	cb := k.c.Clipboard()
	formats := cb.Formats()
	if slices.Contains(formats, transfer.PNG) {
		if b, err := cb.Data(transfer.PNG).Read(transfer.PNG); err == nil {
			k.addFiles([]file{{mimeType: "image/png", data: b}})
		}
	}
	if slices.Contains(formats, transfer.FileList) {
		if paths, err := cb.Data(transfer.FileList).Files(); err == nil {
			k.addPaths(paths)
		}
	}
	if t := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(cb.Text()); t != "" {
		k.replace(rawToText(t))
	}
}

// insertAtCaret puts a snippet at the caret, a space apart from the words
// around it, as a session or a file dropped in.
func (k *composer) insertAtCaret(snippet string) {
	r := k.raw.Peek()
	runes := []rune(r.text)
	if r.caret > 0 && !isJSSpace(runes[r.caret-1]) {
		snippet = " " + snippet
	}
	if r.caret < len(runes) && !isJSSpace(runes[r.caret]) {
		snippet += " "
	}
	_, at := k.doc.Selection()
	ins := rawToText(snippet)
	k.doc.Edit(func(e *richtext.Edit) {
		e.Replace(at, at, ins)
		e.Select(at+ins.Len(), at+ins.Len())
	})
	k.ed.Focus()
}

// observe tells a finger from a pointer, the pointer used last.
func observe(touch *ui.Signal[bool]) func(ui.InputEvent) {
	return func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown {
			touch.Set(ev.Pointer == ui.PointerTouch)
		}
	}
}

// fingers puts the caret back where it was when a finger scrolled the
// text: the editor moves it to where the finger landed before it knows the
// finger scrolls (k1 §8).
func (k *composer) fingers(touch *ui.Signal[bool]) func(ui.Touch) {
	var anchor, caret int
	var top richtext.ParagraphBox
	first := func() richtext.ParagraphBox { return k.doc.VisibleParagraphs()[0] }
	return func(f ui.Touch) {
		switch f.Phase {
		case ui.TouchBegan:
			touch.Set(true)
			anchor, caret = k.doc.Selection()
			top = first()
		case ui.TouchEnded:
			if first() != top {
				a, z := anchor, caret
				k.c.Post(func() { k.doc.SetSelection(a, z) })
			}
		}
	}
}

// submit sends what is written, while the agent works too: the node queues
// it then.
func (k *composer) submit() {
	if k.editing() {
		k.sendEdit()
		return
	}
	if k.prompt.takesSubmit() {
		k.prompt.submit()
		return
	}
	if !k.canSend() {
		return
	}
	mode := nodev1.SendMode_SEND_MODE_UNSPECIFIED
	if k.running.Peek() {
		mode = nodev1.SendMode_SEND_MODE_QUEUE
	}
	k.deliver(mode)
}

// deliver sends the text and the attachments uploaded, one message at a
// time. What it took leaves the composer as the node takes it; what was
// typed or attached meanwhile stays, and all of it when sending fails.
func (k *composer) deliver(mode nodev1.SendMode) {
	if k.inFlight {
		return
	}
	k.inFlight = true
	outbox := k.hooks.Outbox
	outbox.pending[k.scopeKey] = k.sending
	k.sending.Set(true)
	d := k.draft.Peek()
	sent := k.raw.Peek().text
	var ids []string
	took := map[string]bool{}
	for _, a := range d.Attachments {
		if a.Uploaded != nil {
			ids = append(ids, a.Uploaded.ID)
			took[a.Key] = true
		}
	}
	if k.hooks.Attach != nil {
		ids = append(k.hooks.Attach(k.se), ids...)
	}
	text, extraSent := strings.TrimSpace(sent), func() {}
	if k.hooks.Outgoing != nil {
		text, extraSent = k.hooks.Outgoing(k.se, text)
	}
	done := func(ok bool) {
		delete(outbox.pending, k.scopeKey)
		k.inFlight = false
		k.sending.Set(false)
		if !ok {
			return
		}
		extraSent()
		k.drafts.Update(k.scopeKey, func(d Draft) Draft {
			d.Text = unsentText(d.Text, sent)
			d.Attachments = slices.DeleteFunc(slices.Clone(d.Attachments), func(a *Attachment) bool { return took[a.Key] })
			return d
		})
		FocusInput(k.scopeKey)
	}
	if k.start != nil {
		k.start.Send(text, ids, done)
		return
	}
	req := &nodev1.SendMessageRequest{Session: "sessions/" + k.se.Key.Session, Text: text, Attachments: ids, Mode: mode}
	outbox.Do(func(ctx context.Context) error {
		_, err := k.act.Node(k.se.Key.Node).Sessions.SendMessage(ctx, req)
		return err
	}, func(err error) {
		done(err == nil)
		if err != nil {
			k.fail("发送失败", err)
		}
	})
}

// fail shows an error of what title says failed, as the web's attempt.
func (k *composer) fail(title string, err error) {
	toast.Show(k.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// stop stops the running turn, and takes back its message when it held
// nothing but thinking (interruptWithWithdraw).
func (k *composer) stop() {
	k.stops.Set(k.stops.Peek() + 1)
	k.scope.Do(func(ctx context.Context) error {
		res, err := k.act.Node(k.se.Key.Node).Sessions.Interrupt(ctx, &nodev1.InterruptRequest{Session: "sessions/" + k.se.Key.Session, WithdrawIfOnlyThinking: true})
		if err == nil && res.GetWithdrawnMessage() != nil {
			msg := res.GetWithdrawnMessage()
			k.scope.Post(func() { k.drafts.PrependWithdrawn(k.scopeKey, msg) })
		}
		return err
	}, func(err error) {
		k.stops.Set(k.stops.Peek() - 1)
		if err != nil {
			k.fail("无法中断", err)
		}
	})
}

// escape is the composer's Escape: it stops the running turn, at once from
// the input and else on a second press soon after; in an idle input it
// does nothing, as the web's editor keeps the focus.
func (k *composer) escape() {
	if k.editing() {
		k.drafts.ExitEdit(k.scopeKey)
		return
	}
	if !k.running.Peek() {
		return
	}
	if !k.ed.Focused() && !k.armed.Peek() && k.stops.Peek() == 0 {
		k.armed.Set(true)
		k.c.After(escArm, func() { k.armed.Set(false) })
		return
	}
	k.armed.Set(false)
	k.stop()
}

// stashCurrent sets the text aside, or with none opens the stash.
func (k *composer) stashCurrent() {
	if strings.TrimSpace(k.raw.Peek().text) == "" {
		k.stashOpen.Set(!k.stashOpen.Peek())
		return
	}
	if k.stash.add(k.raw.Peek().text) {
		k.drafts.Update(k.scopeKey, func(d Draft) Draft { d.Text = ""; return d })
		toast.Show(k.c, toast.Toast{Title: "草稿已暂存", Description: "可在输入框左下角书签图标中随时取回", Tone: toast.Success, Duration: stashedFor})
	}
}

// footer is the row under the input: attaching, the stash, the slots, and
// steering, sending or stopping.
func (k *composer) footer(slots Slots, set *settings.Settings) {
	row := ui.Row().Style(footer)
	f := Footer{Focused: k.focused, Width: func() float32 { return row.Size().Get().Width }, Touch: k.touch.Get}
	row.Children(func() {
		// A question that the text answers takes no attachments and sets
		// nothing aside.
		ui.Show(func() bool { return !k.prompt.takesSubmit() && !k.off() }, func() {
			ui.Button("").Label("添加图片或文件").Tooltip("添加图片或文件").Style(tool).OnClick(k.pick).
				Children(func() { icon.Of(icon.Paperclip, 16) })
			k.stashButton()
		})
		ui.Row().Style(slot).Children(func() {
			for _, fn := range []func(*state.Session, Footer){slots.Model, slots.Mode, slots.Plan} {
				if fn != nil {
					fn(k.se, f)
				}
			}
			if slots.Context != nil {
				ui.Box().Style(s.MarginLeft(s.AutoMargin)).Children(func() { slots.Context(k.se, f) })
			}
		})
		ui.Show(k.canSteer, func() {
			ui.Button("").Label("立即插话").Tooltip("立即插话介入当前回合 (Alt+Enter)").Style(steer).
				OnClick(func() { k.deliver(nodev1.SendMode_SEND_MODE_STEER) }).Children(func() {
				icon.Of(icon.Zap, 12)
				ui.Text("插话").Hidden(func() bool { return row.Size().Get().Width < steerWords })
			})
		})
		ui.Show(k.editing, k.editButton, func() { k.primary(slots) })
	})
}

// primary is the footer's last button but in edit mode: the slot's, a
// prompt's, or sending or stopping.
func (k *composer) primary(slots Slots) {
	if slots.Primary != nil {
		slots.Primary(k.se)
		return
	}
	ui.Show(k.prompt.hasPrimary, k.prompt.primary, k.sendOrStop)
}

// sendOrStop is the send button, or the stop button while the agent works
// and nothing is written, or a prompt takes neither.
func (k *composer) sendOrStop() {
	ui.Show(func() bool { return k.running.Get() && !k.hasContent() && !k.prompt.takesSubmit() }, func() {
		ui.Show(func() bool { return k.stops.Get() > 0 }, func() {
			ui.Button("").Label("正在停止，再按一次强制结束").Tooltip("正在停止… 再按一次强制结束").Style(stop, pulse()).OnClick(k.stop).
				Children(func() { icon.Of(icon.Stop, 8) })
		}, func() {
			label := "停止"
			if k.hooks.SideScope != "" {
				label = "停止侧栏对话"
			}
			ui.Button("").Label(label).Tooltip("停止 (Esc)").Style(stop).OnClick(k.stop).
				Children(func() { icon.Of(icon.Stop, 8) })
		})
	}, func() {
		ui.Button("").Label("发送").Style(send).
			Tooltip(func() string {
				if k.running.Get() && k.hasContent() {
					return "加入队列，回合结束后自动发送"
				}
				return ""
			}).
			Disabled(func() bool { return !k.prompt.takesSubmit() && !k.canSend() }).
			OnClick(k.submit).
			Children(func() { icon.Of(icon.Send, 14) })
	})
}
