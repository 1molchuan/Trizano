// Package discussion implements the deterministic, zero-LLM multi-agent
// discussion room engine (driver.Conn + driver.Steerer + driver.WatchReceiver).
package discussion

import (
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// RoleSpec defines one participant role inside a declarative discussion preset.
type RoleSpec struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	SystemPrompt string `json:"system_prompt"`
	CanEdit      bool   `json:"can_edit"`
	IsChair      bool   `json:"is_chair"`
	MinCount     int    `json:"min_count"`
	MaxCount     int    `json:"max_count"`
}

// PhaseKind classifies how a phase is labeled in DiscussionEntry and evaluated.
type PhaseKind string

const (
	PhaseBlind        PhaseKind = "blind_independent"
	PhaseCrossExamine PhaseKind = "cross_examine"
	PhaseVote         PhaseKind = "vote"
	PhaseSynthesize   PhaseKind = "synthesize"
)

// Visibility controls which earlier entries a participant sees when dispatched.
type Visibility string

const (
	VisibilityNone           Visibility = "none"
	VisibilityOthersDelta    Visibility = "others_delta"
	VisibilityFullTranscript Visibility = "full_transcript"
)

// PhaseSpec defines one stage of a discussion preset.
type PhaseSpec struct {
	Name          string     `json:"name"`
	Kind          PhaseKind  `json:"kind"`
	SpeakerRoles  []string   `json:"speaker_roles,omitempty"` // empty = all participants
	Parallel      bool       `json:"parallel"`
	Visibility    Visibility `json:"visibility"`
	MaxRounds     int        `json:"max_rounds"`
	StopOnAllPass bool       `json:"stop_on_all_pass"`
	StopOnAgree   bool       `json:"stop_on_agree"`
	PromptHint    string     `json:"prompt_hint"`
}

// BudgetConfig defines default round and time limits for a preset.
type BudgetConfig struct {
	MaxTotalRounds int32   `json:"max_total_rounds"`
	MaxWallSeconds int32   `json:"max_wall_seconds"`
	MaxCostUSD     float64 `json:"max_cost_usd"`
}

// Preset is a declarative multi-agent discussion template.
type Preset struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Roles       []RoleSpec   `json:"roles"`
	Phases      []PhaseSpec  `json:"phases"`
	Defaults    BudgetConfig `json:"defaults"`
}

// Role returns the RoleSpec with id, or false when absent.
func (p Preset) Role(id string) (RoleSpec, bool) {
	for _, r := range p.Roles {
		if r.ID == id {
			return r, true
		}
	}
	return RoleSpec{}, false
}

// BuiltinPresets are the three declarative presets supported in P1.
// All roles in P1 have CanEdit: false (read-only analysis).
var BuiltinPresets = []Preset{
	{
		ID:          "committee",
		Title:       "圆桌会诊",
		Description: "多智能体先独立盲答，再基于增量发言交叉质询，最后由主席综合共识、分歧与建议。",
		Roles: []RoleSpec{
			{
				ID:           "member",
				Label:        "成员",
				SystemPrompt: "你是圆桌讨论成员。请独立思考、基于代码或逻辑证据发表观点；交叉质询时聚焦实质分歧，没有新证据不轻易附和他人。",
				CanEdit:      false,
				IsChair:      false,
				MinCount:     2,
				MaxCount:     6,
			},
		},
		Phases: []PhaseSpec{
			{
				Name:       "独立盲答",
				Kind:       PhaseBlind,
				Parallel:   true,
				Visibility: VisibilityNone,
				MaxRounds:  1,
				PromptHint: "请独立分析当前议题，给出你的方案、核心依据与风险评估，不要猜测他人观点。",
			},
			{
				Name:          "交叉质询",
				Kind:          PhaseCrossExamine,
				Parallel:      true,
				Visibility:    VisibilityOthersDelta,
				MaxRounds:     2,
				StopOnAllPass: true,
				StopOnAgree:   true,
				PromptHint:    "请阅读其他成员的新发言，逐条回应具体论点并给出代码路径、事实或逻辑依据；没有实质反证不轻易改变原立场；若无新观点请将 STATUS 设为 PASS。",
			},
			{
				Name:       "主席总结",
				Kind:       PhaseSynthesize,
				Parallel:   false,
				Visibility: VisibilityFullTranscript,
				MaxRounds:  1,
				PromptHint: "作为主席，请综合全过程分三节输出定稿：1) 已达成共识；2) 仍有分歧的点与各方最强证据；3) 综合建议与下一步。",
			},
		},
		Defaults: BudgetConfig{
			MaxTotalRounds: 3,
			MaxWallSeconds: 1800,
		},
	},
	{
		ID:          "oxford",
		Title:       "正反辩论",
		Description: "正反方先各自独立立论，再展开交锋质询，最后由中立裁判依据证据裁决。",
		Roles: []RoleSpec{
			{
				ID:           "pro",
				Label:        "正方",
				SystemPrompt: "你是正方辩手。坚持为正方方案寻找最强论据与事实支撑，积极回应并反驳反方质疑；除非存在无法反驳的硬性反证，否则不得倒戈或和稀泥。",
				CanEdit:      false,
				IsChair:      false,
				MinCount:     1,
				MaxCount:     2,
			},
			{
				ID:           "con",
				Label:        "反方",
				SystemPrompt: "你是反方辩手。重点质疑正方方案的隐含前提、边界风险与替代成本，给出具体证据；除非存在无法反驳的硬性反证，否则不得轻易附和正方。",
				CanEdit:      false,
				IsChair:      false,
				MinCount:     1,
				MaxCount:     2,
			},
			{
				ID:           "judge",
				Label:        "裁判",
				SystemPrompt: "你是中立裁判。客观评估正反双方提供的代码与逻辑证据，保留少数派关键论据，给出清晰裁决。",
				CanEdit:      false,
				IsChair:      true,
				MinCount:     1,
				MaxCount:     1,
			},
		},
		Phases: []PhaseSpec{
			{
				Name:         "独立立论",
				Kind:         PhaseBlind,
				SpeakerRoles: []string{"pro", "con"},
				Parallel:     true,
				Visibility:   VisibilityNone,
				MaxRounds:    1,
				PromptHint:   "请按你的辩方立场独立立论，给出核心主张、关键证据与边界条件。",
			},
			{
				Name:          "交锋质询",
				Kind:          PhaseCrossExamine,
				SpeakerRoles:  []string{"pro", "con"},
				Parallel:      true,
				Visibility:    VisibilityOthersDelta,
				MaxRounds:     2,
				StopOnAllPass: true,
				StopOnAgree:   false,
				PromptHint:    "针对对方最新论点逐条质询与反驳，严禁无新证据附和；若已充分陈述无新增论据请将 STATUS 设为 PASS。",
			},
			{
				Name:       "裁判裁决",
				Kind:       PhaseSynthesize,
				Parallel:   false,
				Visibility: VisibilityFullTranscript,
				MaxRounds:  1,
				PromptHint: "作为中立裁判，请审阅正反双方的完整交锋轨迹，分节输出：1) 双方共识；2) 核心争议与双方最强证据；3) 最终裁决与采纳建议。",
			},
		},
		Defaults: BudgetConfig{
			MaxTotalRounds: 3,
			MaxWallSeconds: 1800,
		},
	},
	{
		ID:          "review",
		Title:       "方案评审",
		Description: "主讲人先陈述方案，多位评审者独立盲审后再答辩复审，最后输出评审结论清单（全员只读）。",
		Roles: []RoleSpec{
			{
				ID:           "author",
				Label:        "主讲人",
				SystemPrompt: "你是方案主讲人（当前只读分析，不改动工作区文件）。清晰说明设计目标、关键权衡与边界条件，认真核实评审者提出的每一项问题。",
				CanEdit:      false,
				IsChair:      true,
				MinCount:     1,
				MaxCount:     1,
			},
			{
				ID:           "reviewer",
				Label:        "评审者",
				SystemPrompt: "你是严格的技术评审者（只读分析）。重点排查架构隐患、并发安全、边界条件与可维护性问题，尽量引用文件路径与行号；若已无阻塞问题请将 STATUS 设为 PASS。",
				CanEdit:      false,
				IsChair:      false,
				MinCount:     1,
				MaxCount:     4,
			},
		},
		Phases: []PhaseSpec{
			{
				Name:         "方案陈述",
				Kind:         PhaseBlind,
				SpeakerRoles: []string{"author"},
				Parallel:     false,
				Visibility:   VisibilityNone,
				MaxRounds:    1,
				PromptHint:   "请先清晰陈述方案目标、核心设计与需要重点评审的风险点。",
			},
			{
				Name:         "独立盲审",
				Kind:         PhaseBlind,
				SpeakerRoles: []string{"reviewer"},
				Parallel:     true,
				Visibility:   VisibilityOthersDelta,
				MaxRounds:    1,
				PromptHint:   "请基于主讲人的方案陈述进行独立评审（此时看不到其他评审者意见），列出阻塞项、风险与改进建议。",
			},
			{
				Name:          "答辩复审",
				Kind:          PhaseCrossExamine,
				SpeakerRoles:  []string{"author", "reviewer"},
				Parallel:      true,
				Visibility:    VisibilityOthersDelta,
				MaxRounds:     2,
				StopOnAllPass: true,
				StopOnAgree:   true,
				PromptHint:    "主讲人逐条回应评审意见，评审者复核并明确是否仍有阻塞项；无新问题且无阻塞项请将 STATUS 设为 PASS。",
			},
			{
				Name:       "评审结论",
				Kind:       PhaseSynthesize,
				Parallel:   false,
				Visibility: VisibilityFullTranscript,
				MaxRounds:  1,
				PromptHint: "请整理本次评审结论清单：1) 已确认采纳的修改项；2) 仍有分歧或待决策事项与各方证据；3) 评审结论与下一步。",
			},
		},
		Defaults: BudgetConfig{
			MaxTotalRounds: 4,
			MaxWallSeconds: 1800,
		},
	},
}

// LookupPreset returns a built-in preset by id.
func LookupPreset(id string) (Preset, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range BuiltinPresets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// NormalizeAndValidateConfig validates a user-supplied DiscussionConfig at the
// trust boundary against a resolved DiscussionMode, assigns default
// ids/names/roles/chair, freezes the mode snapshot, and returns a cloned
// normalized config.
func NormalizeAndValidateConfig(raw *nodev1.DiscussionConfig, mode *nodev1.DiscussionMode, localNodeID string, resolveAgentTitle func(agentID string) (string, error)) (*nodev1.DiscussionConfig, error) {
	if raw == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "创建讨论室必须提供 discussion 配置")
	}
	cfg := proto.Clone(raw).(*nodev1.DiscussionConfig)
	cfg.Preset = mode.Id
	cfg.ModeSnapshot = proto.Clone(mode).(*nodev1.DiscussionMode)

	if len(cfg.Participants) < 2 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "讨论室至少需要 2 名参与者")
	}
	if cfg.MaxRounds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_rounds 不能为负数")
	}
	if cfg.MaxRounds == 0 {
		cfg.MaxRounds = mode.GetDefaults().GetMaxRounds()
	}
	if cfg.MaxWallSeconds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_wall_seconds 不能为负数")
	}
	if cfg.MaxWallSeconds == 0 {
		cfg.MaxWallSeconds = mode.GetDefaults().GetMaxWallSeconds()
	}
	if cfg.MaxCostUsd < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_cost_usd 不能为负数")
	}
	if cfg.MaxCostUsd == 0 {
		cfg.MaxCostUsd = mode.GetDefaults().GetMaxCostUsd()
	}

	seenIDs := make(map[string]bool, len(cfg.Participants))
	roleCounts := make(map[string]int, len(mode.Roles))
	nameCounts := make(map[string]int, len(cfg.Participants))

	for i, p := range cfg.Participants {
		if p == nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 #%d 不能为空", i+1)
		}
		// Server-owned binding fields must never be accepted from clients at creation time.
		p.Session = ""
		p.LastSeenRev = 0
		p.SeenEntryIds = nil
		p.Agent = strings.TrimSpace(p.Agent)
		if p.Agent == "" {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 #%d 缺少智能体", i+1)
		}
		if p.Agent == "discussion" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "讨论室不能嵌套另一个讨论室作为参与者")
		}
		if p.NodeId != "" && p.NodeId != localNodeID {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "当前版本仅支持与讨论室同节点的参与者（收到节点 %q）", p.NodeId)
		}
		agentTitle, err := resolveAgentTitle(p.Agent)
		if err != nil {
			return nil, err
		}

		p.Id = strings.TrimSpace(p.Id)
		if p.Id == "" {
			p.Id = fmt.Sprintf("p%d", i+1)
		}
		if seenIDs[p.Id] {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 ID %q 重复", p.Id)
		}
		seenIDs[p.Id] = true

		p.Role = strings.TrimSpace(p.Role)
		if p.Role != "" {
			roleSpec, ok := ModeRole(mode, p.Role)
			if !ok {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 不支持角色 %q", mode.Id, p.Role)
			}
			roleCounts[roleSpec.Id]++
		}

		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			base := agentTitle
			if base == "" {
				base = p.Agent
			}
			nameCounts[base]++
			if nameCounts[base] > 1 {
				p.Name = fmt.Sprintf("%s #%d", base, nameCounts[base])
			} else {
				p.Name = base
			}
		}
	}

	// Assign default roles for participants that omitted one: fill each role's
	// minCount in declaration order, then assign extras to the first role still
	// under maxCount.
	for _, p := range cfg.Participants {
		if p.Role != "" {
			continue
		}
		assigned := pickDefaultRole(mode.Roles, roleCounts)
		p.Role = assigned
		roleCounts[assigned]++
	}

	for _, r := range mode.Roles {
		cnt := roleCounts[r.Id]
		label := r.Label
		if label == "" {
			label = r.Id
		}
		if cnt < int(r.MinCount) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 的「%s」角色至少需要 %d 名参与者（当前 %d 名）", mode.Title, label, r.MinCount, cnt)
		}
		if r.MaxCount > 0 && cnt > int(r.MaxCount) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 的「%s」角色最多允许 %d 名参与者（当前 %d 名）", mode.Title, label, r.MaxCount, cnt)
		}
	}

	cfg.ChairParticipantId = strings.TrimSpace(cfg.ChairParticipantId)
	if cfg.ChairParticipantId != "" {
		if !seenIDs[cfg.ChairParticipantId] {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "指定的主席参与者 %q 不存在", cfg.ChairParticipantId)
		}
	} else {
		for _, p := range cfg.Participants {
			if r, ok := ModeRole(mode, p.Role); ok && r.IsChair {
				cfg.ChairParticipantId = p.Id
				break
			}
		}
		if cfg.ChairParticipantId == "" {
			cfg.ChairParticipantId = cfg.Participants[0].Id
		}
	}

	return cfg, nil
}

func pickDefaultRole(roles []*nodev1.DiscussionRole, counts map[string]int) string {
	for _, r := range roles {
		if counts[r.Id] < int(r.MinCount) {
			return r.Id
		}
	}
	for _, r := range roles {
		if r.MaxCount == 0 || counts[r.Id] < int(r.MaxCount) {
			return r.Id
		}
	}
	return roles[0].Id
}
