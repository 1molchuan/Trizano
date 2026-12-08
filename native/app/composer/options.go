package composer

import (
	"maps"
	"regexp"
	"slices"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What an agent offers a session besides model and mode, read only by
// AgentOption.role and whether an option has choices, as
// web/src/lib/agentOptions.ts reads it.

// Choice is the agent, model and options the model picker shows and picks
// (ModelChoice).
type Choice struct {
	Agent, Model string
	Options      map[string]string
}

func (c Choice) equal(o Choice) bool {
	return c.Agent == o.Agent && c.Model == o.Model && maps.Equal(c.Options, o.Options)
}

func modelOf(a *nodev1.Agent, id string) *nodev1.AgentModel {
	if i := slices.IndexFunc(a.GetModels(), func(m *nodev1.AgentModel) bool { return m.GetId() == id }); i >= 0 {
		return a.GetModels()[i]
	}
	return nil
}

// optionsOf is the model's options, then the agent's own.
func optionsOf(a *nodev1.Agent, model string) []*nodev1.AgentOption {
	return append(slices.Clone(modelOf(a, model).GetOptions()), a.GetOptions()...)
}

func valueOf(o *nodev1.AgentOption, values map[string]string) string {
	if v, ok := values[o.GetId()]; ok {
		return v
	}
	return o.GetDefaultValue()
}

func isBoolean(o *nodev1.AgentOption) bool { return len(o.GetChoices()) == 0 }

func accepts(o *nodev1.AgentOption, v string) bool {
	if isBoolean(o) {
		return v == "true" || v == "false"
	}
	return slices.ContainsFunc(o.GetChoices(), func(c *nodev1.OptionChoice) bool { return c.GetId() == v })
}

// pruneOptions keeps the values the model still offers, as the node does
// when the model changes.
func pruneOptions(a *nodev1.Agent, model string, values map[string]string) map[string]string {
	options := optionsOf(a, model)
	out := map[string]string{}
	for id, v := range values {
		if slices.ContainsFunc(options, func(o *nodev1.AgentOption) bool { return o.GetId() == id && accepts(o, v) }) {
			out[id] = v
		}
	}
	return out
}

// optionChanges is what UpdateSession.options carries to turn prev into
// next: a key dropped clears to "".
func optionChanges(prev, next map[string]string) map[string]string {
	out := map[string]string{}
	for id, v := range next {
		if pv, ok := prev[id]; !ok || pv != v {
			out[id] = v
		}
	}
	for id := range prev {
		if _, ok := next[id]; !ok {
			out[id] = ""
		}
	}
	return out
}

// claudePrefix is what shortModelTitle drops.
var claudePrefix = regexp.MustCompile(`^Claude\s+`)

// shortModelTitle is "Opus 5.5" of "Claude Opus 5.5"; "Default · Opus 5.5"
// stays.
func shortModelTitle(m *nodev1.AgentModel) string {
	t := m.GetTitle()
	if t == "" {
		t = m.GetId()
	}
	return claudePrefix.ReplaceAllString(t, "")
}

func choiceTitle(o *nodev1.AgentOption, v string) string {
	if i := slices.IndexFunc(o.GetChoices(), func(c *nodev1.OptionChoice) bool { return c.GetId() == v }); i >= 0 {
		return o.GetChoices()[i].GetTitle()
	}
	return v
}

// isFast says a speed option is switched on, or set to any tier but
// "default".
func isFast(o *nodev1.AgentOption, v string) bool {
	if isBoolean(o) {
		return v == "true"
	}
	return v != "default"
}

// layout is where the picker shows each option of a model (OptionLayout).
type layout struct {
	// reasoning is the effort column's, speed the footer's segmented control.
	reasoning, speed *nodev1.AgentOption
	// menus are the other selects, under the levels; toggles the other
	// switches, as the footer's toggles; switches thinking on or off.
	menus, toggles, switches []*nodev1.AgentOption
}

func layoutOf(options []*nodev1.AgentOption) layout {
	var l layout
	for _, o := range options {
		switch role := o.GetRole(); {
		case role == nodev1.OptionRole_OPTION_ROLE_REASONING && l.reasoning == nil:
			l.reasoning = o
		case role == nodev1.OptionRole_OPTION_ROLE_SPEED && l.speed == nil:
			l.speed = o
		case !isBoolean(o):
			l.menus = append(l.menus, o)
		case role == nodev1.OptionRole_OPTION_ROLE_THINKING:
			l.switches = append(l.switches, o)
		default:
			l.toggles = append(l.toggles, o)
		}
	}
	return l
}

// choose is a model picked: of the same agent it keeps the options it
// still offers; another agent's starts from its defaults.
func choose(v Choice, a *nodev1.Agent, model string) Choice {
	if a.GetId() != v.Agent {
		return Choice{Agent: a.GetId(), Model: model, Options: map[string]string{}}
	}
	return Choice{Agent: a.GetId(), Model: model, Options: pruneOptions(a, model, v.Options)}
}

// with is the choice with an option set.
func (c Choice) with(id, v string) Choice {
	opts := maps.Clone(c.Options)
	if opts == nil {
		opts = map[string]string{}
	}
	opts[id] = v
	c.Options = opts
	return c
}
