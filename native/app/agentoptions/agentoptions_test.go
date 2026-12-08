package agentoptions

import (
	"maps"
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The catalogs are the parts of web/src/lib/__fixtures__/agents.ts that
// agentOptions.test.ts reads.

func effort(id, def string, levels ...string) *nodev1.AgentOption {
	o := &nodev1.AgentOption{Id: id, Role: nodev1.OptionRole_OPTION_ROLE_REASONING, DefaultValue: def}
	for _, l := range levels {
		o.Choices = append(o.Choices, &nodev1.OptionChoice{Id: l})
	}
	if def == "default" {
		o.Choices = append(o.Choices, &nodev1.OptionChoice{Id: "default"})
	}
	return o
}

var (
	claudeLevels = []string{"low", "medium", "high", "xhigh", "max"}
	fast         = &nodev1.AgentOption{Id: "fast", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: "false"}
	ultracode    = &nodev1.AgentOption{Id: "ultracode", DefaultValue: "false"}
	thinking     = &nodev1.AgentOption{Id: "thinking", Role: nodev1.OptionRole_OPTION_ROLE_THINKING, DefaultValue: "true"}
	claude       = &nodev1.Agent{Id: "claude", Models: []*nodev1.AgentModel{
		{Id: "default", Title: "Default · Opus 5.5", Options: []*nodev1.AgentOption{effort("effort", "xhigh", claudeLevels...), ultracode, fast}},
		{Id: "claude-opus-5-5[1m]", Title: "Opus 5.5", Options: []*nodev1.AgentOption{effort("effort", "xhigh", claudeLevels...), ultracode, fast}},
		{Id: "claude-opus-5[1m]", Title: "Opus 5", Options: []*nodev1.AgentOption{effort("effort", "default", claudeLevels...), ultracode, fast, thinking}},
		{Id: "claude-sonnet-5-5[1m]", Title: "Sonnet 5.5", Options: []*nodev1.AgentOption{effort("effort", "default", claudeLevels...), ultracode}},
		{Id: "claude-haiku-4-5-20251001", Title: "Haiku 4.5", Options: []*nodev1.AgentOption{thinking}},
	}}
	codexSpeed = &nodev1.AgentOption{Id: "serviceTier", Role: nodev1.OptionRole_OPTION_ROLE_SPEED, DefaultValue: "priority", Choices: []*nodev1.OptionChoice{{Id: "default"}, {Id: "priority"}}}
	codex      = &nodev1.Agent{Id: "codex", Models: []*nodev1.AgentModel{
		{Id: "gpt-5.5", Options: []*nodev1.AgentOption{effort("reasoningEffort", "medium", "low", "medium", "high", "xhigh"), codexSpeed}},
		{Id: "gpt-6-sol", Options: []*nodev1.AgentOption{effort("reasoningEffort", "medium", "low", "medium", "high", "xhigh", "ultra"), codexSpeed}},
	}}
	opencode = &nodev1.Agent{Id: "opencode"}
)

func reasoningOf(a *nodev1.Agent, model string) *nodev1.AgentOption {
	return LayoutOf(OptionsOf(a, model)).Reasoning
}

func speedOf(a *nodev1.Agent, model string) *nodev1.AgentOption {
	return LayoutOf(OptionsOf(a, model)).Speed
}

func ids(os []*nodev1.AgentOption) []string {
	var out []string
	for _, o := range os {
		out = append(out, o.GetId())
	}
	return out
}

func equal(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestReadsAValueOrFallsBackToTheDefault is "reads a value or falls back to
// the option's default".
func TestReadsAValueOrFallsBackToTheDefault(t *testing.T) {
	e := reasoningOf(claude, "claude-opus-5-5[1m]")
	if got := ValueOf(e, nil); got != "xhigh" {
		t.Errorf("default = %q", got)
	}
	if got := ValueOf(e, map[string]string{"effort": "low"}); got != "low" {
		t.Errorf("set = %q", got)
	}
}

// TestPruneKeepsValuesTheNewModelStillAccepts is "keeps values the new model
// still accepts and drops the rest".
func TestPruneKeepsValuesTheNewModelStillAccepts(t *testing.T) {
	values := map[string]string{"effort": "high", "fast": "true", "ultracode": "true"}
	equal(t, Prune(claude, "claude-sonnet-5-5[1m]", values), map[string]string{"effort": "high", "ultracode": "true"})
	equal(t, Prune(claude, "claude-haiku-4-5-20251001", values), map[string]string{})
}

// TestPruneDropsValuesThatAreNotOneOfTheChoices is "drops values that are not
// one of the option's choices".
func TestPruneDropsValuesThatAreNotOneOfTheChoices(t *testing.T) {
	equal(t, Prune(codex, "gpt-5.5", map[string]string{"reasoningEffort": "ultra", "serviceTier": "priority"}), map[string]string{"serviceTier": "priority"})
	equal(t, Prune(claude, "claude-opus-5[1m]", map[string]string{"thinking": "maybe", "fast": "false"}), map[string]string{"fast": "false"})
}

// TestChangesSendsChangedKeysAndClearsDroppedOnes is "sends changed keys and
// clears dropped ones".
func TestChangesSendsChangedKeysAndClearsDroppedOnes(t *testing.T) {
	equal(t, Changes(map[string]string{"effort": "high", "fast": "true"}, map[string]string{"effort": "max"}), map[string]string{"effort": "max", "fast": ""})
	equal(t, Changes(map[string]string{"effort": "high"}, map[string]string{"effort": "high"}), map[string]string{})
}

// TestShortModelTitle is "shortens model titles".
func TestShortModelTitle(t *testing.T) {
	for _, c := range []struct {
		m    *nodev1.AgentModel
		want string
	}{
		{ModelOf(claude, "default"), "Default · Opus 5.5"},
		{&nodev1.AgentModel{Id: "claude-opus-5-5[1m]", Title: "Claude Opus 5.5"}, "Opus 5.5"},
		{&nodev1.AgentModel{Id: "gpt-5.5"}, "gpt-5.5"},
	} {
		if got := ShortModelTitle(c.m); got != c.want {
			t.Errorf("ShortModelTitle(%q) = %q, want %q", c.m.GetTitle(), got, c.want)
		}
	}
}

// TestFindsReasoningAndSpeedByRole is "finds reasoning and speed by role".
func TestFindsReasoningAndSpeedByRole(t *testing.T) {
	if got := reasoningOf(codex, "gpt-6-sol").GetId(); got != "reasoningEffort" {
		t.Errorf("reasoning = %q", got)
	}
	if got := speedOf(codex, "gpt-6-sol").GetDefaultValue(); got != "priority" {
		t.Errorf("speed default = %q", got)
	}
	if speedOf(claude, "claude-sonnet-5-5[1m]") != nil {
		t.Error("sonnet has a speed option")
	}
	if got := OptionsOf(opencode, "unknown"); len(got) != 0 {
		t.Errorf("options of an unknown model = %v", got)
	}
}

// TestLaysOptionsOutByRoleAndKind is "lays options out by role and kind".
func TestLaysOptionsOutByRoleAndKind(t *testing.T) {
	l := LayoutOf(OptionsOf(claude, "claude-opus-5[1m]"))
	if l.Reasoning.GetId() != "effort" || l.Speed.GetId() != "fast" {
		t.Errorf("reasoning %q, speed %q", l.Reasoning.GetId(), l.Speed.GetId())
	}
	if got := ids(l.Toggles); !slices.Equal(got, []string{"ultracode"}) {
		t.Errorf("toggles = %v", got)
	}
	if got := ids(l.Switches); !slices.Equal(got, []string{"thinking"}) {
		t.Errorf("switches = %v", got)
	}
	if len(l.Menus) != 0 {
		t.Errorf("menus = %v", ids(l.Menus))
	}
}
