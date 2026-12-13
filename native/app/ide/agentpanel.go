package ide

import (
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// discussionAgent is the agent id of the discussion rooms' sessions
// (DISCUSSION_AGENT_ID).
const discussionAgent = "discussion"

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
