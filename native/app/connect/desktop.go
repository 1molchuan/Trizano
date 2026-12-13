//go:build !js

package connect

import (
	"context"
	"errors"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settingsui"
	"github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/client"
)

// The desktop app's connect screen (DesktopSignIn): the local endpoint it
// runs itself, or a hub it keeps, which it pairs with by its own device key.
// It is shown only where there is a shell to ask.

// defaultPort is the port the local endpoint starts on when none was kept
// (DEFAULT_STANDALONE_PORT), and the range a port may be in.
const (
	defaultPort              = 47910
	minPort, maxPort         = 1024, 65535
	dragStrip        float32 = 40
)

var (
	// The page scrolls when the card does not fit (items-center-safe,
	// overflow-y-auto).
	dPage = s.Of(page, s.Overflow(s.Scroll))
	// CardPanel: px-6, gap-3.5; CardFooter: p-6 pt-4, the buttons stretched.
	dPanel  = s.Of(s.Padding(0, 24), s.Gap(14))
	dFooter = s.Of(s.Padding(16, 24, 24, 24), s.Gap(8))
	// The DESKTOP mark: ms-auto rounded border bg-muted/60 px-1.5 py-0.5,
	// font-mono text-[10px], muted.
	mark = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Muted.Alpha(0.6)), mono, s.FontSize(10), s.FixedLineHeight(16), muted)
	mono = theme.Mono
	// The tabs: grid-cols-2 gap-1.5 rounded-xl border bg-muted/40 p-1; a tab
	// rounded-lg px-3 py-2, gap-0.5, muted till hovered, the chosen one on
	// bg-card with shadow-xs and ring-1.
	tabs  = s.Of(s.Gap(6), s.Padding(4), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)))
	tab   = s.Of(s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.Align(s.Start), s.Gap(2), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.Cursor(s.CursorPointer), muted, s.Hover(s.TextColor(s.Palette.Text)))
	tabOn = s.Of(s.Background(theme.Card), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Border}, s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// A tab's title: font-medium text-xs, gap-1.5, its icon text-primary; its
	// words text-[11px] at 75%.
	tabTitle = s.Of(s.Gap(6), s.FontWeight(s.Medium), theme.TextXS)
	tabWords = s.Of(s.FontSize(11), s.FixedLineHeight(16), s.Opacity(0.75))
	// A mode's box: rounded-xl border bg-muted/20 p-3, gap-3 (gap-2 for the
	// hub's).
	modeBox = s.Of(s.Gap(12), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.2)))
	hubBox  = s.Of(modeBox, s.Gap(8))
	about   = s.Of(theme.TextXS, s.FixedLineHeight(20), muted)
	// The address in the words: rounded bg-muted px-1 py-0.5, font-mono text-[11px].
	codeWords = s.Of(mono, s.FontSize(11), s.TextColor(s.Palette.Text), s.Background(theme.Muted), s.Padding(2, 4), s.Radius(theme.RadiusSM))
	field     = s.Of(theme.Field, theme.TextXS, s.Height(32))
	monoField = s.Of(field, mono)
	// The endpoint running: rounded-lg border bg-card px-2.5 py-2, text-xs.
	running = s.Of(s.Gap(8), s.Padding(8, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.TextXS, s.Justify(s.SpaceBetween))
	url     = s.Of(mono, s.FontSize(11), s.SingleLine(true), s.MinWidth(0))
	// A saved hub: rounded-md px-2 py-1.5, text-xs, muted till hovered, the
	// one in use on bg-accent in the foreground.
	saved   = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(6, 8), s.Radius(theme.RadiusMD), theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5)), s.TextColor(s.Palette.Text)))
	savedOn = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.FontWeight(s.Medium))
	savedID = s.Of(mono, s.FontSize(10), s.SingleLine(true), s.MinWidth(0), s.Opacity(0.75))
	// The paired mark: rounded bg-primary/15 px-1.5 py-0.5 text-[10px] in the
	// primary.
	pairedMark = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.Accent.Alpha(0.15)), s.TextColor(s.Palette.Accent), s.FontSize(10), s.FixedLineHeight(14))
	// The switch, as the settings': a track of w-8 h-5 and a knob of 16.
	track = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(999), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Width(32), s.Height(20),
		s.Background(theme.Input), s.Checked(s.Background(s.Palette.Accent)))
	knob = s.Of(s.Radius(999), theme.ShadowSM, s.Width(16), s.Height(16), s.Background(s.Palette.Background))
	// What the page says while it works: gap-2 text-xs, muted.
	working = s.Of(s.Gap(8), theme.TextXS, muted)
	// Pairing's code, as under the card's header.
	gap2 = s.Gap(8)
)

// pairing is a step of pairing with a hub.
type pairingStep struct {
	// active says the code shows; ended says why the pairing did not go on.
	active  bool
	code    string
	message string
}

// desktopView is the desktop app's connect screen; done is called with the
// hub the window enters.
func desktopView(done func(*client.Hub)) {
	c := ui.Current()
	sh := shell.Current
	st := shell.Follow()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	// The screen is outside the window's own, which holds these.
	toast.Viewport()
	toast.Host()
	overlay.Root()

	first := st.Peek()
	notice, failure := sh.TakeReason()
	active := func() (shell.Hub, bool) {
		cur := st.Peek()
		if h, ok := cur.ActiveHub(); ok {
			return h, true
		}
		if len(cur.Hubs) > 0 {
			return cur.Hubs[0], true
		}
		return shell.Hub{}, false
	}
	onRemote := ui.NewSignal(first.Mode == shell.Remote)
	portText := ui.NewSignal(strconv.Itoa(portOr(int(first.Endpoint.Port))))
	listenAll := ui.NewSignal(first.Endpoint.ListenAll)
	h0, _ := active()
	urlInput, nameInput := ui.NewSignal(h0.URL), ui.NewSignal(h0.Title)
	device := ui.NewSignal(first.DeviceTitle)
	fill := func() {
		if h, ok := active(); ok {
			urlInput.Set(h.URL)
			nameInput.Set(h.Title)
		}
	}
	busy := ui.NewSignal(false)
	status := ui.NewSignal("")
	note := ui.NewSignal(notice)
	problem := ui.NewSignal(failure)
	step := ui.NewSignal(pairingStep{})
	stop := func() {}
	ui.OnCleanup(func() { stop() })

	// Only digits are a port.
	ui.Watch(portText.Get, func(v, _ string) {
		if digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, v); digits != v {
			portText.Set(digits)
		}
	})

	// run does one step with the hubs, one at a time, with what it says while
	// it goes; the hub it returns is the one the window enters.
	run := func(words string, fn func(ctx context.Context) (*client.Hub, error)) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		problem.Set("")
		note.Set("")
		status.Set(words)
		go func() {
			hub, err := fn(ctx)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				busy.Set(false)
				status.Set("")
				switch {
				case errors.Is(err, shell.ErrNotPaired):
					fill()
					note.Set(err.Error())
				case err != nil:
					problem.Set(toast.Message(err))
				case hub != nil:
					done(hub)
				}
			})
		}()
	}
	startLocal := func() {
		port, err := strconv.Atoi(strings.TrimSpace(portText.Peek()))
		if err != nil || port < minPort || port > maxPort {
			problem.Set("端口号需为 1024 - 65535 之间的整数")
			return
		}
		run("正在启动本机独立端点并自动初始化…", func(ctx context.Context) (*client.Hub, error) {
			return sh.EnterLocal(ctx, uint16(port), listenAll.Peek(), device.Peek())
		})
	}
	hubURL := func() string { return strings.TrimSpace(urlInput.Peek()) }
	connectURL := func() {
		if !settingsui.IsHubURL(urlInput.Peek()) {
			problem.Set("请输入要连接的 Hub / Web 地址，例如 https://code.example.com 或 http://127.0.0.1:47900")
			return
		}
		run("正在连接目标 Hub…", func(ctx context.Context) (*client.Hub, error) {
			id, err := sh.Save(strings.TrimSpace(nameInput.Peek()), hubURL())
			if err != nil {
				return nil, err
			}
			return sh.Enter(ctx, id)
		})
	}
	switchTo := func(id string) {
		run("正在连接目标 Hub…", func(ctx context.Context) (*client.Hub, error) { return sh.Enter(ctx, id) })
	}
	remove := func(h shell.Hub) {
		toast.Confirm(c, toast.Request{Title: "删除已保存的「" + h.Title + "」？", Description: h.URL, Action: "删除", Destructive: true}, func(yes bool) {
			if !yes {
				return
			}
			run("", func(context.Context) (*client.Hub, error) {
				err := sh.Remove(h.ID)
				c.Post(fill)
				return nil, err
			})
		})
	}
	signInAgain := func() {
		h, _ := active()
		run("", func(ctx context.Context) (*client.Hub, error) { return sh.Enter(ctx, h.ID) })
	}
	pair := func() {
		if !settingsui.IsHubURL(urlInput.Peek()) {
			problem.Set("请先填写要连接的 Hub / Web 地址")
			return
		}
		if busy.Peek() {
			return
		}
		var pctx context.Context
		pctx, stop = context.WithCancel(ctx)
		busy.Set(true)
		problem.Set("")
		note.Set("")
		title, name := strings.TrimSpace(device.Peek()), strings.TrimSpace(nameInput.Peek())
		address := hubURL()
		go func() {
			id, err := sh.Save(name, address)
			var hub *client.Hub
			if err == nil {
				hub, err = sh.Pair(pctx, id, title, func(code string) {
					c.Post(func() {
						if pctx.Err() == nil {
							step.Set(pairingStep{active: true, code: code})
						}
					})
				})
			}
			c.Post(func() {
				if pctx.Err() != nil { // cancelled
					return
				}
				busy.Set(false)
				switch {
				case err == nil:
					done(hub)
				case err.Error() == "这次配对被拒绝了":
					step.Set(pairingStep{message: "这次配对被拒绝了。"})
				case err.Error() == "配对已过期，请重新开始":
					step.Set(pairingStep{message: "配对已过期，请重新开始。"})
				default:
					problem.Set(toast.Message(err))
					step.Set(pairingStep{})
				}
			})
		}()
	}
	cancelPairing := func() {
		stop()
		step.Set(pairingStep{})
		busy.Set(false)
	}
	pairing := func() bool { return step.Get().active }
	// matches says the address typed is that of the hub in use.
	matches := func() bool {
		h, ok := active()
		return ok && strings.TrimRight(strings.TrimSpace(urlInput.Get()), "/") == h.URL
	}
	paired := func() bool {
		h, ok := st.Get().ActiveHub()
		if !ok && len(st.Get().Hubs) > 0 {
			h, ok = st.Get().Hubs[0], true
		}
		return ok && h.Device != "" && matches()
	}
	pickTab := func(remote bool) func() {
		return func() {
			onRemote.Set(remote)
			problem.Set("")
			step.Set(pairingStep{})
		}
	}

	ui.Column().Style(dPage).Children(func() {
		titlebar.Strip(dragStrip)
		ui.Column().Style(card).Children(func() {
			ui.Column().Style(head).Children(func() {
				ui.Row().Style(brand).Children(func() {
					ui.Image(icon.Logo).Style(s.Width(24), s.Height(24))
					ui.Text("Trizano").Style(s.FontSize(14), s.FontWeight(s.Semibold))
					ui.Text("DESKTOP").Style(mark)
				})
				ui.Text(func() string {
					if pairing() {
						return "等待批准当前设备"
					}
					return "选择桌面端工作模式"
				}).Style(title)
				ui.Text(func() string {
					if pairing() {
						return "正在将「" + device.Get() + "」接入 " + strings.TrimSpace(urlInput.Get())
					}
					return "像 T3code 一样独立建立本机端点并衍生本地 Web，或直接同步你已有的远端 Web / Hub。"
				}).Style(theme.TextSM, muted)
			})
			ui.Column().Style(dPanel).Children(func() {
				ui.Show(func() bool { return !pairing() }, func() {
					ui.Row().Style(tabs).Children(func() {
						modeTab(onRemote, false, icon.Laptop, "本机独立端点", "新建本机服务 + 本地 Web", busy.Get, pickTab(false))
						modeTab(onRemote, true, icon.Link2, "连接已有 Hub", "与现有网站 / 服务器同步", busy.Get, pickTab(true))
					})
					ui.Show(func() bool { return !onRemote.Get() }, func() { localBox(st, portText, listenAll) }, func() {
						remoteBox(st, urlInput, nameInput, device, busy, matches, connectURL, switchTo, remove)
					})
				})
				ui.Show(pairing, func() {
					pairingCode(func() string { return step.Get().code }, func() string { return "等待主人批准…" })
				})
				ui.Show(func() bool { return step.Get().message != "" }, func() { ui.Text(func() string { return step.Get().message }).Style(theme.TextSM) })
				ui.Show(func() bool { return note.Get() != "" }, func() { ui.Text(note).Style(about) })
				ui.Show(func() bool { return status.Get() != "" }, func() {
					ui.Row().Style(working).Children(func() {
						icon.Spinner(14, "进行中")
						ui.Text(status)
					})
				})
				ui.Show(func() bool { return problem.Get() != "" }, func() {
					ui.Column().Style(alert, s.Gap(8)).Children(func() {
						ui.Text(problem).Style(theme.TextXS)
						ui.Show(onRemote, func() {
							ui.Button("").Label("重试连接").Style(theme.Outline, theme.ButtonXS, s.AlignSelf(s.Start)).Disabled(busy.Get).OnClick(connectURL).Children(func() {
								icon.Of(icon.RefreshCw, 12)
								ui.Text("重试连接")
							})
						})
					})
				})
			})
			ui.Column().Style(dFooter).Children(func() {
				ui.Show(pairing, func() {
					ui.Button("取消配对").Style(theme.Ghost, s.Width(s.Fill)).OnClick(cancelPairing)
				}, func() {
					ui.Show(func() bool { return !onRemote.Get() }, func() {
						ui.PrimaryButton("").Label(func() string { return enterWords(st.Get()) }).Style(theme.Primary, s.Width(s.Fill)).
							Disabled(func() bool { return busy.Get() || !st.Get().Endpoint.Bundled }).OnClick(startLocal).Children(func() {
							ui.Show(busy, func() { icon.Spinner(16, "进行中") }, func() { icon.Of(icon.Server, 16) })
							ui.Text(func() string { return enterWords(st.Get()) })
						})
					}, func() {
						ui.Show(paired, func() {
							ui.PrimaryButton("").Label("使用当前设备密钥登录").Style(theme.Primary, s.Width(s.Fill)).Disabled(busy.Get).OnClick(signInAgain).Children(func() {
								ui.Show(busy, func() { icon.Spinner(16, "进行中") }, func() { icon.Of(icon.KeyRound, 16) })
								ui.Text("使用当前设备密钥登录")
							})
						})
						ui.Button("").Label("将当前设备配对到此 Hub").Style(s.Dynamic(func() s.Attr {
							if paired() {
								return s.Of(theme.Outline, s.Width(s.Fill))
							}
							return s.Of(theme.Primary, s.Width(s.Fill))
						})).Disabled(func() bool {
							return busy.Get() || !settingsui.IsHubURL(urlInput.Get()) || strings.TrimSpace(device.Get()) == ""
						}).OnClick(pair).Children(func() {
							ui.Show(busy, func() { icon.Spinner(16, "进行中") }, func() { icon.Of(icon.Laptop, 16) })
							ui.Text("将当前设备配对到此 Hub")
						})
					})
				})
			})
		})
	})
}

// portOr is the port to start the endpoint on: the one it kept, else the
// default.
func portOr(kept int) int {
	if kept == 0 {
		return defaultPort
	}
	return kept
}

// enterWords is what the local mode's button says.
func enterWords(st shell.State) string {
	if st.Endpoint.Running {
		return "进入本机端点"
	}
	return "启动本机端点并进入"
}

// modeTab is a tab of the two modes.
func modeTab(on *ui.Signal[bool], remote bool, ic *ui.SVG, name, words string, busy func() bool, pick func()) {
	ui.Column().Label(name).Style(tab, s.When(func() bool { return on.Get() == remote }, tabOn)).Disabled(busy).OnClick(pick).Children(func() {
		ui.Row().Style(tabTitle).Children(func() {
			icon.Of(ic, 14).Style(s.TextColor(s.Palette.Accent))
			ui.Text(name)
		})
		ui.Text(words).Style(tabWords)
	})
}

// localBox is the local mode: what the endpoint is, its port and whether the
// local network may reach it.
func localBox(st *ui.Signal[shell.State], portText *ui.Signal[string], listenAll *ui.Signal[bool]) {
	ui.Column().Style(modeBox).Children(func() {
		ui.RichText(func() {
			ui.Text("在本机启动独立的 Trizano 端点（完全隔离，不连接外部网站），自动完成当前设备认证，同时在 ")
			ui.Text(func() string {
				p := portText.Get()
				if p == "" {
					p = strconv.Itoa(defaultPort)
				}
				return "http://localhost:" + p
			}).Style(codeWords)
			ui.Text(" 提供完整 Web 端。")
		}).Style(about)
		ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4), theme.TextXS).Children(func() {
				ui.Text("本地 Web / API 端口").Style(muted)
				ui.TextInput(portText).Placeholder("47910").Label("本地 Web / API 端口").Style(monoField, s.Height(32))
			})
			ui.Row().Style(s.Gap(8), theme.TextXS, s.Height(32)).Children(func() {
				ui.Text("局域网访问").Style(muted)
				ui.SwitchBase(listenAll).Label("允许局域网设备访问本机端点").Style(track).Children(func() {
					ui.Box().Style(knob, s.Dynamic(func() s.Attr {
						if listenAll.Get() {
							return s.X(12)
						}
						return s.Of()
					}))
				})
			})
		})
		ui.Show(func() bool { return st.Get().Endpoint.Running }, func() {
			ui.Row().Style(running).Children(func() {
				ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
					ui.Box().Style(theme.Dot, s.Background(s.Palette.Success))
					ui.Text(func() string { return st.Get().Endpoint.WebURL }).Style(url)
				})
				ui.Button("").Label("打开 Web").Style(theme.Ghost, theme.ButtonXS).OnClick(func() { ui.Current().OpenURL(st.Peek().Endpoint.WebURL) }).Children(func() {
					icon.Of(icon.ExternalLink, 12)
					ui.Text("打开 Web")
				})
			})
		})
		ui.Show(func() bool { return !st.Get().Endpoint.Bundled }, func() {
			ui.Text("未检测到内嵌的本机服务端二进制，请重新安装完整桌面包或切换到「连接已有 Hub」。").Style(alert)
		})
	})
}

// remoteBox is the remote mode: the hub's address, the hubs kept and the
// name this device pairs under.
func remoteBox(st *ui.Signal[shell.State], urlInput, nameInput, device *ui.Signal[string], busy *ui.Signal[bool],
	selected func() bool, connect func(), switchTo func(string), remove func(shell.Hub)) {
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Column().Style(hubBox).Children(func() {
			ui.Column().Style(s.Gap(4), theme.TextXS).Children(func() {
				ui.Row().Style(s.Gap(6), s.FontWeight(s.Medium)).Children(func() {
					icon.Of(icon.Globe, 14).Style(muted)
					ui.Text("目标 Hub / 网站链接")
				})
				ui.TextInput(urlInput).Placeholder("https://code.example.com 或 http://127.0.0.1:47900").OnSubmit(connect).Label("目标 Hub / 网站链接").Style(monoField)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.TextInput(nameInput).Placeholder("备注名称（可选，如 Mac mini）").Label("备注名称").Style(field, s.Grow(1))
				ui.Button("").Label("连接").Style(theme.Outline, theme.ButtonSM).
					Disabled(func() bool { return busy.Get() || !settingsui.IsHubURL(urlInput.Get()) }).OnClick(connect).Children(func() {
					icon.Of(icon.Check, 14)
					ui.Text("连接")
				})
			})
			ui.Show(func() bool { return len(st.Get().Hubs) > 0 }, func() {
				ui.Column().Style(s.Margin(4, 0, 0, 0), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Gap(4)).Children(func() {
					ui.Text("已保存端点").Style(s.FontSize(11), s.FixedLineHeight(16), muted)
					ui.For(func() []shell.Hub { return st.Get().Hubs }, func(h shell.Hub) shell.Hub { return h }, func(h shell.Hub) {
						ui.Row().Style(s.Gap(4)).Children(func() {
							ui.Row().Label(h.Title).Style(saved, s.When(func() bool { return h.ID == st.Get().Active && selected() }, savedOn)).
								Disabled(busy.Get).OnClick(func() { switchTo(h.ID) }).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(h.Title).Style(s.SingleLine(true), s.MinWidth(0))
									ui.Text(h.URL).Style(savedID)
								})
								if h.Device != "" {
									ui.Text("已配对").Style(pairedMark)
								}
							})
							ui.Show(func() bool { return len(st.Get().Hubs) > 1 }, func() {
								ui.Button("").Label("删除 "+h.Title).Style(theme.Ghost, theme.ButtonIconXS, muted).Disabled(busy.Get).OnClick(func() { remove(h) }).Children(func() {
									icon.Of(icon.Trash2, 12)
								})
							})
						})
					})
				})
			})
		})
		ui.Column().Style(s.Gap(4), theme.TextXS).Children(func() {
			ui.Row().Style(s.Gap(6), muted).Children(func() {
				icon.Of(icon.Laptop, 14)
				ui.Text("当前设备标识（审批时会显示此设备名）")
			})
			ui.TextInput(device).Placeholder(st.Peek().DeviceTitle).Label("当前设备标识").Style(field)
		})
	})
}
