//go:build !js

// Package pdf renders PDF documents natively on desktop using PDFium compiled
// to WebAssembly (wazero) inside a dedicated pdf-worker child process.
//
// # Worker IPC Protocol
//
// The parent process and pdf-worker exchange big-endian length-prefixed frames
// over stdin (parent -> worker) and stdout (worker -> parent). Each frame has
// a 9-byte header followed by a variable-length payload:
//
//	[0:4]  uint32  payload length L (0 <= L <= MaxFrameBytes)
//	[4]    uint8   message kind
//	[5:9]  uint32  request ID (matches replies to requests)
//	[9:9+L] bytes  payload
//
// Parent -> worker requests (reply uses the same request ID):
//
//	MsgOpen (1):      [docID:4][fileSize:8]
//	  -> MsgOpenResp (101):      [pageCount:4]
//	MsgPageSizes (2): [docID:4][startIndex:4][count:4] (count=0 means all remaining)
//	  -> MsgPageSizesResp (102): [count:4] + count * ([widthPt:8][heightPt:8] float64)
//	MsgRender (3):    [docID:4][pageIndex:4][width:4][height:4]
//	  -> MsgRenderResp (103):    [width:4][height:4][rgba:width*height*4]
//	MsgClose (4):     [docID:4]
//	  -> MsgCloseResp (104):     (empty)
//
// Any parent -> worker request may receive MsgError (255):
//
//	MsgError (255):   [code:1][message:UTF-8]
//	  code 0 = ErrCodeGeneral, code 1 = ErrCodePassword
//
// Worker -> parent reverse file-read request (while executing Open/PageSizes/Render):
//
//	MsgReadReq (201):  [docID:4][offset:8][length:4]
//	  -> MsgReadResp (202): [errLen:4][errMsg:errLen][data:...]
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

// PageSize is a PDF page's dimensions in PDF points (1/72 inch).
type PageSize struct {
	Width  float64
	Height float64
}

// Frame is one length-prefixed IPC message on the worker pipe.
type Frame struct {
	Kind    uint8
	ReqID   uint32
	Payload []byte
}

// WriteFrame writes a single framed message to w.
func WriteFrame(w io.Writer, f Frame) error {
	if len(f.Payload) > MaxFrameBytes {
		return fmt.Errorf("frame payload too large: %d", len(f.Payload))
	}
	var hdr [9]byte
	binary.BigEndian.PutUint32(hdr[0:4], uint32(len(f.Payload)))
	hdr[4] = f.Kind
	binary.BigEndian.PutUint32(hdr[5:9], f.ReqID)
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(f.Payload) > 0 {
		if _, err := w.Write(f.Payload); err != nil {
			return err
		}
	}
	return nil
}

// ReadFrame reads a single framed message from r.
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
