package session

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
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// handoffRequest is the session whose context to hand off, up to cutoff
// turns (0 for all), the agent to start with ("" for the dialog's pick), and
// what shows the session made, nil to go to it.
type handoffRequest struct {
	key     state.SessionKey
	cutoff  int32
	agent   string
	created func(state.SessionKey)
}

// Handoff opens the handoff of a session's context to a new session of
// another agent, machine or workspace (HandoffDialog).
func Handoff(c *ui.Context, key state.SessionKey, cutoff int32, agent string, created func(state.SessionKey)) {
	hosts[c].handoff.Set(&handoffRequest{key, cutoff, agent, created})
}

var (
	fieldName = s.Of(theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
	// An agent: rounded-lg border px-3 py-2 gap-2.5 text-sm; chosen, the
	// primary's border on it at 10%.
	agentCard = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextSM, s.TextColor(s.Palette.Text.Alpha(0.9)), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	chosenLook = s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.Accent.Alpha(0.1))))
	twoCols    = s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8))
	noAgents   = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// The models: max-h-44 rounded-lg border bg-card p-1; a model
	// rounded-md px-2.5 py-1.5, the one in use on the accent.
	modelBox  = s.Of(s.MaxHeight(176), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	modelRow  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(6, 10), s.Radius(theme.RadiusMD), s.Background(s.Transparent), s.BorderWidth(0), theme.TextSM, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	modelOn   = s.Of(s.Background(s.Palette.SurfaceHover), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
	tag       = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
	advanced  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	moreBox   = s.Of(s.Margin(10, 0, 0, 0), s.Gap(10), s.Padding(12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.25)))
	nodePill  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	wsPicker  = s.Of(s.Height(32), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), theme.TextXS)
	rotated   = s.Rotate(90)
	wrapRow   = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))
	fieldPair = s.Gap(4)
)

// available are a node's agents that can start a session.
func available(n *state.Node) []*nodev1.Agent {
	return slices.DeleteFunc(slices.Clone(n.Agents.Get()), func(a *nodev1.Agent) bool { return a.GetUnavailableReason() != "" })
}

// shortModelTitle is a model's title without "Claude ".
func shortModelTitle(m *nodev1.AgentModel) string {
	t := m.GetTitle()
	if t == "" {
		t = m.GetId()
	}
	return strings.TrimPrefix(t, "Claude ")
}

func handoffDialog(h *host, r *handoffRequest) {
	m := h.m
	source := ui.Untrack(func() *state.Node { return nodeOf(m, r.key.Node) })
	info := h.m.Session(r.key).Info.Peek()
	close := func() { h.handoff.Set(nil) }

	// The defaults as the dialog opens: the session's machine and workspace,
	// the agent asked for, else another than the session's.
	src := ui.Untrack(func() []*nodev1.Agent { return available(source) })
	picked := slices.IndexFunc(src, func(a *nodev1.Agent) bool { return r.agent != "" && a.GetId() == r.agent })
	if picked < 0 {
		picked = slices.IndexFunc(src, func(a *nodev1.Agent) bool { return a.GetId() != info.GetAgent() })
	}
	agent, model := info.GetAgent(), ""
	if picked < 0 && len(src) > 0 {
		picked = 0
	}
	if picked >= 0 {
		agent, model = src[picked].GetId(), src[picked].GetDefaultModel()
	}
	targetNode := ui.NewSignal(r.key.Node)
	targetWorkspace := ui.NewSignal(info.GetWorkspace())
	targetAgent := ui.NewSignal(agent)
	targetModel := ui.NewSignal(model)
	submitting := ui.NewSignal(false)
	more := ui.NewSignal(false)

	onlineNodes := ui.NewMemoFunc(func() []*state.Node {
		return slices.DeleteFunc(slices.Clone(m.Nodes.Get()), func(n *state.Node) bool { return !online(n) })
	}, slices.Equal)
	target := ui.NewMemo(func() *state.Node { return nodeOf(m, targetNode.Get()) })
	agents := ui.NewMemoFunc(func() []*nodev1.Agent { return available(target.Get()) }, slices.Equal)
	chosen := ui.NewMemo(func() *nodev1.Agent {
		list := agents.Get()
		if i := slices.IndexFunc(list, func(a *nodev1.Agent) bool { return a.GetId() == targetAgent.Get() }); i >= 0 {
			return list[i]
		}
		if len(list) > 0 {
			return list[0]
		}
		return nil
	})
	models := ui.NewMemoFunc(func() []*nodev1.AgentModel {
		return slices.DeleteFunc(slices.Clone(chosen.Get().GetModels()), func(m *nodev1.AgentModel) bool { return m.GetHidden() })
	}, slices.Equal)
	selectNode := func(id string) {
		targetNode.Set(id)
		next := nodeOf(m, id)
		ws := info.GetWorkspace()
		if id != r.key.Node {
			ws = ""
			if list := next.Workspaces.Peek(); len(list) > 0 {
				ws = list[0].GetName()
			}
		}
		targetWorkspace.Set(ws)
		list := available(next)
		i := slices.IndexFunc(list, func(a *nodev1.Agent) bool { return a.GetId() == targetAgent.Peek() })
		if i < 0 && len(list) > 0 {
			i = 0
		}
		targetAgent.Set("")
		targetModel.Set("")
		if i >= 0 {
			targetAgent.Set(list[i].GetId())
			targetModel.Set(list[i].GetDefaultModel())
		}
	}
	submit := func() {
		req := &hubv1.HandoffSessionRequest{
			SourceNode: r.key.Node, SourceSession: info.GetName(), CutoffTurn: r.cutoff,
			TargetNode: targetNode.Peek(), TargetWorkspace: targetWorkspace.Peek(), TargetAgent: chosen.Peek().GetId(), TargetModel: targetModel.Peek(),
		}
		submitting.Set(true)
		var res *hubv1.HandoffSessionResponse
		h.scope.Do(func(ctx context.Context) (err error) {
			res, err = h.act.Hub().Orchestration.HandoffSession(ctx, req)
			return err
		}, func(err error) {
			submitting.Set(false)
			h.attempt("无法交接上下文", func() {
				h.act.PutSession(res.GetTargetNode(), res.GetSession())
				close()
				made := state.KeyOf(res.GetTargetNode(), res.GetSession().GetName())
				if r.created != nil {
					r.created(made)
				} else {
					h.nav.Go(nav.SessionOf(made))
				}
			})(err)
		})
	}

	frame(h.c, "上下文交接", 512, close, func(wide func() bool) {
		dialogHeader(wide, func() { icon.Of(icon.ArrowRightLeft, 16).Style(s.TextColor(s.Palette.Accent)) }, "上下文交接（Context Handoff）", func() string {
			if r.cutoff > 0 {
				return fmt.Sprintf("按确定性规则无损打包截至第 %d 轮的上下文（0 额外 Token），在新会话中继续执行，原会话保持不变。", r.cutoff)
			}
			return "按确定性规则无损打包当前会话上下文（0 额外 Token），在新会话中继续执行，原会话保持不变。"
		})
		dialogPanel(s.Gap(16), func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text("目标智能体").Style(fieldName)
				ui.Show(func() bool { return len(agents.Get()) == 0 }, func() {
					ui.Text("该节点没有可用的智能体").Style(noAgents)
				}, func() {
					ui.Box().Style(twoCols).Children(func() {
						ui.For(agents.Get, func(a *nodev1.Agent) string { return a.GetId() }, func(a *nodev1.Agent) {
							on := func() bool { return chosen.Get().GetId() == a.GetId() }
							ui.Button("").Label(a.GetTitle()).Style(agentCard, s.When(on, chosenLook)).OnClick(func() {
								targetAgent.Set(a.GetId())
								targetModel.Set(a.GetDefaultModel())
							}).Children(func() {
								icon.Agent(a.GetId(), 16)
								ui.Text(a.GetTitle()).Style(s.Grow(1), oneLine, s.FontWeight(s.Medium))
								icon.Of(icon.Check, 14).Style(s.TextColor(s.Palette.Accent)).Hidden(func() bool { return !on() })
							})
						})
					})
				})
			})
			ui.Show(func() bool { return len(models.Get()) > 0 }, func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text("模型").Style(fieldName)
					ui.ScrollView().Style(modelBox).Children(func() {
						ui.For(models.Get, func(md *nodev1.AgentModel) string { return md.GetId() }, func(md *nodev1.AgentModel) {
							on := func() bool {
								id := targetModel.Get()
								if id == "" {
									id = chosen.Get().GetDefaultModel()
								}
								return id == md.GetId()
							}
							ui.Button("").Label(shortModelTitle(md)).Style(modelRow, s.When(on, modelOn)).OnClick(func() { targetModel.Set(md.GetId()) }).Children(func() {
								ui.Text(shortModelTitle(md)).Style(s.Grow(1), oneLine)
								ui.Text("默认").Style(tag).Hidden(func() bool { return md.GetId() != chosen.Get().GetDefaultModel() })
								icon.Of(icon.Check, 14).Style(s.TextColor(s.Palette.Accent)).Hidden(func() bool { return !on() })
							})
						})
					})
				})
			})
			ui.Show(func() bool { return len(onlineNodes.Get()) > 1 || len(target.Get().Workspaces.Get()) > 1 }, func() {
				ui.Column().Children(func() {
					ui.Button("").Label("高级选项").Style(advanced).OnClick(func() { more.Set(!more.Peek()) }).Children(func() {
						icon.Of(icon.ChevronRight, 14).Style(s.When(more.Get, rotated))
						ui.Text(func() string {
							if len(onlineNodes.Get()) > 1 {
								return "高级选项：切换目标机器与工作区（当前：" + target.Get().Info.Get().GetTitle() + "）"
							}
							return "高级选项：切换目标工作区"
						})
					})
					ui.Show(more.Get, func() {
						ui.Column().Style(moreBox).Children(func() {
							ui.Show(func() bool { return len(onlineNodes.Get()) > 1 }, func() {
								ui.Row().Style(wrapRow).Children(func() {
									ui.For(onlineNodes.Get, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
										ui.Button("").Label(func() string { return n.Info.Get().GetTitle() }).Style(nodePill, s.When(func() bool { return targetNode.Get() == n.ID }, chosenLook)).
											OnClick(func() { selectNode(n.ID) }).Children(func() {
											icon.Of(icon.Server, 12)
											ui.Text(func() string { return n.Info.Get().GetTitle() })
										})
									})
								})
							})
							ui.Column().Style(fieldPair).Children(func() { workspacePicker(target, targetWorkspace) })
						})
					})
				})
			})
		})
		dialogFooter(wide, func(tall func() s.Attr) {
			ui.Button("取消").Style(theme.Outline, s.Dynamic(tall)).OnClick(close)
			ui.Button(func() string {
				if submitting.Get() {
					return "正在交接…"
				}
				return "开始交接"
			}).Style(theme.Primary, s.Dynamic(tall)).Disabled(func() bool { return chosen.Get() == nil || targetWorkspace.Get() == "" || submitting.Get() }).OnClick(submit)
		})
	})
}

// workspacePicker is the select of the target machine's workspaces, each
// as "title (path)", into ws.
func workspacePicker(target *ui.Memo[*state.Node], ws *ui.Signal[string]) {
	ui.Text("目标工作区").Style(theme.TextXS, s.TextColor(s.Palette.TextMuted))
	labelOf := func(w *nodev1.Workspace) string { return w.GetTitle() + " (" + w.GetPath() + ")" }
	labels := ui.NewMemoFunc(func() []string {
		var out []string
		for _, w := range target.Get().Workspaces.Get() {
			out = append(out, labelOf(w))
		}
		return out
	}, slices.Equal[[]string])
	label := ui.NewMemo(func() string {
		if w := workspaceOf(target.Get(), ws.Get()); w != nil {
			return labelOf(w)
		}
		return ""
	})
	picked := ui.NewSignal(label.Peek())
	ui.Watch(label.Get, func(l, _ string) { picked.Set(l) })
	ui.Watch(picked.Get, func(l, _ string) {
		for _, w := range target.Peek().Workspaces.Peek() {
			if labelOf(w) == l {
				ws.Set(w.GetName())
			}
		}
	})
	ui.Select(picked, labels).Label("目标工作区").Style(wsPicker)
}
