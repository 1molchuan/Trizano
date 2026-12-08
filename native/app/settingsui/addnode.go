package settingsui

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// Where the setup scripts are, which the commands to copy fetch.
const (
	setupSH  = "https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh"
	setupPS1 = "https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1"
)

// onlineTimeout is how long an approved node has to connect back before
// the hints show, the web's 30 s; copiedTime how long 已复制 shows, its
// 1800 ms.
const (
	onlineTimeout = 30 * time.Second
	copiedTime    = 1800 * time.Millisecond
)

var (
	// The two ways: grid-cols-2 gap-1 rounded-lg border bg-muted/40 p-1
	// text-xs; a way rounded-md px-2.5 py-1.5 font-medium, muted till
	// hovered, the one chosen on bg-background with shadow-xs.
	ways   = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)))
	way    = s.Of(s.Grow(1), s.Basis(0), s.Height(s.Auto), s.Padding(6, 10), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Medium), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)), s.Pressed())
	wayOn  = s.Of(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	column = s.Of(s.Gap(12), theme.TextSM)
	// A field and its words: gap-1.5, the words text-xs muted.
	labeled   = s.Of(s.Gap(6))
	smallNote = s.Of(theme.TextXS, muted)
	field     = s.Of(theme.Field, s.Width(s.Fill))
	// The command: overflow-hidden rounded-lg border bg-muted/40; its bar
	// border-b bg-muted/60 px-2 py-1.5, its systems rounded px-2 py-0.5
	// text-[11px], the one chosen on bg-background, font-medium, shadow-2xs;
	// the command px-3 py-2 font-mono text-xs leading-relaxed, broken
	// anywhere.
	commandBox = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), s.Overflow(s.Clip))
	commandBar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(6, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.6)))
	system     = s.Of(s.Height(s.Auto), s.Padding(2, 8), s.Radius(theme.RadiusSM), s.BorderWidth(0), s.Background(s.Transparent), theme.Text2XS, s.FontWeight(s.Regular), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)), s.Pressed())
	systemOn   = s.Of(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.FontWeight(s.Medium), s.Shadow(s.BoxShadow{Y: 1, Color: theme.ShadowXS}))
	command    = s.Of(s.Padding(8, 12), mono, theme.TextXS, s.FixedLineHeight(19.5), s.BreakAll(true))
	// What tells that something goes on: rounded-lg bg-info/10 px-3 py-2
	// text-info-foreground text-xs, gap-2; its aside text-[11px] at 80%.
	waitingBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.Background(theme.Info.Alpha(0.1)), s.TextColor(theme.InfoForeground), theme.TextXS)
	waitingSide = s.Of(s.Margin(0, 0, 0, s.AutoMargin), theme.Text2XS, s.Opacity(0.8))
	quietNote   = s.Of(theme.Text2XS, s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
	// The steps once approved: gap-1.5 text-xs muted, each font-medium,
	// the arrows at 45%.
	steps     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), theme.TextXS, muted)
	stepDone  = s.Of(s.FontWeight(s.Medium), s.TextColor(theme.SuccessForeground))
	stepWait  = s.Of(s.FontWeight(s.Medium), s.TextColor(theme.WarningForeground))
	stepArrow = s.Opacity(0.45)
	// Online: rounded-xl border-success/50 bg-success/10 p-3.5 gap-2; the
	// machine's line rounded-lg border bg-card px-2.5 py-2 text-xs gap-2,
	// its dot size-2.
	onlineBox  = s.Of(s.Gap(8), s.Padding(14), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Success.Alpha(0.5)), s.Background(s.Palette.Success.Alpha(0.1)))
	onlineHead = s.Of(theme.TextSM, s.FontWeight(s.Semibold), s.TextColor(theme.SuccessForeground))
	onlineLine = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.TextXS)
	bigDot     = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(s.Palette.Success))
	// Late: the same in warning, its hints a list of text-xs muted,
	// leading-relaxed, space-y-1.5, pl-4; inline code rounded bg-muted
	// px-1 py-0.5 font-mono text-[11px].
	lateBox   = s.Of(onlineBox, s.BorderColor(s.Palette.Warning.Alpha(0.5)), s.Background(s.Palette.Warning.Alpha(0.1)))
	lateHead  = s.Of(theme.TextXS, s.FontWeight(s.Semibold), s.TextColor(theme.WarningForeground))
	hints     = s.Of(s.Gap(6), theme.TextXS, s.FixedLineHeight(19.5), muted)
	hint      = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(4))
	codeSpan  = s.Of(s.Background(theme.Muted), s.Radius(4), s.Padding(2, 4), mono, s.FontSize(11), s.TextColor(s.Palette.Text))
	stillLine = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextXS, muted)
	// An ssh host: rounded-md px-2 py-1.5 gap-2 text-sm, on bg-accent
	// hovered or chosen; the list max-h-56 rounded-lg border p-1.
	hostList = s.Of(s.MaxHeight(224), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(4))
	hostRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Height(s.Auto), s.Padding(6, 8), s.Radius(theme.RadiusMD), s.BorderWidth(0),
		s.Background(s.Transparent), theme.TextSM, s.FontWeight(s.Regular), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed())
	hostOn = s.Background(s.Palette.SurfaceHover)
	// The enrollment inline: rounded-xl border-primary/40 bg-card p-3 gap-2;
	// its code field h-9, font-mono semibold, tracking-[0.25em].
	enrollBox  = s.Of(s.Gap(8), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.4)), s.Background(theme.Card))
	enrollHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))
	codeField  = s.Of(field, s.Height(36), mono, s.FontWeight(s.Semibold), s.LetterSpacing(3.5))
	buttonsEnd = s.Of(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8))
)

// setupCommand is the command that makes a machine a node of the hub at
// origin, on Linux and macOS or on Windows (buildSetupCommand).
func setupCommand(windows bool, origin string) string {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if windows {
		return `$env:TRIZANO_HUB="` + origin + `"; irm ` + setupPS1 + " | iex"
	}
	return "curl -fsSL " + setupSH + " | sh -s -- --role node --hub " + origin
}

// defaultTitle is the title the hub gives a machine when none is set.
func defaultTitle(destination, distro string) string {
	switch {
	case distro == "":
		return destination
	case destination == "":
		return "WSL " + distro
	}
	return destination + " · WSL " + distro
}

// approval is the node approved here, which the form waits to see online.
type approval struct{ id, title string }

// addNode is the dialog adding a machine: one that connects itself with
// the command it runs and the code it shows, approved here, or one the hub
// reaches over ssh (AddNodeForm).
func (p *page) addNode(done func()) {
	scope := p.act.Scope()
	ssh := ui.NewSignal(false)
	windows := ui.NewSignal(false)
	hosts := ui.NewSignalFunc[[]*hubv1.SshHost](nil, nil)
	dest, distro, title := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	hubURL := ui.NewSignal(p.act.Hub().URL)
	copied, waiting, timedOut, busy := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	code := ui.NewSignal("")
	approved := ui.NewSignal[*approval](nil)
	unCopy := func() {}
	ui.OnCleanup(func() { unCopy() })
	target := func() string { return strings.TrimSpace(dest.Get()) }
	wsl := func() string { return strings.TrimSpace(distro.Get()) }

	// Only a hub on Windows has WSL distributions of its own.
	hubOnWindows := ui.NewMemo(func() bool {
		return slices.ContainsFunc(p.m.Nodes.Get(), func(n *state.Node) bool {
			i := n.Info.Get()
			return i.GetEntryHost() && i.GetInfo().GetOs() == "windows"
		})
	})
	enrollment := ui.NewMemo(func() *hubv1.NodeEnrollment {
		if ssh.Get() || approved.Get() != nil {
			return nil
		}
		list := p.m.NodeEnrollments.Get()
		for i := len(list) - 1; i >= 0; i-- {
			if list[i].GetRole() == hubv1.EnrollmentRole_ENROLLMENT_ROLE_NODE {
				return list[i]
			}
		}
		return nil
	})
	live := func() *hubv1.Node {
		a := approved.Get()
		for _, n := range p.m.Nodes.Get() {
			if a != nil && n.ID == a.id {
				return n.Info.Get()
			}
		}
		return nil
	}
	online := func() bool { return live().GetState() == hubv1.NodeState_NODE_STATE_ONLINE }
	shownTitle := func() string { return cmp.Or(live().GetTitle(), approved.Get().title) }

	// The enrollment shown here has no card of its own meanwhile, and a new
	// one starts with no code typed.
	ui.Watch(func() string { return enrollment.Get().GetEnrollment() }, func(id, _ string) {
		code.Set("")
		if id != "" {
			notices.Suppress(p.m, id)
			ui.OnCleanup(func() { notices.Unsuppress(p.m, id) })
		}
	})
	// The hints show once an approved node is not back within 30 s.
	ui.Watch(func() *approval {
		if online() {
			return nil
		}
		return approved.Get()
	}, func(a, _ *approval) {
		timedOut.Set(false)
		if a != nil {
			ui.OnCleanup(p.c.After(onlineTimeout, func() { timedOut.Set(true) }))
		}
	})
	ui.Watch(ssh.Get, func(on, _ bool) {
		if !on {
			return
		}
		var got []*hubv1.SshHost
		ui.OnCleanup(scope.Do(func(ctx context.Context) error {
			res, err := p.act.Hub().Nodes.ListSshHosts(ctx, &hubv1.ListSshHostsRequest{})
			got = res.GetHosts()
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(p.c, toast.Toast{Title: "无法读取 ssh 配置", Description: toast.Message(err), Tone: toast.Error})
				return
			}
			hosts.Set(got)
		}))
	})
	// Digits only, six at most.
	ui.Watch(code.Get, func(v, _ string) {
		keep := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, v)
		if keep = keep[:min(len(keep), 6)]; keep != v {
			code.Set(keep)
		}
	})

	// run is one action at a time (useAction): busy while it runs, a second
	// press ignored meanwhile, its failure toasted.
	run := func(failure string, call func(ctx context.Context) error, then func()) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		scope.Do(call, func(err error) {
			busy.Set(false)
			p.orToast(failure, then)(err)
		})
	}
	add := func() {
		run("无法添加机器", func(ctx context.Context) error {
			_, err := p.act.Hub().Nodes.AddNode(ctx, &hubv1.AddNodeRequest{SshHost: target(), WslDistro: wsl(), Title: strings.TrimSpace(title.Peek())})
			return err
		}, done)
	}
	decide := func(e *hubv1.NodeEnrollment, approve bool) {
		failure := "无法拒绝节点"
		if approve {
			failure = "无法批准节点"
		}
		var node *hubv1.Node
		run(failure, func(ctx context.Context) error {
			req := &hubv1.DecideNodeEnrollmentRequest{Enrollment: e.GetEnrollment(), Approve: approve}
			if approve {
				req.Code = code.Peek()
			}
			res, err := p.act.Hub().Nodes.DecideNodeEnrollment(ctx, req)
			node = res.GetNode()
			return err
		}, func() {
			if approve {
				approved.Set(&approval{id: strings.TrimPrefix(node.GetName(), "nodes/"), title: cmp.Or(node.GetTitle(), e.GetTitle())})
				code.Set("")
			}
		})
	}
	copyCommand := func() {
		p.c.WriteClipboardThen(setupCommand(windows.Peek(), hubURL.Peek()), func(err error) {
			if err != nil {
				toast.Show(p.c, toast.Toast{Title: "复制失败", Description: "请手动复制下方命令", Tone: toast.Error})
				return
			}
			copied.Set(true)
			waiting.Set(true)
			unCopy()
			unCopy = p.c.After(copiedTime, func() { copied.Set(false) })
		})
	}
	reset := func() {
		approved.Set(nil)
		timedOut.Set(false)
		waiting.Set(false)
		code.Set("")
	}

	big := pick(p.sm, none, defaultNarrow)
	input := func(value *ui.Signal[string], placeholder func() string, name string, look s.Attr) ui.Element {
		return ui.TextInput(value).Placeholder(placeholder).Label(name).Style(field, big, look)
	}
	words := func(text any) { label(text).Style(smallNote) }
	fixed := func(v string) func() string { return func() string { return v } }

	dialog.Frame(p.c, dialog.Options{Label: "添加机器", MaxWidth: 512, Close: done}, func(wide func() bool) {
		dialog.Header(wide, nil, "添加机器", func() string {
			switch {
			case ssh.Get():
				return "hub 用自己机器上的 ssh 连过去，第一次连接时自动安装节点程序。需要能免密登录（密钥或 ssh-agent）。Windows 机器上，节点直接运行在 Windows 上，或运行在它的某个 WSL 分发里；直接运行时上传要用 sshd 的 SFTP。"
			case approved.Get() == nil:
				return "在目标机器上运行一键命令主动连接 Hub，无需在目标机器开启 SSH 或公网端口。"
			case online():
				return "目标机器已完成注册与常驻服务启动，可以立即在其上新建会话。"
			}
			return "节点已获得批准，正在等待目标机器建立反向连接。"
		})
		dialog.Panel(s.Gap(12), func() {
			ui.Show(func() bool { return approved.Get() == nil }, func() {
				ui.Row().Style(ways).Children(func() {
					for _, w := range []struct {
						ssh  bool
						text string
					}{{false, "节点主动接入"}, {true, "通过 SSH 连接"}} {
						ui.Button(w.text).Style(way, s.When(func() bool { return ssh.Get() == w.ssh }, wayOn)).OnClick(func() { ssh.Set(w.ssh) })
					}
				})
			})
			ui.DynamicOn(func() int {
				switch {
				case ssh.Get():
					return 0
				case approved.Get() != nil:
					return 1
				}
				return 2
			}, func(view int) {
				switch view {
				case 0:
					p.sshForm(hosts, dest, distro, title, hubOnWindows.Get, input, words)
				case 1:
					p.approvedView(hubURL, online, timedOut.Get, shownTitle, live)
				default:
					ui.Column().Style(column).Children(func() {
						ui.Show(func() bool { return enrollment.Get() == nil }, func() {
							ui.Column().Style(labeled).Children(func() {
								words("入口对外地址（目标机器可访问的 HTTPS 地址）")
								input(hubURL, fixed("https://hub.example.com"), "入口对外地址", mono)
							})
						})
						ui.Column().Style(labeled).Children(func() {
							ui.Show(func() bool { return enrollment.Get() == nil }, func() { words("1. 在目标机器终端运行以下命令：") })
							p.commandBlock(windows, hubURL, copied, copyCommand)
						})
						ui.DynamicOn(enrollment.Get, func(e *hubv1.NodeEnrollment) {
							switch {
							case e != nil:
								p.enrollmentCard(e, code, busy.Get, func(approve bool) { decide(e, approve) })
							default:
								ui.Show(waiting.Get, func() {
									ui.Row().Style(waitingBox).Children(func() {
										icon.Spinner(12, "Loading")
										ui.Text("等待目标机器连接…")
										ui.Text("收到请求将在此处直接展开审批").Style(waitingSide)
									})
								})
								ui.Text("安全提示：批准一个节点，就等于信任它能通过跨节点委派编排其他节点。").Style(quietNote)
							}
						})
					})
				}
			})
		})
		dialog.Footer(wide, dialog.Tall, nil, func(tall s.Attr) {
			look := s.Of(big, tall)
			ui.Show(ssh.Get, func() {
				ui.Button("取消").Style(theme.Ghost, look).OnClick(done)
				ui.Button("").Label("添加").Style(theme.Primary, look).Disabled(func() bool {
					return busy.Get() || target() == "" && !(hubOnWindows.Get() && wsl() != "")
				}).OnClick(add).Children(func() {
					ui.Show(busy.Get, func() { icon.Spinner(16, "Loading") })
					ui.Text("添加")
				})
			}, func() {
				ui.Show(func() bool { return approved.Get() != nil && online() }, func() {
					ui.Button("继续添加").Style(theme.Ghost, look).OnClick(reset)
					ui.Button("完成").Style(theme.Primary, look).OnClick(done)
				}, func() {
					ui.Button("关闭").Style(theme.Primary, look).OnClick(done)
				})
			})
		})
	})
}

// commandBlock is the command to run, for Linux and macOS or for Windows,
// and its copying.
func (p *page) commandBlock(windows *ui.Signal[bool], hubURL *ui.Signal[string], copied *ui.Signal[bool], copyCommand func()) {
	ui.Column().Style(commandBox).Children(func() {
		ui.Row().Style(commandBar).Children(func() {
			ui.Row().Style(s.Gap(4)).Children(func() {
				for _, sys := range []struct {
					win  bool
					text string
				}{{false, "Linux / macOS"}, {true, "Windows"}} {
					ui.Button(sys.text).Style(system, s.When(func() bool { return windows.Get() == sys.win }, systemOn)).OnClick(func() { windows.Set(sys.win) })
				}
			})
			ui.Button("").Label(func() string {
				if copied.Get() {
					return "已复制"
				}
				return "复制命令"
			}).Style(theme.Ghost, p.xs()).OnClick(copyCommand).Children(func() {
				ui.Show(copied.Get, func() {
					icon.Of(icon.Check, 12).Style(s.TextColor(s.Palette.Success))
					ui.Text("已复制")
				}, func() {
					icon.Of(icon.Copy, 12)
					ui.Text("复制命令")
				})
			})
		})
		ui.Text(func() string { return setupCommand(windows.Get(), hubURL.Get()) }).Selectable().DragAxis(s.Horizontal).Style(command)
	})
}

// enrollmentCard is the node asking to join, inline, with the field of the
// code it shows (InlineEnrollmentCard).
func (p *page) enrollmentCard(e *hubv1.NodeEnrollment, code *ui.Signal[string], busy func() bool, decide func(approve bool)) {
	can := func() bool { return e.GetProven() && len(code.Get()) == 6 }
	meta := e.GetMetadata()
	// Who and what it runs, each as much as it told.
	var host []string
	if u, h := meta.GetUser(), meta.GetHostname(); u != "" && h != "" {
		host = append(host, u+"@"+h)
	} else if u+h != "" {
		host = append(host, h+u)
	}
	if o, a := meta.GetOs(), meta.GetArch(); o != "" && a != "" {
		host = append(host, o+"/"+a)
	} else if o+a != "" {
		host = append(host, o+a)
	}
	from := "来自 " + cmp.Or(e.GetRemoteAddr(), "未知地址")
	if e.GetKeyFingerprint() != "" {
		from += " · " + e.GetKeyFingerprint()
	}
	small := pick(p.sm, theme.ButtonSM, smNarrow)
	ui.Column().Style(enrollBox).Label("「" + e.GetTitle() + "」请求接入").Children(func() {
		ui.Row().Style(enrollHead).Children(func() {
			p.badge("节点", theme.BadgeSecondary, nil)
			ui.Text("「"+e.GetTitle()+"」请求接入").Style(theme.TextSM, s.FontWeight(s.Medium), oneLine)
			ui.Text(pickText(e.GetProven(), "待批准", "等待验证…")).Style(theme.TextXS, warningText, s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true))
		})
		if len(host) > 0 {
			ui.Text(strings.Join(host, " · ")).Style(metaText)
		}
		ui.Text(from).Style(smallNote, s.BreakAll(true))
		ui.TextInput(code).Placeholder("输入节点终端 6 位验证码").OnSubmit(func() {
			if can() && !busy() {
				decide(true)
			}
		}).Label("节点 6 位验证码").Disabled(func() bool { return busy() || !e.GetProven() }).Style(codeField, pick(p.sm, none, s.FontSize(16)))
		ui.Text("批准后，该节点可经跨节点委派编排其他节点。").Style(quietNote)
		ui.Row().Style(buttonsEnd).Children(func() {
			ui.Button("拒绝").Style(theme.Ghost, small).Disabled(busy).OnClick(func() { decide(false) })
			ui.Button(pickText(e.GetProven(), "允许接入", "等待节点验证…")).Style(theme.Primary, small).Disabled(func() bool { return busy() || !can() }).OnClick(func() { decide(true) })
		})
	})
}

// approvedView is the approved node's way back: the steps, then online, or
// late with hints to look into, or still waiting.
func (p *page) approvedView(hubURL *ui.Signal[string], online, late func() bool, title func() string, live func() *hubv1.Node) {
	ui.Column().Style(column).Children(func() {
		ui.Row().Style(steps).Children(func() {
			ui.Text("1. 运行命令 ✓").Style(stepDone)
			ui.Text("›").Style(stepArrow)
			ui.Text("2. 核对并批准 ✓").Style(stepDone)
			ui.Text("›").Style(stepArrow)
			ui.Text(func() string {
				switch {
				case online():
					return "3. 节点连回 ✓"
				case late():
					return "3. 等待连回（30s+）"
				}
				return "3. 等待连回…"
			}).Style(pick(online, stepDone, stepWait))
		})
		ui.DynamicOn(func() int {
			switch {
			case online():
				return 0
			case late():
				return 1
			}
			return 2
		}, func(view int) {
			switch view {
			case 0:
				ui.Column().Style(onlineBox).Children(func() {
					ui.Text("已上线 ✓").Style(onlineHead)
					ui.Text(func() string {
						return "「" + title() + "」已注册常驻服务并连回 Hub，以后开机自动保持在线。"
					}).Style(smallNote)
					ui.Row().Style(onlineLine).Children(func() {
						ui.Box().Style(bigDot)
						ui.Text(title).Style(s.FontWeight(s.Medium))
						ui.Text(func() string {
							i := live().GetInfo()
							return i.GetOs() + "/" + i.GetArch() + " · " + i.GetVersion()
						}).Style(mono, muted).Hidden(func() bool { return live().GetInfo() == nil })
						ui.Text("在线").Style(s.Margin(0, 0, 0, s.AutoMargin), s.TextColor(theme.SuccessForeground))
					})
				})
			case 1:
				ui.Column().Style(lateBox).Children(func() {
					ui.Text(func() string { return "已批准「" + title() + "」，但 30 秒内尚未上线" }).Style(lateHead)
					ui.Column().Style(hints).Children(func() {
						hintLine("1.", func() {
							ui.Text("检查目标机器上的节点服务是否运行：Linux 执行 ")
							ui.Text("systemctl --user status trizano-h3").Style(codeSpan)
							ui.Text("，Windows 查看计划任务 ")
							ui.Text(`\Trizano\trizano-h3`).Style(codeSpan)
							ui.Text("。")
						})
						hintLine("2.", func() {
							ui.Text("确认目标机器能直连 ")
							ui.Text(func() string { return strings.TrimRight(strings.TrimSpace(hubURL.Get()), "/") }).Style(codeSpan)
							ui.Text("，没有被代理拦截或 TLS 证书错误。")
						})
						hintLine("3.", func() {
							ui.Text("查看目标机器最近日志定位原因： ")
							ui.Text("trizano-h3 logs").Style(codeSpan)
							ui.Text("。")
						})
					})
				})
				ui.Row().Style(stillLine).Children(func() {
					icon.Spinner(12, "Loading")
					ui.Text(func() string {
						return "仍在后台等待「" + title() + "」上线，连回后会自动出现在侧栏机器列表"
					})
				})
			default:
				ui.Row().Style(waitingBox, s.PaddingY(10)).Children(func() {
					icon.Spinner(14, "Loading")
					ui.Text(func() string { return "已批准「" + title() + "」，正在等待目标机器连回 Hub…" })
				})
			}
		})
	})
}

// hintLine is an item of a numbered list, its words in a paragraph.
func hintLine(n string, words func()) {
	ui.Row().Style(hint).Children(func() {
		ui.Text(n).Style(s.Width(16), s.NoShrink(true))
		ui.RichText(words).Style(s.Grow(1), s.MinWidth(0))
	})
}

// sshForm is the machine the hub reaches over ssh: a host of its config, or
// a destination typed, a WSL distribution and a title.
func (p *page) sshForm(hosts *ui.Signal[[]*hubv1.SshHost], dest, distro, title *ui.Signal[string], hubOnWindows func() bool,
	input func(*ui.Signal[string], func() string, string, s.Attr) ui.Element, words func(any)) {
	ui.Show(func() bool { return len(hosts.Get()) > 0 }, func() {
		ui.List(hosts, (*hubv1.SshHost).GetAlias, func(h *hubv1.SshHost, _ ui.ListRow) {
			ui.Button("").Label(h.GetAlias()).Style(hostRow, s.When(func() bool { return dest.Get() == h.GetAlias() }, hostOn)).OnClick(func() { dest.Set(h.GetAlias()) }).Children(func() {
				icon.Of(icon.Server, 16).Style(muted)
				ui.Text(h.GetAlias()).Style(s.FontWeight(s.Medium), s.NoShrink(true))
				where := h.GetHostname()
				if h.GetUser() != "" {
					where = h.GetUser() + "@" + where
				}
				if h.GetPort() != "" {
					where += ":" + h.GetPort()
				}
				ui.Text(where).Style(theme.TextXS, muted, oneLine)
			})
		}).Label("ssh 主机").Style(hostList)
	})
	ui.Column().Style(labeled).Children(func() {
		words(func() string {
			if hubOnWindows() {
				return "ssh 目标（配置里的别名，或 user@host；添加 hub 这台机器的 WSL 分发时留空）"
			}
			return "ssh 目标（配置里的别名，或 user@host）"
		})
		input(dest, func() string { return "vps-hk" }, "ssh 目标", mono)
	})
	ui.Column().Style(labeled).Children(func() {
		words("WSL 分发（可选）")
		input(distro, func() string { return "Ubuntu-24.04" }, "WSL 分发（可选）", mono)
		words(func() string {
			if hubOnWindows() {
				return "只填分发、不填 ssh 目标：添加 hub 这台 Windows 上的分发。两者都填：添加那台 Windows 机器上的分发。"
			}
			return "ssh 目标是 Windows 机器时：留空则节点直接运行在 Windows 上；填写则运行在它的这个 WSL 分发里，可用的分发名用 wsl -l 查看。"
		})
	})
	ui.Column().Style(labeled).Children(func() {
		words("显示名称（可选）")
		input(title, func() string {
			return cmp.Or(defaultTitle(strings.TrimSpace(dest.Get()), strings.TrimSpace(distro.Get())), "香港 VPS")
		}, "显示名称（可选）", none)
	})
}
