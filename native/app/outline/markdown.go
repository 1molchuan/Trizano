package outline

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// extensions are what the rendered Markdown knows (app/markdown), and front
// matter, which is no heading and whose lines are none either.
const extensions = parser.GFM | parser.ExtFootnotes | parser.ExtMath | parser.ExtDollarMath | parser.ExtFrontmatter

// Markdown returns the headings of text as a tree in document order. A
// heading is what the renderer's parser takes for one, so the "#" of a code
// block or of front matter is none, and its name is its text without the
// marks of emphasis, links and code.
func Markdown(text string) []*Node {
	doc := parser.New(extensions)
	doc.Set(text)
	starts := lineStarts(text)
	lineOf := func(offset int) int { return sort.SearchInts(starts, offset+1) }

	var roots []*Node
	// open are the headings whose sections are not over, outermost first.
	var open []*Node
	// seen counts the anchors taken, as the renderer counts them to tell
	// headings of one name apart, empty ones included.
	seen := map[string]int{}
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Heading {
			continue
		}
		plain := parser.PlainText(doc.Inlines(i))
		slug := markdown.Slug(plain)
		anchor := slug
		for _, taken := seen[anchor]; taken; _, taken = seen[anchor] {
			seen[slug]++
			anchor = slug + "-" + strconv.Itoa(seen[slug])
		}
		seen[anchor] = 0
		name := strings.Join(strings.Fields(plain), " ")
		if name == "" {
			continue
		}
		n := &Node{Name: name, Kind: Heading, Level: b.Level, Start: b.Start, End: len(text), Line: lineOf(b.Start), Anchor: anchor}
		for len(open) > 0 && open[len(open)-1].Level >= n.Level {
			closeAt(open[len(open)-1], n.Start, lineOf)
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			parent := open[len(open)-1]
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
		open = append(open, n)
	}
	for _, n := range open {
		closeAt(n, len(text), lineOf)
	}
	return roots
}

// closeAt ends n's section where the next heading starts, whose line is not
// the section's own.
func closeAt(n *Node, end int, lineOf func(int) int) {
	n.End = end
	n.EndLine = max(n.Line, lineOf(max(n.Start, end-1)))
}

// lineStarts are the offsets lines start at, the first at 0.
func lineStarts(text string) []int {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}
