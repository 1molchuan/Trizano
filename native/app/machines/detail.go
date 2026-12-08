package machines

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/health"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The telemetry of the machine chosen (NodeTelemetryDetail.tsx).

const (
	// cpuChart and netChart are the heights of the processor's and the
	// memory's charts, and of the network's.
	cpuChart, netChart = 76, 52
	// netFloor is the least top of the network's charts: 1 KiB/s.
	netFloor = 1024
	// maxNICs is how many network interfaces show.
	maxNICs = 6
)

var (
	// A card: rounded-card border bg-card, p-4 and p-5 from sm.
	panel     = s.Of(theme.CardBox)
	roomSmall = s.Padding(16)
	roomLarge = s.Padding(20)
	h2Big     = s.Of(s.FontSize(16), s.FixedLineHeight(24), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	h3        = s.Of(theme.TextSM, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	fg        = s.TextColor(s.Palette.Text)
	small     = s.Of(theme.TextXS, muted)
	// The tile of a machine offline: size-10 rounded-xl bg-muted.
	bigTile = s.Of(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(theme.RadiusXL), s.Background(theme.Muted), s.Align(s.Center), s.Justify(s.Center), muted)
	// The card of a stream that failed: border-destructive/40
	// bg-error-surface/60 p-5.
	failed = s.Of(theme.CardBox, s.BorderColor(s.Palette.Danger.Alpha(0.4)), s.Background(theme.ErrorSurface.Alpha(0.6)), s.Padding(20))
	// The card while the first sample comes: py-14, a spinner and words in
	// its middle.
	waiting = s.Of(theme.CardBox, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(56, 0), theme.TextSM, muted)
	chip    = s.Of(s.Padding(2, 6), s.Radius(theme.RadiusMD), s.Background(theme.Muted), text11, muted, s.NoShrink(true))
	// An overview row: label 3.5rem, the bar, the percent 3rem and the
	// figure 5.5rem, gap-2.5.
	overviewRow = s.Of(s.Columns(s.Tracks(s.Fixed(56), s.Fr(1), s.Fixed(48), s.Fixed(88))), s.Align(s.Center), s.Gap(10))
	rule        = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	kv          = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8))
	// A core: h-6 rounded-md border border-border/70 bg-muted/40, filled
	// from the bottom.
	coreCell = s.Of(s.Height(24), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Muted.Alpha(0.4)), s.Overflow(s.Clip), s.Justify(s.End))
	coreText = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), text10, s.TextColor(s.Palette.Text.Alpha(0.8)))
	swatch   = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))
	// countText is text-[11px] in a list of text-xs, whose line height it
	// keeps the ratio of, 14.67: a row of it stays text-xs's 16 high.
	countText = s.Of(s.FontSize(11), s.FixedLineHeight(16))
)

// columns is a grid of n columns, wider from the breakpoint on.
func columns(on func() bool, n, wider int) s.Attr {
	return s.Dynamic(func() s.Attr {
		if on() {
			return s.Columns(s.Repeat(wider, s.Fr(1)))
		}
		return s.Columns(s.Repeat(n, s.Fr(1)))
	})
}

// clock is a time of day as the device's setting writes it, its date before
// it when not today (formatClock).
func clock(t, now time.Time, format settings.TimeFormat) string {
	day := ""
	if y, m, d := t.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
		day = fmt.Sprintf("%d月%d日 ", m, d)
	}
	if format != settings.Time12h {
		return day + t.Format("15:04")
	}
	half := "上午"
	if t.Hour() >= 12 {
		half = "下午"
	}
	return day + half + strconv.Itoa((t.Hour()+11)%12+1) + t.Format(":04")
}

// detail is the telemetry of a machine: what it is and its figures while
// online, else why not.
func (p *page) detail(n *state.Node) {
	e := p.health.Watch(n, true)
	info := n.Info.Get
	type mode uint8
	const (
		away mode = iota
		broken
		gathering
		ready
	)
	current := func() *nodev1.NodeHealth {
		if h := e.Health.Get(); h != nil {
			return h
		}
		return info().Info.GetHealth()
	}
	ui.DynamicOn(func() mode {
		switch {
		case info().State != hubv1.NodeState_NODE_STATE_ONLINE:
			return away
		case e.Error.Get() != "":
			return broken
		case current().GetMemTotalBytes() == 0:
			return gathering
		}
		return ready
	}, func(md mode) {
		switch md {
		case away:
			p.awayCard(n)
		case broken:
			ui.Row().Label("无法订阅实时探针").Style(failed, s.Align(s.Start), s.Gap(12)).Children(func() {
				icon.Of(icon.CircleAlert, 16).Style(s.Margin(2, 0, 0, 0), s.TextColor(theme.DestructiveForeground))
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(func() string { return info().Title + " · 无法订阅实时探针" }).Style(h3)
					ui.Text(e.Error).Style(theme.TextXS, s.Margin(4, 0, 0, 0), s.BreakAll(true), s.TextColor(theme.DestructiveForeground))
					p.updateNote(n, 6)
				})
			})
		case gathering:
			ui.Row().Style(waiting).Children(func() {
				icon.Spinner(16, "")
				ui.Text(func() string { return "正在采集 " + info().Title + " 的系统遥测…" })
			})
		default:
			p.telemetry(n, e, current)
		}
	})
}

// updateNote tells that the machine waits for another build, top DIPs under
// what is above it.
func (p *page) updateNote(n *state.Node, top float32) {
	ui.Text(func() string { return pending(n.Info.Get()) }).Style(theme.TextXS, s.Margin(top, 0, 0, 0), s.TextColor(theme.WarningForeground)).
		Hidden(func() bool { return pending(n.Info.Get()) == "" })
}

// awayCard is a machine connecting or offline: what it is doing, or since
// when it is away.
func (p *page) awayCard(n *state.Node) {
	info := n.Info.Get
	set, c := settings.Use(), ui.Current()
	connecting := func() bool { return info().State == hubv1.NodeState_NODE_STATE_CONNECTING }
	ui.Row().Label("节点离线").Style(panel, s.Padding(24), s.Align(s.Start), s.Gap(12)).Children(func() {
		ui.Box().Style(bigTile).Children(func() {
			ui.Show(connecting, func() { icon.Spinner(16, "") }, func() { icon.Of(icon.ServerOff, 20) })
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(func() string { return info().Title }).Style(h2Big)
			ui.Text(func() string {
				switch {
				case connecting():
					return cmp.Or(info().Phase, "正在连接") + "…"
				case info().Error != "":
					return info().Error
				case info().LastSeenTime != nil:
					return "离线 · 上次在线于 " + clock(info().LastSeenTime.AsTime().Local(), c.Now(), set.TimeFormat.Get())
				}
				return "节点当前离线"
			}).Style(small, s.Margin(2, 0, 0, 0))
			ui.Text(func() string {
				var parts []string
				for _, v := range []string{info().Transport, info().KeyFingerprint} {
					if v != "" {
						parts = append(parts, v)
					}
				}
				return strings.Join(parts, " · ")
			}).Style(text11, muted, s.Margin(8, 0, 0, 0))
		})
	})
}

// telemetry is the figures of a machine online.
func (p *page) telemetry(n *state.Node, e *health.Entry, current func() *nodev1.NodeHealth) {
	info := func() *nodev1.NodeInfo { return n.Info.Get().Info }
	windows := func() bool { return info().GetOs() == "windows" }
	room := either(p.sm, roomLarge, roomSmall)
	cpuPct := func() float64 { return min(100, max(0, current().CpuPercent)) }
	memPct := func() float64 { return health.ExactPercentOf(current().MemUsedBytes, current().MemTotalBytes) }
	series := func(of func(h *nodev1.NodeHealth) float64) func() []float64 {
		m := ui.NewMemoFunc(func() []float64 {
			var out []float64
			for _, h := range e.History.Get() {
				out = append(out, of(h))
			}
			return out
		}, slices.Equal[[]float64])
		return m.Get
	}
	cpuSeries := series(func(h *nodev1.NodeHealth) float64 { return min(100, max(0, h.CpuPercent)) })
	memSeries := series(func(h *nodev1.NodeHealth) float64 { return health.ExactPercentOf(h.MemUsedBytes, h.MemTotalBytes) })
	rxSeries := series(func(h *nodev1.NodeHealth) float64 { return max(0, h.NetRxBytesPerSec) })
	txSeries := series(func(h *nodev1.NodeHealth) float64 { return max(0, h.NetTxBytesPerSec) })
	netMax := func() float64 {
		return max(netFloor, slices.Max(append(rxSeries(), 0)), slices.Max(append(txSeries(), 0)))
	}
	hundred := func() float64 { return 100 }

	ui.Column().Style(s.Gap(16)).Children(func() {
		// What the machine is, and its overall figures.
		ui.Column().Label("概览").Style(panel, room).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Column().Style(s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Text(func() string { return cmp.Or(info().GetHostname(), n.Info.Get().Title) }).Style(h2Big, oneLine)
						ui.Text(func() string { return n.Info.Get().Title }).Style(chip).Hidden(func() bool {
							t, h := n.Info.Get().Title, info().GetHostname()
							return t == "" || h == "" || t == h
						})
						ui.Row().Style(s.Gap(4), text11, muted).Hidden(func() bool { return !e.Streaming.Get() }).Children(func() {
							ui.Box().Style(theme.Dot, s.Background(theme.ChartUsage))
							ui.Text("实时")
						})
					})
					subtitle := func() string {
						var parts []string
						if k := info().GetKernel(); k != "" {
							parts = append(parts, k)
						} else if info() != nil {
							parts = append(parts, info().Os+"/"+info().Arch)
						}
						if up := current().UptimeSeconds; up > 0 {
							parts = append(parts, "运行 "+health.FormatCompactUptime(up))
						}
						return strings.Join(parts, " · ")
					}
					ui.Text(subtitle).Style(small, s.Margin(2, 0, 0, 0)).Hidden(func() bool { return subtitle() == "" })
					p.updateNote(n, 4)
				})
				ui.Text(func() string { return info().GetOsName() }).Style(small).Hidden(func() bool { return info().GetOsName() == "" })
			})
			ui.Column().Style(s.Gap(10), s.Margin(16, 0, 0, 0), theme.TextXS).Children(func() {
				overview("处理器", func() int { return usage.Round(cpuPct()) }, func() string {
					if cores := cmp.Or(int(info().GetCpuCores()), len(current().CpuCorePercents)); cores > 0 {
						return fmt.Sprintf("%d 核", cores)
					}
					return "—"
				})
				overview("内存", func() int { return usage.Round(memPct()) }, func() string { return health.FormatBinaryBytes(float64(current().MemUsedBytes)) })
				overview("交换", func() int {
					return usage.Round(health.ExactPercentOf(current().SwapUsedBytes, current().SwapTotalBytes))
				},
					func() string { return health.FormatBinaryBytes(float64(current().SwapUsedBytes)) }).Hidden(func() bool { return current().SwapTotalBytes == 0 })
			})
			ui.Row().Style(s.Wrap(true), s.GapX(24), s.GapY(4), s.Margin(16, 0, 0, 0), s.Padding(12, 0, 0, 0), rule, theme.TextXS, muted).Children(func() {
				ui.Row().Hidden(windows).Children(func() {
					ui.Text("负载 ").PreserveSpaces()
					ui.Text(func() string {
						h := current()
						return usage.ToFixed(h.Load_1M, 2) + " / " + usage.ToFixed(h.Load_5M, 2) + " / " + usage.ToFixed(h.Load_15M, 2)
					}).Style(fg)
				})
				ui.Row().Hidden(func() bool { return current().ProcessCount == 0 }).Children(func() {
					ui.Text("进程 ").PreserveSpaces()
					ui.Text(func() string { return strconv.Itoa(int(current().ProcessCount)) }).Style(fg)
				})
				ui.Text(func() string { return info().GetUser() + " · 节点 " + info().GetVersion() }).Style(s.Margin(0, 0, 0, s.AutoMargin)).
					Hidden(func() bool { return info().GetUser() == "" })
			})
		})

		ui.Box().Style(s.Gap(16), columns(p.lg, 1, 2)).Children(func() {
			// The processor.
			ui.Column().Label("处理器").Style(panel, room).Children(func() {
				ui.Row().Style(s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.MinWidth(0)).Children(func() {
						heading(icon.Cpu, theme.ChartUsage, "处理器")
						ui.Text(func() string { return info().GetCpuModel() }).Tooltip(func() string { return info().GetCpuModel() }).
							Style(small, oneLine, s.Margin(2, 0, 0, 0)).Hidden(func() bool { return info().GetCpuModel() == "" })
					})
					ui.Text(func() string { return usage.ToFixed(cpuPct(), 1) + "%" }).Style(h3, s.NoShrink(true))
				})
				ui.Box().Style(s.Margin(16, 0, 0, 0)).Children(func() {
					sparkChart(cpuSeries, hundred, theme.ChartUsage, cpuChart, false, "处理器占用折线图")
				})
				p.cores(current)
			})

			// The memory.
			ui.Column().Label("内存").Style(panel, room).Children(func() {
				ui.Row().Style(s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.MinWidth(0)).Children(func() {
						heading(icon.MemoryStick, theme.ChartUsage, "内存")
						ui.Text(func() string {
							return health.FormatBinaryBytes(float64(current().MemUsedBytes)) + " / " + health.FormatBinaryBytes(float64(current().MemTotalBytes))
						}).Style(small, s.Margin(2, 0, 0, 0))
					})
					ui.Text(func() string { return usage.ToFixed(memPct(), 1) + "%" }).Style(h3, s.NoShrink(true))
				})
				ui.Box().Style(s.Margin(16, 0, 0, 0)).Children(func() {
					sparkChart(memSeries, hundred, theme.ChartUsage, cpuChart, true, "内存占用面积图")
				})
				ui.Column().Style(s.Gap(6), s.Margin(12, 0, 0, 0), s.Padding(12, 0, 0, 0), rule, theme.TextXS).Children(func() {
					pair("可用", func() string { return health.FormatBinaryBytes(float64(current().MemAvailableBytes)) })
					pair("缓冲", func() string { return health.FormatBinaryBytes(float64(current().MemBuffersBytes)) }).Hidden(func() bool { return current().MemBuffersBytes == 0 })
					pair("缓存", func() string { return health.FormatBinaryBytes(float64(current().MemCachedBytes)) }).Hidden(func() bool { return current().MemCachedBytes == 0 })
					pair("交换", func() string {
						return health.FormatBinaryBytes(float64(current().SwapUsedBytes)) + " / " + health.FormatBinaryBytes(float64(current().SwapTotalBytes))
					}).Hidden(func() bool { return current().SwapTotalBytes == 0 })
				})
			})
		})

		ui.Box().Style(s.Gap(16), columns(p.lg, 1, 2)).Children(func() {
			// The network.
			ui.Column().Label("网络").Style(panel, room).Children(func() {
				heading(icon.Network, theme.ChartNetDown, "网络")
				ui.Column().Style(s.Gap(12), s.Margin(12, 0, 0, 0)).Children(func() {
					flow := func(name string, color s.Color, rate func() float64, values func() []float64, label string) {
						ui.Column().Children(func() {
							ui.Row().Style(kv, s.Margin(0, 0, 4, 0), theme.TextXS).Children(func() {
								ui.Row().Style(s.Gap(6), muted).Children(func() {
									ui.Box().Style(swatch, s.Background(color))
									ui.Text(name)
								})
								ui.Text(func() string { return health.FormatBinaryRate(rate()) }).Style(fg, s.FontWeight(s.Medium))
							})
							sparkChart(values, netMax, color, netChart, false, label)
						})
					}
					flow("下行", theme.ChartNetDown, func() float64 { return current().NetRxBytesPerSec }, rxSeries, "网络下行折线图")
					flow("上行", theme.ChartNetUp, func() float64 { return current().NetTxBytesPerSec }, txSeries, "网络上行折线图")
				})
				nics := func() []*nodev1.NetInterface {
					all := e.Detail.Get().GetNetInterfaces()
					return all[:min(len(all), maxNICs)]
				}
				ui.Column().Style(s.Gap(6), s.Margin(12, 0, 0, 0), s.Padding(12, 0, 0, 0), rule, theme.TextXS).Hidden(func() bool { return len(nics()) == 0 }).Children(func() {
					keyed(nics, (*nodev1.NetInterface).GetName, func(nic func() *nodev1.NetInterface) {
						ui.Row().Style(kv).Children(func() {
							ui.Text(func() string { return nic().GetName() }).Style(oneLine, muted)
							ui.Row().Style(s.Gap(12), s.NoShrink(true), fg).Children(func() {
								rate(icon.ArrowDown, theme.ChartNetDown, 12, func() float64 { return nic().GetRxBytesPerSec() }).Style(s.Gap(2))
								rate(icon.ArrowUp, theme.ChartNetUp, 12, func() float64 { return nic().GetTxBytesPerSec() }).Style(s.Gap(2))
							})
						})
					})
				})
			})

			// The disks: those the detail tells, else the main one.
			ui.Column().Label("磁盘").Style(panel, room).Children(func() {
				heading(icon.HardDrive, theme.ChartUsage, "磁盘")
				disks := func() []*nodev1.DiskUsage {
					if d := e.Detail.Get().GetDisks(); len(d) > 0 {
						return d
					}
					h := current()
					if h.DiskTotalBytes == 0 {
						return nil
					}
					mount := "/"
					if windows() {
						mount = "主磁盘"
					}
					return []*nodev1.DiskUsage{{Mount: mount, UsedBytes: h.DiskUsedBytes, AvailBytes: h.DiskTotalBytes - min(h.DiskUsedBytes, h.DiskTotalBytes), TotalBytes: h.DiskTotalBytes}}
				}
				ui.Show(func() bool { return len(disks()) == 0 }, func() {
					ui.Text("暂无磁盘信息").Style(small, s.TextAlign(s.Center), s.Padding(24, 0))
				}, func() {
					ui.Column().Style(s.Gap(14), s.Margin(12, 0, 0, 0), theme.TextXS).Children(func() {
						keyed(disks, (*nodev1.DiskUsage).GetMount, func(d func() *nodev1.DiskUsage) {
							pct := func() int { return health.PercentOf(d().GetUsedBytes(), d().GetTotalBytes()) }
							ui.Column().Style(s.Gap(6)).Children(func() {
								ui.Row().Style(kv, s.Align(s.Baseline)).Children(func() {
									ui.Text(func() string { return d().GetMount() }).Tooltip(func() string { return d().GetMount() }).Style(oneLine, fg, s.FontWeight(s.Medium))
									ui.Text(func() string {
										return "可用 " + health.FormatBinaryBytes(float64(d().GetAvailBytes())) + " / " + health.FormatBinaryBytes(float64(d().GetTotalBytes()))
									}).Style(muted, s.NoShrink(true))
								})
								ui.Row().Style(s.Gap(10)).Children(func() {
									usageBar(func() float64 { return float64(pct()) }).Style(s.Grow(1))
									ui.Text(func() string { return fmt.Sprintf("%d%%", pct()) }).Style(fg, s.Width(36), s.NoShrink(true), s.TextAlign(s.End))
								})
							})
						})
					})
				})
			})
		})

		// The programs that take the most.
		ui.Column().Label("占用最高的程序").Style(panel, room).Hidden(func() bool {
			return len(e.Detail.Get().GetTopCpu()) == 0 && len(e.Detail.Get().GetTopMem()) == 0
		}).Children(func() {
			ui.Text("占用最高的程序").Style(h3)
			ui.Box().Style(s.Gap(20), s.Margin(12, 0, 0, 0), columns(p.md, 1, 2)).Children(func() {
				processes("处理器", func() []*nodev1.ProcessUsage { return e.Detail.Get().GetTopCpu() }, func(u *nodev1.ProcessUsage) string {
					return usage.ToFixed(u.GetCpuPercent(), 1) + "%"
				})
				processes("内存", func() []*nodev1.ProcessUsage { return e.Detail.Get().GetTopMem() }, func(u *nodev1.ProcessUsage) string {
					return health.FormatBinaryBytes(float64(u.GetRssBytes()))
				})
			})
		})
	})
}

// heading is a card's icon and title.
func heading(ico *ui.SVG, color s.Color, title string) {
	ui.Row().Style(s.Gap(6)).Children(func() {
		icon.Of(ico, 14).Style(s.TextColor(color))
		ui.Text(title).Style(h3)
	})
}

// overview is a row of the overview: its label, its bar, its percent and its
// figure.
func overview(label string, pct func() int, figure func() string) ui.Element {
	return ui.Box().Style(overviewRow).Children(func() {
		ui.Text(label).Style(muted)
		usageBar(func() float64 { return float64(pct()) })
		ui.Text(func() string { return fmt.Sprintf("%d%%", pct()) }).Style(fg, s.TextAlign(s.End))
		ui.Text(figure).Style(oneLine, muted, s.TextAlign(s.End))
	})
}

func pair(label string, value func() string) ui.Element {
	return ui.Row().Style(kv).Children(func() {
		ui.Text(label).Style(muted)
		ui.Text(value).Style(fg)
	})
}

// cores is the grid of the processor's cores: four to a row up to four of
// them, then eight from sm, six under it past eight.
func (p *page) cores(current func() *nodev1.NodeHealth) {
	count := func() int { return len(current().CpuCorePercents) }
	ui.Box().Style(s.Gap(6), s.Margin(12, 0, 0, 0), s.Dynamic(func() s.Attr {
		n := count()
		switch {
		case n <= 4 || n <= 8 && !p.sm():
			return s.Columns(s.Repeat(4, s.Fr(1)))
		case p.sm():
			return s.Columns(s.Repeat(8, s.Fr(1)))
		}
		return s.Columns(s.Repeat(6, s.Fr(1)))
	})).Hidden(func() bool { return count() == 0 }).Children(func() {
		indices := ui.NewMemo(func() int { return count() })
		ui.DynamicOn(indices.Get, func(n int) {
			for i := range n {
				pct := func() float64 { return min(100, max(0, current().CpuCorePercents[i])) }
				ui.Column().Label(fmt.Sprintf("CPU %d", i)).Tooltip(func() string { return fmt.Sprintf("CPU %d: %s%%", i, usage.ToFixed(pct(), 1)) }).Style(coreCell).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Opacity(0.85), s.Height(func() s.Length {
						if v := pct(); v > 0 {
							return s.Percent(float32(max(8, v)))
						}
						return s.Px(0)
					}), s.Background(func() s.Color { return toneOf(pct()) }), barMove)
					ui.Box().Style(coreText).Children(func() {
						ui.Text(func() string { return strconv.Itoa(usage.Round(pct())) })
					})
				})
			}
		})
	})
}

// processes is a list of the programs that take the most of one thing.
func processes(title string, items func() []*nodev1.ProcessUsage, value func(*nodev1.ProcessUsage) string) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(title).Style(small)
		ui.Text("—").Style(small).Hidden(func() bool { return len(items()) > 0 })
		ui.Column().Style(s.Gap(6), theme.TextXS).Children(func() {
			keyed(items, (*nodev1.ProcessUsage).GetName, func(u func() *nodev1.ProcessUsage) {
				ui.Row().Style(kv).Children(func() {
					ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
						ui.Text(func() string { return u().GetName() }).Tooltip(func() string { return u().GetName() }).Style(oneLine, fg)
						ui.Text(func() string { return fmt.Sprintf("×%d", u().GetCount()) }).Style(s.NoShrink(true), countText, muted).
							Hidden(func() bool { return u().GetCount() <= 1 })
					})
					ui.Text(func() string { return value(u()) }).Style(fg, s.NoShrink(true))
				})
			})
		})
	})
}

// keyed makes a row for each item by its key, which follows the item of its
// key as the items change: an item that changed updates its row alone.
func keyed[T any](items func() []T, key func(T) string, row func(item func() T)) {
	keys := ui.NewMemoFunc(func() []string {
		var out []string
		for _, it := range items() {
			out = append(out, key(it))
		}
		return out
	}, slices.Equal[[]string])
	ui.For(keys, func(k string) string { return k }, func(k string) {
		item := ui.NewMemoFunc(func() T {
			all := items()
			return all[slices.IndexFunc(all, func(it T) bool { return key(it) == k })]
		}, nil)
		row(item.Get)
	})
}
