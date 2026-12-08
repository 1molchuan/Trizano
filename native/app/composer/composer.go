// Package composer is where the user writes to a session.
package composer

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// Two lines when empty, as the web's min-h-[calc(2lh)]; 10 lines is
	// its max-h-52 (208 DIPs of 21), past which a longer draft scrolls
	// inside the field.
	minLines, maxLines = 2, 10
)

var (
	// The composer keeps to the chat's column in the lane's gutters, pb-2.5
	// above the window's edge.
	lane   = s.Align(s.Center)
	column = s.Of(s.Width(s.Fill), s.MaxWidth(theme.ChatWidth))
	queue  = s.Of(s.Gap(4), s.Margin(0, 0, 8, 0))
	queued = s.Of(s.Gap(8), s.Padding(6, 12), s.Radius(theme.RadiusLG), s.Background(s.Palette.SurfaceHover), theme.TextSM)
	muted  = s.TextColor(s.Palette.TextMuted)
	// The field is bare inside the frame: 15 on 21, the placeholder's
	// color, no ring of its own (the frame shows the focus).
	field = s.Of(s.MinHeight(0), s.Padding(0), s.BorderWidth(0), s.Radius(0), s.Background(s.Transparent), s.FontSize(15), s.FixedLineHeight(21),
		s.PlaceholderColor(theme.Placeholder), s.Hover(), s.Focused(), s.Disabled(s.Opacity(0.6)))
	editor = s.Of(s.Padding(14, 16, 8, 16))
	footer = s.Of(s.Gap(4), s.Padding(0, 8, 8, 8))
	// meta is what the web's model picker says, as a chip that picks
	// nothing yet.
	meta = s.Of(s.Height(28), s.Gap(6), s.Padding(0, 8), s.MinWidth(0), s.Grow(1), theme.TextSM, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(0.8)))
	// The send and stop buttons are round, size-8.
	round = s.Of(s.Width(32), s.Height(32), s.Radius(16), s.Padding(0), s.BorderWidth(0), s.Cursor(s.CursorPointer))
	send  = s.Of(round, s.Background(theme.ClayEmphasized), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(theme.Clay)), s.Pressed(s.Background(theme.Clay)),
		s.Disabled(s.Background(s.LightDark(s.Hex("#2563eb66"), s.Hex("#eceef21a"))), s.TextColor(s.LightDark(s.Hex("#ffffff"), s.Hex("#eceef266"))), s.Cursor(s.CursorDefault)))
	stop = s.Of(round, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))))
)

// drafts are the unsent texts, one per session of each model's window,
// kept while the window lives.
var drafts = map[draftOf]*ui.Signal[string]{}

type draftOf struct {
	m   *state.App
	key state.SessionKey
}

// View makes the composer of a session.
func View(m *state.App, act state.Actions, key state.SessionKey) {
	c := ui.Current()
	size := c.Size()
	touch := ui.NewSignal(false)
	// narrow says that Enter breaks the line: a narrow window, or a finger used last.
	narrow := func() bool { return size.Peek().Width < screen.WideMin || touch.Peek() }
	gutter := func() s.Edges {
		if size.Get().Width >= theme.LaneBreak {
			return s.Pad(0, theme.LaneWide, 10, theme.LaneWide)
		}
		return s.Pad(0, theme.LaneNarrow, 10, theme.LaneNarrow)
	}
	draft, ok := drafts[draftOf{m, key}]
	if !ok {
		draft = ui.NewSignal("")
		drafts[draftOf{m, key}] = draft
	}
	// The session may be gone while its key is shown, deleted from another
	// client, or not have arrived yet.
	session := ui.NewMemo(func() *state.Session { return m.Session(key) })
	ui.DynamicOn(session.Get, func(se *state.Session) {
		if se == nil {
			return
		}
		ui.Column().Style(lane, s.Padding(gutter)).Children(func() {
			panelFor(se, draft, narrow, act).ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputPointerDown {
					touch.Set(ev.Pointer == ui.PointerTouch)
				}
			})
		})
	})
}

func panelFor(se *state.Session, draft *ui.Signal[string], narrow func() bool, act state.Actions) ui.Element {
	info := se.Info
	running := ui.NewMemo(func() bool { return info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING })
	// reason is why the session takes no message, empty when it does.
	reason := ui.NewMemo(func() string {
		i := info.Get()
		switch {
		case i.GetArchiveTime() != nil:
			return "会话已归档，不能发送消息"
		case i.GetReadOnly():
			return "只读会话，不能发送消息"
		}
		return ""
	})
	empty := func() bool { return strings.TrimSpace(draft.Get()) == "" }
	// send sends the text if anything but space is in it.
	sendText := func(text string) {
		if text = strings.TrimSpace(text); text != "" {
			act.Send(se.Key, text)
		}
	}
	var area ui.Element
	root := ui.Column().Style(column)
	root.Children(func() {
		ui.Show(func() bool { return len(info.Get().GetQueuedMessages()) > 0 }, func() {
			ui.Column().Style(queue).Label("排队的消息").Children(func() {
				ui.For(func() []*nodev1.QueuedMessage { return info.Get().GetQueuedMessages() },
					func(q *nodev1.QueuedMessage) string { return q.GetId() },
					func(q *nodev1.QueuedMessage) {
						ui.Row().Style(queued).Children(func() {
							icon.Of(icon.Clock, 14).Style(muted)
							ui.Text("排队中").Style(theme.TextXS, muted, s.NoShrink(true))
							ui.Text(q.GetText()).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
						})
					})
			})
		})
		ui.Column().Style(theme.ComposerBox).Children(func() {
			ui.Column().Style(editor).Children(func() {
				f := ui.TextArea(draft).Lines(minLines, maxLines).
					Placeholder(func() string {
						if r := reason.Get(); r != "" {
							return r
						}
						if running.Get() {
							return "继续输入（回车排队）"
						}
						return "继续对话"
					}).
					OnTextKey(func(k ui.TextKey) bool {
						// Enter during composition never gets here: the input method owns it.
						if k.Key != ui.KeyEnter || k.Mods != 0 || narrow() {
							return false
						}
						sendText(k.Text())
						k.SetText("")
						return true
					})
				f.Style(field).Disabled(func() bool { return reason.Get() != "" }).FocusRing(false).Ref(&area).Label("消息")
			})
			if !narrow() {
				area.Focus()
			}
			ui.Row().Style(footer).Children(func() {
				ui.Row().Style(meta).Children(func() {
					icon.Agent(info.Peek().GetAgent(), 16)
					ui.Text(func() string { return describe(info.Get()) }).Style(s.SingleLine(true), s.MinWidth(0))
				})
				// Stop while the agent works and nothing is typed, send otherwise.
				ui.Show(func() bool { return running.Get() && empty() }, func() {
					ui.Button("").Label("停止").Style(stop).OnClick(func() { act.Interrupt(se.Key) }).
						Children(func() { icon.Of(icon.Stop, 8) })
				}, func() {
					ui.Button("").Label("发送").Style(send).
						Disabled(func() bool { return reason.Get() != "" || empty() }).
						OnClick(func() {
							sendText(draft.Peek())
							draft.Set("")
							if !narrow() {
								area.Focus()
							}
						}).
						Children(func() { icon.Of(icon.Send, 14) })
				})
			})
		})
	})
	return root
}

// describe says how the session runs: agent · model · mode, as far as known.
func describe(i *nodev1.Session) string {
	model := i.GetResolvedModel()
	if model == "" {
		model = i.GetModel()
	}
	var parts []string
	for _, p := range []string{i.GetAgent(), model, i.GetMode()} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}
