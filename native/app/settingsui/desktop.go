//go:build !js

package settingsui

import (
	"context"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The desktop app's own sections, which only it has (DeviceSettings and
// AboutSettings with isDesktop): atop the devices page its local endpoint and
// the hubs it keeps, atop the about page the app and its updates. Where there
// is no shell they do not show.

// The ports the local endpoint may listen on, and the one it starts on.
const (
	minPort, maxPort = 1024, 65535
	defaultPort      = 47910
)

var (
	// The endpoint's settings under its row: mt-2.5 gap-3, wrapping; a label
	// gap-2 text-xs, its words muted.
	settingsRow = s.Of(s.Margin(10, 0, 0, 0), s.Gap(12), s.Wrap(true), s.Align(s.Center))
	settingLbl  = s.Of(s.Gap(8), theme.TextXS)
	portField   = s.Of(theme.Field, theme.TextXS, mono, s.Height(28), s.Width(96))
	// The hub being added: gap-2, px-3 py-3 (px-4 from sm).
	addForm   = s.Of(s.Gap(8), s.Padding(12))
	addFields = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))
	addField  = s.Of(theme.Field, theme.TextXS, s.Height(32))
	addEnd    = s.Of(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8))
	// The copy of the address, in the primary.
	copyLink = s.Of(s.Gap(4), s.TextColor(s.Palette.Accent), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
)

// desktopSections makes the sections of page ("devices" or "about").
func (p *page) desktopSections(name string) {
	if appshell.Current == nil {
		return
	}
	st := appshell.Follow()
	switch name {
	case "devices":
		p.localEndpoint(st)
		p.savedHubs(st)
	case "about":
		p.desktopApp(st)
	}
}

// desktopHubs are the hubs the app keeps, as the switch dialog lists them.
func desktopHubs(st appshell.State) []Hub {
	hubs := make([]Hub, len(st.Hubs))
	for i, h := range st.Hubs {
		hubs[i] = Hub{ID: h.ID, Title: h.Title, URL: h.URL}
	}
	return hubs
}

// work runs fn, which the shell's calls make, while busy holds; a failure
// says so in a toast titled title, and ok runs once it went through.
func (p *page) work(busy *ui.Signal[bool], title string, fn func(ctx context.Context) error, ok func()) {
	busy.Set(true)
	p.attempt(title, fn, func(done bool) {
		busy.Set(false)
		if done && ok != nil {
			ok()
		}
	})
}

// enter has the window sign in to the hub the shell kept, as the web's
// enterRemote: one that does not answer, or does not know this device, takes
// the window to the connect screen, with why.
func (p *page) enter(busy *ui.Signal[bool], title string, hub func(ctx context.Context) (*client.Hub, error)) {
	var got *client.Hub
	busy.Set(true)
	p.scope.Do(func(ctx context.Context) (err error) {
		got, err = hub(ctx)
		return err
	}, func(err error) {
		busy.Set(false)
		if err != nil {
			appshell.Current.Leave(err)
			return
		}
		appshell.Current.SetHub(got)
	})
}

// localEndpoint is the local endpoint (the desktop-standalone section): its
// state, its port, and whether the local network reaches it.
func (p *page) localEndpoint(st *ui.Signal[appshell.State]) {
	sh := appshell.Current
	busy := ui.NewSignal(false)
	switching := ui.NewSignal(false)
	first := st.Peek().Endpoint
	port, listen := ui.NewSignal(strconv.Itoa(portOr(first.Port))), ui.NewSignal(first.ListenAll)
	standalone := func() bool { return st.Get().Mode == appshell.Standalone }
	running := func() bool { return st.Get().Endpoint.Running }
	web := func() string { return st.Get().Endpoint.WebURL }
	copied, copy := p.copier(2*time.Second, func(err error) {
		toast.Show(p.c, toast.Toast{Title: "复制失败", Description: web(), Tone: toast.Error})
	})
	activate := func() {
		n, err := strconv.Atoi(strings.TrimSpace(port.Peek()))
		if err != nil || n < minPort || n > maxPort {
			toast.Show(p.c, toast.Toast{Title: "端口无效", Description: "请输入 1024 - 65535 之间的端口", Tone: toast.Error})
			return
		}
		var hub *client.Hub
		p.work(busy, "启动本机端点失败", func(ctx context.Context) (err error) {
			hub, err = sh.EnterLocal(ctx, uint16(n), listen.Peek(), st.Peek().DeviceTitle)
			return err
		}, func() {
			sh.SetHub(hub)
			toast.Show(p.c, toast.Toast{Title: "已切换到本机独立端点", Description: web(), Tone: toast.Success})
		})
	}
	stop := func() {
		p.work(busy, "停止失败", func(context.Context) error { sh.StopLocal(); return nil }, func() {
			toast.Show(p.c, toast.Toast{Title: "本机独立端点已停止", Tone: toast.Success})
		})
	}
	switchFrom := func(t HubTarget) {
		var hub *client.Hub
		busy.Set(true)
		p.scope.Do(func(ctx context.Context) (err error) {
			hub, err = sh.SwitchFromLocal(ctx, appshell.Target{ID: t.ID, Title: t.Title, URL: t.URL})
			return err
		}, func(err error) {
			busy.Set(false)
			switch {
			case err != nil && err != appshell.ErrNotPaired:
				toast.Show(p.c, toast.Toast{Title: "连不上这个 Hub，仍在使用本机端点", Description: toast.Message(err), Tone: toast.Error})
			default:
				switching.Set(false)
				if err != nil {
					sh.Leave(err)
					return
				}
				sh.SetHub(hub)
			}
		})
	}

	p.foldSection(foldSection{id: "desktop-standalone", title: "本机独立端点（T3code 模式 · 衍生本地 Web）", desc: "在本机运行完整的 Hub 和节点，同时开放本地 Web 端",
		rows: []string{"desktop-standalone-row"}, open: standalone, action: func() {
			ui.Row().Style(s.Gap(6), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
				ui.Show(standalone, func() {
					ui.PrimaryButton("").Label("切换到网址…").Style(theme.Primary, p.xs()).Disabled(busy.Get).OnClick(func() { switching.Set(true) }).Children(func() {
						icon.Of(icon.Link2, 14)
						ui.Text("切换到网址…")
					})
				})
				ui.Show(running, func() {
					ui.Button("").Label("打开本地 Web 端").Style(theme.Outline, p.xs()).OnClick(func() { p.c.OpenURL(web()) }).Children(func() {
						icon.Of(icon.ExternalLink, 14)
						ui.Text("打开本地 Web 端")
					})
				})
				ui.Show(func() bool { return running() && !standalone() }, func() {
					ui.Button("停止").Style(theme.Ghost, p.xs()).Disabled(busy.Get).OnClick(stop)
				})
			})
		}, body: func() {
			p.item(item{id: "desktop-standalone-row",
				title: func() {
					icon.Of(icon.Laptop, 16).Style(s.TextColor(s.Palette.Accent))
					ui.Text("本机独立端点")
					p.badge("当前模式", theme.BadgeSecondary, nil).Hidden(func() bool { return !standalone() })
					p.badge("运行中", theme.BadgeOutline, nil).Hidden(func() bool { return !running() })
				},
				desc: func() {
					ui.Show(running, func() {
						ui.RichText(func() {
							ui.Text("本地 Web 端：")
							ui.Text(web).Style(mono, s.TextColor(s.Palette.Text))
							ui.Text(" ")
							ui.Row().Label("复制").Style(copyLink).OnClick(func() { copy(web()) }).Children(func() {
								icon.Of(icon.Copy, 12)
								ui.Text(func() string {
									if copied() {
										return "已复制"
									}
									return "复制"
								})
							})
						})
					}, func() {
						ui.Text("在本机独立运行完整 Hub 与本地节点，不连接外部网站，同时开放本地 127.0.0.1 Web 端。")
					})
				},
				control: func() {
					ui.PrimaryButton("").Label(func() string { return endpointWords(standalone()) }).Style(theme.Primary, p.xs()).Disabled(busy.Get).OnClick(activate).Children(func() {
						ui.Text(func() string { return endpointWords(standalone()) })
					})
				},
				under: func() {
					ui.Row().Style(settingsRow).Children(func() {
						ui.Row().Style(settingLbl).Children(func() {
							ui.Text("端口").Style(muted)
							ui.TextInput(port).Label("端口").Style(portField)
						})
						ui.Row().Style(settingLbl).Children(func() {
							ui.Text("允许局域网设备访问 (0.0.0.0)").Style(muted)
							toggle(p.shell, listen, "允许局域网设备访问")
						})
					})
				}})
		}})
	ui.Watch(port.Get, func(v, _ string) {
		if digits := onlyDigits(v); digits != v {
			port.Set(digits)
		}
	})
	SwitchToHub(switching, func() []Hub { return desktopHubs(st.Get()) }, busy.Get, switchFrom)
}

func endpointWords(standalone bool) string {
	if standalone {
		return "应用设置并重启"
	}
	return "切换到本机端点"
}

func portOr(kept uint16) int {
	if kept == 0 {
		return defaultPort
	}
	return int(kept)
}

func onlyDigits(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
}

// savedHubs are the hubs the app keeps (the desktop-hubs section): to sync
// with, add, and forget.
func (p *page) savedHubs(st *ui.Signal[appshell.State]) {
	sh := appshell.Current
	busy := ui.NewSignal(false)
	adding := ui.NewSignal(false)
	title, address := ui.NewSignal(""), ui.NewSignal("https://")
	active := func(h appshell.Hub) bool { s := st.Get(); return s.Mode == appshell.Remote && h.ID == s.Active }
	switchTo := func(id string) {
		p.enter(busy, "切换 Hub 失败", func(ctx context.Context) (*client.Hub, error) { return sh.Enter(ctx, id) })
	}
	add := func() {
		var hub *client.Hub
		busy.Set(true)
		p.scope.Do(func(ctx context.Context) error {
			id, err := sh.Save(strings.TrimSpace(title.Peek()), strings.TrimSpace(address.Peek()))
			if err != nil {
				return err
			}
			adding.Set(false)
			hub, err = sh.Enter(ctx, id)
			return err
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				sh.Leave(err)
				return
			}
			sh.SetHub(hub)
		})
	}
	forget := func(h appshell.Hub) {
		toast.Confirm(p.c, toast.Request{Title: "移除已保存的 Hub「" + h.Title + "」？", Description: h.URL, Action: "移除", Destructive: true}, func(yes bool) {
			if yes {
				p.work(busy, "删除 Hub 失败", func(context.Context) error { return sh.Remove(h.ID) }, nil)
			}
		})
	}
	p.foldSection(foldSection{id: "desktop-hubs", title: "连接已有 Hub（与现有 Web 同步）", desc: "连接已有的 Hub，和网页端同步",
		rows: []string{"hub"}, open: func() bool { return st.Get().Mode == appshell.Remote }, action: func() {
			ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
				ui.Button("").Label("添加 Hub 地址").Style(theme.Outline, p.xs()).OnClick(func() { adding.Set(!adding.Peek()) }).Children(func() {
					icon.Of(icon.Plus, 14)
					ui.Text("添加 Hub 地址")
				})
			})
		}, body: func() {
			ui.Show(adding.Get, func() {
				ui.Column().Style(addForm).Children(func() {
					ui.Row().Style(addFields).Children(func() {
						ui.TextInput(title).Placeholder("名称（如 Mac mini / 线上站点）").Label("Hub 名称").Style(addField, s.Grow(1), s.MinWidth(144))
						ui.TextInput(address).Placeholder("https://code.example.com 或 http://127.0.0.1:47900").Label("Hub 网址").Style(addField, mono, s.Grow(2), s.MinWidth(208))
					})
					ui.Row().Style(addEnd).Children(func() {
						ui.Button("取消").Style(theme.Ghost, p.xs()).OnClick(func() { adding.Set(false) })
						ui.PrimaryButton("保存并切换").Style(theme.Primary, p.xs()).Disabled(func() bool { return busy.Get() || !IsHubURL(address.Get()) }).OnClick(add)
					})
				})
			})
			ui.For(func() []appshell.Hub { return st.Get().Hubs }, func(h appshell.Hub) appshell.Hub { return h }, func(h appshell.Hub) {
				p.item(item{id: "hub-" + h.ID,
					title: func() {
						muteIcon(icon.Link2)
						ui.Text(h.Title)
						p.badge("当前连接", theme.BadgeSecondary, nil).Hidden(func() bool { return !active(h) })
					},
					desc: func() { ui.Text(h.URL).Style(mono) },
					control: func() {
						ui.Show(func() bool { return !active(h) }, func() {
							ui.Button("切换同步").Style(theme.Outline, p.xs()).Disabled(busy.Get).OnClick(func() { switchTo(h.ID) })
							ui.Show(func() bool { return len(st.Get().Hubs) > 1 }, func() {
								ui.Button("移除").Label("移除 "+h.Title).Style(theme.Ghost, p.xs(), danger).Disabled(busy.Get).OnClick(func() { forget(h) })
							})
						})
					}})
			})
		}})
}

// desktopApp is the app and its updates (the about-desktop section): its
// version, the update, and whether it looks for them and fetches them by
// itself.
func (p *page) desktopApp(st *ui.Signal[appshell.State]) {
	sh := appshell.Current
	busy := ui.NewSignal(false)
	// waiting is the tasks of the endpoint, as a restart is asked, which the
	// person is asked about.
	waiting := ui.NewSignal(0)
	update := func() appshell.Update { return st.Get().Update }
	unsupported := func() bool { return update().Status == appshell.Unsupported }
	version := func() string {
		if v := update().Current; v != "" {
			return v
		}
		return st.Get().Version
	}
	entry := func() *hubv1.Node {
		for _, n := range p.m.Nodes.Get() {
			if i := n.Info.Get(); i.GetEntryHost() && i.GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				return i
			}
		}
		return nil
	}
	desc := func() string {
		cur := st.Get()
		out := "桌面端 " + version()
		hubVersion := p.m.HubUpdate.Get().GetCurrentVersion()
		node := entry()
		active, _ := cur.ActiveHub()
		switch {
		case cur.Mode == appshell.Standalone:
			if hubVersion == "" {
				hubVersion = node.GetInfo().GetVersion()
				if hubVersion == "" {
					hubVersion = version()
				}
			}
			host := ""
			if node != nil {
				host = " · " + node.GetTitle()
			}
			return out + " · 已连接 Hub " + hubVersion + "（独立模式" + host + "）"
		case hubVersion != "" || node.GetInfo().GetVersion() != "":
			if hubVersion == "" {
				hubVersion = node.GetInfo().GetVersion()
			}
			suffix := ""
			if active.Title != "" {
				suffix = "（" + active.Title + "）"
			}
			return out + " · 已连接 Hub " + hubVersion + suffix
		case active.Title != "":
			return out + " · 已连接 Hub（" + active.Title + "）"
		}
		return out
	}
	sm := pick(p.sm, theme.ButtonSM, smNarrowGap)
	check := func() {
		p.work(busy, "检查更新失败", func(context.Context) error { sh.CheckUpdate(); return nil }, nil)
	}
	restart := func(how appshell.Restart) {
		waiting.Set(0)
		p.work(busy, "重启更新失败", func(context.Context) error { return sh.Restart(how) }, nil)
	}
	// restartClick asks how many tasks the endpoint still runs before it
	// restarts.
	restartClick := func() {
		var n int
		p.work(busy, "重启更新失败", func(ctx context.Context) error {
			if st.Peek().Mode == appshell.Standalone {
				n = sh.RunningTasks(ctx)
			}
			if n == 0 {
				return sh.Restart(appshell.RestartNow)
			}
			return nil
		}, func() {
			if n > 0 {
				waiting.Set(n)
			}
		})
	}
	button := func(words string, primary bool, do func()) {
		look := theme.Outline
		if primary {
			look = theme.Primary
		}
		ui.Button("").Label(words).Style(look, sm).Disabled(func() bool { return busy.Get() || words == "检查更新" && unsupported() }).OnClick(do).Children(func() { ui.Text(words) })
	}
	badge := func(words string, variant s.Attr) { p.badge(words, variant, nil) }

	p.section("about-desktop", "桌面应用", nil, func() {
		p.item(item{id: "about-desktop-version",
			title: func() {
				ui.Text("Trizano 桌面端")
				p.badge(func() string { return st.Get().Platform }, theme.BadgeSecondary, nil)
			},
			desc: func() { ui.Text(desc) }})
		p.item(item{id: "about-desktop-update",
			title: func() {
				ui.Text("软件更新")
				ui.DynamicOn(func() [2]any { u := update(); return [2]any{u.Status, u.PendingRestart} }, func(k [2]any) {
					switch k[0] {
					case appshell.Unsupported:
						badge("由系统包管理器更新", theme.BadgeSecondary)
					case appshell.Available:
						p.badge(func() string { return update().Version + " 可用" }, theme.BadgeInfo, nil)
					case appshell.Ready:
						if k[1] == true {
							badge("等待任务结束", theme.BadgeWarning)
						} else {
							badge("待重启", theme.BadgeSuccess)
						}
					default:
						badge("已是最新", theme.BadgeSuccess)
					}
				})
			},
			desc: func() {
				ui.Text(func() string {
					u := update()
					switch u.Status {
					case appshell.Unsupported:
						return "当前安装位置不支持应用内自更新，请通过系统包管理器或安装包更新。"
					case appshell.Available:
						return "当前 " + version() + " → 新版本 " + u.Version + "，点击打开更新说明并安装"
					case appshell.Ready:
						if u.PendingRestart {
							return "本机还有 " + strconv.Itoa(u.Waiting) + " 个任务在运行，全部完成后自动重启更新到 " + u.Version
						}
						return "Trizano " + u.Version + " 已下载并校验通过，重启后生效"
					}
					if !u.LastCheck.IsZero() {
						return "当前 " + version() + " 是最新版本 · 上次检查：" + format.RelativeTime(u.LastCheck, p.c.Now())
					}
					return "当前 " + version() + " 是最新版本"
				})
			},
			control: func() {
				ui.DynamicOn(func() [2]any { u := update(); return [2]any{u.Status, u.PendingRestart} }, func(k [2]any) {
					switch {
					case k[0] == appshell.Available:
						button("安装更新", true, check)
					case k[0] == appshell.Ready && k[1] == true:
						button("取消等待", false, func() { restart(appshell.RestartCancel) })
						button("仍要重启", true, func() { restart(appshell.RestartNow) })
					case k[0] == appshell.Ready:
						button("立即重新启动", true, restartClick)
					default:
						button("检查更新", false, check)
					}
				})
			}})
		p.row(row{id: "about-desktop-auto-check", title: "自动检查更新", desc: "每 24 小时在后台静默检查新版本，不打断当前会话", toggle: true, control: func() {
			p.updateSwitch("自动检查更新", busy, unsupported, func() bool { return update().AutoCheck }, func(on bool) { sh.SetAutoUpdate(&on, nil) })
		}})
		p.row(row{id: "about-desktop-auto-download", title: "自动下载并安装更新", desc: "发现新版本后后台下载并校验，下次启动 Trizano 时自动生效", toggle: true, control: func() {
			p.updateSwitch("自动下载并安装更新", busy, unsupported, func() bool { return update().AutoDownload }, func(on bool) { sh.SetAutoUpdate(nil, &on) })
		}})
		p.drawing(st)
	})
	p.restartAsk(waiting, restart)
}

// drawingNames are the settings' words for how the app draws.
var drawingNames = map[appshell.Drawing]string{appshell.DrawCPU: "省内存", appshell.DrawGPU: "显卡加速"}

// drawing is the row choosing how the app draws from its next start, which
// says how it draws now: the system's default is marked, and a choice MYGO_GPU
// overrides says so.
func (p *page) drawing(st *ui.Signal[appshell.State]) {
	render := func() appshell.Render { return st.Get().Render }
	def := st.Peek().Render.Default
	var options []choice[appshell.Drawing]
	for _, d := range []appshell.Drawing{appshell.DrawCPU, appshell.DrawGPU} {
		words := drawingNames[d]
		if d == def {
			words += "（默认）"
		}
		options = append(options, choice[appshell.Drawing]{value: d, label: words})
	}
	var value *ui.Signal[appshell.Drawing]
	value = bridge(func() appshell.Drawing { return render().Chosen }, func(d appshell.Drawing) {
		p.attempt("保存绘制方式失败", func(context.Context) error { return appshell.Current.SetDrawing(d) }, func(ok bool) {
			if !ok {
				value.Set(st.Peek().Render.Chosen)
			}
		})
	})
	p.item(item{id: "about-desktop-drawing",
		title: func() {
			ui.Text("绘制方式")
			p.badge(func() string { return "当前：" + drawingNames[render().Using] }, theme.BadgeSecondary, nil)
			ui.Show(func() bool { r := render(); return !r.Forced && r.Chosen != r.Using }, func() {
				p.badge("重启后生效", theme.BadgeWarning, nil)
			})
		},
		desc: func() {
			ui.Text(func() string {
				out := "省内存：用 CPU 画界面，在 Windows 上比显卡加速少占约 95 MB 内存；4K、Retina 这类高分屏上滚动和拖动可能不够顺。显卡加速：用显卡画，更顺，但多占内存。改了以后重启 Trizano 才生效。"
				if render().Forced {
					out += "现在由环境变量 MYGO_GPU 决定怎么画，这里的选择要等去掉它才生效。"
				}
				return out
			})
		},
		control: func() { selectOf(p.shell, value, options, "绘制方式") },
	})
}

// updateSwitch is the switch of an update setting, which waits while the
// update is unsupported or busy.
func (p *page) updateSwitch(name string, busy *ui.Signal[bool], unsupported, get func() bool, set func(bool)) {
	toggle(p.shell, bridge(get, set), name).Disabled(func() bool { return busy.Get() || unsupported() })
}

// restartAsk is the dialog asking what to do with the tasks of the local
// endpoint a restart would meet: wait for them, restart anyway, or not.
func (p *page) restartAsk(tasks *ui.Signal[int], restart func(appshell.Restart)) {
	open := ui.NewSignal(false)
	ui.Watch(tasks.Get, func(n, _ int) { open.Set(n > 0) })
	close := func() { tasks.Set(0) }
	ui.Show(open.Get, func() {
		dialog.Frame(p.c, dialog.Options{Label: "重新启动以完成更新", MaxWidth: 512, Close: close}, func(wide func() bool) {
			dialog.Header(wide, nil, "重新启动以完成更新", func() string {
				return "本机还有 " + strconv.Itoa(tasks.Get()) + " 个任务在运行，它们会在后台继续，界面会短暂重连"
			})
			dialog.Footer(wide, nil, func(tall s.Attr) {
				ui.Button("取消").Style(theme.Outline, tall).OnClick(close)
				ui.Button("等任务结束后重启").Style(theme.Outline, tall).OnClick(func() { restart(appshell.RestartWhenIdle) })
				ui.PrimaryButton("仍要重启").Style(theme.Primary, tall).OnClick(func() { restart(appshell.RestartNow) })
			})
		})
	})
}

// showEntries says the devices page lists the entries of the roster: the
// desktop app shows them while it syncs with a hub, not with its own
// endpoint, whose only entry is itself.
func showEntries() bool {
	return appshell.Current == nil || appshell.Current.State().Mode == appshell.Remote
}
