package ide

import (
	"context"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// recentChats is how many of the workspace's conversations the new chat
// offers going back to.
const recentChats = 5

var (
	// The chat's header: h-9 gap-1 border-b ps-1.5 pe-1.
	agentHead = s.Of(row, s.Height(36), s.NoShrink(true), s.Gap(4), s.Padding(0, 4, 0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// Its title: h-7 gap-1.5 rounded-md px-1.5 text-sm.
	agentTitle = s.Of(bare, s.Height(28), s.MinWidth(0), s.Gap(6), s.Padding(0, 6), s.Radius(theme.RadiusMD), theme.TextSM, s.TextAlign(s.Start), hoverable)
	// A conversation in a list: h-7 gap-2 rounded-md px-2 text-sm.
	chatRow = s.Of(bare, s.Width(s.Fill), s.Height(28), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusMD), theme.TextSM, s.TextAlign(s.Start), hoverable)
	// The new chat: px-4 pb-3, its words over the composer.
	newChatBox = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(0, 16, 12, 16))
)

// agentPanel is the agent's chat on the window's side: a conversation of the
// workspace with its timeline and composer, or a composer that starts one
// (IdeAgentPanel).
func (b *bench) agentPanel() {
	sessions := ui.NewMemoFunc(func() []*state.Session {
		for _, n := range b.m.Nodes.Get() {
			if n.ID == b.node {
				for _, se := range n.Sessions.Get() {
					se.Info.Get()
				}
				return model.WorkspaceSessions(n.Sessions.Get(), b.projectName)
			}
		}
		return nil
	}, slices.Equal)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background)).Children(func() {
		b.agentHeader(sessions)
		root := b.ws.Peek().GetPath()
		ui.Row().Style(row, s.Gap(6), s.Padding(4, 12), theme.TextXS, muted).Tooltip(root).Children(func() {
			icon.Of(icon.FolderOpen, 14).Style(s.NoShrink(true))
			ui.Text(root).Style(oneLine, grow).TruncateStart()
		})
		ui.DynamicOn(func() string { return b.place.Get().Session }, func(session string) {
			if session == "" {
				b.newChat(sessions)
				return
			}
			b.chat(state.KeyOf(b.node, session))
		})
	})
}

// onSession shows another session of the workspace in the panel, or the new
// chat for "" (replacing the route, as the web does).
func (b *bench) onSession(session string) {
	r := Link(b.node, b.projectName, session)
	if session == "" {
		r.Worktree = b.worktree
	}
	b.n.Replace(r)
}

// sessionLine is a conversation as the title menu and the new chat's recent
// list show it: its agent, its title, and what it needs or when it was last
// active.
func sessionLine(se *state.Session, current func() bool) {
	info := se.Info
	icon.Agent(info.Peek().GetAgent(), 14)
	ui.Text(func() string { return info.Get().GetTitle() }).Style(grow, oneLine)
	ui.DynamicOn(func() [2]any {
		st := sidebar.StatusOf(info.Get())
		return [2]any{current(), st}
	}, func(v [2]any) {
		switch st := v[1].(theme.Status); {
		case v[0].(bool):
			icon.Of(icon.Check, 14).Style(s.TextColor(s.Palette.Accent), s.NoShrink(true)).Label("当前对话")
		case st != 0:
			sidebar.Dot(st)
		default:
			ui.Text(func() string { return sidebar.Ago(info.Get().GetUpdateTime().AsTime(), time.Now()) }).Style(s.NoShrink(true), theme.TextXS, muted)
		}
	})
}

func (b *bench) agentHeader(sessions *ui.Memo[[]*state.Session]) {
	current := func() *state.Session { return b.session.Get() }
	open := ui.NewSignal(false)
	ui.Row().Style(agentHead).Children(func() {
		mb := ui.MenuBase(open)
		mb.Trigger.Label("对话").Style(agentTitle, s.When(open, lit)).Children(func() {
			ui.DynamicOn(func() string {
				if se := current(); se != nil {
					return se.Info.Get().GetAgent()
				}
				return ""
			}, func(agent string) {
				if agent != "" {
					icon.Agent(agent, 14)
				}
			})
			ui.Text(func() string {
				switch se := current(); {
				case b.place.Get().Session == "":
					return "新对话"
				case se == nil:
					return "找不到这个会话"
				default:
					return se.Info.Get().GetTitle()
				}
			}).Style(oneLine, s.FontWeight(s.Medium))
			icon.Of(icon.ChevronDown, 14).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
		})
		mb.Popup(func(p ui.Element) {
			menu.Panel(p, 288)
			p.Style(s.MaxHeight(320))
			list := sessions.Peek()
			if len(list) == 0 {
				menu.Item(mb, nil, "这个工作区还没有对话").Disabled(true)
				return
			}
			for _, se := range list {
				mb.Item().Style(menu.Row()).FocusRing(false).Label(se.Info.Peek().GetTitle()).OnClick(func() { b.onSession(se.Key.Session) }).Children(func() {
					sessionLine(se, func() bool { return b.place.Get().Session == "sessions/"+se.Key.Session })
				})
			}
		}, ui.Placement{Align: s.Start})
		ui.Button("").Label("新对话").Tooltip("新对话").Style(theme.Ghost, theme.ButtonIconXS, s.Margin(0, 0, 0, s.AutoMargin), s.TextColor(s.Palette.TextMuted)).OnClick(func() { b.onSession("") }).Children(func() { icon.Of(icon.Plus, 14) })
	})
}

// chat is a conversation of the panel: the timeline and the composer the
// Agents window shows for it.
func (b *bench) chat(key state.SessionKey) {
	se := ui.NewMemo(func() *state.Session { return b.m.Session(key) })
	ui.Watch(func() uint64 { return se.Get().Info.Get().GetRev() }, func(rev, _ uint64) { seen.Use().Mark(key, rev) })
	ui.DynamicOn(func() bool { return se.Get() != nil }, func(found bool) {
		if !found {
			ui.Column().Style(centered, s.Grow(1)).Children(func() {
				ui.Show(func() bool { return b.m.Stream.Get() == state.Live }, func() { ui.Text("找不到这个会话") }, func() { icon.Spinner(16, "加载中") })
			})
			return
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() { b.hooks.Timeline(key) })
			b.hooks.Composer(key)
		})
	})
}

func newChatScope(wsKey string) string { return "ide-new:" + wsKey }

// newChat starts a conversation in the workspace; its draft is the
// workspace's, kept while the panel shows another conversation.
func (b *bench) newChat(sessions *ui.Memo[[]*state.Session]) {
	node := b.window.nodeOf(b.node)
	scope := newChatScope(b.wsKey)
	drafts := composer.UseDrafts()
	quotes := annotations.Of(scope)
	picked := ui.NewSignalFunc[*settings.NewSessionPrefs](nil, nil)
	choice := ui.NewMemoFunc(func() *settings.NewSessionPrefs {
		if p := picked.Get(); p != nil {
			return p
		}
		return NewChatChoice(sessions.Get(), b.set.Prefs(b.node).Get(), node.Agents.Get())
	}, nil)
	agent := ui.NewMemo(func() *nodev1.Agent {
		c := choice.Get()
		if c == nil {
			return nil
		}
		for _, a := range node.Agents.Get() {
			if a.GetId() == c.Agent {
				return a
			}
		}
		return nil
	})
	change := func(edit func(*settings.NewSessionPrefs)) {
		v := *choice.Peek()
		edit(&v)
		picked.Set(&v)
	}
	idle := func() bool { return false }
	slots := composer.Slots{
		Above: func(*state.Session) {
			timeline.QuoteDock(b.m, scope, b.node, b.projectName, func(a *annotations.Annotation) {
				b.files.OpenQuote(scope, b.wsKey, a)
			}, timeline.Reassign{Show: func(key state.SessionKey) { b.onSession(key.Session) }})
		},
		Model: func(_ *state.Session, f composer.Footer) {
			ui.Show(func() bool { return agent.Get() != nil }, func() {
				composer.ModelPicker(b.act, node, func() composer.Choice {
					v := choice.Get()
					return composer.Choice{Agent: v.Agent, Model: v.Model, Options: v.Options}
				}, func(next composer.Choice) {
					change(func(v *settings.NewSessionPrefs) {
						if next.Agent != v.Agent {
							// Another agent starts in its own default mode, not planning.
							for _, a := range node.Agents.Peek() {
								if a.GetId() == next.Agent {
									v.Mode, v.Plan = a.GetDefaultMode(), false
								}
							}
						}
						v.Agent, v.Model, v.Options = next.Agent, next.Model, next.Options
					})
				}, composer.PickerOptions{Busy: idle, Footer: f})
			})
		},
		Mode: func(_ *state.Session, f composer.Footer) {
			ui.DynamicOn(agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					composer.ModeMenu(a, func() string { return choice.Get().Mode }, func(mode string) { change(func(v *settings.NewSessionPrefs) { v.Mode = mode }) }, idle, f)
				}
			})
		},
		Plan: func(_ *state.Session, f composer.Footer) {
			ui.DynamicOn(agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					composer.PlanToggle(a, func() bool { return choice.Get().Plan }, func(plan bool) { change(func(v *settings.NewSessionPrefs) { v.Plan = plan }) }, idle, f)
				}
			})
		},
	}
	ui.Column().Style(newChatBox).Children(func() {
		scroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).DragAxis(s.Vertical)
		scroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(16), s.Padding(16, 0), s.MinHeight(func() s.Length { return s.Px(scroll.Size().Get().Height) })).Children(func() {
				ui.Text(func() string { return "在「" + b.ws.Get().GetTitle() + "」中开始新对话" }).Style(s.TextAlign(s.Center), theme.TextSM, muted)
				ui.Show(func() bool { return len(sessions.Get()) > 0 }, func() {
					ui.Column().Children(func() {
						ui.Text("最近的对话").Style(s.Padding(0, 8, 4, 8), theme.TextXS, muted)
						ui.Dynamic(func() {
							for _, se := range sessions.Get()[:min(recentChats, len(sessions.Get()))] {
								ui.ButtonBase().Label(se.Info.Peek().GetTitle()).Style(chatRow).OnClick(func() { b.onSession(se.Key.Session) }).Children(func() {
									sessionLine(se, func() bool { return false })
								})
							}
						})
					})
				})
			})
		})
		composer.StartView(b.m, b.act, &composer.Start{
			Node: b.node, Scope: scope,
			Hooks: composer.Hooks{
				Outbox: b.hooks.Outbox,
				Extra:  func(*state.Session) bool { return len(quotes.Get()) > 0 },
				Outgoing: func(_ *state.Session, text string) (string, func()) {
					return annotations.Outgoing(scope, text)
				},
			},
			Workspace: func() string { return b.wsName },
			Agent: func() string {
				if c := choice.Get(); c != nil {
					return c.Agent
				}
				return ""
			},
			Placeholder: func() string {
				if a := agent.Get(); a != nil {
					return fmt.Sprintf("向 %s 描述你的任务…", a.GetTitle())
				}
				return "这台机器上没有可用的智能体"
			},
			Disabled: func() bool { return agent.Get() == nil },
			Send: func(text string, attachments []string, done func(bool)) {
				ch := choice.Peek()
				draft, sent := drafts.Of(scope), quotes.Peek()
				var res *nodev1.CreateSessionResponse
				b.hooks.Outbox.Do(func(ctx context.Context) (err error) {
					res, err = b.act.Node(b.node).Sessions.CreateSession(ctx, &nodev1.CreateSessionRequest{Workspace: b.projectName, WorktreePath: b.worktree, Agent: ch.Agent, Model: ch.Model, Mode: ch.Mode, Plan: ch.Plan,
						Options: ch.Options, Text: text, Attachments: attachments})
					return err
				}, func(err error) {
					if err != nil {
						toast.Show(b.c, toast.Toast{Title: "创建会话失败，重试前请核对最近对话", Description: toast.Message(err), Tone: toast.Error})
						done(false)
						return
					}
					// The panel finds it in the model at once, instead of after its
					// created event comes by.
					se := res.GetSession()
					b.act.PutSession(b.node, se)
					// The node can create a session but fail to start its first
					// turn. Keep the retry in that session's own composer.
					if se.GetState() == nodev1.SessionState_SESSION_STATE_FAILED {
						dest := b.node + "/" + se.GetName()
						drafts.Update(dest, func(composer.Draft) composer.Draft { return draft })
						annotations.Of(dest).Set(sent)
						toast.Show(b.c, toast.Toast{Title: "首条消息发送失败，草稿已保留在新会话中", Description: se.GetError(), Tone: toast.Error})
					}
					done(true)
					route := b.n.Current()
					place, ok := PlaceOf(route)
					if route.Page == nav.IDE && ok && place.Node == b.node && place.Workspace == b.projectName && place.Worktree == b.worktree && place.Session == "" {
						b.onSession(se.GetName())
					}
				})
			},
		}, slots)
	})
}

// auxSide is the chat's side of the window: a handle to drag its width, and
// the panel, which stays made while it is folded away.
func (b *bench) auxSide() {
	l := b.lay
	swapped := func() bool { return b.set.IDESideBarLocation.Get() == settings.SideRight }
	at := func(offset float32) float64 {
		avail := float64(b.row.Size().Peek().Width) - 2
		if b.set.IDEActivityBarLocation.Peek() == settings.BarDefault {
			avail -= activityWidth
		}
		side := 0.0
		if l.Sidebar.Peek() {
			side = b.fitted.Peek().sidebar
		}
		room := min(auxMax, max(auxMin, avail-editorMin-side))
		d := -float64(offset)
		if swapped() {
			d = -d
		}
		return clamp(b.fitted.Peek().aux+d, auxMin, room)
	}
	ui.Show(l.Aux.Get, func() {
		panes.Handle(true, "调整对话宽度", func(offset float32) { b.auxLive.Set(at(offset)) }, func(offset float32) {
			v := at(offset)
			b.auxLive.Set(0)
			layout.Set(l, l.AuxWidth, v)
		})
	})
	ui.Column().Role(ui.RoleRegion).Label("智能体对话").Style(auxBox, s.Dynamic(func() s.Attr {
		if swapped() {
			return s.BorderWidth(0, 1, 0, 0)
		}
		return s.BorderWidth(0, 0, 0, 1)
	}), s.Width(func() s.Length {
		if live := b.auxLive.Get(); live > 0 {
			return s.Px(float32(live))
		}
		return s.Px(float32(b.fitted.Get().aux))
	})).Hidden(func() bool { return !l.Aux.Get() }).Children(b.agentPanel)
}
