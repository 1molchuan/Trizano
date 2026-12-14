//go:build !js

// Package pdf renders PDFs on desktop via PDFium WASM in a pdf-worker child
// process so its memory is reclaimed on idle exit.
//
// Parent and worker exchange big-endian length-prefixed frames over stdin and
// stdout: [len:4][kind:1][reqID:4][payload:len].
//
//	MsgOpen (1):      [docID:4][fileSize:8]        -> MsgOpenResp (101): [pageCount:4]
//	MsgPageSizes (2): [docID:4][start:4][count:4]  -> MsgPageSizesResp (102): [n:4] + n*[wPt:8,hPt:8]
//	MsgRender (3):    [docID:4][page:4][w:4][h:4]  -> MsgRenderResp (103): [w:4][h:4][rgba:w*h*4]
//	MsgClose (4):     [docID:4]                    -> MsgCloseResp (104): empty
//	MsgError (255):   [code:1][utf8]               (code 1 = ErrCodePassword)
//	MsgReadReq (201): [docID:4][offset:8][len:4]   -> MsgReadResp (202): [errLen:4][err][data]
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
	MsgOpen          uint8 = 1
	MsgPageSizes     uint8 = 2
	MsgRender        uint8 = 3
	MsgClose         uint8 = 4
	MsgOpenResp      uint8 = 101
	MsgPageSizesResp uint8 = 102
	MsgRenderResp    uint8 = 103
	MsgCloseResp     uint8 = 104
	MsgReadReq       uint8 = 201
	MsgReadResp      uint8 = 202
	MsgError         uint8 = 255
)

// Error codes carried in MsgError frames.
const (
	ErrCodeGeneral  uint8 = 0
	ErrCodePassword uint8 = 1
)

var (
	// ErrPassword is returned when opening a password-protected PDF.
	ErrPassword = errors.New("这个 PDF 有密码，暂不支持")
	// ErrWorkerExited is returned when pdf-worker exits unexpectedly.
	ErrWorkerExited = errors.New("PDF 渲染进程意外退出")
)

// PageSize is a page's size in PDF points (1/72 inch).
type PageSize struct {
	Width  float64
	Height float64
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
