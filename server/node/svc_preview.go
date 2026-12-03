package node

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/node/browser"
)

// wsaeconnrefused is Winsock's "connection refused"; on Windows
// syscall.ECONNREFUSED is an invented value that real dial errors never carry.
const wsaeconnrefused = syscall.Errno(10061)

const (
	annotateScriptPath = "/__molchuan/annotate.js"
	annotateScriptTag  = `<script src="/__molchuan/annotate.js"></script>`
	previewChunkSize   = 32 << 10
)

//go:embed preview_bridge.js
var previewBridgeScript string

var forwardedAnnotateJS = []byte(browser.AnnotateScript() + "\n" + previewBridgeScript)

// previewService implements molchuan.node.v1.PreviewService: a byte tunnel to
// a loopback port on this node, optionally running an HTTP/1.1 reverse proxy
// that injects the in-page annotation script.
type previewService struct{}

func (previewService) Dial(ctx context.Context, stream nodev1connect.PreviewServiceDialServerStream) error {
	first, err := stream.Receive()
	if err != nil {
		return err
	}
	open := first.GetOpen()
	port := open.GetPort()
	if port == 0 || port > 65535 {
		return connect.NewError(connect.CodeInvalidArgument, "首条消息必须指定 1–65535 的端口")
	}
	if open.GetAnnotate() {
		return serveAnnotatedPreview(ctx, stream, port)
	}
	var dialer net.Dialer
	c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeconnrefused) {
		return connect.Errorf(connect.CodeFailedPrecondition, "端口 %d 没有在监听", port)
	}
	if err != nil {
		return connect.Errorf(connect.CodeUnavailable, "连接端口 %d 失败：%v", port, err)
	}
	conn := c.(*net.TCPConn)
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	if err := stream.SendHeaders(); err != nil {
		return err
	}

	// Client to port, until close_write or the end of the request stream,
	// then half-close toward the port.
	toPort := make(chan error, 1)
	go func() {
		for {
			req, err := stream.Receive()
			if errors.Is(err, io.EOF) || req.GetCloseWrite() != nil {
				toPort <- conn.CloseWrite()
				return
			}
			if err != nil {
				conn.Close()
				toPort <- err
				return
			}
			if _, err := conn.Write(req.GetData()); err != nil {
				toPort <- connect.Errorf(connect.CodeUnavailable, "写入端口 %d 失败：%v", port, err)
				return
			}
		}
	}()

	// Port to client, then close_write once the port has finished writing.
	buf := make([]byte, previewChunkSize)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			if err := stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_Data{Data: buf[:n]}}); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return connect.Errorf(connect.CodeUnavailable, "读取端口 %d 失败：%v", port, err)
		}
	}
	if err := stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_CloseWrite{CloseWrite: &nodev1.DialClose{}}}); err != nil {
		return err
	}
	return <-toPort
}

func serveAnnotatedPreview(ctx context.Context, stream nodev1connect.PreviewServiceDialServerStream, port uint32) error {
	if err := stream.SendHeaders(); err != nil {
		return err
	}

	conn := newPreviewStreamConn(stream)
	target := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))),
	}
	// DisableCompression keeps compressed non-HTML assets untouched and stops
	// http.Transport from re-adding Accept-Encoding: gzip after Rewrite deletes it.
	transport := &http.Transport{DisableCompression: true}
	defer transport.CloseIdleConnections()

	proxy := &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host
			dest := pr.In.Header.Get("Sec-Fetch-Dest")
			if dest == "document" || dest == "iframe" || dest == "" {
				pr.Out.Header.Del("Accept-Encoding")
			}
		},
		ModifyResponse: injectAnnotateHTML,
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == annotateScriptPath {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(forwardedAnnotateJS)
			return
		}
		proxy.ServeHTTP(w, r)
	})

	ln := &singleConnListener{conn: conn, done: conn.closedCh}
	srv := &http.Server{
		Handler:     handler,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	err := srv.Serve(ln)
	// Ensure the reader goroutine stops calling stream.Receive before Dial returns.
	<-conn.readDone
	if errors.Is(err, net.ErrClosed) || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func injectAnnotateHTML(resp *http.Response) error {
	ct := resp.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType != "text/html" {
		return nil
	}
	if resp.Header.Get("Content-Encoding") != "" {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	injected := insertAnnotateScript(body)
	resp.Body = io.NopCloser(bytes.NewReader(injected))
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Header.Del("Content-Security-Policy")
	return nil
}

// insertAnnotateScript inserts the annotate script tag right after the opening
// <head> tag (case-insensitive, allowing attributes), or prepends it if absent.
func insertAnnotateScript(html []byte) []byte {
	tag := []byte(annotateScriptTag)
	lower := bytes.ToLower(html)
	searchFrom := 0
	for {
		idx := bytes.Index(lower[searchFrom:], []byte("<head"))
		if idx < 0 {
			break
		}
		pos := searchFrom + idx
		after := pos + len("<head")
		if after < len(lower) {
			next := lower[after]
			if next == '>' || next == ' ' || next == '\t' || next == '\r' || next == '\n' {
				endRel := bytes.IndexByte(lower[after:], '>')
				if endRel >= 0 {
					insertAt := after + endRel + 1
					out := make([]byte, 0, len(html)+len(tag))
					out = append(out, html[:insertAt]...)
					out = append(out, tag...)
					out = append(out, html[insertAt:]...)
					return out
				}
			}
		}
		searchFrom = after
	}
	out := make([]byte, 0, len(tag)+len(html))
	out = append(out, tag...)
	out = append(out, html...)
	return out
}

type recvChunk struct {
	data []byte
	err  error
}

type previewStreamConn struct {
	stream   nodev1connect.PreviewServiceDialServerStream
	recvCh   chan recvChunk
	readDone chan struct{}
	closedCh chan struct{}

	readBuf []byte
	readErr error

	deadlineMu   sync.Mutex
	readDeadline time.Time
	deadlineWake chan struct{}

	writeMu     sync.Mutex
	writeClosed bool
	closed      bool
}

func newPreviewStreamConn(stream nodev1connect.PreviewServiceDialServerStream) *previewStreamConn {
	c := &previewStreamConn{
		stream:       stream,
		recvCh:       make(chan recvChunk, 16),
		readDone:     make(chan struct{}),
		closedCh:     make(chan struct{}),
		deadlineWake: make(chan struct{}),
	}
	go func() {
		defer close(c.readDone)
		defer close(c.recvCh)
		for {
			req, err := stream.Receive()
			if errors.Is(err, io.EOF) || req.GetCloseWrite() != nil {
				return
			}
			if err != nil {
				select {
				case c.recvCh <- recvChunk{err: err}:
				case <-c.closedCh:
				}
				return
			}
			data := req.GetData()
			if len(data) == 0 {
				continue
			}
			select {
			case c.recvCh <- recvChunk{data: data}:
			case <-c.closedCh:
				// HTTP server closed its read side early; drain until the
				// client finishes writing so stream.Receive never outlives Dial.
				for {
					r, e := stream.Receive()
					if e != nil || r.GetCloseWrite() != nil {
						return
					}
				}
			}
		}
	}()
	return c
}

func (c *previewStreamConn) Read(p []byte) (int, error) {
	if len(c.readBuf) > 0 {
		n := copy(p, c.readBuf)
		c.readBuf = c.readBuf[n:]
		return n, nil
	}
	if c.readErr != nil {
		return 0, c.readErr
	}
	for {
		c.deadlineMu.Lock()
		deadline := c.readDeadline
		wake := c.deadlineWake
		c.deadlineMu.Unlock()

		var timer *time.Timer
		var timerCh <-chan time.Time
		if !deadline.IsZero() {
			rem := time.Until(deadline)
			if rem <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(rem)
			timerCh = timer.C
		}

		select {
		case chunk, ok := <-c.recvCh:
			if timer != nil {
				timer.Stop()
			}
			if !ok {
				c.readErr = io.EOF
				return 0, io.EOF
			}
			if chunk.err != nil {
				c.readErr = chunk.err
				return 0, chunk.err
			}
			n := copy(p, chunk.data)
			if n < len(chunk.data) {
				c.readBuf = chunk.data[n:]
			}
			return n, nil
		case <-c.closedCh:
			if timer != nil {
				timer.Stop()
			}
			return 0, net.ErrClosed
		case <-wake:
			if timer != nil {
				timer.Stop()
			}
		case <-timerCh:
			return 0, os.ErrDeadlineExceeded
		}
	}
}

func (c *previewStreamConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeClosed || c.closed {
		return 0, net.ErrClosed
	}
	written := 0
	for len(p) > 0 {
		chunk := p
		if len(chunk) > previewChunkSize {
			chunk = chunk[:previewChunkSize]
		}
		if err := c.stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_Data{Data: chunk}}); err != nil {
			return written, err
		}
		written += len(chunk)
		p = p[len(chunk):]
	}
	return written, nil
}

func (c *previewStreamConn) CloseWrite() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeClosed {
		return nil
	}
	c.writeClosed = true
	return c.stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_CloseWrite{CloseWrite: &nodev1.DialClose{}}})
}

func (c *previewStreamConn) Close() error {
	c.writeMu.Lock()
	if c.closed {
		c.writeMu.Unlock()
		return nil
	}
	c.closed = true
	var err error
	if !c.writeClosed {
		c.writeClosed = true
		err = c.stream.Send(&nodev1.DialResponse{Kind: &nodev1.DialResponse_CloseWrite{CloseWrite: &nodev1.DialClose{}}})
	}
	c.writeMu.Unlock()
	close(c.closedCh)
	return err
}

func (c *previewStreamConn) SetReadDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	close(c.deadlineWake)
	c.deadlineWake = make(chan struct{})
	c.deadlineMu.Unlock()
	return nil
}

func (c *previewStreamConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *previewStreamConn) SetWriteDeadline(time.Time) error { return nil }

type previewAddr string

func (a previewAddr) Network() string { return "tcp" }
func (a previewAddr) String() string  { return string(a) }

func (c *previewStreamConn) LocalAddr() net.Addr  { return previewAddr("127.0.0.1:0") }
func (c *previewStreamConn) RemoteAddr() net.Addr { return previewAddr("127.0.0.1:0") }

type singleConnListener struct {
	conn     net.Conn
	done     <-chan struct{}
	accepted bool
}

func (l *singleConnListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return l.conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *singleConnListener) Close() error   { return nil }
func (l *singleConnListener) Addr() net.Addr { return previewAddr("127.0.0.1:0") }
