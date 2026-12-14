//go:build !js

package docx

import (
	"io"

	"github.com/1molchuan/trizano/native/app/docx/ooxml"
)

// Type aliases expose the UI-independent OOXML IR directly from package docx
// on desktop targets while keeping the parser out of browser wasm builds.
type (
	Document     = ooxml.Document
	Block        = ooxml.Block
	BlockKind    = ooxml.BlockKind
	Align        = ooxml.Align
	VAlign       = ooxml.VAlign
	Paragraph    = ooxml.Paragraph
	Inline       = ooxml.Inline
	InlineKind   = ooxml.InlineKind
	Revision     = ooxml.Revision
	RevisionKind = ooxml.RevisionKind
	RunStyle     = ooxml.RunStyle
	ImageRef     = ooxml.ImageRef
	Media        = ooxml.Media
	Table        = ooxml.Table
	TableRow     = ooxml.TableRow
	TableCell    = ooxml.TableCell
	Note         = ooxml.Note
	Comment      = ooxml.Comment
)

const (
	MaxFileBytes    = ooxml.MaxFileBytes
	MaxXMLPartBytes = ooxml.MaxXMLPartBytes
	MaxImageBytes   = ooxml.MaxImageBytes
	MaxTotalBytes   = ooxml.MaxTotalBytes
	MaxXMLDepth     = ooxml.MaxXMLDepth

	BlockParagraph = ooxml.BlockParagraph
	BlockTable     = ooxml.BlockTable
	BlockBreak     = ooxml.BlockBreak

	AlignLeft   = ooxml.AlignLeft
	AlignCenter = ooxml.AlignCenter
	AlignRight  = ooxml.AlignRight

	VAlignTop    = ooxml.VAlignTop
	VAlignCenter = ooxml.VAlignCenter
	VAlignBottom = ooxml.VAlignBottom

	InlineText       = ooxml.InlineText
	InlineBreak      = ooxml.InlineBreak
	InlineTab        = ooxml.InlineTab
	InlineImage      = ooxml.InlineImage
	InlineFootnote   = ooxml.InlineFootnote
	InlineEndnote    = ooxml.InlineEndnote
	InlineCommentRef = ooxml.InlineCommentRef

	RevNone   = ooxml.RevNone
	RevInsert = ooxml.RevInsert
	RevDelete = ooxml.RevDelete
)

var (
	ErrTooLarge          = ooxml.ErrTooLarge
	ErrEncryptedOrLegacy = ooxml.ErrEncryptedOrLegacy
	ErrInvalidDocx       = ooxml.ErrInvalidDocx
	ErrDecompressLimit   = ooxml.ErrDecompressLimit
	ErrXMLTooDeep        = ooxml.ErrXMLTooDeep
)

// Parse validates and parses a .docx archive from r.
func Parse(r io.ReaderAt, size int64) (*Document, error) {
	return ooxml.Parse(r, size)
}
