package fixture

import (
	"context"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What a workspace's discussion modes hold, as the node lists them: three
// built-in, one of the user's, one of the workspace's and a manifest entry
// that does not parse; and a room that ran, with its tree.

func role(id, label string, min, max int32, chair bool) *nodev1.DiscussionRole {
	return &nodev1.DiscussionRole{Id: id, Label: label, MinCount: min, MaxCount: max, IsChair: chair}
}

// The modes: a committee of two to six, a debate of a side each and a judge,
// a review whose reviewers may edit, the user's brief, the workspace's triage
// and a broken one.
var (
	Committee = &nodev1.DiscussionMode{Id: "committee", Title: "圆桌会诊", Description: "成员各自独立作答，再交叉质询，最后由主席总结。",
		Roles: []*nodev1.DiscussionRole{role("member", "成员", 2, 6, false)}, Defaults: &nodev1.DiscussionBudget{MaxRounds: 3}}
	Oxford = &nodev1.DiscussionMode{Id: "oxford", Title: "正反辩论", Description: "正方、反方各陈己见，裁判裁决。",
		Roles: []*nodev1.DiscussionRole{role("pro", "正方", 1, 2, false), role("con", "反方", 1, 2, false), role("judge", "裁判", 1, 1, true)}, Defaults: &nodev1.DiscussionBudget{MaxRounds: 3}}
	Review = &nodev1.DiscussionMode{Id: "review", Title: "方案评审", Description: "主讲人讲方案，评审者逐条评审并改写。", Writable: true,
		Roles: []*nodev1.DiscussionRole{role("author", "主讲人", 1, 1, true), role("reviewer", "评审者", 1, 4, false)}, Defaults: &nodev1.DiscussionBudget{MaxRounds: 4}}
	Brief = &nodev1.DiscussionMode{Id: "brief", Title: "一页纸简报", Roles: []*nodev1.DiscussionRole{role("writer", "撰稿人", 1, 1, true), role("critic", "挑刺人", 1, 3, false)},
		Defaults: &nodev1.DiscussionBudget{MaxRounds: 2}}
	Triage = &nodev1.DiscussionMode{Id: "triage", Title: "故障分诊", Description: "主责人分派，排查人并行排查，记录人汇总。", Script: "modes/triage.star",
		Roles:    []*nodev1.DiscussionRole{role("lead", "主责", 1, 1, false), role("investigator", "排查", 0, 0, false), role("scribe", "记录", 1, 1, true)},
		Defaults: &nodev1.DiscussionBudget{MaxRounds: 6}}
)

// BrokenError is what the broken mode's manifest entry fails with.
const BrokenError = ".trizano/modes/broken.star:12:5: undefined: foo"

func sampleModes() []*nodev1.DiscussionModeInfo {
	return []*nodev1.DiscussionModeInfo{
		{Mode: Committee, Source: "builtin"},
		{Mode: Oxford, Source: "builtin"},
		{Mode: Review, Source: "builtin"},
		{Mode: Brief, Source: "user", Path: "/home/me/.trizano/discussion-modes.json"},
		{Mode: Triage, Source: "workspace", Path: ".trizano/discussion-modes.json"},
		{Mode: &nodev1.DiscussionMode{Id: "broken", Title: "坏掉的模式"}, Source: "workspace", Path: ".trizano/discussion-modes.json", Error: BrokenError},
	}
}

func (a *actions) discussionModes() *[]*nodev1.DiscussionModeInfo {
	if a.modes == nil {
		a.modes = sampleModes()
	}
	return &a.modes
}

// ListDiscussionModes lists the modes of the workspace.
func (s sessions) ListDiscussionModes(context.Context, *nodev1.ListDiscussionModesRequest) (*nodev1.ListDiscussionModesResponse, error) {
	return &nodev1.ListDiscussionModesResponse{Modes: slices.Clone(*s.a.discussionModes())}, nil
}

// CreateDiscussionMode makes a mode of the workspace: a copy of the mode
// named, replacing it there, or a new mode of the id and title asked for.
func (s sessions) CreateDiscussionMode(_ context.Context, req *nodev1.CreateDiscussionModeRequest) (*nodev1.CreateDiscussionModeResponse, error) {
	modes := s.a.discussionModes()
	var from *nodev1.DiscussionModeInfo
	for _, info := range *modes {
		if info.GetMode().GetId() == req.GetFrom() && info.GetError() == "" {
			from = info
		}
	}
	mode := proto.Clone(Committee).(*nodev1.DiscussionMode)
	if from != nil {
		mode = proto.Clone(from.GetMode()).(*nodev1.DiscussionMode)
	}
	info := &nodev1.DiscussionModeInfo{Source: "workspace", Path: ".trizano/discussion-modes.json"}
	if req.GetOverride() {
		info.OverridesBuiltin = from.GetSource() == "builtin"
	} else {
		for _, o := range *modes {
			if o.GetSource() == "workspace" && o.GetMode().GetId() == req.GetId() {
				return nil, connect.NewError(connect.CodeAlreadyExists, fmt.Sprintf("模式 %s 已存在", req.GetId()))
			}
		}
		mode.Id, mode.Title = req.GetId(), req.GetTitle()
	}
	mode.Script = "modes/" + mode.GetId() + ".star"
	info.Mode = mode
	*modes = append(slices.Clone(*modes), info)
	return &nodev1.CreateDiscussionModeResponse{ManifestPath: ".trizano/discussion-modes.json", ScriptPath: ".trizano/modes/" + mode.GetId() + ".star", Id: mode.GetId()}, nil
}

// DeleteDiscussionMode takes the workspace's mode of the id out, with its
// script, and the manifest too when it was the last.
func (s sessions) DeleteDiscussionMode(_ context.Context, req *nodev1.DeleteDiscussionModeRequest) (*nodev1.DeleteDiscussionModeResponse, error) {
	modes := s.a.discussionModes()
	i := slices.IndexFunc(*modes, func(m *nodev1.DiscussionModeInfo) bool {
		return m.GetSource() == "workspace" && m.GetMode().GetId() == req.GetId()
	})
	if i < 0 {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Sprintf("没有模式 %s", req.GetId()))
	}
	res := &nodev1.DeleteDiscussionModeResponse{Paths: []string{".trizano/modes/" + req.GetId() + ".star"}}
	*modes = slices.Delete(slices.Clone(*modes), i, i+1)
	if !slices.ContainsFunc(*modes, func(m *nodev1.DiscussionModeInfo) bool { return m.GetSource() == "workspace" }) {
		res.Paths = append(res.Paths, ".trizano/discussion-modes.json")
	}
	return res, nil
}

// PreviewDiscussion draws the flow of the room asked for: the topic, the
// stages of the committee and a node for each participant to speak at the
// first, none of them reached.
func (s sessions) PreviewDiscussion(_ context.Context, req *nodev1.PreviewDiscussionRequest) (*nodev1.PreviewDiscussionResponse, error) {
	ps := req.GetDiscussion().GetParticipants()
	g := &nodev1.DiscussionGraph{RunId: "preview", Stages: []string{"独立盲答", "交叉质询", "主席总结"}, ActiveStage: -1, EntryCount: int32(len(ps)), Width: 480, Height: float32(60 * (len(ps) + 1))}
	g.Nodes = append(g.Nodes, &nodev1.GraphNode{Id: "topic", Kind: "topic", Title: "议题", W: 160, H: 44, Y: 0})
	for i, st := range g.Stages {
		g.Nodes = append(g.Nodes, &nodev1.GraphNode{Id: fmt.Sprintf("stage%d", i), Kind: "stage", Title: st, State: "pending", X: 200, Y: float32(i * 60), W: 160, H: 44})
		g.Edges = append(g.Edges, &nodev1.GraphEdge{From: "topic", To: fmt.Sprintf("stage%d", i), Kind: "tree"})
	}
	return &nodev1.PreviewDiscussionResponse{Graph: g}, nil
}

// Graph is a room's tree after a few stages: a topic, a stage done and the
// one at work with an entry of each state, an unreached stage, and the
// edges that reply, link and advance.
var Graph = &nodev1.DiscussionGraph{
	RunId: "r1", Stages: []string{"独立盲答", "交叉质询", "主席总结"}, ActiveStage: 1, EntryCount: 5, Width: 760, Height: 330,
	Artifacts: []string{"docs/plan.md"},
	Nodes: []*nodev1.GraphNode{
		{Id: "topic", Kind: "topic", Title: "要不要把时间线换成原生列表？", X: 0, Y: 140, W: 200, H: 48},
		{Id: "s1", Kind: "stage", Title: "独立盲答", Subtitle: "3 条发言", State: "done", X: 250, Y: 0, W: 170, H: 48},
		{Id: "e1", Kind: "entry", Title: "架构师", Subtitle: "赞成，先做时间线", State: "winner", Agent: "claude", ItemId: "item-1", Session: "sessions/p1", X: 470, Y: 0, W: 220, H: 52},
		{Id: "e2", Kind: "entry", Title: "审稿人", Subtitle: "反对：成本太高", State: "failed", Agent: "codex", ItemId: "item-2", X: 470, Y: 70, W: 220, H: 52},
		{Id: "s2", Kind: "stage", Title: "交叉质询", State: "active", X: 250, Y: 140, W: 170, H: 48},
		{Id: "e3", Kind: "entry", Title: "架构师（质询）", Subtitle: "回应成本问题", State: "highlight", Agent: "claude", ItemId: "item-3", X: 470, Y: 140, W: 220, H: 52},
		{Id: "e4", Kind: "entry", Title: "运维", Subtitle: "已出局", State: "eliminated", Agent: "antigravity", X: 470, Y: 210, W: 220, H: 52},
		{Id: "ask", Kind: "ask_user", Title: "需要你决定", Subtitle: "继续还是总结？", ItemId: "item-4", X: 250, Y: 280, W: 170, H: 48},
		{Id: "s3", Kind: "stage", Title: "主席总结", State: "pending", X: 470, Y: 280, W: 170, H: 48},
		{Id: "g1", Kind: "group", Title: "三位评审", X: 0, Y: 280, W: 180, H: 48},
	},
	Edges: []*nodev1.GraphEdge{
		{From: "topic", To: "s1", Kind: "tree"}, {From: "s1", To: "e1", Kind: "tree"}, {From: "s1", To: "e2", Kind: "tree"},
		{From: "topic", To: "s2", Kind: "tree"}, {From: "s2", To: "e3", Kind: "tree"}, {From: "s2", To: "e4", Kind: "tree"},
		{From: "topic", To: "s3", Kind: "tree"},
		{From: "e3", To: "e2", Kind: "reply", Label: "回应"}, {From: "e3", To: "e1", Kind: "link"}, {From: "s2", To: "s3", Kind: "advance", Label: "进入总结"},
	},
}

// Room makes a discussion room of the committee in the first machine's
// first workspace, which has run: its timeline holds the progress of the
// round, an entry and the tree. It returns the room's key; call it as the
// samples arrived, outside a view's body.
func Room(act state.Actions, m *state.App) state.SessionKey {
	a := act.(*actions)
	node := m.Nodes.Peek()[0]
	key := state.KeyOf(node.ID, "sessions/d1")
	now := time.Now()
	node.Sessions.Set(append(slices.Clone(node.Sessions.Peek()), state.NewSession(key, &nodev1.Session{
		Name: "sessions/d1", Workspace: "workspaces/trizano", Agent: "discussion", Title: "要不要换原生列表", State: nodev1.SessionState_SESSION_STATE_IDLE,
		CreateTime: timestamppb.New(now.Add(-time.Hour)), UpdateTime: timestamppb.New(now.Add(-time.Minute)),
		Discussion: &nodev1.DiscussionConfig{Preset: "committee", ModeSnapshot: Committee, Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "架构师", Agent: "claude", Role: "member"}, {Id: "p2", Name: "审稿人", Agent: "codex", Role: "member"},
		}},
	})))
	t := m.Timeline(key)
	t.Items.Set([]*state.Item{
		state.NewItem(a.item("d1", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "要不要把时间线换成原生列表？"}}})),
		state.NewItem(a.item("d1", &nodev1.Item{Body: &nodev1.Item_Discussion{Discussion: &nodev1.DiscussionEntry{
			ParticipantId: "p1", ParticipantName: "架构师", Agent: "claude", Role: "member", Kind: nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_BLIND, Round: 1, Text: "赞成，先做时间线。",
		}}})),
		state.NewItem(a.item("d1", &nodev1.Item{Body: &nodev1.Item_DiscussionGraph{DiscussionGraph: Graph}})),
	})
	t.Loaded.Set(true)
	return key
}
