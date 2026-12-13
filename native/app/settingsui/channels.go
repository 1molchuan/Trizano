package settingsui

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The notification channels page (NotifySettings): the channels of the
// entry, each turned on or off, tested, bound to the owner's chat, edited
// or deleted, and the plugins the owner added by path.

var (
	// The page: gap-6.
	notifyBox = s.Gap(24)
	// What a channel's row tells: gap-0.5, its error in the destructive's
	// words.
	channelDesc = s.Gap(2)
	// The controls: gap-2, wrapping.
	channelControls = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(8))
	switchBox       = s.Disabled(s.Opacity(0.64))
	// A plugin added by path: its name font-mono in a secondary badge, its
	// version font-mono text-xs muted, its path font-mono.
	pluginName    = s.Of(mono, s.FontWeight(s.Regular), muted)
	pluginVersion = s.Of(mono, s.FontWeight(s.Regular), theme.TextXS, muted)
	// The form adding one: px-3 py-3 (px-4 from sm), gap-2; its field fills
	// the row.
	pluginForm  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.PaddingY(12))
	pluginField = s.Of(theme.Field, mono, s.Grow(1), s.MinWidth(0))
)

// notice is a kind of notice a channel sends: its label and what it covers.
type notice struct {
	kind        hubv1.NoticeKind
	label, hint string
}

// noticeKinds are the kinds in order (NOTICE_KINDS).
var noticeKinds = []notice{
	{hubv1.NoticeKind_NOTICE_KIND_INPUT, "等你确认", "权限审批、提问、计划确认"},
	{hubv1.NoticeKind_NOTICE_KIND_COMPLETED, "已完成", "会话正常结束一轮"},
	{hubv1.NoticeKind_NOTICE_KIND_FAILED, "失败", "会话运行出错"},
}

// noticeLabel is the label of a kind of notice, "" for none
// (noticeKindLabel).
func noticeLabel(k hubv1.NoticeKind) string {
	if i := slices.IndexFunc(noticeKinds, func(n notice) bool { return n.kind == k }); i >= 0 {
		return noticeKinds[i].label
	}
	return ""
}

// notifyHost is the page's state: the plugins the entry has, and the
// channel dialog, open while editing is set (nil for a new channel).
type notifyHost struct {
	*page
	plugins *ui.Signal[[]*hubv1.NotifyPlugin]
	loading *ui.Signal[bool]
	dialog  *ui.Signal[*channelRequest]
}

// channelRequest opens the channel dialog: for a new channel, or to edit
// one as it was then.
type channelRequest struct{ editing *hubv1.NotifyChannel }

func (h *notifyHost) plugin(name string) *hubv1.NotifyPlugin {
	list := h.plugins.Get()
	if i := slices.IndexFunc(list, func(p *hubv1.NotifyPlugin) bool { return p.GetName() == name }); i >= 0 {
		return list[i]
	}
	return nil
}

// upsert puts a plugin the hub answered with in place of the one of its
// name, or after the others.
func (h *notifyHost) upsert(plugin *hubv1.NotifyPlugin) {
	list := slices.Clone(h.plugins.Peek())
	if i := slices.IndexFunc(list, func(p *hubv1.NotifyPlugin) bool { return p.GetName() == plugin.GetName() }); i >= 0 {
		list[i] = plugin
	} else {
		list = append(list, plugin)
	}
	h.plugins.Set(list)
}

func notifyPage(p *page) {
	hub := p.act.Hub()
	h := &notifyHost{page: p, plugins: ui.NewSignalFunc[[]*hubv1.NotifyPlugin](nil, nil), loading: ui.NewSignal(true), dialog: ui.NewSignal[*channelRequest](nil)}
	var channels *hubv1.ListChannelsResponse
	p.attempt("无法读取通知渠道", func(ctx context.Context) (err error) {
		channels, err = hub.Notify.ListChannels(ctx, &hubv1.ListChannelsRequest{})
		return err
	}, func(ok bool) {
		if ok {
			p.m.NotifyChannels.Set(channels.GetChannels())
		}
	})
	var plugins *hubv1.ListPluginsResponse
	p.attempt("无法读取通知插件", func(ctx context.Context) (err error) {
		plugins, err = hub.Notify.ListPlugins(ctx, &hubv1.ListPluginsRequest{})
		return err
	}, func(ok bool) {
		if ok {
			h.plugins.Set(plugins.GetPlugins())
		}
		h.loading.Set(false)
	})
	names := ui.NewMemoFunc(func() []string {
		var out []string
		for _, c := range p.m.NotifyChannels.Get() {
			out = append(out, c.GetName())
		}
		return out
	}, slices.Equal)
	p.rows["notify"] = ui.Column().Style(notifyBox, s.When(p.flashes("notify"), flash)).Children(func() {
		ui.Row().Style(theme.AlertInfo).Children(func() {
			icon.Of(icon.Info, 16).Style(s.TextColor(theme.Info), s.Margin(2, 0, 0, 0))
			ui.Text("渠道只在当前入口生效；同一个机器人不要在多个入口同时启用。").Style(muted, s.Grow(1), s.MinWidth(0))
		})
		p.section("", "通知渠道", func() {
			button(s.Of(theme.Outline, p.xs()), "添加渠道", icon.Plus).OnClick(func() { h.dialog.Set(&channelRequest{}) })
		}, func() {
			ui.Show(func() bool { return len(names.Get()) == 0 }, func() { empty("还没有配置通知渠道") }, func() {
				ui.For(names, func(name string) string { return name }, h.channelRow)
			})
		})
		h.customPlugins()
	})
	ui.DynamicOn(h.dialog.Get, func(r *channelRequest) {
		if r != nil {
			h.channelDialog(r.editing, func() { h.dialog.Set(nil) })
		}
	})
}

// channelRow is a channel (ChannelRow): what it is, its state and what it
// sends; binding it, testing it, editing, deleting, turning it on or off.
func (h *notifyHost) channelRow(name string) {
	p, hub := h.page, h.act.Hub()
	ch := ui.NewMemo(func() *hubv1.NotifyChannel {
		list := p.m.NotifyChannels.Get()
		if i := slices.IndexFunc(list, func(c *hubv1.NotifyChannel) bool { return c.GetName() == name }); i >= 0 {
			return list[i]
		}
		return nil
	}).Get
	caps := func() *hubv1.NotifyCapabilities { return h.plugin(ch().GetPlugin()).GetCapabilities() }
	receives := func() bool { return caps().GetReceive() }
	qr := func() bool { return caps().GetBindQr() }
	needsBind := func() bool { return receives() || qr() }
	bound := func() bool { return ch().GetBinding() != nil }
	canBind := func() bool {
		return needsBind() && (!bound() || qr() && ch().GetStatus().GetState() == hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR)
	}
	toggling, testing, binding := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	turn := func(on bool) {
		next := proto.Clone(ui.Untrack(ch)).(*hubv1.NotifyChannel)
		next.Enabled = on
		toggling.Set(true)
		p.attempt("无法更新通知渠道", func(ctx context.Context) error {
			_, err := hub.Notify.UpdateChannel(ctx, &hubv1.UpdateChannelRequest{Channel: next})
			return err
		}, func(bool) { toggling.Set(false) })
	}
	test := func() {
		testing.Set(true)
		title := ui.Untrack(ch).GetTitle()
		p.attempt("测试通知失败", func(ctx context.Context) error {
			_, err := hub.Notify.TestChannel(ctx, &hubv1.TestChannelRequest{Name: name})
			return err
		}, func(ok bool) {
			testing.Set(false)
			if ok {
				toast.Show(p.c, toast.Toast{Title: "测试通知已发送", Description: title, Tone: toast.Success})
			}
		})
	}
	bind := func() {
		binding.Set(true)
		p.attempt("无法开始绑定", func(ctx context.Context) error {
			_, err := hub.Notify.StartBinding(ctx, &hubv1.StartBindingRequest{Name: name})
			return err
		}, func(bool) { binding.Set(false) })
	}
	remove := func() {
		del := func() {
			p.attempt("无法删除通知渠道", func(ctx context.Context) error {
				_, err := hub.Notify.DeleteChannel(ctx, &hubv1.DeleteChannelRequest{Name: name})
				return err
			}, nil)
		}
		if !p.set.ConfirmDelete.Peek() {
			del()
			return
		}
		toast.Confirm(p.c, toast.Request{
			Title: "删除通知渠道「" + ui.Untrack(ch).GetTitle() + "」？", Description: "删除后将停止向该渠道推送通知，且无法恢复。", Action: "删除", Destructive: true,
		}, func(yes bool) {
			if yes {
				del()
			}
		})
	}
	meta := func() string {
		c := ch()
		var parts []string
		if c.GetBot() != "" {
			parts = append(parts, c.GetBot())
		}
		if needsBind() {
			if b := c.GetBinding(); b != nil {
				who := b.GetDisplayName()
				if who == "" {
					who = b.GetUserId()
				}
				parts = append(parts, "已绑定 "+who)
			} else {
				parts = append(parts, "未绑定")
			}
		}
		if receives() && !c.GetAllowInbound() {
			parts = append(parts, "仅通知")
		}
		var events []string
		for _, e := range c.GetEvents() {
			if l := noticeLabel(e); l != "" {
				events = append(events, l)
			}
		}
		if len(events) > 0 {
			parts = append(parts, strings.Join(events, "、"))
		}
		return strings.Join(parts, " · ")
	}
	title := func() string { return ch().GetTitle() }
	p.item(item{id: "notify-" + strings.ReplaceAll(name, "/", "-"),
		title: func() {
			ui.Text(title).Style(oneLine)
			p.badge(func() string {
				if pl := h.plugin(ch().GetPlugin()); pl.GetTitle() != "" {
					return pl.GetTitle()
				}
				return ch().GetPlugin()
			}, theme.BadgeOutline, nil)
			p.statusBadge(ch)
		},
		desc: func() {
			ui.Column().Style(channelDesc).Children(func() {
				ui.Text(meta).Hidden(func() bool { return meta() == "" })
				ui.Show(func() bool { return caps().GetWindow() && (!needsBind() || bound()) }, func() { p.windowStatus(ch) })
				ui.Text(func() string { return ch().GetStatus().GetError() }).Style(danger).Hidden(func() bool { return ch().GetStatus().GetError() == "" })
			})
		},
		control: func() {
			ui.Row().Style(channelControls).Children(func() {
				ui.Show(canBind, func() {
					words := func() string {
						switch {
						case binding.Get():
							return "生成中…"
						case !qr():
							return "绑定"
						case bound():
							return "重新扫码"
						}
						return "扫码绑定"
					}
					ui.Button("").Label(words).Style(theme.Outline, p.xs()).Disabled(binding.Get).OnClick(bind).Children(func() { ui.Text(words) })
				})
				ui.Button("").Label(func() string { return "测试 " + title() }).Style(theme.Outline, p.xs()).
					Disabled(func() bool { return testing.Get() || needsBind() && !bound() }).OnClick(test).
					Children(func() { ui.Text(func() string { return pickText(testing.Get(), "测试中…", "测试") }) })
				ui.Button("编辑").Label(func() string { return "编辑 " + title() }).Style(theme.Outline, p.xs()).OnClick(func() {
					h.dialog.Set(&channelRequest{editing: ui.Untrack(ch)})
				})
				ui.Button("删除").Label(func() string { return "删除 " + title() }).Style(theme.Ghost, p.xs(), danger).OnClick(remove)
				ui.Box().Style(switchBox).Disabled(toggling.Get).Children(func() {
					toggle(p.shell, bridge(func() bool { return ch().GetEnabled() }, turn), "启用 "+ui.Untrack(title))
				})
			})
		},
		under: func() {
			ui.Show(func() bool {
				return receives() && !qr() && !bound() && ch().GetStatus().GetBindCode() != ""
			}, func() { p.bindPrompt(ch) })
			ui.Show(func() bool {
				st := ch().GetStatus()
				return qr() && st != nil && (len(st.GetBindQrPng()) > 0 || st.GetBindNeedsCode())
			}, func() { p.qrPrompt(ch) })
		}})
}

// customPlugins are the plugins the owner added by the path of their
// program on the entry's machine, and the form adding one
// (CustomPluginsSection).
func (h *notifyHost) customPlugins() {
	p, hub := h.page, h.act.Hub()
	path := ui.NewSignal("")
	adding := ui.NewSignal(false)
	removing := ui.NewSignal("")
	add := func() {
		trimmed := strings.TrimSpace(path.Peek())
		if trimmed == "" {
			return
		}
		adding.Set(true)
		var res *hubv1.InstallPluginResponse
		p.attempt("无法添加插件", func(ctx context.Context) (err error) {
			res, err = hub.Notify.InstallPlugin(ctx, &hubv1.InstallPluginRequest{Source: &hubv1.InstallPluginRequest_Path{Path: trimmed}})
			return err
		}, func(ok bool) {
			adding.Set(false)
			if ok {
				h.upsert(res.GetPlugin())
				path.Set("")
				toast.Show(p.c, toast.Toast{Title: "已添加插件", Description: pluginTitle(res.GetPlugin()), Tone: toast.Success})
			}
		})
	}
	remove := func(plugin *hubv1.NotifyPlugin) {
		forget := func() {
			removing.Set(plugin.GetName())
			p.attempt("无法移除插件", func(ctx context.Context) error {
				_, err := hub.Notify.RemovePlugin(ctx, &hubv1.RemovePluginRequest{Name: plugin.GetName()})
				return err
			}, func(ok bool) {
				removing.Set("")
				if ok {
					h.plugins.Set(slices.DeleteFunc(slices.Clone(h.plugins.Peek()), func(x *hubv1.NotifyPlugin) bool { return x.GetName() == plugin.GetName() }))
				}
			})
		}
		if !p.set.ConfirmDelete.Peek() {
			forget()
			return
		}
		toast.Confirm(p.c, toast.Request{
			Title: "移除自定义插件「" + pluginTitle(plugin) + "」？", Description: "移除后将不再在列表中显示该插件；正在使用它的渠道需先删除。", Action: "移除", Destructive: true,
		}, func(yes bool) {
			if yes {
				forget()
			}
		})
	}
	custom := func() []*hubv1.NotifyPlugin {
		return slices.DeleteFunc(slices.Clone(h.plugins.Get()), func(x *hubv1.NotifyPlugin) bool { return x.GetOfficial() })
	}
	p.described("notify-custom-plugins", "自定义插件", func() {
		ui.Text("填写入口所在机器上的可执行文件路径，添加第三方通知渠道插件。")
	}, func() {}, func() {
		ui.Row().Style(pluginForm, pick(p.sm, padWide, padNarrow)).Children(func() {
			ui.TextInput(path).Placeholder("/path/to/trizano-notify-custom").OnSubmit(add).Label("自定义插件路径").Style(pluginField, p.field())
			ui.Button("").Label("添加").Style(theme.Outline, pick(p.sm, theme.ButtonSM, smNarrowGap)).
				Disabled(func() bool { return adding.Get() || strings.TrimSpace(path.Get()) == "" }).OnClick(add).
				Children(func() { ui.Text(func() string { return pickText(adding.Get(), "添加中…", "添加") }) })
		})
		ui.For(custom, func(x *hubv1.NotifyPlugin) *hubv1.NotifyPlugin { return x }, func(plugin *hubv1.NotifyPlugin) {
			p.item(item{id: "notify-plugin-" + plugin.GetName(),
				title: func() {
					ui.Text(pluginTitle(plugin)).Style(oneLine)
					p.badge(plugin.GetName(), s.Of(theme.BadgeSecondary, pluginName), nil)
					if plugin.GetVersion() != "" {
						ui.Text(plugin.GetVersion()).Style(pluginVersion)
					}
				},
				desc: func() { ui.Text(plugin.GetPath()).Style(mono) },
				control: func() {
					gone := func() bool { return removing.Get() == plugin.GetName() }
					ui.Button("").Label("移除 "+pluginTitle(plugin)).Style(theme.Ghost, p.xs(), danger).Disabled(gone).OnClick(func() { remove(plugin) }).
						Children(func() { ui.Text(func() string { return pickText(gone(), "移除中…", "移除") }) })
				}})
		})
	})
}

// pluginTitle is a plugin's title, or its name without one.
func pluginTitle(p *hubv1.NotifyPlugin) string {
	if p.GetTitle() != "" {
		return p.GetTitle()
	}
	return p.GetName()
}
