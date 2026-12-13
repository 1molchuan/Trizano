// Adapted from github.com/Licoy/huncrow internal/vim/edit.go, edit_chars.go, edit_lines.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"slices"
	"strings"
	"unicode"
)

type RegisterKind uint8

const (
	RegisterEmpty RegisterKind = iota
	RegisterCharacterwise
	RegisterLinewise
)

// Register is the Vim register, kept on the system clipboard by the host. A
// linewise value contains LF between stored lines and needs no terminal LF to
// identify it as linewise.
type Register struct {
	Kind RegisterKind
	Text string
}

// Change replaces [Start, End) of the text read with Text, and leaves the
// selection After.
type Change struct {
	Start, End int
	Text       string
	After      Selection
}

// EditRequest combines a parsed edit with its target in the same snapshot.
type EditRequest struct {
	Request
	Target Target
}

// EditPlan describes one edit, a yank, or a no-op. When OpenLine is set, the
// host supplies the resulting caret from its OpenLine operation.
type EditPlan struct {
	Change    *Change
	Register  *Register
	Selection Selection
	Mode      Mode
	OpenLine  EditCommand
}

// PlanEdit computes a complete edit without modifying the snapshot or register.
func PlanEdit(frame Frame, op EditRequest, reg Register) (EditPlan, error) {
	text := &targetText{Text: frame.Text}
	switch {
	case op.Operator != OperatorNone || op.Edit == EditDeleteChar:
		return text.planOperator(frame, op)
	case op.Edit == EditPutAfter || op.Edit == EditPutBefore:
		return text.planPut(op, reg)
	case op.Edit == EditJoin:
		return text.planJoin(op)
	case op.Edit == EditReplaceChar || op.Edit == EditToggleCase:
		return text.planTransform(op)
	case op.Edit == EditOpenBelow || op.Edit == EditOpenAbove:
		if op.HasCount {
			return EditPlan{}, commandError(UnsupportedCount)
		}
		return EditPlan{Mode: Insert, OpenLine: op.Edit}, nil
	}
	return EditPlan{}, commandError(UnknownCommand)
}

func (text *targetText) coveredLines(target Target) (first, last int) {
	span := target.Span
	first, last = text.LineOf(span.Start), text.LineOf(span.End)
	if span.End > span.Start && span.End == text.LineStart(last) && !target.includesFinalEmpty {
		last--
	}
	return first, last
}

func (text *targetText) planOperator(frame Frame, op EditRequest) (EditPlan, error) {
	operator := op.Operator
	if op.Edit == EditDeleteChar {
		operator = OperatorDelete
	}
	if op.Target.Kind == Linewise {
		return text.planLineOperator(frame, op)
	}
	span := op.Target.Span
	reg := &Register{Kind: RegisterCharacterwise, Text: text.Slice(span.Start, span.End)}
	switch operator {
	case OperatorYank:
		return EditPlan{Register: reg, Selection: caret(text.endpoint(span.Start, true).Start), Mode: Normal}, nil
	case OperatorChange:
		if span.Start == span.End {
			reg = nil
		}
		return text.editPlan(span, "", EditPlan{Register: reg, Selection: caret(span.Start), Mode: Insert}), nil
	default:
		if span.Start == span.End {
			if isVisual(op.Mode) {
				return EditPlan{Selection: caret(span.Start), Mode: Normal}, nil
			}
			return EditPlan{Selection: frame.Primary, Mode: op.Mode}, nil
		}
		plan := text.normalChange(span, "", 0)
		plan.Register = reg
		return plan, nil
	}
}

func (text *targetText) editPlan(span Span, replacement string, plan EditPlan) EditPlan {
	// The native buffer drops identical replacements from its history.
	if span.End-span.Start != len(replacement) || text.Slice(span.Start, span.End) != replacement {
		plan.Change = &Change{Start: span.Start, End: span.End, Text: replacement, After: plan.Selection}
	}
	return plan
}

func caret(offset int) Selection { return Selection{Anchor: offset, Head: offset} }

// normalChange locates the caret in the resulting line. A replacement can
// merge adjacent clusters, and an offset at end of line may need to move left.
func (text *targetText) normalChange(span Span, replacement string, at int) EditPlan {
	before, after := replacement[:at], replacement[at:]
	start := text.LineStart(text.LineOf(span.Start))
	if lf := strings.LastIndexByte(before, '\n'); lf >= 0 {
		start = span.Start + lf + 1
		before = before[lf+1:]
	} else {
		before = text.Slice(start, span.Start) + before
	}
	if lf := strings.IndexByte(after, '\n'); lf >= 0 {
		after = after[:lf]
	} else {
		after += text.Slice(span.End, text.LineEnd(text.LineOf(span.End)))
	}
	bounds := graphemeBoundaries(before + after)
	index, found := slices.BinarySearch(bounds, len(before))
	if !found {
		index--
	}
	index = min(index, max(0, len(bounds)-2))
	return text.editPlan(span, replacement, EditPlan{Selection: caret(start + bounds[index]), Mode: Normal})
}

func (text *targetText) planTransform(op EditRequest) (EditPlan, error) {
	replace := op.Edit == EditReplaceChar
	span := op.Target.Span
	if isVisual(op.Mode) {
		return text.planVisualTransform(op), nil
	}
	origin := text.point(span.Start)
	remaining := origin.line.count() - origin.index
	count := max(1, op.Count)
	if replace && count > remaining {
		return EditPlan{}, commandError(NoMatch)
	}
	count = min(count, remaining)
	span.End = origin.line.start + origin.line.bounds[origin.index+count]
	if replace {
		replacement := strings.Repeat(op.CharArg, count)
		return text.normalChange(span, replacement, len(replacement)-len(op.CharArg)), nil
	}
	replacement := toggleCase(text.Slice(span.Start, span.End))
	return text.normalChange(span, replacement, len(replacement)), nil
}

func (text *targetText) planVisualTransform(op EditRequest) EditPlan {
	span := op.Target.Span
	content := text.Slice(span.Start, span.End)
	if op.Edit == EditReplaceChar {
		return text.normalChange(span, replaceClusters(content, op.CharArg), 0)
	}
	head := visualStart(op.Target) - span.Start
	before, after := toggleCase(content[:head]), toggleCase(content[head:])
	return text.normalChange(span, before+after, len(before))
}

func replaceClusters(content, value string) string {
	var result strings.Builder
	for rest := content; ; {
		line, next, hasLF := strings.Cut(rest, "\n")
		result.WriteString(strings.Repeat(value, len(graphemeBoundaries(line))-1))
		if !hasLF {
			return result.String()
		}
		result.WriteByte('\n')
		rest = next
	}
}

func toggleCase(text string) string {
	return strings.Map(func(r rune) rune {
		if lower := unicode.ToLower(r); lower != r {
			return lower
		}
		return unicode.ToUpper(r)
	}, text)
}

func (text *targetText) planLineOperator(frame Frame, op EditRequest) (EditPlan, error) {
	_, last := text.coveredLines(op.Target)
	span := op.Target.Span
	reg := &Register{Kind: RegisterLinewise, Text: text.Slice(span.Start, text.LineEnd(last))}
	following := last+1 < text.LineCount()
	switch op.Operator {
	case OperatorChange:
		replacement := ""
		if following {
			replacement = "\n"
		}
		return text.editPlan(span, replacement, EditPlan{Register: reg, Selection: caret(span.Start), Mode: Insert}), nil
	case OperatorDelete:
		return text.planLineDelete(span, reg, following), nil
	default:
		return EditPlan{Register: reg, Selection: caret(text.lineYankCaret(frame, op)), Mode: Normal}, nil
	}
}

func (text *targetText) planLineDelete(span Span, reg *Register, following bool) EditPlan {
	at := span.Start
	first := text.LineOf(span.Start)
	switch {
	case first > 0 && (!following || span.End == text.Len()):
		previous := text.line(first - 1)
		at = previous.firstNonBlank().character().offset()
		if !following {
			span.Start = previous.end().offset()
		}
	case following:
		next := text.line(text.LineOf(span.End))
		at += next.firstNonBlank().character().offset() - next.start
	}
	if span.Start == span.End {
		return EditPlan{Selection: caret(at), Mode: Normal}
	}
	return text.editPlan(span, "", EditPlan{Register: reg, Selection: caret(at), Mode: Normal})
}

func (text *targetText) lineYankCaret(frame Frame, op EditRequest) int {
	if isVisual(op.Mode) {
		return text.endpoint(visualStart(op.Target), true).Start
	}
	if op.Motion == MotionUp {
		return op.Target.Cursor.Head
	}
	origin := text.point(frame.Primary.Head)
	first := text.LineOf(op.Target.Span.Start)
	if first == origin.line.number {
		return origin.character().offset()
	}
	return text.line(first).firstNonBlank().character().offset()
}

func visualStart(target Target) int {
	if target.Kind == Linewise && target.Cursor.Head < target.Cursor.Anchor {
		return target.Cursor.Head
	}
	return target.Span.Start
}

func (text *targetText) planPut(op EditRequest, reg Register) (EditPlan, error) {
	if reg.Kind == RegisterEmpty || reg.Kind == RegisterCharacterwise && reg.Text == "" {
		return EditPlan{}, commandError(NoRegister)
	}
	origin := text.point(op.Target.Span.Start)
	if reg.Kind == RegisterLinewise {
		return text.planLinePut(origin, op, reg.Text), nil
	}
	return text.planCharPut(origin, op, reg.Text), nil
}

func (text *targetText) planCharPut(origin targetPoint, op EditRequest, value string) EditPlan {
	count := max(1, op.Count)
	at := origin.offset()
	if op.Edit == EditPutAfter {
		at = origin.after().offset()
	}
	replacement := strings.Repeat(value, count)
	head := 0
	// Vim leaves a multiline characterwise put at the first inserted line.
	if !strings.ContainsRune(value, '\n') {
		bounds := graphemeBoundaries(value)
		head = len(replacement) - len(value) + bounds[len(bounds)-2]
	}
	return text.normalChange(Span{at, at}, replacement, head)
}

func (text *targetText) planLinePut(origin targetPoint, op EditRequest, value string) EditPlan {
	count := max(1, op.Count)
	at := origin.line.start
	after := op.Edit == EditPutAfter
	atEOF := after && origin.line.number+1 == text.LineCount()
	if after {
		at = origin.line.end().offset()
		if !atEOF {
			at = text.LineStart(origin.line.number + 1)
		}
	}
	unit, head := value+"\n", 0
	if atEOF {
		unit, head = "\n"+value, 1
	}
	first, _, _ := strings.Cut(value, "\n")
	line := targetLine{content: first, bounds: graphemeBoundaries(first)}
	selection := caret(at + head + line.firstNonBlank().character().offset())
	return text.editPlan(Span{at, at}, strings.Repeat(unit, count), EditPlan{Selection: selection, Mode: Normal})
}

func (text *targetText) planJoin(op EditRequest) (EditPlan, error) {
	first, last := text.coveredLines(op.Target)
	if !isVisual(op.Mode) {
		last = first + min(max(2, op.Count)-1, text.lastNormalEditLine(first)-first)
	} else if first == last && last+1 < text.LineCount() {
		last++
	}
	if first == last {
		return EditPlan{Selection: caret(op.Target.Cursor.Head), Mode: Normal}, nil
	}
	span := Span{text.LineStart(first), text.LineEnd(last)}
	var joined strings.Builder
	joined.WriteString(text.Slice(span.Start, text.LineEnd(first)))
	seam := 0
	for line := first + 1; line <= last; line++ {
		right := strings.TrimLeft(text.Slice(text.LineStart(line), text.LineEnd(line)), " \t")
		seam = joined.Len()
		if needsJoinSpace(joined.String(), right) {
			joined.WriteByte(' ')
		}
		joined.WriteString(right)
	}
	return text.normalChange(span, joined.String(), seam), nil
}

func needsJoinSpace(left, right string) bool {
	if left == "" || right == "" || right[0] == ')' {
		return false
	}
	last := left[len(left)-1]
	return last != ' ' && last != '\t'
}
