package acp

import (
	"encoding/json"
	"slices"
	"strconv"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

// emptyChoice stands for a choice whose ACP value is "", which an option id
// cannot be.
const emptyChoice = "_empty"

// offer is what the agent offers for a conversation and what it runs with.
type offer struct {
	catalog   driver.Catalog
	selection driver.Selection
	// Ids of the config options choosing the model and the mode, if the agent has them.
	modelConfig string
	modeConfig  string
	booleans    map[string]bool // ids of boolean config options
}

// parseOffer reads config options and the older mode and model states. The
// thought level and model_config options belong to the current model; the
// other options belong to the agent. Catalog fields without a source stay nil.
func parseOffer(modeLevels map[string]nodev1.ModeLevel, config []configOption, legacyModes *modeState, legacyModels *modelState) offer {
	o := offer{
		catalog:   driver.Catalog{Options: []*nodev1.AgentOption{}},
		selection: driver.Selection{Options: map[string]string{}},
		booleans:  map[string]bool{},
	}
	var modelOptions []*nodev1.AgentOption
	for _, opt := range config {
		switch {
		case opt.Type == "select" && (opt.Category == "model" || opt.ID == "model"):
			o.modelConfig = opt.ID
			for _, c := range choices(opt.Options) {
				if c.Value == "" {
					continue
				}
				o.catalog.Models = append(o.catalog.Models, &nodev1.AgentModel{Id: c.Value, Title: c.Name, Description: c.Description})
			}
			json.Unmarshal(opt.CurrentValue, &o.selection.Model)
		case opt.Type == "select" && (opt.Category == "mode" || opt.ID == "mode"):
			o.modeConfig = opt.ID
			o.catalog.Modes = []*nodev1.AgentMode{}
			for _, c := range choices(opt.Options) {
				o.catalog.Modes = append(o.catalog.Modes, &nodev1.AgentMode{Id: c.Value, Title: c.Name, Description: c.Description, Level: modeLevel(modeLevels, c.Value)})
			}
			json.Unmarshal(opt.CurrentValue, &o.selection.Mode)
		case opt.Type != "select" && opt.Type != "boolean":
		case opt.Category == "thought_level" || (opt.Category == "thinking" && opt.Type == "select"):
			modelOptions = append(modelOptions, o.option(opt, nodev1.OptionRole_OPTION_ROLE_REASONING))
		case opt.Category == "model_config":
			modelOptions = append(modelOptions, o.option(opt, nodev1.OptionRole_OPTION_ROLE_UNSPECIFIED))
		default:
			o.catalog.Options = append(o.catalog.Options, o.option(opt, nodev1.OptionRole_OPTION_ROLE_UNSPECIFIED))
		}
	}
	if o.modeConfig == "" && legacyModes != nil {
		o.catalog.Modes = []*nodev1.AgentMode{}
		for _, m := range legacyModes.AvailableModes {
			o.catalog.Modes = append(o.catalog.Modes, &nodev1.AgentMode{Id: m.ID, Title: m.Name, Description: m.Description, Level: modeLevel(modeLevels, m.ID)})
		}
		o.selection.Mode = legacyModes.CurrentModeID
	}
	// An empty selector can be a placeholder while the provider loads.
	if len(o.catalog.Models) == 0 && legacyModels != nil {
		for _, m := range legacyModels.AvailableModels {
			o.catalog.Models = append(o.catalog.Models, &nodev1.AgentModel{Id: m.ModelID, Title: m.Name, Description: m.Description})
		}
		if o.selection.Model == "" {
			o.selection.Model = legacyModels.CurrentModelID
		}
	}
	if m := o.model(o.selection.Model); m != nil {
		m.Options = modelOptions
	}
	return o
}

// option describes a config option and records its current value.
func (o *offer) option(opt configOption, role nodev1.OptionRole) *nodev1.AgentOption {
	value := currentValue(opt)
	o.selection.Options[opt.ID] = value
	o.booleans[opt.ID] = opt.Type == "boolean"
	desc := &nodev1.AgentOption{Id: opt.ID, Title: opt.Name, Description: opt.Description, Role: role, DefaultValue: value}
	if opt.Type == "select" {
		for _, c := range choices(opt.Options) {
			desc.Choices = append(desc.Choices, &nodev1.OptionChoice{Id: choiceID(c.Value), Title: c.Name, Description: c.Description})
		}
	}
	return desc
}

func (o offer) model(id string) *nodev1.AgentModel {
	for _, m := range o.catalog.Models {
		if m.Id == id {
			return m
		}
	}
	return nil
}

// choices flattens the choices of a select option, which may come in groups.
func choices(raw json.RawMessage) []selectOption {
	var options []selectOption
	json.Unmarshal(raw, &options)
	var leaves []selectOption
	for _, o := range options {
		if len(o.Options) > 0 || o.Group != "" || o.GroupID != "" {
			leaves = append(leaves, o.Options...)
		} else {
			leaves = append(leaves, o)
		}
	}
	return leaves
}

func currentValue(opt configOption) string {
	if opt.Type == "boolean" {
		var b bool
		json.Unmarshal(opt.CurrentValue, &b)
		return strconv.FormatBool(b)
	}
	var s string
	json.Unmarshal(opt.CurrentValue, &s)
	return choiceID(s)
}

func choiceID(value string) string {
	if value == "" {
		return emptyChoice
	}
	return value
}

// wireValue is the value session/set_config_option takes for an option value.
func wireValue(boolean bool, value string) any {
	switch {
	case boolean:
		return value == "true"
	case value == emptyChoice:
		return ""
	}
	return value
}

// applyLaunchModes appends synthetic CLI/session-meta modes to modes. When an
// agent offers no native modes (e.g. Grok Build), launch modes are emitted only
// if a default (flagless, metaless) launch mode is declared alongside them.
func applyLaunchModes(modes []*nodev1.AgentMode, current string, a Agent) ([]*nodev1.AgentMode, string) {
	if len(a.LaunchModes) == 0 {
		return modes, current
	}
	def := a.defaultLaunchMode()
	if len(modes) == 0 && def == nil {
		return modes, current
	}
	for _, lm := range a.LaunchModes {
		if slices.ContainsFunc(modes, func(m *nodev1.AgentMode) bool { return m.Id == lm.ID }) {
			continue
		}
		modes = append(modes, &nodev1.AgentMode{
			Id:          lm.ID,
			Title:       lm.Title,
			Description: lm.Description,
			Level:       lm.Level,
		})
	}
	if current == "" && def != nil {
		current = def.ID
	}
	return modes, current
}

// modeLevel tells how far a mode lets the agent act unasked, by per-agent
// overrides first and then the ids agents are known to use.
func modeLevel(overrides map[string]nodev1.ModeLevel, id string) nodev1.ModeLevel {
	if level, ok := overrides[id]; ok {
		return level
	}
	switch id {
	case "read-only", "read_only":
		return nodev1.ModeLevel_MODE_LEVEL_READ_ONLY
	case "default":
		return nodev1.ModeLevel_MODE_LEVEL_ASK
	case "accept-edits", "acceptEdits", "auto_edit", "auto-edit":
		return nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS
	case "auto":
		return nodev1.ModeLevel_MODE_LEVEL_AUTO
	case "yolo", "bypassPermissions", "allow_all", "allow-all",
		"https://agentclientprotocol.com/protocol/session-modes#autopilot":
		return nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS
	}
	return nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED
}
