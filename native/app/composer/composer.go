// Package composer is where the user writes to the open session.
package composer

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// One line when empty keeps the timeline tall; 8 lines is about a third of
	// a laptop window, past which a longer draft scrolls inside the field.
	minLines, maxLines = 1, 8
	// Below this width (a phone, a narrow split) there is rarely a hardware
	// keyboard, so Enter breaks the line and the button sends.
	narrowWidth = 600
)

var (
	panel  = s.Of(s.Padding(8, 12), s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	muted  = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	queued = s.Of(muted, s.SingleLine(true), s.Padding(0, 4))
	bar    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
)

// View makes the composer of the open session.
func View(m *state.App, act state.Actions) {
	c := ui.Current()
	size := c.Size()
	// drafts are the unsent texts, one per session, kept while the window lives.
	drafts := map[state.SessionKey]*ui.Signal[string]{}
	touch := ui.NewSignal(false)
	// narrow says that Enter breaks the line: a narrow window, or a finger used last.
	narrow := func() bool { return size.Peek().Width < narrowWidth || touch.Peek() }
	session := ui.NewMemo(func() *state.Session {
		key := m.Open.Get()
		for _, n := range m.Nodes.Get() {
			if n.ID != key.Node {
				continue
			}
			for _, se := range n.Sessions.Get() {
				if se.Key == key {
					return se
				}
			}
		}
		return nil
	})
	ui.DynamicOn(session.Get, func(se *state.Session) {
		if se == nil {
			return
		}
		draft, ok := drafts[se.Key]
		if !ok {
			draft = ui.NewSignal("")
			drafts[se.Key] = draft
		}
		panelFor(se, draft, narrow, act).ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputPointerDown {
				touch.Set(ev.Pointer == ui.PointerTouch)
			}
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
	// send sends the text if anything but space is in it.
	send := func(text string) {
		if text = strings.TrimSpace(text); text != "" {
			act.Send(se.Key, text)
		}
	}
	var area ui.Element
	root := ui.Column().Style(panel)
	root.Children(func() {
		ui.Show(func() bool { return len(info.Get().GetQueuedMessages()) > 0 }, func() {
			ui.For(func() []*nodev1.QueuedMessage { return info.Get().GetQueuedMessages() },
				func(q *nodev1.QueuedMessage) string { return q.GetId() },
				func(q *nodev1.QueuedMessage) { ui.Text("排队中：" + q.GetText()).Style(queued) })
		})
		field := ui.TextArea(draft).Lines(minLines, maxLines).
			Placeholder(func() string {
				if r := reason.Get(); r != "" {
					return r
				}
				return "给 " + info.Get().GetAgent() + " 发消息…"
			}).
			OnTextKey(func(k ui.TextKey) bool {
				// Enter during composition never gets here: the input method owns it.
				if k.Key != ui.KeyEnter || k.Mods != 0 || narrow() {
					return false
				}
				send(k.Text())
				k.SetText("")
				return true
			})
		// MinHeight 0 lets an empty field be one line; the theme's 80 DIPs would make it three.
		field.Style(s.MinHeight(0)).Disabled(func() bool { return reason.Get() != "" }).Ref(&area).Label("消息")
		if !narrow() {
			area.Focus()
		}
		ui.Row().Style(bar).Children(func() {
			ui.Text(func() string { return meta(info.Get()) }).Style(muted, s.Grow(1), s.SingleLine(true))
			ui.Show(running, func() {
				ui.Button("停止").OnClick(func() { act.Interrupt(se.Key) })
			})
			ui.PrimaryButton("发送").
				Disabled(func() bool { return reason.Get() != "" || strings.TrimSpace(draft.Get()) == "" }).
				OnClick(func() {
					send(draft.Peek())
					draft.Set("")
					if !narrow() {
						area.Focus()
					}
				})
		})
	})
	return root
}

// meta describes how the session runs: agent · model · mode, as far as known.
func meta(i *nodev1.Session) string {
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
