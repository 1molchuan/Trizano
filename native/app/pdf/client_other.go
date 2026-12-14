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
	"time"

	"github.com/1molchuan/trizano/native/app/store"
)

// WorkerSubcommand is the subcommand of this binary that runs pdf-worker, set
// by package desktop on desktop builds.
var WorkerSubcommand string

// CacheDir overrides the base directory for wazero's PDFium compilation cache.
// When empty, cacheBaseDir places it under the application data directory.
var CacheDir string

// IdleTimeout is how long an idle pdf-worker stays alive before exiting so the
// OS reclaims all of its WASM memory.
var IdleTimeout = 30 * time.Second

// ReadSource supplies file bytes on demand to pdf-worker via reverse requests.
type ReadSource interface {
	Size() int64
	ReadAt(ctx context.Context, offset int64, length int) ([]byte, error)
}

// Doc is a PDF document opened in pdf-worker.
type Doc struct {
	id     uint32
	src    ReadSource
	mu     sync.Mutex
	pages  []PageSize
	known  []bool
	proc   *workerProc
	closed bool
}

// Pages returns the document's page sizes in PDF points. For large on-demand
// files (> 2 MiB), pages beyond page 1 initially carry page 1's dimensions as
// placeholders until PageSize resolves them when scrolled into view.
func (d *Doc) Pages() []PageSize {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]PageSize(nil), d.pages...)
}

type workerProc struct {
	cmd         *exec.Cmd
	pid         int
	in          io.WriteCloser
	writeMu     sync.Mutex
	waiting     map[uint32]chan Frame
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

// cacheBaseDir returns the base directory for wazero's compilation cache, under
// the application data directory when configured.
func cacheBaseDir() string {
	if CacheDir != "" {
		return CacheDir
	}
	if store.Path != "" {
		return filepath.Join(filepath.Dir(store.Path), "pdfium-cache")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "top.onemolchuan.code.native", "pdfium-cache")
	}
	return filepath.Join(dir, "top.onemolchuan.code.native", "pdfium-cache")
}

// WorkerPID returns the running pdf-worker PID, or 0 if no worker is active.
func WorkerPID() int {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	if mgr.proc == nil {
		return 0
	}
	return mgr.proc.pid
}

// errIdleStopped signals that a worker was closed for idleness between
// acquiring its handle and sending a request, so callers restart cleanly.
var errIdleStopped = errors.New("worker stopped while idle")

// Open opens a PDF backed by src in pdf-worker and fetches initial page sizes.
func Open(ctx context.Context, src ReadSource) (*Doc, error) {
	mgr.mu.Lock()
	mgr.nextDoc++
	doc := &Doc{id: mgr.nextDoc, src: src}
	mgr.docs[doc.id] = doc
	mgr.mu.Unlock()

	var (
		p         *workerProc
		pageCount int
		sizes     []PageSize
		err       error
	)
	for {
		mgr.mu.Lock()
		p, err = ensureWorkerLocked()
		if err != nil {
			delete(mgr.docs, doc.id)
			doc.closed = true
			mgr.mu.Unlock()
			return nil, err
		}
		doc.proc = p
		mgr.mu.Unlock()

		pageCount, err = openOnProc(ctx, p, doc)
		if errors.Is(err, errIdleStopped) {
			continue
		}
		if err != nil {
			mgr.mu.Lock()
			delete(mgr.docs, doc.id)
			doc.closed = true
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
			if _, err := openOnProc(ctx, p, d); err != nil {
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

// PageSize returns the exact PDF point dimensions of 0-based pageIndex,
// querying pdf-worker on demand if not yet known.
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

// Render renders 0-based pageIndex into an RGBA image fitting width x height
// pixels.
func (d *Doc) Render(ctx context.Context, pageIndex, width, height int) (*image.RGBA, error) {
	var payload [16]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint32(payload[4:8], uint32(pageIndex))
	binary.BigEndian.PutUint32(payload[8:12], uint32(width))
	binary.BigEndian.PutUint32(payload[12:16], uint32(height))

	var resp Frame
	err := runOnDoc(ctx, d, func(p *workerProc) error {
		var err error
		resp, err = p.call(ctx, MsgRender, payload[:])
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

// Close releases the document inside pdf-worker and drops its read source.
func (d *Doc) Close() {
	mgr.mu.Lock()
	if d.closed {
		mgr.mu.Unlock()
		return
	}
	d.closed = true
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
	_, _ = p.call(ctx, MsgClose, payload[:])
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

func openOnProc(ctx context.Context, p *workerProc, d *Doc) (int, error) {
	var payload [12]byte
	binary.BigEndian.PutUint32(payload[0:4], d.id)
	binary.BigEndian.PutUint64(payload[4:12], uint64(d.src.Size()))
	resp, err := p.call(ctx, MsgOpen, payload[:])
	if err != nil {
		return 0, err
	}
	if resp.Kind != MsgOpenResp || len(resp.Payload) != 4 {
		return 0, errors.New("PDF 渲染进程返回了无效的打开响应")
	}
	return int(binary.BigEndian.Uint32(resp.Payload[0:4])), nil
}

func fetchPageSizes(ctx context.Context, p *workerProc, docID uint32, start, count int) ([]PageSize, error) {
	var payload [12]byte
	binary.BigEndian.PutUint32(payload[0:4], docID)
	binary.BigEndian.PutUint32(payload[4:8], uint32(start))
	binary.BigEndian.PutUint32(payload[8:12], uint32(count))
	resp, err := p.call(ctx, MsgPageSizes, payload[:])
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
		done:    make(chan struct{}),
	}
	mgr.proc = p
	go p.readLoop(out)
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

func (p *workerProc) call(ctx context.Context, kind uint8, payload []byte) (Frame, error) {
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
	mgr.nextReq++
	reqID := mgr.nextReq
	ch := make(chan Frame, 1)
	p.waiting[reqID] = ch
	mgr.mu.Unlock()

	defer func() {
		mgr.mu.Lock()
		delete(p.waiting, reqID)
		p.inflight--
		if p.inflight == 0 && mgr.proc == p && !p.exited {
			p.idle = time.AfterFunc(IdleTimeout, func() { stopIdle(p) })
		}
		mgr.mu.Unlock()
	}()

	if err := p.writeFrame(Frame{Kind: kind, ReqID: reqID, Payload: payload}); err != nil {
		return Frame{}, fmt.Errorf("%w：%v", ErrWorkerExited, err)
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return Frame{}, p.exitError()
		}
		if resp.Kind == MsgError {
			return Frame{}, decodeWorkerError(resp.Payload)
		}
		return resp, nil
	case <-ctx.Done():
		return Frame{}, ctx.Err()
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
}
