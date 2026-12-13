package session

import (
	"context"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// importRequest is the workspace whose agents' own sessions to find, and
// what shows a session opened, nil to go to it.
type importRequest struct {
	node, workspace, title string
	opened                 func(state.SessionKey)
}

// ImportNative opens the dialog that finds the sessions the agents' own
// CLIs keep in a workspace and imports them to go on with
// (ImportNativeDialog).
func ImportNative(c *ui.Context, node, workspace, title string, opened func(state.SessionKey)) {
	hosts[c].imports.Set(&importRequest{node, workspace, title, opened})
}

var (
	countRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// Nothing found: rounded-xl border bg-muted/35 px-4 py-8, centered.
	emptyBox = s.Of(s.Padding(32, 16), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.35)), s.Align(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// A session found: rounded-xl border bg-card p-3; its facts text-[11px].
	foundBox  = s.Of(s.Gap(8), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	foundWide = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
	// The found sessions are gap-2 apart. A list of rows of their own heights
	// sizes itself by their estimate, about a row's on a wide window.
	listGap = s.Padding(0, 0, 8, 0)
	facts   = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(8), s.GapY(2), s.Margin(2, 0, 0, 0), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted))
	// The badges: rounded-full px-1.5 py-0.5 text-[10px].
	writing  = s.Of(s.Padding(2, 6), s.Radius(999), s.Background(theme.WarningSurface), s.FontSize(10), s.FixedLineHeight(14), s.FontWeight(s.Medium), s.TextColor(theme.WarningForeground))
	imported = s.Of(s.Padding(2, 6), s.Radius(999), s.Background(s.Palette.SurfaceHover), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
)

// relativeTime is how long ago t was, in its largest whole unit.
func relativeTime(t, now time.Time) string {
	mins := int(now.Sub(t).Minutes())
	switch {
	case mins < 1:
		return "刚刚"
	case mins < 60:
		return fmt.Sprintf("%d 分钟前", mins)
	case mins < 24*60:
		return fmt.Sprintf("%d 小时前", mins/60)
	}
	return fmt.Sprintf("%d 天前", mins/60/24)
}

func importDialog(h *host, r *importRequest) {
	close := func() { h.imports.Set(nil) }
	n := ui.Untrack(func() *state.Node { return nodeOf(h.m, r.node) })
	open := func(name string) {
		key := state.KeyOf(r.node, name)
		if r.opened != nil {
			r.opened(key)
		} else {
			h.nav.Go(nav.SessionOf(key))
		}
	}
	list := ui.NewSignalFunc[[]*nodev1.NativeSession](nil, nil)
	loading := ui.NewSignal(false)
	busy := ui.NewSignal("")
	scope := h.act.Scope()
	scan := func() {
		loading.Set(true)
		var res *nodev1.DiscoverNativeSessionsResponse
		scope.Do(func(ctx context.Context) (err error) {
			res, err = h.act.Node(r.node).Sessions.DiscoverNativeSessions(ctx, &nodev1.DiscoverNativeSessionsRequest{Workspace: r.workspace})
			return err
		}, func(err error) {
			loading.Set(false)
			h.attempt("扫描原生会话失败", func() { list.Set(res.GetSessions()) })(err)
		})
	}
	ui.Watch(h.m.Epoch.Get, func(int, int) { scan() })
	doImport := func(ns *nodev1.NativeSession, refresh bool) {
		busy.Set(ns.GetAgent() + ":" + ns.GetNativeId())
		title := "导入会话失败"
		if refresh {
			title = "刷新同步失败"
		}
		var res *nodev1.ImportNativeSessionResponse
		scope.Do(func(ctx context.Context) (err error) {
			res, err = h.act.Node(r.node).Sessions.ImportNativeSession(ctx, &nodev1.ImportNativeSessionRequest{Workspace: r.workspace, Agent: ns.GetAgent(), NativeId: ns.GetNativeId(), Refresh: refresh})
			return err
		}, func(err error) {
			busy.Set("")
			h.attempt(title, func() {
				h.act.PutSession(r.node, res.GetSession())
				if refresh {
					toast.Show(h.c, toast.Toast{Title: "已同步原生会话", Description: fmt.Sprintf("新增 %d 条记录", res.GetImportedItems()), Tone: toast.Success, Duration: briefly})
				} else {
					toast.Show(h.c, toast.Toast{Title: "已导入原生会话", Description: fmt.Sprintf("共载入 %d 条记录，可直接继续对话", res.GetImportedItems()), Tone: toast.Success, Duration: 3 * time.Second})
				}
				close()
				open(res.GetSession().GetName())
			})(err)
		})
	}

	dialog.Frame(h.c, dialog.Options{Label: "发现并导入本机 CLI 会话", MaxWidth: 576, Close: close}, func(wide func() bool) {
		dialog.Header(wide, func() { icon.Of(icon.SquareTerminal, 16).Style(s.TextColor(theme.Clay)) }, "发现并导入本机 CLI 会话",
			func() string {
				return "扫描工作区「" + r.title + "」的本机原生会话，导入后可直接续聊。"
			})
		// The list scrolls itself, which a list in a scroll view would not.
		ui.Column().Style(dialog.PanelPadding, s.Gap(12), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Row().Style(countRow).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("共发现 %d 个本机原生会话", len(list.Get())) })
				ui.Button("").Label("重新扫描").Style(theme.Ghost, theme.ButtonXS).Disabled(loading.Get).OnClick(scan).Children(func() {
					ui.Show(loading.Get, func() { icon.Spinning(icon.RefreshCw, 14) }, func() { icon.Of(icon.RefreshCw, 14) })
					ui.Text("重新扫描")
				})
			})
			ui.Show(func() bool { return loading.Get() && len(list.Get()) == 0 }, func() {
				ui.Column().Style(s.Height(144), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon.Spinner(16, "加载中") })
			}, func() {
				ui.Show(func() bool { return len(list.Get()) == 0 }, func() {
					ui.Text("未在该工作区找到智能体的原生会话。").Style(emptyBox)
				}, func() {
					ui.List(list.Get, func(ns *nodev1.NativeSession) string { return ns.GetAgent() + ":" + ns.GetNativeId() }, func(ns *nodev1.NativeSession, _ ui.ListRow) {
						nativeRow(h, n, ns, wide, busy, func(refresh bool) { doImport(ns, refresh) }, func() {
							close()
							open(ns.GetImportedSession())
						})
					}).RowStyle(listGap).EstimatedRowHeight(72).Style(s.MaxHeight(320))
				})
			})
			ui.Show(func() bool {
				a := agentOf(n, "hermes")
				return a != nil && a.GetUnavailableReason() == ""
			}, func() {
				ui.Text("Hermes 仅显示当前配置下记录了本工作目录的会话。其他记录可在对应配置的终端用 hermes --resume <会话 ID> 续聊。").Style(theme.TextXS, s.TextColor(s.Palette.TextMuted))
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("关闭").Style(theme.Outline, tall).OnClick(close)
		})
	})
}

// nativeRow is a session an agent's CLI keeps: its title, its facts, and
// importing it, or syncing and opening it once imported.
func nativeRow(h *host, n *state.Node, ns *nodev1.NativeSession, wide func() bool, busy *ui.Signal[string], importIt func(refresh bool), openIt func()) {
	mine := func() bool { return busy.Get() == ns.GetAgent()+":"+ns.GetNativeId() }
	ui.Column().Style(foundBox, s.When(wide, foundWide)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(10), s.Grow(1), s.MinWidth(0)).Children(func() {
			icon.Agent(ns.GetAgent(), 16).Style(s.Margin(2, 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
					title := ns.GetTitle()
					if title == "" {
						title = ns.GetNativeId()
					}
					ui.Text(title).Style(oneLine, theme.TextSM, s.FontWeight(s.Medium))
					if ns.GetActiveWrite() {
						ui.Text("正在写入").Style(writing)
					}
					if ns.GetAlreadyImported() {
						ui.Text("已导入").Style(imported)
					}
				})
				ui.Row().Style(facts).Children(func() {
					agent := ns.GetAgent()
					if a := ui.Untrack(func() *nodev1.Agent { return agentOf(n, agent) }); a != nil {
						agent = a.GetTitle()
					}
					ui.Text(agent)
					if ns.GetTurnCount() > 0 {
						ui.Text(fmt.Sprintf("· %d 轮", ns.GetTurnCount()))
					}
					if ns.GetSizeBytes() > 0 {
						ui.Text("· " + format.Bytes(ns.GetSizeBytes()))
					}
					if ns.GetUpdateTime() != nil {
						ui.Text("· " + relativeTime(ns.GetUpdateTime().AsTime(), h.c.Now()))
					}
				})
			})
		})
		ui.Row().Style(s.Gap(6), s.Justify(s.End), s.NoShrink(true)).Children(func() {
			if ns.GetAlreadyImported() && ns.GetImportedSession() != "" {
				ui.Button("").Label("同步最新").Style(theme.Outline, theme.ButtonXS).Disabled(mine).OnClick(func() { importIt(true) }).Children(func() {
					ui.Show(mine, func() { icon.Spinning(icon.RefreshCw, 12) }, func() { icon.Of(icon.RefreshCw, 12) })
					ui.Text("同步最新")
				})
				ui.Button("").Label("打开").Style(theme.Primary, theme.ButtonXS).OnClick(openIt).Children(func() {
					icon.Of(icon.ExternalLink, 12)
					ui.Text("打开")
				})
				return
			}
			ui.Button("").Label("导入并接管").Style(theme.Primary, theme.ButtonXS).Disabled(mine).OnClick(func() { importIt(false) }).Children(func() {
				icon.Of(icon.Download, 12)
				ui.Text(func() string {
					if mine() {
						return "导入中…"
					}
					return "导入并接管"
				})
			})
		})
	})
}
