package settings

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// NewSessionPrefs is what the last conversation on a node was started with,
// which the next one starts with too: lib/prefs.ts's NewSessionPrefs.
type NewSessionPrefs struct {
	Agent, Model, Mode string
	Plan               bool
	// Options maps an agent option's id to its value.
	Options map[string]string
}

// prefsKey is where the page keeps a node's prefs.
func prefsKey(node string) string { return "trizano:new-session:" + node }

// Prefs follows what a new session on the node starts with: nil until one was
// started there.
func (s *Settings) Prefs(node string) *ui.Signal[*NewSessionPrefs] {
	sig, ok := s.prefs[node]
	if !ok {
		sig = ui.NewSignal(s.readPrefs(node))
		s.prefs[node] = sig
	}
	return sig
}

// readPrefs reads a node's prefs as this version knows them: an object with
// an agent, and the rest as far as it has the right types; an older copy
// without options starts without any.
func (s *Settings) readPrefs(node string) *NewSessionPrefs {
	raw, ok := s.st.Local.Get(prefsKey(node))
	if !ok {
		return nil
	}
	var o map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &o) != nil {
		return nil
	}
	agent, ok := pick[string](o, "agent")
	if !ok {
		return nil
	}
	model, _ := pick[string](o, "model")
	mode, _ := pick[string](o, "mode")
	plan, _ := pick[bool](o, "plan")
	options, _ := pick[map[string]string](o, "options")
	return &NewSessionPrefs{Agent: agent, Model: model, Mode: mode, Plan: plan, Options: options}
}

// pick decodes a field of a stored object, if it has the type asked for.
func pick[T any](o map[string]json.RawMessage, key string) (v T, ok bool) {
	raw, found := o[key]
	return v, found && json.Unmarshal(raw, &v) == nil
}

// SetPrefs remembers what a session on the node was started with.
func (s *Settings) SetPrefs(node string, p *NewSessionPrefs) {
	s.st.Local.Set(prefsKey(node), `{"agent":`+quote(p.Agent)+`,"model":`+quote(p.Model)+`,"mode":`+quote(p.Mode)+
		`,"plan":`+strconv.FormatBool(p.Plan)+`,"options":`+jsonOf(reflect.ValueOf(p.Options))+`}`)
	s.Prefs(node).Set(p)
}

// MoveLocalPrefs moves the prefs of the node on the hub's machine from "local",
// its id before it was named after its host, to its id now.
func (s *Settings) MoveLocalPrefs(node string) {
	raw, ok := s.st.Local.Get(prefsKey("local"))
	if !ok {
		return
	}
	s.st.Local.Remove(prefsKey("local"))
	s.st.Local.Set(prefsKey(node), raw)
	s.Prefs("local").Set(nil)
	s.Prefs(node).Set(s.readPrefs(node))
}

// Resolve is what a new session on a node starts with: the remembered choices
// as far as the agents still offer them, else the first usable agent's
// defaults. It is nil where no agent is usable.
func Resolve(p *NewSessionPrefs, agents []*nodev1.Agent) *NewSessionPrefs {
	var usable []*nodev1.Agent
	for _, a := range agents {
		if a.GetUnavailableReason() == "" {
			usable = append(usable, a)
		}
	}
	if len(usable) == 0 {
		return nil
	}
	agent := usable[0]
	for _, a := range usable {
		if p != nil && a.GetId() == p.Agent {
			agent = a
		}
	}
	var kept *NewSessionPrefs
	if p != nil && p.Agent == agent.GetId() {
		kept = p
	}
	out := &NewSessionPrefs{Agent: agent.GetId(), Model: agent.GetDefaultModel(), Mode: agent.GetDefaultMode(), Options: map[string]string{}}
	if kept == nil {
		return out
	}
	if modelOf(agent, kept.Model) != nil || (agent.GetCustomModels() && kept.Model != "") {
		out.Model = kept.Model
	}
	for _, m := range agent.GetModes() {
		if m.GetId() == kept.Mode {
			out.Mode = kept.Mode
		}
	}
	out.Plan = kept.Plan && agent.GetSupportsPlan()
	out.Options = pruneOptions(agent, out.Model, kept.Options)
	return out
}

func modelOf(a *nodev1.Agent, id string) *nodev1.AgentModel {
	for _, m := range a.GetModels() {
		if m.GetId() == id {
			return m
		}
	}
	return nil
}

// pruneOptions keeps the values the model still offers: those of its options
// and the agent's, a switch taking "true" or "false" and the others one of
// their choices.
func pruneOptions(a *nodev1.Agent, model string, values map[string]string) map[string]string {
	options := append(slices.Clone(modelOf(a, model).GetOptions()), a.GetOptions()...)
	kept := map[string]string{}
	for id, v := range values {
		for _, o := range options {
			if o.GetId() == id && accepts(o, v) {
				kept[id] = v
			}
		}
	}
	return kept
}

func accepts(o *nodev1.AgentOption, v string) bool {
	if len(o.GetChoices()) == 0 {
		return v == "true" || v == "false"
	}
	for _, c := range o.GetChoices() {
		if c.GetId() == v {
			return true
		}
	}
	return false
}
