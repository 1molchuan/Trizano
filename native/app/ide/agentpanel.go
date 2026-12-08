package ide

import (
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// discussionAgent is the agent id of the discussion rooms' sessions
// (DISCUSSION_AGENT_ID).
const discussionAgent = "discussion"

// WorkspaceSessions are the workspace's listed sessions, the most recently
// active first; delegated children stay out.
func WorkspaceSessions(sessions []*state.Session, workspace string) []*state.Session {
	var infos []*nodev1.Session
	by := map[*nodev1.Session]*state.Session{}
	for _, se := range sessions {
		if i := se.Info.Peek(); model.Listed(i) && i.GetWorkspace() == workspace && i.GetParent() == nil {
			infos = append(infos, i)
			by[i] = se
		}
	}
	var out []*state.Session
	for _, i := range model.SortSessions(infos, settings.SortActivity) {
		out = append(out, by[i])
	}
	return out
}

// NewChatChoice is what a new conversation starts with: the agent, model and
// options of the latest of the sessions that is no discussion, as far as the
// agents still offer them; with none, the node's new-session choices.
func NewChatChoice(sessions []*state.Session, prefs *settings.NewSessionPrefs, agents []*nodev1.Agent) *settings.NewSessionPrefs {
	for _, se := range sessions {
		if i := se.Info.Peek(); i.GetAgent() != discussionAgent {
			return settings.Resolve(&settings.NewSessionPrefs{Agent: i.GetAgent(), Model: i.GetModel(), Mode: i.GetMode(), Plan: i.GetPlan(), Options: i.GetOptions()}, agents)
		}
	}
	return settings.Resolve(prefs, agents)
}
