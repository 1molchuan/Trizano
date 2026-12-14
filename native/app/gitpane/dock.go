package gitpane

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// changedFile is a file a session changed: its lines, and the loaded item
// that changed it last, "" for a file changed only in the turns not loaded.
type changedFile struct {
	path       string
	adds, dels int
	itemID     string
}

// sessionChangedFiles are the files a session changed, the one changed
// last first, with the lines its loaded changes add and delete and the
// item of its last change; then those changed only in the turns not
// loaded, the latest first, with no lines and no item.
func sessionChangedFiles(items []*nodev1.Item, earlier *nodev1.FileChangeTotals) []changedFile {
	var order []string
	files := map[string]changedFile{}
	for _, it := range items {
		for _, ch := range worklog.ChangesOf(it.GetTool()) {
			if ch.GetPath() == "" {
				continue
			}
			st, was := worklog.ChangeStat(ch), files[ch.GetPath()]
			order = append(slices.DeleteFunc(order, func(p string) bool { return p == ch.GetPath() }), ch.GetPath())
			files[ch.GetPath()] = changedFile{ch.GetPath(), was.adds + st.Adds, was.dels + st.Dels, it.GetId()}
		}
	}
	var out []changedFile
	for i := len(order) - 1; i >= 0; i-- {
		out = append(out, files[order[i]])
	}
	paths := earlier.GetPaths()
	for i := len(paths) - 1; i >= 0; i-- {
		if _, ok := files[paths[i]]; !ok {
			out = append(out, changedFile{path: paths[i]})
		}
	}
	return out
}

// changeSummary is how many files a session changed, their lines, and the
// file changed last.
type changeSummary struct {
	files, adds, dels int
	latest            string
}

// summarizeSessionChanges sums the distinct files and the lines of a
// session's changes, the loaded and the earlier ones.
func summarizeSessionChanges(items []*nodev1.Item, earlier *nodev1.FileChangeTotals) changeSummary {
	paths := map[string]bool{}
	for _, p := range earlier.GetPaths() {
		paths[p] = true
	}
	sum := changeSummary{adds: int(earlier.GetAdditions()), dels: int(earlier.GetDeletions())}
	if n := len(earlier.GetPaths()); n > 0 {
		sum.latest = earlier.GetPaths()[n-1]
	}
	for _, it := range items {
		changes := worklog.ChangesOf(it.GetTool())
		st := worklog.SumStats(changes)
		sum.adds += st.Adds
		sum.dels += st.Dels
		for _, ch := range changes {
			if ch.GetPath() != "" {
				paths[ch.GetPath()] = true
				sum.latest = ch.GetPath()
			}
		}
	}
	sum.files = len(paths)
	return sum
}

var (
	// The review's bar: w-full rounded-xl border-border/80 bg-card/90
	// text-xs shadow-panel-sm; its row px-2.5 py-1.5, wrapping.
	reviewBar = s.Of(s.Width(s.Fill), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card.Alpha(0.9)),
		theme.TextXS, theme.PanelSM, s.Overflow(s.Clip))
	reviewRow    = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.GapX(8), s.GapY(4), s.Padding(6, 10))
	reviewToggle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(2, 0), s.MinWidth(0), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer))
	dockButton   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), s.Disabled(s.Opacity(0.5)))
	viewButton   = s.Of(dockButton, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	rejectButton = s.Of(dockButton, s.TextColor(theme.DiffDel), s.Hover(s.Background(theme.DiffDelBg)))
	acceptButton = s.Of(dockButton, s.Background(theme.DiffAddBg), s.TextColor(theme.DiffAdd))
	reviewFiles  = s.Of(s.MaxHeight(192), s.Padding(4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// A file of the lists: px-1.5 py-1 rounded-md gap-2, bg-accent hovered.
	fileRowBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 6), s.Radius(theme.RadiusMD), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	// The session's changes: a pill, .glass-surface rounded-full border
	// px-3 py-1 text-xs shadow-panel-sm, gap-2.
	changesPill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.MinWidth(0), s.Padding(4, 12), s.Radius(999), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Glass), theme.PanelSM, theme.TextXS, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	// Its card: the popover's face, rounded-md, py-1 px-2, w-80.
	changesCard = s.Of(s.Width(320), s.Padding(4, 8), s.Radius(theme.RadiusMD), theme.TextXS)
)

// lines is the lines added and deleted as the dock shows them: each only
// when it is not 0, none when both are.
func lines(adds, dels func() int) {
	ui.Row().Style(s.Gap(4), noShrink, theme.Mono, s.FontSize(11), tnum).Hidden(func() bool { return adds() == 0 && dels() == 0 }).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("+%d", adds()) }).Style(s.TextColor(theme.DiffAdd)).Hidden(func() bool { return adds() == 0 })
		ui.Text(func() string { return fmt.Sprintf("−%d", dels()) }).Style(s.TextColor(theme.DiffDel)).Hidden(func() bool { return dels() == 0 })
	})
}

// fileLine is a file of the dock's lists: its name, then its folder dimmed,
// then its lines.
func fileLine(path string, trailing func(), open func()) {
	cut := strings.LastIndexAny(path, "/\\") + 1
	ui.Row().Style(fileRowBox).Role(ui.RoleButton).Label(path).Tooltip(path).OnClick(open).Children(func() {
		icon.Seti(path, 14, 12).Style(noShrink)
		ui.Text(path[cut:]).Style(s.SingleLine(true), s.MinWidth(0), s.MaxWidth(176), s.TextColor(s.Palette.Text))
		ui.Text(strings.TrimRight(path[:cut], "/\\")).Style(oneLine, s.Grow(1), muted)
		trailing()
	})
}

// runningDot is the dot of a turn going on, clay and pulsing.
func runningDot() ui.Element {
	return ui.Box().Style(theme.Dot, s.Background(theme.Clay), theme.StatusPulse(nil))
}

// Dock is the summary of a session's changes over its composer
// (ChangesDock): with files of its workspace awaiting review, the review's
// bar, which lists them, shows them, and accepts or rejects them all;
// else, the pill of the files the session changed. Nothing shows for a
// directory too large to review. It says whether it has anything to show,
// and draws it among the other docks of the row over the composer.
func Dock(m *state.App, act state.Actions, se *state.Session) (shown func() bool, view func()) {
	return DockIn(m, act, se, "")
}

// DockIn opens workbench actions beside the host, and jumps inside the source timeline.
func DockIn(m *state.App, act state.Actions, se *state.Session, host string) (shown func() bool, view func()) {
	info := se.Info.Peek()
	node := se.Key.Node
	scope := node + "/" + info.GetName()
	ps := panes.Use()
	ws := ps.SessionWorkspace(scope, info.GetWorkspace())
	entry := review.For(m, act).Watch(node, ws)
	running := func() bool { return se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING }
	if host == "" {
		host = scope
	}
	wsKey := layout.WsKey(node, ws)
	t := m.Timeline(se.Key)
	items := ui.NewMemoFunc(func() []*nodev1.Item {
		out := make([]*nodev1.Item, len(t.Items.Get()))
		for i, it := range t.Items.Get() {
			out[i] = it.Value.Get()
		}
		return out
	}, slices.Equal)
	summary := ui.NewMemo(func() changeSummary { return summarizeSessionChanges(items.Get(), t.EarlierChanges.Get()) })
	type shows uint8
	const (
		nothing shows = iota
		toReview
		changed
	)
	kind := ui.NewMemo(func() shows {
		c := entry.Counts.Get()
		switch {
		case entry.Review.Get().GetAvailability() == nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE:
			return nothing
		case c != nil && c.Files > 0:
			return toReview
		case summary.Get().files > 0:
			return changed
		}
		return nothing
	})
	return func() bool { return kind.Get() != nothing }, func() {
		ui.DynamicOn(kind.Get, func(sh shows) {
			switch sh {
			case toReview:
				ide := ps.IsIDE(wsKey)
				reviewSummary(m, act, entry, running, ide, func(path string) {
					if ide {
						ps.ShowReviewFile(wsKey, path)
					} else if path != "" {
						ps.OpenFile(host, wsKey, path, 0)
					} else {
						ps.Open(host, layout.Files)
					}
				}, node, ws)
			case changed:
				sessionChanges(items.Get, t.EarlierChanges.Get, summary.Get, running, func(f changedFile) {
					if f.itemID != "" {
						ps.ShowInTimeline(scope, f.itemID)
						return
					}
					ps.SetDiffScope(wsKey, "all")
					if f.path != "" {
						ps.ShowDiffFile(host, wsKey, f.path)
					} else {
						ps.Open(host, layout.Diff)
					}
				})
			}
		})
	}
}

// reviewSummary is the bar of the files awaiting review (ReviewSummaryBar).
func reviewSummary(m *state.App, act state.Actions, entry *review.Entry, running func() bool, ide bool, view func(path string), node, ws string) {
	c, rs, scope := ui.Current(), review.For(m, act), act.Scope()
	expanded, busy := ui.NewSignal(false), ui.NewSignal(false)
	files := func() []*nodev1.ReviewFile { return entry.Review.Get().GetFiles() }
	open := func(path string) {
		expanded.Set(false)
		view(path)
	}
	settle := func(reject bool) {
		busy.Set(true)
		rs.Settle(scope, node, ws, reject, func(ok bool) {
			busy.Set(false)
			if ok {
				expanded.Set(false)
			}
		})
	}
	ui.Column().Style(reviewBar).Children(func() {
		ui.Show(func() bool { return expanded.Get() && len(files()) > 0 }, func() {
			ui.List(files, func(f *nodev1.ReviewFile) string { return f.GetPath() }, func(f *nodev1.ReviewFile, _ ui.ListRow) {
				fileLine(f.GetPath(), func() {
					if f.GetBinary() {
						ui.Text("二进制").Style(s.FontSize(11), muted, noShrink)
						return
					}
					lines(func() int { return int(f.GetAdded()) }, func() int { return int(f.GetRemoved()) })
				}, func() { open(f.GetPath()) })
			}).Label("待审阅文件").Style(reviewFiles)
		})
		ui.Row().Style(reviewRow).Children(func() {
			ui.ButtonBase().Style(reviewToggle).Checked(expanded).Label(func() string { return fmt.Sprintf("%d 个文件待审阅", entry.Counts.Get().Files) }).
				OnClick(func() {
					if len(files()) > 0 {
						expanded.Set(!expanded.Peek())
					}
				}).Children(func() {
				icon.Of(icon.ChevronRight, 14).Style(muted, noShrink, s.Rotate(func() float32 {
					if expanded.Get() {
						return 90
					}
					return 0
				}))
				ui.Show(running, func() { runningDot() })
				ui.Text(func() string { return fmt.Sprintf("%d 个文件待审阅", entry.Counts.Get().Files) }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), tnum, noShrink)
				lines(func() int { return int(entry.Counts.Get().Added) }, func() int { return int(entry.Counts.Get().Removed) })
			})
			ui.Row().Style(s.Gap(4), s.Margin(0, 0, 0, s.AutoMargin), noShrink).Children(func() {
				if ide {
					ui.Button("审阅更改").Style(viewButton).OnClick(func() {
						if f := files(); len(f) > 0 {
							open(f[0].GetPath())
						}
					})
					return
				}
				ui.ButtonBase().Style(viewButton).Disabled(busy).OnClick(func() {
					first := ""
					if f := files(); len(f) > 0 {
						first = f[0].GetPath()
					}
					open(first)
				}).Children(func() { ui.Text("查看") })
				ui.ButtonBase().Label("全部拒绝").Style(rejectButton).Disabled(busy).OnClick(func() {
					toast.Confirm(c, toast.Request{
						Title:       fmt.Sprintf("拒绝全部 %d 个文件的待审阅改动？", entry.Counts.Peek().Files),
						Description: "所有待审阅文件将恢复为基线内容，新增的文件将被删除，此操作无法撤销。", Action: "全部拒绝", Destructive: true,
					}, func(ok bool) {
						if ok {
							settle(true)
						}
					})
				}).Children(func() {
					icon.Of(icon.X, 12)
					ui.Text("全部拒绝")
				})
				ui.ButtonBase().Label("全部接受").Style(acceptButton).Disabled(busy).OnClick(func() { settle(false) }).Children(func() {
					icon.Of(icon.Check, 12)
					ui.Text("全部接受")
				})
			})
		})
	})
}

// sessionChanges is the pill of the files the session changed
// (SessionChangesBar): a press shows them all in the Git pane, and resting
// on it lists them, each shown where its last change happened.
func sessionChanges(items func() []*nodev1.Item, earlier func() *nodev1.FileChangeTotals, summary func() changeSummary, running func() bool, show func(changedFile)) {
	c := ui.Current()
	open := ui.NewSignal(false)
	label := func() string { return fmt.Sprintf("在Git 窗格查看全部 %d 个文件的改动", summary().files) }
	pill := ui.Row().Style(changesPill).Role(ui.RoleButton).Label(label).OnClick(func() { show(changedFile{}) }).Children(func() {
		ui.Show(running, func() { runningDot() }, func() { ui.Box().Style(theme.Dot, s.Background(s.Palette.Success)) })
		icon.Of(icon.FileDiff, 14).Style(muted, noShrink)
		ui.Text(func() string { return fmt.Sprintf("%d 个文件变更", summary().files) }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), tnum, noShrink)
		lines(func() int { return summary().adds }, func() int { return summary().dels })
		ui.Text(func() string {
			latest := summary().latest
			return "· " + latest[strings.LastIndexAny(latest, "/\\")+1:]
		}).Style(oneLine, s.MaxWidth(176), muted).Hidden(func() bool { return summary().latest == "" || c.Size().Get().Width < sm })
	})
	ui.PreviewCard(pill, func(panel ui.Element) {
		panel.Style(changesCard)
		ui.Text("点击文件查看它的差异").Style(s.Padding(2, 6, 4, 6), muted)
		// The card's content is made as it opens, of the files then.
		files := ui.Untrack(func() []changedFile { return sessionChangedFiles(items(), earlier()) })
		ui.List(files, func(f changedFile) string { return f.path }, func(f changedFile, _ ui.ListRow) {
			fileLine(f.path, func() { lines(func() int { return f.adds }, func() int { return f.dels }) }, func() {
				open.Set(false)
				show(f)
			})
		}).Label("变更的文件").Style(s.MaxHeight(288))
	}, ui.PreviewCardOptions{Placement: ui.Placement{Side: ui.SideTop, Align: s.Start}, Delay: 250 * time.Millisecond, CloseDelay: 150 * time.Millisecond, Open: open})
}
