package sidebar

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/health"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// row is one line of the list. It is comparable and holds the identity of
// what it shows, so the list, keyed by it, keeps the lines of what did not
// change and makes anew only those whose place in the list did.
type row struct {
	kind    kind
	node    *state.Node
	session *state.Session
	term    *state.Terminal
	// key is a folder's or a group's, for folding it and listing it all.
	key string
	// ws is a folder's workspace, nil for the removed workspaces' folder.
	ws *nodev1.Workspace
	// title is a folder's or a group's; suffix is a folder's machine where
	// another listed machine has a folder of its title.
	title, suffix string
	// depth is a session's in its tree; ends has a bit for each level of
	// its rails, set where the row ends that ancestor's subtree.
	depth uint8
	ends  uint8
	// tree is the root of the open tree the row is in, nil for a row alone.
	tree *state.Session
	// place says a session row tells its machine and workspace; open, that
	// its children show under it; toggle, that it has children to show.
	place, open, toggle bool
	kids                model.ChildStats
	// folded is a head's, more says a folder or a group lists all, total
	// and hidden count its sessions.
	folded, more  bool
	total, hidden int
	agg           model.AggregateStatus
	// top is the room above the row: the gap after what is before it.
	top float32
}

type kind uint8

const (
	pinnedHead kind = iota
	nodeHead
	folderHead
	groupHead
	sessionRow
	terminalRow
	moreRow
	// childPage reveals another page of a parent or resets its limit.
	childPage
	// addRow adds a workspace to an online machine that has none.
	addRow
	// noteRow tells why a machine is connecting or offline.
	noteRow
	noMachines
	noSessions
)

// The room between the list's sections (gap-3), below an open folder
// (mb-1.5), and below the pinned shelf's head (gap-0.5).
const sectionGap, folderGap, shelfGap = 12, 6, 2

// flat builds the rows.
type flat struct {
	rows []row
	gap  float32
	// nodes are the machines by id, for the rows of their sessions.
	nodes map[string]*state.Node
}

func (f *flat) add(r row) {
	r.top, f.gap = f.gap, 0
	f.rows = append(f.rows, r)
}

// section starts a section of the list, apart from what is before it.
func (f *flat) section() {
	if len(f.rows) > 0 {
		f.gap += sectionGap
	}
}

func railEnds(lasts []bool, open bool) uint8 {
	var ends uint8
	for level := range min(len(lasts), model.MaxTreeDepth) {
		if !open && !slices.Contains(lasts[level:], false) {
			ends |= 1 << level
		}
	}
	return ends
}

// tree adds a session and, open, its children however deep, as the web's
// SessionTree; lasts says, for each level above, whether the row is in the
// last child of it.
func (f *flat) tree(t model.TreeNode, depth int, place bool, lasts []bool, root *state.Session) {
	r := row{kind: sessionRow, node: f.nodes[t.Placed.S.Key.Node], session: t.Placed.S, depth: uint8(depth), ends: railEnds(lasts, t.Open), place: place && depth == 0, open: t.Open}
	r.kids, r.toggle = t.Stats, len(t.Children) > 0
	if depth == 0 && t.Open {
		root = t.Placed.S
	}
	r.tree = root
	f.add(r)
	if t.Open {
		for i, c := range t.Children {
			f.tree(c, depth+1, false, append(slices.Clip(lasts), !t.Paged && i == len(t.Children)-1), root)
		}
		if t.Paged {
			f.add(row{kind: childPage, session: t.Placed.S, tree: root, depth: uint8(depth + 1),
				ends: railEnds(append(lasts, true), false), hidden: t.HiddenCount})
		}
	}
}

// folder adds a workspace folder: its head and, open, its terminals and
// sessions, or folded, the session shown if it is in it.
func (f *flat) folder(fs model.FolderSection) {
	f.add(row{kind: folderHead, node: fs.Node, key: fs.Key, ws: fs.Workspace, title: fs.Title, suffix: fs.NodeSuffix, folded: fs.Folded, agg: fs.Aggregate})
	if fs.Folded {
		if fs.FocusedRow != nil {
			f.tree(*fs.FocusedRow, 0, false, nil, nil)
		}
		return
	}
	for _, t := range fs.Terminals {
		f.add(row{kind: terminalRow, node: fs.Node, term: t})
	}
	f.roots(fs.Roots, fs.Key, fs.More, fs.TotalCount, fs.HiddenCount)
	f.gap += folderGap
}

// roots adds the trees of a folder or a group, and its 更多 past the first
// Shown.
func (f *flat) roots(roots []model.TreeNode, key string, more bool, total, hidden int) {
	for _, t := range roots {
		f.tree(t, 0, false, nil, nil)
	}
	if hidden > 0 || more && total > model.Shown {
		f.add(row{kind: moreRow, key: key, more: more, hidden: hidden})
	}
}

// rows are the list's rows as model.Build places the sessions; read in a
// memo, it follows what they are built of.
func (sb *side) rows() []row {
	nodes := sb.m.Nodes.Get()
	view := sb.view.State()
	md := model.Build(model.Input{
		Nodes: model.Snapshot(nodes), Sort: sb.set.SessionSort.Get(), Group: sb.set.SidebarGroup.Get(),
		HideChildren: sb.set.HideChildSessions.Get(), ChildLimit: sb.set.SidebarShowChildren.Get(), View: view, Focused: sb.focused.Get(),
		IsUnread: func(p model.Placed) bool { return sb.seen.Unseen(p.S) }, Now: sb.c.Now(),
	})
	f := &flat{nodes: map[string]*state.Node{}}
	for _, n := range nodes {
		f.nodes[n.ID] = n
	}
	if len(md.Pinned) > 0 {
		f.section()
		f.add(row{kind: pinnedHead})
		f.gap = shelfGap
		for _, t := range md.Pinned {
			f.tree(t, 0, true, nil, nil)
		}
	}
	switch md.Body.Group {
	case settings.GroupMachine:
		for _, mc := range md.Body.Machines {
			f.section()
			f.add(row{kind: nodeHead, node: mc.Node, folded: mc.Folded, agg: mc.Aggregate})
			if mc.Folded {
				continue
			}
			for _, fs := range mc.Folders {
				f.folder(fs)
			}
			switch st := mc.Node.Info.Get().GetState(); {
			case st == hubv1.NodeState_NODE_STATE_ONLINE && !mc.HasWorkspaces:
				f.add(row{kind: addRow, node: mc.Node})
			case st == hubv1.NodeState_NODE_STATE_CONNECTING, st == hubv1.NodeState_NODE_STATE_OFFLINE:
				f.add(row{kind: noteRow, node: mc.Node})
			}
		}
	case settings.GroupWorkspace:
		if len(md.Body.Folders) > 0 {
			f.section()
		}
		for _, fs := range md.Body.Folders {
			f.folder(fs)
		}
	default:
		for _, g := range md.Body.Groups {
			f.section()
			f.add(row{kind: groupHead, key: g.Key, title: g.Label, total: g.TotalCount, folded: g.Folded})
			if !g.Folded {
				f.roots(g.Roots, g.Key, g.More, g.TotalCount, g.HiddenCount)
			}
		}
	}
	switch {
	case sb.m.Stream.Get() == state.Live && len(nodes) == 0:
		f.section()
		f.add(row{kind: noMachines})
	case len(nodes) > 0 && len(md.Pinned) == 0 && md.Body.Empty():
		f.section()
		f.add(row{kind: noSessions, more: view.FiltersActive()})
	}
	return f.rows
}

var (
	// The list: px-2 pt-0.5 pb-2.
	listBox = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(2, 0, 8, 0))
	rowBox  = s.Padding(0, 8)
	// A section's head: h-7 px-2.5 text-xs, muted.
	sectionHead = s.Of(s.Height(28), s.Gap(4), s.Padding(0, inset), theme.TextXS, toneMuted)
	headButton  = s.Of(s.Gap(4), s.Grow(1), s.MinWidth(0), s.Height(28), s.Cursor(s.CursorPointer))
	headCount   = s.Of(s.FontSize(11), s.Opacity(0.8), s.FontFeatures("tnum"))
	// A folder's head: h-8 gap-2 rounded-lg px-2.5, the accent while hovered.
	folderBox = s.Of(s.Height(32), s.Gap(8), s.Radius(theme.RadiusLG), s.Padding(0, inset), s.Cursor(s.CursorPointer), s.GroupHover(s.Background(s.Palette.SurfaceHover)))
	mark16    = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	// A head's button showing as it is hovered: icon-xs, ghost, muted.
	hoverButton = s.Of(theme.Ghost, theme.ButtonIconXS, toneMuted, s.Hover(s.Background(s.Palette.SurfaceHover), toneText), s.Disabled(s.Opacity(0.64)))
	// 更多: h-8 rounded-lg ps-[34px] text-[13px], muted/80 until hovered.
	moreBox = s.Of(s.Height(32), s.Radius(theme.RadiusLG), s.Padding(0, 0, 0, 34), s.FontSize(13), s.TextColor(s.Palette.TextMuted.Alpha(0.8)),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
	// 添加工作区目录: mx-1 h-7 gap-1.5 rounded-lg px-2 text-xs, muted/80.
	addBox = s.Of(s.Height(28), s.Margin(0, 4), s.Gap(6), s.Radius(theme.RadiusLG), s.Padding(0, 8), theme.TextXS, s.TextColor(s.Palette.TextMuted.Alpha(0.8)),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
	noteBox = s.Of(s.Padding(4, inset), theme.TextXS)
	// The pending update's badge: rounded-sm px-1 text-[10px] leading-4.
	badge = s.Of(s.Padding(0, 4), s.Radius(theme.RadiusSM), s.FontSize(10), s.FixedLineHeight(16), s.NoShrink(true), s.Background(theme.WarningBadge), s.TextColor(theme.WarningForeground))
	// The empty list: px-3 py-6 gap-2, centered.
	emptyBox  = s.Of(s.Padding(24, 12), s.Gap(8), s.Align(s.Center))
	emptyNote = s.Of(s.Padding(16, inset), theme.TextXS, toneMuted, s.TextAlign(s.Center))
)

// list is the sessions under the bar, which folding the whole list hides
// but keeps the room of.
func (sb *side) list() {
	rows := ui.NewMemoFunc(sb.rows, slices.Equal[[]row])
	// Folding it hides the list at once, keeping its room: the web fades it
	// out in 200 ms (transition-opacity duration-200), which would paint the
	// list as a group, into a layer as large as it, for which a window drawn
	// on the CPU keeps a scratch image as large.
	shut := func() bool { return sb.view.State().ListShut }
	list := ui.List(rows, func(r row) row { return r }, func(r row, _ ui.ListRow) {
		ui.Column().Style(s.Padding(r.top, 0, 0, 0)).Children(func() {
			switch r.kind {
			case pinnedHead:
				ui.Row().Style(sectionHead).Children(func() { ui.Text("置顶") })
			case nodeHead:
				sb.nodeHead(r)
			case folderHead:
				sb.folderHead(r)
			case groupHead:
				sb.groupHead(r)
			case sessionRow:
				sb.sessionRow(r)
			case terminalRow:
				sb.terminalRow(r)
			case childPage:
				sb.childPage(r)
			case moreRow:
				sb.moreRow(r)
			case addRow:
				ui.Row().Style(addBox).OnClick(func() { sb.addWorkspace(r.node.ID) }).Children(func() {
					icon.Of(icon.Plus, 14)
					ui.Text("添加工作区目录")
				})
			case noteRow:
				sb.nodeNote(r.node)
			case noMachines:
				sb.noMachines()
			case noSessions:
				text := "暂无会话"
				if r.more {
					text = "没有符合筛选条件的会话"
				}
				ui.Text(text).Style(emptyNote)
			}
		})
	}).EstimatedRowHeight(32).RowStyle(rowBox)
	list.Label("会话").Style(listBox, s.Invisible(shut)).OnHover(func(in bool) {
		if !in {
			sb.view.SetOrder(nil)
		} else if sb.c.Preferences().Hover() {
			sb.view.SetOrder(model.HoldOrder(model.Snapshot(sb.m.Nodes.Peek()), sb.set.SessionSort.Peek(), func(p model.Placed) bool {
				return sb.seen.Unseen(p.S)
			}))
		}
	})
	ui.OnCleanup(func() { sb.view.SetOrder(nil) })

	// Wait for the session to arrive on a deep link. Reordering the list
	// while reading elsewhere must not pull it back to the current row.
	type target struct {
		key   state.SessionKey
		index int
	}
	ui.WatchFunc(func() target {
		key := sb.focused.Get()
		i := slices.IndexFunc(rows.Get(), func(r row) bool { return r.kind == sessionRow && r.session.Key == key })
		return target{key, i}
	}, func(t, _ target) {
		if t.index >= 0 {
			list.ScrollTo(t.index, 0)
		}
	}, func(a, b target) bool { return a.key == b.key && (a.index >= 0) == (b.index >= 0) })
}

func online(n *state.Node) bool { return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE }

// coarse says the pointer is a finger, which hovers nothing: what shows as
// a row is hovered shows always.
func (sb *side) coarse() bool { return sb.c.Preferences().Pointer == ui.PointerCoarse }

// hoverOnly shows what shows while its group is hovered, and on a touch
// screen always.
func (sb *side) hoverOnly() s.Attr {
	if sb.coarse() {
		return s.Opacity(1)
	}
	return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusWithin(s.Opacity(1)))
}

// chevron is the arrow of a head, turned while what it heads is folded and
// shown while it is hovered otherwise.
func chevron(folded bool) ui.Element {
	look := chevronHover
	if folded {
		look = chevronFolded
	}
	return icon.Of(icon.ChevronDown, 12).Style(look)
}

// nodeHead is a machine's head: its title, folding its workspaces, whether
// it waits for an update, connects or is offline, the state of what it
// folds, and adding a workspace to it.
func (sb *side) nodeHead(r row) {
	n := r.node
	info := n.Info.Get
	ui.Row().Group().Style(sectionHead).Children(func() {
		head := ui.Row().Style(headButton).OnClick(func() { sb.view.ToggleNodeFolded(n.ID) }).Children(func() {
			ui.Text(func() string { return info().GetTitle() }).Style(one, s.Opacity(func() float32 {
				if online(n) {
					return 1
				}
				return 0.6
			}))
			chevron(r.folded)
			ui.Show(func() bool { return notices.PendingUpdate(info()) != "" }, func() {
				hint(ui.Text("待更新").Style(badge), func() string { return notices.PendingUpdate(info()) })
			})
			ui.Spacer()
			// Away, it would turn for no one.
			ui.Show(func() bool { return info().GetState() == hubv1.NodeState_NODE_STATE_CONNECTING && sb.hooks.Shown() }, func() { icon.Spinner(12, "连接中") })
			ui.Text("离线").Style(s.Opacity(0.7), s.NoShrink(true)).Hidden(func() bool { return info().GetState() != hubv1.NodeState_NODE_STATE_OFFLINE })
			if r.agg != model.AggNone {
				sb.aggregateDot(r.agg)
			}
		})
		polled := health.For(sb.m, sb.act).Poll(n).Health
		hint(head, func() string {
			switch h := polled.Get(); {
			case h != nil:
				return fmt.Sprintf("CPU %.0f%% · 内存 %d%% (%s/%s) · 磁盘 %d%%%s · 运行 %s", math.Round(h.CpuPercent),
					health.PercentOf(h.MemUsedBytes, h.MemTotalBytes), format.Bytes(int64(h.MemUsedBytes)), format.Bytes(int64(h.MemTotalBytes)),
					health.PercentOf(h.DiskUsedBytes, h.DiskTotalBytes), health.LoadNote(info(), h), health.FormatUptime(h.UptimeSeconds))
			case online(n):
				return info().GetTransport()
			case info().GetError() != "":
				return info().GetError()
			}
			return "离线"
		})
		// Its state did not load: what shows under it is not all it has.
		ui.Show(func() bool { return n.LoadError.Get() != nil }, func() {
			hint(ui.Button("加载失败 · 重试").Style(badge, s.Cursor(s.CursorPointer)).OnClick(sb.act.RetryNodes), func() string {
				return "这台机器的工作区和会话没能加载：" + toast.Message(n.LoadError.Get())
			})
		})
		ui.Row().Style(s.Dynamic(sb.hoverOnly)).Children(func() {
			hint(ui.Button("").Label("添加工作区").Style(hoverButton).Disabled(func() bool { return !online(n) }).
				OnClick(func() { sb.addWorkspace(n.ID) }).Children(func() { icon.Of(icon.FolderPlus, 16) }), "添加工作区")
		})
	})
}

// nodeNote says what a connecting machine does, or why it is offline.
func (sb *side) nodeNote(n *state.Node) {
	info := n.Info.Get
	ui.Text(func() string {
		i := info()
		switch {
		case i.GetState() == hubv1.NodeState_NODE_STATE_CONNECTING:
			return i.GetPhase() + "…"
		case i.GetError() != "":
			return i.GetError()
		case i.GetLastSeenTime() != nil:
			return "离线 · 上次在线于 " + format.Clock(i.GetLastSeenTime().AsTime(), sb.c.Now(), sb.set.TimeFormat.Get())
		}
		return "离线"
	}).Style(noteBox, s.TextColor(func() s.Color {
		if i := info(); i.GetState() == hubv1.NodeState_NODE_STATE_OFFLINE && i.GetError() != "" {
			return theme.DestructiveForeground
		}
		return s.Palette.TextMuted
	}))
}

// aggregates are the dots of a folded head: its state and what it says.
var aggregates = map[model.AggregateStatus]struct {
	status theme.Status
	title  string
}{
	model.AggAttention: {theme.Waiting, "有待处理会话"},
	model.AggFailed:    {theme.Failed, "有失败会话"},
	model.AggWorking:   {theme.Working, "有运行中会话"},
	model.AggUnseen:    {theme.Completed, "有未看已完成会话"},
}

// aggregateDot is the dot of what a folded head holds that is most urgent.
func (sb *side) aggregateDot(a model.AggregateStatus) ui.Element {
	g := aggregates[a]
	box := ui.Box().Style(s.Padding(2), s.NoShrink(true)).Label(g.title).Children(func() { statusDot(g.status, sb.hooks.Shown) })
	hint(box, g.title)
	return box
}

// folderHead is a workspace folder's head: its folder, which gives way to
// the arrow as it is hovered, its title, the state of what it folds, its
// menu, and a new session in it.
func (sb *side) folderHead(r row) {
	n, ws := r.node, r.ws
	ui.Box().Group().Children(func() {
		head := ui.Row().Style(folderBox).OnClick(func() { sb.view.ToggleFolded(r.key) }).Children(func() {
			ui.Box().Style(mark16, toneMuted).Children(func() {
				folder := icon.Folder
				if !r.folded {
					folder = icon.FolderOpen
				}
				icon.Of(folder, 14).Style(s.GroupHover(s.Opacity(0)))
				turn := s.Rotate(0)
				if !r.folded {
					turn = s.Rotate(90)
				}
				icon.Of(icon.ChevronRight, 14).Style(s.Position(s.Absolute), s.Opacity(0), s.GroupHover(s.Opacity(1)), turn)
			})
			ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(r.title).Style(one, s.FontSize(13), s.TextColor(func() s.Color {
					if online(n) && ws != nil {
						return s.Palette.Text.Alpha(0.8)
					}
					return s.Palette.TextMuted
				}))
				if r.suffix != "" {
					ui.Text(" · "+r.suffix).Style(theme.TextXS, toneMuted, s.NoShrink(true))
				}
			})
			if r.agg != model.AggNone {
				sb.aggregateDot(r.agg).Style(s.Margin(0, 2, 0, 0), s.Dynamic(func() s.Attr {
					if sb.coarse() {
						return s.Invisible(true)
					}
					return s.GroupHover(s.Invisible(true))
				}))
			}
		})
		if ws == nil {
			return
		}
		path := ws.GetPath()
		if r.suffix != "" {
			path += " · " + r.suffix
		}
		hint(head, path)
		contextMenu(head, 208, func(m *ui.MenuParts) { sb.workspaceMenu(m, n, ws) })
		ui.Row().Style(s.Position(s.Absolute), s.Top(4), s.Right(6), s.Dynamic(sb.hoverOnly)).Children(func() {
			hint(ui.Button("").Label("在 "+ws.GetTitle()+" 新建会话").Style(hoverButton).
				OnClick(func() { sb.nav.Go(nav.Route{Node: n.ID, Workspace: ws.GetName()}) }).Children(func() { icon.Of(icon.Plus, 16) }), "新会话")
		})
	})
}

// groupHead is the head of a time or status group: its name and count,
// folding it.
func (sb *side) groupHead(r row) {
	ui.Row().Group().Style(sectionHead, s.Cursor(s.CursorPointer)).Label(r.title).OnClick(func() { sb.view.SetAllFolded([]string{r.key}, !r.folded) }).Children(func() {
		ui.Text(r.title)
		ui.Text(strconv.Itoa(r.total)).Style(headCount)
		chevron(r.folded)
	})
}

// moreRow lists all of a folder or a group, or its first Shown again.
func (sb *side) moreRow(r row) {
	text := "更多"
	if r.more {
		text = "收起"
	}
	more := ui.Row().Style(moreBox).OnClick(func() { sb.view.SetMore(r.key, !r.more) }).Children(func() { ui.Text(text) })
	if !r.more {
		hint(more, fmt.Sprintf("还有 %d 个会话", r.hidden))
	}
}

// noMachines is the list while the hub has no machine.
func (sb *side) noMachines() {
	ui.Column().Style(emptyBox).Label("还没有机器").Children(func() {
		icon.Of(icon.Server, 20).Style(toneMuted)
		ui.Text("还没有机器").Style(theme.TextSM, s.FontWeight(s.Medium))
		ui.Text("添加一台运行节点程序的机器，就能在上面开工作区和会话。").Style(theme.TextXS, toneMuted, s.TextAlign(s.Center))
		ui.Button("").Label("添加机器").Style(theme.Outline, theme.ButtonXS, s.Margin(4, 0, 0, 0)).OnClick(func() { sb.openSettings("machines") }).Children(func() {
			icon.Of(icon.Plus, 14)
			ui.Text("添加机器")
		})
	})
}
