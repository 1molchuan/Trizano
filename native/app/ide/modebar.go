package ide

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// manifestPath is the workspace's discussion modes (WORKSPACE_MANIFEST_PATH).
const manifestPath = ".trizano/discussion-modes.json"

// previewWidth is the bar's width from which it says that a mode only
// affects the rooms made afterwards (@[48rem]).
const previewWidth = 768

var (
	// The bar: gap-1 border-b px-2.5 py-1.5 text-xs; on an error, red.
	modeBox   = s.Of(s.NoShrink(true), s.Gap(4), s.Padding(6, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar.Alpha(0.65)), theme.TextXS)
	modeError = s.Of(s.BorderColor(s.Palette.Danger.Alpha(0.3)), s.Background(theme.ErrorSurface), s.TextColor(theme.DestructiveForeground))
	modeLine  = s.Of(row, s.Wrap(true), s.Gap(8))
	modeChip  = s.Of(bare, s.Height(24), s.Gap(4), s.Padding(0, 8), s.Radius(theme.RadiusMD), theme.TextXS, s.Hover(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.5)))
	modeClay  = s.Of(modeChip, s.BorderWidth(1), s.BorderColor(theme.Clay.Alpha(0.35)), s.TextColor(theme.Clay), s.Hover(s.Background(theme.Clay.Alpha(0.1))))
	modeOut   = s.Of(modeChip, s.BorderWidth(1), s.BorderColor(theme.Input))
	// "未保存": rounded-full border bg px-1.5 py-0.5 text-[10px], amber.
	unsaved = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(999), s.BorderWidth(1), s.BorderColor(theme.Amber.Alpha(0.35)), s.Background(theme.Amber.Alpha(0.12)), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(theme.AmberText))
)

// workspaceModeScriptPath resolves a workspace mode's script path, which is
// relative to the manifest, to a path of the workspace.
func workspaceModeScriptPath(script string) string {
	parts := []string{".trizano"}
	for _, seg := range strings.Split(strings.ReplaceAll(script, `\`, "/"), "/") {
		switch seg {
		case "..":
			parts = parts[:max(0, len(parts)-1)]
		case ".", "":
		default:
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}

var errorLocation = regexp.MustCompile(`([^\s:'"()：]+):(\d+)(?::(\d+))?`)

// parseErrorLocation is the line and column of the first place an error
// message names in the file at path (<file>:<line>[:<col>]); ok is false
// when it names none.
func parseErrorLocation(text, path string) (line, col int, ok bool) {
	for _, m := range errorLocation.FindAllStringSubmatch(text, -1) {
		ref := strings.ReplaceAll(m[1], `\`, "/")
		if ref == path || strings.HasSuffix(path, "/"+ref) || workspaceModeScriptPath(ref) == path {
			line, _ = strconv.Atoi(m[2])
			col = 1
			if m[3] != "" {
				col, _ = strconv.Atoi(m[3])
			}
			return line, col, true
		}
	}
	return 0, 0, false
}

// matchWorkspaceModes are the workspace's modes that the file at path is the
// definition of: all of them for the manifest, and for a script, those that
// run it or whose error names it.
func matchWorkspaceModes(modes []*nodev1.DiscussionModeInfo, path string) []*nodev1.DiscussionModeInfo {
	var out []*nodev1.DiscussionModeInfo
	for _, m := range modes {
		if m.GetSource() != "workspace" {
			continue
		}
		rel := strings.TrimPrefix(path, ".trizano/")
		_, _, named := parseErrorLocation(m.GetError(), path)
		switch {
		case path == manifestPath,
			m.GetMode().GetScript() != "" && workspaceModeScriptPath(m.GetMode().GetScript()) == path,
			m.GetError() != "" && (named || rel != path && strings.Contains(m.GetError(), rel)):
			out = append(out, m)
		}
	}
	return out
}

// defaultDiscussion is the room a mode starts with when nothing is chosen:
// as many participants as its roles ask for, up to three, of the agents
// that can be used in turn (defaultDiscussionForMode).
func defaultDiscussion(mode *nodev1.DiscussionMode, agents []*nodev1.Agent) *nodev1.DiscussionConfig {
	var enabled []*nodev1.Agent
	for _, a := range agents {
		if a.GetUnavailableReason() == "" {
			enabled = append(enabled, a)
		}
	}
	minTotal, maxTotal, unlimited := 0, 0, false
	for _, r := range mode.GetRoles() {
		minTotal += int(r.GetMinCount())
		maxTotal += int(r.GetMaxCount())
		unlimited = unlimited || r.GetMaxCount() == 0
	}
	count := max(max(2, minTotal), min(len(enabled), 3))
	if !unlimited {
		count = min(maxTotal, count)
	}
	counts := map[string]int{}
	pick := func() string {
		roles := mode.GetRoles()
		for _, r := range roles {
			if counts[r.GetId()] < int(r.GetMinCount()) {
				return r.GetId()
			}
		}
		for _, r := range roles {
			if r.GetMaxCount() == 0 || counts[r.GetId()] < int(r.GetMaxCount()) {
				return r.GetId()
			}
		}
		return roles[0].GetId()
	}
	var people []*nodev1.DiscussionParticipant
	var names []string
	for i := range count {
		role := pick()
		counts[role]++
		var a *nodev1.Agent
		if len(enabled) > 0 {
			a = enabled[i%len(enabled)]
		}
		base := firstOf(a.GetTitle(), a.GetId(), fmt.Sprintf("参与者 %d", i+1))
		name := base
		for n := 2; slices.Contains(names, name); n++ {
			name = fmt.Sprintf("%s #%d", base, n)
		}
		names = append(names, name)
		people = append(people, &nodev1.DiscussionParticipant{Id: fmt.Sprintf("p%d", i+1), Name: name, Agent: a.GetId(), Model: a.GetDefaultModel(), Role: role})
	}
	chair := ""
	if len(people) > 0 {
		chair = people[0].GetId()
	}
	for _, p := range people {
		if i := slices.IndexFunc(mode.GetRoles(), func(r *nodev1.DiscussionRole) bool { return r.GetId() == p.GetRole() }); i >= 0 && mode.GetRoles()[i].GetIsChair() {
			chair = p.GetId()
			break
		}
	}
	return &nodev1.DiscussionConfig{Preset: mode.GetId(), MaxRounds: mode.GetDefaults().GetMaxRounds(), ChairParticipantId: chair, Participants: people}
}

// modeBar is the validation and trial run of a discussion mode, shown under
// the path while its definition is edited: the manifest, or a script
// (DiscussionModePreviewBar).
func (b *bench) modeBar() {
	ui.DynamicOn(func() string {
		path := b.ps.Files(b.wsKey).Active
		if !filespane.IsExternal(path) && (path == manifestPath || strings.HasSuffix(path, ".star")) {
			return path
		}
		return ""
	}, func(path string) {
		if path != "" {
			b.modeBarOf(path)
		}
	})
}

func (b *bench) modeBarOf(path string) {
	runSeq := ui.NewSignal(0)
	loading, modesErr := ui.NewSignal(false), ui.NewSignal("")
	matched := ui.NewSignalFunc[[]*nodev1.DiscussionModeInfo](nil, nil)
	picked := ui.NewSignal(b.place.Peek().Mode)
	graph := ui.NewSignalFunc[*nodev1.DiscussionGraph](nil, nil)
	previewErr, previewing := ui.NewSignal(""), ui.NewSignal(false)
	node := b.window.nodeOf(b.node)
	ed := editor.For(b.m)

	// A saved definition is run again.
	stop := ed.OnSaved(func(wsKey, saved string) {
		if wsKey == b.wsKey && (saved == path || saved == manifestPath || strings.HasSuffix(saved, ".star")) {
			runSeq.Set(runSeq.Peek() + 1)
		}
	})
	ui.OnCleanup(stop)
	active := func() *nodev1.DiscussionModeInfo {
		list := matched.Get()
		if i := slices.IndexFunc(list, func(m *nodev1.DiscussionModeInfo) bool { return m.GetMode().GetId() == picked.Get() }); i >= 0 {
			return list[i]
		}
		if len(list) > 0 {
			return list[0]
		}
		return nil
	}
	var cancelModes, cancelPreview func()
	ui.OnCleanup(func() {
		if cancelModes != nil {
			cancelModes()
		}
		if cancelPreview != nil {
			cancelPreview()
		}
	})
	preview := func() {
		if cancelPreview != nil {
			cancelPreview()
		}
		info := active()
		switch {
		case info == nil:
			graph.Set(nil)
			previewErr.Set("")
			previewing.Set(false)
			return
		case info.GetError() != "":
			graph.Set(nil)
			previewErr.Set(info.GetError())
			previewing.Set(false)
			return
		}
		previewing.Set(true)
		previewErr.Set("")
		var res *nodev1.PreviewDiscussionResponse
		cfg := defaultDiscussion(info.GetMode(), node.Agents.Peek())
		cancelPreview = b.rpc.Do(func(ctx context.Context) (err error) {
			res, err = b.act.Node(b.node).Sessions.PreviewDiscussion(ctx, &nodev1.PreviewDiscussionRequest{Workspace: b.wsName, Discussion: cfg})
			return err
		}, func(err error) {
			previewing.Set(false)
			if err != nil {
				graph.Set(nil)
				previewErr.Set(toast.Message(err))
				return
			}
			graph.Set(res.GetGraph())
		})
	}
	ui.Watch(func() [2]int { return [2]int{runSeq.Get(), b.files.Version(b.wsKey).Get()} }, func([2]int, [2]int) {
		if cancelModes != nil {
			cancelModes()
		}
		loading.Set(true)
		modesErr.Set("")
		var res *nodev1.ListDiscussionModesResponse
		cancelModes = b.rpc.Do(func(ctx context.Context) (err error) {
			res, err = b.act.Node(b.node).Sessions.ListDiscussionModes(ctx, &nodev1.ListDiscussionModesRequest{Workspace: b.wsName})
			return err
		}, func(err error) {
			loading.Set(false)
			if err != nil {
				modesErr.Set(toast.Message(err))
				return
			}
			matched.Set(matchWorkspaceModes(res.GetModes(), path))
			preview()
		})
	})
	ui.Watch(picked.Get, func(string, string) { preview() })

	shown := func() bool {
		return len(matched.Get()) > 0 || path == manifestPath && (loading.Get() || modesErr.Get() != "")
	}
	working := func() bool { return loading.Get() || previewing.Get() }
	failure := func() string { return firstOf(modesErr.Get(), previewErr.Get()) }
	title := func() string {
		if i := active(); i != nil {
			return firstOf(i.GetMode().GetTitle(), i.GetMode().GetId(), "模式")
		}
		return "模式"
	}
	ok := func() bool {
		return !working() && failure() == "" && graph.Get() != nil && active() != nil && active().GetError() == ""
	}
	ui.Show(shown, func() {
		bar := ui.Column().Style(modeBox, s.When(func() bool { return failure() != "" }, modeError))
		bar.Children(func() {
			ui.Row().Style(modeLine).Children(func() {
				ui.Show(func() bool { return len(matched.Get()) > 1 }, func() {
					labels := ui.NewMemoFunc(func() []string {
						var out []string
						for i, m := range matched.Get() {
							out = append(out, firstOf(m.GetMode().GetTitle(), m.GetMode().GetId(), fmt.Sprintf("条目 %d", i+1)))
						}
						return out
					}, slices.Equal)
					label := ui.NewSignal("")
					ui.Watch(func() string {
						if i := active(); i != nil {
							return firstOf(i.GetMode().GetTitle(), i.GetMode().GetId())
						}
						return ""
					}, func(now, _ string) { label.Set(now) })
					ui.Watch(label.Get, func(l, _ string) {
						if i := slices.Index(labels.Peek(), l); i >= 0 {
							picked.Set(matched.Peek()[i].GetMode().GetId())
						}
					})
					ui.Select(label, labels).Label("选择预览模式").Style(s.MaxWidth(160))
				})
				ui.Row().Style(row, s.Wrap(true), s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.DynamicOn(func() int {
						switch {
						case working():
							return 0
						case failure() != "":
							return 1
						case graph.Get() != nil:
							return 2
						}
						return 3
					}, func(st int) {
						switch st {
						case 0:
							icon.Spinner(12, "正在校验")
							ui.Text(func() string { return "正在校验并试跑「" + title() + "」…" }).Style(muted)
						case 1:
							b.modeFailure(path, failure)
						case 2:
							ui.Row().Style(row, s.Gap(4), s.FontWeight(s.Medium)).Children(func() {
								ui.Text("✓").Style(s.TextColor(theme.SuccessForeground))
								ui.Text(title)
							})
						}
					})
					ui.Show(func() bool { _, dirty := ed.DirtyText(b.wsKey, path); return dirty }, func() { ui.Text("未保存（保存后刷新预览）").Style(unsaved) })
				})
				ui.Row().Style(row, s.NoShrink(true), s.Wrap(true), s.Gap(4), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
					ui.ButtonBase().Label("重新试跑").Disabled(working).Style(modeChip).OnClick(func() { runSeq.Set(runSeq.Peek() + 1) }).Children(func() {
						icon.Of(icon.RotateCw, 12)
						ui.Text("重新试跑")
					})
					ui.Show(ok, func() {
						ui.ButtonBase().Label("查看流程图").Style(modeClay).OnClick(func() { b.hooks.Graph(graph.Peek(), "流程预览（示意）") }).Children(func() {
							icon.Of(icon.GitFork, 12)
							ui.Text("查看流程图")
						})
						ui.ButtonBase().Label("去建房试用").Style(modeOut).OnClick(func() {
							b.n.Go(nav.Route{Node: b.node, Workspace: b.projectName, Worktree: b.worktree, Kind: "discussion", Mode: active().GetMode().GetId()})
						}).Children(func() {
							ui.Text("去建房试用")
							icon.Of(icon.ArrowUpRight, 12)
						})
						ui.Text("仅影响新建讨论室").Style(s.Padding(0, 0, 0, 4), s.FontSize(11), s.FixedLineHeight(16), muted).Hidden(func() bool { return bar.Size().Get().Width < previewWidth })
					})
				})
			})
			ui.Show(func() bool { return ok() && len(graph.Get().GetStages()) > 0 }, func() {
				ui.Row().Style(row, s.Wrap(true), s.Gap(4), s.FontSize(11), s.FixedLineHeight(16), muted).Children(func() {
					ui.Dynamic(func() {
						for i, stage := range graph.Get().GetStages() {
							if i > 0 {
								ui.Text("→").Style(s.Opacity(0.55))
							}
							ui.Text(stage)
						}
					})
				})
			})
		})
	})
}

// modeFailure is what went wrong, which a click on the place it names goes
// to when it names one in the file.
func (b *bench) modeFailure(path string, failure func() string) {
	ui.Dynamic(func() {
		text := failure()
		line, col, found := parseErrorLocation(text, path)
		if !found {
			ui.Text("⚠ " + text).Style(s.MinWidth(0))
			return
		}
		ui.ButtonBase().Label("⚠ "+text).Tooltip(fmt.Sprintf("跳转到第 %d 行，第 %d 列", line, col)).Style(bare, s.MinWidth(0), s.TextAlign(s.Start), s.Hover(s.Underline(true))).OnClick(func() {
			if st := editor.Active().Status.Peek(); st != nil && st.Path == path {
				editor.Active().RevealPosition(line, col)
				return
			}
			b.ps.ShowFile(b.wsKey, path, line)
		}).Children(func() { ui.Text("⚠ " + text) })
	})
}
