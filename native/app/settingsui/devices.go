package settingsui

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The devices page (DeviceSettings): the entries of the roster, and the
// devices that may sign in. The desktop app's own sections, its local
// endpoint and the hubs it keeps, are its shell's (Hooks.DesktopSections).

var (
	// The form adding an entry: gap-3, text-sm; its fields as the chat
	// page's, in font-mono.
	entryForm = s.Of(s.Gap(12), theme.TextSM)
	monoField = s.Of(theme.Field, mono, s.Width(s.Fill))
	// The command to run: rounded-lg border bg-muted/50 px-3 py-2, gap-2; the
	// command text-xs, wrapping.
	entryCommand = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.5)))
	commandText  = s.Of(s.Grow(1), s.MinWidth(0), mono, theme.TextXS)
	// The steps after it: gap-1, text-xs muted, their code in the foreground;
	// the last mt-1 in 11px at 80%.
	entrySteps = s.Of(s.Gap(4), theme.TextXS, muted)
	codeWords  = s.Of(mono, s.TextColor(s.Palette.Text))
	stepLast   = s.Of(s.Margin(4, 0, 0, 0), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
	copiedOK   = s.TextColor(s.Palette.Success)
)

func devicesPage(p *page) {
	p.desktopSections("devices")
	if showEntries() {
		p.entries()
	}
	ui.RichText(func() {
		ui.Text("这些设备对当前 Hub 的所有入口有效。新设备发起配对后，在已登录的设备上点「批准」，或在入口所在的机器上运行 ")
		ui.Text("trizano-carbon approve 配对码").Style(mono)
		ui.Text("。")
	}).Style(pageNote, pick(p.sm, padWide, padNarrow))
	p.devices()
}

// entries are the entries of the roster this window may reach, the one it
// uses marked; with none of them given an origin, the one it uses
// (the entries section).
func (p *page) entries() {
	current := p.act.Hub().URL
	adding := ui.NewSignal(false)
	// The one this window uses comes first.
	ordered := ui.NewMemoFunc(func() []*hubv1.Entry {
		out := slices.Clone(p.m.Entries.Get())
		slices.SortStableFunc(out, func(a, b *hubv1.Entry) int {
			return cmp.Compare(btoi(b.GetOrigin() == current), btoi(a.GetOrigin() == current))
		})
		return out
	}, slices.Equal)
	shown, rest := cut(p, "entries-rest", ordered.Get, "个", "入口")
	p.described("entries", "入口", func() {
		ui.Text(pickText(desktop, "入口是运行 Hub 的机器。有多个入口时，当前入口连不上会自动换到下一个，会话和登录不受影响。",
			"入口是运行 Hub 的机器，所有入口共享设备和节点。浏览器只连当前打开的地址，这个入口连不上时可以改开其他入口。"))
	}, func() {
		button(s.Of(theme.Outline, p.xs()), "添加入口", icon.Plus).OnClick(func() { adding.Set(true) })
	}, func() {
		ui.Show(func() bool { return len(p.m.Entries.Get()) == 0 }, func() {
			p.item(item{id: "entry-current",
				title: func() {
					muteIcon(icon.Server)
					ui.Text("当前入口")
					p.badge("当前连接", theme.BadgeSecondary, nil)
				},
				desc: func() {
					ui.RichText(func() {
						ui.Text(current).Style(mono)
						ui.Text(" · 未配置对外地址")
					})
				}})
		}, func() {
			ui.For(shown, func(e *hubv1.Entry) *hubv1.Entry { return e }, func(e *hubv1.Entry) {
				p.item(item{id: "entry-" + e.GetName()[strings.LastIndex(e.GetName(), "/")+1:],
					title: func() {
						muteIcon(icon.Server)
						ui.Text(e.GetTitle())
						if e.GetOrigin() == current {
							p.badge("当前连接", theme.BadgeSecondary, nil)
						}
					},
					desc: func() { ui.Text(e.GetOrigin()).Style(mono) }})
			})
			rest()
		})
	})
	ui.Show(adding.Get, func() { p.addEntry(current, func() { adding.Set(false) }) })
}

// existingOrigin is the entry a new one joins at first: the one this window
// uses, the only one, or this window's own address unless it is this
// device's (initialExistingOrigin).
func existingOrigin(entries []*hubv1.Entry, current string) string {
	if i := slices.IndexFunc(entries, func(e *hubv1.Entry) bool { return e.GetOrigin() == current }); i >= 0 {
		return entries[i].GetOrigin()
	}
	if len(entries) == 1 {
		return entries[0].GetOrigin()
	}
	if u, _ := url.Parse(current); slices.Contains(loopback, u.Hostname()) {
		return ""
	}
	return current
}

// addEntry is the steps to deploy another entry and join it to the roster
// (AddEntryForm).
func (p *page) addEntry(current string, close func()) {
	existing := ui.NewSignal(existingOrigin(p.m.Entries.Peek(), current))
	next := ui.NewSignal("")
	or := func(v *ui.Signal[string], none string) func() string {
		return func() string {
			if t := strings.TrimRight(strings.TrimSpace(v.Get()), "/"); t != "" {
				return t
			}
			return none
		}
	}
	there, here := or(existing, "<已有入口地址>"), or(next, "<新入口地址>")
	join := func() string { return "trizano-carbon entry join " + there() + " --origin " + here() }
	copied, copy := p.copier(copiedTime, func(error) {
		toast.Show(p.c, toast.Toast{Title: "复制失败", Description: "请手动复制下方命令", Tone: toast.Error})
	})
	field := func(words string, v *ui.Signal[string], placeholder string) {
		ui.Column().Style(fieldLabel).Children(func() {
			ui.Text(words).Style(fieldWords)
			ui.TextInput(v).Placeholder(placeholder).Label(words).Style(monoField, p.field())
		})
	}
	dialog.Frame(p.c, dialog.Options{Label: "添加入口", MaxWidth: 512, Close: close}, func(wide func() bool) {
		dialog.Header(wide, nil, "添加入口", "在另一台机器（比如 VPS）上再部署一个入口，作为备用。")
		dialog.Panel(entryForm, func() {
			field("已有入口地址", existing, "https://hub.example.com")
			field("新入口的对外地址（可选）", next, "https://hub2.example.com")
			ui.Column().Style(fieldLabel).Children(func() {
				ui.Text("1. 先给新机器配好 HTTPS 地址（Tailscale Serve、Cloudflare Tunnel 或 Caddy，见 deploy/README.md），再在新机器上运行：").Style(fieldWords)
				ui.Row().Style(entryCommand).Children(func() {
					ui.Text(join).Style(commandText)
					ui.Button("").Label("复制加入命令").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { copy(ui.Untrack(join)) }).Children(func() {
						ui.Show(copied, func() { icon.Of(icon.Check, 14).Style(copiedOK) }, func() { icon.Of(icon.Copy, 14) })
					})
				})
			})
			ui.Column().Style(entrySteps).Children(func() {
				ui.RichText(func() {
					ui.Text("2. 新机器会显示 6 位验证码，在已登录的设备上批准，或在已有入口的机器上运行 ")
					ui.Text("trizano-carbon approve <验证码>").Style(codeWords)
					ui.Text("。")
				})
				ui.RichText(func() {
					ui.Text("3. 批准后在新机器上启动入口：")
					ui.Text(func() string { return "trizano-carbon --origin " + here() + " --no-local-node" }).Style(codeWords)
					ui.Text("（这台机器也要跑智能体的话，去掉 ")
					ui.Text("--no-local-node").Style(codeWords)
					ui.Text("）。")
				})
				ui.RichText(func() {
					ui.Text("手机和桌面端会自动发现新入口，不用重新配对。第一个入口的密钥是名册的最终依据，记得用 ")
					ui.Text("trizano-carbon backup").Style(mono)
					ui.Text(" 备份它。")
				}).Style(stepLast)
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("关闭").Style(theme.Primary, tall).OnClick(close)
		})
	})
}

// devices are the devices that may sign in, loaded again as the roster
// changes, which a device may be removed from; signing out leaves this one
// (the devices section).
func (p *page) devices() {
	hub := p.act.Hub()
	list := ui.NewSignalFunc[[]*hubv1.Device](nil, nil)
	load := func() {
		var res *hubv1.ListDevicesResponse
		p.attempt("无法读取设备", func(ctx context.Context) (err error) {
			res, err = hub.Devices.ListDevices(ctx, &hubv1.ListDevicesRequest{})
			return err
		}, func(ok bool) {
			if ok {
				list.Set(res.GetDevices())
			}
		})
	}
	ui.Watch(p.m.RosterRev.Get, func(int, int) { load() })
	// The hub refuses this device once it signed out or was removed: asking
	// it now takes the window back to signing in at once.
	leave := func(ctx context.Context) error {
		_, err := hub.Auth.Me(ctx, &hubv1.MeRequest{})
		return err
	}
	revoke := func(d *hubv1.Device) {
		self := d.GetName() == p.m.Me.Peek().GetName()
		req := toast.Request{Title: "移除「" + d.GetTitle() + "」？", Description: "它会立即退出登录，之后要重新配对。", Action: "移除", Destructive: true}
		if self {
			req.Title, req.Description = "移除这台设备「"+d.GetTitle()+"」？", "会立即退出登录，之后要重新配对。"
		}
		toast.Confirm(p.c, req, func(yes bool) {
			if !yes {
				return
			}
			p.attempt("无法移除设备", func(ctx context.Context) error {
				if _, err := hub.Devices.RevokeDevice(ctx, &hubv1.RevokeDeviceRequest{Name: d.GetName()}); err != nil || !self {
					return err
				}
				return leave(ctx)
			}, func(ok bool) {
				if ok {
					load()
				}
			})
		})
	}
	logout := func() {
		p.attempt("无法退出登录", func(ctx context.Context) error {
			if _, err := hub.Auth.Logout(ctx, &hubv1.LogoutRequest{}); err != nil {
				return err
			}
			return leave(ctx)
		}, nil)
	}
	// This device comes first, the others as lately used as they were.
	ordered := ui.NewMemoFunc(func() []*hubv1.Device {
		me, out := p.m.Me.Get().GetName(), slices.Clone(list.Get())
		slices.SortStableFunc(out, func(a, b *hubv1.Device) int {
			if c := cmp.Compare(btoi(b.GetName() == me), btoi(a.GetName() == me)); c != 0 {
				return c
			}
			return b.GetLastSeenTime().AsTime().Compare(a.GetLastSeenTime().AsTime())
		})
		return out
	}, slices.Equal)
	shown, rest := cut(p, "devices-rest", ordered.Get, "台", "设备")
	p.section("devices", "已授权设备", func() {
		button(s.Of(theme.Outline, p.xs()), "退出登录", icon.LogOut).OnClick(logout)
	}, func() {
		ui.For(shown, func(d *hubv1.Device) *hubv1.Device { return d }, func(d *hubv1.Device) {
			mark := icon.Smartphone
			switch {
			case d.GetKind() == hubv1.DeviceKind_DEVICE_KIND_PASSKEY:
				mark = icon.KeyRound
			case strings.Contains(d.GetTitle(), "桌面") || strings.Contains(d.GetTitle(), "Desktop"):
				mark = icon.Server
			}
			kind := "设备密钥"
			if d.GetKind() == hubv1.DeviceKind_DEVICE_KIND_PASSKEY {
				kind = "passkey"
			}
			r := item{id: "device-" + d.GetName()[strings.LastIndex(d.GetName(), "/")+1:],
				title: func() {
					muteIcon(mark)
					ui.Text(d.GetTitle())
					p.badge("当前设备", theme.BadgeSecondary, nil).Hidden(func() bool { return d.GetName() != p.m.Me.Get().GetName() })
					p.badge(kind, theme.BadgeOutline, nil)
				},
				control: func() {
					ui.Button("移除").Label("移除 "+d.GetTitle()).Style(theme.Ghost, p.xs(), danger).OnClick(func() { revoke(d) })
				}}
			if d.GetLastSeenTime() != nil {
				r.desc = func() {
					ui.Text(func() string {
						return "最近使用 " + format.Clock(d.GetLastSeenTime().AsTime(), p.c.Now(), p.set.TimeFormat.Get())
					})
				}
			}
			p.item(r)
		})
		rest()
	})
}

// btoi is 1 for true, which sorts what holds before what does not.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// attempt makes an RPC of the page and calls done, unless nil, with
// whether it went through; a failure shows in a toast titled title
// (attempt).
func (p *page) attempt(title string, fn func(ctx context.Context) error, done func(ok bool)) {
	p.scope.Do(fn, func(err error) {
		if err != nil {
			toast.Show(p.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
		}
		if done != nil {
			done(err == nil)
		}
	})
}
