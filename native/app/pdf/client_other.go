//go:build !js

package pdf

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1molchuan/trizano/native/app/store"
)

// WorkerSubcommand names the self-invoked pdf-worker subcommand on desktop.
var WorkerSubcommand string

// CacheDir overrides the wazero compilation cache directory (for tests and cmd/shot).
var CacheDir string

// IdleTimeout is how long an idle pdf-worker waits before exiting to release WASM memory.
var IdleTimeout = 30 * time.Second

// ReadSource supplies file bytes on demand for pdf-worker's reverse reads.
type ReadSource interface {
	Size() int64
	ReadAt(ctx context.Context, offset int64, length int) ([]byte, error)
}

// Request scheduling priorities for the serial pdf-worker process.
// High-priority rendering always cuts in front of normal metadata and low-priority search.
const (
	prioHigh   = 0
	prioNormal = 1
	prioLow    = 2
)

// Doc is a PDF document opened in pdf-worker.
type Doc struct {
	id           uint32
	src          ReadSource
	password     string
	hasBookmarks bool
	mu           sync.Mutex
	pages        []PageSize
	known        []bool
	proc         *workerProc
	closed       bool
}

// Pages returns each page's size in PDF points (placeholders beyond page 1 for
// > 2 MiB files until PageSize resolves them on scroll).
func (d *Doc) Pages() []PageSize {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]PageSize(nil), d.pages...)
}

// HasBookmarks reports whether the document has at least one outline entry.
func (d *Doc) HasBookmarks() bool {
	return d.hasBookmarks
}

type workerReq struct {
	kind      uint8
	payload   []byte
	prio      int
	respCh    chan Frame
	errCh     chan error
	cancelled atomic.Bool
}

type workerProc struct {
	cmd         *exec.Cmd
	pid         int
	in          io.WriteCloser
	writeMu     sync.Mutex
	waiting     map[uint32]chan Frame
	queues      [3][]*workerReq
	wake        chan struct{}
	inflight    int
	idle        *time.Timer
	idleStopped bool
	exited      bool
	exitErr     error
	done        chan struct{}
}

var mgr struct {
	mu      sync.Mutex
	proc    *workerProc
	nextDoc uint32
	nextReq uint32
	docs    map[uint32]*Doc
}

func init() {
	mgr.docs = map[uint32]*Doc{}
}

func cacheBaseDir() string {
	if CacheDir != "" {
		return CacheDir
	}
	return filepath.Join(filepath.Dir(store.Path), "pdfium-cache")
}

// WorkerPID returns the active pdf-worker PID, or 0 when idle.
func WorkerPID() int {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	if mgr.proc == nil {
		return 0
	}
	return mgr.proc.pid
}

// warmWorker starts pdf-worker in the background so its startup overlaps with
// the initial HTTP Range round trip.
func warmWorker() {
	if WorkerSubcommand == "" {
		return
	}
	mgr.mu.Lock()
	_, _ = ensureWorkerLocked()
	mgr.mu.Unlock()
}

// errIdleStopped signals that a worker was closed for idleness between
// acquiring its handle and sending a request, so callers restart cleanly.
var errIdleStopped = errors.New("worker stopped while idle")

// Open opens src in pdf-worker without a password and fetches its initial page sizes.
func Open(ctx context.Context, src ReadSource) (*Doc, error) {
	return OpenWithPassword(ctx, src, "")
}

// OpenWithPassword opens src in pdf-worker with an optional password kept only
// in memory for this open document.
func OpenWithPassword(ctx context.Context, src ReadSource, password string) (*Doc, error) {
	mgr.mu.Lock()
	mgr.nextDoc++
	doc := &Doc{id: mgr.nextDoc, src: src, password: password}
	mgr.docs[doc.id] = doc
	mgr.mu.Unlock()

	var (
		p            *workerProc
		pageCount    int
		hasBookmarks bool
		sizes        []PageSize
		err          error
	)
	for {
		mgr.mu.Lock()
		p, err = ensureWorkerLocked()
		if err != nil {
			delete(mgr.docs, doc.id)
			doc.closed = true
			doc.password = ""
			mgr.mu.Unlock()
			return nil, err
		}
		doc.proc = p
		mgr.mu.Unlock()

		pageCount, hasBookmarks, err = openOnProc(ctx, p, doc)
		if errors.Is(err, errIdleStopped) {
			continue
		}
		if err != nil {
			mgr.mu.Lock()
			delete(mgr.docs, doc.id)
			doc.closed = true
			doc.password = ""
			mgr.mu.Unlock()
			return nil, err
		}
		if pageCount > 0 {
			// Small files are already in memory, so fetch every page size up front;
			// large files fetch only page 1 up front to avoid touching every page
			// object across the file over HTTP Range before showing page 1.
			initial := 0
			if src.Size() > smallFileLimit {
				initial = 1
			}
			sizes, err = fetchPageSizes(ctx, p, doc.id, 0, initial)
			if errors.Is(err, errIdleStopped) {
				continue
			}
			if err != nil {
				doc.Close()
				return nil, err
			}
		}
		break
	}
	doc.hasBookmarks = hasBookmarks
	if pageCount > 0 {
		doc.pages = make([]PageSize, pageCount)
		doc.known = make([]bool, pageCount)
		for i := range pageCount {
			if i < len(sizes) {
				doc.pages[i] = sizes[i]
				doc.known[i] = true
			} else {
				doc.pages[i] = sizes[0]
			}
		}
	}
	return doc, nil
}

// runOnDoc executes fn against doc's worker, transparently restarting and
// reopening if the worker exited cleanly for idleness.
func runOnDoc(ctx context.Context, d *Doc, fn func(p *workerProc) error) error {
	for {
		p, reopen, err := prepareProcForDoc(d)
		if err != nil {
			return err
		}
		if reopen {
			if _, _, err := openOnProc(ctx, p, d); err != nil {
				if errors.Is(err, errIdleStopped) {
					continue
				}
				return err
			}
		}
		if err := fn(p); err != nil {
			if errors.Is(err, errIdleStopped) {
				continue
			}
			return err
		}
		return nil
	}
}

// PageSize returns the exact PDF point dimensions of 0-based pageIndex.
func (d *Doc) PageSize(ctx context.Context, pageIndex int) (PageSize, error) {
	d.mu.Lock()
	if d.known[pageIndex] {
		sz := d.pages[pageIndex]
		d.mu.Unlock()
		return sz, nil
	}
	d.mu.Unlock()

	var sizes []PageSize
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		sizes, err = fetchPageSizes(ctx, p, d.id, pageIndex, 1)
		return err
	})
	if err != nil {
		return PageSize{}, err
	}
	d.mu.Lock()
	d.pages[pageIndex] = sizes[0]
	d.known[pageIndex] = true
	d.mu.Unlock()
	return sizes[0], nil
}

// Render rasterizes 0-based pageIndex into an RGBA image fitting width x height.
func (d *Doc) Render(ctx context.Context, pageIndex, width, height int) (*image.RGBA, error) {
	var payload [16]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint32(payload[4:8], uint32(pageIndex))
	binary.BigEndian.PutUint32(payload[8:12], uint32(width))
	binary.BigEndian.PutUint32(payload[12:16], uint32(height))

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, prioHigh, MsgRender, payload[:])
		return err
	})
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgRenderResp || len(resp.Payload) < 8 {
		return nil, errors.New("PDF 渲染进程返回了无效的图像数据")
	}
	w := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	h := int(binary.BigEndian.Uint32(resp.Payload[4:8]))
	if w < 1 || h < 1 || w > MaxRenderSide || h > MaxRenderSide || len(resp.Payload) != 8+w*h*4 {
		return nil, fmt.Errorf("PDF 渲染进程返回了异常尺寸：%dx%d", w, h)
	}
	return &image.RGBA{
		Pix:    resp.Payload[8:],
		Stride: 4 * w,
		Rect:   image.Rect(0, 0, w, h),
	}, nil
}

// Bookmarks returns the flattened outline tree for the document.
func (d *Doc) Bookmarks(ctx context.Context) ([]Bookmark, error) {
	var payload [4]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, prioNormal, MsgBookmarks, payload[:])
		return err
	})
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgBookmarksResp || len(resp.Payload) < 4 {
		return nil, errors.New("PDF 渲染进程返回了无效的目录数据")
	}
	n := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	out := make([]Bookmark, 0, n)
	off := 4
	for range n {
		if off+10 > len(resp.Payload) {
			return nil, errors.New("PDF 目录数据不完整")
		}
		depth := int(binary.BigEndian.Uint16(resp.Payload[off : off+2]))
		pageIdx := int(int32(binary.BigEndian.Uint32(resp.Payload[off+2 : off+6])))
		tLen := int(binary.BigEndian.Uint32(resp.Payload[off+6 : off+10]))
		off += 10
		if off+tLen > len(resp.Payload) {
			return nil, errors.New("PDF 目录标题长度越界")
		}
		out = append(out, Bookmark{
			Title:     string(resp.Payload[off : off+tLen]),
			PageIndex: pageIdx,
			Depth:     depth,
		})
		off += tLen
	}
	return out, nil
}

// PageText returns all characters and normalized bounding boxes on pageIndex.
func (d *Doc) PageText(ctx context.Context, pageIndex int) (*PageText, error) {
	var payload [8]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint32(payload[4:8], uint32(pageIndex))

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, prioNormal, MsgPageText, payload[:])
		return err
	})
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgPageTextResp || len(resp.Payload) < 4 {
		return nil, errors.New("PDF 渲染进程返回了无效的文字数据")
	}
	n := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	if len(resp.Payload) != 4+n*20 {
		return nil, errors.New("PDF 文字数据长度不匹配")
	}
	chars := make([]TextChar, n)
	for i := range n {
		off := 4 + i*20
		chars[i] = TextChar{
			Rune: rune(binary.BigEndian.Uint32(resp.Payload[off : off+4])),
			Box: NormRect{
				Left:   math.Float32frombits(binary.BigEndian.Uint32(resp.Payload[off+4 : off+8])),
				Top:    math.Float32frombits(binary.BigEndian.Uint32(resp.Payload[off+8 : off+12])),
				Right:  math.Float32frombits(binary.BigEndian.Uint32(resp.Payload[off+12 : off+16])),
				Bottom: math.Float32frombits(binary.BigEndian.Uint32(resp.Payload[off+16 : off+20])),
			},
		}
	}
	return &PageText{Chars: chars}, nil
}

// PageLinks returns all annotation and plain-text web links on pageIndex.
func (d *Doc) PageLinks(ctx context.Context, pageIndex int) ([]PageLink, error) {
	var payload [8]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint32(payload[4:8], uint32(pageIndex))

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, prioNormal, MsgPageLinks, payload[:])
		return err
	})
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgPageLinksResp || len(resp.Payload) < 4 {
		return nil, errors.New("PDF 渲染进程返回了无效的链接数据")
	}
	n := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	out := make([]PageLink, 0, n)
	off := 4
	for range n {
		if off+9 > len(resp.Payload) {
			return nil, errors.New("PDF 链接数据不完整")
		}
		kind := LinkKind(resp.Payload[off])
		pageIdx := int(int32(binary.BigEndian.Uint32(resp.Payload[off+1 : off+5])))
		uLen := int(binary.BigEndian.Uint32(resp.Payload[off+5 : off+9]))
		off += 9
		if off+uLen+2 > len(resp.Payload) {
			return nil, errors.New("PDF 链接地址越界")
		}
		url := string(resp.Payload[off : off+uLen])
		off += uLen
		rCount := int(binary.BigEndian.Uint16(resp.Payload[off : off+2]))
		off += 2
		if off+rCount*16 > len(resp.Payload) {
			return nil, errors.New("PDF 链接区域越界")
		}
		rects := make([]NormRect, rCount)
		for ri := range rCount {
			rects[ri] = decodeNormRect(resp.Payload[off : off+16])
			off += 16
		}
		out = append(out, PageLink{
			Kind:      kind,
			PageIndex: pageIdx,
			URL:       url,
			Rects:     rects,
		})
	}
	return out, nil
}

// SearchPage searches a single page at low worker priority so interactive
// page renders can always cut in ahead of background search batches.
func (d *Doc) SearchPage(ctx context.Context, pageIndex int, query string, matchCase bool) ([]SearchHit, error) {
	payload := make([]byte, 13+len(query))
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint32(payload[4:8], uint32(pageIndex))
	if matchCase {
		payload[8] = SearchFlagMatchCase
	}
	binary.BigEndian.PutUint32(payload[9:13], uint32(len(query)))
	copy(payload[13:], query)

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, prioLow, MsgSearchPage, payload)
		return err
	})
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgSearchPageResp || len(resp.Payload) < 4 {
		return nil, errors.New("PDF 渲染进程返回了无效的搜索结果")
	}
	n := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	out := make([]SearchHit, 0, n)
	off := 4
	for range n {
		if off+10 > len(resp.Payload) {
			return nil, errors.New("PDF 搜索结果不完整")
		}
		start := int(binary.BigEndian.Uint32(resp.Payload[off : off+4]))
		count := int(binary.BigEndian.Uint32(resp.Payload[off+4 : off+8]))
		rCount := int(binary.BigEndian.Uint16(resp.Payload[off+8 : off+10]))
		off += 10
		if off+rCount*16 > len(resp.Payload) {
			return nil, errors.New("PDF 搜索高亮区域越界")
		}
		rects := make([]NormRect, rCount)
		for ri := range rCount {
			rects[ri] = decodeNormRect(resp.Payload[off : off+16])
			off += 16
		}
		out = append(out, SearchHit{Start: start, Count: count, Rects: rects})
	}
	return out, nil
}

func decodeNormRect(b []byte) NormRect {
	return NormRect{
		Left:   math.Float32frombits(binary.BigEndian.Uint32(b[0:4])),
		Top:    math.Float32frombits(binary.BigEndian.Uint32(b[4:8])),
		Right:  math.Float32frombits(binary.BigEndian.Uint32(b[8:12])),
		Bottom: math.Float32frombits(binary.BigEndian.Uint32(b[12:16])),
	}
}

// Close releases the document in pdf-worker and clears any in-memory password.
func (d *Doc) Close() {
	mgr.mu.Lock()
	if d.closed {
		mgr.mu.Unlock()
		return
	}
	d.closed = true
	d.password = ""
	delete(mgr.docs, d.id)
	p := d.proc
	active := p != nil && mgr.proc == p && !p.exited && !p.idleStopped
	mgr.mu.Unlock()

	if !active {
		return
	}
	var payload [4]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = p.call(ctx, prioHigh, MsgClose, payload[:])
}

func prepareProcForDoc(d *Doc) (*workerProc, bool, error) {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	if d.closed {
		return nil, false, errors.New("文档已关闭")
	}
	if d.proc != nil && !d.proc.exited && !d.proc.idleStopped {
		return d.proc, false, nil
	}
	// Unexpected crash: surface the error so the panel shows Retry.
	if d.proc != nil && !d.proc.idleStopped {
		return nil, false, d.proc.exitError()
	}
	// Worker exited or is exiting after idle timeout: restart and reopen transparently.
	p, err := ensureWorkerLocked()
	if err != nil {
		return nil, false, err
	}
	d.proc = p
	return p, true, nil
}

func openOnProc(ctx context.Context, p *workerProc, d *Doc) (int, bool, error) {
	payload := make([]byte, 16+len(d.password))
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint64(payload[4:12], uint64(d.src.Size()))
	binary.BigEndian.PutUint32(payload[12:16], uint32(len(d.password)))
	copy(payload[16:], d.password)
	resp, err := p.call(ctx, prioHigh, MsgOpen, payload)
	if err != nil {
		return 0, false, err
	}
	if resp.Kind != MsgOpenResp || len(resp.Payload) != 5 {
		return 0, false, errors.New("PDF 渲染进程返回了无效的打开响应")
	}
	return int(binary.BigEndian.Uint32(resp.Payload[0:4])), resp.Payload[4] != 0, nil
}

func fetchPageSizes(ctx context.Context, p *workerProc, docID uint32, start, count int) ([]PageSize, error) {
	var payload [12]byte
	binary.BigEndian.PutUint32(payload[0:4], docID)
	binary.BigEndian.PutUint32(payload[4:8], uint32(start))
	binary.BigEndian.PutUint32(payload[8:12], uint32(count))
	resp, err := p.call(ctx, prioHigh, MsgPageSizes, payload[:])
	if err != nil {
		return nil, err
	}
	if resp.Kind != MsgPageSizesResp || len(resp.Payload) < 4 {
		return nil, errors.New("PDF 渲染进程返回了无效的页面尺寸")
	}
	n := int(binary.BigEndian.Uint32(resp.Payload[0:4]))
	if len(resp.Payload) != 4+n*16 {
		return nil, errors.New("PDF 渲染进程返回的页面尺寸长度不匹配")
	}
	out := make([]PageSize, n)
	for i := range n {
		off := 4 + i*16
		out[i] = PageSize{
			Width:  math.Float64frombits(binary.BigEndian.Uint64(resp.Payload[off : off+8])),
			Height: math.Float64frombits(binary.BigEndian.Uint64(resp.Payload[off+8 : off+16])),
		}
	}
	return out, nil
}

// ensureWorkerLocked returns the active worker process or spawns one.
// Caller holds mgr.mu.
func ensureWorkerLocked() (*workerProc, error) {
	if mgr.proc != nil && !mgr.proc.exited && !mgr.proc.idleStopped {
		return mgr.proc, nil
	}
	if WorkerSubcommand == "" {
		return nil, errors.New("当前程序不支持 PDF 渲染子进程")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("定位程序路径失败：%w", err)
	}
	cmd := exec.Command(exe, WorkerSubcommand, cacheBaseDir())
	configureProc(cmd)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		in.Close()
		return nil, fmt.Errorf("启动 PDF 渲染进程失败：%w", err)
	}
	p := &workerProc{
		cmd:     cmd,
		pid:     cmd.Process.Pid,
		in:      in,
		waiting: map[uint32]chan Frame{},
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	mgr.proc = p
	go p.readLoop(out)
	go p.dispatchLoop()
	return p, nil
}

func (p *workerProc) exitError() error {
	if p.exitErr != nil {
		return fmt.Errorf("%w：%v", ErrWorkerExited, p.exitErr)
	}
	return ErrWorkerExited
}

func (p *workerProc) writeFrame(f Frame) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	return WriteFrame(p.in, f)
}

func (p *workerProc) signalWake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *workerProc) call(ctx context.Context, prio int, kind uint8, payload []byte) (Frame, error) {
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	req := &workerReq{
		kind:    kind,
		payload: payload,
		prio:    prio,
		respCh:  make(chan Frame, 1),
		errCh:   make(chan error, 1),
	}

	mgr.mu.Lock()
	if p.idleStopped {
		mgr.mu.Unlock()
		return Frame{}, errIdleStopped
	}
	if p.exited {
		err := p.exitError()
		mgr.mu.Unlock()
		return Frame{}, err
	}
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	p.inflight++
	p.queues[prio] = append(p.queues[prio], req)
	mgr.mu.Unlock()
	p.signalWake()

	select {
	case resp := <-req.respCh:
		if resp.Kind == MsgError {
			return Frame{}, decodeWorkerError(resp.Payload)
		}
		return resp, nil
	case err := <-req.errCh:
		return Frame{}, err
	case <-ctx.Done():
		req.cancelled.Store(true)
		p.signalWake()
		return Frame{}, ctx.Err()
	}
}

func (p *workerProc) finishOneLocked() {
	p.inflight--
	if p.inflight == 0 && mgr.proc == p && !p.exited && !p.idleStopped {
		p.idle = time.AfterFunc(IdleTimeout, func() { stopIdle(p) })
	}
}

func (p *workerProc) popNextLocked() *workerReq {
	for pr := range len(p.queues) {
		for len(p.queues[pr]) > 0 {
			req := p.queues[pr][0]
			p.queues[pr] = p.queues[pr][1:]
			if req.cancelled.Load() {
				p.finishOneLocked()
				continue
			}
			return req
		}
	}
	return nil
}

func (p *workerProc) failQueuedLocked(err error) {
	for pr := range len(p.queues) {
		for _, req := range p.queues[pr] {
			req.errCh <- err
			p.inflight--
		}
		p.queues[pr] = nil
	}
}

func (p *workerProc) dispatchLoop() {
	for {
		mgr.mu.Lock()
		req := p.popNextLocked()
		if req == nil {
			stopped := p.exited || p.idleStopped
			mgr.mu.Unlock()
			if stopped {
				return
			}
			select {
			case <-p.wake:
			case <-p.done:
				return
			}
			continue
		}
		mgr.nextReq++
		reqID := mgr.nextReq
		ch := make(chan Frame, 1)
		p.waiting[reqID] = ch
		mgr.mu.Unlock()

		if err := p.writeFrame(Frame{Kind: req.kind, ReqID: reqID, Payload: req.payload}); err != nil {
			mgr.mu.Lock()
			delete(p.waiting, reqID)
			p.finishOneLocked()
			mgr.mu.Unlock()
			req.errCh <- fmt.Errorf("%w：%v", ErrWorkerExited, err)
			continue
		}

		resp, ok := <-ch
		mgr.mu.Lock()
		delete(p.waiting, reqID)
		exitErr := p.exitError()
		p.finishOneLocked()
		mgr.mu.Unlock()
		if !ok {
			req.errCh <- exitErr
			continue
		}
		req.respCh <- resp
	}
}

func decodeWorkerError(payload []byte) error {
	if len(payload) == 0 {
		return errors.New("PDF 渲染失败")
	}
	if payload[0] == ErrCodePassword {
		return ErrPassword
	}
	return errors.New(string(payload[1:]))
}

func (p *workerProc) readLoop(out io.Reader) {
	for {
		f, err := ReadFrame(out)
		if err != nil {
			break
		}
		if f.Kind == MsgReadReq {
			go p.handleRead(f)
			continue
		}
		mgr.mu.Lock()
		ch := p.waiting[f.ReqID]
		delete(p.waiting, f.ReqID)
		mgr.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
	waitErr := p.cmd.Wait()
	mgr.mu.Lock()
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	p.exited = true
	p.exitErr = waitErr
	err := p.exitError()
	p.failQueuedLocked(err)
	for id, ch := range p.waiting {
		delete(p.waiting, id)
		close(ch)
	}
	if mgr.proc == p {
		mgr.proc = nil
	}
	mgr.mu.Unlock()
	close(p.done)
}

func (p *workerProc) handleRead(f Frame) {
	if len(f.Payload) != 16 {
		p.sendReadError(f.ReqID, "invalid read request")
		return
	}
	docID := binary.BigEndian.Uint32(f.Payload[0:4])
	offset := int64(binary.BigEndian.Uint64(f.Payload[4:12]))
	length := int(binary.BigEndian.Uint32(f.Payload[12:16]))

	mgr.mu.Lock()
	doc := mgr.docs[docID]
	mgr.mu.Unlock()
	if doc == nil {
		p.sendReadError(f.ReqID, "文档已关闭")
		return
	}
	// Bound a single block fetch to 30 seconds so a stalled remote node cannot hang the worker forever.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	data, err := doc.src.ReadAt(ctx, offset, length)
	if err != nil {
		p.sendReadError(f.ReqID, err.Error())
		return
	}
	buf := make([]byte, 4+len(data))
	copy(buf[4:], data)
	_ = p.writeFrame(Frame{Kind: MsgReadResp, ReqID: f.ReqID, Payload: buf})
}

func (p *workerProc) sendReadError(reqID uint32, msg string) {
	buf := make([]byte, 4+len(msg))
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(msg)))
	copy(buf[4:], msg)
	_ = p.writeFrame(Frame{Kind: MsgReadResp, ReqID: reqID, Payload: buf})
}

func stopIdle(p *workerProc) {
	mgr.mu.Lock()
	if mgr.proc != p || p.inflight != 0 || p.exited {
		mgr.mu.Unlock()
		return
	}
	p.idleStopped = true
	mgr.proc = nil
	p.in.Close()
	mgr.mu.Unlock()
	p.signalWake()
}
