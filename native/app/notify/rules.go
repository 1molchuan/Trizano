package notify

import (
	"time"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Kind is what a session's change tells the person; "" is nothing.
type Kind string

const (
	Input     Kind = "input"
	Completed Kind = "completed"
	Failed    Kind = "failed"
)

// Snapshot is the sessions of every node, by node id and session name.
type Snapshot map[string]map[string]*nodev1.Session

// IsDelegated reports whether a parent agent delegated the session rather
// than the user starting it.
func IsDelegated(se *nodev1.Session) bool { return se.GetParent().GetSession() != "" }

// HasActiveParent reports whether a delegated session has a live,
// non-archived, non-failed parent session managing it.
func HasActiveParent(node string, se *nodev1.Session, all Snapshot) bool {
	if !IsDelegated(se) {
		return false
	}
	parentNode := se.GetParent().GetNodeId()
	if parentNode == "" {
		parentNode = node
	}
	parent := all[parentNode][se.GetParent().GetSession()]
	return parent != nil && parent.GetArchiveTime() == nil && parent.GetState() != nodev1.SessionState_SESSION_STATE_FAILED
}

// CountWaiting counts the sessions waiting for the user's own decision,
// leaving out archived sessions and delegated children whose parent session
// is still active.
func CountWaiting(all Snapshot) int {
	n := 0
	for node, sessions := range all {
		for _, se := range sessions {
			if se.GetAttention() && se.GetArchiveTime() == nil && !HasActiveParent(node, se, all) {
				n++
			}
		}
	}
	return n
}

// NoticeOf is the notice a session's change from prev to next is worth;
// archived sessions say nothing, and delegated children waiting for their
// parent's approval stay quiet.
func NoticeOf(prev, next *nodev1.Session) Kind {
	if prev == nil || next.GetArchiveTime() != nil {
		return ""
	}
	switch {
	case next.GetAttention() && !prev.GetAttention() && !IsDelegated(next):
		return Input
	case next.GetState() == nodev1.SessionState_SESSION_STATE_FAILED && prev.GetState() != nodev1.SessionState_SESSION_STATE_FAILED:
		return Failed
	case prev.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING && next.GetState() == nodev1.SessionState_SESSION_STATE_IDLE:
		return Completed
	}
	return ""
}

// pendingPrompt is the last prompt of the items still waiting for an answer.
func pendingPrompt(items []*state.Item) *nodev1.Prompt {
	for i := len(items) - 1; i >= 0; i-- {
		if p := items[i].Value.Peek().GetPrompt(); p.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
			return p
		}
	}
	return nil
}

// Text is the notice's headline; once the timeline is loaded it tells
// questions, plans and tool approvals apart.
func Text(kind Kind, se *nodev1.Session, items []*state.Item) string {
	switch kind {
	case Completed:
		return se.GetTitle() + " 已完成"
	case Failed:
		return se.GetTitle() + " 失败了"
	}
	switch pendingPrompt(items).GetKind() {
	case nodev1.PromptKind_PROMPT_KIND_QUESTION:
		return se.GetTitle() + " 有问题要问你"
	case nodev1.PromptKind_PROMPT_KIND_PLAN:
		return se.GetTitle() + " 提出了计划，等你确认"
	}
	return se.GetTitle() + " 需要权限确认"
}

// Body is the detail line of a notification: the pending prompt's title or
// the failure's message when there is one, else where the session is.
func Body(kind Kind, se *nodev1.Session, items []*state.Item, location string) string {
	if kind == Failed {
		if se.GetError() != "" {
			return se.GetError()
		}
		return location
	}
	if kind == Input {
		prompt := pendingPrompt(items)
		detail := prompt.GetTitle()
		if prompt.GetKind() == nodev1.PromptKind_PROMPT_KIND_QUESTION {
			if q := prompt.GetQuestions(); len(q) > 0 && q[0].GetQuestion() != "" {
				detail = q[0].GetQuestion()
			}
		}
		if detail != "" {
			return detail + " · " + location
		}
	}
	return location
}

// Delivery is the mode, the window and the permission a notice goes out under.
type Delivery struct {
	// Visible is that the window shows; Focused, that it has the keyboard.
	Visible, Focused bool
	// OnScreen is that the session is the one the window shows.
	OnScreen bool
	// Mode is the device setting "notifications": off, system, sound or both.
	Mode string
	// InApp is the device setting "inAppNotifications".
	InApp bool
	// Permission is the system's: "granted", "denied" or "default".
	Permission string
}

// Where is the exits a notice goes out by.
type Where struct{ System, Sound, Toast bool }

// WhereTo says where a notice goes: a system notification while the window
// is hidden or unfocused, a toast in a window in front that shows another
// session, a sound unless the person is looking at the session.
func WhereTo(d Delivery) Where {
	front := d.Visible && d.Focused
	return Where{
		System: !front && (d.Mode == "system" || d.Mode == "both") && d.Permission == "granted",
		Sound:  !(front && d.OnScreen) && (d.Mode == "sound" || d.Mode == "both"),
		Toast:  front && !d.OnScreen && d.InApp,
	}
}

// interruptTTL is how long a stop here explains the turn ending: a stop the
// session never answered says nothing of later turns.
const interruptTTL = 15 * time.Second

// interrupted is when this window interrupted each session: their turn
// ending is no news. Main thread only.
var interrupted = map[state.SessionKey]time.Time{}

// now is the clock of the stops, which tests set.
var now = time.Now

// MarkInterrupted tells that the person stopped the session's turn here;
// its going idle soon after notifies nothing. Call it on the main thread.
func MarkInterrupted(key state.SessionKey) {
	for k, at := range interrupted {
		if now().Sub(at) >= interruptTTL {
			delete(interrupted, k)
		}
	}
	interrupted[key] = now()
}

// takeInterrupted reports whether the session's turn ended because this
// window stopped it lately; it answers once per stop.
func takeInterrupted(key state.SessionKey) bool {
	at, ok := interrupted[key]
	delete(interrupted, key)
	return ok && now().Sub(at) < interruptTTL
}

// ResetInterrupted forgets the stops, as a device signs out.
func ResetInterrupted() { clear(interrupted) }
