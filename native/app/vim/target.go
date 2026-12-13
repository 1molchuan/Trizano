// Adapted from github.com/Licoy/huncrow internal/vim/target.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

// TargetKind describes the span supplied to an operator.
type TargetKind uint8

const (
	Characterwise TargetKind = iota
	Linewise
)

// Target carries the logical cursor, the direction-preserving host selection,
// and the ordered span for editing. A movement's selection can differ from
// its operator span.
type Target struct {
	Cursor    CursorState
	Selection Selection
	Span      Span
	Kind      TargetKind
	// A span ending at EOF can cover the separator with or without including
	// the zero-byte logical line after it.
	includesFinalEmpty bool
}

// ResolveTarget computes a target without applying it. Frame.Primary.Head is
// the source in Normal and Insert. Visual uses the logical cursor and anchor
// supplied by the session because the host selection includes both endpoints.
func ResolveTarget(frame Frame, req Request, cursor CursorState) (Target, error) {
	text := &targetText{Text: frame.Text}
	if req.Motion == MotionMatchPair && (req.Kind == RequestMove || req.Kind == RequestEdit) {
		return text.pairTarget(req, cursor, activityOffset(frame, req.Mode, cursor))
	}
	origin := text.point(activityOffset(frame, req.Mode, cursor))
	if req.Mode == Normal {
		origin = origin.character()
	}
	switch req.Kind {
	case RequestMode:
		return resolveMode(origin, req, frame.Primary.Head), nil
	case RequestSelect:
		if !isVisual(req.TargetMode) {
			return caretTarget(origin.character().offset()), nil
		}
		if !isVisual(req.Mode) {
			if cursor.Head != origin.offset() {
				cursor = CursorState{}
			}
			cursor.Anchor = origin.offset()
		}
		return text.visualTarget(req.TargetMode, cursor, origin), nil
	case RequestMove, RequestEdit:
		return resolveCommand(text, origin, req, cursor)
	}
	return Target{}, commandError(UnknownCommand)
}

// NormalCaret clamps a caret to the start of a Normal-mode grapheme.
func NormalCaret(text Text, offset int) int {
	t := &targetText{Text: text}
	return t.point(offset).character().offset()
}

func activityOffset(frame Frame, mode Mode, cursor CursorState) int {
	if isVisual(mode) {
		return cursor.Head
	}
	return frame.Primary.Head
}

func resolveMode(origin targetPoint, req Request, caret int) Target {
	switch req.Motion {
	case MotionInsertAfter:
		origin = origin.after()
	case MotionFirstNonBlank:
		origin = origin.line.firstNonBlank()
	case MotionInsertEnd:
		origin = origin.line.end()
	case MotionExitInsert:
		// A caret inside a grapheme only snaps to its start.
		if caret == origin.offset() {
			origin.index = max(0, origin.index-1)
		}
	}
	return caretTarget(origin.offset())
}

func resolveCommand(text *targetText, origin targetPoint, req Request, cursor CursorState) (Target, error) {
	if isVisual(req.Mode) && req.Motion == MotionNone {
		return text.visualTarget(req.Mode, cursor, origin), nil
	}
	req.Count = max(1, req.Count)
	if req.Object != ObjectNone {
		target := caretTarget(origin.offset())
		target.Span = wordObject(origin, req.Object, req.Count)
		return target, nil
	}
	if req.Edit == EditDeleteChar {
		target := caretTarget(origin.offset())
		end := origin
		end.index += min(req.Count, origin.line.count()-origin.index)
		target.Span.End = end.offset()
		return target, nil
	}
	if req.Kind == RequestEdit && req.Edit != EditNone && req.Motion == MotionNone {
		return caretTarget(origin.offset()), nil
	}
	return text.resolveMotion(origin, req, cursor)
}

func caretTarget(offset int) Target {
	return Target{
		Cursor:    CursorState{Anchor: offset, Head: offset},
		Selection: Selection{Anchor: offset, Head: offset},
		Span:      Span{Start: offset, End: offset},
	}
}

func isVisual(mode Mode) bool { return mode == Visual || mode == VisualLine }

func (text *targetText) visualTarget(mode Mode, cursor CursorState, head targetPoint) Target {
	anchor := head
	if cursor.Anchor != head.offset() {
		anchor = text.point(cursor.Anchor)
	}
	return text.visualSelection(mode, cursor, endpointOf(anchor), endpointOf(head))
}

func (text *targetText) visualSelection(mode Mode, cursor CursorState, start, end rangeEndpoint) Target {
	cursor.Anchor, cursor.Head = start.Start, end.Start
	backward := end.Start < start.Start
	if backward {
		start, end = end, start
	}
	span := Span{Start: start.Start, End: end.End}
	kind := Characterwise
	if mode == VisualLine {
		span = text.lineSpan(start.line, end.line)
		kind = Linewise
	} else if end.Start == end.End && end.End < text.Len() {
		span.End++
	}
	selection := Selection{Anchor: span.Start, Head: span.End}
	if backward {
		selection.Anchor, selection.Head = selection.Head, selection.Anchor
	}
	return Target{
		Cursor: cursor, Selection: selection, Span: span, Kind: kind,
		includesFinalEmpty: end.Start == text.Len() && text.LineStart(end.line) == text.Len(),
	}
}
