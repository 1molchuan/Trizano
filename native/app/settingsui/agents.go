package settingsui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A machine's agents and its custom ones: gap-6.
	nodeAgentsBox = s.Gap(24)
	// The badges of an agent: its version secondary, font-normal muted; "不可用"
	// warning.
	versionBadge = s.Of(theme.BadgeSecondary, s.FontWeight(s.Regular), muted)
	warnBadge    = s.Of(s.Background(theme.WarningBadge), s.TextColor(theme.WarningForeground))
	idBadge      = s.Of(versionBadge, mono)
	// 高级: mt-1.5 gap-1 text-xs muted till hovered, its chevron size-3.5
	// turned a quarter while open.
	advanced = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Margin(6, 0, 0, 0), theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	// Its panel: pt-3 gap-2; the executable's field h-8, at most max-w-md
	// from sm; the selects in two columns from sm, at most max-w-lg, gap-3,
	// mt-2 border-t pt-3, each select h-8 rounded-md px-2 text-xs.
	advancedBox = s.Of(s.Padding(12, 0, 0, 0), s.Gap(8))
	commandRow  = s.Of(s.Direction(s.Horizontal), s.Gap(8))
	defaults    = s.Of(s.Margin(8, 0, 0, 0), s.Padding(12, 0, 0, 0), s.Gap(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	twoColumns  = s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.MaxWidth(512))
	oneColumn   = s.Columns(s.Repeat(1, s.Fr(1)))
	selectField = s.Of(s.Gap(4))
	compact     = s.Of(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.Padding(0, 8), s.Radius(theme.RadiusMD), theme.TextXS)
	plainCode   = mono
	// The pool's choices: mt-3 max-w-2xl gap-2; a choice rounded-lg border
	// px-3 py-2 gap-2.5, accent/50 hovered, ringed chosen; its radio
	// size-4 (4.5 under sm), mt-0.5, its dot size-1.5 (2).
	pool       = s.Of(s.Margin(12, 0, 0, 0), s.MaxWidth(672), s.Gap(8))
	poolChoice = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Cursor(s.CursorPointer), s.MinWidth(0), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))), s.Checked(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Focus})))
	radioRing = s.Of(s.Margin(2, 0, 0, 0), s.Radius(999), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center))
	radioOn   = s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent))
	radioDot  = s.Of(s.Radius(999), s.Background(s.Palette.AccentText))
	choiceTxt = s.Of(s.Gap(2), s.MinWidth(0))
	// A field of the custom agent's dialog: gap-1.5, its name font-medium
	// text-xs; the fields gap-4; a text area min-h-20, font-mono text-xs.
	formBox   = s.Gap(16)
	fieldName = s.Of(theme.TextXS, s.FontWeight(s.Medium))
	areaField = s.Of(theme.Field, s.Height(s.Auto), s.MinHeight(80), s.Padding(5, 11), mono, theme.TextXS)
)

// The choices of the pool of agent processes (POOL_SCOPE_OPTIONS).
var poolScopes = []struct {
	value       nodev1.AgentPoolScope
	label, desc string
}{
	{nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE, "不合用", "每个会话一个进程。"},
	{nodev1.AgentPoolScope_AGENT_POOL_SCOPE_REPO, "同一个仓库（默认）", "同一个 git 仓库（包括它的 worktree）里的会话合用。"},
	{nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL, "全部", "这台机器上的会话都合用。"},
}

// controlled is the signal of a control that shows get, whose changes go
// to change, and which goes back to get when change fails: the web's
// controlled inputs, whose value stays the machine's until it took one.
func controlled[T comparable](get func() T, change func(v T, done func(error))) *ui.Signal[T] {
	sig := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(v, _ T) { sig.Set(v) })
	ui.Watch(sig.Get, func(v, _ T) {
		if v != ui.Untrack(get) {
			change(v, func(err error) {
				if err != nil {
					sig.Set(ui.Untrack(get))
				}
			})
		}
	})
	return sig
}

// agents are the agents each machine online offers, and with which
// executable, which the machines keep (AgentSettingsPage).
func agents(p *page) {
	p.rows["agents"] = ui.Column().Style(s.Gap(32), s.When(p.flashes("agents"), flash)).Children(func() {
		p.online(func(n *state.Node, _ bool) {
			multi := len(slices.DeleteFunc(slices.Clone(p.m.Nodes.Peek()), func(x *state.Node) bool {
				return x.Info.Peek().GetState() != hubv1.NodeState_NODE_STATE_ONLINE
			})) > 1
			ui.Show(func() bool { return n.Settings.Get() != nil }, func() { p.nodeAgents(n, multi) })
		})
	})
}

// nodeAgents is a machine's agents, probed again on demand, how its
// sessions share agent processes, and its custom agents (NodeAgents).
func (p *page) nodeAgents(n *state.Node, multi bool) {
	probing := ui.NewSignal(false)
	reprobe := func() {
		probing.Set(true)
		var got []*nodev1.Agent
		p.scope.Do(func(ctx context.Context) error {
			res, err := p.act.Node(n.ID).Agents.ListAgents(ctx, &nodev1.ListAgentsRequest{Refresh: true})
			got = res.GetAgents()
			return err
		}, func(err error) {
			probing.Set(false)
			p.orToast("无法重新探测", func() { n.Agents.Set(got) })(err)
		})
	}
	ids := ui.NewMemoFunc(func() []string {
		var out []string
		for _, a := range n.Agents.Get() {
			out = append(out, a.GetId())
		}
		return out
	}, slices.Equal)
	title := func() string { return n.Info.Get().GetTitle() }
	ui.Column().Style(nodeAgentsBox).Children(func() {
		p.block("", title, "", func() {
			ui.Button(func() string { return pickText(probing.Get(), "正在探测…", "重新探测") }).Style(theme.Outline, p.xs()).Disabled(probing.Get).OnClick(reprobe)
		}, func() {
			ui.For(ids, func(id string) string { return id }, func(id string) { p.agentRow(n, id) })
			p.poolScopeRow(n)
		})
		p.customAgents(n, title, multi)
	})
}

// poolScopeRow is how the machine's sessions share agent processes
// (PoolScopeRow).
func (p *page) poolScopeRow(n *state.Node) {
	scope := controlled(func() nodev1.AgentPoolScope {
		if v := n.Settings.Get().GetAgentPoolScope(); v != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_UNSPECIFIED {
			return v
		}
		return nodev1.AgentPoolScope_AGENT_POOL_SCOPE_REPO
	}, func(v nodev1.AgentPoolScope, done func(error)) {
		p.putSettings(n, "无法保存设置", func(ns *nodev1.NodeSettings) { ns.AgentPoolScope = v }, done)
	})
	p.row(row{
		id: "agent-pool-scope-" + n.ID, title: "智能体进程合用",
		desc: "让多个会话共用一个智能体进程，省内存。目前对 Antigravity 和 Codex 生效。合用同一个进程的会话之间没有沙箱隔离。修改后对之后新启动的智能体进程生效。",
		under: func() {
			ring := func() s.Attr {
				if p.sm() {
					return s.Of(s.Width(16), s.Height(16))
				}
				return s.Of(s.Width(18), s.Height(18))
			}
			dot := func() s.Attr {
				if p.sm() {
					return s.Of(s.Width(6), s.Height(6))
				}
				return s.Of(s.Width(8), s.Height(8))
			}
			ui.RadioGroup(func() {
				for _, o := range poolScopes {
					on := func() bool { return scope.Get() == o.value }
					ui.RadioBase(scope, o.value).Label(o.label).Style(poolChoice).Children(func() {
						ui.Box().Style(radioRing, s.Dynamic(ring), s.When(on, radioOn)).Children(func() {
							ui.Box().Style(radioDot, s.Dynamic(dot)).Hidden(func() bool { return !on() })
						})
						ui.Column().Style(choiceTxt).Children(func() {
							ui.Text(o.label).Style(titleText)
							ui.Text(o.desc).Style(theme.TextXS, muted)
						})
					})
				}
			}).Label("智能体进程合用").Style(pool)
		},
	})
}

// agentRow is an agent as the machine probed it: whether it is on and can
// run, and under 高级 its executable and its defaults when delegated to
// (AgentRow).
func (p *page) agentRow(n *state.Node, id string) {
	agent := func() *nodev1.Agent {
		list := n.Agents.Get()
		return list[slices.IndexFunc(list, func(a *nodev1.Agent) bool { return a.GetId() == id })]
	}
	own := func() *nodev1.AgentSettings { return n.Settings.Get().GetAgents()[id] }
	save := func(change func(*nodev1.AgentSettings), done func(error)) {
		p.putSettings(n, "无法保存设置", patchAgent(id, change), done)
	}
	on := controlled(func() bool { return !own().GetDisabled() }, func(v bool, done func(error)) {
		save(func(a *nodev1.AgentSettings) { a.Disabled = !v }, done)
	})
	troubled := func() bool {
		a := agent()
		return !own().GetDisabled() && (a.GetUnavailableReason() != "" || a.GetWarning() != "")
	}
	open := ui.NewSignal(false)
	// What was typed outlasts the panel's closing.
	command := ui.NewSignal(ui.Untrack(own).GetCommand())
	p.line(line{
		id: "agent-" + n.ID + "-" + id,
		title: func() {
			icon.Agent(id, 16)
			ui.Text(func() string { return agent().GetTitle() })
			p.badge(func() string { return agent().GetVersion() }, versionBadge, nil).Hidden(func() bool { return agent().GetVersion() == "" })
			// On but not usable: the switch says whether it is wanted, this
			// whether it can run.
			p.badge("不可用", warnBadge, nil).Hidden(func() bool { return agent().GetUnavailableReason() == "" || own().GetDisabled() })
		},
		desc: func() {
			ui.Text(func() string {
				a := agent()
				return cmp.Or(a.GetUnavailableReason(), a.GetWarning(), fmt.Sprintf("%d 个模型 · %s", len(a.GetModels()), a.GetPath()))
			}).Style(s.When(troubled, warningText))
		},
		toggle:  true,
		control: func() { toggle(p.shell, on, "启用 "+ui.Untrack(agent).GetTitle()) },
		under: func() {
			co := ui.CollapsibleBase(open)
			co.Trigger.Label("高级").Style(advanced).Children(func() {
				icon.Of(icon.ChevronRight, 14).Style(s.Rotate(func() float32 {
					if open.Get() {
						return 90
					}
					return 0
				}), ui.Animate(&ui.Transition{Pose: true}))
				ui.Text("高级")
			})
			co.Panel(func(ui.Element) { p.agentAdvanced(command, agent, own, save) })
		},
	})
}

// agentAdvanced is an agent's executable and its defaults when delegated
// to: model, permission mode and the options the model and the agent offer,
// each "" for the agent's own.
func (p *page) agentAdvanced(command *ui.Signal[string], agent func() *nodev1.Agent, own func() *nodev1.AgentSettings, save func(func(*nodev1.AgentSettings), func(error))) {
	ui.Column().Style(advancedBox).Children(func() {
		ui.Column().Style(labeled).Children(func() {
			ui.Text("可执行文件").Style(theme.TextXS)
			ui.Row().Style(commandRow).Children(func() {
				ui.TextInput(command).Placeholder(func() string { return agent().GetPath() }).Label("可执行文件").
					Style(field, mono, pick(p.sm, s.MaxWidth(448), defaultNarrow))
				ui.Button("保存").Style(theme.Outline, pick(p.sm, theme.ButtonSM, smNarrow), s.NoShrink(true)).
					Disabled(func() bool { return strings.TrimSpace(command.Get()) == own().GetCommand() }).
					OnClick(func() { save(func(a *nodev1.AgentSettings) { a.Command = strings.TrimSpace(command.Peek()) }, nil) })
			})
		})
		ui.RichText(func() {
			ui.Text("留空用 PATH 里找到的命令。Mac 上 ")
			ui.Text("~/.local/bin/claude").Style(plainCode)
			ui.Text(" 若是带 ")
			ui.Text("--dangerously-skip-permissions").Style(plainCode)
			ui.Text(" 的包装脚本，会让这里选的权限模式失效，可指向真正的可执行文件。")
		}).Style(s.MaxWidth(672), theme.TextXS, muted)
		// The options follow the model the agent is delegated with.
		type key struct {
			a     *nodev1.Agent
			model string
		}
		ui.DynamicOn(func() key { a := agent(); return key{a, cmp.Or(own().GetDelegationModel(), a.GetDefaultModel())} }, func(k key) {
			a := k.a
			options := optionsOf(a, k.model)
			if len(a.GetModels())+len(a.GetModes())+len(options) == 0 {
				return
			}
			ui.Box().Style(defaults, pick(p.sm, twoColumns, oneColumn)).Children(func() {
				pickOne := func(name string, value func() string, change func(v string, done func(error)), opts []choice[string]) {
					ui.Column().Style(selectField).Children(func() {
						ui.Text(name).Style(theme.TextXS)
						selectOf(p.shell, controlled(value, change), opts, name).Style(compact)
					})
				}
				if len(a.GetModels()) > 0 {
					opts := []choice[string]{{value: "", label: "跟随智能体默认"}}
					for _, m := range a.GetModels() {
						opts = append(opts, choice[string]{value: m.GetId(), label: cmp.Or(m.GetTitle(), m.GetId())})
					}
					pickOne("被委派时默认模型", func() string { return own().GetDelegationModel() }, func(v string, done func(error)) {
						save(func(as *nodev1.AgentSettings) {
							as.DelegationModel = v
							as.DelegationOptions = pruneOptions(a, cmp.Or(v, a.GetDefaultModel()), as.GetDelegationOptions())
						}, done)
					}, opts)
				}
				if len(a.GetModes()) > 0 {
					opts := []choice[string]{{value: "", label: "默认自动审批（auto）"}}
					for _, m := range a.GetModes() {
						opts = append(opts, choice[string]{value: m.GetId(), label: cmp.Or(m.GetTitle(), m.GetId())})
					}
					pickOne("被委派时默认权限模式", func() string { return own().GetDelegationMode() }, func(v string, done func(error)) {
						save(func(as *nodev1.AgentSettings) { as.DelegationMode = v }, done)
					}, opts)
				}
				for _, o := range options {
					opts := []choice[string]{{value: "", label: "跟随智能体默认（" + valueTitle(o, o.GetDefaultValue()) + "）"}}
					if len(o.GetChoices()) == 0 {
						opts = append(opts, choice[string]{value: "true", label: "开"}, choice[string]{value: "false", label: "关"})
					}
					for _, c := range o.GetChoices() {
						opts = append(opts, choice[string]{value: c.GetId(), label: cmp.Or(c.GetTitle(), c.GetId())})
					}
					pickOne(cmp.Or(o.GetTitle(), o.GetId()), func() string { return own().GetDelegationOptions()[o.GetId()] }, func(v string, done func(error)) {
						save(func(as *nodev1.AgentSettings) {
							next := maps.Clone(as.GetDelegationOptions())
							if next == nil {
								next = map[string]string{}
							}
							next[o.GetId()] = v
							if v == "" {
								delete(next, o.GetId())
							}
							as.DelegationOptions = next
						}, done)
					}, opts)
				}
			})
		})
	})
}

// optionsOf are the options of the agent's model, then the agent's own.
func optionsOf(a *nodev1.Agent, model string) []*nodev1.AgentOption {
	var out []*nodev1.AgentOption
	for _, m := range a.GetModels() {
		if m.GetId() == model {
			out = append(out, m.GetOptions()...)
		}
	}
	return append(out, a.GetOptions()...)
}

// pruneOptions keeps the values the model still offers, as the node does
// when the model changes: a switch's "true" or "false", another's choice.
func pruneOptions(a *nodev1.Agent, model string, values map[string]string) map[string]string {
	kept := map[string]string{}
	for _, o := range optionsOf(a, model) {
		v, ok := values[o.GetId()]
		if ok && (len(o.GetChoices()) == 0 && (v == "true" || v == "false") || slices.ContainsFunc(o.GetChoices(), func(c *nodev1.OptionChoice) bool { return c.GetId() == v })) {
			kept[o.GetId()] = v
		}
	}
	return kept
}

// valueTitle is a value as shown: 开 or 关 for a switch, the choice's
// title for another.
func valueTitle(o *nodev1.AgentOption, v string) string {
	if len(o.GetChoices()) == 0 {
		return pickText(v == "true", "开", "关")
	}
	for _, c := range o.GetChoices() {
		if c.GetId() == v {
			return c.GetTitle()
		}
	}
	return v
}

// customAgents are the machine's own ACP agents, added, edited and
// removed here (CustomAgentsSection).
func (p *page) customAgents(n *state.Node, title func() string, multi bool) {
	// editing is the agent the dialog edits, a new one for adding, nil
	// while it is closed.
	editing := ui.NewSignal[*nodev1.CustomAgent](nil)
	adding := &nodev1.CustomAgent{}
	ids := ui.NewMemoFunc(func() []string {
		var out []string
		for _, c := range n.Settings.Get().GetCustomAgents() {
			out = append(out, c.GetId())
		}
		return out
	}, slices.Equal)
	custom := func(id string) *nodev1.CustomAgent {
		list := n.Settings.Get().GetCustomAgents()
		return list[slices.IndexFunc(list, func(c *nodev1.CustomAgent) bool { return c.GetId() == id })]
	}
	p.block("custom-agents-"+n.ID, func() string {
		if multi {
			return title() + " · 自定义 ACP 智能体"
		}
		return "自定义 ACP 智能体"
	}, "添加支持 ACP（stdio）协议的智能体 CLI，保存后立即探测其模型与模式。", func() {
		ui.Button("").Label("添加").Style(theme.Outline, p.xs()).OnClick(func() { editing.Set(adding) }).Children(func() {
			p.xsIcon(icon.Plus)
			ui.Text("添加")
		})
	}, func() {
		ui.Show(func() bool { return len(ids.Get()) == 0 }, func() {
			ui.Column().Style(emptyShort).Children(func() { ui.Text("还没有自定义 ACP 智能体").Style(emptyText) })
		}, func() {
			ui.For(ids, func(id string) string { return id }, func(id string) {
				c := func() *nodev1.CustomAgent { return custom(id) }
				p.line(line{
					id: "custom-agent-" + n.ID + "-" + id,
					title: func() {
						icon.Agent(id, 16)
						ui.Text(func() string { return c().GetTitle() })
						p.badge(id, idBadge, nil)
					},
					desc: func() {
						ui.Row().Style(wrapped).Children(func() {
							ui.Text(func() string { return strings.Join(append([]string{c().GetCommand()}, c().GetArgs()...), " ") }).Style(mono)
							ui.Text(func() string { return fmt.Sprintf("· %d 个环境变量", len(c().GetEnv())) }).Hidden(func() bool { return len(c().GetEnv()) == 0 })
						})
					},
					control: func() {
						ui.Button("编辑").Style(theme.Outline, p.xs()).OnClick(func() { editing.Set(custom(id)) })
						ui.Button("").Label(func() string { return "删除 " + c().GetTitle() }).Tooltip("删除自定义智能体").Style(mutedIcon, p.iconXS()).
							OnClick(func() { p.removeCustom(n, custom(id)) }).Children(func() { p.xsIcon(icon.Trash2) })
					},
				})
			})
		})
	})
	ui.DynamicOn(editing.Get, func(c *nodev1.CustomAgent) {
		if c != nil {
			p.customDialog(n, c, c == adding, func() { editing.Set(nil) })
		}
	})
}

// removeCustom removes a custom agent, and its settings, once confirmed as
// the settings ask.
func (p *page) removeCustom(n *state.Node, c *nodev1.CustomAgent) {
	remove := func() {
		p.putSettings(n, "无法删除自定义智能体", func(ns *nodev1.NodeSettings) {
			delete(ns.Agents, c.GetId())
			ns.CustomAgents = slices.DeleteFunc(ns.CustomAgents, func(x *nodev1.CustomAgent) bool { return x.GetId() == c.GetId() })
		}, nil)
	}
	if !p.set.ConfirmDelete.Peek() {
		remove()
		return
	}
	toast.Confirm(p.c, toast.Request{
		Title: "删除自定义智能体「" + c.GetTitle() + "」？", Description: "删除后将不再提供该智能体，已有的会话记录会保留。",
		Action: "删除", Destructive: true,
	}, func(yes bool) {
		if yes {
			remove()
		}
	})
}

// lines are the lines of text that hold something, trimmed.
func lines(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// customDialog adds a custom agent, or edits c, whose id then stays
// (CustomAgentDialog). The machine takes what it saves as a whole, or
// tells what it refuses.
func (p *page) customDialog(n *state.Node, c *nodev1.CustomAgent, adding bool, close func()) {
	id, title, command := ui.NewSignal(c.GetId()), ui.NewSignal(c.GetTitle()), ui.NewSignal(c.GetCommand())
	args, env := ui.NewSignal(strings.Join(c.GetArgs(), "\n")), ui.NewSignal(strings.Join(c.GetEnv(), "\n"))
	saving := ui.NewSignal(false)
	submit := func() {
		if saving.Peek() {
			return
		}
		entry := &nodev1.CustomAgent{Id: strings.TrimSpace(id.Peek()), Title: strings.TrimSpace(title.Peek()), Command: strings.TrimSpace(command.Peek()), Args: lines(args.Peek()), Env: lines(env.Peek())}
		saving.Set(true)
		p.putSettings(n, "无法保存自定义智能体", func(ns *nodev1.NodeSettings) {
			if adding {
				ns.CustomAgents = append(ns.CustomAgents, entry)
				return
			}
			ns.CustomAgents[slices.IndexFunc(ns.CustomAgents, func(x *nodev1.CustomAgent) bool { return x.GetId() == c.GetId() })] = entry
		}, func(err error) {
			saving.Set(false)
			if err == nil {
				close()
			}
		})
	}
	big := pick(p.sm, none, defaultNarrow)
	labeledField := func(name string, el func(), help string) {
		ui.Column().Style(labeled).Children(func() {
			ui.Text(name).Style(fieldName)
			el()
			if help != "" {
				ui.Text(help).Style(smallNote)
			}
		})
	}
	heading := pickText(adding, "添加自定义 ACP 智能体", "编辑自定义 ACP 智能体")
	p.dialog(heading, close, func() {
		p.dialogHeader(heading, "填写可执行文件与启动参数，保存后节点会通过 ACP 协议探测模型和模式。")
		dialogPanel(formBox, func() {
			labeledField("ID", func() {
				ui.TextInput(id).Placeholder("my-agent").OnSubmit(submit).Label("ID").Disabled(!adding).Style(field, mono, big)
			}, "仅支持小写字母、数字和短横线（-），也用于 #委派 标识。")
			labeledField("名称", func() {
				ui.TextInput(title).Placeholder("我的智能体").OnSubmit(submit).Label("名称").Style(field, big)
			}, "")
			labeledField("命令", func() {
				ui.TextInput(command).Placeholder("my-acp-cli 或 /usr/local/bin/my-acp").OnSubmit(submit).Label("命令").Style(field, mono, big)
			}, "")
			labeledField("参数", func() {
				ui.TextArea(args).Placeholder("acp\n--stdio").Label("参数").Style(areaField)
			}, "每行一个参数，留空表示无参数。")
			labeledField("环境变量", func() {
				ui.TextArea(env).Placeholder("API_KEY=xxx\nFOO=bar").Label("环境变量").Style(areaField)
			}, "每行一项，格式为 KEY=VALUE。")
		})
		p.dialogFooter(func(tall s.Attr) {
			ui.Button("取消").Style(theme.Outline, big, tall).Disabled(saving.Get).OnClick(close)
			ui.Button(func() string { return pickText(saving.Get(), "保存中…", "保存") }).Label("保存").Style(theme.Primary, big, tall).Disabled(saving.Get).OnClick(submit)
		})
	})
}
