package machines

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The topology tree and its places on the wide canvas (machinesLayout.ts):
// this device, then the hub (the entry's own node, or the entry itself when it
// runs none), the machines it reaches, and the WSL distributions nested under
// the Windows machines they run on.

// size is a box's width and height.
type size struct{ w, h float32 }

// The boxes of the canvas: this device's card (CLIENT) and a machine's (CARD).
var (
	client = size{152, 64}
	card   = size{236, 108}
)

const (
	// gapX is the room between two columns of cards, and gapY between two
	// cards of a column.
	gapX, gapY = 112, 16
	// head is the room above the cards for the columns' titles.
	head = 28
	// runIn is how far before a card its wire turns straight; the label sits
	// on the straight part.
	runIn = 76
)

// point is a place on the canvas.
type point struct{ x, y float32 }

// linkState is how a machine is reached: the look of its wire and of its dot.
type linkState uint8

const (
	online linkState = iota
	connecting
	offline
)

// entryRootID is the id of the tree's root when the entry runs no node.
const entryRootID = "__entry__"

// entryRoot is the entry that roots the tree when it runs no node.
type entryRoot struct{ title, origin string }

// topoNode is a card of the tree: a node's, or the entry's when node is nil.
type topoNode struct {
	id    string
	node  *hubv1.Node
	entry entryRoot
	// linkLabel is the label of the wire from its parent, "" for the root.
	linkLabel string
	isHub     bool
	children  []*topoNode
}

// placed is a card where the canvas shows it; its value says all its row
// shows but the node, which the row follows itself, so that a row stays as
// long as its place does.
type placed struct {
	id    string
	entry entryRoot
	// root says the card is the entry's, as the root without a node.
	root  bool
	isHub bool
	at    point
}

// edge is a wire between two cards.
type edge struct {
	id       string
	from, to string
	state    linkState
	label    string
	wire     wire
}

// layout is the wide canvas: its size, this device's card, the machines'
// cards and wires, and the columns' titles.
type layout struct {
	width, height float32
	client        point
	nodes         []placed
	edges         []edge
	columns       []column
}

type column struct {
	title string
	x     float32
}

// flatRow is a row of the narrow list: a card of the tree at its depth.
type flatRow struct {
	id        string
	entry     entryRoot
	root      bool
	isHub     bool
	depth     int
	linkLabel string
	state     linkState
}

// wire is the path of a wire as SVG data, and the middle of its label.
type wire struct {
	d     string
	label point
}

// num writes a number as JavaScript does in a template.
func num(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) }

// wireOf is a wire from the right edge of one card at sy to the left edge of
// the next at ty.
func wireOf(sx, sy, tx, ty float32) wire {
	bend := tx - runIn
	mid := (sx + bend) / 2
	return wire{
		d:     fmt.Sprintf("M%s %sC%s %s %s %s %s %sL%s %s", num(sx), num(sy), num(mid), num(sy), num(mid), num(ty), num(bend), num(ty), num(tx), num(ty)),
		label: point{tx - runIn/2, ty},
	}
}

func linkStateOf(st hubv1.NodeState) linkState {
	switch st {
	case hubv1.NodeState_NODE_STATE_ONLINE:
		return online
	case hubv1.NodeState_NODE_STATE_CONNECTING:
		return connecting
	}
	return offline
}

// routeLabel is how this device reaches the hub at u.
func routeLabel(u *url.URL) string {
	host := u.Hostname()
	switch {
	case host == "localhost" || host == "127.0.0.1" || host == "::1":
		return "本机"
	case strings.HasSuffix(host, ".ts.net"):
		return "Tailscale"
	case u.Scheme == "https":
		return "HTTPS"
	}
	return "HTTP"
}

// nodeLinkLabel is the label of the wire from a machine's parent in the tree.
func nodeLinkLabel(n *hubv1.Node, nestedUnderHost bool) string {
	switch {
	case n.Kind == hubv1.NodeKind_NODE_KIND_LOCAL || n.EntryHost:
		return "本机"
	case n.Kind == hubv1.NodeKind_NODE_KIND_REVERSE || n.Transport == "reverse":
		return "← 主动接入"
	case n.WslDistro != "" && (n.SshHost == "" || nestedUnderHost):
		return "WSL"
	case n.WslDistro != "":
		return "SSH · WSL"
	}
	return "SSH"
}

// buildTopology is the tree rooted at the entry's own node, or at the entry
// itself when it runs none. The WSL distributions of a remote Windows machine
// that is a node of its own (an SSH node of the same ssh_host, not WSL) nest
// under it, a third tier; the others hang under the hub as "SSH · WSL".
func buildTopology(nodes map[string]*hubv1.Node, order []string, entry entryRoot) *topoNode {
	hubID := ""
	if i := slices.IndexFunc(order, func(id string) bool { return nodes[id].GetEntryHost() }); i >= 0 {
		hubID = order[i]
	}
	rootID := hubID
	if rootID == "" {
		rootID = entryRootID
	}

	hostBySSH := map[string]string{}
	for _, id := range order {
		n := nodes[id]
		if id == hubID || n == nil {
			continue
		}
		if _, ok := hostBySSH[n.SshHost]; !ok && n.Kind == hubv1.NodeKind_NODE_KIND_SSH && n.SshHost != "" && n.WslDistro == "" {
			hostBySSH[n.SshHost] = id
		}
	}

	type child struct {
		id     string
		node   *hubv1.Node
		nested bool
	}
	children := map[string][]child{}
	for _, id := range order {
		n := nodes[id]
		if id == hubID || n == nil {
			continue
		}
		host := ""
		if n.Kind == hubv1.NodeKind_NODE_KIND_SSH && n.SshHost != "" && n.WslDistro != "" {
			host = hostBySSH[n.SshHost]
		}
		if host != "" {
			children[host] = append(children[host], child{id, n, true})
		} else {
			children[rootID] = append(children[rootID], child{id, n, false})
		}
	}

	var under func(id string) []*topoNode
	mk := func(id string, n *hubv1.Node, isHub, nested bool) *topoNode {
		t := &topoNode{id: id, node: n, isHub: isHub, children: under(id)}
		if !isHub {
			t.linkLabel = nodeLinkLabel(n, nested)
		}
		return t
	}
	under = func(id string) []*topoNode {
		var out []*topoNode
		for _, c := range children[id] {
			out = append(out, mk(c.id, c.node, false, c.nested))
		}
		return out
	}
	if hubID != "" {
		return mk(hubID, nodes[hubID], true, false)
	}
	return &topoNode{id: entryRootID, entry: entry, isHub: true, children: under(entryRootID)}
}

// layoutTopology places the cards and wires of the wide canvas.
func layoutTopology(root *topoNode, clientToHubLabel string) layout {
	hubX := client.w + gapX
	colX := func(depth int) float32 { return hubX + float32(depth)*(card.w+gapX) }

	span := map[string]float32{}
	var measure func(n *topoNode) float32
	measure = func(n *topoNode) float32 {
		total := float32(0)
		for i, c := range n.children {
			if i > 0 {
				total += gapY
			}
			total += measure(c)
		}
		span[n.id] = max(card.h, total)
		return span[n.id]
	}
	body := measure(root)

	var out layout
	maxDepth := 0
	var place func(n *topoNode, depth int, top float32)
	place = func(n *topoNode, depth int, top float32) {
		maxDepth = max(maxDepth, depth)
		at := point{colX(depth), top + (span[n.id]-card.h)/2}
		out.nodes = append(out.nodes, placed{id: n.id, entry: n.entry, root: n.node == nil, isHub: n.isHub, at: at})
		total := float32(0)
		for i, c := range n.children {
			if i > 0 {
				total += gapY
			}
			total += span[c.id]
		}
		y := top + (span[n.id]-total)/2
		for _, c := range n.children {
			cy := y + (span[c.id]-card.h)/2
			out.edges = append(out.edges, edge{
				id: n.id + "->" + c.id, from: n.id, to: c.id, state: linkStateOf(c.node.State), label: c.linkLabel,
				wire: wireOf(at.x+card.w, at.y+card.h/2, colX(depth+1), cy+card.h/2),
			})
			place(c, depth+1, y)
			y += span[c.id] + gapY
		}
	}
	place(root, 0, head)

	out.client = point{0, head + (body-client.h)/2}
	hub := out.nodes[0]
	out.edges = slices.Insert(out.edges, 0, edge{
		id: "client->" + root.id, from: "client", to: root.id, state: online, label: clientToHubLabel,
		wire: wireOf(client.w, out.client.y+client.h/2, hub.at.x, hub.at.y+card.h/2),
	})
	out.columns = []column{{"此设备", 0}, {"Hub", colX(0)}}
	if maxDepth >= 1 {
		out.columns = append(out.columns, column{"机器", colX(1)})
	}
	if maxDepth >= 2 {
		out.columns = append(out.columns, column{"子环境", colX(2)})
	}
	out.width, out.height = colX(maxDepth)+card.w, head+body
	return out
}

// flattenTopology is the tree as the rows of the narrow list, each at its
// depth.
func flattenTopology(root *topoNode) []flatRow {
	var out []flatRow
	var walk func(n *topoNode, depth int)
	walk = func(n *topoNode, depth int) {
		st := online
		if n.node != nil {
			st = linkStateOf(n.node.State)
		}
		out = append(out, flatRow{id: n.id, entry: n.entry, root: n.node == nil, isHub: n.isHub, depth: depth, linkLabel: n.linkLabel, state: st})
		for _, c := range n.children {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	return out
}
