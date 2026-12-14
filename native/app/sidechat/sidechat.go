// Package sidechat hosts an independent session in another session's workbench.
package sidechat

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

type Hooks struct {
	Timeline func(panes.Props, state.SessionKey) timeline.Hooks
	Composer func(*state.App, state.Actions, state.SessionKey, timeline.Hooks)
	Title    func(*state.Session, func())
}

func Install(h Hooks) {
	panes.Register(layout.Sidechat, func(p panes.Props) { view(p, h) })
}

func sideKey(scope string) string    { return "trizano:sidechat:" + scope }
func draftScope(scope string) string { return "sidechat:new:" + scope }

// Older clients kept the only record of ownership in this window or device.
// Reconstruct it locally when the node's full session list arrives.
func Restore(m *state.App, act state.Actions) {
	st := store.Use()
	restore := func(n *state.Node) {
		byName := make(map[string]*state.Session)
		for _, se := range n.Sessions.Peek() {
			byName[se.Info.Peek().GetName()] = se
		}
		for _, host := range n.Sessions.Peek() {
			info := host.Info.Peek()
			if info.GetSideSessionOf() != "" {
				continue
			}
			key := sideKey(n.ID + "/" + info.GetName())
			selected, _ := st.Session.Get(key)
			recent, _ := st.Session.Get(key + ":recent")
			saved, _ := st.Local.Get(key + ":saved")
			var names, kept []string
			if recent != "" {
				_ = json.Unmarshal([]byte(recent), &names)
			}
			if saved != "" {
				_ = json.Unmarshal([]byte(saved), &kept)
			}
			for _, name := range slices.Concat(names, kept, []string{selected}) {
				side := byName[name]
				if side == nil || side == host {
					continue
				}
				s := side.Info.Peek()
				if s.GetSideSessionOf() != "" || s.GetParent() != nil || s.GetArchiveTime() != nil || s.GetWorkspace() != info.GetWorkspace() {
					continue
				}
				copy := proto.Clone(s).(*nodev1.Session)
				copy.SideSessionOf = info.GetName()
				side.Info.Set(copy)
			}
		}
	}
	for _, node := range m.Nodes.Peek() {
		restore(node)
	}
	ui.OnCleanup(act.OnNodeReloaded(func(id string, gone bool) {
		for _, node := range m.Nodes.Peek() {
			if node.ID == id && !gone {
				restore(node)
			}
		}
	}))
}

// Ask attaches a quote to the selected conversation, or the first draft.
func Ask(m *state.App, ps *layout.Panes, scope, itemID, text string) {
	Take(m, ps, scope, &annotations.Annotation{ItemID: itemID, Quote: text})
}

// Take moves a quote to the active side conversation or its first draft.
func Take(m *state.App, ps *layout.Panes, scope string, a *annotations.Annotation) {
	target := draftScope(scope)
	if se := ui.Untrack(func() *state.Session { return selected(m, ps, scope) }); se != nil {
		target = se.Key.Node + "/" + se.Info.Peek().GetName()
	}
	annotations.AddFrom(target, scope, a.ItemID, a.Quote, a.Note, a.Location)
	ps.Open(scope, layout.Sidechat)
}

var (
	pane   = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0))
	muted  = s.TextColor(s.Palette.TextMuted)
	header = s.Of(s.Height(36), s.NoShrink(true), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), theme.TextSM)
)

type chat struct {
	p      panes.Props
	ps     *layout.Panes
	dscope string
	side   *ui.Memo[*state.Session]
	busy   *ui.Signal[bool]
	rpc    state.Scope
}

func selected(m *state.App, ps *layout.Panes, scope string) *state.Session {
	id := ps.SideSession(scope)
	if id == "" {
		return nil
	}
	node, host, _ := strings.Cut(scope, "/")
	se := m.Session(state.KeyOf(node, id))
	if se == nil || !belongsHere(host, se.Info.Get()) {
		return nil
	}
	return se
}

func view(p panes.Props, hooks Hooks) {
	ps, st := panes.Use(), store.Use()
	k := &chat{p: p, ps: ps, dscope: draftScope(p.Scope), busy: ui.NewSignal(false), rpc: p.Act.Scope()}
	k.side = ui.NewMemo(func() *state.Session { return selected(p.M, ps, p.Scope) })
	side := k.side
	name := func() string {
		if se := side.Get(); se != nil {
			return se.Info.Get().GetName()
		}
		return ""
	}
	target := k.dscope
	if id := ui.Untrack(name); id != "" {
		target = p.Key.Node + "/" + id
	}
	k.moveDraft("sidechat:"+p.Scope, target)
	recentKey := sideKey(p.Scope) + ":recent"
	var recent []string
	raw, _ := st.Session.Get(recentKey)
	_ = json.Unmarshal([]byte(raw), &recent)
	ui.Watch(name, func(id, _ string) {
		if id == "" {
			return
		}
		recent = append([]string{id}, slices.DeleteFunc(recent, func(v string) bool { return v == id })...)
		saved, _ := json.Marshal(recent)
		st.Session.Set(recentKey, string(saved))
	})
	panes.Frame(p, layout.Sidechat, panes.FrameOptions{Actions: func() {
		panes.Button(icon.Plus, "新建侧栏对话").Disabled(k.busy.Get).OnClick(func() { k.bind("") })
	}}, func() {
		root := ui.Column().Style(pane)
		focus := keys.SideFocus()
		ui.Watch(func() bool {
			return ps.IsShown(p.Scope, layout.Sidechat) && (root.FocusWithin() || ps.View(p.Scope).Mode != layout.ModeColumns || ps.Layout(p.Scope).Maximized == layout.Sidechat)
		}, func(active, _ bool) {
			if active {
				focus.Set(p.Scope)
			} else if focus.Peek() == p.Scope {
				focus.Set("")
			}
		})
		ui.OnCleanup(func() {
			if focus.Peek() == p.Scope {
				focus.Set("")
			}
		})
		root.Children(func() {
			ui.DynamicOn(name, func(id string) {
				search := ui.NewSignal(false)
				inherit := ui.NewSignal(true)
				preview := ui.NewSignal(false)
				ui.Row().Style(header).Children(func() {
					k.history(id, func() []string { return recent })
					ui.DynamicOn(side.Get, func(se *state.Session) {
						if se == nil {
							if id == "" && p.Session.Info.Peek().GetAgent() != "discussion" {
								ui.Checkbox(inherit, "带上主会话快照").Label("带上主会话快照").Disabled(k.busy.Get)
							}
							return
						}
						status(se)
						toggle := func() { search.Set(!search.Peek()) }
						ui.Box().Style(s.MinWidth(0), s.Grow(1)).Children(func() { hooks.Title(se, toggle) })
						info := se.Info.Peek()
						if info.GetSideSessionOf() != "" && info.GetHandoff() != nil {
							label := fmt.Sprintf("快照 · 第 %d 轮", info.GetHandoff().GetCutoffTurn())
							ui.Button("").Label(label).Style(theme.Ghost, theme.ButtonXS, s.NoShrink(true)).
								OnClick(func() { preview.Set(!preview.Peek()) }).Children(func() {
								ui.Text(label).Style(theme.TextXS, muted)
								icon.Of(icon.ChevronDown, 12).Style(muted, s.When(preview.Get, s.Rotate(180)))
							})
						} else {
							ui.Text(func() string {
								info := se.Info.Get()
								if info.GetForkedAtTurn() > 0 {
									return fmt.Sprintf("分叉自第 %d 轮", info.GetForkedAtTurn())
								}
								return "独立提问"
							}).Style(theme.TextXS, muted, s.NoShrink(true))
						}
						panes.Button(icon.Search, "搜索侧栏对话").OnClick(toggle)
					})
				})
				ui.Show(preview, func() {
					ui.ScrollView().Style(s.MaxHeight(220), s.Padding(10, 16), theme.TextXS, theme.Mono, muted).Children(func() {
						ui.Text(side.Peek().Info.Peek().GetHandoff().GetPreview()).Selectable()
					})
				})
				k.where()
				if id == "" {
					k.start(inherit)
				} else {
					ui.DynamicOn(side.Get, func(se *state.Session) {
						if se == nil {
							ui.Box().Style(pane, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Show(func() bool { return p.M.Stream.Get() == state.Live }, func() { ui.Text("找不到这个会话") }, func() { icon.Spinner(16, "加载中") })
							})
							return
						}
						k.bound(se, hooks, search)
					})
				}
				ui.Watch(func() bool { return ps.View(p.Scope).Asked == layout.Sidechat && (id == "" || side.Get() != nil) }, func(asked, _ bool) {
					if asked {
						target := k.dscope
						if id != "" {
							target = p.Key.Node + "/" + id
						}
						composer.FocusInput(target)
						ps.Focused(p.Scope)
					}
				})
			})
		})
	})
}

func belongsHere(host string, info *nodev1.Session) bool {
	return info.GetName() != host && info.GetArchiveTime() == nil &&
		(info.GetSideSessionOf() == "" || info.GetSideSessionOf() == host)
}

func (k *chat) history(id string, recent func() []string) {
	p, st := k.p, store.Use()
	savedKey := sideKey(p.Scope) + ":saved"
	open := ui.NewSignal(false)
	m := ui.MenuBase(open)
	m.Trigger.Label("最近的侧栏对话").Disabled(k.busy.Get).Style(theme.Ghost, theme.ButtonIconXS).Children(func() { icon.Of(icon.History, 14) })
	m.Popup(func(panel ui.Element) {
		menu.Panel(panel, 288)
		panel.Style(s.MaxHeight(320))
		var saved []string
		raw, _ := st.Local.Get(savedKey)
		_ = json.Unmarshal([]byte(raw), &saved)
		// Also accept links stored by clients predating server-side ownership.
		legacy := slices.Concat(recent(), saved)
		var history []*state.Session
		for _, node := range p.M.Nodes.Peek() {
			if node.ID != p.Key.Node {
				continue
			}
			for _, se := range node.Sessions.Peek() {
				info := se.Info.Peek()
				if belongsHere(p.Session.Info.Peek().GetName(), info) && (info.GetSideSessionOf() != "" || slices.Contains(legacy, info.GetName())) {
					history = append(history, se)
				}
			}
		}
		slices.SortStableFunc(history, func(a, b *state.Session) int {
			return b.Info.Peek().GetUpdateTime().AsTime().Compare(a.Info.Peek().GetUpdateTime().AsTime())
		})
		for _, se := range history {
			name := se.Info.Peek().GetName()
			m.Item().Style(menu.Row()).Label(se.Info.Peek().GetTitle()).OnClick(func() { k.bind(name) }).Children(func() {
				status(se)
				ui.Text(func() string { return se.Info.Get().GetTitle() }).Style(s.MinWidth(0), s.Grow(1), s.SingleLine(true))
				if name == id {
					ui.Text("当前").Style(theme.TextXS, muted)
				}
			})
		}
		if len(history) == 0 {
			menu.Item(m, nil, "暂无侧栏对话").Disabled(true)
		}
	}, ui.Placement{Align: s.Start})
}

func status(se *state.Session) {
	sn := seen.Use()
	ui.DynamicOn(func() theme.Status {
		if st := sidebar.StatusOf(se.Info.Get()); st != 0 {
			return st
		}
		if sn.Unseen(se) {
			return theme.Completed
		}
		return 0
	}, func(st theme.Status) {
		if st == 0 {
			icon.Agent(se.Info.Peek().GetAgent(), 14)
		} else {
			sidebar.Dot(st)
		}
	})
}

func (k *chat) created(se *nodev1.Session) {
	k.moveDraft(k.dscope, k.p.Key.Node+"/"+se.GetName())
	k.bind(se.GetName())
}

func (k *chat) bind(name string) {
	k.ps.BindSide(k.p.Scope, name)
	k.ps.Open(k.p.Scope, layout.Sidechat)
}

// Once bound, the draft and pending approvals belong to the actual session.
// This also moves unsent drafts from versions that keyed them by the host.
func (k *chat) moveDraft(from, target string) {
	drafts := composer.UseDrafts()
	before := drafts.Of(from)
	if before.Text != "" || len(before.Attachments) > 0 || before.Prompt != nil {
		drafts.Update(target, func(d composer.Draft) composer.Draft {
			if d.Text != "" && before.Text != "" {
				d.Text += "\n"
			}
			d.Text += before.Text
			d.Attachments = append(slices.Clip(d.Attachments), before.Attachments...)
			if d.Prompt == nil {
				d.Prompt = before.Prompt
			}
			return d
		})
		drafts.Update(from, func(composer.Draft) composer.Draft { return composer.Draft{} })
	}
	for _, q := range annotations.Of(from).Peek() {
		annotations.AddFrom(target, k.p.Scope, q.ItemID, q.Quote, q.Note, q.Location)
	}
	annotations.Clear(from)
}

func (k *chat) bound(se *state.Session, h Hooks, search *ui.Signal[bool]) {
	p := k.p
	scope := p.Key.Node + "/sessions/" + se.Key.Session
	sn := seen.Use()
	ui.Show(func() bool { return k.ps.IsShown(p.Scope, layout.Sidechat) }, func() {
		ui.Watch(func() uint64 { return se.Info.Get().GetRev() }, func(rev, _ uint64) { sn.Mark(se.Key, rev) })
	})
	of := h.Timeline(p, se.Key)
	of.SideScope = p.Scope
	of.SearchOpen = search
	of.AskSide, of.Fork, of.Handoff = nil, nil, nil
	of.QuoteToMain = func(item, text string) {
		annotations.AddFrom(p.Scope, scope, item, text, "", nil)
		k.ps.Maximize(p.Scope, "")
		if k.ps.View(p.Scope).Mode != layout.ModeColumns {
			k.ps.SetAway(p.Scope, true)
		}
		composer.FocusInput(p.Scope)
	}
	ui.Column().Style(pane).Children(func() { timeline.View(p.M, p.Act, se.Key, of) })
	h.Composer(p.M, p.Act, se.Key, of)
}

func (k *chat) start(inherit *ui.Signal[bool]) {
	p := k.p
	if p.Session.Info.Peek().GetAgent() == "discussion" {
		ui.Text("讨论室暂不支持侧栏对话").Style(theme.TextSM, muted)
		return
	}
	var node *state.Node
	for _, candidate := range p.M.Nodes.Peek() {
		if candidate.ID == p.Key.Node {
			node = candidate
			break
		}
	}
	if node == nil {
		return
	}
	picked := ui.NewSignalFunc[*settings.NewSessionPrefs](nil, nil)
	choice := ui.NewMemoFunc(func() *settings.NewSessionPrefs {
		if v := picked.Get(); v != nil {
			return v
		}
		info := p.Session.Info.Get()
		return &settings.NewSessionPrefs{Agent: info.GetAgent(), Model: info.GetModel(), Options: info.GetOptions(), Mode: info.GetMode(), Plan: info.GetPlan()}
	}, nil)
	agent := ui.NewMemo(func() *nodev1.Agent {
		for _, v := range node.Agents.Get() {
			if v.GetId() == choice.Get().Agent {
				return v
			}
		}
		return nil
	})
	c := ui.Current()
	fail := func(err error) {
		toast.Show(c, toast.Toast{Title: "无法创建侧栏对话", Description: toast.Message(err), Tone: toast.Error})
	}
	qs := annotations.Of(k.dscope)
	ui.Column().Style(pane, s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 16)).Children(func() {
		ui.Text(func() string {
			if inherit.Get() {
				return "首次发送时截取主会话上下文。追问沿用这份快照，长对话优先保留近期内容。"
			}
			return "仅带上你引用的片段和已附加的笔记、计划。"
		}).Style(muted, theme.TextXS, s.TextAlign(s.Center), s.MaxWidth(288))
	})
	slots := composer.StartSlots(p.Act, node, choice, picked, agent)
	slots.Above = func(*state.Session) {
		timeline.SourceHint(k.dscope, k.dir)
		ui.Show(func() bool { return len(qs.Get()) > 0 }, k.chips)
	}
	ui.Column().Style(s.Padding(0, 16, 12, 16)).Children(func() {
		composer.StartView(p.M, p.Act, &composer.Start{
			Node: node.ID, Scope: k.dscope,
			Hooks:     composer.Hooks{SideScope: p.Scope, Extra: func(*state.Session) bool { return len(qs.Get()) > 0 }},
			Workspace: func() string { return p.Workspace.Get().GetName() },
			Agent:     func() string { return choice.Get().Agent },
			Disabled:  func() bool { return k.busy.Get() || agent.Get() == nil },
			Placeholder: func() string {
				if len(qs.Get()) > 0 {
					return "就所选片段提问…"
				}
				if inherit.Get() {
					return "接着主会话提问…"
				}
				return "输入独立问题…"
			},
			Send: func(text string, attachments []string, done func(bool)) {
				k.busy.Set(true)
				ch, info := choice.Peek(), p.Session.Info.Peek()
				body, sent := annotations.Outgoing(k.dscope, text)
				title := annotations.Excerpt(text, 50)
				if title == "" {
					title = info.GetTitle() + " · 侧栏"
				}
				req := &nodev1.CreateSessionRequest{
					Workspace: info.GetWorkspace(), WorktreePath: info.GetWorktreePath(), ReadOnly: info.GetReadOnly(),
					KnowledgePins: slices.Clone(info.GetKnowledgePins()),
					SideSessionOf: info.GetName(), SkipSideContext: !inherit.Peek(),
					Agent: ch.Agent, Model: ch.Model, Mode: ch.Mode, Options: ch.Options, Plan: ch.Plan, Text: body, Title: title, Attachments: attachments,
				}
				var res *nodev1.CreateSessionResponse
				k.rpc.Do(func(ctx context.Context) (err error) {
					res, err = p.Act.Node(node.ID).Sessions.CreateSession(ctx, req)
					return err
				}, func(err error) {
					k.busy.Set(false)
					if err != nil {
						fail(err)
						done(false)
						return
					}
					se := res.GetSession()
					p.Act.PutSession(node.ID, se)
					if se.GetState() == nodev1.SessionState_SESSION_STATE_FAILED {
						done(false)
						toast.Show(c, toast.Toast{Title: "首条消息发送失败，草稿已保留", Description: se.GetError(), Tone: toast.Error})
					} else {
						sent()
						done(true)
					}
					k.created(se)
				})
			},
		}, slots)
	})
}
