package outline

import (
	"strings"
	"testing"
)

// shape writes a tree as "name(level)" with children in brackets.
func shape(nodes []*Node) string {
	var parts []string
	for _, n := range nodes {
		p := n.Name
		if len(n.Children) > 0 {
			p += "[" + shape(n.Children) + "]"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ",")
}

func TestHeadingForms(t *testing.T) {
	// "===" makes a level 1 heading, "---" a level 2; closing marks and the
	// marks of inline text are not part of the name.
	text := "# One\n\nSetext Two\n===\n\nSetext Three\n---\n\n#### Four ####\n\n##### **Bold** and `code` and [link](x)\n\n   ## Indented\n"
	got := Markdown(text)
	if want := "One,Setext Two[Setext Three[Four[Bold and code and link]],Indented]"; shape(got) != want {
		t.Fatalf("shape %s, want %s", shape(got), want)
	}
	if h := got[1]; h.Level != 1 || h.Line != 3 || h.Start != strings.Index(text, "Setext Two") {
		t.Fatalf("setext heading %+v", h)
	}
	if h := got[1].Children[0]; h.Level != 2 || h.Line != 6 {
		t.Fatalf("setext heading %+v", h)
	}
}

func TestNotHeadings(t *testing.T) {
	text := "---\ntitle: x\n# not a heading\n---\n\n# Real\n\n```sh\n# comment\n```\n\n    # indented code\n\n~~~\n## tilde\n~~~\n\n## After\n"
	got := Markdown(text)
	if shape(got) != "Real[After]" {
		t.Fatalf("shape %s", shape(got))
	}
	if got[0].Line != 6 {
		t.Fatalf("line %d", got[0].Line)
	}
}

func TestAtDeepest(t *testing.T) {
	text := "intro\n\n# A\n\ntext\n\n## A1\n\nmore\n\n### A1a\n\ndeep\n\n## A2\n\n# B\n\nend"
	nodes := Markdown(text)
	at := func(marker string) string {
		n := At(nodes, strings.Index(text, marker))
		if n == nil {
			return ""
		}
		return n.Name
	}
	for marker, want := range map[string]string{"intro": "", "text": "A", "more": "A1", "deep": "A1a", "# B": "B", "end": "B", "## A2": "A2"} {
		if got := at(marker); got != want {
			t.Errorf("at %q: %q, want %q", marker, got, want)
		}
	}
	if n := At(nodes, len(text)); n == nil || n.Name != "B" {
		t.Errorf("at the end: %+v", n)
	}
	if n := AtLine(nodes, 13); n == nil || n.Name != "A1a" {
		t.Errorf("at line 13: %+v", n)
	}
	a := nodes[0]
	if a.Line != 3 || a.EndLine != 16 || a.Children[0].Children[0].EndLine != 14 {
		t.Errorf("lines %d-%d, %d", a.Line, a.EndLine, a.Children[0].Children[0].EndLine)
	}
}

func TestAnchorsRepeat(t *testing.T) {
	got := Flatten(Markdown("# Setup\n\n## Setup\n\n## Setup\n\n# 你好 World\n"))
	var anchors []string
	for _, n := range got {
		anchors = append(anchors, n.Anchor)
	}
	if strings.Join(anchors, " ") != "setup setup-1 setup-2 你好-world" {
		t.Fatalf("anchors %q", anchors)
	}
}
