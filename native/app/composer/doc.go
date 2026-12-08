package composer

import (
	"regexp"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// token is a delegation or session link of the raw text, as
// web/src/lib/delegationTokens.ts parses it: [#label](trizano-delegate://
// node/agent?ws=workspace) or [@label](trizano-session://node/sessions/id).
type token struct {
	session    bool
	raw, label string
	node       string
	// agent and workspace of a delegation, name of a session.
	agent, workspace, name string
}

// tokenRE is TOKEN_RE.
var tokenRE = regexp.MustCompile(`\[#([^\]]+)\]\(trizano-delegate://([^/\s)]+)/([^?\s)]+)(?:\?ws=([^\s)]+))?\)|\[@([^\]]+)\]\(trizano-session://([^/\s)]+)/(sessions/[^\s)]+)\)`)

// segment is plain text, or a token when tok is set.
type segment struct {
	text string
	tok  *token
}

// segments is parseDelegationSegments: text split into plain spans and
// tokens.
func segments(text string) []segment {
	var out []segment
	at := 0
	for _, m := range tokenRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > at {
			out = append(out, segment{text: text[at:m[0]]})
		}
		g := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[m[2*i]:m[2*i+1]]
		}
		t := &token{raw: text[m[0]:m[1]]}
		if m[2] >= 0 {
			t.label, t.node, t.agent, t.workspace = g(1), g(2), g(3), g(4)
		} else {
			t.session, t.label, t.node, t.name = true, g(5), g(6), g(7)
		}
		out = append(out, segment{tok: t})
		at = m[1]
	}
	if at < len(text) {
		out = append(out, segment{text: text[at:]})
	}
	return out
}

// A chip is DelegationBadge in the 15px input: an icon size-3.5, gap-0.5,
// the label at 0.9em in medium, at most max-w-72 wide, unframed.
const (
	chipFont = 13.5 // 0.9em of 15
	chipIcon = 14   // size-3.5
	chipGap  = 2    // gap-0.5
	chipMaxW = 288  // max-w-72
	// chipHeight is about the 15px font's ascent, so that a line with a
	// chip keeps its 21; chipDrop draws it that much lower than its box,
	// which sits on the baseline, to center it on the line.
	chipHeight = 17 // the ascent of 15px text, rounded
	chipDrop   = 3  // half the descent, rounded, as the spike measured
)

var chipStyle = s.Of(s.Font(theme.Font), s.FontSize(chipFont), s.FontWeight(s.Medium))

// chip is the attachment a token shows as in the editor: one U+FFFC rune
// drawn as the badge, holding the token.
func chip(t *token) *richtext.Attachment {
	label := ui.ShapeText(t.label, chipStyle, 0)
	textW := min(label.Width, chipMaxW-chipIcon-chipGap)
	if textW < label.Width {
		label = ui.ShapeText(truncate(t.label, textW), chipStyle, 0)
	}
	color := theme.Delegation
	if t.session {
		color = theme.SessionLink
	}
	return &richtext.Attachment{
		Name: t.label, Data: t, Width: chipIcon + chipGap + textW, Height: chipHeight,
		Draw: func(p *ui.Painter, r ui.Rect) {
			mid := r.Y + chipDrop + r.H/2
			box := ui.Rect{X: r.X, Y: mid - chipIcon/2, W: chipIcon, H: chipIcon}
			if t.session {
				p.Icon(icon.MessageSquare, box, color)
			} else {
				icon.PaintAgent(p, t.agent, box, color)
			}
			p.Text(label, r.X+chipIcon+chipGap, mid-label.Height/2, color)
		},
	}
}

// truncate cuts str to fit w in a chip, with an ellipsis, as CSS's
// truncate does.
func truncate(str string, w float32) string {
	r := []rune(str)
	for n := len(r) - 1; n > 0; n-- {
		if cut := string(r[:n]) + "…"; ui.ShapeText(cut, chipStyle, 0).Width <= w {
			return cut
		}
	}
	return "…"
}

// rawToText is rawToDoc: a paragraph a line, its links as chips.
func rawToText(raw string) richtext.Text {
	var paras []richtext.Paragraph
	for _, line := range strings.Split(raw, "\n") {
		var p richtext.Paragraph
		for _, seg := range segments(line) {
			if seg.tok == nil {
				p.Runs = append(p.Runs, richtext.Run{Text: seg.text})
			} else {
				p.Runs = append(p.Runs, richtext.Run{Text: string(richtext.ObjectReplacement), Attributes: richtext.Attributes{Attachment: chip(seg.tok)}})
			}
		}
		paras = append(paras, p)
	}
	return richtext.TextOf(paras...)
}

// rawOf is what rune r of a run is in the raw text: a chip's link, or the
// rune itself.
func rawOf(run richtext.Run, r rune) string {
	if a := run.Attributes.Attachment; r == richtext.ObjectReplacement && a != nil {
		return a.Data.(*token).raw
	}
	return string(r)
}

// textToRaw is docToRaw over the runes from start to end of t: the raw
// text, and where rune pos of t falls in it, in runes of the raw text.
func textToRaw(t richtext.Text, start, end, pos int) (string, int) {
	var b strings.Builder
	caret, n := 0, 0
	for at, run := range t.Runs(start, end) {
		for _, r := range run.Text {
			raw := rawOf(run, r)
			b.WriteString(raw)
			n += utf8.RuneCountInString(raw)
			if at++; at <= pos {
				caret = n
			}
		}
	}
	return b.String(), caret
}

// rawToPos is rawToPos: the rune of t at a rune offset of its raw text;
// one inside a link lands after its chip.
func rawToPos(t richtext.Text, caret int) int {
	rest := caret
	for at, run := range t.Runs(0, t.Len()) {
		for _, r := range run.Text {
			if rest <= 0 {
				return at
			}
			rest -= utf8.RuneCountInString(rawOf(run, r))
			at++
		}
	}
	return t.Len()
}
