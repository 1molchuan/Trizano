package session

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/limits"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// ShowContext opens the context popover of the session, over its composer
// (showContext).
func ShowContext(c *ui.Context, key state.SessionKey) { hosts[c].context.Set(key) }

// ToggleContext opens the session's context popover, or closes it, as the
// composer's ring does.
func ToggleContext(c *ui.Context, key state.SessionKey) {
	h := hosts[c]
	if h.context.Peek() == key {
		h.context.Set(state.SessionKey{})
		return
	}
	h.context.Set(key)
}

// The popover's room: at most 80% of the window and 760, under the header
// (60 from the top) and 8 above the composer.
const (
	popShare, popMax, popTop, popGap = 0.8, 760, 60, 8
)

var (
	// The popover: w-80, rounded-menu, the page's background, its ring and
	// drop (--shadow-panel).
	ctxPanel = s.Of(s.Width(320), s.Padding(0), s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background), theme.ShadowPanel)
	// Its sections, divided, p-2.5 with py-2.5 each, the ends' pt-0.5 and
	// pb-0.5.
	ctxBody    = s.Of(s.Padding(12, 10), s.Gap(21))
	sectionTop = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Height(24), s.Gap(8), s.Padding(0, 8), theme.TextXS)
	sectionH   = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
	// ROW: h-7 rounded-md px-2 gap-2 text-xs.
	ctxRow = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(28), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.Background(s.Transparent), s.BorderWidth(0),
		theme.TextXS, s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	ctxRowOff = s.Of(s.Cursor(s.CursorDefault), s.Hover(s.Background(s.Transparent)))
	subtle    = s.TextColor(theme.Subtle)
	small     = s.Of(s.FontSize(11), s.FixedLineHeight(16))
	// ContextBar: mx-2 mt-1.5 h-1.5 gap-px rounded-full on the track.
	ctxBar = s.Of(s.Direction(s.Horizontal), s.Margin(6, 8, 0, 8), s.Height(6), s.Gap(1), s.Radius(999), s.Overflow(s.Clip), s.Background(theme.CtxTrack))
	legend = s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(12), s.GapY(4), s.Margin(8, 0, 0, 0), s.Padding(0, 8), theme.TextXS)
	swatch = s.Of(s.Width(8), s.Height(8), s.Radius(2), s.NoShrink(true))
	// The script chips: h-6 rounded-md border bg-card px-2 text-[11px].
	scriptChip = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Height(24), s.Gap(4), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card),
		small, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	compact = s.Of(theme.Outline, theme.ButtonXS, s.Height(24), s.Padding(0, 8), s.FontSize(11), s.Margin(0, 0, 0, s.AutoMargin))
)

// look is a context category's title, color and explanation (categoryLook).
type look struct {
	title string
	color s.Color
	hint  string
}

var looks = map[string]look{
	"messages":           {"消息", theme.CtxMessages, "对话里的消息、工具调用与结果"},
	"mcp_tools":          {"MCP工具", theme.CtxMCP, "已加载的 MCP 工具定义"},
	"system_tools":       {"系统工具", theme.CtxTools, "智能体内置工具的定义"},
	"system_prompt":      {"系统提示", theme.CtxSystem, "智能体的系统提示"},
	"skills":             {"技能", theme.CtxOther, "已加载的技能说明"},
	"mcp_instructions":   {"MCP 服务器说明", theme.CtxOther, "MCP 服务器附带的使用说明"},
	"memory_files":       {"记忆文件", theme.CtxOther, "CLAUDE.md 等记忆文件"},
	"custom_agents":      {"自定义智能体", theme.CtxOther, ""},
	"autocompact_buffer": {"自动压缩缓冲区", theme.CtxBuffer, "为自动压缩预留的空间"},
	"compact_buffer":     {"自动压缩缓冲区", theme.CtxBuffer, "为自动压缩预留的空间"},
	// The bar's track is the free space, so its swatch is the track's color.
	"free_space": {"可用空间", theme.CtxTrack, ""},
}

// category is a category of the context window as the popover shows it.
type category struct {
	look
	id     string
	tokens int64
	share  float64
	count  int32
	files  []*nodev1.ContextFile
}

// breakdown is a usage's categories in the popover's groups: used, held
// back for compaction, and those holding countable things (breakdown).
func breakdown(u *nodev1.ContextUsage) (used, buffer, counted []category) {
	for _, c := range u.GetCategories() {
		l, ok := looks[c.GetId()]
		if !ok {
			l = look{title: c.GetName(), color: theme.CtxOther}
		}
		row := category{l, c.GetId(), c.GetTokens(), float64(c.GetTokens()) / float64(u.GetWindowTokens()), c.GetCount(), c.GetFiles()}
		switch c.GetKind() {
		case nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_USED:
			used = append(used, row)
		case nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_BUFFER:
			buffer = append(buffer, row)
		}
		if c.GetKind() != nodev1.ContextCategoryKind_CONTEXT_CATEGORY_KIND_DEFERRED && c.GetCount() > 0 {
			counted = append(counted, row)
		}
	}
	return used, buffer, counted
}

// formatTokens is a count of tokens: grouped by thousands under 10,000, in
// 万 from there (formatTokens).
func formatTokens(n int64) string {
	if n < 10_000 {
		text := strconv.FormatInt(n, 10)
		for i := len(text) - 3; i > 0; i -= 3 {
			text = text[:i] + "," + text[i:]
		}
		return text
	}
	return strings.TrimSuffix(usage.ToFixed(float64(n)/10_000, 1), ".0") + "万"
}

// formatUSD is a cost, to four places under a cent (formatUsd).
func formatUSD(v float64) string {
	if v < 0.01 {
		return "$" + usage.ToFixed(v, 4)
	}
	return "$" + usage.ToFixed(v, 2)
}

// cacheHit is the share of the input read from the cache, in percent, and
// whether any was (cacheHitPercent).
func cacheHit(u *nodev1.ContextUsage) (int, bool) {
	if u.GetTotalInputTokens() <= 0 || u.GetCacheReadTokens() <= 0 {
		return 0, false
	}
	cached := u.GetCacheReadTokens() + u.GetCacheWriteTokens()
	total := u.GetTotalInputTokens()
	if cached > total {
		total += cached
	}
	return min(100, int(math.Round(float64(u.GetCacheReadTokens())/float64(total)*100))), true
}

// formatTPS is a rate of output, "42.5 tok/s".
func formatTPS(tps float64) string {
	if tps >= 100 {
		return strconv.Itoa(int(math.Round(tps))) + " tok/s"
	}
	return usage.ToFixed(tps, 1) + " tok/s"
}

// baseName is the last segment of a path.
func baseName(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// parentDir is the directory a path is in ("/" for the root, "C:/" for a
// drive's).
func parentDir(path string) string {
	parent := path[:max(0, strings.LastIndex(path, "/"))]
	if parent == "" {
		return "/"
	}
	if len(parent) == 2 && parent[1] == ':' {
		return parent + "/"
	}
	return parent
}

// outputs are the files the items' edits added or changed and did not delete
// later, the most recently touched first (sessionOutputs).
func outputs(items []*state.Item) []string {
	var order []string
	for _, it := range items {
		tool := it.Value.Get().GetTool()
		if tool == nil || tool.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED || tool.GetFileChanges() == nil {
			continue
		}
		for _, ch := range tool.GetFileChanges().GetChanges() {
			order = removePath(order, ch.GetPath())
			if ch.GetKind() != nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
				order = append(order, ch.GetPath())
			}
		}
	}
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
		order[i], order[j] = order[j], order[i]
	}
	return order
}

func removePath(list []string, path string) []string {
	for i, p := range list {
		if p == path {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// WithContext makes a session's composer, over which its context popover
// stands while open (ContextPopover, anchored to the composer): the
// environment, the context window, cost, quota, the context's sources and
// what the session produced.
func WithContext(m *state.App, act state.Actions, key state.SessionKey, composer func()) {
	c := ui.Current()
	h := hosts[c]
	shown := ui.NewSignal(false)
	ui.Watch(func() bool { return h.context.Get() == key }, func(on, _ bool) { shown.Set(on) })
	ui.Watch(shown.Get, func(on, was bool) {
		if !on && was && h.context.Peek() == key {
			h.context.Set(state.SessionKey{})
		}
	})
	// Left open, it would pop up again as the session shows next.
	ui.OnCleanup(func() {
		if h.context.Peek() == key {
			h.context.Set(state.SessionKey{})
		}
	})
	box := ui.Column()
	room := box.Size()
	// The popover lines up with the composer's card: the chat lane's
	// gutters, and the column's width centered in what they leave.
	inset := func() s.Length {
		lane := float32(theme.LaneNarrow)
		if c.Size().Get().Width >= theme.LaneBreak {
			lane = theme.LaneWide
		}
		free := room.Get().Width - 2*lane
		card, _ := theme.ChatMax().Resolve(free)
		return s.Px(lane + max(0, free-card)/2)
	}
	var card ui.Element
	box.Children(func() {
		composer()
		card = ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(inset), s.Right(inset)).IgnoreInput(true)
	})
	ui.PopoverBase(card, shown, func(panel ui.Element) {
		panel.Style(ctxPanel).Label("上下文")
		size := c.Size()
		ui.ScrollView().Style(s.MaxHeight(func() s.Length {
			h := size.Get().Height
			return s.Px(min(h*popShare, popMax, h-room.Get().Height-popTop-popGap))
		})).Children(func() {
			contextBody(h, key, func() { shown.Set(false) })
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: popGap, EdgeMargin: 8})
}

// at is what the popover's sections share: the session, its node and
// workspace, and how to close the popover.
type at struct {
	h     *host
	ps    *layout.Panes
	key   state.SessionKey
	se    *state.Session
	n     *state.Node
	ws    *nodev1.Workspace
	close func()
}

func (a at) info() *nodev1.Session { return a.se.Info.Get() }

func contextBody(h *host, key state.SessionKey, close func()) {
	a := ui.Untrack(func() at {
		se := h.m.Session(key)
		n := nodeOf(h.m, key.Node)
		return at{h, panes.Use(), key, se, n, workspaceOf(n, se.Info.Peek().GetWorkspace()), close}
	})
	ui.Column().Style(ctxBody).Dividers(s.Rule{Width: 1, Color: s.Palette.Border}).Children(func() {
		contextSection(a)
		costSection(a)
		environmentSection(a)
		quotaSection(a)
		sourcesSection(a)
		outputsSection(a)
	})
}

// section is a section of the popover, shown while shown says: its title,
// what trails it, and its rows.
func section(title string, shown func() bool, trailing, rows func()) {
	ui.Column().Hidden(func() bool { return !shown() }).Children(func() {
		ui.Row().Style(sectionTop).Children(func() {
			ui.Text(title).Style(sectionH)
			if trailing != nil {
				trailing()
			}
		})
		if rows != nil {
			rows()
		}
	})
}

// contextSection is how full the context window is: its bar, its categories,
// the cache's hits, the speed and compacting (ContextSection).
func contextSection(a at) {
	u := func() *nodev1.ContextUsage { return a.info().GetContext() }
	t := a.h.m.Timeline(a.key)
	canCompact := func() bool {
		cmds := t.Commands.Get()
		if len(cmds) == 0 {
			cmds = agentOf(a.n, a.info().GetAgent()).GetCommands()
		}
		for _, c := range cmds {
			if c.GetName() == "compact" {
				return true
			}
		}
		return false
	}
	section("上下文", func() bool { return u().GetWindowTokens() > 0 }, func() {
		ui.Text(func() string {
			size, used := u().GetWindowTokens(), u().GetUsedTokens()
			pct := min(100, int(math.Round(float64(used)/float64(size)*100)))
			return fmt.Sprintf("已使用 %d%% · %s / %s", pct, formatTokens(used), formatTokens(size))
		}).Style(s.TextColor(s.Palette.Text))
	}, func() {
		ui.DynamicOn(func() *nodev1.ContextUsage { return u() }, func(usage *nodev1.ContextUsage) {
			if usage.GetWindowTokens() == 0 {
				return
			}
			used, buffer, _ := breakdown(usage)
			segments := append(used, buffer...)
			if len(usage.GetCategories()) == 0 {
				segments = []category{{look: look{color: theme.CtxMessages}, share: float64(usage.GetUsedTokens()) / float64(usage.GetWindowTokens())}}
			}
			ui.Row().Style(ctxBar).Children(func() {
				for _, seg := range segments {
					ui.Box().Style(s.NoShrink(true), s.Basis(s.Percent(float32(seg.share*100))), s.Background(seg.color))
				}
			})
			if len(usage.GetCategories()) > 0 && len(used)+len(buffer) > 0 {
				ui.Box().Style(legend).Children(func() {
					for _, row := range append(used, buffer...) {
						ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
							ui.Box().Style(swatch, s.Background(row.color))
							name := ui.Text(row.title).Style(oneLine, s.Grow(1), s.TextColor(s.Palette.Text.Alpha(0.8)))
							if row.hint != "" {
								name.Style(s.Underline(true)).Tooltip(row.hint)
							}
							ui.Text(formatTokens(row.tokens)).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			}
		})
		ui.Row().Style(s.Gap(8), s.Margin(8, 0, 0, 0), s.Padding(0, 8), theme.TextXS, s.TextColor(s.Palette.TextMuted)).Hidden(func() bool {
			_, hit := cacheHit(u())
			return !hit && u().GetLastTokensPerSec() <= 0 && !canCompact()
		}).Children(func() {
			ui.Row().Style(s.Gap(4)).Hidden(func() bool { _, hit := cacheHit(u()); return !hit }).Children(func() {
				ui.Text("缓存命中")
				ui.Text(func() string { p, _ := cacheHit(u()); return strconv.Itoa(p) + "%" }).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
			})
			ui.Text("·").Hidden(func() bool { _, hit := cacheHit(u()); return !hit || u().GetLastTokensPerSec() <= 0 })
			ui.Text(func() string { return formatTPS(u().GetLastTokensPerSec()) }).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text)).
				Hidden(func() bool { return u().GetLastTokensPerSec() <= 0 })
			ui.Show(canCompact, func() {
				ui.Button("压缩上下文").Style(compact).Disabled(func() bool { return a.info().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING }).OnClick(func() {
					a.h.act.Send(a.key, "/compact")
					a.close()
				})
			})
		})
	})
}

// costSection is what the session and the sessions delegated from it, on
// any machine, cost (CostSection).
func costSection(a at) {
	cost := ui.NewMemoFunc(func() [3]float64 {
		self := a.info().GetContext().GetCostUsd()
		count, sub := 0, 0.0
		seen := map[state.SessionKey]bool{a.key: true}
		queue := []state.SessionKey{a.key}
		for len(queue) > 0 {
			parent := queue[0]
			queue = queue[1:]
			for _, n := range a.h.m.Nodes.Get() {
				for _, se := range n.Sessions.Get() {
					p := se.Info.Get().GetParent()
					node := p.GetNodeId()
					if node == "" {
						node = n.ID
					}
					if p.GetSession() != "sessions/"+parent.Session || node != parent.Node || seen[se.Key] {
						continue
					}
					seen[se.Key] = true
					queue = append(queue, se.Key)
					if c := se.Info.Get().GetContext().GetCostUsd(); c > 0 {
						count++
						sub += c
					}
				}
			}
		}
		return [3]float64{self, sub, float64(count)}
	}, func(x, y [3]float64) bool { return x == y })
	total := func() float64 { return cost.Get()[0] + cost.Get()[1] }
	section("费用", func() bool { return total() > 0 }, func() {
		ui.Text(func() string {
			if cost.Get()[1] > 0 {
				return "合计 " + formatUSD(total())
			}
			return formatUSD(total())
		}).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	}, func() {
		ui.Column().Style(s.Gap(2), s.Margin(2, 0, 0, 0), s.Padding(0, 8), theme.TextXS).Hidden(func() bool { return cost.Get()[1] <= 0 }).Children(func() {
			line := func(name func() string, v func() float64) {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.TextColor(s.Palette.Text.Alpha(0.85))).Children(func() {
					ui.Text(name).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string { return formatUSD(v()) })
				})
			}
			line(func() string { return "本会话" }, func() float64 { return cost.Get()[0] })
			line(func() string { return fmt.Sprintf("子代理（%d 个）", int(cost.Get()[2])) }, func() float64 { return cost.Get()[1] })
		})
	})
}

// environmentSection is the machine, the workspace, its branch and its
// scripts (EnvironmentSection).
func environmentSection(a at) {
	h := a.h
	c := h.c
	ed := func() editor { return editorOf(h.set.Editor.Get()) }
	home := func() string { return a.n.Info.Get().GetInfo().GetHomeDir() }
	entry := h.scripts.Watch(a.key.Node, a.ws.GetName())
	section("环境", func() bool { return true }, nil, func() {
		ui.Button("").Label(func() string { return a.n.Info.Get().GetTitle() }).Tooltip(func() string {
			if canOpenIn(c) {
				return "在 " + ed().title + " 中打开"
			}
			return ""
		}).Style(ctxRow, s.When(func() bool { return !canOpenIn(c) }, ctxRowOff)).Disabled(func() bool { return !canOpenIn(c) }).OnClick(func() {
			h.openIn(ed(), a.n, a.ws.GetPath())
			a.close()
		}).Children(func() {
			ui.Box().Style(theme.Dot, s.Dynamic(func() s.Attr {
				if online(a.n) {
					return s.Background(s.Palette.Success)
				}
				return s.Background(s.Palette.TextMuted.Alpha(0.4))
			}))
			ui.Text(func() string { return a.n.Info.Get().GetTitle() }).Style(oneLine)
			ui.Text(func() string { return tildePath(a.ws.GetPath(), home()) }).Style(oneLine, small, s.Margin(0, 0, 0, s.AutoMargin), s.TextColor(s.Palette.TextMuted))
		})
		ui.Button("").Label(a.ws.GetTitle()).Tooltip(a.ws.GetPath()).Style(ctxRow).OnClick(func() {
			paneOpen(a, layout.Files)
		}).Children(func() {
			icon.Of(icon.Folder, 14).Style(subtle)
			ui.Text(func() string { return a.ws.GetTitle() + " · " + tildePath(parentDir(a.ws.GetPath()), home()) }).Style(oneLine)
		})
		branchRow(a)
		ui.Row().Style(s.Wrap(true), s.Gap(6), s.Padding(6, 8, 0, 8)).Hidden(func() bool { return len(scripts.Whole(entry().Scripts)) == 0 }).Children(func() {
			ui.For(func() []*nodev1.ProjectScript { return scripts.Whole(entry().Scripts) }, func(sc *nodev1.ProjectScript) *nodev1.ProjectScript { return sc }, func(sc *nodev1.ProjectScript) {
				ui.Button("").Label(sc.GetName()).Tooltip(sc.GetCommand()).Style(scriptChip).OnClick(func() {
					runScript(h, a.key, a.ws.GetName(), sc)
					a.close()
				}).Children(func() {
					icon.Of(scripts.Icons[sc.GetIcon()], 12).Style(subtle)
					ui.Text(sc.GetName())
				})
			})
		})
	})
}

// paneOpen shows a pane of the session and closes the popover.
func paneOpen(a at, kind layout.Kind) {
	a.ps.Open(scopeOf(a.key), kind)
	a.close()
}

// quotaSection is the account's rolling windows of the session's agent, and
// how each is paced (QuotaSection).
func quotaSection(a at) {
	now := ui.NewSignal(a.h.c.Now())
	limitsOf := func() *nodev1.AgentRateLimits { return a.n.RateLimits.Get()[a.info().GetAgent()] }
	section("额度", func() bool {
		l := limitsOf()
		return l != nil && l.GetStatus() != nodev1.RateLimitStatus_RATE_LIMIT_STATUS_USAGE_BILLED && len(l.GetWindows()) > 0
	}, func() {
		ui.Text(func() string { return limitsOf().GetAccountLabel() }).Style(oneLine, small, s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Column().Style(s.Gap(8), s.Margin(4, 0, 0, 0), s.Padding(0, 8)).Children(func() {
			ui.For(func() []*nodev1.RateLimitWindow { return limitsOf().GetWindows() }, func(w *nodev1.RateLimitWindow) *nodev1.RateLimitWindow { return w }, func(w *nodev1.RateLimitWindow) {
				warn := limits.PaceOf(w, now.Peek()).Warn
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(8), theme.TextXS).Children(func() {
						ui.Text(limits.WindowLabel(w)).Style(oneLine, s.TextColor(s.Palette.Text.Alpha(0.85)))
						ui.Row().Style(s.NoShrink(true)).Children(func() {
							pct := ui.Text(fmt.Sprintf("%d%%", int(math.Round(w.GetUsedPercent())))).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
							if warn {
								pct.Style(s.TextColor(theme.WarningForeground))
							}
							if reset := limits.ResetsIn(w.GetResetTime(), now.Peek()); reset != "" {
								ui.Text(" · " + reset).Style(s.TextColor(s.Palette.TextMuted))
							}
						})
					})
					usage.PaceBar(w, now, 5)
				})
			})
		})
	})
}

// sourcesSection is what the context holds countable things of, skills,
// MCP tools and memory files, which unfold to their files (SourcesSection).
func sourcesSection(a at) {
	skills := ui.NewSignal(0)
	var res *nodev1.ListSkillsResponse
	scope := a.h.act.Scope()
	// A watch's apply runs at once, and may write signals as a view's body
	// may not.
	ui.Watch(a.h.m.Epoch.Get, func(int, int) {
		scope.Do(func(ctx context.Context) (err error) {
			res, err = a.h.act.Node(a.key.Node).Sessions.ListSkills(ctx, &nodev1.ListSkillsRequest{Workspace: a.ws.GetName()})
			return err
		}, func(err error) {
			if err != nil {
				a.h.m.Report(err)
				return
			}
			skills.Set(len(res.GetSkills()))
		})
	})
	rows := ui.NewMemoFunc(func() []category {
		var counted []category
		if a.info().GetContext().GetWindowTokens() > 0 && len(a.info().GetContext().GetCategories()) > 0 {
			_, _, counted = breakdown(a.info().GetContext())
		}
		if n := skills.Get(); n > 0 && !hasCategory(counted, "skills") {
			counted = append([]category{{look: look{title: "技能", color: theme.CtxOther}, id: "skills", count: int32(n)}}, counted...)
		}
		return counted
	}, nil)
	section("上下文来源", func() bool { return len(rows.Get()) > 0 }, nil, func() {
		ui.DynamicOn(func() int { return len(rows.Get()) }, func(int) {
			for _, row := range rows.Peek() {
				countedRow(a, row)
			}
		})
	})
}

func hasCategory(list []category, id string) bool {
	for _, c := range list {
		if c.id == id {
			return true
		}
	}
	return false
}

// countedRow is a source of the context and its count, which unfolds to its
// files while it has some (CountedRow).
func countedRow(a at, row category) {
	open := ui.NewSignal(false)
	unfolds := len(row.files) > 0
	ui.Button("").Label(row.title).Style(ctxRow, s.TextColor(s.Palette.Text.Alpha(0.85)), s.When(!unfolds, ctxRowOff)).Disabled(!unfolds).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(row.title).Style(oneLine)
		ui.Text(strconv.Itoa(int(row.count))).Style(s.Margin(0, 0, 0, s.AutoMargin), s.TextColor(s.Palette.TextMuted))
		if unfolds {
			icon.Of(icon.ChevronRight, 14).Style(subtle, s.When(open.Get, s.Rotate(90)))
		}
	})
	ui.Show(open.Get, func() {
		for _, f := range row.files {
			ui.Button("").Label(baseName(f.GetPath())).Tooltip(f.GetPath()).Style(ctxRow, s.Height(24), s.Padding(0, 8, 0, 20), s.TextColor(s.Palette.Text.Alpha(0.8))).OnClick(func() {
				a.h.hooks.OpenFile(a.key, f.GetPath())
				a.close()
			}).Children(func() {
				ui.Text(baseName(f.GetPath())).Style(oneLine)
				ui.Text(formatTokens(f.GetTokens())).Style(subtle, s.Margin(0, 0, 0, s.AutoMargin))
			})
		}
	})
}

// outputsSection is the files the loaded turns produced; the earlier turns,
// not loaded until asked for, may hold more (Outputs).
func outputsSection(a at) {
	t := a.h.m.Timeline(a.key)
	paths := ui.NewMemoFunc(func() []string { return outputs(t.Items.Get()) }, func(x, y []string) bool { return strings.Join(x, "\x00") == strings.Join(y, "\x00") })
	loading := ui.NewSignal(false)
	ui.Watch(t.Earlier.Get, func(int, int) { loading.Set(false) })
	section("输出", func() bool { return len(paths.Get()) > 0 || t.Earlier.Get() > 0 }, nil, func() {
		ui.For(paths.Get, func(p string) string { return p }, func(p string) {
			ui.Button("").Label(baseName(p)).Tooltip(p).Style(ctxRow).OnClick(func() {
				a.h.hooks.OpenFile(a.key, p)
				a.close()
			}).Children(func() {
				icon.Of(icon.CodeXml, 14).Style(subtle)
				ui.Text(baseName(p)).Style(oneLine)
			})
		})
		ui.Show(func() bool { return t.Earlier.Get() > 0 }, func() {
			ui.Button("").Label("加载更早轮次的产出").Style(ctxRow, s.TextColor(s.Palette.TextMuted)).Disabled(loading.Get).OnClick(func() {
				loading.Set(true)
				a.h.act.LoadEarlier(a.key)
			}).Children(func() {
				ui.Show(loading.Get, func() { icon.Spinner(14, "") }, func() { icon.Of(icon.History, 14).Style(subtle) })
				ui.Text(func() string {
					if loading.Get() {
						return "正在加载更早轮次…"
					}
					return "加载更早轮次的产出"
				}).Style(oneLine)
			})
		})
	})
}
