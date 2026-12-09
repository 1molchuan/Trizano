package fixture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The nodes' browser tabs: the BrowserService, and the far end of
// AttachTab, which a test watches and drives through Browsers.

// Browsers are the far end of the fixture's browser tabs, served as the
// hub bridges AttachTab, through the hub's HTTP client: a tab sends its
// state and a frame on attaching, and keeps what the surface sends it.
type Browsers struct {
	mu   sync.Mutex
	tabs map[string]*browserTab
	// captures are what CaptureAnnotation was asked, and answer what it
	// answers; failure refuses it.
	captures []*nodev1.CaptureAnnotationRequest
	answer   *nodev1.CaptureAnnotationResponse
	failure  error
	created  []*nodev1.CreateTabRequest
	closed   []string
	next     int
}

// browserTab is a tab's: what it is, what was sent it, the WebSockets
// attached, and how many attached in all.
type browserTab struct {
	info     *nodev1.BrowserTab
	got      []*nodev1.AttachTabRequest
	peers    []*tabPeer
	attaches int
	acks     int
}

// tabPeer is a WebSocket attached to a tab, which writes what it is sent in
// order.
type tabPeer struct {
	ws  *websocket.Conn
	out chan *nodev1.AttachTabResponse
}

func (p *tabPeer) write() {
	for res := range p.out {
		b, _ := proto.Marshal(res)
		if p.ws.Write(context.Background(), websocket.MessageBinary, b) != nil {
			return
		}
	}
}

func newBrowsers() *Browsers {
	return &Browsers{tabs: map[string]*browserTab{}, answer: &nodev1.CaptureAnnotationResponse{
		Url: "http://localhost:5733/settings", ViewportWidth: 1280, ViewportHeight: 800, Dpr: 2,
		Bounds:     &nodev1.BrowserRect{X: 100, Y: 200, Width: 96, Height: 36},
		Element:    &nodev1.AnnotatedElement{Tag: "button", Text: "保存设置", Selector: "#settings > button", Component: "SettingsFooter", Source: "src/SettingsModal.tsx:142"},
		Screenshot: &nodev1.Attachment{Id: "shot-1", Name: "annotation.png", MimeType: "image/png", Size: 1234},
	}}
}

// BrowsersOf returns the browser tabs of actions the fixture made.
func BrowsersOf(act state.Actions) *Browsers { return act.(*actions).shells().browsers }

func (b *Browsers) tab(name string) *browserTab {
	t, ok := b.tabs[name]
	if !ok {
		t = &browserTab{}
		b.tabs[name] = t
	}
	return t
}

// AddTab makes a tab of a node, as its event would tell it.
func AddTab(act state.Actions, node string, info *nodev1.BrowserTab) {
	a := act.(*actions)
	b := a.shells().browsers
	b.mu.Lock()
	b.tab(info.Name).info = info
	b.mu.Unlock()
	n := a.nodeOf(node)
	n.BrowserTabs.Set(append(slices.Clip(n.BrowserTabs.Peek()), state.NewNamed(info)))
}

// ChangeTab replaces a tab's state, which its sockets tell and the node's
// events do.
func ChangeTab(act state.Actions, node string, info *nodev1.BrowserTab) {
	a := act.(*actions)
	b := a.shells().browsers
	b.mu.Lock()
	b.tab(info.Name).info = info
	b.mu.Unlock()
	for _, t := range a.nodeOf(node).BrowserTabs.Peek() {
		if t.Name == info.Name {
			t.Info.Set(info)
		}
	}
}

// SendState tells the sockets attached to a tab its state.
func (b *Browsers) SendState(name string, info *nodev1.BrowserTab) {
	b.send(name, &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_State{State: info}})
}

// SendFrame shows the sockets attached to a tab a page of one color.
func (b *Browsers) SendFrame(name string, c color.RGBA) {
	b.send(name, &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Frame{Frame: frameOf(c)}})
}

// SendHit tells the sockets attached to a tab the element under the pointer.
func (b *Browsers) SendHit(name string, hit *nodev1.BrowserHitResult) {
	b.send(name, &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Hit{Hit: hit}})
}

// SendOpenURL tells the sockets attached to a tab that the page opened another.
func (b *Browsers) SendOpenURL(name, tab string) {
	b.send(name, &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_OpenUrl{OpenUrl: tab}})
}

// SendNotice tells the sockets attached to a tab a note.
func (b *Browsers) SendNotice(name, msg string) {
	b.send(name, &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Notice{Notice: msg}})
}

func (b *Browsers) send(name string, res *nodev1.AttachTabResponse) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range b.tab(name).peers {
		p.out <- res
	}
}

// Requests are what was sent a tab, but the start and the acks, in order.
func (b *Browsers) Requests(name string) []*nodev1.AttachTabRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.tab(name).got)
}

// Acks counts the frames a tab's sockets took.
func (b *Browsers) Acks(name string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tab(name).acks
}

// Attached counts the sockets attached to a tab now, and Attaches those that
// ever were.
func (b *Browsers) Attached(name string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.tab(name).peers)
}

func (b *Browsers) Attaches(name string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tab(name).attaches
}

// Drop breaks the WebSockets attached to a tab, as a network does; End
// closes them as the hub does, with code and reason.
func (b *Browsers) Drop(name string) { b.end(name, 0, "") }

func (b *Browsers) End(name string, code int, reason string) { b.end(name, code, reason) }

func (b *Browsers) end(name string, code int, reason string) {
	b.mu.Lock()
	t := b.tab(name)
	peers := t.peers
	t.peers = nil
	b.mu.Unlock()
	for _, p := range peers {
		if code == 0 {
			p.ws.CloseNow()
		} else {
			p.ws.Close(websocket.StatusCode(code), reason)
		}
	}
}

// SetCapture sets what CaptureAnnotation answers; FailCapture makes it
// refuse with err.
func SetCapture(act state.Actions, res *nodev1.CaptureAnnotationResponse) {
	b := BrowsersOf(act)
	b.mu.Lock()
	b.answer = res
	b.mu.Unlock()
}

func FailCapture(act state.Actions, err error) {
	b := BrowsersOf(act)
	b.mu.Lock()
	b.failure = err
	b.mu.Unlock()
}

// Captures are the requests CaptureAnnotation was asked.
func (b *Browsers) Captures() []*nodev1.CaptureAnnotationRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.captures)
}

// Created are the tabs CreateTab was asked for, and Closed the tabs
// CloseTab was asked to close.
func (b *Browsers) Created() []*nodev1.CreateTabRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.created)
}

func (b *Browsers) Closed() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.closed)
}

// frameOf is a page of one color, as a PNG frame.
func frameOf(c color.RGBA) *nodev1.BrowserFrame {
	const w, h = 64, 40
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return &nodev1.BrowserFrame{Seq: 1, Format: nodev1.BrowserFrameFormat_BROWSER_FRAME_FORMAT_PNG, Width: w, Height: h, Data: buf.Bytes()}
}

// serve attaches a WebSocket to the tab its start names, as the hub's
// bridge does, and keeps what it sends.
func (b *Browsers) serve(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	// As the terminals' (Shells.serve).
	defer ws.CloseNow()
	ctx := context.Background()
	start := new(nodev1.AttachTabRequest)
	_, data, err := ws.Read(ctx)
	if err != nil || proto.Unmarshal(data, start) != nil {
		return
	}
	name := start.GetStartTab()
	p := &tabPeer{ws: ws, out: make(chan *nodev1.AttachTabResponse, 1024)}
	go p.write()
	b.mu.Lock()
	t := b.tab(name)
	t.peers = append(t.peers, p)
	t.attaches++
	info := t.info
	b.mu.Unlock()
	if info != nil {
		p.out <- &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_State{State: info}}
	}
	p.out <- &nodev1.AttachTabResponse{Kind: &nodev1.AttachTabResponse_Frame{Frame: frameOf(color.RGBA{R: 0x33, G: 0x66, B: 0xcc, A: 0xff})}}
	defer func() {
		b.mu.Lock()
		t.peers = slices.DeleteFunc(t.peers, func(o *tabPeer) bool { return o == p })
		close(p.out)
		b.mu.Unlock()
	}()
	for {
		req := new(nodev1.AttachTabRequest)
		if _, data, err = ws.Read(ctx); err != nil || proto.Unmarshal(data, req) != nil {
			return
		}
		b.mu.Lock()
		if _, ack := req.Kind.(*nodev1.AttachTabRequest_FrameAck); ack {
			t.acks++
		} else {
			t.got = append(t.got, req)
		}
		b.mu.Unlock()
	}
}

// browserService is the BrowserService of a node, which changes the model
// as the node's events would.
type browserService struct {
	nodev1connect.UnimplementedBrowserServiceHandler
	a *actions
	n *state.Node
}

func (s browserService) ListTabs(context.Context, *nodev1.ListTabsRequest) (*nodev1.ListTabsResponse, error) {
	var tabs []*nodev1.BrowserTab
	for _, t := range s.n.BrowserTabs.Peek() {
		tabs = append(tabs, t.Info.Peek())
	}
	return &nodev1.ListTabsResponse{Tabs: tabs}, nil
}

func (s browserService) CreateTab(_ context.Context, req *nodev1.CreateTabRequest) (*nodev1.CreateTabResponse, error) {
	b := s.a.shells().browsers
	b.mu.Lock()
	b.next++
	b.created = append(b.created, req)
	tab := &nodev1.BrowserTab{Name: fmt.Sprintf("tabs/t%d", b.next), Workspace: req.Workspace, Url: req.Url, Width: req.Width, Height: req.Height}
	b.tab(tab.Name).info = tab
	b.mu.Unlock()
	s.n.BrowserTabs.Set(append(slices.Clip(s.n.BrowserTabs.Peek()), state.NewNamed(tab)))
	return &nodev1.CreateTabResponse{Tab: tab}, nil
}

func (s browserService) CloseTab(_ context.Context, req *nodev1.CloseTabRequest) (*nodev1.CloseTabResponse, error) {
	b := s.a.shells().browsers
	b.mu.Lock()
	b.closed = append(b.closed, req.Name)
	b.mu.Unlock()
	s.n.BrowserTabs.Set(slices.DeleteFunc(slices.Clone(s.n.BrowserTabs.Peek()), func(t *state.BrowserTab) bool { return t.Name == req.Name }))
	return &nodev1.CloseTabResponse{}, nil
}

func (s browserService) CaptureAnnotation(_ context.Context, req *nodev1.CaptureAnnotationRequest) (*nodev1.CaptureAnnotationResponse, error) {
	b := s.a.shells().browsers
	b.mu.Lock()
	defer b.mu.Unlock()
	b.captures = append(b.captures, req)
	if b.failure != nil {
		return nil, b.failure
	}
	return proto.Clone(b.answer).(*nodev1.CaptureAnnotationResponse), nil
}

// browserClient is the BrowserService of a node, served from memory.
func (a *actions) browserClient(n *state.Node) nodev1connect.BrowserServiceClient {
	server := connect.NewServer()
	nodev1connect.RegisterBrowserServiceHandler(server, browserService{a: a, n: n})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	return nodev1connect.NewBrowserServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: inMemory{mux}}, HubURL)))
}

// isTabSocket says a request is for AttachTab.
func isTabSocket(r *http.Request) bool {
	return strings.Contains(r.URL.Path, "BrowserService/AttachTab")
}
