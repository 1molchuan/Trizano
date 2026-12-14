//go:build !js

// Package worker implements the pdf-worker child process that executes PDFium
// compiled to WebAssembly via wazero and serves length-prefixed IPC frames over
// stdin/stdout.
package worker

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfium_errors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/1molchuan/trizano/native/app/pdf"
)

//go:embed pdfium.wasm.gz
var wasmGZ []byte

// WasmHash returns the hex prefix of SHA-256 of the embedded gzipped pdfium.wasm,
// used to namespace wazero's compilation cache directory.
func WasmHash() string {
	sum := sha256.Sum256(wasmGZ)
	return hex.EncodeToString(sum[:16])
}

// prepareCacheDir creates <baseDir>/<wasmHash> and removes stale hash
// directories left by earlier versions of pdfium.wasm.
func prepareCacheDir(baseDir string) (string, error) {
	if baseDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			dir = os.TempDir()
		}
		baseDir = filepath.Join(dir, "top.onemolchuan.code.native", "pdfium-cache")
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", err
	}
	hash := WasmHash()
	entries, err := os.ReadDir(baseDir)
	if err == nil {
		for _, e := range entries {
			if e.Name() != hash {
				_ = os.RemoveAll(filepath.Join(baseDir, e.Name()))
			}
		}
	}
	dir := filepath.Join(baseDir, hash)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func loadWASM() ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(wasmGZ))
	if err != nil {
		return nil, err
	}
	defer gr.Close()
	return io.ReadAll(gr)
}

type openDoc struct {
	ref   references.FPDF_DOCUMENT
	pages int
}

type server struct {
	out      io.Writer
	writeMu  sync.Mutex
	inst     pdfium.Pdfium
	docs     map[uint32]*openDoc
	readMu   sync.Mutex
	readWait map[uint32]chan pdf.Frame
	readSeq  atomic.Uint32
	closed   bool
}

// Serve runs the pdf-worker loop, reading requests from in and writing replies
// (and reverse read requests) to out until in reaches EOF.
func Serve(in io.Reader, out io.Writer, cacheBaseDir string) error {
	cacheDir, err := prepareCacheDir(cacheBaseDir)
	if err != nil {
		return fmt.Errorf("准备编译缓存目录失败：%w", err)
	}
	wasmBytes, err := loadWASM()
	if err != nil {
		return fmt.Errorf("解压 pdfium.wasm 失败：%w", err)
	}

	ctx := context.Background()
	cc, err := wazero.NewCompilationCacheWithDir(cacheDir)
	if err != nil {
		return fmt.Errorf("初始化 wazero 编译缓存失败：%w", err)
	}
	defer cc.Close(ctx)

	rc := wazero.NewRuntimeConfigCompiler().
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithCompilationCache(cc)
	pool, err := webassembly.InitWithWASM(webassembly.Config{
		Context:       ctx,
		MinIdle:       1,
		MaxIdle:       1,
		MaxTotal:      1,
		WASM:          wasmBytes,
		FSConfig:      wazero.NewFSConfig(),
		RuntimeConfig: rc,
		Stdout:        io.Discard,
		Stderr:        os.Stderr,
	})
	// Drop the decompressed 6 MiB module bytes once wazero has compiled/cached it.
	wasmBytes = nil
	if err != nil {
		return fmt.Errorf("初始化 PDFium WASM 失败：%w", err)
	}
	defer pool.Close()

	// 30s timeout matches a worst-case cold start if the pool needs to instantiate.
	inst, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		return fmt.Errorf("获取 PDFium 实例失败：%w", err)
	}
	defer inst.Close()

	srv := &server{
		out:      out,
		inst:     inst,
		docs:     map[uint32]*openDoc{},
		readWait: map[uint32]chan pdf.Frame{},
	}

	// Queue parent commands separately from reverse-read responses so PDFium's
	// synchronous m_GetBlock callbacks never deadlock on stdin.
	cmdCh := make(chan pdf.Frame, 16)
	go func() {
		defer close(cmdCh)
		for {
			f, err := pdf.ReadFrame(in)
			if err != nil {
				srv.failAllReads()
				return
			}
			if f.Kind == pdf.MsgReadResp {
				srv.deliverRead(f)
				continue
			}
			cmdCh <- f
		}
	}()

	for f := range cmdCh {
		srv.handle(f)
	}
	for id, d := range srv.docs {
		_, _ = srv.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
		delete(srv.docs, id)
	}
	return nil
}

func (s *server) writeFrame(f pdf.Frame) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return pdf.WriteFrame(s.out, f)
}

func (s *server) writeError(reqID uint32, code uint8, msg string) {
	buf := make([]byte, 1+len(msg))
	buf[0] = code
	copy(buf[1:], msg)
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgError, ReqID: reqID, Payload: buf})
}

func (s *server) deliverRead(f pdf.Frame) {
	s.readMu.Lock()
	ch := s.readWait[f.ReqID]
	delete(s.readWait, f.ReqID)
	s.readMu.Unlock()
	if ch != nil {
		ch <- f
	}
}

func (s *server) failAllReads() {
	s.readMu.Lock()
	s.closed = true
	for id, ch := range s.readWait {
		delete(s.readWait, id)
		close(ch)
	}
	s.readMu.Unlock()
}

func (s *server) readRemote(docID uint32, offset int64, length int) ([]byte, error) {
	reqID := s.readSeq.Add(1)
	ch := make(chan pdf.Frame, 1)
	s.readMu.Lock()
	if s.closed {
		s.readMu.Unlock()
		return nil, io.EOF
	}
	s.readWait[reqID] = ch
	s.readMu.Unlock()

	var payload [16]byte
	binary.BigEndian.PutUint32(payload[0:4], docID)
	binary.BigEndian.PutUint64(payload[4:12], uint64(offset))
	binary.BigEndian.PutUint32(payload[12:16], uint32(length))
	if err := s.writeFrame(pdf.Frame{Kind: pdf.MsgReadReq, ReqID: reqID, Payload: payload[:]}); err != nil {
		s.readMu.Lock()
		delete(s.readWait, reqID)
		s.readMu.Unlock()
		return nil, err
	}
	resp, ok := <-ch
	if !ok {
		return nil, io.EOF
	}
	if len(resp.Payload) < 4 {
		return nil, errors.New("无效的读取响应")
	}
	errLen := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	if errLen > 0 {
		if 4+errLen > len(resp.Payload) {
			return nil, errors.New("读取响应错误长度无效")
		}
		return nil, errors.New(string(resp.Payload[4 : 4+errLen]))
	}
	return resp.Payload[4:], nil
}

// remoteReader implements io.ReadSeeker for go-pdfium's custom file access.
type remoteReader struct {
	srv   *server
	docID uint32
	size  int64
	pos   int64
}

func (r *remoteReader) Seek(offset int64, whence int) (int64, error) {
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = r.pos + offset
	case io.SeekEnd:
		next = r.size + offset
	default:
		return 0, fmt.Errorf("invalid whence: %d", whence)
	}
	if next < 0 {
		return 0, fmt.Errorf("negative seek offset: %d", next)
	}
	r.pos = next
	return next, nil
}

func (r *remoteReader) Read(p []byte) (int, error) {
	if r.pos >= r.size {
		return 0, io.EOF
	}
	want := len(p)
	if rem := r.size - r.pos; int64(want) > rem {
		want = int(rem)
	}
	data, err := r.srv.readRemote(r.docID, r.pos, want)
	if err != nil {
		return 0, err
	}
	n := copy(p[:want], data)
	r.pos += int64(n)
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (s *server) handle(f pdf.Frame) {
	switch f.Kind {
	case pdf.MsgOpen:
		s.handleOpen(f)
	case pdf.MsgPageSizes:
		s.handlePageSizes(f)
	case pdf.MsgRender:
		s.handleRender(f)
	case pdf.MsgClose:
		s.handleClose(f)
	default:
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("未知的请求类型：%d", f.Kind))
	}
}

func (s *server) handleOpen(f pdf.Frame) {
	if len(f.Payload) != 12 {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "无效的打开请求")
		return
	}
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	size := int64(binary.BigEndian.Uint64(f.Payload[4:12]))
	if size <= 0 {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "文件为空")
		return
	}
	if old, ok := s.docs[docID]; ok {
		_, _ = s.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: old.ref})
		delete(s.docs, docID)
	}
	rr := &remoteReader{srv: s, docID: docID, size: size}
	res, err := s.inst.OpenDocument(&requests.OpenDocument{
		FileReader:     rr,
		FileReaderSize: size,
	})
	if err != nil {
		if errors.Is(err, pdfium_errors.ErrPassword) {
			s.writeError(f.ReqID, pdf.ErrCodePassword, pdf.ErrPassword.Error())
			return
		}
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, translateOpenError(err))
		return
	}
	cnt, err := s.inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: res.Document})
	if err != nil {
		_, _ = s.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: res.Document})
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, err.Error())
		return
	}
	s.docs[docID] = &openDoc{ref: res.Document, pages: cnt.PageCount}
	var out [4]byte
	binary.BigEndian.PutUint32(out[0:4], uint32(cnt.PageCount))
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgOpenResp, ReqID: f.ReqID, Payload: out[:]})
}

func translateOpenError(err error) string {
	switch {
	case errors.Is(err, pdfium_errors.ErrFormat):
		return "不是有效的 PDF 文件，或文件已损坏"
	case errors.Is(err, pdfium_errors.ErrSecurity):
		return "不支持此 PDF 的加密方案"
	case errors.Is(err, pdfium_errors.ErrFile):
		return "无法读取 PDF 文件"
	default:
		return err.Error()
	}
}

func (s *server) handlePageSizes(f pdf.Frame) {
	if len(f.Payload) != 12 {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "无效的页面尺寸请求")
		return
	}
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	start := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	count := int(binary.BigEndian.Uint32(f.Payload[8:12]))
	d := s.docs[docID]
	if d == nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "文档未打开")
		return
	}
	if start < 0 || start > d.pages {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("页码越界：%d", start))
		return
	}
	if count == 0 || start+count > d.pages {
		count = d.pages - start
	}
	buf := make([]byte, 4+count*16)
	binary.BigEndian.PutUint32(buf[0:4], uint32(count))
	for i := range count {
		idx := start + i
		sz, err := s.inst.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{
			Document: d.ref,
			Index:    idx,
		})
		if err != nil {
			s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页尺寸失败：%v", idx+1, err))
			return
		}
		off := 4 + i*16
		binary.BigEndian.PutUint64(buf[off:off+8], math.Float64bits(sz.Width))
		binary.BigEndian.PutUint64(buf[off+8:off+16], math.Float64bits(sz.Height))
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgPageSizesResp, ReqID: f.ReqID, Payload: buf})
}

func (s *server) handleRender(f pdf.Frame) {
	if len(f.Payload) != 16 {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "无效的渲染请求")
		return
	}
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	pageIndex := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	width := int(binary.BigEndian.Uint32(f.Payload[8:12]))
	height := int(binary.BigEndian.Uint32(f.Payload[12:16]))
	if width < 1 || height < 1 || width > pdf.MaxRenderSide || height > pdf.MaxRenderSide {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("无效的渲染尺寸：%dx%d", width, height))
		return
	}
	d := s.docs[docID]
	if d == nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "文档未打开")
		return
	}
	r, err := s.inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Width:       width,
		Height:      height,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		Page: requests.Page{
			ByIndex: &requests.PageByIndex{
				Document: d.ref,
				Index:    pageIndex,
			},
		},
	})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("渲染第 %d 页失败：%v", pageIndex+1, err))
		return
	}
	defer r.Cleanup()

	img := r.Result.Image
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	buf := make([]byte, 8+len(img.Pix))
	binary.BigEndian.PutUint32(buf[0:4], uint32(w))
	binary.BigEndian.PutUint32(buf[4:8], uint32(h))
	copy(buf[8:], img.Pix)
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgRenderResp, ReqID: f.ReqID, Payload: buf})
}

func (s *server) handleClose(f pdf.Frame) {
	if len(f.Payload) != 4 {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, "无效的关闭请求")
		return
	}
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	if d, ok := s.docs[docID]; ok {
		_, _ = s.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
		delete(s.docs, docID)
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgCloseResp, ReqID: f.ReqID})
}
