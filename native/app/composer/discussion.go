package composer

import (
	"context"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What a discussion room's composer holds in its footer in place of the
// pickers of an agent: the room's mode and its people, and the button that
// asks for the summary at once.

var (
	// The capsule: rounded-full border border-clay/30 bg-clay/10 px-2.5
	// py-0.5 text-[11px] text-clay, gap-1.5.
	roomPill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(2, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(theme.Clay.Alpha(0.3)),
		s.Background(theme.Clay.Alpha(0.1)), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(theme.Clay), s.NoShrink(true))
	// The button: an outline chip in the clay.
	summarize = s.Of(theme.Outline, s.Height(24), s.Padding(0, 8), s.Gap(4), theme.TextXS, s.BorderColor(theme.Clay.Alpha(0.35)), s.TextColor(theme.Clay), s.NoShrink(true),
		s.Hover(s.Background(theme.Clay.Alpha(0.1))))
)

// DiscussionPill is the capsule that tells a room's mode and size, shown
// while text gives it words.
func DiscussionPill(text func() string) {
	ui.Show(func() bool { return text() != "" }, func() {
		ui.Row().Style(roomPill).Children(func() {
			icon.Of(icon.Users, 12)
			ui.Text(text)
		})
	})
}

// discussionFooter is the pill of a room, and "立即总结", which sends the
// room /summarize: steering the turn that runs, or starting one.
func discussionFooter(m *state.App, act state.Actions, se *state.Session) {
	c, scope := ui.Current(), act.Scope()
	summarizing := ui.NewSignal(false)
	hasEntries := ui.NewMemo(func() bool {
		return slices.ContainsFunc(m.Timeline(se.Key).Items.Get(), func(it *state.Item) bool { return it.Value.Peek().GetDiscussion() != nil })
	})
	running := func() bool { return se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING }
	DiscussionPill(func() string {
		d := se.Info.Get().GetDiscussion()
		return fmt.Sprintf("%s · %d 人", d.GetModeSnapshot().GetTitle(), len(d.GetParticipants()))
	})
	words := func() string {
		if summarizing.Get() {
			return "正在触发总结…"
		}
		return "立即总结"
	}
	ui.Button("").Label(words).Style(summarize).Disabled(func() bool { return summarizing.Get() || !running() && !hasEntries.Get() }).OnClick(func() {
		summarizing.Set(true)
		req := &nodev1.SendMessageRequest{Session: "sessions/" + se.Key.Session, Text: "/summarize"}
		if running() {
			req.Mode = nodev1.SendMode_SEND_MODE_STEER
		}
		scope.Do(func(ctx context.Context) error {
			_, err := act.Node(se.Key.Node).Sessions.SendMessage(ctx, req)
			return err
		}, func(err error) {
			summarizing.Set(false)
			if err != nil {
				toast.Show(c, toast.Toast{Title: "发送失败", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	}).Children(func() {
		icon.Of(icon.Sparkles, 12)
		ui.Text(words)
	})
}
