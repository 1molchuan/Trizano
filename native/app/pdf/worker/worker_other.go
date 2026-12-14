//go:build !js

// Package worker runs PDFium WASM in the pdf-worker child process over stdio.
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

const (
	// maxBookmarkDepth bounds outline recursion on deeply nested or cyclic PDFs.
	maxBookmarkDepth = 16
	// maxBookmarkNodes bounds total outline entries returned for a document.
	maxBookmarkNodes = 2000
	// maxSearchHitsPerPage bounds hits returned for a single page (e.g. 1-char query).
	maxSearchHitsPerPage = 1000
)

//go:embed pdfium.wasm.gz
var wasmGZ []byte

// WasmHash identifies the embedded pdfium.wasm build to isolate wazero's cache.
func WasmHash() string {
	sum := sha256.Sum256(wasmGZ)
	return hex.EncodeToString(sum[:16])
}

// prepareCacheDir creates <baseDir>/<wasmHash> and removes stale hash
// directories left by earlier versions of pdfium.wasm.
func prepareCacheDir(baseDir string) (string, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", err
	}
	hash := WasmHash()
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Name() != hash {
			_ = os.RemoveAll(filepath.Join(baseDir, e.Name()))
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

// Serve runs the pdf-worker stdio loop until in closes.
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

func (s *server) writeFrameParts(kind uint8, reqID uint32, parts ...[]byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return pdf.WriteFrameParts(s.out, kind, reqID, parts...)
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
	case pdf.MsgBookmarks:
		s.handleBookmarks(f)
	case pdf.MsgPageText:
		s.handlePageText(f)
	case pdf.MsgPageLinks:
		s.handlePageLinks(f)
	case pdf.MsgSearchPage:
		s.handleSearchPage(f)
	}
}

func (s *server) handleOpen(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	size := int64(binary.BigEndian.Uint64(f.Payload[4:12]))
	passLen := int(binary.BigEndian.Uint32(f.Payload[12:16]))
	var password *string
	if passLen > 0 {
		pw := string(f.Payload[16 : 16+passLen])
		password = &pw
	}
	rr := &remoteReader{srv: s, docID: docID, size: size}
	res, err := s.inst.OpenDocument(&requests.OpenDocument{
		FileReader:     rr,
		FileReaderSize: size,
		Password:       password,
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
	// Treat an outline probe error as "no bookmarks" so a malformed /Outlines
	// entry never blocks opening and rendering the document.
	firstBM, _ := s.inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: res.Document})
	var hasBookmarks byte
	if firstBM != nil && firstBM.Bookmark != nil {
		hasBookmarks = 1
	}
	s.docs[docID] = &openDoc{ref: res.Document, pages: cnt.PageCount}
	var out [5]byte
	binary.BigEndian.PutUint32(out[0:4], uint32(cnt.PageCount))
	out[4] = hasBookmarks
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
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	start := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	count := int(binary.BigEndian.Uint32(f.Payload[8:12]))
	d := s.docs[docID]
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
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	pageIndex := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	width := int(binary.BigEndian.Uint32(f.Payload[8:12]))
	height := int(binary.BigEndian.Uint32(f.Payload[12:16]))
	d := s.docs[docID]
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
	var dim [8]byte
	binary.BigEndian.PutUint32(dim[0:4], uint32(b.Dx()))
	binary.BigEndian.PutUint32(dim[4:8], uint32(b.Dy()))
	_ = s.writeFrameParts(pdf.MsgRenderResp, f.ReqID, dim[:], img.Pix)
}

func (s *server) handleClose(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	if d, ok := s.docs[docID]; ok {
		_, _ = s.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
		delete(s.docs, docID)
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgCloseResp, ReqID: f.ReqID})
}

// pageAffine maps PDF user-space points to normalized [0..1] device coords
// (top-left origin, page rotation already baked in by PDFium).
type pageAffine struct {
	ox, oy float64
	ux, uy float64
	vx, vy float64
}

func (s *server) computePageAffine(pageRef references.FPDF_PAGE) (pageAffine, error) {
	const devScale = 100000
	const step = 1000.0
	pReq := requests.Page{ByReference: &pageRef}
	sample := func(px, py float64) (float64, float64, error) {
		res, err := s.inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
			Page:   pReq,
			StartX: 0,
			StartY: 0,
			SizeX:  devScale,
			SizeY:  devScale,
			Rotate: enums.FPDF_PAGE_ROTATION_NONE,
			PageX:  px,
			PageY:  py,
		})
		if err != nil {
			return 0, 0, err
		}
		return float64(res.DeviceX) / devScale, float64(res.DeviceY) / devScale, nil
	}
	ox, oy, err := sample(0, 0)
	if err != nil {
		return pageAffine{}, err
	}
	xx, xy, err := sample(step, 0)
	if err != nil {
		return pageAffine{}, err
	}
	yx, yy, err := sample(0, step)
	if err != nil {
		return pageAffine{}, err
	}
	return pageAffine{
		ox: ox, oy: oy,
		ux: (xx - ox) / step, uy: (xy - oy) / step,
		vx: (yx - ox) / step, vy: (yy - oy) / step,
	}, nil
}

func clamp01(v float64) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return float32(v)
}

func (a pageAffine) rect(left, top, right, bottom float64) pdf.NormRect {
	x1 := a.ox + a.ux*left + a.vx*top
	y1 := a.oy + a.uy*left + a.vy*top
	x2 := a.ox + a.ux*right + a.vx*bottom
	y2 := a.oy + a.uy*right + a.vy*bottom
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	return pdf.NormRect{
		Left:   clamp01(x1),
		Top:    clamp01(y1),
		Right:  clamp01(x2),
		Bottom: clamp01(y2),
	}
}

func putNormRect(dst []byte, r pdf.NormRect) {
	binary.BigEndian.PutUint32(dst[0:4], math.Float32bits(r.Left))
	binary.BigEndian.PutUint32(dst[4:8], math.Float32bits(r.Top))
	binary.BigEndian.PutUint32(dst[8:12], math.Float32bits(r.Right))
	binary.BigEndian.PutUint32(dst[12:16], math.Float32bits(r.Bottom))
}

func appendNormRect(buf *bytes.Buffer, r pdf.NormRect) {
	var tmp [16]byte
	putNormRect(tmp[:], r)
	buf.Write(tmp[:])
}

func (s *server) resolveDestPage(doc references.FPDF_DOCUMENT, dest *references.FPDF_DEST) int {
	if dest == nil {
		return -1
	}
	res, err := s.inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{
		Document: doc,
		Dest:     *dest,
	})
	if err != nil {
		return -1
	}
	return res.Index
}

func (s *server) handleBookmarks(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	d := s.docs[docID]

	var items []pdf.Bookmark
	var walk func(parent *references.FPDF_BOOKMARK, depth int) error
	walk = func(parent *references.FPDF_BOOKMARK, depth int) error {
		if depth >= maxBookmarkDepth || len(items) >= maxBookmarkNodes {
			return nil
		}
		first, err := s.inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{
			Document: d.ref,
			Bookmark: parent,
		})
		if err != nil || first.Bookmark == nil {
			return err
		}
		cur := first.Bookmark
		for cur != nil && len(items) < maxBookmarkNodes {
			// Skip missing/malformed titles or destinations on individual outline
			// entries so broken PDFs still show the rest of the outline tree.
			titleRes, err := s.inst.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: *cur})
			title := ""
			if err == nil {
				title = titleRes.Title
			}
			pageIdx := -1
			if destRes, err := s.inst.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: d.ref, Bookmark: *cur}); err == nil && destRes.Dest != nil {
				pageIdx = s.resolveDestPage(d.ref, destRes.Dest)
			} else if actRes, err := s.inst.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{Bookmark: *cur}); err == nil && actRes.Action != nil {
				if typRes, err := s.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: *actRes.Action}); err == nil && typRes.Type == enums.FPDF_ACTION_ACTION_GOTO {
					if adRes, err := s.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: d.ref, Action: *actRes.Action}); err == nil {
						pageIdx = s.resolveDestPage(d.ref, adRes.Dest)
					}
				}
			}
			items = append(items, pdf.Bookmark{
				Title:     title,
				PageIndex: pageIdx,
				Depth:     depth,
			})
			if err := walk(cur, depth+1); err != nil {
				return err
			}
			next, err := s.inst.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{
				Document: d.ref,
				Bookmark: *cur,
			})
			if err != nil {
				return err
			}
			cur = next.Bookmark
		}
		return nil
	}

	if err := walk(nil, 0); err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取目录失败：%v", err))
		return
	}

	var buf bytes.Buffer
	var tmp [10]byte
	binary.BigEndian.PutUint32(tmp[0:4], uint32(len(items)))
	buf.Write(tmp[0:4])
	for _, it := range items {
		binary.BigEndian.PutUint16(tmp[0:2], uint16(it.Depth))
		binary.BigEndian.PutUint32(tmp[2:6], uint32(int32(it.PageIndex)))
		binary.BigEndian.PutUint32(tmp[6:10], uint32(len(it.Title)))
		buf.Write(tmp[0:10])
		buf.WriteString(it.Title)
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgBookmarksResp, ReqID: f.ReqID, Payload: buf.Bytes()})
}

func (s *server) handlePageText(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	pageIndex := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	d := s.docs[docID]

	loaded, err := s.inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: pageIndex})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("加载第 %d 页失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page}) }()

	aff, err := s.computePageAffine(loaded.Page)
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("计算第 %d 页坐标失败：%v", pageIndex+1, err))
		return
	}

	tp, err := s.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{
		Page: requests.Page{ByReference: &loaded.Page},
	})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页文字失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}) }()

	cnt, err := s.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: tp.TextPage})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("统计第 %d 页字符数失败：%v", pageIndex+1, err))
		return
	}

	n := max(0, cnt.Count)
	buf := make([]byte, 4+n*20)
	binary.BigEndian.PutUint32(buf[0:4], uint32(n))
	for i := range n {
		// Unmapped or synthetic characters may have no Unicode value or loose
		// box; keep zero entries so character indices stay aligned with PDFium.
		var r rune
		if u, err := s.inst.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: tp.TextPage, Index: i}); err == nil {
			r = rune(u.Unicode)
		}
		var box pdf.NormRect
		if r != '\r' && r != '\n' {
			if lb, err := s.inst.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: tp.TextPage, Index: i}); err == nil {
				box = aff.rect(float64(lb.Rect.Left), float64(lb.Rect.Top), float64(lb.Rect.Right), float64(lb.Rect.Bottom))
			}
		}
		off := 4 + i*20
		binary.BigEndian.PutUint32(buf[off:off+4], uint32(r))
		putNormRect(buf[off+4:off+20], box)
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgPageTextResp, ReqID: f.ReqID, Payload: buf})
}

func (s *server) handlePageLinks(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	pageIndex := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	d := s.docs[docID]

	loaded, err := s.inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: pageIndex})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("加载第 %d 页失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page}) }()

	aff, err := s.computePageAffine(loaded.Page)
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("计算第 %d 页坐标失败：%v", pageIndex+1, err))
		return
	}

	var links []pdf.PageLink
	pReq := requests.Page{ByReference: &loaded.Page}

	// 1. Annotation links via FPDFLink_Enumerate.
	startPos := 0
	for {
		en, err := s.inst.FPDFLink_Enumerate(&requests.FPDFLink_Enumerate{Page: pReq, StartPos: startPos})
		if err != nil {
			s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("枚举第 %d 页链接失败：%v", pageIndex+1, err))
			return
		}
		if en.Link == nil || en.NextStartPos == nil {
			break
		}
		startPos = *en.NextStartPos
		// Skip individual annotations with missing or unsupported targets/rects;
		// malformed PDFs often include non-GoTo/URI link annotations.
		var lk pdf.PageLink
		if destRes, err := s.inst.FPDFLink_GetDest(&requests.FPDFLink_GetDest{Document: d.ref, Link: *en.Link}); err == nil && destRes.Dest != nil {
			if target := s.resolveDestPage(d.ref, destRes.Dest); target >= 0 {
				lk.Kind = pdf.LinkGoTo
				lk.PageIndex = target
			}
		} else if actRes, err := s.inst.FPDFLink_GetAction(&requests.FPDFLink_GetAction{Link: *en.Link}); err == nil && actRes.Action != nil {
			if typRes, err := s.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: *actRes.Action}); err == nil {
				switch typRes.Type {
				case enums.FPDF_ACTION_ACTION_GOTO:
					if adRes, err := s.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: d.ref, Action: *actRes.Action}); err == nil {
						if target := s.resolveDestPage(d.ref, adRes.Dest); target >= 0 {
							lk.Kind = pdf.LinkGoTo
							lk.PageIndex = target
						}
					}
				case enums.FPDF_ACTION_ACTION_URI:
					if uriRes, err := s.inst.FPDFAction_GetURIPath(&requests.FPDFAction_GetURIPath{Document: d.ref, Action: *actRes.Action}); err == nil && uriRes.URIPath != nil && *uriRes.URIPath != "" {
						lk.Kind = pdf.LinkURI
						lk.URL = *uriRes.URIPath
					}
				}
			}
		}
		if lk.Kind == 0 {
			continue
		}
		if rectRes, err := s.inst.FPDFLink_GetAnnotRect(&requests.FPDFLink_GetAnnotRect{Link: *en.Link}); err == nil && rectRes.Rect != nil {
			nr := aff.rect(float64(rectRes.Rect.Left), float64(rectRes.Rect.Top), float64(rectRes.Rect.Right), float64(rectRes.Rect.Bottom))
			if !nr.Empty() {
				lk.Rects = []pdf.NormRect{nr}
				links = append(links, lk)
			}
		}
	}

	// 2. Plain-text web links via FPDFLink_LoadWebLinks.
	tp, err := s.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: pReq})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("加载第 %d 页文字层失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}) }()

	wl, err := s.inst.FPDFLink_LoadWebLinks(&requests.FPDFLink_LoadWebLinks{TextPage: tp.TextPage})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("解析第 %d 页正文链接失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDFLink_CloseWebLinks(&requests.FPDFLink_CloseWebLinks{PageLink: wl.PageLink}) }()

	cnt, err := s.inst.FPDFLink_CountWebLinks(&requests.FPDFLink_CountWebLinks{PageLink: wl.PageLink})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("统计第 %d 页正文链接失败：%v", pageIndex+1, err))
		return
	}
	for i := range cnt.Count {
		// Skip individual web links whose URL or rects fail to extract.
		urlRes, err := s.inst.FPDFLink_GetURL(&requests.FPDFLink_GetURL{PageLink: wl.PageLink, Index: i})
		if err != nil || urlRes.URL == "" {
			continue
		}
		rcRes, err := s.inst.FPDFLink_CountRects(&requests.FPDFLink_CountRects{PageLink: wl.PageLink, Index: i})
		if err != nil || rcRes.Count <= 0 {
			continue
		}
		var rects []pdf.NormRect
		for ri := range rcRes.Count {
			r, err := s.inst.FPDFLink_GetRect(&requests.FPDFLink_GetRect{PageLink: wl.PageLink, Index: i, RectIndex: ri})
			if err != nil {
				continue
			}
			nr := aff.rect(r.Left, r.Top, r.Right, r.Bottom)
			if !nr.Empty() {
				rects = append(rects, nr)
			}
		}
		if len(rects) > 0 && !duplicateURILink(links, urlRes.URL, rects[0]) {
			links = append(links, pdf.PageLink{
				Kind:  pdf.LinkURI,
				URL:   urlRes.URL,
				Rects: rects,
			})
		}
	}

	var buf bytes.Buffer
	var tmp [10]byte
	binary.BigEndian.PutUint32(tmp[0:4], uint32(len(links)))
	buf.Write(tmp[0:4])
	for _, lk := range links {
		tmp[0] = byte(lk.Kind)
		binary.BigEndian.PutUint32(tmp[1:5], uint32(int32(lk.PageIndex)))
		binary.BigEndian.PutUint32(tmp[5:9], uint32(len(lk.URL)))
		buf.Write(tmp[0:9])
		buf.WriteString(lk.URL)
		binary.BigEndian.PutUint16(tmp[0:2], uint16(len(lk.Rects)))
		buf.Write(tmp[0:2])
		for _, r := range lk.Rects {
			appendNormRect(&buf, r)
		}
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgPageLinksResp, ReqID: f.ReqID, Payload: buf.Bytes()})
}

func duplicateURILink(existing []pdf.PageLink, url string, first pdf.NormRect) bool {
	cx := (first.Left + first.Right) / 2
	cy := (first.Top + first.Bottom) / 2
	for _, lk := range existing {
		if lk.Kind == pdf.LinkURI && lk.URL == url {
			for _, r := range lk.Rects {
				if r.Contains(cx, cy, 0.005) {
					return true
				}
			}
		}
	}
	return false
}

func (s *server) handleSearchPage(f pdf.Frame) {
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	pageIndex := int(binary.BigEndian.Uint32(f.Payload[4:8]))
	flags := f.Payload[8]
	qLen := int(binary.BigEndian.Uint32(f.Payload[9:13]))
	query := string(f.Payload[13 : 13+qLen])
	d := s.docs[docID]

	loaded, err := s.inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: pageIndex})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("搜索第 %d 页失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page}) }()

	aff, err := s.computePageAffine(loaded.Page)
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("计算第 %d 页坐标失败：%v", pageIndex+1, err))
		return
	}

	tp, err := s.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{
		Page: requests.Page{ByReference: &loaded.Page},
	})
	if err != nil {
		s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("搜索第 %d 页文字失败：%v", pageIndex+1, err))
		return
	}
	defer func() { _, _ = s.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}) }()

	var findFlags requests.FPDFText_FindStartFlag
	if flags&pdf.SearchFlagMatchCase != 0 {
		findFlags = requests.FPDFText_FindStartFlag_MATCHCASE
	}
	var hits []pdf.SearchHit
	if query != "" {
		sh, err := s.inst.FPDFText_FindStart(&requests.FPDFText_FindStart{
			TextPage:   tp.TextPage,
			Find:       query,
			Flags:      findFlags,
			StartIndex: 0,
		})
		if err != nil {
			s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("在第 %d 页启动搜索失败：%v", pageIndex+1, err))
			return
		}
		defer func() { _, _ = s.inst.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: sh.Search}) }()
		for len(hits) < maxSearchHitsPerPage {
			nxt, err := s.inst.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: sh.Search})
			if err != nil {
				s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("搜索第 %d 页失败：%v", pageIndex+1, err))
				return
			}
			if !nxt.GotMatch {
				break
			}
			idxRes, err := s.inst.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: sh.Search})
			if err != nil {
				s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页命中位置失败：%v", pageIndex+1, err))
				return
			}
			cntRes, err := s.inst.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: sh.Search})
			if err != nil {
				s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页命中长度失败：%v", pageIndex+1, err))
				return
			}
			rcRes, err := s.inst.FPDFText_CountRects(&requests.FPDFText_CountRects{
				TextPage:   tp.TextPage,
				StartIndex: idxRes.Index,
				Count:      cntRes.Count,
			})
			if err != nil {
				s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页高亮区域失败：%v", pageIndex+1, err))
				return
			}
			rects := make([]pdf.NormRect, 0, rcRes.Count)
			for ri := range rcRes.Count {
				r, err := s.inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: tp.TextPage, Index: ri})
				if err != nil {
					s.writeError(f.ReqID, pdf.ErrCodeGeneral, fmt.Sprintf("读取第 %d 页高亮矩形失败：%v", pageIndex+1, err))
					return
				}
				nr := aff.rect(r.Left, r.Top, r.Right, r.Bottom)
				if !nr.Empty() {
					rects = append(rects, nr)
				}
			}
			if len(rects) > 0 {
				hits = append(hits, pdf.SearchHit{
					Start: idxRes.Index,
					Count: cntRes.Count,
					Rects: rects,
				})
			}
		}
	}

	var buf bytes.Buffer
	var tmp [10]byte
	binary.BigEndian.PutUint32(tmp[0:4], uint32(len(hits)))
	buf.Write(tmp[0:4])
	for _, h := range hits {
		binary.BigEndian.PutUint32(tmp[0:4], uint32(h.Start))
		binary.BigEndian.PutUint32(tmp[4:8], uint32(h.Count))
		binary.BigEndian.PutUint16(tmp[8:10], uint16(len(h.Rects)))
		buf.Write(tmp[0:10])
		for _, r := range h.Rects {
			appendNormRect(&buf, r)
		}
	}
	_ = s.writeFrame(pdf.Frame{Kind: pdf.MsgSearchPageResp, ReqID: f.ReqID, Payload: buf.Bytes()})
}
