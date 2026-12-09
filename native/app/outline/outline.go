// Package outline is the structure of a document as a tree: what the IDE's
// outline view shows. A tree knows nothing of where it came from, so a
// language server's document symbols can fill the same nodes later; for now
// Markdown makes the only kind, the heading.
package outline

// Kind is what a node stands for.
type Kind uint8

const (
	// Heading is a Markdown heading, of Node.Level. Kinds of code (functions,
	// classes, variables) join it here once a language server names them.
	Heading Kind = iota + 1
)

// Node is a part of a document.
type Node struct {
	Name string
	Kind Kind
	// Level is a heading's, from 1 to 6.
	Level int
	// Start and End are the byte offsets of the node's whole extent: a
	// heading's runs to the next heading of its level or above, or to the
	// end of the text. Line is the one from 1 the node starts on, EndLine
	// the one its last byte is on.
	Start, End    int
	Line, EndLine int
	// Anchor is the slug the rendered text's heading goes by, which a
	// preview scrolls to.
	Anchor   string
	Children []*Node
}

// At returns the deepest node whose extent holds offset, nil where none
// does, such as before the first heading. Where two nodes meet, it is the
// later one.
func At(nodes []*Node, offset int) *Node { return last(Path(nodes, offset)) }

// AtLine is At for a line from 1.
func AtLine(nodes []*Node, line int) *Node { return last(PathLine(nodes, line)) }

// Path is the nodes from a top one down to the deepest that holds offset.
func Path(nodes []*Node, offset int) []*Node {
	return path(nodes, func(n *Node) bool { return n.Start <= offset && offset <= n.End })
}

// PathLine is Path for a line from 1.
func PathLine(nodes []*Node, line int) []*Node {
	return path(nodes, func(n *Node) bool { return n.Line <= line && line <= n.EndLine })
}

func path(nodes []*Node, holds func(*Node) bool) []*Node {
	var found *Node
	for _, n := range nodes {
		if holds(n) {
			found = n
		}
	}
	if found == nil {
		return nil
	}
	return append([]*Node{found}, path(found.Children, holds)...)
}

func last(path []*Node) *Node {
	if len(path) == 0 {
		return nil
	}
	return path[len(path)-1]
}

// Flatten lists the nodes depth first, in document order.
func Flatten(nodes []*Node) []*Node {
	var out []*Node
	for _, n := range nodes {
		out = append(out, n)
		out = append(out, Flatten(n.Children)...)
	}
	return out
}
