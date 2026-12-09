package fixture

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// prompt starts a line of the fixture's shells, in bracketed paste, as zsh
// and bash are.
const prompt = "\x1b[?2004h$ "

// Shells are the far end of the fixture's terminals: a shell each, which
// echoes what is typed and starts a line on Enter, served as the hub
// bridges AttachTerminal, through the hub's HTTP client (a browser's
// WebSocket, which takes none, reaches no fixture). Tests type, print, drop
// and end through it.
type Shells struct {
	mu    sync.Mutex
	terms map[string]*shell
	// transport reaches the server of the WebSockets, over pipes.
	transport http.RoundTripper
	// browsers are the far end of the browser tabs, whose WebSockets the
	// same server takes.
	browsers *Browsers
}

// shell is a terminal's: all it printed, what was typed, the screen's size
// as last told, the WebSockets attached, and how many attached in all.
type shell struct {
	screen   []byte
	typed    strings.Builder
	size     *nodev1.TerminalSize
	peers    []*peer
	attaches int
}

// ShellsOf returns the shells of actions the fixture made.
func ShellsOf(act state.Actions) *Shells { return act.(*actions).shells() }

func (a *actions) shells() *Shells {
	a.shellsOnce.Do(func() { a.sh = newShells(a.ctx) })
	return a.sh
}

// newShells serves the WebSockets of the terminals until ctx ends, through
// pipes its transport dials.
func newShells(ctx context.Context) *Shells {
	s := &Shells{terms: map[string]*shell{}, browsers: newBrowsers()}
	conns := make(chan net.Conn)
	s.transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		near, far := net.Pipe()
		select {
		case conns <- far:
			return near, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	go (&http.Server{Handler: http.HandlerFunc(s.serve)}).Serve(listener{conns, ctx})
	return s
}

// listener hands the server the far ends of the pipes, until ctx ends.
type listener struct {
	conns chan net.Conn
	ctx   context.Context
}

func (l listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.ctx.Done():
		return nil, net.ErrClosed
	}
}

func (l listener) Close() error   { return nil }
func (l listener) Addr() net.Addr { return &net.UnixAddr{Name: "fixture", Net: "pipe"} }

// serve attaches a WebSocket to the terminal its start names, as the hub's
// bridge does, and takes what it sends.
func (s *Shells) serve(w http.ResponseWriter, r *http.Request) {
	if isTabSocket(r) {
		s.browsers.serve(w, r)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	// An open Conn has a finalizer, in a cycle with its own goroutines'
	// closures, which keeps it for good.
	defer ws.CloseNow()
	ctx := context.Background()
	start := new(nodev1.AttachTerminalRequest)
	_, data, err := ws.Read(ctx)
	if err != nil || proto.Unmarshal(data, start) != nil {
		return
	}
	name := start.GetStart().GetName()
	p := &peer{ws: ws, out: make(chan *nodev1.AttachTerminalResponse, 1024)}
	go p.write()
	p.send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Snapshot{Snapshot: s.attached(name, p, start.GetStart().GetSize())}})
	defer s.detached(name, p)
	for {
		req := new(nodev1.AttachTerminalRequest)
		if _, data, err = ws.Read(ctx); err != nil || proto.Unmarshal(data, req) != nil {
			return
		}
		switch k := req.Kind.(type) {
		case *nodev1.AttachTerminalRequest_Input:
			s.Type(name, string(k.Input))
		case *nodev1.AttachTerminalRequest_Resize:
			s.resized(name, k.Resize)
		}
	}
}

// peer is a WebSocket attached, which writes what it is sent in order.
type peer struct {
	ws  *websocket.Conn
	out chan *nodev1.AttachTerminalResponse
}

func (p *peer) send(res *nodev1.AttachTerminalResponse) { p.out <- res }

func (p *peer) write() {
	for res := range p.out {
		b, _ := proto.Marshal(res)
		if p.ws.Write(context.Background(), websocket.MessageBinary, b) != nil {
			return
		}
	}
}

// close ends the WebSocket with code and reason, or breaks it for code 0.
func (p *peer) close(code int, reason string) {
	if code == 0 {
		p.ws.CloseNow()
		return
	}
	p.ws.Close(websocket.StatusCode(code), reason)
}

// get is the shell of a terminal, with mu held: a prompt to start with.
func (s *Shells) get(name string) *shell {
	sh, ok := s.terms[name]
	if !ok {
		sh = &shell{screen: []byte(prompt)}
		s.terms[name] = sh
	}
	return sh
}

// Type types text into a terminal, which echoes it.
func (s *Shells) Type(name, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.get(name).typed.WriteString(text)
	s.print(name, echo(text))
}

// Print shows text in a terminal, as its program printing it.
func (s *Shells) Print(name, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.print(name, text)
}

func (s *Shells) print(name, text string) {
	sh := s.get(name)
	sh.screen = append(sh.screen, text...)
	for _, p := range sh.peers {
		p.send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Output{Output: []byte(text)}})
	}
}

// Typed is all that was typed into a terminal.
func (s *Shells) Typed(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get(name).typed.String()
}

// Size is a terminal's size as its screen last told, nil before.
func (s *Shells) Size(name string) *nodev1.TerminalSize {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get(name).size
}

// Attaches counts the times a screen attached to a terminal.
func (s *Shells) Attaches(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get(name).attaches
}

// Exit ends a terminal's shell with code, which the screens attached tell.
func (s *Shells) Exit(name string, code int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.get(name).peers {
		p.send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Exited{Exited: &nodev1.TerminalExited{ExitCode: code}}})
	}
}

// Drop breaks the WebSockets attached to a terminal, as a network does.
func (s *Shells) Drop(name string) { s.end(name, 0, "") }

// End closes the WebSockets attached to a terminal as the hub does, with
// code and reason: 4404 for a terminal gone.
func (s *Shells) End(name string, code int, reason string) { s.end(name, code, reason) }

func (s *Shells) end(name string, code int, reason string) {
	s.mu.Lock()
	sh := s.get(name)
	peers := sh.peers
	sh.peers = nil
	s.mu.Unlock()
	for _, p := range peers {
		p.close(code, reason)
	}
}

// echo is what a shell shows of text typed: Enter starts a line, Ctrl+C
// too, and a bracketed paste shows as its text.
func echo(text string) string {
	return strings.NewReplacer("\x1b[200~", "", "\x1b[201~", "", "\r", "\r\n"+prompt, "\x03", "^C\r\n"+prompt).Replace(text)
}

// attached adds a WebSocket to a terminal, sized as its start says, and
// returns what it shows.
func (s *Shells) attached(name string, p *peer, size *nodev1.TerminalSize) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	sh := s.get(name)
	sh.peers = append(sh.peers, p)
	sh.size = size
	sh.attaches++
	return append([]byte(nil), sh.screen...)
}

// detached takes a WebSocket that closed from a terminal.
func (s *Shells) detached(name string, p *peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sh := s.get(name)
	sh.peers = slices.DeleteFunc(sh.peers, func(o *peer) bool { return o == p })
	// Nothing sends to it once it is out of the peers: its writer ends.
	close(p.out)
}

// resized tells a terminal's size.
func (s *Shells) resized(name string, size *nodev1.TerminalSize) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.get(name).size = size
}
