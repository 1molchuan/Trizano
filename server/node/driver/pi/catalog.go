package pi

import (
	"slices"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	modeDefault  = "default"
	modeAsk      = "ask"
	modeReadOnly = "read-only"

	optThinking = "thinking"
)

// thinkingLevels matches Pi's EXTENDED_THINKING_LEVELS order.
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

var thinkingTitles = map[string]string{
	"off":     "Off",
	"minimal": "Minimal",
	"low":     "Low",
	"medium":  "Medium",
	"high":    "High",
	"xhigh":   "Extra high",
	"max":     "Max",
}

// modes returns the three permission modes provided by Trizano on top of Pi:
// Pi itself has no built-in permission modes; default runs Pi untouched while
// ask and read-only attach Trizano's bundled guard extension via -e.
func modes() []*nodev1.AgentMode {
	return []*nodev1.AgentMode{
		{
			Id:          modeDefault,
			Title:       "完全放行",
			Description: "沿用 Pi 原生配置与扩展，不注入拦截",
			Level:       nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
		},
		{
			Id:          modeAsk,
			Title:       "逐项询问",
			Description: "修改文件和执行命令前询问",
			Level:       nodev1.ModeLevel_MODE_LEVEL_ASK,
		},
		{
			Id:          modeReadOnly,
			Title:       "只读模式",
			Description: "禁止写文件，仅放行只读命令",
			Level:       nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
		},
	}
}

func modelKey(provider, id string) string {
	if provider == "" {
		return id
	}
	return provider + "/" + id
}

func splitModel(key string) (provider, modelID string, ok bool) {
	provider, modelID, ok = strings.Cut(key, "/")
	return provider, modelID, ok && provider != "" && modelID != ""
}

// catalog builds the probed Agent catalog from get_state, get_available_models,
// and get_commands responses.
func catalog(st *stateData, models []modelInfo, cmds []commandInfo) *nodev1.Agent {
	agent := &nodev1.Agent{
		DefaultMode: modeDefault,
		Modes:       modes(),
		Commands:    slashCommands(cmds),
	}
	if st.Model != nil {
		agent.DefaultModel = modelKey(st.Model.Provider, st.Model.ID)
	}
	for _, m := range models {
		agent.Models = append(agent.Models, agentModel(m, st.ThinkingLevel))
	}
	if len(agent.Models) == 0 {
		agent.Warning = "Pi 尚未配置可用模型或登录凭据"
	}
	return agent
}

func agentModel(m modelInfo, defaultThinking string) *nodev1.AgentModel {
	title := m.Name
	if title == "" {
		title = m.ID
	}
	am := &nodev1.AgentModel{
		Id:          modelKey(m.Provider, m.ID),
		Title:       title,
		Description: m.Provider,
	}
	if opt := thinkingOption(m, defaultThinking); opt != nil {
		am.Options = append(am.Options, opt)
	}
	return am
}

// thinkingOption mirrors Pi's getSupportedThinkingLevels + clampThinkingLevel:
// non-reasoning models expose no thinking option; reasoning models expose the
// supported levels from thinkingLevelMap (defaulting xhigh/max off unless mapped).
func thinkingOption(m modelInfo, defaultLevel string) *nodev1.AgentOption {
	if !m.Reasoning {
		return nil
	}
	var supported []string
	for _, lvl := range thinkingLevels {
		mapped, present := m.ThinkingLevelMap[lvl]
		if present && mapped == nil {
			continue
		}
		if (lvl == "xhigh" || lvl == "max") && (!present || mapped == nil) {
			continue
		}
		supported = append(supported, lvl)
	}
	if len(supported) == 0 {
		return nil
	}
	opt := &nodev1.AgentOption{
		Id:           optThinking,
		Title:        "思考力度",
		Role:         nodev1.OptionRole_OPTION_ROLE_REASONING,
		DefaultValue: clampThinking(supported, defaultLevel),
	}
	for _, lvl := range supported {
		opt.Choices = append(opt.Choices, &nodev1.OptionChoice{Id: lvl, Title: thinkingTitles[lvl]})
	}
	return opt
}

func clampThinking(supported []string, requested string) string {
	if slices.Contains(supported, requested) {
		return requested
	}
	idx := slices.Index(thinkingLevels, requested)
	if idx < 0 {
		return supported[0]
	}
	for i := idx; i < len(thinkingLevels); i++ {
		if slices.Contains(supported, thinkingLevels[i]) {
			return thinkingLevels[i]
		}
	}
	for i := idx - 1; i >= 0; i-- {
		if slices.Contains(supported, thinkingLevels[i]) {
			return thinkingLevels[i]
		}
	}
	return supported[0]
}

func slashCommands(in []commandInfo) []*nodev1.SlashCommand {
	out := make([]*nodev1.SlashCommand, 0, len(in))
	for _, c := range in {
		if c.Name == "" {
			continue
		}
		out = append(out, &nodev1.SlashCommand{
			Name:        c.Name,
			Description: c.Description,
		})
	}
	return out
}
