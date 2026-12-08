package timeline

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The words of a discussion's entries and participants (lib/discussion.ts).
var (
	entryKinds = map[nodev1.DiscussionEntryKind]string{
		nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_BLIND:         "独立盲答",
		nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_CROSS_EXAMINE: "交叉质询",
		nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_VOTE:          "投票表态",
		nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS:     "主席总结",
	}
	confidences   = map[string]string{"high": "高置信", "medium": "中置信", "low": "低置信"}
	voteStatuses  = map[nodev1.DiscussionVoteStatus]string{nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS: "PASS", nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_BLOCKED: "阻塞"}
	participantOf = map[string]string{"running": "分析中", "needs_input": "待批准", "stalled": "可能卡住", "done": "已完成", "failed": "失败", "skipped": "已跳过"}
	// builtinFields are the fields of an entry its own capsules show.
	builtinFields = []string{"STANCE", "CONFIDENCE", "STATUS"}
)

func stageOf(e *nodev1.DiscussionEntry) string {
	if e.GetStageName() != "" {
		return e.GetStageName()
	}
	if k, ok := entryKinds[e.GetKind()]; ok {
		return k
	}
	return "发言"
}

var (
	// An entry is a card: a synthesis tinted in clay, the others in the card.
	entryBox  = s.Of(s.Padding(14, 16), s.Radius(theme.RadiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card.Alpha(0.7)), s.MinWidth(0))
	synthBox  = s.Of(entryBox, s.BorderColor(theme.Clay.Alpha(0.4)), s.Background(theme.Clay.Alpha(0.045)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	avatar    = s.Of(s.Width(28), s.Height(28), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.8)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	synthAva  = s.Of(avatar, s.BorderColor(theme.Clay.Alpha(0.4)), s.Background(theme.Clay.Alpha(0.12)))
	pill      = s.Of(s.Gap(4), s.Padding(2, 8), s.Radius(999), s.FontSize(11), s.FixedLineHeight(16))
	rolePill  = s.Of(pill, s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.75)), s.Background(s.Palette.Background.Alpha(0.7)), muted)
	roundPill = s.Of(pill, s.Background(s.Palette.SurfaceHover.Alpha(0.8)), muted)
	clayPill  = s.Of(pill, s.Background(theme.Clay.Alpha(0.15)), strong, s.TextColor(theme.Clay))
	stance    = s.Of(pill, s.Padding(2, 10), s.BorderWidth(1), s.BorderColor(theme.Clay.Alpha(0.3)), s.Background(theme.Clay.Alpha(0.1)), strong, s.TextColor(theme.Clay))
	neutral   = s.Of(pill, s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.6)), muted)
	good      = s.Of(pill, s.BorderWidth(1), s.BorderColor(theme.Emerald.Alpha(0.3)), s.Background(theme.Emerald.Alpha(0.1)), s.TextColor(theme.EmeraldText))
	fair      = s.Of(pill, s.BorderWidth(1), s.BorderColor(theme.Amber.Alpha(0.3)), s.Background(theme.Amber.Alpha(0.1)), s.TextColor(theme.AmberText))
	blocked   = s.Of(pill, s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Background(s.Palette.Danger.Alpha(0.1)), s.TextColor(s.Palette.Danger))
	smallLink = s.Of(s.Gap(2), s.Padding(2, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(s.Palette.Background.Alpha(0.6)),
		s.FontSize(11), muted, pointer, s.NoShrink(true), s.Hover(s.BorderColor(theme.Clay.Alpha(0.4)), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	clayChip = s.Of(theme.Outline, s.Height(24), s.Padding(0, 8), s.Gap(4), theme.TextXS, s.BorderColor(theme.Clay.Alpha(0.35)), s.TextColor(theme.Clay),
		s.Hover(s.Background(theme.Clay.Alpha(0.1))))
	// Progress and trees are smaller cards of text-xs.
	smallCard = s.Of(s.Padding(10, 14), s.Radius(theme.RadiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.75)), s.Background(theme.Card.Alpha(0.55)), theme.TextXS)
	partPill  = s.Of(s.Gap(6), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), s.TextColor(s.Palette.Text))
	stagePill = s.Of(s.Gap(6), s.Padding(2, 10), s.Radius(999), s.BorderWidth(1), s.FontSize(11), s.NoShrink(true))
	small     = s.Of(s.FontSize(11), muted)
	clayDot   = s.Of(theme.Dot, s.Background(theme.Clay))
)

// discussionEntry is what a participant of a discussion said (DiscussionEntryRow).
func (v *view) discussionEntry(it *state.Item) {
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		e := val.GetDiscussion()
		synth := e.GetKind() == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS
		box, ava := entryBox, avatar
		if synth {
			box, ava = synthBox, synthAva
		}
		role := e.GetRole()
		for _, r := range v.info.Peek().GetDiscussion().GetModeSnapshot().GetRoles() {
			if r.GetId() == e.GetRole() && r.GetLabel() != "" {
				role = r.GetLabel()
			}
		}
		// The quote the pointer is on in the dock rings its entry (ring-1
		// ring-ring/60).
		ui.Column().Group().Style(box, s.When(func() bool { return v.hovered.Get() == it.ID }, s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Focus.Alpha(0.6)}))).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(8), s.Margin(0, 0, 10, 0)).Children(func() {
				ui.Box().Style(ava).Children(func() { icon.Agent(e.GetAgent(), 16) })
				ui.Row().Style(s.Grow(1), s.Wrap(true), s.Gap(6), s.MinWidth(0)).Children(func() {
					name := e.GetParticipantName()
					if name == "" {
						name = e.GetParticipantId()
					}
					ui.Text(name).Style(theme.TextSM, strong, s.TextColor(s.Palette.Text))
					if synth {
						ui.Row().Style(clayPill).Children(func() {
							icon.Of(icon.Crown, 12)
							ui.Text(stageOf(e))
						})
					}
					if role != "" {
						ui.Text(role).Style(rolePill)
					}
					if !synth {
						round := stageOf(e)
						if e.GetRound() > 0 {
							round = fmt.Sprintf("第 %d 轮 · %s", e.GetRound(), round)
						}
						ui.Text(round).Style(roundPill)
					}
					if e.GetModel() != "" {
						ui.Text(e.GetModel()).Style(small, codeFont, s.TextColor(s.Palette.TextMuted.Alpha(0.75))).Hidden(func() bool { return v.c.Size().Get().Width < theme.LaneBreak })
					}
				})
				if e.GetSession() != "" {
					node := e.GetNodeId()
					if node == "" {
						node = v.key.Node
					}
					ui.Row().Style(smallLink).Label("子会话").OnClick(func() { nav.Use().Go(nav.SessionOf(state.KeyOf(node, e.GetSession()))) }).Children(func() {
						ui.Text("子会话")
						icon.Of(icon.ArrowUpRight, 12)
					})
				}
			})
			v.capsules(e)
			v.quotable(it.ID, e.GetText(), nil)
			ui.Row().Style(s.Wrap(true), s.Justify(s.SpaceBetween), s.Gap(8), s.Margin(8, 0, 0, 0)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Margin(0, 0, 0, -4), hidden, s.When(func() bool { return !v.hover() }, s.Opacity(1))).Children(func() {
					v.copyButton("复制", func() string { return e.GetText() })
					v.rowTime(val.GetCreateTime(), true)
					if secs := float64(e.GetDurationMs()) / 1000; secs >= 0.1 {
						ui.Text(worklog.FormatElapsed(secs)).Style(small, s.FontFeatures("tnum"))
					}
				})
				if synth {
					v.saveAsPlan(e)
				}
			})
		})
		if synth {
			ui.Text("可继续发消息开始新一轮，或用 @成员 单独追问").Style(small, s.Margin(6, 0, 0, 0), s.Padding(0, 4))
		}
	})
}

// capsules are an entry's stance, confidence, vote and fields of its own.
func (v *view) capsules(e *nodev1.DiscussionEntry) {
	conf := confidences[strings.ToLower(e.GetConfidence())]
	vote := voteStatuses[e.GetStatus()]
	var extra []string
	for k := range e.GetFields() {
		if !slices.Contains(builtinFields, strings.ToUpper(k)) {
			extra = append(extra, k)
		}
	}
	slices.Sort(extra)
	if e.GetStance() == "" && conf == "" && vote == "" && len(extra) == 0 {
		return
	}
	ui.Row().Style(s.Wrap(true), s.Gap(6), s.Margin(0, 0, 10, 0)).Children(func() {
		if e.GetStance() != "" {
			ui.Row().Style(stance).Children(func() {
				ui.Text("立场")
				ui.Text(e.GetStance()).Style(s.TextColor(s.Palette.Text))
			})
		}
		if conf != "" {
			look := neutral
			switch strings.ToLower(e.GetConfidence()) {
			case "high":
				look = good
			case "medium":
				look = fair
			}
			ui.Text(conf).Style(look)
		}
		if vote != "" {
			look := neutral
			switch e.GetStatus() {
			case nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS:
				look = good
			case nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_BLOCKED:
				look = blocked
			}
			ui.Text(vote).Style(look, codeFont)
		}
		for _, k := range extra {
			ui.Row().Style(neutral, s.TextColor(s.Palette.Text)).Children(func() {
				ui.Text(k+":").Style(codeFont, muted)
				ui.Text(e.GetFields()[k])
			})
		}
	})
}

// saveAsPlan keeps a synthesis as a plan of the workspace, which the toast
// that says so opens.
func (v *view) saveAsPlan(e *nodev1.DiscussionEntry) {
	saving := ui.NewSignal(false)
	words := func() string {
		if saving.Get() {
			return "保存中…"
		}
		return "存为计划"
	}
	ui.Button("").Label(words).Style(clayChip).Disabled(saving).OnClick(func() {
		saving.Set(true)
		info := v.info.Peek()
		var res *nodev1.CreatePlanResponse
		v.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = v.act.Node(v.key.Node).Knowledge.CreatePlan(ctx, &nodev1.CreatePlanRequest{Workspace: info.GetWorkspace(), Title: info.GetTitle(), Body: e.GetText()})
			return err
		}, func(err error) {
			saving.Set(false)
			if err != nil {
				toast.Show(v.c, toast.Toast{Title: "存为计划失败", Description: toast.Message(err), Tone: toast.Error})
				return
			}
			plan := res.GetPlan()
			toast.Show(v.c, toast.Toast{Title: "已存为计划", Description: plan.GetTitle(), Tone: toast.Success, Action: "查看计划",
				OnAction: func() { v.h.OpenPlan(info.GetWorkspace(), plan.GetName()) }})
		})
	}).Children(func() {
		icon.Of(icon.BookmarkPlus, 12)
		ui.Text(words)
	})
}

// participantLooks are the faces of a participant's state.
var participantLooks = map[string]s.Attr{
	"needs_input": s.Of(s.BorderColor(s.Palette.Warning.Alpha(0.5)), s.Background(s.Palette.Warning.Alpha(0.1)), s.TextColor(s.Palette.Warning)),
	"stalled":     s.Of(s.BorderColor(theme.Amber.Alpha(0.4)), s.Background(theme.Amber.Alpha(0.1)), s.TextColor(theme.AmberText)),
	"failed":      s.Of(s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Background(s.Palette.Danger.Alpha(0.1)), s.TextColor(s.Palette.Danger)),
	"done":        s.Of(s.BorderColor(theme.Emerald.Alpha(0.3)), s.Background(theme.Emerald.Alpha(0.08))),
}

// discussionProgress is where a discussion's round stands
// (DiscussionProgressRow): each participant and its state.
func (v *view) discussionProgress(it *state.Item) {
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		p := val.GetDiscussionProgress()
		running, done := false, 0
		for _, x := range p.GetParticipants() {
			running = running || x.GetState() == "running" || x.GetState() == "needs_input" || x.GetState() == "stalled"
			if x.GetState() == "done" {
				done++
			}
		}
		ui.Column().Style(smallCard).Children(func() {
			ui.Row().Style(s.Gap(8), s.Margin(0, 0, 8, 0)).Children(func() {
				dot := s.Of(theme.Dot, s.Background(theme.Emerald))
				if running {
					dot = clayDot
				}
				ui.Box().Style(dot)
				title := p.GetPhaseName()
				if title == "" {
					title = "讨论进度"
				}
				if p.GetRound() > 0 {
					title = fmt.Sprintf("第 %d 轮 · %s", p.GetRound(), title)
				}
				ui.Text(title).Style(strong, s.TextColor(s.Palette.Text))
				ui.Text(fmt.Sprintf("%d/%d 完成", done, len(p.GetParticipants()))).Style(small, s.Margin(0, 0, 0, s.AutoMargin), s.FontFeatures("tnum"))
			})
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				for _, x := range p.GetParticipants() {
					badge := ui.Row().Style(partPill, participantLooks[x.GetState()]).Children(func() {
						icon.Agent(x.GetAgent(), 14)
						name := x.GetParticipantName()
						if name == "" {
							name = x.GetParticipantId()
						}
						ui.Text(name).Style(strong)
						stateMark(x.GetState())
						label, ok := participantOf[x.GetState()]
						if !ok {
							label = x.GetState()
						}
						ui.Text(label).Style(small)
					})
					if x.GetSession() != "" {
						node := x.GetNodeId()
						if node == "" {
							node = v.key.Node
						}
						badge.Style(pointer, s.Hover(s.BorderColor(theme.Clay.Alpha(0.45)), s.Background(s.Palette.SurfaceHover))).
							Label("查看 " + x.GetParticipantName() + " 的子会话").OnClick(func() { nav.Use().Go(nav.SessionOf(state.KeyOf(node, x.GetSession()))) })
					}
				}
			})
		})
	})
}

// stateMark is the mark of a participant's state.
func stateMark(st string) {
	switch st {
	case "running":
		ui.Box().Style(clayDot)
	case "done":
		icon.Of(icon.Check, 12).Style(s.TextColor(theme.Emerald))
	case "needs_input":
		icon.Of(icon.TriangleAlert, 12).Style(s.TextColor(s.Palette.Warning))
	case "stalled":
		icon.Of(icon.Clock, 12).Style(s.TextColor(theme.Amber))
	case "failed":
		icon.Of(icon.CircleX, 12).Style(s.TextColor(s.Palette.Danger))
	default:
		ui.Box().Style(theme.Dot, s.Background(s.Palette.TextMuted.Alpha(0.5)))
	}
}

// discussionGraph is a discussion's tree folded to its stages and what it
// produced (DiscussionGraphCard); its button opens the tree.
func (v *view) discussionGraph(it *state.Item) {
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		g := val.GetDiscussionGraph()
		active := g.GetActiveStage() >= 0 && int(g.GetActiveStage()) < len(g.GetStages())
		ui.Column().Style(smallCard).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(6), strong, s.TextColor(s.Palette.Text)).Children(func() {
					icon.Of(icon.GitFork, 14).Style(s.TextColor(theme.Clay))
					ui.Text("讨论树")
				})
				ui.Text(fmt.Sprintf("%d 个阶段 · %d 条发言", len(g.GetStages()), g.GetEntryCount())).Style(small, s.FontFeatures("tnum"))
				ui.Button("查看讨论树").Style(clayChip, s.Margin(0, 0, 0, s.AutoMargin)).OnClick(func() { v.h.OpenGraph(g) })
			})
			if len(g.GetStages()) > 0 {
				ui.Row().Style(s.Gap(4), s.Margin(8, 0, 0, 0), s.Overflow(s.ScrollX)).Children(func() {
					for i, st := range g.GetStages() {
						if i > 0 {
							icon.Of(icon.ArrowRight, 12).Style(s.TextColor(s.Palette.TextMuted.Alpha(0.5)))
						}
						on := active && i == int(g.GetActiveStage())
						look := s.Of(s.BorderColor(s.Palette.Border.Alpha(0.6)), s.BorderStyle(s.Dashed), s.Background(s.Palette.Background.Alpha(0.3)), s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
						switch {
						case on:
							look = s.Of(s.BorderColor(theme.Clay.Alpha(0.5)), s.Background(theme.Clay.Alpha(0.12)), strong, s.TextColor(theme.Clay))
						case !active || i < int(g.GetActiveStage()):
							look = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), s.TextColor(s.Palette.Text))
						}
						ui.Row().Style(stagePill, look).Children(func() {
							if on {
								ui.Box().Style(clayDot)
							}
							ui.Text(st)
						})
					}
				})
			}
			if len(g.GetArtifacts()) > 0 {
				ui.Row().Style(s.Wrap(true), s.Gap(6), s.Margin(8, 0, 0, 0)).Children(func() {
					ui.Text("产出：").Style(small, s.NoShrink(true))
					for _, path := range g.GetArtifacts() {
						parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
						name := path
						if len(parts) > 0 {
							name = parts[len(parts)-1]
						}
						ui.Row().Style(stagePill, codeFont, s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), s.TextColor(s.Palette.Text),
							pointer, s.Hover(s.BorderColor(theme.Clay.Alpha(0.45)), s.Background(theme.Clay.Alpha(0.1)), s.TextColor(theme.Clay))).
							Label(path).OnClick(func() { v.h.OpenFile(path, 0) }).Children(func() {
							icon.Of(icon.FileText, 12).Style(s.TextColor(theme.Clay))
							ui.Text(name).Style(oneLine)
						})
					}
				})
			}
		})
	})
}
