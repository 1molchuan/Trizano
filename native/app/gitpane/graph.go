package gitpane

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/hosting"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// pageSize is how many commits a page of the graph holds (PAGE_SIZE).
	pageSize = 100
	// rowHeight is a commit's row, laneWidth the room of a lane and lanePad
	// that around the lanes (ROW_HEIGHT, LANE_WIDTH, LANE_PAD).
	rowHeight, laneWidth, lanePad = 32, 14, 10
	// nearEnd is how many rows from the end the next page loads: 200 DIPs of
	// rows (LOAD_MORE_MARGIN_PX).
	nearEnd = 6
	// keptGraphs is how many graphs a window keeps, each 100 commits and more
	// with their lanes (MAX_GRAPH_ENTRIES).
	keptGraphs = 8
)

// graph is the commits of every branch of a work tree as last fetched, and
// their lanes.
type graph struct {
	commits []*nodev1.Commit
	rows    []git.GraphRow
	state   git.GraphState
	seen    map[string]bool
	skip    int
	hasMore bool
	remotes map[string]bool
	head    string
	loaded  bool
	loading bool
	err     string
	// req counts the fetches, so that one answering late is dropped.
	req int
}

// graphs are a window's graphs by gitKey, the last shown last, and the row
// each was left at.
type graphs struct {
	// epoch is the model's Epoch the graphs are of.
	epoch int
	byKey map[string]*ui.Signal[*graph]
	order []string
	top   map[string]int
}

var (
	graphsMu sync.Mutex
	allGraph = map[*state.App]*graphs{}
)

// graphOf is the graph of a work tree, which the window keeps among the
// last few shown; a reset of the model drops them all.
func graphOf(m *state.App, key string) *ui.Signal[*graph] {
	graphsMu.Lock()
	defer graphsMu.Unlock()
	gs, ok := allGraph[m]
	if !ok || gs.epoch != m.Epoch.Peek() {
		gs = &graphs{epoch: m.Epoch.Peek(), byKey: map[string]*ui.Signal[*graph]{}, top: map[string]int{}}
		allGraph[m] = gs
	}
	e, ok := gs.byKey[key]
	if !ok {
		e = ui.NewSignalFunc[*graph](nil, nil)
		gs.byKey[key] = e
	}
	gs.order = append(slices.DeleteFunc(gs.order, func(k string) bool { return k == key }), key)
	for len(gs.order) > keptGraphs {
		delete(gs.byKey, gs.order[0])
		delete(gs.top, gs.order[0])
		gs.order = gs.order[1:]
	}
	return e
}

// refKind is what a ref of a commit is.
type refKind uint8

const (
	headRef refKind = iota
	localRef
	remoteRef
	tagRef
)

// parseRef is a ref of a commit as the graph shows it.
func parseRef(raw string, remotes map[string]bool) (refKind, string) {
	switch {
	case raw == "HEAD":
		return headRef, "HEAD"
	case strings.HasPrefix(raw, "HEAD -> "):
		return headRef, "HEAD → " + raw[len("HEAD -> "):]
	case strings.HasPrefix(raw, "tag: "):
		return tagRef, raw[len("tag: "):]
	case remotes[raw] || strings.HasSuffix(raw, "/HEAD"):
		return remoteRef, raw
	}
	return localRef, raw
}

var refLooks = map[refKind]s.Attr{
	headRef:   s.Of(s.BorderColor(theme.Info.Alpha(0.4)), s.Background(theme.InfoSurface), s.FontWeight(s.Semibold), s.TextColor(theme.InfoForeground)),
	localRef:  s.Of(s.BorderColor(s.Palette.Success.Alpha(0.3)), s.Background(theme.SuccessSurface), s.FontWeight(s.Medium), s.TextColor(theme.SuccessForeground)),
	remoteRef: s.Of(s.BorderColor(s.Palette.Border), s.Background(theme.Muted), muted),
	tagRef:    s.Of(s.BorderColor(s.Palette.Warning.Alpha(0.35)), s.Background(theme.WarningSurface), s.TextColor(theme.WarningForeground)),
}

var (
	// A commit's row: h-8 gap-1.5 pe-2.5, bg-accent/60 hovered, the one
	// whose changes show bg-accent-selected.
	graphRowBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(rowHeight), s.Padding(0, 10, 0, 0), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	commitOn = s.Of(s.Background(s.Palette.SurfacePressed), s.Hover(s.Background(s.Palette.SurfacePressed)))
	// A ref: max-w-36 rounded border px-1.5 py-0.5 text-[11px].
	refBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.MaxWidth(144), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.BorderWidth(1),
		s.FontSize(11), s.FixedLineHeight(12), s.NoShrink(true))
	// A work tree's chip: rounded-full border-strong bg-card px-1.5 py-0.5
	// text-[11px] gap-1.
	treeChip = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(2, 6), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.Background(theme.Card), s.FontSize(11), s.FixedLineHeight(12), s.TextColor(s.Palette.Text), s.NoShrink(true))
	dirtyDot    = s.Of(theme.Dot, s.Background(s.Palette.Warning))
	sessionChip = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(2), s.Radius(999), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	subjectText = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), theme.TextXS, s.TextColor(s.Palette.Text))
	smallMuted  = s.Of(s.FontSize(11), muted, noShrink)
	footRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Height(36), theme.TextXS, muted)
	moreButton  = s.Of(s.Padding(4, 10), s.Radius(theme.RadiusMD), theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// graphItem is a row of the graph's list: a commit, or what follows them.
type graphItem struct {
	i    int // the commit's index, -1 for the footer
	foot uint8
}

const (
	noFoot uint8 = iota
	loadingFoot
	errorFoot
	moreFoot
)

// worktreeAt is a work tree at a commit, with the sessions in it.
type worktreeAt struct {
	wt       *nodev1.Worktree
	sessions []*nodev1.Session
}

// graphView is the commits of every branch, remote, tag and HEAD
// (CommitGraphView): in lanes, page after page as the list nears its end,
// with the work trees at their commits; a click shows a commit's changes.
func graphView(p panes.Props, worktree string) {
	m, act := p.M, p.Act
	ws, node := p.Workspace.Peek().GetName(), p.Key.Node
	g, ps, n, c := git.For(m, act), panes.Use(), nav.Use(), ui.Current()
	key := layout.WsKey(node, ws) + "|" + worktree
	tree := g.Watch(git.Key{Node: node, Workspace: ws, Worktree: worktree}, false)
	wts, refreshWTs := g.Worktrees(node, ws)
	entry := graphOf(m, key)
	scope := act.Scope()
	var list *ui.ListElement[graphItem, graphItem]

	fetchFirst := func(head string) {
		req := 1
		if e := entry.Peek(); e != nil {
			req = e.req + 1
		}
		entry.Set(&graph{head: head, loading: true, req: req, seen: map[string]bool{}, remotes: map[string]bool{}})
		var commits *nodev1.ListCommitsResponse
		var branches *nodev1.ListBranchesResponse
		scope.Do(func(ctx context.Context) error {
			var err error
			client := act.Node(node).Git
			if commits, err = client.ListCommits(ctx, &nodev1.ListCommitsRequest{Workspace: ws, Worktree: worktree, AllRefs: true, Limit: pageSize}); err != nil {
				return err
			}
			branches, err = client.ListBranches(ctx, &nodev1.ListBranchesRequest{Workspace: ws, Worktree: worktree})
			return err
		}, func(err error) {
			cur := entry.Peek()
			if cur.req != req {
				return
			}
			if err != nil {
				next := *cur
				next.loading, next.err = false, toast.Message(err)
				entry.Set(&next)
				return
			}
			next := &graph{head: head, loaded: true, req: req, seen: map[string]bool{}, remotes: map[string]bool{}, skip: len(commits.GetCommits()), hasMore: commits.GetHasMore()}
			next.add(commits.GetCommits())
			for _, b := range branches.GetBranches() {
				if b.GetRemote() {
					next.remotes[b.GetName()] = true
				}
			}
			entry.Set(next)
		})
	}
	fetchNext := func() {
		cur := entry.Peek()
		if cur == nil || cur.loading || !cur.hasMore {
			return
		}
		req := cur.req + 1
		loading := *cur
		loading.loading, loading.err, loading.req = true, "", req
		entry.Set(&loading)
		var res *nodev1.ListCommitsResponse
		scope.Do(func(ctx context.Context) error {
			var err error
			res, err = act.Node(node).Git.ListCommits(ctx, &nodev1.ListCommitsRequest{Workspace: ws, Worktree: worktree, AllRefs: true, Limit: pageSize, Skip: int32(cur.skip)})
			return err
		}, func(err error) {
			latest := entry.Peek()
			if latest.req != req {
				return
			}
			next := *latest
			next.loading = false
			if err != nil {
				next.err = toast.Message(err)
			} else {
				next.seen = clone(latest.seen)
				next.commits, next.rows = slices.Clip(latest.commits), slices.Clip(latest.rows)
				next.add(res.GetCommits())
				next.skip += len(res.GetCommits())
				next.hasMore = res.GetHasMore()
			}
			entry.Set(&next)
		})
	}
	// A fetch the view left before it answered never will: the next view
	// fetches again.
	ui.OnCleanup(func() {
		if e := entry.Peek(); e != nil && e.loading {
			next := *e
			next.loading = false
			entry.Set(&next)
		}
	})
	toTop := func() {
		graphsOf(m).top[key] = 0
		if list != nil {
			list.ScrollTo(0, s.Start)
		}
	}
	// The first page, and again from the first whenever the work tree's
	// HEAD moves.
	type at struct {
		repository, known bool
		head              string
	}
	ui.Watch(func() at {
		st := tree.Status.Get()
		return at{st.GetRepository(), st != nil, st.GetHead()}
	}, func(a, _ at) {
		if !a.repository || !a.known {
			return
		}
		switch cur := entry.Peek(); {
		case cur == nil || !cur.loaded && !cur.loading && cur.err == "":
			fetchFirst(a.head)
		case cur.head != a.head:
			toTop()
			fetchFirst(a.head)
		}
	})
	refresh := func() {
		tree.Refresh()
		refreshWTs()
		if st := tree.Status.Peek(); st.GetRepository() {
			toTop()
			fetchFirst(st.GetHead())
		}
	}
	worktrees := func() []*nodev1.Worktree { return wts.List.Get().GetWorktrees() }
	viewedHead := ui.NewMemo(func() string {
		for _, wt := range worktrees() {
			if worktree != "" && wt.GetPath() == worktree || worktree == "" && slices.Contains(wt.GetWorkspaces(), ws) {
				return wt.GetHead()
			}
		}
		return ""
	})
	byHead := ui.NewMemoFunc(func() map[string][]worktreeAt {
		byPath := worktreeSessions(worktrees(), infos(m, node))
		out := map[string][]worktreeAt{}
		for _, wt := range worktrees() {
			if wt.GetHead() != "" {
				out[wt.GetHead()] = append(out[wt.GetHead()], worktreeAt{wt, byPath[wt.GetPath()]})
			}
		}
		return out
	}, nil)
	selected := ui.NewMemo(func() string { return commitOf(ps.DiffScope(layout.WsKey(node, ws))) })
	isSelected := ui.NewSelector(selected)
	// Every row's lanes take the width of the widest, so the subjects line up.
	columns := ui.NewMemo(func() int {
		n := 1
		if e := entry.Get(); e != nil {
			for _, r := range e.rows {
				n = max(n, r.Columns)
			}
		}
		return n
	})
	open := func(sha string) {
		ps.SetDiffScope(layout.WsKey(node, ws), layout.DiffScope("commit:"+sha))
		ps.ShowGit(p.Scope, layout.GitChanges, nil)
	}

	type phase uint8
	const (
		outside phase = iota
		failed
		loading
		failedFirst
		noCommits
		shown
	)
	panes.Frame(p, layout.Diff, panes.FrameOptions{Tabs: tabs(p, layout.GitGraph), Actions: func() { panes.Button(icon.RefreshCw, "刷新提交图").OnClick(refresh) }}, func() {
		ui.DynamicOn(func() phase {
			st, e := tree.Status.Get(), entry.Get()
			switch {
			case st != nil && !st.GetRepository():
				return outside
			case tree.Error.Get() != "" && st == nil:
				return failed
			case e == nil || !e.loaded && e.loading:
				return loading
			case e.err != "" && len(e.commits) == 0:
				return failedFirst
			case len(e.commits) == 0:
				return noCommits
			}
			return shown
		}, func(ph phase) {
			switch ph {
			case outside:
				panes.Empty(icon.GitBranch, "当前目录不在 Git 仓库中", "", nil)
			case failed:
				panes.Empty(icon.GitBranch, tree.Error.Peek(), "重试", refresh)
			case loading:
				ui.Column().Style(centered).Children(func() { icon.Spinner(16, "加载中") })
			case failedFirst:
				panes.Empty(icon.GitBranch, entry.Peek().err, "重试", refresh)
			case noCommits:
				panes.Empty(icon.GitBranch, "暂无提交记录", "", nil)
			default:
				items := ui.NewMemoFunc(func() []graphItem {
					e := entry.Get()
					out := make([]graphItem, 0, len(e.commits)+1)
					for i := range e.commits {
						out = append(out, graphItem{i: i})
					}
					switch {
					case e.loading:
						out = append(out, graphItem{-1, loadingFoot})
					case e.err != "":
						out = append(out, graphItem{-1, errorFoot})
					case e.hasMore:
						out = append(out, graphItem{-1, moreFoot})
					}
					return out
				}, slices.Equal)
				list = ui.List(items, func(it graphItem) graphItem { return it }, func(it graphItem, _ ui.ListRow) {
					e := entry.Peek()
					switch it.foot {
					case loadingFoot:
						ui.Row().Style(footRow).Children(func() {
							icon.Spinner(14, "加载中")
							ui.Text("正在加载更多提交…")
						})
					case errorFoot:
						ui.Row().Style(footRow, s.TextColor(theme.DestructiveForeground)).Children(func() {
							ui.Text(e.err)
							ui.ButtonBase().Style(s.Underline(true), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text))).OnClick(fetchNext).Children(func() { ui.Text("重试") })
						})
					case moreFoot:
						ui.Row().Style(footRow).Children(func() {
							ui.ButtonBase().Style(moreButton).OnClick(fetchNext).Children(func() { ui.Text("加载更多") })
						})
					default:
						commit := e.commits[it.i]
						graphRow(commit, e.rows[it.i], e.remotes, graphRowOf{
							columns:  columns.Get,
							head:     func() bool { return isHead(commit, viewedHead.Get()) },
							selected: func() bool { return isSelected.Is(commit.GetSha()) },
							trees:    func() []worktreeAt { return byHead.Get()[commit.GetSha()] },
							open:     func() { open(commit.GetSha()) },
							session:  func(name string) { n.Go(nav.SessionOf(state.KeyOf(node, name))) },
							follow:   tree.Remotes,
							link:     func() (hosting.Link, bool) { return tree.CommitLink(commit.GetSha()) },
							openLink: func(l hosting.Link) { hosting.Open(c, l) },
							now:      c.Now(),
						})
					}
				}).RowHeight(rowHeight).NearEnd(nearEnd).EndReached(func(int) { fetchNext() }).Label("提交图").Style(s.Grow(1), s.MinHeight(0), floatRoom(p, 0))
				if top := graphsOf(m).top[key]; top > 0 {
					c.Post(func() { list.ScrollTo(top, s.Start) })
				}
				l := list
				ui.OnCleanup(func() {
					first, _ := l.Visible()
					graphsOf(m).top[key] = first
				})
			}
		})
		back(p)
	})
}

// graphsOf is the window's graphs.
func graphsOf(m *state.App) *graphs {
	graphsMu.Lock()
	defer graphsMu.Unlock()
	return allGraph[m]
}

func clone(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// add lays out commits after those the graph holds, each once.
func (gr *graph) add(commits []*nodev1.Commit) {
	var fresh []*nodev1.Commit
	for _, c := range commits {
		if !gr.seen[c.GetSha()] {
			gr.seen[c.GetSha()] = true
			fresh = append(fresh, c)
		}
	}
	in := make([]git.GraphCommit, len(fresh))
	for i, c := range fresh {
		in[i] = git.GraphCommit{SHA: c.GetSha(), Parents: c.GetParents()}
	}
	var prev *git.GraphState
	if len(gr.rows) > 0 {
		prev = &gr.state
	}
	l := git.LayoutCommits(in, prev)
	gr.commits, gr.rows, gr.state = append(gr.commits, fresh...), append(gr.rows, l.Rows...), l.State
}

// isHead reports whether a commit is the HEAD of the work tree shown: as
// its work tree says, else as its refs do.
func isHead(c *nodev1.Commit, viewedHead string) bool {
	if viewedHead != "" {
		return c.GetSha() == viewedHead
	}
	return slices.ContainsFunc(c.GetRefs(), func(r string) bool { return r == "HEAD" || strings.HasPrefix(r, "HEAD -> ") })
}

// graphRowOf is what a commit's row shows besides the commit, and does.
type graphRowOf struct {
	columns        func() int
	head, selected func() bool
	trees          func() []worktreeAt
	open           func()
	session        func(name string)
	// link is the commit's page on the platform that hosts the repository,
	// false when there is none, which a binding follows through follow;
	// openLink opens it.
	follow   func()
	link     func() (hosting.Link, bool)
	openLink func(hosting.Link)
	now      time.Time
}

// graphRow is a commit (CommitRow): its lanes, the work trees at it, its
// refs, subject, sha, author and time.
func graphRow(c *nodev1.Commit, r git.GraphRow, remotes map[string]bool, o graphRowOf) {
	el := ui.Row().Style(graphRowBox, s.When(o.selected, commitOn)).Role(ui.RoleButton).Label(c.GetSubject()).Focusable().OnClick(o.open).
		OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
				o.open()
				return true
			}
			return false
		})
	el.Children(func() {
		// The commit's page on its platform, while there is one.
		ui.Show(func() bool { o.follow(); _, ok := o.link(); return ok }, func() {
			menu.Context(el, 208, func(m *ui.MenuParts) {
				link, _ := o.link()
				menu.Web.Item(m, icon.ExternalLink, hosting.CommitWords(link)).OnClick(func() { o.openLink(link) })
			})
		})
		var lanes ui.Element
		lanes = ui.Box().Style(noShrink, s.Height(rowHeight), s.Width(func() s.Length { return s.Px(float32((o.columns()-1)*laneWidth + lanePad*2)) })).
			Draw(func(p *ui.Painter, box ui.Rect) { drawLanes(p, box, r, o.head()) })
		ui.Watch(o.head, func(bool, bool) { lanes.Repaint() })
		ui.For(o.trees, func(t worktreeAt) string { return t.wt.GetPath() }, func(t worktreeAt) {
			ui.Row().Style(treeChip).Tooltip(t.wt.GetPath()).Children(func() {
				icon.Of(icon.GitFork, 10).Style(muted, noShrink)
				ui.Text(cmp.Or(t.wt.GetBranch(), "游离 HEAD")).Style(oneLine, s.MaxWidth(112))
				if n := t.wt.GetChangedFiles(); n > 0 {
					ui.Box().Style(dirtyDot).Tooltip(fmt.Sprintf("%d 个未提交文件", n))
				}
				for _, se := range t.sessions {
					ui.Row().Style(sessionChip).Role(ui.RoleButton).Label(cmp.Or(se.GetTitle(), se.GetName())).Tooltip(cmp.Or(se.GetTitle(), strings.TrimPrefix(se.GetName(), "sessions/"))).
						OnClick(func() { o.session(se.GetName()) }).Children(func() {
						icon.Agent(se.GetAgent(), 12)
						if st := sidebar.StatusOf(se); st != 0 {
							sidebar.Dot(st)
						}
					})
				}
			})
		})
		for _, raw := range c.GetRefs() {
			kind, label := parseRef(raw, remotes)
			ui.Row().Style(refBox, refLooks[kind]).Children(func() {
				if kind == tagRef {
					icon.Of(icon.Tag, 10).Style(noShrink)
				}
				ui.Text(label).Style(oneLine)
			})
		}
		ui.Text(c.GetSubject()).Style(subjectText).Tooltip(c.GetSubject())
		ui.Text(c.GetShortSha()).Style(smallMuted, theme.Mono, tnum)
		ui.Text(c.GetAuthor()).Style(smallMuted, s.MaxWidth(80), s.SingleLine(true), s.MinWidth(0)).Tooltip(c.GetAuthor())
		if c.GetTime() != nil {
			ui.Text(format.RelativeTime(c.GetTime().AsTime(), o.now)).Style(smallMuted, tnum)
		}
	})
}

// drawLanes draws a row's lanes: the lines passing by, those into and out
// of its node, and the node, ringed when it is HEAD.
func drawLanes(p *ui.Painter, box ui.Rect, r git.GraphRow, head bool) {
	// stroke is the web's strokeWidth of the lanes.
	const stroke = 1.75
	xOf := func(col int) float32 { return box.X + lanePad + float32(col*laneWidth) }
	color := func(slot int) s.Color { return s.Hex(git.LaneColor(slot)) }
	top, bottom, cy := box.Y, box.Y+rowHeight, box.Y+rowHeight/2
	half := float32(rowHeight / 2)
	x := xOf(r.Col)
	for _, l := range r.PassThrough {
		p.Line(xOf(l.Col), top, xOf(l.Col), bottom, stroke, color(l.Color))
	}
	for _, e := range r.Incoming {
		if e.Col == r.Col {
			p.Line(x, top, x, cy, stroke, color(e.Color))
			continue
		}
		x1 := xOf(e.Col)
		p.StrokePath((&ui.Path{}).MoveTo(x1, top).CubeTo(x1, top+half*0.65, x, top+half*0.35, x, cy), stroke, color(e.Color))
	}
	for _, e := range r.Outgoing {
		if e.Col == r.Col {
			p.Line(x, cy, x, bottom, stroke, color(e.Color))
			continue
		}
		x2 := xOf(e.Col)
		p.StrokePath((&ui.Path{}).MoveTo(x, cy).CubeTo(x, cy+half*0.65, x2, cy+half*0.35, x2, bottom), stroke, color(e.Color))
	}
	node := color(r.Color)
	if head {
		p.FillPath((&ui.Path{}).Circle(x, cy, 6), s.Palette.Background)
		p.StrokePath((&ui.Path{}).Circle(x, cy, 6), stroke, node)
		p.FillPath((&ui.Path{}).Circle(x, cy, 3), node)
		return
	}
	p.FillPath((&ui.Path{}).Circle(x, cy, 3.5), node)
	p.StrokePath((&ui.Path{}).Circle(x, cy, 3.5), 1.25, s.Palette.Background)
}
