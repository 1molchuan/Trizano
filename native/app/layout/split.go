package layout

import (
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/store"
)

// SplitState is the tree and the leaf that has focus.
type SplitState struct {
	Root    *Node
	Focused string
}

// SplitOf reads a stored split: a valid tree of at most MaxPanes leaves with
// unique ids, no session twice, and a focused id that is a leaf of it or else
// the first leaf.
func SplitOf(raw any) (SplitState, bool) {
	m, ok := record(raw)
	if !ok {
		return SplitState{}, false
	}
	root, ok := parseNode(m["root"], map[string]bool{}, map[string]bool{})
	if !ok || CountLeaves(root) > MaxPanes {
		return SplitState{}, false
	}
	focused, _ := str(m["focusedId"])
	if FindLeaf(root, focused) == nil {
		focused = FirstLeaf(root).ID
	}
	return SplitState{root, focused}, true
}

func parseNode(raw any, seenIDs, seenSessions map[string]bool) (*Node, bool) {
	m, ok := record(raw)
	if !ok {
		return nil, false
	}
	id, _ := str(m["id"])
	if id == "" || seenIDs[id] {
		return nil, false
	}
	seenIDs[id] = true
	switch m["type"] {
	case "leaf":
		content, ok := record(m["content"])
		if !ok {
			return nil, false
		}
		if content["kind"] == "new" {
			return &Node{ID: id, Content: Content{Kind: KindNew}}, true
		}
		node, _ := str(content["nodeId"])
		name, _ := str(content["sessionName"])
		if content["kind"] != "session" || node == "" || name == "" || seenSessions[node+"/"+name] {
			return nil, false
		}
		seenSessions[node+"/"+name] = true
		return &Node{ID: id, Content: Content{Kind: KindSession, Node: node, Name: name}}, true
	case "branch":
		dir, _ := str(m["dir"])
		ratio, okRatio := num(m["ratio"])
		if (dir != string(Row) && dir != string(Col)) || !okRatio {
			return nil, false
		}
		a, ok := parseNode(m["a"], seenIDs, seenSessions)
		if !ok {
			return nil, false
		}
		b, ok := parseNode(m["b"], seenIDs, seenSessions)
		if !ok {
			return nil, false
		}
		return &Node{ID: id, Dir: Dir(dir), Ratio: ClampRatio(ratio), A: a, B: b}, true
	}
	return nil, false
}

// splitJSON is the page's JSON of a node, whose fields come in the order the
// page writes them.
type splitJSON struct {
	Type    string       `json:"type"`
	ID      string       `json:"id"`
	Content *contentJSON `json:"content,omitempty"`
	Dir     Dir          `json:"dir,omitempty"`
	Ratio   *float64     `json:"ratio,omitempty"`
	A       *splitJSON   `json:"a,omitempty"`
	B       *splitJSON   `json:"b,omitempty"`
}

type contentJSON struct {
	Kind        ContentKind `json:"kind"`
	NodeID      string      `json:"nodeId,omitempty"`
	SessionName string      `json:"sessionName,omitempty"`
}

func nodeJSON(n *Node) *splitJSON {
	if n.IsLeaf() {
		return &splitJSON{Type: "leaf", ID: n.ID, Content: &contentJSON{n.Content.Kind, n.Content.Node, n.Content.Name}}
	}
	return &splitJSON{Type: "branch", ID: n.ID, Dir: n.Dir, Ratio: &n.Ratio, A: nodeJSON(n.A), B: nodeJSON(n.B)}
}

// Split is the binary tree of the Agents window: up to MaxPanes leaves, each a
// session or a draft of a new one, and the leaf with focus. It is the single
// owner of the layout; the open session of the window follows the focused
// leaf, which the shell keeps in step with Content.Key.
type Split struct {
	// Root and Focused are what views bind to. They change together through
	// the methods; a view that reads both between the two writes finds a
	// focused id that is not in the tree and takes FocusedLeaf's fallback.
	Root    *ui.Signal[*Node]
	Focused *ui.Signal[string]

	st   *store.Store
	seq  int
	save debounce
}

// NewSplit makes the split of the device's store, as it was left or one empty
// leaf.
func NewSplit(st *store.Store, after After) *Split {
	s := &Split{st: st}
	s.save = debounce{after: after, save: s.store}
	state := SplitState{}
	if text, ok := st.Local.Get(SplitStorageKey); ok {
		if raw, ok := decode(text); ok {
			state, ok = SplitOf(raw)
			if ok {
				s.syncSeq(state.Root)
			}
		}
	}
	if state.Root == nil {
		state = s.fresh()
	}
	s.Root, s.Focused = ui.NewSignal(state.Root), ui.NewSignal(state.Focused)
	return s
}

var (
	splitsMu sync.Mutex
	splits   = map[*ui.Context]*Split{}
)

// UseSplit returns the split of the window whose view is being made, dropped
// as the window closes.
func UseSplit() *Split {
	splitsMu.Lock()
	defer splitsMu.Unlock()
	c := ui.Current()
	if _, ok := splits[c]; !ok {
		splits[c] = NewSplit(store.Use(), afterOf())
		onPageHide(splits[c].Flush)
		screen.OnClose(c, func() { splitsMu.Lock(); delete(splits, c); splitsMu.Unlock() })
	}
	return splits[c]
}

func (s *Split) nextID() string {
	s.seq++
	return "p" + strconv.Itoa(s.seq)
}

// syncSeq moves the counter past the ids a stored tree has.
func (s *Split) syncSeq(n *Node) {
	if rest, ok := strings.CutPrefix(n.ID, "p"); ok {
		if v, err := strconv.Atoi(rest); err == nil {
			s.seq = max(s.seq, v)
		}
	}
	if !n.IsLeaf() {
		s.syncSeq(n.A)
		s.syncSeq(n.B)
	}
}

func (s *Split) fresh() SplitState {
	id := s.nextID()
	return SplitState{&Node{ID: id, Content: Content{Kind: KindNew}}, id}
}

// store writes the tree under the page's key.
func (s *Split) store() {
	root := nodeJSON(stripHints(s.Root.Peek()))
	s.st.Local.Set(SplitStorageKey, jsonText(struct {
		Root      *splitJSON `json:"root"`
		FocusedID string     `json:"focusedId"`
	}{root, s.Focused.Peek()}))
}

// Flush stores what a change within the last moment has not stored yet, for
// the page going away.
func (s *Split) Flush() { s.save.Flush() }

func (s *Split) set(root *Node, focused string) {
	s.Root.Set(root)
	s.Focused.Set(focused)
	s.save.change()
}

func (s *Split) setFocused(id string) {
	s.Focused.Set(id)
	s.save.change()
}

// FocusedLeaf is the leaf with focus.
func (s *Split) FocusedLeaf() *Node { return FocusedLeaf(s.Root.Get(), s.Focused.Get()) }

// FocusedContent is what the focused leaf shows.
func (s *Split) FocusedContent() Content { return s.FocusedLeaf().Content }

// PaneFocused reports whether the pane takes shortcuts and Esc: a view
// outside the split stage (paneID empty) or a single pane always does.
func (s *Split) PaneFocused(paneID string) bool {
	return paneID == "" || s.Root.Get().IsLeaf() || s.Focused.Get() == paneID
}

// Focus gives focus to the pane if it is in the tree.
func (s *Split) Focus(paneID string) {
	if s.Focused.Peek() != paneID && FindLeaf(s.Root.Peek(), paneID) != nil {
		s.setFocused(paneID)
	}
}

// focusOpen focuses the leaf already showing content when it is a session open
// elsewhere in the tree, and says whether there was one.
func (s *Split) focusOpen(root *Node, content Content) (string, bool) {
	if content.Kind != KindSession {
		return "", false
	}
	l := FindSessionLeaf(root, content.Node, content.Name)
	if l == nil {
		return "", false
	}
	if s.Focused.Peek() != l.ID {
		s.setFocused(l.ID)
	}
	return l.ID, true
}

// SplitOpts are the options of Split.
type SplitOpts struct {
	// Content is what the new leaf shows; a draft without hints when zero.
	Content Content
	// Before puts the new leaf before the split one, left or above.
	Before bool
}

// Split splits the pane along dir, with a new leaf after it (before with
// opts.Before), and focuses the new leaf. A session open elsewhere in the tree
// is focused instead, without a copy. It returns the id of the leaf focused,
// or "" when the tree is full or has no such pane.
func (s *Split) Split(paneID string, dir Dir, opts SplitOpts) string {
	root := s.Root.Peek()
	content := opts.Content
	if content.Kind == "" {
		content.Kind = KindNew
	}
	if id, ok := s.focusOpen(root, content); ok {
		return id
	}
	if CountLeaves(root) >= MaxPanes {
		return ""
	}
	target := FindLeaf(root, paneID)
	if target == nil {
		return ""
	}
	added := &Node{ID: s.nextID(), Content: content}
	branch := &Node{ID: s.nextID(), Dir: dir, Ratio: 0.5, A: target, B: added}
	if opts.Before {
		branch.A, branch.B = added, target
	}
	s.set(replaceNode(root, paneID, branch), added.ID)
	return added.ID
}

// Replace shows content in the pane and focuses it. A session open in another
// leaf is focused instead, without a copy. It returns the id of the leaf
// focused.
func (s *Split) Replace(paneID string, content Content) string {
	root := s.Root.Peek()
	if id, ok := s.focusOpen(root, content); ok {
		return id
	}
	target := FindLeaf(root, paneID)
	if target == nil {
		return s.Focused.Peek()
	}
	next := *target
	next.Content = content
	s.set(replaceNode(root, paneID, &next), paneID)
	return paneID
}

// OpenSession opens a session in the tree: focuses it if already open, else
// replaces the focused leaf.
func (s *Split) OpenSession(node, name string) string {
	return s.Replace(s.Focused.Peek(), Content{Kind: KindSession, Node: node, Name: name})
}

// OpenNew replaces the focused leaf with a draft of a new session.
func (s *Split) OpenNew(hints Hints) string {
	return s.Replace(s.Focused.Peek(), Content{Kind: KindNew, Hints: hints})
}

// OpenBeside opens a session in a new split to the right of the focused pane,
// or focuses it if already open; "" when the tree is full.
func (s *Split) OpenBeside(node, name string) string {
	return s.Split(s.Focused.Peek(), Row, SplitOpts{Content: Content{Kind: KindSession, Node: node, Name: name}})
}

// Close closes the pane and collapses its parent branch; nothing happens when
// it is the only one.
func (s *Split) Close(paneID string) {
	root := s.Root.Peek()
	if root.IsLeaf() {
		return
	}
	next, fallback := removeMatching(root, func(l *Node) bool { return l.ID == paneID })
	if next == nil || next == root {
		return
	}
	s.set(next, s.stillFocused(next, fallback))
}

// stillFocused is the focused id if root still has it, else the fallback of
// the removal, else the first leaf.
func (s *Split) stillFocused(root *Node, fallback string) string {
	if focused := s.Focused.Peek(); FindLeaf(root, focused) != nil {
		return focused
	}
	if fallback != "" {
		return fallback
	}
	return FirstLeaf(root).ID
}

// SetRatio changes a branch's ratio, kept within [0.15, 0.85].
func (s *Split) SetRatio(branchID string, ratio float64) {
	root := s.Root.Peek()
	if next := withRatio(root, branchID, ClampRatio(ratio)); next != root {
		s.Root.Set(next)
		s.save.change()
	}
}

// ForgetNode collapses every leaf showing a session of a deleted node.
func (s *Split) ForgetNode(node string) {
	s.forget(func(l *Node) bool { return l.Content.Kind == KindSession && l.Content.Node == node })
}

// ForgetSession collapses every leaf showing a deleted session.
func (s *Split) ForgetSession(node, name string) {
	s.forget(func(l *Node) bool {
		return l.Content.Kind == KindSession && l.Content.Node == node && l.Content.Name == name
	})
}

// forget removes the leaves pred accepts; the last pane gone leaves a draft of
// a new session.
func (s *Split) forget(pred func(*Node) bool) {
	root := s.Root.Peek()
	next, fallback := removeMatching(root, pred)
	switch next {
	case root:
	case nil:
		fresh := s.fresh()
		s.set(fresh.Root, fresh.Focused)
	default:
		s.set(next, s.stillFocused(next, fallback))
	}
}

// Reset leaves one draft of a new session and forgets the stored tree, for
// signing out.
func (s *Split) Reset() {
	s.seq = 0
	fresh := s.fresh()
	s.set(fresh.Root, fresh.Focused)
	s.save.drop()
	s.st.Local.Remove(SplitStorageKey)
}
