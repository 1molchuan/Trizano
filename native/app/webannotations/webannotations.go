// Package webannotations keeps the notes a person took on a web page in the
// browser pane (web/src/state/webAnnotations.ts and lib/webAnnotations.ts),
// each of an element or a region of it, with a screenshot, to go before
// their next message: in memory, by the scope they were taken in, as
// "<node>/sessions/<id>".
package webannotations

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Rect is a box in the page's own pixels.
type Rect struct{ X, Y, Width, Height float32 }

// Element is what the page told of an element.
type Element struct{ Tag, Text, Selector, Component, Source string }

// Attachment is the screenshot the node stored.
type Attachment struct {
	ID, Name, MimeType string
	Size               int64
}

// Annotation is a note on a page: on Element when a point was clicked, else
// on the region Bounds, whose hits are Items under AncestorSelector.
type Annotation struct {
	ID               string
	TabName, URL     string
	ViewportW        int
	ViewportH        int
	DPR              float32
	Bounds           Rect
	Element          *Element
	AncestorSelector string
	Items            []Element
	Comment          string
	Attachment       *Attachment
	// IncludeScreenshot says Attachment goes with the message.
	IncludeScreenshot bool
}

var (
	scopes = map[string]*ui.Signal[[]*Annotation]{}
	seq    int
)

// Of is the annotations of a scope, in the order they were taken. Call it
// on the main thread.
func Of(scope string) *ui.Signal[[]*Annotation] {
	sig, ok := scopes[scope]
	if !ok {
		sig = ui.NewSignalFunc[[]*Annotation](nil, slices.Equal)
		scopes[scope] = sig
	}
	return sig
}

// Add takes a note, whose ID it makes.
func Add(scope string, a Annotation) {
	seq++
	a.ID = fmt.Sprintf("web-ann-%d", seq)
	sig := Of(scope)
	sig.Set(append(slices.Clip(sig.Peek()), &a))
}

// Remove lets the note of an id go.
func Remove(scope, id string) {
	sig := Of(scope)
	sig.Set(slices.DeleteFunc(slices.Clone(sig.Peek()), func(a *Annotation) bool { return a.ID == id }))
}

// RemoveScreenshot keeps the note of an id without its screenshot.
func RemoveScreenshot(scope, id string) {
	sig := Of(scope)
	next := slices.Clone(sig.Peek())
	for i, a := range next {
		if a.ID == id {
			c := *a
			c.IncludeScreenshot = false
			next[i] = &c
		}
	}
	sig.Set(next)
}

// Clear lets all of a scope's notes go.
func Clear(scope string) { Of(scope).Set(nil) }

// Title is what a note is of: its element, or the size of its region.
func Title(a *Annotation) string {
	if a.Element != nil {
		return "<" + a.Element.Tag + ">" + quoted(a.Element.Text)
	}
	return fmt.Sprintf("框选区域 %d×%d", round(a.Bounds.Width), round(a.Bounds.Height))
}

// Detail is where a note is: its element's source or selector, or the
// region's ancestor, else how many elements it holds (count).
func Detail(a *Annotation, count string) string {
	if a.Element != nil {
		return cmpOr(a.Element.Source, a.Element.Selector)
	}
	if anc := meaningfulAncestor(a.AncestorSelector); anc != "" {
		return anc
	}
	return strconv.Itoa(len(a.Items)) + count
}

func quoted(text string) string {
	if text == "" {
		return ""
	}
	return ` "` + text + `"`
}

// round is JavaScript's Math.round.
func round(v float32) int { return int(math.Floor(float64(v) + 0.5)) }

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// meaningfulAncestor is the selector, or "" for the page's body or html,
// which tell nothing.
func meaningfulAncestor(selector string) string {
	s := strings.TrimSpace(selector)
	if l := strings.ToLower(s); l == "body" || l == "html" {
		return ""
	}
	return s
}

func formatDPR(dpr float32) string {
	if dpr <= 0 {
		dpr = 1
	}
	return strconv.FormatFloat(math.Floor(float64(dpr)*100+0.5)/100, 'f', -1, 64) + "x"
}

// ForPrompt puts the notes before the person's words, as the agent is to
// read them, and returns the screenshots that go with the message, which
// the text names by their order.
func ForPrompt(anns []*Annotation, text string) (string, []*Attachment) {
	text = strings.TrimSpace(text)
	if len(anns) == 0 {
		return text, nil
	}
	var (
		shots    []*Attachment
		sections []string
		last     string
		entries  []string
	)
	flush := func() {
		if last != "" {
			sections = append(sections, last+"\n\n"+strings.Join(entries, "\n\n"))
			entries = nil
		}
	}
	for i, a := range anns {
		header := fmt.Sprintf("[网页批注] %s (%d×%d@%s)", a.URL, a.ViewportW, a.ViewportH, formatDPR(a.DPR))
		if header != last {
			flush()
			last = header
		}
		suffix := ""
		if a.IncludeScreenshot && a.Attachment != nil {
			shots = append(shots, a.Attachment)
			suffix = fmt.Sprintf("（见附图 #%d）", len(shots))
		}
		var lines []string
		if el := a.Element; el != nil {
			lines = append(lines, fmt.Sprintf("#%d <%s>%s%s", i+1, el.Tag, quoted(el.Text), suffix))
			switch {
			case el.Source != "":
				comp := ""
				if el.Component != "" {
					comp = " (" + el.Component + ")"
				}
				lines = append(lines, "- 源码："+el.Source+comp)
			case el.Component != "":
				lines = append(lines, "- 组件："+el.Component)
			}
			if el.Selector != "" {
				lines = append(lines, "- 选择器："+el.Selector)
			}
		} else {
			lines = append(lines, fmt.Sprintf("#%d [框选区域 %d×%d]%s", i+1, round(a.Bounds.Width), round(a.Bounds.Height), suffix))
			var hits []string
			for _, it := range a.Items {
				hits = append(hits, it.Tag+quoted(it.Text))
			}
			summary, anc := strings.Join(hits, "、"), meaningfulAncestor(a.AncestorSelector)
			switch {
			case anc != "" && summary != "":
				lines = append(lines, "- 命中："+anc+"（"+summary+"）")
			case anc != "":
				lines = append(lines, "- 命中："+anc)
			case summary != "":
				lines = append(lines, "- 命中："+summary)
			}
		}
		if c := strings.TrimSpace(a.Comment); c != "" {
			lines = append(lines, "- 意见："+c)
		}
		entries = append(entries, strings.Join(lines, "\n"))
	}
	flush()
	body := strings.Join(sections, "\n\n")
	if text != "" {
		body += "\n\n" + text
	}
	return body, shots
}

// Outgoing puts the notes of a scope before the words of a message
// (ForPrompt), and returns the ids of their screenshots, which go before
// the message's own attachments, and sent, which lets the notes go once the
// message went: notes taken meanwhile stay for the next.
func Outgoing(scope, text string) (words string, shots []string, sent func()) {
	anns := Of(scope).Peek()
	words, atts := ForPrompt(anns, text)
	for _, a := range atts {
		shots = append(shots, a.ID)
	}
	return words, shots, func() {
		for _, a := range anns {
			Remove(scope, a.ID)
		}
	}
}

// Shots are the ids of the screenshots that go with the notes of a scope.
func Shots(scope string) []string {
	_, atts := ForPrompt(Of(scope).Peek(), "")
	var ids []string
	for _, a := range atts {
		ids = append(ids, a.ID)
	}
	return ids
}
