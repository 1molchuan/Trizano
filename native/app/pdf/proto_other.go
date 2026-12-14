//go:build !js

// Package pdf renders PDFs on desktop via PDFium WASM in a pdf-worker child
// process so its memory is reclaimed on idle exit.
//
// Parent and worker exchange big-endian length-prefixed frames over stdin and
// stdout: [len:4][kind:1][reqID:4][payload:len].
//
//	MsgOpen (1):        [docID:4][fileSize:8][passLen:4][pass] -> MsgOpenResp (101): [pageCount:4][hasBookmarks:1]
//	MsgPageSizes (2):   [docID:4][start:4][count:4]            -> MsgPageSizesResp (102): [n:4] + n*[wPt:8,hPt:8]
//	MsgRender (3):      [docID:4][page:4][w:4][h:4]            -> MsgRenderResp (103): [w:4][h:4][rgba:w*h*4]
//	MsgClose (4):       [docID:4]                              -> MsgCloseResp (104): empty
//	MsgBookmarks (5):   [docID:4]                              -> MsgBookmarksResp (105): [n:4] + n*[depth:2,page:4,tLen:4,title]
//	MsgPageText (6):    [docID:4][page:4]                      -> MsgPageTextResp (106): [n:4] + n*[rune:4,l:4,t:4,r:4,b:4]
//	MsgPageLinks (7):   [docID:4][page:4]                      -> MsgPageLinksResp (107): [n:4] + n*[kind:1,page:4,uLen:4,url,rN:2,rN*rect]
//	MsgSearchPage (8):  [docID:4][page:4][flags:1][qLen:4][q]  -> MsgSearchPageResp (108): [n:4] + n*[start:4,cnt:4,rN:2,rN*rect]
//	MsgError (255):     [code:1][utf8]                         (code 1 = ErrCodePassword)
//	MsgReadReq (201):   [docID:4][offset:8][len:4]             -> MsgReadResp (202): [errLen:4][err][data]
//
// All rectangles in text, link, and search responses are normalized [0..1]
// float32 device coordinates (top-left origin, page rotation already applied).
package pdf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	// MaxRenderSide is MyGo's maximum single-image dimension in pixels.
	MaxRenderSide = 4096
	// MaxFrameBytes holds a full 4096x4096 RGBA bitmap (64 MiB) plus header fields.
	MaxFrameBytes = MaxRenderSide*MaxRenderSide*4 + 64<<10
)

// Wire message kinds.
const (
	MsgOpen           uint8 = 1
	MsgPageSizes      uint8 = 2
	MsgRender         uint8 = 3
	MsgClose          uint8 = 4
	MsgBookmarks      uint8 = 5
	MsgPageText       uint8 = 6
	MsgPageLinks      uint8 = 7
	MsgSearchPage     uint8 = 8
	MsgOpenResp       uint8 = 101
	MsgPageSizesResp  uint8 = 102
	MsgRenderResp     uint8 = 103
	MsgCloseResp      uint8 = 104
	MsgBookmarksResp  uint8 = 105
	MsgPageTextResp   uint8 = 106
	MsgPageLinksResp  uint8 = 107
	MsgSearchPageResp uint8 = 108
	MsgReadReq        uint8 = 201
	MsgReadResp       uint8 = 202
	MsgError          uint8 = 255
)

// Error codes carried in MsgError frames.
const (
	ErrCodeGeneral  uint8 = 0
	ErrCodePassword uint8 = 1
)

// Search flags carried in MsgSearchPage.
const (
	SearchFlagMatchCase uint8 = 1 << 0
)

var (
	// ErrPassword is returned when opening a password-protected PDF without the right password.
	ErrPassword = errors.New("此 PDF 受密码保护")
	// ErrWorkerExited is returned when pdf-worker exits unexpectedly.
	ErrWorkerExited = errors.New("PDF 渲染进程意外退出")
)

// PageSize is a page's size in PDF points (1/72 inch).
type PageSize struct {
	Width  float64
	Height float64
}

// NormRect is a rectangle in normalized [0..1] page device coordinates
// (top-left origin, page rotation already applied).
type NormRect struct {
	Left, Top, Right, Bottom float32
}

// Empty reports whether r has zero or negative area.
func (r NormRect) Empty() bool {
	return r.Right <= r.Left || r.Bottom <= r.Top
}

// Contains reports whether normalized point (x, y) lies inside r within pad.
func (r NormRect) Contains(x, y, pad float32) bool {
	if r.Empty() {
		return false
	}
	return x >= r.Left-pad && x <= r.Right+pad && y >= r.Top-pad && y <= r.Bottom+pad
}

// Bookmark is one entry in the document's outline tree (pre-order flattened).
type Bookmark struct {
	Title     string
	PageIndex int // 0-based target page, or -1 if no destination
	Depth     int // 0 for top-level entries
}

// TextChar is a single character on a page with its normalized bounding box.
type TextChar struct {
	Rune rune
	Box  NormRect
}

// PageText holds all extracted characters and their boxes for one page.
type PageText struct {
	Chars []TextChar
}

// LinkKind identifies the action type of a PDF link.
type LinkKind uint8

const (
	LinkGoTo LinkKind = 1
	LinkURI  LinkKind = 2
)

// PageLink is an interactive link region (annotation or detected plain-text URL).
type PageLink struct {
	Kind      LinkKind
	PageIndex int // valid when Kind == LinkGoTo
	URL       string
	Rects     []NormRect
}

// SearchHit is one search match on a page.
type SearchHit struct {
	Start int
	Count int
	Rects []NormRect
}

// Frame is one framed IPC message on the worker pipe.
type Frame struct {
	Kind    uint8
	ReqID   uint32
	Payload []byte
}

// WriteFrame writes f to w.
func WriteFrame(w io.Writer, f Frame) error {
	return WriteFrameParts(w, f.Kind, f.ReqID, f.Payload)
}

// WriteFrameParts writes a framed message whose payload is the concatenation of
// parts, avoiding an extra copy for large pixel buffers.
func WriteFrameParts(w io.Writer, kind uint8, reqID uint32, parts ...[]byte) error {
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	var hdr [9]byte
	binary.BigEndian.PutUint32(hdr[0:4], uint32(total))
	hdr[4] = kind
	binary.BigEndian.PutUint32(hdr[5:9], reqID)
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	for _, p := range parts {
		if len(p) > 0 {
			if _, err := w.Write(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReadFrame reads one framed message from r.
func ReadFrame(r io.Reader) (Frame, error) {
	var hdr [9]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(hdr[0:4])
	if n > MaxFrameBytes {
		return Frame{}, fmt.Errorf("invalid frame length: %d", n)
	}
	var payload []byte
	if n > 0 {
		payload = make([]byte, n)
		if _, err := io.ReadFull(r, payload); err != nil {
			return Frame{}, err
		}
	}
	return Frame{
		Kind:    hdr[4],
		ReqID:   binary.BigEndian.Uint32(hdr[5:9]),
		Payload: payload,
	}, nil
}
