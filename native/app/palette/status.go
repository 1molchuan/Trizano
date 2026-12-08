package palette

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// statusOf is what a session needs from the person, as the web's
// useSessionStatus tells: an answer, patience, a look at a failure or at
// finished work; 0 for nothing. Read in a binding it follows what it reads.
func statusOf(m *state.App, sn *seen.Seen, se *state.Session) theme.Status {
	info := se.Info.Get()
	switch {
	case info.Attention:
		if parent := info.Parent; parent != nil && parent.Session != "" {
			node := parent.NodeId
			if node == "" {
				node = se.Key.Node
			}
			if p := m.Session(state.KeyOf(node, parent.Session)); p != nil && p.Info.Get().State == nodev1.SessionState_SESSION_STATE_RUNNING {
				return theme.ParentHandling
			}
		}
		return waitingOn(m.Timeline(se.Key).Items.Get())
	case info.State == nodev1.SessionState_SESSION_STATE_RUNNING:
		return theme.Working
	case info.State == nodev1.SessionState_SESSION_STATE_FAILED:
		return theme.Failed
	case sn.Unseen(se):
		return theme.Completed
	}
	return 0
}

// waitingOn is the kind of the prompt a session waits on, once its timeline
// is loaded and tells.
func waitingOn(items []*state.Item) theme.Status {
	for i := len(items) - 1; i >= 0; i-- {
		p := items[i].Value.Get().GetPrompt()
		if p == nil || p.State != nodev1.PromptState_PROMPT_STATE_PENDING {
			continue
		}
		switch p.Kind {
		case nodev1.PromptKind_PROMPT_KIND_PLAN:
			return theme.Plan
		case nodev1.PromptKind_PROMPT_KIND_QUESTION:
			return theme.Question
		}
		return theme.Approval
	}
	return theme.Waiting
}

// pulse is the fade of the dot of work going on, as status-pulse: held, then
// at half, over two seconds.
var pulse = []ui.Keyframe{{Value: 1}, {At: 800 * time.Millisecond, Value: 1}, {At: time.Second, Value: 0.5}, {At: 1800 * time.Millisecond, Value: 0.5}, {At: 2 * time.Second, Value: 1}}

// pill is a state's dot and words, as the web's StatusPill.
func pill(st theme.Status) {
	look := theme.Statuses[st]
	ui.Row().Style(s.Gap(4), s.NoShrink(true), theme.TextXS, s.TextColor(look.Text)).Children(func() {
		dot := ui.Box().Style(theme.Dot, s.Background(look.Dot))
		if look.Pulse {
			dot.Style(ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})))
		}
		ui.Text(look.Label)
	})
}
