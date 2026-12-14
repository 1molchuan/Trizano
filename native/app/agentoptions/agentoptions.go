// Package agentoptions is what an agent offers a session besides model and
// mode, read only by AgentOption.role and whether an option has choices (no
// agent-specific code): the port of web/src/lib/agentOptions.ts. It knows
// nothing of any view, so the pickers, the settings and the discussion room
// share it.
package agentoptions

import (
	"regexp"
	"slices"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// ModelOf is the agent's model of that id, nil when it has none.
func ModelOf(a *nodev1.Agent, id string) *nodev1.AgentModel {
	if i := slices.IndexFunc(a.GetModels(), func(m *nodev1.AgentModel) bool { return m.GetId() == id }); i >= 0 {
		return a.GetModels()[i]
	}
	return nil
}

// OptionsOf is the model's options, then the agent's own.
func OptionsOf(a *nodev1.Agent, model string) []*nodev1.AgentOption {
	return append(slices.Clone(ModelOf(a, model).GetOptions()), a.GetOptions()...)
}

// ValueOf is the option's value in values, or its default.
func ValueOf(o *nodev1.AgentOption, values map[string]string) string {
	if v, ok := values[o.GetId()]; ok {
		return v
	}
	return o.GetDefaultValue()
}

// IsBoolean says an option is a switch: it has no choices.
func IsBoolean(o *nodev1.AgentOption) bool { return len(o.GetChoices()) == 0 }

// Accepts says v is a value of the option: "true" or "false" for a switch,
// one of the choices for another.
func Accepts(o *nodev1.AgentOption, v string) bool {
	if IsBoolean(o) {
		return v == "true" || v == "false"
	}
	return slices.ContainsFunc(o.GetChoices(), func(c *nodev1.OptionChoice) bool { return c.GetId() == v })
}

// Prune keeps the values the model still offers, as the node does when the
// model changes.
func Prune(a *nodev1.Agent, model string, values map[string]string) map[string]string {
	options := OptionsOf(a, model)
	out := map[string]string{}
	for id, v := range values {
		if slices.ContainsFunc(options, func(o *nodev1.AgentOption) bool { return o.GetId() == id && Accepts(o, v) }) {
			out[id] = v
		}
	}
	return out
}

// Changes is what UpdateSession.options carries to turn prev into next: a
// key dropped clears to "".
func Changes(prev, next map[string]string) map[string]string {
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

// claudePrefix is what ShortModelTitle drops.
var claudePrefix = regexp.MustCompile(`^Claude\s+`)

// ShortModelTitle is "Opus 5.5" of "Claude Opus 5.5"; "Default · Opus 5.5"
// stays.
func ShortModelTitle(m *nodev1.AgentModel) string {
	t := m.GetTitle()
	if t == "" {
		t = m.GetId()
	}
	return claudePrefix.ReplaceAllString(t, "")
}

// ChoiceLabel keeps choices visible when an older node forwards a new
// effort without a title. The ID is still the value sent to the node.
func ChoiceLabel(c *nodev1.OptionChoice) string {
	if title := c.GetTitle(); strings.TrimSpace(title) != "" {
		return title
	}
	if c.GetId() == "persistent" {
		return "Persistent"
	}
	return c.GetId()
}

// ChoiceTitle uses the same label as the picker, falling back to v when
// the current catalog no longer contains the choice.
func ChoiceTitle(o *nodev1.AgentOption, v string) string {
	if i := slices.IndexFunc(o.GetChoices(), func(c *nodev1.OptionChoice) bool { return c.GetId() == v }); i >= 0 {
		return ChoiceLabel(o.GetChoices()[i])
	}
	return v
}

// ValueTitle is a value as shown: 开 or 关 for a switch, the choice's title
// for another.
func ValueTitle(o *nodev1.AgentOption, v string) string {
	if IsBoolean(o) {
		if v == "true" {
			return "开"
		}
		return "关"
	}
	return ChoiceTitle(o, v)
}

// IsFast says a speed option is switched on, or set to any tier but
// "default".
func IsFast(o *nodev1.AgentOption, v string) bool {
	if IsBoolean(o) {
		return v == "true"
	}
	return v != "default"
}

// Layout is where the picker shows each option of a model (OptionLayout).
type Layout struct {
	// Reasoning is the effort column's, Speed the footer's segmented control.
	Reasoning, Speed *nodev1.AgentOption
	// Menus are the other selects, under the levels; Toggles the other
	// switches, as the footer's toggles; Switches thinking on or off.
	Menus, Toggles, Switches []*nodev1.AgentOption
}

// LayoutOf lays the options out by role and kind.
func LayoutOf(options []*nodev1.AgentOption) Layout {
	var l Layout
	for _, o := range options {
		switch role := o.GetRole(); {
		case role == nodev1.OptionRole_OPTION_ROLE_REASONING && l.Reasoning == nil:
			l.Reasoning = o
		case role == nodev1.OptionRole_OPTION_ROLE_SPEED && l.Speed == nil:
			l.Speed = o
		case !IsBoolean(o):
			l.Menus = append(l.Menus, o)
		case role == nodev1.OptionRole_OPTION_ROLE_THINKING:
			l.Switches = append(l.Switches, o)
		default:
			l.Toggles = append(l.Toggles, o)
		}
	}
	return l
}
