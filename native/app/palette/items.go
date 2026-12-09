package palette

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/diag"
	"github.com/1molchuan/trizano/native/app/fuzzy"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// item is a row of the palette, of the web's Item.
type item struct {
	id, title string
	// live, unless nil, is the title as it is now, which the row follows
	// where it is bound to what changes: a session's.
	live func() string
	// hint is muted text after the title, searched too.
	hint     string
	keywords []string
	// icon draws the row's icon, 16 DIPs.
	icon func()
	// keys is the shortcut that does the same, shown at the end of the row.
	keys     string
	trailing func()
	disabled bool
	run      func()
}

// name is the title as it is now.
func (it *item) name() string {
	if it.live != nil {
		return it.live()
	}
	return it.title
}

// hit is an item that matched the query.
type hit struct {
	*item
	score float64
	// positions are the matched characters of the title.
	positions []int
}

// search is the items matching query, best first; without a query, all of
// them in their order.
func search(items []*item, query string) []hit {
	if query == "" {
		out := make([]hit, len(items))
		for i, it := range items {
			out[i] = hit{item: it}
		}
		return out
	}
	var out []hit
	for _, it := range items {
		if m, ok := fuzzy.Find(query, it.title); ok {
			out = append(out, hit{it, float64(m.Score), m.Positions})
			continue
		}
		// Hints and keywords find an item too, below the title hits.
		best := -1
		for _, text := range append([]string{it.hint}, it.keywords...) {
			if text == "" {
				continue
			}
			if m, ok := fuzzy.Find(query, text); ok {
				best = max(best, m.Score)
			}
		}
		if best >= 0 {
			out = append(out, hit{item: it, score: float64(best) / 2})
		}
	}
	// Equal scores put the shorter title first, as the node's file search does.
	slices.SortStableFunc(out, func(a, b hit) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(utf8.RuneCountInString(a.title), utf8.RuneCountInString(b.title)))
	})
	return out
}

// svg draws a lucide icon of a row, muted.
func svg(i *ui.SVG) func() {
	return func() { icon.Of(i, 16).Style(s.TextColor(s.Palette.TextMuted)) }
}

// commandItem is an item that runs a command of the window's shortcuts.
func commandItem(cmd keys.Command, title string, i *ui.SVG, keywords ...string) *item {
	return &item{id: "command:" + string(cmd), title: title, icon: svg(i), keys: keys.KeysOf(cmd), keywords: keywords, run: func() { keys.Run(cmd) }}
}

// badge is a small tag after a row's title, as the scripts' sources.
func badge(text string) func() {
	return func() {
		ui.Text(text).Style(s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted))
	}
}

// paneKinds are the panes, with their names in the order the toolbar lists them
// (PANES in web/src/components/panes/registry.tsx).
var paneKinds = []struct {
	kind  layout.Kind
	title string
	icon  *ui.SVG
	cmd   keys.Command
}{
	{layout.Tasks, "后台任务", icon.List, keys.PaneTasks},
	{layout.Terminal, "终端", icon.SquareTerminal, keys.PaneTerminal},
	{layout.Diff, "Git", icon.GitBranch, keys.PaneDiff},
	{layout.Files, "文件", icon.Folder, keys.PaneFiles},
	{layout.Knowledge, "项目知识", icon.BookOpen, keys.PaneKnowledge},
	{layout.Sidechat, "侧栏对话", icon.MessageCircle, keys.PaneSidechat},
	{layout.Services, "服务", icon.Server, keys.PaneServices},
	{layout.Browser, "浏览器", icon.Globe, keys.PaneBrowser},
}

// generalItems are the actions of every page (useGeneralItems).
func (p *palette) generalItems() []*item {
	dark := theme.Current().Dark.Get()
	themeItem := &item{id: "theme", title: "切换到深色", icon: svg(icon.Moon), keywords: []string{"主题", "外观", "配色"}, run: func() { theme.Current().Mode.Set(theme.Dark) }}
	if dark {
		themeItem.title, themeItem.icon, themeItem.run = "切换到浅色", svg(icon.Sun), func() { theme.Current().Mode.Set(theme.Light) }
	}
	out := []*item{
		{id: "session-new", title: "新会话", icon: svg(icon.SquarePen), keys: keys.KeysOf(keys.SessionNew), run: p.startSession},
		{id: "machines-overview", title: "机器节点总览", keywords: []string{"服务器", "探针", "拓扑", "遥测"}, icon: svg(icon.Server), run: func() { p.n.Go(nav.Route{Page: nav.Machines}) }},
		commandItem(keys.SettingsOpen, "打开设置", icon.Settings2, "偏好", "选项"),
		commandItem(keys.ShortcutsShow, "快捷键", icon.Keyboard),
		themeItem,
	}
	if diag.Enabled() {
		out = append(out, p.memoryReport())
	}
	return out
}

// memoryReport is the item that writes the memory report, which a desktop
// program with a data folder offers; it says whether the report has the
// heap's samples, which only a program started with TRIZANO_MEMPROFILE=1
// takes (diag.Profiling).
func (p *palette) memoryReport() *item {
	hint := "不含堆采样：要带上，设环境变量 TRIZANO_MEMPROFILE=1 后重启"
	if diag.Profiling {
		hint = "含堆采样：heap.pprof 与存活对象最多的分配点"
	}
	return &item{id: "diag-memory", title: "导出内存报告", hint: hint, icon: svg(icon.MemoryStick), keywords: []string{"内存", "诊断", "memory", "diagnostics"}, run: func() {
		dir, resident, err := diag.Export()
		if err != nil {
			p.m.Report(err)
			return
		}
		about := dir
		if resident > 0 {
			// The Task Manager's 内存, in its MB of 2^20 bytes.
			about = fmt.Sprintf("内存 %.1f MB（驻留私有）\n%s", float64(resident)/(1<<20), dir)
		}
		toast.Show(p.c, toast.Toast{Title: "内存报告已保存", Description: about, Duration: 15 * time.Second})
	}}
}

// startSession goes to a new session in the workspace of the one shown
// (useStartSession).
func (p *palette) startSession() {
	r := nav.Route{}
	if se := p.m.Session(p.focused); se != nil {
		r = nav.Route{Node: p.focused.Node, Workspace: se.Info.Peek().Workspace}
	}
	p.n.Go(r)
}

// sessionItems are the sessions of every machine, listed ones, in the
// sidebar's sort.
func (p *palette) sessionItems(nodes []model.NodeData) []*item {
	var out []*item
	for _, pl := range model.SortPlaced(model.AllSessions(nodes), p.set.SessionSort.Get()) {
		nd := nodes[slices.IndexFunc(nodes, func(n model.NodeData) bool { return n.Node.ID == pl.S.Key.Node })]
		where := pl.Info.Workspace
		if i := slices.IndexFunc(nd.Workspaces, func(w *nodev1.Workspace) bool { return w.Name == pl.Info.Workspace }); i >= 0 {
			where = nd.Workspaces[i].Title
		}
		out = append(out, &item{
			id: "session:" + pl.S.Key.Node + "/" + pl.S.Key.Session, title: pl.Info.Title, hint: nd.Info.Title + " / " + where,
			live: func() string { return pl.S.Info.Get().Title },
			icon: func() { icon.Agent(pl.Info.Agent, 16) },
			trailing: func() {
				ui.DynamicOn(func() theme.Status { return statusOf(p.m, p.sn, pl.S) }, func(st theme.Status) {
					if st != 0 {
						pill(st)
					}
				})
			},
			run: func() { p.n.Go(nav.SessionOf(pl.S.Key)) },
		})
	}
	return out
}

// workspaceItems are the places to start a session: the workspaces of the
// machines that are online.
func (p *palette) workspaceItems(nodes []model.NodeData) []*item {
	var out []*item
	for _, nd := range nodes {
		if nd.Info.State != hubv1.NodeState_NODE_STATE_ONLINE {
			continue
		}
		for _, w := range model.SortedWorkspaces(nd.Workspaces) {
			out = append(out, &item{
				id: "workspace:" + nd.Node.ID + "/" + w.Name, title: "在 " + w.Title + " 新建会话", hint: nd.Info.Title, keywords: []string{w.Path},
				icon: svg(icon.FolderPlus), run: func() { p.n.Go(nav.Route{Node: nd.Node.ID, Workspace: w.Name}) },
			})
		}
	}
	return out
}

// settingItems are the rows of the settings pages (useSettingItems).
func (p *palette) settingItems() []*item {
	out := make([]*item, len(sections.Entries))
	for i, e := range sections.Entries {
		sec, _ := sections.Of(e.Section)
		title := sec.Title + " · " + e.Title
		if sec.Title == e.Title {
			title = e.Title
		}
		out[i] = &item{
			id: "setting:" + e.ID, title: title,
			// Typing 设置 finds the settings rows too, not only the action that opens them.
			keywords: append(slices.Clone(e.Keywords), "设置"), icon: svg(sec.Icon), run: func() { sections.Open(p.n, e.Section, e.ID) },
		}
	}
	return out
}

// ideItems are the commands of the IDE's menus that work now.
func (p *palette) ideItems(r nav.Route) []*item {
	var out []*item
	for _, c := range p.h.IDE(r) {
		if c.NoPalette || c.Disabled {
			continue
		}
		var menu string
		for _, m := range keys.IdeMenus {
			if m.ID == c.Menu {
				menu = m.Label
			}
		}
		i := icon.Command
		switch c.Menu {
		case "run":
			i = icon.Play
		case "terminal":
			i = icon.Terminal
		case "help":
			i = icon.Settings2
		}
		// A command of no menu (Git's) is titled by itself.
		title, keywords := c.Title, c.Keywords
		if menu != "" {
			title, keywords = menu+": "+c.Title, append([]string{menu}, c.Keywords...)
		}
		it := &item{id: "ide:" + c.ID, title: title, hint: c.Hint, keywords: keywords, icon: svg(i), keys: c.Keys, run: c.Run}
		if c.Badge != "" {
			it.trailing = badge(c.Badge)
		}
		out = append(out, it)
	}
	return out
}

// splitItems are the actions on the split of sessions, on the pages that
// have it.
func (p *palette) splitItems() []*item {
	leaves := layout.CountLeaves(p.split.Root.Get())
	right := commandItem(keys.SplitRight, "向右分屏", icon.Columns2, "多屏", "分屏")
	down := commandItem(keys.SplitDown, "向下分屏", icon.Rows2, "多屏", "分屏")
	shut := commandItem(keys.SplitClose, "关闭当前面板", icon.X, "多屏", "分屏")
	right.disabled, down.disabled, shut.disabled = leaves >= layout.MaxPanes, leaves >= layout.MaxPanes, leaves <= 1
	return []*item{right, down, shut}
}

// sessionHere are the actions on the session shown: its search, panes,
// context, file picker, its actions and the scripts of its workspace
// (SessionPalette).
func (p *palette) sessionHere(se *state.Session, extra []*item, rename func()) []*item {
	key := se.Key
	out := []*item{commandItem(keys.SessionSearch, "会话内搜索", icon.Search, "查找")}
	out = append(out, extra...)
	for _, pn := range paneKinds {
		it := &item{id: "pane:" + string(pn.kind), title: "显示" + pn.title + "窗格", icon: svg(pn.icon), keys: keys.KeysOf(pn.cmd), run: func() { p.h.OpenPane(key, pn.kind) }}
		if pn.kind == layout.Knowledge {
			it.title, it.keywords = "打开项目知识", []string{"知识", "笔记", "项目待办", "计划", "记忆", "规则", "knowledge"}
		}
		out = append(out, it)
	}
	out = append(out,
		&item{id: "pane:area", title: "显示/收起工作区", keywords: []string{"工作栏", "窗格", "面板"}, icon: svg(icon.PanelRight), keys: keys.KeysOf(keys.PaneToggleArea), run: func() { p.h.ToggleArea(key) }},
		&item{id: "pane:close-all", title: "关闭所有窗格", icon: svg(icon.PanelRightClose), keys: keys.KeysOf(keys.PaneCloseAll), run: func() { p.h.CloseAllPanes(key) }},
		&item{id: "context", title: "显示上下文", keywords: []string{"环境", "分支", "token"}, icon: svg(icon.Gauge), run: func() { p.h.ShowContext(key) }},
		commandItem(keys.FilePicker, "跳转到文件", icon.FileSearch),
	)
	for _, a := range p.h.SessionActions(key, rename) {
		it := &item{id: "session:" + a.ID, title: a.Label, icon: svg(a.Icon), disabled: a.Disabled, run: a.Run}
		if a.ID == "open-in" {
			it.keys = keys.KeysOf(keys.EditorOpen)
		}
		out = append(out, it)
	}
	for _, sc := range p.h.Scripts(key) {
		it := &item{id: "script:" + sc.ID, title: "运行 " + sc.Name, hint: sc.Command, icon: svg(sc.Icon), run: sc.Run}
		if sc.Source != "" {
			it.keywords, it.trailing = []string{sc.Source}, badge(sc.Source)
		}
		out = append(out, it)
	}
	return out
}

// highlight is the title with the matched characters in semibold.
func highlight(text string, positions []int) []ui.Span {
	matched := map[int]bool{}
	for _, i := range positions {
		matched[i] = true
	}
	var spans []ui.Span
	var run strings.Builder
	was := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		span := ui.Span{Text: run.String()}
		if was {
			span.Style = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		}
		spans = append(spans, span)
		run.Reset()
	}
	for i, r := range []rune(text) {
		if matched[i] != was {
			flush()
			was = matched[i]
		}
		run.WriteRune(r)
	}
	flush()
	return spans
}
