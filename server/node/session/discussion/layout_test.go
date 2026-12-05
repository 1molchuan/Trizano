package discussion

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func assertGraphNoOverlap(t *testing.T, g *nodev1.DiscussionGraph) {
	t.Helper()
	for i := 0; i < len(g.Nodes); i++ {
		a := g.Nodes[i]
		for j := i + 1; j < len(g.Nodes); j++ {
			b := g.Nodes[j]
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
				t.Fatalf("nodes %q (%v,%v,%v,%v) and %q (%v,%v,%v,%v) overlap",
					a.Id, a.X, a.Y, a.W, a.H, b.Id, b.X, b.Y, b.W, b.H)
			}
		}
	}
}

func TestLayoutTreeNoOverlapDeterministic(t *testing.T) {
	p1 := &nodev1.DiscussionParticipant{Id: "p1", Name: "Alice", Agent: "claude", Role: "contender", Session: "sessions/1"}
	p2 := &nodev1.DiscussionParticipant{Id: "p2", Name: "Bob", Agent: "codex", Role: "contender", Session: "sessions/2"}
	judge := &nodev1.DiscussionParticipant{Id: "p3", Name: "Judge", Agent: "opencode", Role: "judge", Session: "sessions/3"}

	tree := newRunTree("run-1", "方案淘汰赛", []string{"第 1 轮", "半决赛", "总结"})
	tree.enterStage("第 1 轮")
	g1 := tree.openGroup("第 1 轮", "Alice vs Bob", 1)
	n1 := tree.addEntry(g1, p1, "选手", "active")
	n2 := tree.addEntry(g1, p2, "选手", "active")
	tree.settleEntry(n1.id, "e1", "dentry-1", "选手")
	tree.settleEntry(n2.id, "e2", "dentry-2", "选手")
	// Second ask with the same explicit group merges into g1.
	g1Again := tree.openGroup("第 1 轮", "Alice vs Bob", 2)
	if g1Again != g1 {
		t.Fatalf("expected same-stage same-name group to merge")
	}
	n3 := tree.addEntry(g1Again, judge, "裁判", "active")
	tree.settleEntry(n3.id, "e3", "dentry-3", "裁判 · WINNER=p1")
	u := tree.addAskUser("第 1 轮", "确认胜者？", "askuser-1")
	tree.settleAskUser(u.id, "Alice")
	tree.markEntry("e1", "winner")
	tree.markEntry("e2", "eliminated")

	// While active, unvisited planned stages appear as pending nodes without overlapping.
	live := layoutTree(tree)
	assertGraphNoOverlap(t, live)
	if live.ActiveStage != 0 || !slices.Equal(live.Stages, []string{"第 1 轮", "半决赛", "总结"}) {
		t.Fatalf("live stages = %v (active=%d), want [第 1 轮 半决赛 总结] (active=0)", live.Stages, live.ActiveStage)
	}
	var pendingTitles []string
	for _, n := range live.Nodes {
		if n.Kind == "stage" && n.State == "pending" {
			pendingTitles = append(pendingTitles, n.Title)
		}
	}
	if !slices.Equal(pendingTitles, []string{"半决赛", "总结"}) {
		t.Fatalf("live pending stage nodes = %v, want [半决赛 总结]", pendingTitles)
	}

	tree.enterStage("总结")
	g2 := tree.openGroup("总结", "", 3)
	n4 := tree.addEntry(g2, judge, "裁判", "active")
	tree.settleEntry(n4.id, "e4", "dentry-4", "裁判")

	tree.addCrossEdge("e1", "e4", "晋级", "advance")
	tree.addCrossEdge("e3", "e1", "", "reply")
	tree.finish()

	gA := layoutTree(tree)
	gB := layoutTree(tree)
	if !proto.Equal(gA, gB) {
		t.Fatalf("layoutTree is not deterministic:\nA=%+v\nB=%+v", gA, gB)
	}
	if gA.ActiveStage != -1 || !slices.Equal(gA.Stages, []string{"第 1 轮", "总结"}) {
		t.Fatalf("finished stages = %v (active=%d), want [第 1 轮 总结] (active=-1)", gA.Stages, gA.ActiveStage)
	}
	for _, n := range gA.Nodes {
		if n.State == "pending" {
			t.Fatalf("unexpected pending node after finish: %+v", n)
		}
	}

	byID := make(map[string]*nodev1.GraphNode, len(gA.Nodes))
	var maxRight float32
	for _, n := range gA.Nodes {
		byID[n.Id] = n
		if r := n.X + n.W; r > maxRight {
			maxRight = r
		}
	}

	assertGraphNoOverlap(t, gA)

	// Every tree edge goes strictly left-to-right; ask_user after a group hangs under that group.
	parentOf := make(map[string]string, len(gA.Edges))
	for _, e := range gA.Edges {
		if e.Kind != "tree" {
			continue
		}
		parentOf[e.To] = e.From
		from, to := byID[e.From], byID[e.To]
		if from == nil || to == nil {
			t.Fatalf("dangling tree edge %+v", e)
		}
		if !(from.X < to.X) {
			t.Fatalf("tree edge %s(%v) -> %s(%v) does not increase X", e.From, from.X, e.To, to.X)
		}
	}
	if parentOf[u.id] != g1.id {
		t.Fatalf("ask_user parent = %q, want group %q", parentOf[u.id], g1.id)
	}

	if gA.Width <= maxRight+graphPad {
		t.Fatalf("width=%v should reserve right-side margin for cross edges beyond %v", gA.Width, maxRight+graphPad)
	}

	// All leaves (entries + ask_user) align on the same rightmost column when any group exists.
	var leafX float32 = -1
	for _, n := range gA.Nodes {
		if n.Kind != "entry" && n.Kind != "ask_user" {
			continue
		}
		if leafX < 0 {
			leafX = n.X
		} else if n.X != leafX {
			t.Fatalf("leaf %q (%s) x=%v, want aligned %v", n.Id, n.Kind, n.X, leafX)
		}
	}
}

func TestLiveGraphPendingStages(t *testing.T) {
	fb := newFakeBackend()
	cfg := &nodev1.DiscussionConfig{
		Preset: "committee",
		Participants: []*nodev1.DiscussionParticipant{
			{Id: "p1", Name: "Alice", Agent: "claude", Role: "member"},
			{Id: "p2", Name: "Bob", Agent: "codex", Role: "member"},
		},
		ChairParticipantId: "p1",
		MaxRounds:          3,
	}
	fb.onSend = func(p *fakeParticipant, text string, _ int64) {
		switch {
		case strings.Contains(text, `phase="独立盲答"`):
			fb.complete(p, "盲答\n<!-- discussion-meta -->\nSTANCE: A\nSTATUS: CONTINUE", 20, 0.01)
		case strings.Contains(text, `phase="交叉质询"`):
			fb.complete(p, "同意\n<!-- discussion-meta -->\nSTANCE: A\nSTATUS: PASS", 20, 0.01)
		default:
			fb.complete(p, "主席定稿", 20, 0.01)
		}
	}
	conn, err := newTestConn(t, Options{RoomSession: "sessions/live-pending", Workspace: "workspaces/1", Config: cfg, Backend: fb})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fb.conn = conn

	if err := conn.Send(driver.Input{Text: "讨论方案"}); err != nil {
		t.Fatal(err)
	}
	events, end := collectUntilTurnEnd(t, conn)
	if end.Err != nil {
		t.Fatalf("unexpected error: %v", end.Err)
	}

	var firstActive, finalGraph *nodev1.DiscussionGraph
	for _, ev := range events {
		u, ok := ev.(driver.Upsert)
		if !ok || u.Item.GetDiscussionGraph() == nil {
			continue
		}
		g := u.Item.GetDiscussionGraph()
		if firstActive == nil && g.ActiveStage == 0 {
			firstActive = g
		}
		finalGraph = g
	}
	if firstActive == nil || finalGraph == nil {
		t.Fatalf("missing active (%v) or final (%v) graph", firstActive != nil, finalGraph != nil)
	}
	assertGraphNoOverlap(t, firstActive)
	assertGraphNoOverlap(t, finalGraph)

	if want := []string{"独立盲答", "交叉质询", "主席总结"}; !slices.Equal(firstActive.Stages, want) {
		t.Fatalf("in-progress Stages = %v, want %v", firstActive.Stages, want)
	}
	var pending []string
	for _, n := range firstActive.Nodes {
		if n.Kind == "stage" && n.State == "pending" {
			pending = append(pending, n.Title)
		}
	}
	if want := []string{"交叉质询", "主席总结"}; !slices.Equal(pending, want) {
		t.Fatalf("in-progress pending stages = %v, want %v", pending, want)
	}
	if finalGraph.ActiveStage != -1 {
		t.Fatalf("final ActiveStage = %d, want -1", finalGraph.ActiveStage)
	}
	for _, n := range finalGraph.Nodes {
		if n.State == "pending" {
			t.Fatalf("unexpected pending node in final graph: %+v", n)
		}
	}
}
