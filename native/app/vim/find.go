// Adapted from github.com/Licoy/huncrow internal/vim/find_motion.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import "strings"

func findCharacter(origin targetPoint, req Request, count int) (targetPoint, error) {
	step := 1
	if req.Direction == Backward {
		step = -1
	}
	for index := origin.index + step; index >= 0 && index < origin.line.count(); index += step {
		point := targetPoint{origin.line, index}
		if point.cluster() != req.CharArg {
			continue
		}
		if req.Till {
			point.index -= step
			if req.Motion == MotionRepeatFind && point.index == origin.index {
				continue
			}
		}
		count--
		if count == 0 {
			return point, nil
		}
	}
	return targetPoint{}, commandError(NoMatch)
}

const brackets = "()[]{}"

func (text *targetText) pairTarget(req Request, cursor CursorState, offset int) (Target, error) {
	origin := text.endpoint(offset, req.Mode == Normal)
	match, err := text.matchPair(origin)
	if err != nil {
		return Target{}, err
	}
	dest := text.endpoint(match, false)
	if isVisual(req.Mode) {
		anchor := origin
		if cursor.Anchor != origin.Start {
			anchor = text.endpoint(cursor.Anchor, false)
		}
		return text.visualSelection(req.Mode, CursorState{}, anchor, dest), nil
	}
	target := caretTarget(dest.Start)
	if req.Operator != OperatorNone {
		target.Span, target.Kind = text.pairOperatorSpan(origin, dest, req.Operator)
	}
	return target, nil
}

func (text *targetText) pairOperatorSpan(first, last rangeEndpoint, operator Operator) (Span, TargetKind) {
	if last.Start < first.Start {
		first, last = last, first
	}
	span := Span{first.Start, last.End}
	if operator != OperatorDelete || first.line == last.line {
		return span, Characterwise
	}
	// d-special: only blanks around the pair on its first and last lines.
	blank := func(s string) bool { return strings.Trim(s, " \t") == "" }
	if !blank(text.Slice(text.LineStart(first.line), first.Start)) || !blank(text.Slice(last.End, text.LineEnd(last.line))) {
		return span, Characterwise
	}
	return text.lineSpan(first.line, last.line), Linewise
}

// matchPair finds the bracket at or after the point on its line, and the one
// that closes or opens it.
func (text *targetText) matchPair(point rangeEndpoint) (int, error) {
	rest := text.Slice(point.Start, text.LineEnd(point.line))
	at := strings.IndexAny(rest, brackets)
	if at < 0 {
		return 0, commandError(NoMatch)
	}
	offset, bracket := point.Start+at, strings.IndexByte(brackets, rest[at])
	step := 1
	if bracket%2 != 0 {
		step = -1
	}
	open, closing := brackets[bracket], brackets[bracket^1]
	depth := 1
	origin := text.LineOf(offset)
	for line := origin; line >= 0 && line < text.LineCount(); line += step {
		start, end := text.LineStart(line), text.LineEnd(line)
		if line == origin {
			if step > 0 {
				start = offset + 1
			} else {
				end = offset
			}
		}
		content := text.Slice(start, end)
		for i := range len(content) {
			if step < 0 {
				i = len(content) - 1 - i
			}
			// ASCII bracket bytes cannot be UTF-8 continuation bytes.
			switch content[i] {
			case open:
				depth++
			case closing:
				depth--
			}
			if depth == 0 {
				return start + i, nil
			}
		}
	}
	return 0, commandError(NoMatch)
}
