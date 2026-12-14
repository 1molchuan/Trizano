// Package ooxml parses Word (.docx) OOXML archives into a lightweight
// document IR using only the Go standard library.
package ooxml

import "errors"

// Trust-boundary limits enforced at Parse entry.
const (
	// MaxFileBytes rejects archives larger than 64 MiB before parsing.
	MaxFileBytes int64 = 64 << 20
	// MaxXMLPartBytes caps any single decompressed XML part at 64 MiB.
	MaxXMLPartBytes int64 = 64 << 20
	// MaxImageBytes caps any single decompressed embedded image at 32 MiB.
	MaxImageBytes int64 = 32 << 20
	// MaxTotalBytes caps total decompressed bytes across all parts at 256 MiB.
	MaxTotalBytes int64 = 256 << 20
	// MaxXMLDepth caps XML element nesting depth to guard against hostile inputs.
	MaxXMLDepth = 256
)

// Trust-boundary errors returned by Parse with user-facing Chinese messages.
var (
	ErrTooLarge          = errors.New("文件太大，无法预览")
	ErrEncryptedOrLegacy = errors.New("这是加密的或旧版 Word 文档，无法预览")
	ErrInvalidDocx       = errors.New("文件已损坏或不是 Word 文档")
	ErrDecompressLimit   = errors.New("文档解压后超出安全大小限制，无法预览")
	ErrXMLTooDeep        = errors.New("文档 XML 嵌套过深，无法预览")
)

// Document is the parsed, UI-independent representation of a .docx file.
type Document struct {
	Blocks       []Block
	Footnotes    []Note
	Endnotes     []Note
	Comments     map[string]*Comment
	Media        map[string]*Media
	Bookmarks    map[string]int // bookmark name -> top-level Blocks index
	BaseSizeHalf int            // document body font size in half-points (default 22 = 11pt)
}

// BlockKind distinguishes top-level and table-cell blocks.
type BlockKind uint8

const (
	BlockParagraph BlockKind = iota
	BlockTable
	BlockBreak // explicit page break or section break
)

// Block is a paragraph, table, or page/section break.
type Block struct {
	Kind      BlockKind
	Paragraph *Paragraph
	Table     *Table
	Bookmarks []string
}

// Align is horizontal paragraph alignment (justified maps to AlignLeft).
type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// VAlign is vertical table cell alignment.
type VAlign uint8

const (
	VAlignTop VAlign = iota
	VAlignCenter
	VAlignBottom
)

// Paragraph is a single paragraph, heading, or list item.
type Paragraph struct {
	Heading     int // 0 for normal text, 1..6 for headings
	Align       Align
	IndentLeft  float32 // DIPs
	IndentFirst float32 // DIPs (negative for hanging indent)
	SpaceBefore float32 // DIPs
	SpaceAfter  float32 // DIPs
	Shading     string  // 6-char hex RRGGBB
	ListMarker  string  // expanded numbering text (e.g. "1.2.", "•", "一、")
	ListLevel   int     // 0..8
	InTextBox   bool
	Inlines     []Inline
}

// InlineKind distinguishes inline elements inside a paragraph.
type InlineKind uint8

const (
	InlineText InlineKind = iota
	InlineBreak
	InlineTab
	InlineImage
	InlineFootnote
	InlineEndnote
	InlineCommentRef
)

// RevisionKind identifies tracked changes.
type RevisionKind uint8

const (
	RevNone RevisionKind = iota
	RevInsert
	RevDelete
)

// Revision records tracked-change metadata for a run.
type Revision struct {
	Kind   RevisionKind
	Author string
	Date   string
}

// RunStyle holds resolved formatting after style inheritance.
type RunStyle struct {
	Bold         bool
	Italic       bool
	Underline    bool
	Strike       bool
	Superscript  bool
	Subscript    bool
	Monospace    bool
	FontSizeHalf int    // half-points; 0 means inherit document default
	Color        string // 6-char uppercase hex RRGGBB; empty means auto/theme
	Highlight    string // Word highlight name (e.g. "yellow", "cyan")
	Shading      string // 6-char uppercase hex RRGGBB
}

// ImageRef describes an inline or anchored image occurrence.
type ImageRef struct {
	MediaPath string  // normalized zip path into Document.Media
	Format    string  // "PNG", "JPEG", "GIF", "BMP", "WEBP", "EMF", "WMF", "外链", ...
	WidthDIP  float32 // display width in DIPs from wp:extent (0 if unspecified)
	HeightDIP float32 // display height in DIPs from wp:extent (0 if unspecified)
	Alt       string
	External  bool
	Supported bool
}

// Media holds raw compressed bytes for an embedded image part.
type Media struct {
	Path      string
	Format    string
	Supported bool
	Data      []byte
}

// Inline is one run, break, tab, image, note reference, or standalone comment marker.
type Inline struct {
	Kind       InlineKind
	Text       string
	Style      RunStyle
	LinkURL    string
	LinkAnchor string
	Revision   *Revision
	CommentIDs []string
	Image      *ImageRef
	NoteID     string
	NoteNum    int
	Math       bool
}

// Table is a grid-based table with horizontal (gridSpan) and vertical (vMerge) spans.
type Table struct {
	ColWidths []float32 // DIPs per grid column from w:tblGrid
	Rows      []TableRow
}

// TableRow is one row in a Table.
type TableRow struct {
	Header bool
	Cells  []TableCell
}

// TableCell is one grid cell; Covered cells are merged into an upper cell.
type TableCell struct {
	Col      int
	ColSpan  int
	RowSpan  int
	Covered  bool
	WidthDIP float32
	Shading  string // 6-char hex RRGGBB
	VAlign   VAlign
	Blocks   []Block
}

// Note is a footnote or endnote referenced from the body.
type Note struct {
	ID     string
	Number int
	Blocks []Block
}

// Comment is an annotation from word/comments.xml.
type Comment struct {
	ID     string
	Author string
	Date   string
	Text   string
}
