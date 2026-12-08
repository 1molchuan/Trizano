//go:build !js

package desktop

import (
	"slices"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Summary is what the sessions of every node come to, for a tray: how many
// wait for the person, which, and how many run.
type Summary struct {
	Waiting, Running int
	// Items are the sessions that wait, the latest first.
	Items []Waiting
}

// Waiting is a session that waits for the person.
type Waiting struct {
	Key       state.SessionKey
	Title     string
	NodeTitle string
	Updated   time.Time
}

// Equal says a summary tells the same as another.
func (a Summary) Equal(b Summary) bool {
	return a.Waiting == b.Waiting && a.Running == b.Running && slices.Equal(a.Items, b.Items)
}

// SummaryOf reads the model: archived sessions count for nothing, and nor do
// delegated ones whose parent is still active, as the notifications' count.
// Read it on the main thread.
func SummaryOf(m *state.App) Summary {
	all := notify.Snapshot{}
	titles := map[string]string{}
	for _, nd := range m.Nodes.Get() {
		titles[nd.ID] = nd.Info.Get().GetTitle()
		sessions := map[string]*nodev1.Session{}
		for _, se := range nd.Sessions.Get() {
			info := se.Info.Get()
			sessions[info.GetName()] = info
		}
		all[nd.ID] = sessions
	}
	var sum Summary
	for node, sessions := range all {
		for _, se := range sessions {
			if se.GetArchiveTime() != nil {
				continue
			}
			if se.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
				sum.Running++
			}
			if se.GetAttention() && !notify.HasActiveParent(node, se, all) {
				sum.Items = append(sum.Items, Waiting{Key: state.KeyOf(node, se.GetName()), Title: se.GetTitle(), NodeTitle: titles[node], Updated: se.GetUpdateTime().AsTime()})
			}
		}
	}
	sum.Waiting = len(sum.Items)
	slices.SortFunc(sum.Items, func(a, b Waiting) int {
		if c := b.Updated.Compare(a.Updated); c != 0 {
			return c
		}
		if c := strings.Compare(a.Key.Node, b.Key.Node); c != 0 {
			return c
		}
		return strings.Compare(a.Key.Session, b.Key.Session)
	})
	return sum
}

// SessionOfTag is the session a notification's id names, "<node>/sessions/<id>"
// as package notify makes it.
func SessionOfTag(id string) (state.SessionKey, bool) {
	node, session, ok := strings.Cut(id, "/sessions/")
	return state.SessionKey{Node: node, Session: session}, ok && node != "" && session != ""
}
