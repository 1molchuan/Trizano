// Adapted from github.com/Licoy/huncrow internal/vim/execute.go, editor.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

// Host is the view the session acts on, used on its owning goroutine. Frame
// is an immutable read of the text and the primary selection.
//
// Apply replaces the range and leaves the selection after it as one step of
// undo. OpenLine opens a line below or above the one the primary head is on,
// indented as the editor does, and returns the insertion point. History takes
// one step of undo or redo and returns the head of the selection it leaves.
// Scroll moves the view by lines, down when positive. Ex carries out an Ex
// command of the application's. Register and SetRegister are the clipboard.
type Host interface {
	Frame() Frame
	Select(Selection)
	Apply(Change)
	OpenLine(above bool) (head int)
	History(redo bool) (head int, ok bool)
	VisibleLines() int
	Scroll(lines int)
	Ex(Ex)
	Register() Register
	SetRegister(Register)
}

// Execute carries out a complete request on the host and records its result
// in the session: the mode and cursor it leaves, or the message of the
// command that did not run.
func (s *Session) Execute(req Request, h Host) {
	if req.Kind == RequestNone {
		return
	}
	if err := s.execute(req, h); err != nil {
		s.Finish(Result{Message: err.(*CommandError).Message})
	}
}

func (s *Session) execute(req Request, h Host) error {
	frame := h.Frame()
	switch {
	case req.Kind == RequestAction:
		ex, err := ParseEx(req.PromptText)
		if err == nil {
			h.Ex(ex)
		}
		return err
	case req.Kind == RequestSearch:
		return s.executeSearch(req, h, frame)
	case req.Kind == RequestHistory:
		return s.executeHistory(req, h)
	case req.Motion == MotionHalfDown || req.Motion == MotionHalfUp:
		return s.executeHalfPage(req, h, frame)
	case req.Kind == RequestMove || req.Kind == RequestSelect:
		target, err := ResolveTarget(frame, req, s.cursor)
		if err != nil {
			return err
		}
		s.applyTarget(h, req, target, Result{})
		return nil
	}
	return s.executeEdit(req, h, frame)
}

func (s *Session) applyTarget(h Host, req Request, target Target, result Result) {
	h.Select(target.Selection)
	result.Success, result.Cursor = true, &target.Cursor
	if req.Kind == RequestSelect {
		result.Mode = &req.TargetMode
	}
	s.Finish(result)
}

func (s *Session) executeEdit(req Request, h Host, frame Frame) error {
	var reg Register
	if req.Edit == EditPutAfter || req.Edit == EditPutBefore {
		reg = h.Register()
	}
	target, err := ResolveTarget(frame, req, s.cursor)
	if err != nil {
		return err
	}
	plan := EditPlan{Selection: target.Selection, Mode: req.TargetMode}
	if req.Kind == RequestEdit {
		if plan, err = PlanEdit(frame, EditRequest{Request: req, Target: target}, reg); err != nil {
			return err
		}
	}
	selection := plan.Selection
	switch {
	case plan.OpenLine != EditNone:
		selection = caret(h.OpenLine(plan.OpenLine == EditOpenAbove))
	case plan.Change != nil:
		h.Apply(*plan.Change)
	case frame.Primary != selection || frame.SelectionCount != 1:
		h.Select(selection)
	}
	if plan.Register != nil {
		h.SetRegister(*plan.Register)
	}
	s.Finish(editResult(plan.Mode, selection))
	return nil
}

func (s *Session) executeHistory(req Request, h Host) error {
	redo := req.History == HistoryRedo
	var head int
	for step := range max(1, req.Count) {
		next, ok := h.History(redo)
		if !ok {
			if step > 0 {
				break
			}
			if redo {
				return commandError(NoRedo)
			}
			return commandError(NoUndo)
		}
		head = next
	}
	// Undo can leave the head at a line's end, where Normal mode has no caret.
	selection := caret(NormalCaret(h.Frame().Text, head))
	h.Select(selection)
	s.Finish(editResult(Normal, selection))
	return nil
}

// executeHalfPage moves the caret and the view by the same number of lines:
// half the view, or the count of the last half-page command that had one.
func (s *Session) executeHalfPage(req Request, h Host, frame Frame) error {
	height := max(1, h.VisibleLines())
	if req.HasCount {
		s.scrollLines = min(req.Count, height)
	}
	step := s.scrollLines
	if step == 0 {
		step = max(1, height/2)
	}
	move := req
	move.Motion, move.Count, move.HasCount = MotionDown, step, true
	lines := step
	if req.Motion == MotionHalfUp {
		move.Motion, lines = MotionUp, -step
	}
	target, err := ResolveTarget(frame, move, s.cursor)
	if err != nil {
		return err
	}
	h.Select(target.Selection)
	h.Scroll(lines)
	s.Finish(Result{Success: true, Cursor: &target.Cursor})
	return nil
}

func (s *Session) executeSearch(req Request, h Host, frame Frame) error {
	match, err := FindLiteral(frame.Text, SearchRequest{
		Query: req.PromptText, Direction: req.Direction,
		Origin: activityOffset(frame, req.Mode, s.cursor), Count: max(1, req.Count),
	})
	if err != nil {
		return err
	}
	target := caretTarget(match.Start)
	if isVisual(req.Mode) {
		text := &targetText{Text: frame.Text}
		target = text.visualTarget(req.Mode, s.cursor, text.point(match.Start))
	}
	s.applyTarget(h, req, target, Result{Match: &match})
	return nil
}

func editResult(mode Mode, selection Selection) Result {
	return Result{Success: true, Mode: &mode, Cursor: &CursorState{Anchor: selection.Anchor, Head: selection.Head}}
}
