package machines

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The cases of web/src/components/machines/machinesLayout.test.ts, one test
// each.

var defaultEntry = entryRoot{title: "入口", origin: "https://hub.example.com"}

type nodeInit struct {
	state           hubv1.NodeState
	kind            hubv1.NodeKind
	transport       string
	sshHost, distro string
	entryHost       bool
}

func makeNode(id string, init nodeInit) *hubv1.Node {
	n := &hubv1.Node{Name: "nodes/" + id, Title: id, State: hubv1.NodeState_NODE_STATE_ONLINE, Kind: hubv1.NodeKind_NODE_KIND_SSH, Transport: "ssh " + id}
	if init.state != 0 {
		n.State = init.state
	}
	if init.kind != 0 {
		n.Kind = init.kind
	}
	if init.transport != "" {
		n.Transport = init.transport
	}
	n.SshHost, n.WslDistro, n.EntryHost = init.sshHost, init.distro, init.entryHost
	return n
}

// hubNode is the node on the hub's own machine.
func hubNode(id string) *hubv1.Node {
	return makeNode(id, nodeInit{kind: hubv1.NodeKind_NODE_KIND_LOCAL, transport: "local", entryHost: true})
}

// labels writes each card's id and the label of its wire.
func labels(ns []*topoNode) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.id+":"+n.linkLabel)
	}
	return strings.Join(out, " ")
}

func titles(l layout) string {
	var out []string
	for _, c := range l.columns {
		out = append(out, c.title)
	}
	return strings.Join(out, " ")
}

func at(l layout, id string) point {
	return l.nodes[slices.IndexFunc(l.nodes, func(p placed) bool { return p.id == id })].at
}

func same[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestTwoTiers(t *testing.T) {
	nodes := map[string]*hubv1.Node{
		"vps-89": hubNode("vps-89"),
		"mac":    makeNode("mac", nodeInit{sshHost: "mac"}),
		"home":   makeNode("home", nodeInit{kind: hubv1.NodeKind_NODE_KIND_REVERSE, transport: "reverse"}),
	}
	tree := buildTopology(nodes, []string{"vps-89", "mac", "home"}, defaultEntry)
	same(t, "children", labels(tree.children), "mac:SSH home:← 主动接入")

	l := layoutTopology(tree, "Tailscale")
	same(t, "columns", titles(l), "此设备 Hub 机器")
	var edges []string
	for _, e := range l.edges {
		edges = append(edges, e.id+":"+e.label)
	}
	same(t, "edges", strings.Join(edges, " "), "client->vps-89:Tailscale vps-89->mac:SSH vps-89->home:← 主动接入")
	body := 2*card.h + 16
	same(t, "height", l.height, head+body)
	same(t, "client's middle", l.client.y+client.h/2, head+body/2)
}

func TestNestedWSL(t *testing.T) {
	nodes := map[string]*hubv1.Node{
		"mini":      hubNode("mini"),
		"win":       makeNode("win", nodeInit{sshHost: "win-pc"}),
		"wsl1":      makeNode("wsl1", nodeInit{sshHost: "win-pc", distro: "Ubuntu-24.04"}),
		"wsl2":      makeNode("wsl2", nodeInit{sshHost: "win-pc", distro: "Debian"}),
		"orphanWsl": makeNode("orphanWsl", nodeInit{sshHost: "other-win", distro: "Ubuntu"}),
		"localWsl":  makeNode("localWsl", nodeInit{distro: "Ubuntu-22.04"}),
	}
	tree := buildTopology(nodes, []string{"mini", "win", "wsl1", "wsl2", "orphanWsl", "localWsl"}, defaultEntry)
	same(t, "children", labels(tree.children), "win:SSH orphanWsl:SSH · WSL localWsl:WSL")
	same(t, "nested", labels(tree.children[0].children), "wsl1:WSL wsl2:WSL")

	l := layoutTopology(tree, "本机")
	same(t, "columns", titles(l), "此设备 Hub 机器 子环境")
	wsl1, wsl2, win := at(l, "wsl1"), at(l, "wsl2"), at(l, "win")
	same(t, "wsl apart", wsl2.y-wsl1.y, card.h+16)
	same(t, "win between", win.y, (wsl1.y+wsl2.y)/2)

	// The narrow list keeps the depths and the labels.
	var rows []string
	for _, r := range flattenTopology(tree) {
		rows = append(rows, fmt.Sprintf("%s:%d:%s", r.id, r.depth, r.linkLabel))
	}
	same(t, "rows", strings.Join(rows, " "), "mini:0: win:1:SSH wsl1:2:WSL wsl2:2:WSL orphanWsl:1:SSH · WSL localWsl:1:WSL")
}

func TestHubAlone(t *testing.T) {
	l := layoutTopology(buildTopology(map[string]*hubv1.Node{"mini": hubNode("mini")}, []string{"mini"}, defaultEntry), "本机")
	same(t, "columns", titles(l), "此设备 Hub")
	same(t, "cards", len(l.nodes), 1)
}

func TestRootedAtTheEntry(t *testing.T) {
	nodes := map[string]*hubv1.Node{
		"mac":  makeNode("mac", nodeInit{sshHost: "mac"}),
		"home": makeNode("home", nodeInit{kind: hubv1.NodeKind_NODE_KIND_REVERSE, transport: "reverse"}),
		"win":  makeNode("win", nodeInit{sshHost: "win-pc"}),
		"wsl":  makeNode("wsl", nodeInit{sshHost: "win-pc", distro: "Ubuntu"}),
	}
	entry := entryRoot{title: "VPS 入口", origin: "https://vps.example.com"}
	tree := buildTopology(nodes, []string{"mac", "home", "win", "wsl"}, entry)
	same(t, "id", tree.id, entryRootID)
	same(t, "node", tree.node, nil)
	same(t, "entry", tree.entry, entry)
	same(t, "hub", tree.isHub, true)
	same(t, "children", labels(tree.children), "mac:SSH home:← 主动接入 win:SSH")
	same(t, "nested", labels(tree.children[2].children), "wsl:WSL")

	l := layoutTopology(tree, "HTTPS")
	same(t, "columns", titles(l), "此设备 Hub 机器 子环境")
	same(t, "first edge", l.edges[0].id+":"+l.edges[0].label, "client->"+entryRootID+":HTTPS")
	var rows []string
	for _, r := range flattenTopology(tree) {
		rows = append(rows, fmt.Sprintf("%s:%d:%t", r.id, r.depth, !r.root))
	}
	same(t, "rows", strings.Join(rows, " "), entryRootID+":0:false mac:1:true home:1:true win:1:true wsl:2:true")
}

func TestWire(t *testing.T) {
	w := wireOf(100, 50, 400, 150)
	same(t, "start", strings.HasPrefix(w.d, "M100 50C"), true)
	same(t, "end", strings.HasSuffix(w.d, "L400 150"), true)
	same(t, "label y", w.label.y, 150)
	same(t, "label before", w.label.x < 400, true)
}

func TestLabels(t *testing.T) {
	route := func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return routeLabel(u)
	}
	same(t, "localhost", route("http://localhost:5733/"), "本机")
	same(t, "tailscale", route("https://mac.tail1234.ts.net:47900/"), "Tailscale")
	same(t, "https", route("https://code.example.com/"), "HTTPS")
	same(t, "reverse", nodeLinkLabel(makeNode("r", nodeInit{kind: hubv1.NodeKind_NODE_KIND_REVERSE, transport: "reverse"}), false), "← 主动接入")
	same(t, "online", linkStateOf(hubv1.NodeState_NODE_STATE_ONLINE), online)
	same(t, "connecting", linkStateOf(hubv1.NodeState_NODE_STATE_CONNECTING), connecting)
	same(t, "offline", linkStateOf(hubv1.NodeState_NODE_STATE_OFFLINE), offline)
}
