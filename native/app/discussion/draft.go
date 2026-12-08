// Package discussion is the discussion room's interface: the setup of a
// room on the new session page (DiscussionSetup.tsx), the dialog that makes
// a mode (DiscussionModeCreateDialog.tsx), the dialog of the room's tree
// (DiscussionGraphDialog.tsx) and the card that folds it
// (DiscussionGraphCard.tsx), with the logic of web/src/lib/discussion.ts
// they share.
package discussion

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Agent is the id of the agent a discussion room's session has.
const Agent = "discussion"

// ManifestPath is where a workspace keeps its modes, relative to it.
const ManifestPath = ".trizano/discussion-modes.json"

// WritableHint says what a writable mode does to the workspace.
const WritableHint = "讨论室会在独立分支 discussion/… 里改动，不影响当前分支"

// Participant is a participant of the room being set up.
type Participant struct {
	ID, Name, Agent, Model, Role string
	Options                      map[string]string
}

// Draft is the room being set up (DraftDiscussion).
type Draft struct {
	Preset, Title    string
	MaxRounds        int32
	ChairID          string
	HumanCheckpoints bool
	Participants     []Participant
}

// Config is the DiscussionConfig CreateSession and PreviewDiscussion take.
func (d *Draft) Config() *nodev1.DiscussionConfig {
	c := &nodev1.DiscussionConfig{
		Preset: d.Preset, MaxRounds: d.MaxRounds, ChairParticipantId: d.ChairID, HumanCheckpoints: d.HumanCheckpoints,
	}
	for _, p := range d.Participants {
		c.Participants = append(c.Participants, &nodev1.DiscussionParticipant{
			Id: p.ID, Name: strings.TrimSpace(p.Name), Agent: p.Agent, Model: p.Model, Role: p.Role, Options: p.Options,
		})
	}
	return c
}

// IsRoom says a session is a discussion room.
func IsRoom(se *nodev1.Session) bool { return se.GetAgent() == Agent }

// SourceLabel is where a mode comes from, as its pill says.
func SourceLabel(source string, overridesBuiltin bool) string {
	switch {
	case source == "workspace" && overridesBuiltin:
		return "已自定义"
	case source == "builtin":
		return "内置"
	case source == "user":
		return "用户"
	case source == "workspace":
		return "仓库"
	}
	return source
}

// Writable says the mode's members may change the workspace's files.
func Writable(m *nodev1.DiscussionMode) bool {
	return m.GetWritable() || slices.ContainsFunc(m.GetRoles(), func(r *nodev1.DiscussionRole) bool { return r.GetCanEdit() })
}

// Min is the fewest participants the mode takes: the roles' minimums, and
// at least two.
func Min(m *nodev1.DiscussionMode) int {
	sum := 0
	for _, r := range m.GetRoles() {
		sum += int(r.GetMinCount())
	}
	return max(2, sum)
}

// Max is the most participants the mode takes, 0 with a role of no limit.
func Max(m *nodev1.DiscussionMode) int {
	sum := 0
	for _, r := range m.GetRoles() {
		if r.GetMaxCount() == 0 {
			return 0
		}
		sum += int(r.GetMaxCount())
	}
	return sum
}

// UniqueName is base, or "base #2", "base #3"… the first not in existing.
func UniqueName(base string, existing []string) string {
	used := map[string]bool{}
	for _, n := range existing {
		used[strings.TrimSpace(n)] = true
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		if c := fmt.Sprintf("%s #%d", base, n); !used[c] {
			return c
		}
	}
}

// PickRole is the role the next participant takes: each role's minimum is
// filled in order first, then the first role under its maximum.
func PickRole(roles []*nodev1.DiscussionRole, counts map[string]int) string {
	for _, r := range roles {
		if counts[r.GetId()] < int(r.GetMinCount()) {
			return r.GetId()
		}
	}
	for _, r := range roles {
		if r.GetMaxCount() == 0 || counts[r.GetId()] < int(r.GetMaxCount()) {
			return r.GetId()
		}
	}
	return roles[0].GetId()
}

// Validate is why the participants cannot start the mode's room, "" when
// they can.
func Validate(m *nodev1.DiscussionMode, ps []Participant) string {
	if len(ps) < 2 {
		return "请先配置至少 2 位可用参与者"
	}
	if slices.ContainsFunc(ps, func(p Participant) bool { return p.Agent == "" }) {
		return "请为每位参与者选择可用智能体"
	}
	counts := map[string]int{}
	for _, p := range ps {
		counts[p.Role]++
	}
	for _, r := range m.GetRoles() {
		label := cmpOr(r.GetLabel(), r.GetId())
		n := counts[r.GetId()]
		switch {
		case n < int(r.GetMinCount()):
			return fmt.Sprintf("「%s」至少需要 %d 位（当前 %d 位）", label, r.GetMinCount(), n)
		case r.GetMaxCount() > 0 && n > int(r.GetMaxCount()):
			return fmt.Sprintf("「%s」最多允许 %d 位（当前 %d 位）", label, r.GetMaxCount(), n)
		}
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Enabled are the agents that can take part.
func Enabled(agents []*nodev1.Agent) []*nodev1.Agent {
	return slices.DeleteFunc(slices.Clone(agents), func(a *nodev1.Agent) bool { return a.GetUnavailableReason() != "" })
}

// DefaultFor is the room a mode starts as: up to three participants, one
// agent each in turn, the roles filled in order, the chair the first of a
// chair's role.
func DefaultFor(m *nodev1.DiscussionMode, agents []*nodev1.Agent) *Draft {
	enabled := Enabled(agents)
	count := max(Min(m), min(len(enabled), 3))
	if top := Max(m); top > 0 {
		count = min(top, count)
	}
	counts := map[string]int{}
	var names []string
	var ps []Participant
	for i := range count {
		role := PickRole(m.GetRoles(), counts)
		counts[role]++
		var a *nodev1.Agent
		if len(enabled) > 0 {
			a = enabled[i%len(enabled)]
		}
		name := UniqueName(cmpOr(cmpOr(a.GetTitle(), a.GetId()), fmt.Sprintf("参与者 %d", i+1)), names)
		names = append(names, name)
		ps = append(ps, Participant{ID: fmt.Sprintf("p%d", i+1), Name: name, Agent: a.GetId(), Model: a.GetDefaultModel(), Role: role, Options: map[string]string{}})
	}
	chair := ""
	for _, p := range ps {
		if i := slices.IndexFunc(m.GetRoles(), func(r *nodev1.DiscussionRole) bool { return r.GetId() == p.Role }); i >= 0 && m.GetRoles()[i].GetIsChair() {
			chair = p.ID
			break
		}
	}
	if chair == "" {
		chair = "p1"
		if len(ps) > 0 {
			chair = ps[0].ID
		}
	}
	return &Draft{Preset: m.GetId(), MaxRounds: m.GetDefaults().GetMaxRounds(), ChairID: chair, Participants: ps}
}

// ModelOf is the model a participant runs: the one chosen, else the
// agent's delegation model while the agent has it, else its default.
func ModelOf(a *nodev1.Agent, chosen, delegation string) string {
	switch {
	case chosen != "":
		return chosen
	case delegation != "" && (len(a.GetModels()) == 0 || a.GetCustomModels() || agentoptions.ModelOf(a, delegation) != nil):
		return delegation
	}
	return a.GetDefaultModel()
}

// OptionDefault is the value an option has when the participant sets none:
// the one the node's settings delegate with, else the agent's.
func OptionDefault(o *nodev1.AgentOption, delegation map[string]string) string {
	if v, ok := delegation[o.GetId()]; ok && agentoptions.Accepts(o, v) {
		return v
	}
	return o.GetDefaultValue()
}

// ScriptPath is a workspace mode's script as a path of the workspace: the
// manifest-relative one resolved against .trizano.
func ScriptPath(script string) string {
	parts := []string{".trizano"}
	for seg := range strings.SplitSeq(strings.ReplaceAll(script, "\\", "/"), "/") {
		switch seg {
		case "..":
			parts = parts[:max(0, len(parts)-1)]
		case ".", "":
		default:
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}

var errorFile = regexp.MustCompile(`([A-Za-z0-9_./-]+\.star):(\d+)(?::(\d+))?`)

// BrokenTarget is the file, and the line when the error names one, to open
// in the IDE to repair a broken workspace mode.
func BrokenTarget(errText string) (file string, line int) {
	m := errorFile.FindStringSubmatch(errText)
	if m == nil {
		return ManifestPath, 0
	}
	file = strings.ReplaceAll(m[1], "\\", "/")
	if !strings.HasPrefix(file, ".trizano/") {
		file = ScriptPath(file)
	}
	fmt.Sscan(m[2], &line)
	return file, line
}

// AuthorPrompt is what the agent that writes a mode is asked.
func AuthorPrompt(description string) string {
	return "先运行 `\"$TRIZANO_CLI\" discuss modes --guide` 了解写法，再在 `.trizano/` 下新增一个讨论模式：" + description +
		"。写完运行 `\"$TRIZANO_CLI\" discuss modes --check` 和 `\"$TRIZANO_CLI\" discuss modes --dry-run <id>`，直到都通过。"
}
