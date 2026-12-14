package model

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	running = nodev1.SessionState_SESSION_STATE_RUNNING
	failed  = nodev1.SessionState_SESSION_STATE_FAILED
)

func at(ms int64) *timestamppb.Timestamp { return timestamppb.New(time.UnixMilli(ms)) }

type sessionOpt func(*nodev1.Session)

func session(node, id, workspace string, updated int64, opts ...sessionOpt) Placed {
	info := &nodev1.Session{
		Name: "sessions/" + id, Title: id, Workspace: workspace, State: nodev1.SessionState_SESSION_STATE_IDLE,
		CreateTime: at(100 - updated), UpdateTime: at(updated),
	}
	for _, o := range opts {
		o(info)
	}
	return Placed{state.NewSession(state.KeyOf(node, info.Name), info), info}
}

func withState(s nodev1.SessionState) sessionOpt { return func(i *nodev1.Session) { i.State = s } }
func pinned(i *nodev1.Session)                   { i.Pinned = true }
func attention(i *nodev1.Session)                { i.Attention = true }
func archive(i *nodev1.Session)                  { i.ArchiveTime = at(1) }
func parent(node, id string, hops int32) sessionOpt {
	return func(i *nodev1.Session) {
		i.Parent = &nodev1.SessionParent{NodeId: node, Session: "sessions/" + id, HopCount: hops}
	}
}

func node(id string, workspaces []string, sessions ...Placed) NodeData {
	info := &hubv1.Node{Name: "nodes/" + id, Title: id}
	d := NodeData{Node: state.NewNode(id, info), Info: info, Sessions: sessions}
	for i, w := range workspaces {
		d.Workspaces = append(d.Workspaces, &nodev1.Workspace{Name: w, Title: w[len("workspaces/"):], CreateTime: at(int64(i))})
	}
	return d
}

func key(node, id string) state.SessionKey { return state.KeyOf(node, "sessions/"+id) }

func ids[T any](list []T, name func(T) string) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = name(x)
	}
	return out
}

func placedIDs(list []Placed) []string {
	return ids(list, func(p Placed) string { return p.Info.GetName()[len("sessions/"):] })
}

func treeIDs(list []TreeNode) []string {
	return ids(list, func(t TreeNode) string { return t.Placed.Info.GetName()[len("sessions/"):] })
}

func neverUnread(Placed) bool { return false }

func input(nodes ...NodeData) Input {
	return Input{Nodes: nodes, Sort: settings.SortActivity, Group: settings.GroupMachine, IsUnread: neverUnread}
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func fixture() []NodeData {
	return []NodeData{
		node("a", []string{"workspaces/w1", "workspaces/w2"},
			session("a", "old", "workspaces/w1", 1),
			session("a", "new", "workspaces/w1", 9),
			session("a", "pin", "workspaces/w2", 5, pinned),
			session("a", "gone", "workspaces/w2", 7, archive),
			session("a", "busy", "workspaces/w2", 3, withState(running))),
		node("b", []string{"workspaces/w1"},
			session("b", "ask", "workspaces/w1", 4, attention, pinned),
			session("b", "wait", "workspaces/w1", 2, attention)),
	}
}

func TestWalksTheSidebarTopToBottomEachSessionOnce(t *testing.T) {
	equal(t, placedIDs(Order(input(fixture()...))), []string{"pin", "ask", "new", "old", "busy", "wait"})
}

func TestSideChatsStayInHostHistory(t *testing.T) {
	const ws = "workspaces/w"
	side := func(i *nodev1.Session) { i.SideSessionOf = "sessions/host" }
	in := input(node("a", []string{ws}, session("a", "host", ws, 1, withState(running)),
		session("a", "side", ws, 3, side, pinned, attention), session("a", "old", ws, 2, side, archive)))
	in.View.ShowArchived = true
	for _, group := range []settings.SidebarGroup{settings.GroupMachine, settings.GroupWorkspace, settings.GroupTime, settings.GroupStatus} {
		in.Group = group
		equal(t, placedIDs(Order(in)), []string{"host"})
	}
	equal(t, placedIDs(AllSessions(in.Nodes)), []string{"host"})
}

func TestNestsSameNodeAndCrossNodeDelegatedChildrenUnderTheirParentWhileLiftingPinnedChildren(t *testing.T) {
	nodes := []NodeData{
		node("mac", []string{"workspaces/w1"},
			session("mac", "parent", "workspaces/w1", 10),
			session("mac", "localChild", "workspaces/w1", 9, parent("mac", "parent", 0), withState(running)),
			session("mac", "pinnedChild", "workspaces/w1", 8, parent("mac", "parent", 0), pinned)),
		node("vps", []string{"workspaces/w2"},
			session("vps", "remoteChild", "workspaces/w2", 7, parent("mac", "parent", 1), attention)),
	}
	index := BuildDelegationIndex(nodes)
	equal(t, placedIDs(index.ChildrenByParent[key("mac", "parent")]), []string{"remoteChild", "localChild"})
	if index.Nested[key("mac", "pinnedChild")] {
		t.Fatal("a pinned child is nested")
	}
	equal(t, SubtreeStats(key("mac", "parent"), index, neverUnread), ChildStats{Total: 2, Running: 1, Waiting: 1})
}

func TestChildrenStayNewestCreatedFirst(t *testing.T) {
	in := input(node("mac", []string{"workspaces/w"},
		session("mac", "parent", "workspaces/w", 10),
		session("mac", "older", "workspaces/w", 9, parent("", "parent", 0), withState(running)),
		session("mac", "newer", "workspaces/w", 7, parent("", "parent", 0)),
		session("mac", "other", "workspaces/w", 6)))
	equal(t, placedIDs(Order(in)), []string{"parent", "newer", "older", "other"})
	in.Sort = settings.SortCreated
	equal(t, placedIDs(Order(in)), []string{"other", "parent", "newer", "older"})
}

func TestWalksUnpinnedChildrenNestedUnderAPinnedParent(t *testing.T) {
	in := input(node("mac", []string{"workspaces/w1"},
		session("mac", "parent", "workspaces/w1", 10, pinned),
		session("mac", "child", "workspaces/w1", 9, parent("mac", "parent", 0))))
	in.View.ExpandedParents = map[state.SessionKey]bool{key("mac", "parent"): true}
	equal(t, placedIDs(Order(in)), []string{"parent", "child"})
}

func TestKeepsDelegatedDescendantsDeeperThanTheIndentCap(t *testing.T) {
	var chain []Placed
	var want []string
	for i := 0; i < MaxTreeDepth+3; i++ {
		opts := []sessionOpt{}
		if i == MaxTreeDepth+2 {
			opts = append(opts, withState(running))
		}
		if i > 0 {
			opts = append(opts, parent("mac", fmt.Sprintf("d%d", i-1), 0))
		}
		chain = append(chain, session("mac", fmt.Sprintf("d%d", i), "workspaces/w1", int64(50-i), opts...))
		want = append(want, fmt.Sprintf("d%d", i))
	}
	deep := node("mac", []string{"workspaces/w1"}, chain...)
	index := BuildDelegationIndex([]NodeData{deep})
	// The running leaf at depth 5 opens every parent above it and counts towards the root.
	equal(t, SubtreeStats(key("mac", "d0"), index, neverUnread), ChildStats{Total: MaxTreeDepth + 2, Running: 1})
	equal(t, placedIDs(Order(input(deep))), want)
}

func TestExcludesDockedTerminalsFromSidebarFolderLists(t *testing.T) {
	a := fixture()[0]
	terminal := func(name, workspace string, docked bool) TerminalData {
		info := &nodev1.Terminal{Name: name, Workspace: workspace, Docked: docked}
		return TerminalData{state.NewNamed(info), info}
	}
	a.Terminals = []TerminalData{terminal("terminals/standalone", "workspaces/w1", false), terminal("terminals/docked", "workspaces/w2", true)}
	res := Build(input(a))
	folders := res.Body.Machines[0].Folders
	equal(t, ids(folders[0].Terminals, func(x *state.Terminal) string { return x.Name }), []string{"terminals/standalone"})
	equal(t, len(folders[1].Terminals), 0)
}

func TestOffersEveryListedSessionNotAlreadyOpenInTheSplitTreeMostRecentlyActiveFirst(t *testing.T) {
	var many []Placed
	for i := 0; i < 20; i++ {
		many = append(many, session("c", fmt.Sprintf("s%d", i), "workspaces/w", int64(i)))
	}
	nodes := []NodeData{
		node("c", []string{"workspaces/w"}, many...),
		node("d", []string{"workspaces/w"}, session("d", "remote", "workspaces/w", 30), session("d", "hidden", "workspaces/w", 40, archive)),
	}
	offered := SplitCandidates(nodes, map[state.SessionKey]bool{key("c", "s19"): true, key("d", "remote"): true})
	equal(t, len(offered), 19)
	equal(t, placedIDs(offered)[:3], []string{"s18", "s17", "s16"})
	equal(t, offered[len(offered)-1].Info.GetTitle(), "s0")
}

func TestPicksCollapsedFolderAggregateDotPriority(t *testing.T) {
	idle := session("a", "idle", "workspaces/w1", 1)
	unseen := session("a", "unseen", "workspaces/w1", 2)
	working := session("a", "working", "workspaces/w1", 3, withState(running))
	ask := session("a", "ask", "workspaces/w1", 4, attention)
	isUnread := func(p Placed) bool { return p.Info.GetName() == "sessions/unseen" }

	equal(t, Aggregate(nil, isUnread), AggNone)
	equal(t, Aggregate([]Placed{idle}, isUnread), AggNone)
	equal(t, Aggregate([]Placed{idle, unseen}, isUnread), AggUnseen)
	equal(t, Aggregate([]Placed{unseen, working, idle}, isUnread), AggWorking)
	equal(t, Aggregate([]Placed{unseen, working, ask}, isUnread), AggAttention)
	equal(t, Aggregate([]Placed{idle, ask}, isUnread), AggAttention)
}

func TestHiddenChildrenReportToParentAndAppearWhenAttentionIsNeeded(t *testing.T) {
	in := input(node("a", []string{"workspaces/w"},
		session("a", "parent", "workspaces/w", 10),
		session("a", "ask", "workspaces/w", 9, parent("", "parent", 0), attention),
		session("a", "error", "workspaces/w", 8, parent("", "ask", 0), withState(failed)),
		session("a", "busy", "workspaces/w", 7, parent("", "parent", 0), withState(running)),
		session("a", "new", "workspaces/w", 6, parent("", "ask", 0))))
	in.HideChildren = true
	in.IsUnread = func(p Placed) bool { return p.S.Key.Session == "new" }
	root := Build(in).Body.Machines[0].Folders[0].Roots[0]
	equal(t, len(root.Children), 0)
	st := root.Stats
	equal(t, st, ChildStats{Total: 4, Waiting: 1, Failed: 1, Running: 1, Unread: 1})
	equal(t, st.Priority(), AggAttention)
	st.Waiting = 0
	equal(t, st.Priority(), AggFailed)
	st.Failed = 0
	equal(t, st.Priority(), AggWorking)
	st.Running = 0
	equal(t, st.Priority(), AggUnseen)

	in.Group = settings.GroupStatus
	group := Build(in).Body.Groups[0]
	equal(t, group.Label, "需要处理")
	equal(t, treeIDs(group.Roots), []string{"ask", "error"})
}

func TestChildPagesAndOrder(t *testing.T) {
	// The first orchestrator in the crowd has 28 children, two running and one waiting.
	list := []Placed{session("mac", "root", "workspaces/w", 90)}
	for i := range 28 {
		child := session("mac", fmt.Sprint(i), "workspaces/w", int64(i), parent("", "root", 0))
		switch i {
		case 0, 1:
			child.Info.State = running
		case 2:
			child.Info.Attention = true
		}
		list = append(list, child)
	}
	in := input(node("mac", []string{"workspaces/w"}, list...))
	view := NewView()
	root := func() TreeNode {
		in.View = view.Peek()
		return Build(in).Body.Machines[0].Folders[0].Roots[0]
	}
	in.ChildLimit = 3
	equal(t, root().HiddenCount, 22)
	equal(t, placedIDs(Order(in)), []string{"root", "0", "1", "2", "3", "4", "5"})
	view.ShowChildren(list[0].S.Key, true)
	equal(t, root().HiddenCount, 2)
	equal(t, len(Order(in)), 27)
	view.ShowChildren(list[0].S.Key, true)
	equal(t, root().HiddenCount, 0)
	equal(t, root().Paged, true)
	equal(t, placedIDs(Order(in)), placedIDs(list))
	view.ShowChildren(list[0].S.Key, false)
	equal(t, root().HiddenCount, 22)
	in.ChildLimit = 5
	equal(t, root().HiddenCount, 20)
	in.ChildLimit = 0
	equal(t, root().Paged, false)
	equal(t, placedIDs(Order(in)), placedIDs(list))
}

func TestChildLimitKeepsImportantBranchesAtEachLevel(t *testing.T) {
	list := []Placed{session("a", "root", "workspaces/w", 50)}
	for _, p := range []string{"root", "root7"} {
		for i := range 8 {
			list = append(list, session("a", p+fmt.Sprint(i), "workspaces/w", int64(i), parent("", p, 0)))
		}
	}
	list[5].Info.State = failed
	list = append(list, session("a", "wait", "workspaces/w", 8, parent("", "root5", 0), attention))
	in := input(node("a", []string{"workspaces/w"}, list...))
	in.ChildLimit = 3
	in.Focused = key("a", "root77")
	in.IsUnread = func(p Placed) bool { return p.S.Key.Session == "root6" }
	equal(t, placedIDs(Order(in)), []string{"root", "root0", "root1", "root2", "root4", "root5", "wait", "root6", "root7", "root70", "root71", "root72", "root77"})
	root := Build(in).Body.Machines[0].Folders[0].Roots[0]
	equal(t, root.HiddenCount, 1)
	equal(t, root.Children[6].HiddenCount, 4)
}

func TestMachineKeepsNestedChildrenOutOfRootsCapsAtSixAndListsAllWhenMoreIsOpen(t *testing.T) {
	var ss []Placed
	for i := 0; i < 8; i++ {
		ss = append(ss, session("a", fmt.Sprintf("r%d", i), "workspaces/w1", int64(20-i)))
	}
	ss = append(ss, session("a", "child", "workspaces/w1", 99, parent("a", "r0", 0)))
	many := node("a", []string{"workspaces/w1"}, ss...)

	capped := Build(input(many))
	folder := capped.Body.Machines[0].Folders[0]
	equal(t, treeIDs(folder.Roots), []string{"r0", "r1", "r2", "r3", "r4", "r5"})
	equal(t, folder.HiddenCount, 2)
	equal(t, treeIDs(folder.Roots[0].Children), []string{"child"})

	in := input(many)
	in.View.More = map[string]bool{"a/workspaces/w1": true}
	expanded := Build(in).Body.Machines[0].Folders[0]
	equal(t, treeIDs(expanded.Roots), []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7"})
	equal(t, expanded.HiddenCount, 0)
}

func TestMoreKeepsImportantRootsInOrder(t *testing.T) {
	var list []Placed
	for i := range 14 {
		list = append(list, session("a", fmt.Sprint(i), "workspaces/w", int64(30-i)))
	}
	list[6].Info.State = running
	list[8].Info.Attention = true
	list[9].Info.State = failed
	list = append(list, session("a", "child", "workspaces/w", 1, parent("", "12", 0)),
		session("a", "error", "workspaces/w", 2, parent("", "13", 0), withState(failed)))
	in := input(node("a", []string{"workspaces/w"}, list...))
	in.IsUnread = func(p Placed) bool { return p.S.Key.Session == "10" }
	in.Focused = key("a", "11")
	folder := Build(in).Body.Machines[0].Folders[0]
	equal(t, folder.HiddenCount, 2)
	equal(t, treeIDs(folder.Roots), []string{"0", "1", "2", "3", "4", "5", "6", "8", "9", "10", "11", "13"})

	in.Group = settings.GroupTime
	in.Focused = key("a", "child")
	group := Build(in).Body.Groups[0]
	equal(t, group.HiddenCount, 2)
	equal(t, placedIDs(Order(in)), []string{"0", "1", "2", "3", "4", "5", "6", "8", "9", "10", "12", "child", "13"})
}

func TestWorkspaceSuffixesWorkspacesWhoseTitleAppearsOnAnotherListedMachine(t *testing.T) {
	in := input(
		node("kvm", []string{"workspaces/demo", "workspaces/notes"}),
		node("mac", []string{"workspaces/trizano", "workspaces/notes"}))
	in.Group = settings.GroupWorkspace
	var got [][3]string
	for _, f := range Build(in).Body.Folders {
		got = append(got, [3]string{f.Node.ID, f.Title, f.NodeSuffix})
	}
	equal(t, got, [][3]string{{"kvm", "demo", ""}, {"kvm", "notes", "kvm"}, {"mac", "trizano", ""}, {"mac", "notes", "mac"}})
}

func TestTimeBucketsRootSessionsAgainstLocalMidnightAndSevenDaysPrior(t *testing.T) {
	now := time.Date(2026, 5, 15, 14, 30, 0, 0, time.Local)
	midnight := time.Date(2026, 5, 15, 0, 0, 0, 0, time.Local).UnixMilli()
	const day = 86_400_000
	a := node("a", []string{"workspaces/w1"},
		session("a", "justAfter", "workspaces/w1", midnight+1),
		session("a", "atMidnight", "workspaces/w1", midnight),
		session("a", "justBefore", "workspaces/w1", midnight-1),
		session("a", "within7d", "workspaces/w1", midnight-7*day),
		session("a", "past7d", "workspaces/w1", midnight-7*day-1))
	in := input(a)
	in.Group, in.Now = settings.GroupTime, now
	var got []string
	for _, g := range Build(in).Body.Groups {
		got = append(got, g.ID+fmt.Sprint(treeIDs(g.Roots)))
	}
	equal(t, got, []string{"today[justAfter atMidnight]", "week[justBefore within7d]", "older[past7d]"})
}

func TestStatusBucketsEverySessionFlatlyByItsStatusAndFoldsIdleByDefault(t *testing.T) {
	a := node("a", []string{"workspaces/w1"},
		session("a", "runParent", "workspaces/w1", 10, withState(running)),
		session("a", "childAttnUnderRun", "workspaces/w1", 9, attention, parent("a", "runParent", 0)),
		session("a", "topAttn", "workspaces/w1", 8, attention),
		session("a", "childFailed", "workspaces/w1", 7, withState(failed), parent("a", "runParent", 0)),
		session("a", "childUnread", "workspaces/w1", 6, parent("a", "runParent", 0)),
		session("a", "idle", "workspaces/w1", 5))
	in := input(a)
	in.Group = settings.GroupStatus
	in.IsUnread = func(p Placed) bool { return p.Info.GetName() == "sessions/childUnread" }
	var got []string
	for _, g := range Build(in).Body.Groups {
		got = append(got, fmt.Sprint(g.ID, " ", g.Folded, " ", treeIDs(g.Roots)))
	}
	equal(t, got, []string{"attn false [topAttn childFailed]", "working false [runParent childAttnUnderRun]", "unread false [childUnread]", "idle true [idle]"})
}

func TestFiltersFlattenOnStatusFilterHideHiddenMachinesAndPutOrphanedArchivedSessionsInRemovedWorkspace(t *testing.T) {
	nodes := []NodeData{
		node("a", []string{"workspaces/w1"},
			session("a", "idleParent", "workspaces/w1", 10),
			session("a", "runChild", "workspaces/w1", 9, withState(running), parent("a", "idleParent", 0)),
			session("a", "keptArchived", "workspaces/w1", 8, archive),
			session("a", "orphanArchived", "workspaces/deleted", 7, archive)),
		node("b", []string{"workspaces/w2"}, session("b", "bRun", "workspaces/w2", 6, withState(running))),
	}

	in := input(nodes...)
	in.View.HiddenStatuses = []StatusCat{Idle}
	roots := Build(in).Body.Machines[0].Folders[0].Roots
	equal(t, treeIDs(roots), []string{"runChild"})
	equal(t, len(roots[0].Children), 0)

	in = input(nodes...)
	in.View.HiddenNodes = []string{"b"}
	machines := Build(in).Body.Machines
	equal(t, ids(machines, func(m MachineSection) string { return m.Node.ID }), []string{"a"})

	in = input(nodes[0])
	in.View.ShowArchived = true
	var got []string
	for _, f := range Build(in).Body.Machines[0].Folders {
		got = append(got, f.Key+" "+f.Title+fmt.Sprint(treeIDs(f.Roots)))
	}
	equal(t, got, []string{"a/workspaces/w1 w1[idleParent keptArchived]", "a/" + RemovedWorkspace + " 已移除的工作区[orphanArchived]"})
}

func TestOrderMatchesScreenOrderAcrossParentCollapseFoldedWorkspaceFocusedRowAndListShut(t *testing.T) {
	a := node("a", []string{"workspaces/w1", "workspaces/w2"},
		session("a", "parent", "workspaces/w1", 20),
		session("a", "child", "workspaces/w1", 19, parent("a", "parent", 0)),
		session("a", "other", "workspaces/w1", 18),
		session("a", "w2s", "workspaces/w2", 10))

	// Collapsed parent skips child; expanded parent includes child right after parent.
	equal(t, placedIDs(Order(input(a))), []string{"parent", "other", "w2s"})
	in := input(a)
	in.View.ExpandedParents = map[state.SessionKey]bool{key("a", "parent"): true}
	equal(t, placedIDs(Order(in)), []string{"parent", "child", "other", "w2s"})

	// Folded workspace contributes nothing when unfocused, and only the focused session (even nested) when focused.
	in = input(a)
	in.View.Folded = map[string]bool{"a/workspaces/w1": true}
	equal(t, placedIDs(Order(in)), []string{"w2s"})
	in.Focused = key("a", "child")
	equal(t, placedIDs(Order(in)), []string{"child", "w2s"})

	// Shut list contributes nothing.
	in = input(a)
	in.View.ListShut = true
	equal(t, len(Order(in)), 0)
}

func TestLastPromptSort(t *testing.T) {
	const ws = "workspaces/w"
	a := session("a", "sent", ws, 80)
	a.Info.LastPromptTime = at(150)
	in := input(node("a", []string{ws}, session("a", "older", ws, 90), a, session("a", "newer", ws, 30)))
	in.Sort = settings.SortPrompt
	equal(t, placedIDs(Order(in)), []string{"sent", "newer", "older"})
}

func TestHeldOrder(t *testing.T) {
	const ws = "workspaces/w"
	a, b := session("a", "a", ws, 10), session("a", "b", ws, 20)
	in := input(node("a", []string{ws}, a, b, session("a", "gone", ws, 5)))
	in.View.Order = HoldOrder(in.Nodes, in.Sort, neverUnread)
	a = session("a", "a", ws, 70, withState(running))
	in.Nodes[0].Sessions = []Placed{a, b, session("a", "new", ws, 40)}
	got := Order(in)
	equal(t, placedIDs(got), []string{"new", "b", "a"})
	equal(t, got[2].Info.GetState(), running)
	in.View.Order = nil
	equal(t, placedIDs(Order(in)), []string{"a", "new", "b"})
}

func TestArchiveSubtreeAndUndo(t *testing.T) {
	const ws = "workspaces/w"
	root := session("a", "root", ws, 10)
	nodes := []NodeData{node("a", []string{ws}, root, session("a", "child", ws, 10, parent("", "root", 0)), session("a", "busy", ws, 10, parent("", "root", 0), withState(running))),
		node("b", []string{ws}, session("b", "deep", ws, 10, parent("a", "child", 1)))}
	plan := PlanArchive(nodes, []Placed{root}, ArchiveTree)
	equal(t, placedIDs(plan.Targets), []string{"deep", "child", "root"})
	equal(t, plan.Running, 1)
	equal(t, placedIDs(PlanArchive(nodes, []Placed{root}, ArchiveOnly).Targets), []string{"root"})
	u := newUndo()
	u.OfferBatch(plan.Targets)
	equal(t, placedIDs(u.Take().Batch), []string{"deep", "child", "root"})
	equal(t, u.Take(), nil)
}

func TestInactiveRoots(t *testing.T) {
	const ws = "workspaces/w"
	nodes := []NodeData{node("a", []string{ws}, session("a", "week", ws, 100), session("a", "recent", ws, 101),
		session("a", "running", ws, 1, withState(running)), session("a", "waiting", ws, 2, attention), session("a", "pinned", ws, 3, pinned),
		session("a", "child", ws, 4, parent("", "week", 0)), session("a", "old", ws, 5))}
	equal(t, placedIDs(InactiveRoots(nodes, "a", ws, time.UnixMilli(100).Add(7*24*time.Hour))), []string{"week", "old"})
}
