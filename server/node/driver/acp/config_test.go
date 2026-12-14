package acp

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

// recorded reads what an agent answered, as saved in testdata.
func recorded(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func recordedSetup(t *testing.T, name string) sessionSetup {
	t.Helper()
	var setup sessionSetup
	if err := json.Unmarshal(recorded(t, name)["session/new"], &setup); err != nil {
		t.Fatal(err)
	}
	return setup
}

func idsOf[T interface{ GetId() string }](list []T) []string {
	var out []string
	for _, v := range list {
		out = append(out, v.GetId())
	}
	return out
}

func agentByID(id string) Agent {
	for _, a := range Agents {
		if a.ID == id {
			return a
		}
	}
	return Agent{ID: id}
}

func TestLearnConfigOpenCode(t *testing.T) {
	setup := recordedSetup(t, "opencode_new.json")
	c := newConn(nil, nil, driver.Spec{})
	c.agent = agentByID("opencode")
	catalog, sel := c.learnConfig(setup.ConfigOptions, setup.Modes, setup.Models)

	if len(catalog.Models) != 11 || sel.Model != "opencode/seaglass-alpha-free" || c.modelConfig != "model" {
		t.Fatalf("models %v, current %q, config %q", idsOf(catalog.Models), sel.Model, c.modelConfig)
	}
	for _, m := range catalog.Models {
		if (m.Id == sel.Model) != (len(m.Options) == 1) {
			t.Errorf("model %s has options %v", m.Id, m.Options)
		}
	}
	effort := catalog.Models[slices.IndexFunc(catalog.Models, func(m *nodev1.AgentModel) bool { return m.Id == sel.Model })].Options[0]
	if effort.Id != "effort" || effort.Role != nodev1.OptionRole_OPTION_ROLE_REASONING || effort.DefaultValue != "default" ||
		!slices.Equal(idsOf(effort.Choices), []string{"minimal", "low", "medium", "high", "xhigh", "max", "default"}) {
		t.Errorf("effort %v", effort)
	}
	if !slices.Equal(idsOf(catalog.Modes), []string{"build", "plan"}) || c.modeConfig != "mode" || sel.Mode != "build" {
		t.Errorf("modes %v, config %q, current %q", catalog.Modes, c.modeConfig, sel.Mode)
	}
	if catalog.Modes[1].Description == "" || catalog.Modes[0].Level != nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED || catalog.Modes[1].Level != nodev1.ModeLevel_MODE_LEVEL_READ_ONLY {
		t.Errorf("mode %v", catalog.Modes)
	}
	if catalog.Options == nil || len(catalog.Options) != 0 || sel.Options["effort"] != "default" || len(sel.Options) != 1 {
		t.Errorf("options %v, values %v", catalog.Options, sel.Options)
	}
}

// Antigravity sends both the older model and mode states and config options;
// the config options win.
func TestLearnConfigAntigravity(t *testing.T) {
	setup := recordedSetup(t, "agy_new.json")
	c := newConn(nil, nil, driver.Spec{})
	catalog, sel := c.learnConfig(setup.ConfigOptions, setup.Modes, setup.Models)

	if len(catalog.Models) != 11 || sel.Model != "gemini-4-neon" {
		t.Fatalf("models %v, current %q", idsOf(catalog.Models), sel.Model)
	}
	thought := catalog.Models[0].Options
	if len(thought) != 1 || thought[0].Id != "thought_level" || thought[0].DefaultValue != "high" || thought[0].Choices[3].Title != "Extra" {
		t.Errorf("thought level %v", thought)
	}
	levels := []nodev1.ModeLevel{
		nodev1.ModeLevel_MODE_LEVEL_ASK, nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS,
		nodev1.ModeLevel_MODE_LEVEL_AUTO, nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED,
	}
	if !slices.Equal(idsOf(catalog.Modes), []string{"default", "accept-edits", "auto", "plan"}) || c.modeConfig != "mode" {
		t.Fatalf("modes %v", catalog.Modes)
	}
	for i, m := range catalog.Modes {
		if m.Level != levels[i] {
			t.Errorf("mode %s level %v", m.Id, m.Level)
		}
	}
}

func TestLearnConfigLegacy(t *testing.T) {
	setup := recordedSetup(t, "agy_new.json")
	c := newConn(nil, nil, driver.Spec{})
	catalog, sel := c.learnConfig(nil, setup.Modes, setup.Models)
	if len(catalog.Models) != 27 || sel.Model != "gemini-4-neon-high" || c.modelConfig != "" || c.modeConfig != "" || len(catalog.Modes) != 4 {
		t.Errorf("models %d %q, modes %v", len(catalog.Models), sel.Model, catalog.Modes)
	}
}

func TestProbeDelayedModels(t *testing.T) {
	setup := recordedSetup(t, "opencode_new.json")
	empty := sessionSetup{ConfigOptions: []configOption{{
		ID: "model", Type: "select", Options: json.RawMessage(`[]`),
	}}}
	pr := &probe{updated: make(chan struct{}, 1)}
	// An update can already be waiting when session/new returns.
	pr.set(setup.ConfigOptions)
	pr.updated <- struct{}{}
	if got := pr.openingOffer(t.Context(), nil, empty); len(got.catalog.Models) != 11 {
		t.Fatalf("missed early update: %v", idsOf(got.catalog.Models))
	}
	legacy := recordedSetup(t, "agy_new.json").Models
	if got := parseOffer(nil, empty.ConfigOptions, nil, legacy); len(got.catalog.Models) != 27 || got.selection.Model != legacy.CurrentModelID {
		t.Fatalf("empty selector masked legacy models: %v", got)
	}
}

func TestOptionValues(t *testing.T) {
	var config []configOption
	json.Unmarshal([]byte(`[
		{"id":"compact","name":"Auto compact","type":"boolean","currentValue":true},
		{"id":"style","name":"Style","category":"_style","type":"select","currentValue":"",
		 "options":[{"value":"","name":"None"},{"value":"terse","name":"Terse","description":"Few words"}]}]`), &config)
	o := parseOffer(nil, config, nil, nil)
	if o.catalog.Models != nil || o.catalog.Modes != nil || len(o.catalog.Options) != 2 {
		t.Fatalf("catalog %+v", o.catalog)
	}
	compact, style := o.catalog.Options[0], o.catalog.Options[1]
	if compact.DefaultValue != "true" || compact.Choices != nil || !o.booleans["compact"] {
		t.Errorf("boolean %v", compact)
	}
	if style.DefaultValue != emptyChoice || !slices.Equal(idsOf(style.Choices), []string{emptyChoice, "terse"}) || style.Choices[1].Description != "Few words" {
		t.Errorf("select %v", style)
	}
	if wireValue(true, "false") != false || wireValue(false, emptyChoice) != "" || wireValue(false, "terse") != "terse" {
		t.Error("wire values")
	}
}

func TestModeLevelPlanByAgent(t *testing.T) {
	if got := modeLevel(agentByID("opencode").ModeLevels, "plan"); got != nodev1.ModeLevel_MODE_LEVEL_READ_ONLY {
		t.Errorf("opencode plan level = %v, want READ_ONLY", got)
	}
	if got := modeLevel(agentByID("antigravity").ModeLevels, "plan"); got != nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED {
		t.Errorf("antigravity plan level = %v, want UNSPECIFIED", got)
	}
}
