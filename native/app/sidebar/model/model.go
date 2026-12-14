// Package model decides which sessions the sidebar lists, where and in what
// order: the logic of the web page's components/sidebar/model.ts, view.ts and
// archiveUndo.ts, without the views.
//
// Build is a pure function of an Input, a plain snapshot of the model, so it
// needs no window. A view makes the snapshot in a memo (Snapshot reads the
// signals of the nodes and their sessions, so the memo follows them) and binds
// the rows to what Build returned. The result holds the model's pointers
// (*state.Node, *state.Session, *state.Terminal) and the workspaces' protos,
// which are replaced whole: a row keys on its pointer and binds the Info
// signal of its own session for what it shows, so a change in one session
// that moves nothing in the lists touches only its row. Placed.Info is the
// session as the snapshot saw it, for the model's own decisions; rows must not
// read it.
//
// Differences from the page's lists, all from Go's types: a session is named
// by state.SessionKey, not by the "nodeId/sessions/id" string; the machines
// are one slice in display order, not a record and an order; and no setting
// or view state is read here, the caller passes them (Input.Sort and the
// like, from native/app/settings, and ViewState, from View).
package model

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// RemovedWorkspace is the key, in place of a workspace name, of the
	// synthetic folder holding the sessions whose workspace was deleted.
	RemovedWorkspace = "__removed__"
	removedTitle     = "已移除的工作区"
	// day is a day in milliseconds; the page counts "7 days ago" as seven of
	// these before local midnight, not as seven calendar days.
	day = 86_400_000
	// Shown keeps the first six roots before any important exceptions.
	Shown = 6
	// MaxTreeDepth is the deepest indent of a delegated child; deeper
	// descendants still show, at this indent. It is the page's MAX_TREE_DEPTH.
	MaxTreeDepth = 3
	// maxCycleWalk bounds the walk up the parent links that looks for a cycle,
	// as the page's does.
	maxCycleWalk = 64
)

// StatusCat is the sidebar's status buckets, for its filter and its status
// grouping.
type StatusCat string

const (
	// Attn waits on the person or failed.
	Attn StatusCat = "attn"
	// Working runs, or waits on a running parent that handles it.
	Working StatusCat = "working"
	// Unread finished unseen.
	Unread StatusCat = "unread"
	// Idle is the rest.
	Idle StatusCat = "idle"
)

var statusGroups = []struct {
	id    StatusCat
	label string
}{{Attn, "需要处理"}, {Working, "工作中"}, {Unread, "未读"}, {Idle, "空闲"}}

// AggregateStatus is the highest-priority status of a collapsed folder's
// header: attention, then working, then unseen.
type AggregateStatus uint8

const (
	AggNone AggregateStatus = iota
	AggAttention
	AggWorking
	AggUnseen
	// AggFailed marks a failed descendant on a collapsed session.
	AggFailed
)

// Placed is a session with the machine it lives on, which its key names.
type Placed struct {
	S    *state.Session
	Info *nodev1.Session
}

// TerminalData is a terminal as the snapshot saw it.
type TerminalData struct {
	T    *state.Terminal
	Info *nodev1.Terminal
}

// NodeData is one machine as the snapshot saw it.
type NodeData struct {
	Node       *state.Node
	Info       *hubv1.Node
	Workspaces []*nodev1.Workspace
	Sessions   []Placed
	Terminals  []TerminalData
}

func (n NodeData) id() string { return n.Node.ID }

// Input is everything Build decides by.
type Input struct {
	// Nodes in display order.
	Nodes        []NodeData
	Sort         settings.SessionSort
	Group        settings.SidebarGroup
	HideChildren bool
	ChildLimit   int // Ordinary children per parent, zero for all.
	View         ViewState
	// Focused is the session the window shows; the zero key for none.
	Focused  state.SessionKey
	IsUnread func(Placed) bool
	Now      time.Time
}

// FolderSection is a workspace folder, or the synthetic folder of removed
// workspaces.
type FolderSection struct {
	Key  string
	Node *state.Node
	// Workspace is nil for the synthetic "已移除的工作区" folder holding
	// archived sessions whose workspace was deleted.
	Workspace *nodev1.Workspace
	Title     string
	// NodeSuffix is set in workspace grouping when another listed machine has
	// a workspace of the same title: the machine's title. Empty for none.
	NodeSuffix  string
	Folded      bool
	More        bool
	Terminals   []*state.Terminal
	Roots       []TreeNode
	HiddenCount int
	TotalCount  int
	// FocusedRow is the focused session as a standalone depth-0 row while the
	// folder is folded; nil for none.
	FocusedRow *TreeNode
	Aggregate  AggregateStatus
}

// MachineSection is a machine with its workspace folders.
type MachineSection struct {
	Node          *state.Node
	Folded        bool
	Folders       []FolderSection
	HasWorkspaces bool
	Aggregate     AggregateStatus
}

// SessionGroup is a labelled segment of session trees, for the time and
// status groupings.
type SessionGroup struct {
	ID          string
	Key         string
	Label       string
	Folded      bool
	More        bool
	Roots       []TreeNode
	HiddenCount int
	TotalCount  int
}

// Body is the list under the pinned shelf; Group says which of the fields is
// filled: Machines for machine, Folders for workspace, Groups for time and
// status.
type Body struct {
	Group    settings.SidebarGroup
	Machines []MachineSection
	Folders  []FolderSection
	Groups   []SessionGroup
}

// Empty reports that the body lists nothing.
func (b Body) Empty() bool { return len(b.Machines)+len(b.Folders)+len(b.Groups) == 0 }

// Model is the whole sidebar.
type Model struct {
	Shut   bool
	Pinned []TreeNode
	Body   Body
}

// ChildStats are counts over every descendant, however deep.
type ChildStats struct{ Total, Running, Waiting, Failed, Unread int }

// Priority is the dot for descendants hidden behind a session.
func (st ChildStats) Priority() AggregateStatus {
	switch {
	case st.Waiting > 0:
		return AggAttention
	case st.Failed > 0:
		return AggFailed
	case st.Running > 0:
		return AggWorking
	case st.Unread > 0:
		return AggUnseen
	}
	return AggNone
}

// TreeNode is a session as the sidebar lists it, with the delegated children
// it shows.
type TreeNode struct {
	Placed Placed
	// Children are its listed children, in order; none when child sessions
	// are hidden or the list is flat.
	Children    []TreeNode
	HiddenCount int
	// Paged keeps the collapse action after the last page.
	Paged bool
	Stats ChildStats
	// Open says the children show under it.
	Open bool
}

// DelegationIndex links parents to the children delegated from them.
type DelegationIndex struct {
	// ChildrenByParent are the children by their parent's key, sorted.
	ChildrenByParent map[state.SessionKey][]Placed
	// Nested are the unpinned sessions nested under an existing listed parent.
	Nested    map[state.SessionKey]bool
	focusPath map[state.SessionKey]bool
}

// Snapshot reads the model's signals, as the Get of each: call it in a memo.
func Snapshot(nodes []*state.Node) []NodeData {
	out := make([]NodeData, len(nodes))
	for i, n := range nodes {
		d := NodeData{Node: n, Info: n.Info.Get(), Workspaces: n.Workspaces.Get()}
		for _, s := range n.Sessions.Get() {
			d.Sessions = append(d.Sessions, Placed{s, s.Info.Get()})
		}
		for _, t := range n.Terminals.Get() {
			d.Terminals = append(d.Terminals, TerminalData{t, t.Info.Get()})
		}
		out[i] = d
	}
	return out
}

func ms(t *timestamppb.Timestamp) int64 {
	return t.GetSeconds()*1000 + int64(math.Round(float64(t.GetNanos())/1e6))
}

// Side conversations belong to their host's history, including in archive view.
func Listed(info *nodev1.Session) bool {
	return info.GetSideSessionOf() == "" && info.GetArchiveTime() == nil
}

func timeOf(info *nodev1.Session, sort settings.SessionSort) int64 {
	if sort == settings.SortPrompt {
		return ms(cmp.Or(info.GetLastPromptTime(), info.GetCreateTime()))
	}
	if sort == settings.SortCreated {
		return ms(info.GetCreateTime())
	}
	return ms(info.GetUpdateTime())
}

// SortSessions sorts newest first, by last activity or by creation, in place.
func SortSessions(list []*nodev1.Session, sort settings.SessionSort) []*nodev1.Session {
	slices.SortStableFunc(list, func(a, b *nodev1.Session) int { return cmp.Compare(timeOf(b, sort), timeOf(a, sort)) })
	return list
}

// WorkspaceSessions are the workspace's listed sessions, the most recently
// active first; delegated children stay out.
func WorkspaceSessions(sessions []*state.Session, workspace string) []*state.Session {
	var infos []*nodev1.Session
	by := map[*nodev1.Session]*state.Session{}
	for _, se := range sessions {
		if i := se.Info.Peek(); Listed(i) && i.GetWorkspace() == workspace && i.GetParent() == nil {
			infos = append(infos, i)
			by[i] = se
		}
	}
	var out []*state.Session
	for _, i := range SortSessions(infos, settings.SortActivity) {
		out = append(out, by[i])
	}
	return out
}

// SortPlaced is SortSessions of placed sessions.
func SortPlaced(list []Placed, sort settings.SessionSort) []Placed {
	slices.SortStableFunc(list, func(a, b Placed) int { return cmp.Compare(timeOf(b.Info, sort), timeOf(a.Info, sort)) })
	return list
}

// SortedWorkspaces returns the workspaces oldest first.
func SortedWorkspaces(list []*nodev1.Workspace) []*nodev1.Workspace {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b *nodev1.Workspace) int { return cmp.Compare(ms(a.GetCreateTime()), ms(b.GetCreateTime())) })
	return out
}

// AllSessions returns every listed session of every machine, in machine order.
func AllSessions(nodes []NodeData) []Placed {
	var out []Placed
	for _, n := range nodes {
		for _, p := range n.Sessions {
			if Listed(p.Info) {
				out = append(out, p)
			}
		}
	}
	return out
}

// GroupByWorkspace groups sessions or terminals by workspace, keeping their
// order.
func GroupByWorkspace[T any](list []T, workspace func(T) string) map[string][]T {
	groups := map[string][]T{}
	for _, x := range list {
		groups[workspace(x)] = append(groups[workspace(x)], x)
	}
	return groups
}

// SplitCandidates returns every listed session not already open in the split
// tree, most recently active first.
func SplitCandidates(nodes []NodeData, open map[state.SessionKey]bool) []Placed {
	var out []Placed
	for _, p := range AllSessions(nodes) {
		if !open[p.S.Key] {
			out = append(out, p)
		}
	}
	return SortPlaced(out, settings.SortActivity)
}

// ByKey indexes the sessions of every machine, archived ones too.
func ByKey(nodes []NodeData) map[state.SessionKey]Placed {
	out := map[state.SessionKey]Placed{}
	for _, n := range nodes {
		for _, p := range n.Sessions {
			out[p.S.Key] = p
		}
	}
	return out
}

// parentKey is the key of the session a session was delegated from.
func parentKey(p Placed) (key state.SessionKey, ok bool) {
	par := p.Info.GetParent()
	if par.GetSession() == "" {
		return key, false
	}
	node := par.GetNodeId()
	if node == "" {
		node = p.S.Key.Node
	}
	return state.KeyOf(node, par.GetSession()), true
}

// StatusOf returns a session's status bucket: Attn waits on the person or
// failed, Working runs or waits on a running parent that handles it, Unread
// finished unseen, Idle the rest. all is ByKey of every machine.
func StatusOf(p Placed, all map[state.SessionKey]Placed, isUnread func(Placed) bool) StatusCat {
	if p.Info.GetAttention() {
		if pk, ok := parentKey(p); ok && all[pk].Info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
			return Working
		}
		return Attn
	}
	switch p.Info.GetState() {
	case nodev1.SessionState_SESSION_STATE_RUNNING:
		return Working
	case nodev1.SessionState_SESSION_STATE_FAILED:
		return Attn
	}
	if isUnread(p) {
		return Unread
	}
	return Idle
}

// important keeps a whole branch reachable when a session in it needs attention.
func (index DelegationIndex) important(t TreeNode, isUnread func(Placed) bool) bool {
	p := t.Placed
	return index.focusPath[p.S.Key] || t.Stats.Priority() != AggNone ||
		p.Info.GetAttention() || p.Info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING ||
		p.Info.GetState() == nodev1.SessionState_SESSION_STATE_FAILED || isUnread(p)
}

// TreeOf returns the tree under a session: children open on their own while
// any descendant runs or waits, until opened or shut by hand. flat lists it
// alone.
func TreeOf(p Placed, index DelegationIndex, in Input, flat bool) TreeNode {
	key := p.S.Key
	t := TreeNode{Placed: p, Stats: SubtreeStats(key, index, in.IsUnread)}
	if flat {
		return t
	}
	extra := in.View.ExtraChildren[key]
	ordinary := 0
	for _, c := range index.ChildrenByParent[key] {
		child := TreeOf(c, index, in, false)
		if in.ChildLimit > 0 && !index.important(child, in.IsUnread) {
			ordinary++
			if ordinary > in.ChildLimit+extra {
				t.HiddenCount++
				continue
			}
		}
		t.Children = append(t.Children, child)
	}
	t.Paged = ordinary > in.ChildLimit
	open, set := in.View.ExpandedParents[key]
	if !set {
		open = t.Stats.Running > 0 || t.Stats.Waiting > 0 || (index.focusPath[key] && key != in.Focused)
	}
	t.Open = len(t.Children) > 0 && open
	return t
}

// BuildDelegationIndex indexes parent → child delegation links across all
// nodes, same-node and cross-node alike. Pinned children lift to the top-level
// shelf rather than staying buried in a collapsed tree.
func BuildDelegationIndex(nodes []NodeData) DelegationIndex {
	all := AllSessions(nodes)
	byKey := map[state.SessionKey]Placed{}
	for _, p := range all {
		byKey[p.S.Key] = p
	}
	index := DelegationIndex{ChildrenByParent: map[state.SessionKey][]Placed{}, Nested: map[state.SessionKey]bool{}}
	for _, p := range all {
		if p.Info.GetPinned() {
			continue
		}
		pk, ok := parentKey(p)
		if !ok {
			continue
		}
		if _, listed := byKey[pk]; pk == p.S.Key || !listed {
			continue
		}
		if wouldCycle(p.S.Key, pk, byKey) {
			continue
		}
		index.ChildrenByParent[pk] = append(index.ChildrenByParent[pk], p)
		index.Nested[p.S.Key] = true
	}
	for _, list := range index.ChildrenByParent {
		SortPlaced(list, settings.SortCreated)
	}
	return index
}

// wouldCycle guards against cyclic parent pointers.
func wouldCycle(child, startParent state.SessionKey, byKey map[state.SessionKey]Placed) bool {
	cur, ok := startParent, true
	for i := 0; i < maxCycleWalk && ok; i++ {
		if cur == child {
			return true
		}
		placed, found := byKey[cur]
		if !found {
			return false
		}
		cur, ok = parentKey(placed)
	}
	return false
}

// SubtreeStats counts sessions by status across the
// whole descendant subtree, however deep.
func SubtreeStats(parent state.SessionKey, index DelegationIndex, isUnread func(Placed) bool) ChildStats {
	var st ChildStats
	for _, k := range index.ChildrenByParent[parent] {
		st.Total++
		switch {
		case k.Info.GetAttention():
			st.Waiting++
		case k.Info.GetState() == nodev1.SessionState_SESSION_STATE_FAILED:
			st.Failed++
		case k.Info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING:
			st.Running++
		case isUnread(k):
			st.Unread++
		}
		sub := SubtreeStats(k.S.Key, index, isUnread)
		st.Failed += sub.Failed
		st.Unread += sub.Unread
		st.Total += sub.Total
		st.Running += sub.Running
		st.Waiting += sub.Waiting
	}
	return st
}

// Aggregate returns the highest-priority status of a collapsed folder header:
// attention > working > unseen.
func Aggregate(sessions []Placed, isUnread func(Placed) bool) AggregateStatus {
	best := AggNone
	for _, p := range sessions {
		if p.Info.GetAttention() {
			return AggAttention
		}
		if p.Info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
			best = AggWorking
		} else if best == AggNone && isUnread(p) {
			best = AggUnseen
		}
	}
	return best
}

// CollectSubtree returns the top-level sessions together with all delegated
// descendants beneath them.
func CollectSubtree(roots []Placed, delegation DelegationIndex) []Placed {
	var out []Placed
	var walk func(Placed)
	walk = func(p Placed) {
		out = append(out, p)
		for _, c := range delegation.ChildrenByParent[p.S.Key] {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

func walkTrees(trees []TreeNode, out *[]Placed) {
	for _, t := range trees {
		*out = append(*out, t.Placed)
		if t.Open {
			walkTrees(t.Children, out)
		}
	}
}

func walkFolders(folders []FolderSection, out *[]Placed) {
	for _, f := range folders {
		if !f.Folded {
			walkTrees(f.Roots, out)
		} else if f.FocusedRow != nil {
			*out = append(*out, f.FocusedRow.Placed)
		}
	}
}

// Order returns the sessions as the sidebar shows them top to bottom, each
// once: the pre-order flattening of Build, for the previous and next session
// commands.
func Order(in Input) []Placed {
	m := Build(in)
	if m.Shut {
		return nil
	}
	var out []Placed
	walkTrees(m.Pinned, &out)
	switch m.Body.Group {
	case settings.GroupMachine:
		for _, mc := range m.Body.Machines {
			if !mc.Folded {
				walkFolders(mc.Folders, &out)
			}
		}
	case settings.GroupWorkspace:
		walkFolders(m.Body.Folders, &out)
	default:
		for _, g := range m.Body.Groups {
			if !g.Folded {
				walkTrees(g.Roots, &out)
			}
		}
	}
	return out
}

// Build builds the complete sidebar: the pinned trees plus the sections of
// the active grouping.
func Build(in Input) Model {
	view := in.View
	hiddenNodes, hiddenStatuses, hiddenAgents := view.HiddenNodes, view.HiddenStatuses, view.HiddenAgents
	narrowing := len(hiddenStatuses) > 0 || len(hiddenAgents) > 0
	var visible []NodeData
	for _, n := range in.Nodes {
		if !slices.Contains(hiddenNodes, n.id()) {
			visible = append(visible, n)
		}
	}
	delegation := BuildDelegationIndex(visible)
	all := ByKey(in.Nodes)
	delegation.focusPath = map[state.SessionKey]bool{in.Focused: true}
	for k := in.Focused; delegation.Nested[k]; {
		k, _ = parentKey(all[k])
		delegation.focusPath[k] = true
	}
	byID := map[string]NodeData{}
	for _, n := range in.Nodes {
		byID[n.id()] = n
	}

	passes := func(p Placed) bool {
		if p.Info.GetSideSessionOf() != "" || !view.ShowArchived && p.Info.GetArchiveTime() != nil {
			return false
		}
		if slices.Contains(hiddenAgents, p.Info.GetAgent()) {
			return false
		}
		status := StatusOf(p, all, in.IsUnread)
		if in.HideChildren && delegation.Nested[p.S.Key] && !(in.Group == settings.GroupStatus && status == Attn) {
			return false
		}
		return !slices.Contains(hiddenStatuses, status)
	}

	var allPassing []Placed
	for _, n := range visible {
		for _, p := range n.Sessions {
			if passes(p) {
				allPassing = append(allPassing, p)
			}
		}
	}

	flat := narrowing || in.HideChildren || in.Group == settings.GroupStatus
	makeTree := func(p Placed) TreeNode { return TreeOf(p, delegation, in, flat) }
	treesOf := func(list []Placed, more bool) []TreeNode {
		var out []TreeNode
		for i, p := range list {
			tree := makeTree(p)
			if more || i < Shown || delegation.important(tree, in.IsUnread) {
				out = append(out, tree)
			}
		}
		return out
	}
	var pinned, unpinned []Placed
	for _, p := range allPassing {
		if p.Info.GetPinned() {
			pinned = append(pinned, p)
		} else {
			unpinned = append(unpinned, p)
		}
	}
	view.Order.apply(SortPlaced(pinned, in.Sort))
	pinnedTrees := treesOf(pinned, true)

	type nodeFolders struct {
		folders       []FolderSection
		all           []Placed
		hasWorkspaces bool
	}
	foldersOf := func(n NodeData) nodeFolders {
		online := n.Info.GetState() == hubv1.NodeState_NODE_STATE_ONLINE
		workspaces := SortedWorkspaces(n.Workspaces)
		known := map[string]bool{}
		for _, w := range n.Workspaces {
			known[w.GetName()] = true
		}
		byWs := map[string][]Placed{}
		var removed []Placed
		for _, p := range unpinned {
			if p.S.Key.Node != n.id() || !flat && delegation.Nested[p.S.Key] {
				continue
			}
			if ws := p.Info.GetWorkspace(); known[ws] {
				byWs[ws] = append(byWs[ws], p)
			} else {
				removed = append(removed, p)
			}
		}
		termsByWs := map[string][]*state.Terminal{}
		if !narrowing {
			var terms []TerminalData
			for _, t := range n.Terminals {
				if !t.Info.GetDocked() {
					terms = append(terms, t)
				}
			}
			slices.SortStableFunc(terms, func(a, b TerminalData) int {
				return cmp.Compare(ms(a.Info.GetCreateTime()), ms(b.Info.GetCreateTime()))
			})
			for ws, list := range GroupByWorkspace(terms, func(t TerminalData) string { return t.Info.GetWorkspace() }) {
				for _, t := range list {
					termsByWs[ws] = append(termsByWs[ws], t.T)
				}
			}
		}

		var allPlaced []Placed
		makeFolder := func(wsKey, title string, list []Placed, workspace *nodev1.Workspace) FolderSection {
			sorted := SortPlaced(list, in.Sort)
			view.Order.apply(sorted)
			key := FolderKey(n.id(), wsKey)
			folded, more := view.Folded[key], view.More[key]
			shown := treesOf(sorted, more)
			allInFolder := sorted
			if !flat {
				allInFolder = CollectSubtree(sorted, delegation)
			}
			allPlaced = append(allPlaced, allInFolder...)
			f := FolderSection{
				Key: key, Node: n.Node, Workspace: workspace, Title: title, Folded: folded, More: more,
				Roots: shown, HiddenCount: len(sorted) - len(shown), TotalCount: len(sorted),
			}
			if workspace != nil {
				f.Terminals = termsByWs[workspace.GetName()]
			}
			if folded && in.Focused != (state.SessionKey{}) {
				if i := slices.IndexFunc(allInFolder, func(p Placed) bool { return p.S.Key == in.Focused }); i >= 0 {
					focused := TreeOf(allInFolder[i], delegation, in, true)
					f.FocusedRow = &focused
				}
			}
			if folded && online {
				f.Aggregate = Aggregate(listedOf(allInFolder), in.IsUnread)
			}
			return f
		}

		var folders []FolderSection
		for _, ws := range workspaces {
			folders = append(folders, makeFolder(ws.GetName(), ws.GetTitle(), byWs[ws.GetName()], ws))
		}
		if len(removed) > 0 {
			folders = append(folders, makeFolder(RemovedWorkspace, removedTitle, removed, nil))
		}
		return nodeFolders{folders, allPlaced, len(workspaces) > 0}
	}
	nonEmpty := func(folders []FolderSection) []FolderSection {
		if !narrowing {
			return folders
		}
		return slices.DeleteFunc(slices.Clone(folders), func(f FolderSection) bool { return f.TotalCount == 0 })
	}

	switch in.Group {
	case settings.GroupMachine:
		var machines []MachineSection
		for _, n := range visible {
			folded := view.NodeFolded[n.id()]
			nf := foldersOf(n)
			m := MachineSection{Node: n.Node, Folded: folded, Folders: nonEmpty(nf.folders), HasWorkspaces: nf.hasWorkspaces}
			if folded && n.Info.GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				m.Aggregate = Aggregate(listedOf(nf.all), in.IsUnread)
			}
			machines = append(machines, m)
		}
		return Model{view.ListShut, pinnedTrees, Body{Group: in.Group, Machines: machines}}

	case settings.GroupWorkspace:
		var folders []FolderSection
		titleNodes := map[string]map[string]bool{}
		for _, n := range visible {
			for _, f := range foldersOf(n).folders {
				folders = append(folders, f)
				if titleNodes[f.Title] == nil {
					titleNodes[f.Title] = map[string]bool{}
				}
				titleNodes[f.Title][n.id()] = true
			}
		}
		for i, f := range folders {
			if len(titleNodes[f.Title]) > 1 {
				folders[i].NodeSuffix = byID[f.Node.ID].Info.GetTitle()
			}
		}
		return Model{view.ListShut, pinnedTrees, Body{Group: in.Group, Folders: nonEmpty(folders)}}
	}

	prefix := string(in.Group)
	makeGroup := func(id, label string, list []Placed, defaultFolded bool) SessionGroup {
		key := prefix + "/" + id
		folded, set := view.Folded[key]
		if !set {
			folded = defaultFolded
		}
		more := view.More[key]
		sorted := SortPlaced(list, in.Sort)
		view.Order.apply(sorted)
		shown := treesOf(sorted, more)
		return SessionGroup{ID: id, Key: key, Label: label, Folded: folded, More: more, Roots: shown, HiddenCount: len(sorted) - len(shown), TotalCount: len(sorted)}
	}
	nonEmptyGroups := func(groups ...SessionGroup) []SessionGroup {
		return slices.DeleteFunc(groups, func(g SessionGroup) bool { return g.TotalCount == 0 })
	}

	if in.Group == settings.GroupTime {
		todayStart := time.Date(in.Now.Year(), in.Now.Month(), in.Now.Day(), 0, 0, 0, 0, in.Now.Location()).UnixMilli()
		weekStart := todayStart - 7*day
		var today, week, older []Placed
		for _, p := range unpinned {
			if flat || !delegation.Nested[p.S.Key] {
				t := ms(p.Info.GetUpdateTime())
				if held, ok := view.Order[p.S.Key]; ok {
					t = held.activity
				}
				switch {
				case t >= todayStart:
					today = append(today, p)
				case t >= weekStart:
					week = append(week, p)
				default:
					older = append(older, p)
				}
			}
		}
		groups := nonEmptyGroups(makeGroup("today", "今天", today, false), makeGroup("week", "最近 7 天", week, false), makeGroup("older", "更早", older, false))
		return Model{view.ListShut, pinnedTrees, Body{Group: in.Group, Groups: groups}}
	}

	buckets := map[StatusCat][]Placed{}
	for _, p := range unpinned {
		c := StatusOf(p, all, in.IsUnread)
		if held, ok := view.Order[p.S.Key]; ok {
			c = held.status
		}
		buckets[c] = append(buckets[c], p)
	}
	var groups []SessionGroup
	for _, g := range statusGroups {
		groups = append(groups, makeGroup(string(g.id), g.label, buckets[g.id], g.id == Idle))
	}
	return Model{view.ListShut, pinnedTrees, Body{Group: in.Group, Groups: nonEmptyGroups(groups...)}}
}

func listedOf(list []Placed) []Placed {
	return slices.DeleteFunc(slices.Clone(list), func(p Placed) bool { return !Listed(p.Info) })
}
