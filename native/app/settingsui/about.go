package settingsui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The about page (AboutSettings): the hub's version and its upgrade, and
// the program each machine runs. The desktop app's own section is its
// shell's (Hooks.DesktopSections).

// copyTime is how long the manual command's copy says it copied, the
// web's useCopyToClipboard's 2000 ms.
const copyTime = 2 * time.Second

var (
	// The size of an sm button, which grows under sm: h-8, text-base.
	smNarrowGap = s.Of(s.Height(32), s.Padding(0, 9), s.Gap(6), s.FontSize(16), s.FixedLineHeight(24))
	// What failed, as is: mt-1.5 rounded-md bg-destructive/8 px-2 py-1,
	// font-mono 11px in the destructive's words.
	errorBox = s.Of(theme.BadgeError, s.Margin(6, 0, 0, 0), s.Padding(4, 8), s.Radius(theme.RadiusMD), mono, s.FontSize(11), s.FixedLineHeight(15))
	// The manual upgrade: mt-2 rounded-lg border bg-background px-2.5 py-1.5,
	// gap-2, font-mono 11.5px; the command cut in the foreground.
	manualBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Margin(8, 0, 0, 0), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background), mono, s.FontSize(11.5), s.FixedLineHeight(16))
	manualText = s.Of(s.Grow(1), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text))
	// The download: mt-2 gap-1.5; its bar h-1.5 rounded-full on
	// bg-accent-selected, filled in --info.
	progressBox  = s.Of(s.Margin(8, 0, 0, 0), s.Gap(6))
	progressBar  = s.Of(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Background(s.Palette.SurfacePressed))
	progressFill = s.Of(s.Height(s.Fill), s.Radius(3), s.Background(theme.Info), ui.Animate(&ui.Transition{Size: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
	// The release notes: mt-3 rounded-lg border-border/70 bg-background px-3
	// py-2, text-xs; their summary font-medium.
	notesBox     = s.Of(s.Margin(12, 0, 0, 0), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(s.Palette.Background), theme.TextXS)
	notesSummary = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer))
	notesBody    = s.Margin(8, 0, 0, 0)
	// A version's words and what it waits for: gap-x-2, the wait in
	// --warning-foreground.
	versionDesc = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(8), s.GapY(2))
	waiting     = s.TextColor(theme.WarningForeground)
	linkWords   = s.Of(s.Underline(true), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
)

// pulse is the bar's look while its size is unknown: w-1/3 animate-pulse.
func pulse() s.Attr {
	return ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: time.Second, Value: 0.5}, {At: 2 * time.Second, Value: 1}}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

func aboutPage(p *page) {
	if p.hooks.DesktopSections != nil {
		p.hooks.DesktopSections("about")
	}
	p.hubSection()
	p.section("about", "版本", nil, func() {
		ui.For(p.m.Nodes.Get, func(n *state.Node) *state.Node { return n }, p.versionRow)
	})
	ui.Text("Web 界面的部分代码来自 t3code（MIT 许可）。").Style(pageNote, pick(p.sm, padWide, padNarrow))
}

// versionRow is the program a machine runs, and the one it waits for.
func (p *page) versionRow(n *state.Node) {
	pending := func() string { return notices.PendingUpdate(n.Info.Get()) }
	p.item(item{id: "about-" + n.ID,
		title: func() {
			ui.Text(func() string { return n.Info.Get().GetTitle() })
			p.badge("待更新", theme.BadgeWarning, nil).Hidden(func() bool { return pending() == "" })
		},
		desc: func() {
			ui.Row().Style(versionDesc).Children(func() {
				ui.Text(func() string {
					i := n.Info.Get()
					if i.GetState() != hubv1.NodeState_NODE_STATE_ONLINE {
						return "离线"
					}
					return "节点 " + i.GetInfo().GetVersion() + " · 构建 " + i.GetInfo().GetBuild()
				})
				ui.Text(pending).Style(waiting).Hidden(func() bool { return pending() == "" })
			})
		}})
}

// desktopOf is the desktop app's release and how it reaches its hub, none
// in a browser.
func (p *page) desktopOf() (string, hubupdate.Mode) {
	if p.hooks.DesktopVersion == nil {
		return "", hubupdate.Browser
	}
	return p.hooks.DesktopVersion()
}

// hubSection is the hub's version and its upgrade (HubSection): checking
// for a release, upgrading to it once confirmed and its download, the
// restart; or why the hub does not upgrade itself and how to upgrade it.
// It shows once the hub's update state is known.
func (p *page) hubSection() {
	hub := p.act.Hub()
	derived := ui.NewMemoFunc(func() hubupdate.Derived {
		version, mode := p.desktopOf()
		return hubupdate.Derive(hubupdate.Snapshot{HubUpdate: p.m.HubUpdate.Get(), HubTooOld: p.m.HubTooOld.Get(), Stream: p.m.Stream.Get(),
			UpgradingTo: p.m.UpgradingTo.Get(), DesktopVersion: version, DesktopMode: mode})
	}, func(a, b hubupdate.Derived) bool {
		return a.State == b.State && a.OlderThanDesktop == b.OlderThanDesktop && a.Percent == b.Percent && a.Target == b.Target
	})
	busy := ui.NewSignal(false)
	update := p.m.HubUpdate.Get
	check := func() {
		busy.Set(true)
		var res *hubv1.CheckHubUpdateResponse
		p.attempt("检查 Hub 更新失败", func(ctx context.Context) (err error) {
			res, err = hub.Hub.CheckHubUpdate(ctx, &hubv1.CheckHubUpdateRequest{})
			return err
		}, func(ok bool) {
			if ok {
				p.m.PutHubUpdate(res.GetUpdate(), false)
			}
			busy.Set(false)
		})
	}
	upgrade := func(version string) {
		busy.Set(true)
		p.attempt("启动 Hub 升级失败", func(ctx context.Context) error {
			_, err := hub.Hub.UpgradeHub(ctx, &hubv1.UpgradeHubRequest{Version: version})
			return err
		}, func(ok bool) {
			if ok {
				p.m.UpgradingTo.Set(version)
			}
			busy.Set(false)
		})
	}
	confirmUpgrade := func(version string) {
		toast.Confirm(p.c, toast.Request{
			Title:       "把 Hub 升级到 " + version + "？",
			Description: "Hub 会下载新版、校验后自动重启，所有设备会断开几秒再自动重连。正在运行的智能体任务不受影响；各机器的节点会在任务结束后自动换成新版。",
			Action:      "升级",
		}, func(yes bool) {
			if yes {
				upgrade(version)
			}
		})
	}
	sm := pick(p.sm, theme.ButtonSM, smNarrowGap)
	checkButton := func() {
		ui.Button("检查更新").Style(theme.Outline, sm).Disabled(busy.Get).OnClick(check)
	}
	errorText := func() {
		ui.Text(func() string { return update().GetUpgradeError() }).Style(errorBox)
	}
	checkError := func() {
		ui.Show(func() bool { return update().GetCheckError() != "" }, func() {
			ui.Text(func() string { return update().GetCheckError() }).Style(errorBox)
		})
	}
	checked := func() string {
		if at := update().GetCheckedAt(); at > 0 {
			return "上次检查：" + usage.FormatRelativeTime(time.UnixMilli(at), p.c.Now())
		}
		return ""
	}
	entry := func() *hubv1.Node {
		for _, n := range p.m.Nodes.Get() {
			if i := n.Info.Get(); i.GetEntryHost() {
				return i
			}
		}
		return nil
	}
	ui.Show(func() bool { st := derived.Get().State; return st != hubupdate.Hidden && st != hubupdate.Loading }, func() {
		p.section("about-hub", "Hub", nil, func() {
			p.item(item{id: "about-hub-info",
				title: func() {
					ui.Text("Hub")
					meta := func() string {
						var parts []string
						if e := entry(); e != nil {
							if e.GetTitle() != "" {
								parts = append(parts, e.GetTitle())
							}
							if e.GetInfo() != nil {
								parts = append(parts, e.GetInfo().GetOs()+"/"+e.GetInfo().GetArch())
							}
						}
						return strings.Join(parts, " · ")
					}
					p.badge(meta, theme.BadgeSecondary, nil).Hidden(func() bool { return meta() == "" })
				},
				desc: func() {
					ui.Text(func() string {
						version := update().GetCurrentVersion()
						if version == "" {
							version = entry().GetInfo().GetVersion()
						}
						if version == "" {
							return hub.URL
						}
						return "当前版本 " + version + " · " + hub.URL
					})
				}})
			ui.DynamicOn(func() hubupdate.State { return derived.Get().State }, func(st hubupdate.State) {
				target := func() string { return derived.Get().Target }
				r := item{id: "about-hub-update"}
				hubTitle := func(badges func()) func() {
					return func() {
						ui.Text("Hub 更新")
						badges()
					}
				}
				switch st {
				case hubupdate.Restarting:
					r.title = func() {
						ui.Text("Hub 正在重启")
						p.badge("重新连接中…", theme.BadgeWarning, nil)
					}
					r.desc = func() {
						ui.Text(func() string {
							return "新版已装好，连上后这里会显示「Hub 已升级到 " + target() + "」。各机器的节点会在当前任务结束后自动升级。"
						})
					}
				case hubupdate.Upgrading:
					r.title = func() {
						ui.Text(func() string { return "正在升级到 " + target() })
						p.badge("下载中", theme.BadgeInfo, nil)
					}
					r.under = func() { p.download(derived, update) }
				case hubupdate.Old:
					r.title = hubTitle(func() { p.badge("Hub 版本过旧", theme.BadgeWarning, nil) })
					r.desc = func() {
						ui.Text("这台 Hub 还不支持在线升级，项目知识等新功能也用不了。请在 Hub 所在的机器上运行一次（之后就能在这里一键升级）：")
					}
					r.under = p.manualCommand
				case hubupdate.Failed:
					r.title = hubTitle(func() { p.badge("升级失败", theme.BadgeError, nil) })
					r.desc = func() {
						errorText()
						ui.Text(func() string { return "Hub 还在运行 " + update().GetCurrentVersion() + "，没有被改动。" }).Style(s.Margin(6, 0, 0, 0))
					}
					r.control = func() {
						ui.Button("重试").Style(theme.Primary, sm).Disabled(busy.Get).Hidden(func() bool { return update().GetAvailableVersion() == "" }).
							OnClick(func() { upgrade(update().GetAvailableVersion()) })
					}
				case hubupdate.Unsupported:
					r.title = hubTitle(func() {
						p.badge(func() string { return "有新版本 " + update().GetAvailableVersion() }, theme.BadgeInfo, nil).Hidden(func() bool { return update().GetAvailableVersion() == "" })
						p.badge("需要手动升级", theme.BadgeWarning, nil)
					})
					r.desc = func() {
						ui.Text(func() string {
							return strings.TrimSuffix(update().GetUnsupportedReason(), "。") + "。请在 Hub 所在的机器上运行："
						})
					}
					r.under = p.manualCommand
				case hubupdate.Available:
					r.title = hubTitle(func() {
						p.badge(func() string { return "有新版本 " + update().GetAvailableVersion() }, theme.BadgeInfo, nil)
						p.badge("比桌面端旧", theme.BadgeWarning, nil).Hidden(func() bool { return !derived.Get().OlderThanDesktop })
					})
					r.desc = func() {
						ui.RichText(func() {
							ui.Text(func() string {
								u, at := update(), checked()
								if at != "" {
									at = " · " + at
								}
								return u.GetCurrentVersion() + " → " + u.GetAvailableVersion() + at
							})
							ui.Show(func() bool { return update().GetReleaseUrl() != "" }, func() {
								ui.Text(" · ")
								ui.Text("在 GitHub 查看").Style(linkWords).OnClick(func() { p.c.OpenURL(update().GetReleaseUrl()) })
							})
						})
						checkError()
					}
					r.control = func() {
						checkButton()
						ui.Button("升级 Hub").Style(theme.Primary, sm).Disabled(busy.Get).OnClick(func() { confirmUpgrade(update().GetAvailableVersion()) })
					}
					r.under = func() {
						ui.Show(func() bool { return update().GetNotes() != "" }, func() { p.releaseNotes(update) })
					}
				case hubupdate.Skew:
					r.title = hubTitle(func() { p.badge("比桌面端旧", theme.BadgeWarning, nil) })
					r.desc = func() {
						ui.Text(func() string {
							version, _ := p.desktopOf()
							return fmt.Sprintf("桌面端是 %s，Hub 还是 %s，部分新功能要升级 Hub 后才能用。Hub 还没查到新版本时，点「检查更新」。", version, update().GetCurrentVersion())
						})
						checkError()
					}
					r.control = checkButton
				default:
					r.title = hubTitle(func() {
						failed := func() bool { return update().GetCheckError() != "" }
						p.badge("检查失败", theme.BadgeError, nil).Hidden(func() bool { return !failed() })
						p.badge("已是最新", theme.BadgeSuccess, nil).Hidden(failed)
					})
					r.desc = func() {
						ui.Text(func() string {
							at := checked()
							if at == "" {
								at = "尚未检查"
							}
							return "每 6 小时检查一次 · " + at
						})
						checkError()
					}
					r.control = checkButton
				}
				p.item(r)
			})
		})
	})
}

// download is the upgrade's progress: a bar of the share downloaded, or a
// pulse while its size is unknown, and what follows it.
func (p *page) download(derived *ui.Memo[hubupdate.Derived], update func() *hubv1.HubUpdate) {
	percent := func() int { return derived.Get().Percent }
	ui.Column().Style(progressBox).Children(func() {
		ui.Row().Style(progressBar).Children(func() {
			ui.Show(func() bool { return percent() < 0 }, func() {
				ui.Box().Style(progressFill, s.Width(s.Percent(100.0/3)), pulse())
			}, func() {
				ui.Box().Style(progressFill, s.Width(func() s.Length { return s.Percent(float32(percent())) }))
			})
		})
		ui.Text(func() string {
			u := update()
			done := "正在准备下载… "
			if u.GetTotalBytes() > 0 {
				done = format.Bytes(u.GetDownloadedBytes()) + " / " + format.Bytes(u.GetTotalBytes()) + " · "
			}
			return done + "下载完会校验 SHA256SUMS，然后 Hub 自动重启，各设备断开几秒后自动重连。正在运行的智能体任务不受影响。"
		}).Style(theme.TextXS, muted)
	})
}

// manualCommand is the command that upgrades the hub on its machine, to
// copy (ManualUpgradeCommand).
func (p *page) manualCommand() {
	copied, copy := p.copier(copyTime, p.m.Report)
	ui.Row().Style(manualBox).Children(func() {
		ui.Text(hubupdate.ManualCommand).Style(manualText)
		ui.Button("").Label(func() string { return pickText(copied(), "已复制", "复制") }).Style(theme.Outline, p.xs()).
			OnClick(func() { copy(hubupdate.ManualCommand) }).Children(func() {
			ui.Show(copied, func() { icon.Of(icon.Check, 12) }, func() { icon.Of(icon.Copy, 12) })
			ui.Text(func() string { return pickText(copied(), "已复制", "复制") })
		})
	})
}

// releaseNotes are the notes of the release available, shown at first,
// which their summary folds.
func (p *page) releaseNotes(update func() *hubv1.HubUpdate) {
	open := ui.NewSignal(true)
	ui.Column().Style(notesBox).Children(func() {
		co := ui.CollapsibleBase(open)
		co.Trigger.Label("更新说明").Style(notesSummary).Children(func() {
			ui.Show(open.Get, func() { icon.Of(icon.ChevronDown, 12) }, func() { icon.Of(icon.ChevronRight, 12) })
			ui.Text("更新说明")
		})
		co.Panel(func(panel ui.Element) {
			panel.Style(notesBody)
			markdown.View(func() string { return update().GetNotes() }, &markdown.Options{Size: 12, LineHeight: 19.5, App: p.m, Act: p.act}).DragAxis(s.Horizontal)
		})
	})
}
