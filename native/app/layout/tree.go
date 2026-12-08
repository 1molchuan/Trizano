// Package layout is the arrangement of the window: the split tree of the
// Agents window (web/src/state/split.ts) and the side panes of each session
// (web/src/state/panes.ts).
//
// Both are state a view binds to (signals, changed only on the main thread
// through methods) built on pure functions over immutable values, which the
// tests call directly. Both remember themselves in the device store under the
// keys and in the JSON the web page writes, a moment after the last change.
//
// What the page takes from the route, the session open now, a caller passes
// in: Content.Key stands for the page's route key.
package layout

import (
	"fmt"

	"github.com/1molchuan/trizano/native/state"
)

const (
	// MaxPanes caps the leaves of the tree: four is a 2x2 grid, the most that
	// stays readable.
	MaxPanes = 4
	// MinPaneWidth and MinPaneHeight are the least a leaf keeps when its
	// neighbours are dragged, in DIPs: enough for a composer and a few lines.
	MinPaneWidth  = 320
	MinPaneHeight = 260
	// SplitMinStageWidth is the stage width under which one leaf is shown even
	// when the tree has more.
	SplitMinStageWidth = 900
	// SplitStorageKey is the page's key for the tree.
	SplitStorageKey = "trizano:split:v1"

	// ratioMin and ratioMax keep either side of a split at least 15% wide.
	ratioMin = 0.15
	ratioMax = 0.85
	// dropEdge is the share of a leaf along an edge that splits it when
	// something is dropped there.
	dropEdge = 0.25
)

// Dir is how a branch lays out its children: Row side by side, Col stacked.
type Dir string

const (
	Row Dir = "row"
	Col Dir = "col"
)

// Zone is where in a leaf something is dropped.
type Zone string

const (
	ZoneLeft   Zone = "left"
	ZoneRight  Zone = "right"
	ZoneTop    Zone = "top"
	ZoneBottom Zone = "bottom"
	// ZoneCenter replaces the leaf's content.
	ZoneCenter Zone = "center"
)

// ContentKind is what a leaf shows.
type ContentKind string

const (
	// KindSession is an open session.
	KindSession ContentKind = "session"
	// KindNew is a draft of a new session.
	KindNew ContentKind = "new"
)

// Hints are what a new-session draft starts with.
type Hints struct {
	NodeHint      string
	WorkspaceHint string
	WorktreeHint  string
	// KindHint is "discussion" or empty.
	KindHint string
	ModeHint string
}

// Content is what a leaf shows: a session by its node and resource name
// ("sessions/<id>"), as the page keeps it, or a draft with hints. It is
// comparable.
type Content struct {
	Kind ContentKind
	// Node and Name are those of the session, for KindSession.
	Node, Name string
	// Hints are those of the draft, for KindNew; they are not stored.
	Hints
}

// SessionContent is the content showing the session of key.
func SessionContent(key state.SessionKey) Content {
	return Content{Kind: KindSession, Node: key.Node, Name: "sessions/" + key.Session}
}

// SessionKey is the session a KindSession content shows.
func (c Content) SessionKey() state.SessionKey { return state.KeyOf(c.Node, c.Name) }

// Key tells contents apart as the route does: the same session, or drafts of
// the same hints, have the same key.
func (c Content) Key() string {
	if c.Kind == KindSession {
		return "s:" + c.Node + "/" + c.Name
	}
	return fmt.Sprintf("n:%s/%s/%s/%s/%s", c.NodeHint, c.WorkspaceHint, c.WorktreeHint, c.KindHint, c.ModeHint)
}

// Node is a leaf (no children) or a branch of the tree. A node is never
// changed once made: a change makes new nodes along the path to it and keeps
// the rest, so an unchanged node is the same pointer.
type Node struct {
	// ID is "p<n>" and unique in the tree; it is what a view of a leaf is
	// keyed by.
	ID string
	// Content is a leaf's.
	Content Content
	// Dir, Ratio, A and B are a branch's. Ratio is the share of A, kept within
	// [0.15, 0.85] and each side's minimum size.
	Dir   Dir
	Ratio float64
	A, B  *Node
}

// IsLeaf reports whether the node has no children.
func (n *Node) IsLeaf() bool { return n.A == nil }

// Leaves are the leaves of the tree, left to right.
func Leaves(n *Node) []*Node {
	if n.IsLeaf() {
		return []*Node{n}
	}
	return append(Leaves(n.A), Leaves(n.B)...)
}

// CountLeaves is the number of leaves of the tree.
func CountLeaves(n *Node) int {
	if n.IsLeaf() {
		return 1
	}
	return CountLeaves(n.A) + CountLeaves(n.B)
}

// FirstLeaf is the leftmost leaf.
func FirstLeaf(n *Node) *Node {
	for !n.IsLeaf() {
		n = n.A
	}
	return n
}

// FindLeaf is the leaf of the id, or nil.
func FindLeaf(n *Node, id string) *Node {
	if n.IsLeaf() {
		if n.ID == id {
			return n
		}
		return nil
	}
	if l := FindLeaf(n.A, id); l != nil {
		return l
	}
	return FindLeaf(n.B, id)
}

// FindSessionLeaf is the leaf showing the session, or nil.
func FindSessionLeaf(n *Node, node, name string) *Node {
	if n.IsLeaf() {
		if n.Content.Kind == KindSession && n.Content.Node == node && n.Content.Name == name {
			return n
		}
		return nil
	}
	if l := FindSessionLeaf(n.A, node, name); l != nil {
		return l
	}
	return FindSessionLeaf(n.B, node, name)
}

// SessionKeys are the sessions the leaves show, as "<node>/<resource name>".
func SessionKeys(n *Node) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, l := range Leaves(n) {
		if l.Content.Kind == KindSession {
			keys[l.Content.Node+"/"+l.Content.Name] = struct{}{}
		}
	}
	return keys
}

// FocusedLeaf is the leaf of the focused id, or the first when the id is of
// none.
func FocusedLeaf(root *Node, focused string) *Node {
	if l := FindLeaf(root, focused); l != nil {
		return l
	}
	return FirstLeaf(root)
}

// Size is a width and a height in DIPs.
type Size struct{ Width, Height float64 }

// MinSize is what the node needs for every leaf in it to keep at least
// MinPaneWidth by MinPaneHeight.
func MinSize(n *Node) Size {
	if n.IsLeaf() {
		return Size{MinPaneWidth, MinPaneHeight}
	}
	a, b := MinSize(n.A), MinSize(n.B)
	if n.Dir == Row {
		return Size{a.Width + b.Width, max(a.Height, b.Height)}
	}
	return Size{max(a.Width, b.Width), a.Height + b.Height}
}

// ClampRatio keeps a split ratio within [0.15, 0.85].
func ClampRatio(ratio float64) float64 { return min(ratioMax, max(ratioMin, ratio)) }

// ClampRatioIn is ClampRatio that also leaves each side its minimum size, in
// the same unit as total, the size of both; it keeps to the fixed range alone
// when total has no room for both minimums.
func ClampRatioIn(ratio, minA, minB, total float64) float64 {
	lo, hi := ratioMin, ratioMax
	if total > 0 && total >= minA+minB {
		lo = max(lo, minA/total)
		hi = min(hi, 1-minB/total)
	}
	if lo <= hi {
		return min(hi, max(lo, ratio))
	}
	return ClampRatio(ratio)
}

// Rect is a leaf's rectangle on screen.
type Rect struct{ Left, Top, Width, Height float64 }

// DropZoneAt tells where in rect a pointer at (x, y) drops: the outer quarter
// along an edge that can split (canRow for the left and right, canCol for the
// top and bottom) splits that way, the nearest edge winning in a corner, and
// everywhere else replaces the leaf.
func DropZoneAt(rect Rect, x, y float64, canRow, canCol bool) Zone {
	if rect.Width <= 0 || rect.Height <= 0 {
		return ZoneCenter
	}
	fx, fy := (x-rect.Left)/rect.Width, (y-rect.Top)/rect.Height
	zone, nearest := ZoneCenter, dropEdge
	for _, h := range [...]struct {
		zone Zone
		ok   bool
		dist float64
	}{{ZoneLeft, canRow, fx}, {ZoneRight, canRow, 1 - fx}, {ZoneTop, canCol, fy}, {ZoneBottom, canCol, 1 - fy}} {
		if h.ok && h.dist < nearest {
			zone, nearest = h.zone, h.dist
		}
	}
	return zone
}

// replaceNode is the tree with the node of targetID replaced by next.
func replaceNode(n *Node, targetID string, next *Node) *Node {
	if n.IsLeaf() {
		if n.ID == targetID {
			return next
		}
		return n
	}
	a, b := replaceNode(n.A, targetID, next), replaceNode(n.B, targetID, next)
	if a == n.A && b == n.B {
		return n
	}
	c := *n
	c.A, c.B = a, b
	return &c
}

// withRatio is the tree with the ratio of the branch set.
func withRatio(n *Node, branchID string, ratio float64) *Node {
	if n.IsLeaf() {
		return n
	}
	if n.ID == branchID {
		if n.Ratio == ratio {
			return n
		}
		c := *n
		c.Ratio = ratio
		return &c
	}
	a, b := withRatio(n.A, branchID, ratio), withRatio(n.B, branchID, ratio)
	if a == n.A && b == n.B {
		return n
	}
	c := *n
	c.A, c.B = a, b
	return &c
}

// removeMatching is the tree without the leaves pred accepts, each branch
// that loses one child replaced by the other; nil when none is left. When
// something went it also tells the leaf to focus if the focused one is gone.
func removeMatching(n *Node, pred func(*Node) bool) (*Node, string) {
	if n.IsLeaf() {
		if pred(n) {
			return nil, ""
		}
		return n, ""
	}
	a, fa := removeMatching(n.A, pred)
	b, fb := removeMatching(n.B, pred)
	switch {
	case a == nil && b == nil:
		return nil, ""
	case a == nil:
		return b, FirstLeaf(b).ID
	case b == nil:
		return a, FirstLeaf(a).ID
	case a == n.A && b == n.B:
		return n, ""
	}
	c := *n
	c.A, c.B = a, b
	if fa != "" {
		return &c, fa
	}
	return &c, fb
}

// stripHints is the tree with every draft stripped of its hints, as it is
// stored.
func stripHints(n *Node) *Node {
	if n.IsLeaf() {
		if n.Content.Kind == KindNew {
			return &Node{ID: n.ID, Content: Content{Kind: KindNew}}
		}
		return n
	}
	c := *n
	c.A, c.B = stripHints(n.A), stripHints(n.B)
	return &c
}
