// Package vim is the command language and state machine of the editor's Vim
// mode: it turns keys into requests, resolves requests to targets in a text,
// and plans edits; the editor package carries them out.
//
// Adapted from github.com/Licoy/huncrow internal/vim (v0.6.0, commit 9d6b5c0,
// AGPL-3.0); modified for Trizano 2026-12-10. Taken out: the buffer identity
// and snapshot-staleness checks, the asynchronous search and bracket
// dispatch, the context cancellation, the size limits on edits, and the
// separate half-page viewport model, which the host does itself.
package vim

// Text is an immutable snapshot. Offsets are UTF-8 byte positions and line
// numbers are zero-based. LineEnd excludes the line break, and Slice is half-open.
type Text interface {
	Len() int
	LineCount() int
	LineOf(offset int) int
	LineStart(line int) int
	LineEnd(line int) int
	Slice(start, end int) string
}

// Selection preserves the direction of the host selection.
type Selection struct{ Anchor, Head int }

// Span holds an ordered, half-open byte range.
type Span struct{ Start, End int }

// Frame is one read of the view's text and primary selection.
type Frame struct {
	Text           Text
	Primary        Selection
	SelectionCount int
}

type Mode uint8

const (
	Normal Mode = iota
	Insert
	Visual
	VisualLine
)

// Key holds committed text or a special key already classified by the host.
type Key struct {
	Kind KeyKind
	Text string
}

type KeyKind uint8

const (
	KeyText KeyKind = iota
	KeyEscape
	KeyEnter
	KeyBackspace
	KeyDelete
	KeyTab
	KeyLeft
	KeyDown
	KeyUp
	KeyRight
	KeyRedo
	KeyHalfDown
	KeyHalfUp
)

// Request is a complete command for the host. Mode is the originating mode.
// TargetMode is used for mode changes. A complete request defaults to Count 1,
// and HasCount distinguishes an explicitly typed count from that default.
type Request struct {
	Kind       RequestKind
	Mode       Mode
	TargetMode Mode
	Motion     Motion
	Operator   Operator
	Object     Object
	Edit       EditCommand
	History    HistoryCommand
	Count      int
	HasCount   bool
	CharArg    string
	Till       bool
	PromptKind PromptKind
	PromptText string
	Direction  Direction
}

type RequestKind uint8

const (
	RequestNone RequestKind = iota
	RequestMode
	RequestMove
	RequestSelect
	RequestEdit
	RequestHistory
	RequestSearch
	RequestAction // Ex text for the host's command parser.
)

type Motion uint8

const (
	MotionNone Motion = iota
	MotionLeft
	MotionDown
	MotionUp
	MotionRight
	MotionWord
	MotionBackWord
	MotionEndWord
	MotionLineStart
	MotionFirstNonBlank
	MotionLineEnd
	MotionFirstLine
	MotionLastLine
	MotionWholeLine // Repeated operator, such as dd.
	MotionFind
	MotionRepeatFind
	MotionMatchPair
	MotionHalfDown
	MotionHalfUp
	MotionInsertBefore
	MotionInsertAfter
	MotionInsertEnd
	MotionExitInsert
)

type Operator uint8

const (
	OperatorNone Operator = iota
	OperatorDelete
	OperatorChange
	OperatorYank
)

type Object uint8

const (
	ObjectNone Object = iota
	ObjectInnerWord
	ObjectAroundWord
)

type EditCommand uint8

const (
	EditNone EditCommand = iota
	EditDeleteChar
	EditPutAfter
	EditPutBefore
	EditReplaceChar
	EditJoin
	EditToggleCase
	EditOpenBelow
	EditOpenAbove
)

type HistoryCommand uint8

const (
	HistoryNone HistoryCommand = iota
	HistoryUndo
	HistoryRedo
)

type Awaiting uint8

const (
	AwaitingNone Awaiting = iota
	AwaitingMotion
	AwaitingObject
	AwaitingSecondG
	AwaitingFindChar
	AwaitingReplaceChar
)

type PromptKind uint8

const (
	PromptNone PromptKind = iota
	PromptEx
	PromptForward
	PromptBackward
)

type Direction uint8

const (
	DirectionNone Direction = iota
	Forward
	Backward
)

// CursorState tracks the logical Visual endpoints, independently of any
// expanded host selection, and the preferred grapheme column for vertical moves.
type CursorState struct {
	Anchor, Head       int
	PreferredColumn    int
	HasPreferredColumn bool
	PreferLineEnd      bool // Retain the line-end goal set by $ across vertical moves.
}

// CharFind records the last explicit f/F/t/T command. The zero value is unset.
type CharFind struct {
	Char      string
	Direction Direction
	Till      bool
}

// Match holds the search hit as an ordered, half-open byte range.
type Match struct {
	Start, End int
	Wrapped    bool
}

// Result reports host execution. On success, non-nil fields apply view changes.
type Result struct {
	Success bool
	Mode    *Mode
	Cursor  *CursorState
	Message Message
	Match   *Match
}

// Status is a snapshot of the session for the host's mode indicator.
type Status struct {
	Mode          Mode
	PendingKeys   string
	Count         int
	Operator      Operator
	Awaiting      Awaiting
	PromptKind    PromptKind
	PromptText    string
	LastQuery     string
	LastDirection Direction
	Match         *Match
	Message       Message
	Cursor        CursorState
	CharFind      CharFind
}
