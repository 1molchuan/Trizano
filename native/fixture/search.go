package fixture

import (
	"context"
	"net/http"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// What FileService's StreamSearchContent does: it sends what SearchContent
// finds, in one message, or file by file as a SearchPace lets it.

// searchStream is the state of the streamed content search: whether the node
// is one that has not the call, and the pace of the one that is held back.
type searchStream struct {
	mu   sync.Mutex
	old  bool
	pace *SearchPace
}

// OldSearch makes the nodes of the fixture ones that have no streamed content
// search, as nodes of an earlier version.
func OldSearch(act state.Actions) state.Actions {
	st := act.(*actions).disk.search
	st.mu.Lock()
	st.old = true
	st.mu.Unlock()
	return act
}

// SearchPace holds the streamed content searches of the fixture's nodes back:
// each sends its first file at once and every file after it when Next lets it,
// and ends with Truncated as its last message says. The searches run on
// goroutines of their own, so use it with Async.
type SearchPace struct {
	// Truncated is what the last message of a search says.
	Truncated bool

	mu      sync.Mutex
	next    chan struct{}
	asked   []*nodev1.SearchContentRequest
	stopped int
}

// PaceSearch holds the streamed content searches back, as the SearchPace
// returned lets them go.
func PaceSearch(act state.Actions) *SearchPace {
	p := &SearchPace{next: make(chan struct{}, 1000)}
	st := act.(*actions).disk.search
	st.mu.Lock()
	st.pace = p
	st.mu.Unlock()
	return p
}

// Next lets one file of the searches go.
func (p *SearchPace) Next() { p.next <- struct{}{} }

// Asked is what the searches asked, in order.
func (p *SearchPace) Asked() []*nodev1.SearchContentRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*nodev1.SearchContentRequest(nil), p.asked...)
}

// Stopped is how many searches ended because the client gave up on them.
func (p *SearchPace) Stopped() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopped
}

// StreamSearchContent opens the stream a node's would, over a handler that
// answers from the fixture's files.
func (f files) StreamSearchContent(ctx context.Context, req *nodev1.StreamSearchContentRequest) (nodev1connect.FileServiceStreamSearchContentClientStream, error) {
	server := connect.NewServer()
	nodev1connect.RegisterFileServiceHandler(server, contentSearch{f: f})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	return nodev1connect.NewFileServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: inMemory{mux}}, HubURL))).StreamSearchContent(ctx, req)
}

type contentSearch struct {
	nodev1connect.UnimplementedFileServiceHandler
	f files
}

func (c contentSearch) StreamSearchContent(ctx context.Context, req *nodev1.StreamSearchContentRequest, stream nodev1connect.FileServiceStreamSearchContentServerStream) error {
	st := c.f.a.disk.search
	st.mu.Lock()
	old, pace := st.old, st.pace
	st.mu.Unlock()
	if old {
		return connect.NewError(connect.CodeUnimplemented, "unknown method StreamSearchContent")
	}
	res, err := c.f.SearchContent(ctx, req.GetSearch())
	if err != nil {
		return err
	}
	if pace == nil {
		return stream.Send(&nodev1.StreamSearchContentResponse{Files: res.Files, Truncated: res.Truncated})
	}
	pace.mu.Lock()
	pace.asked = append(pace.asked, req.GetSearch())
	pace.mu.Unlock()
	for i, g := range res.Files {
		if i > 0 {
			select {
			case <-pace.next:
			case <-ctx.Done():
				pace.mu.Lock()
				pace.stopped++
				pace.mu.Unlock()
				return ctx.Err()
			}
		}
		if err := stream.Send(&nodev1.StreamSearchContentResponse{Files: []*nodev1.ContentMatchGroup{g}}); err != nil {
			return err
		}
	}
	return stream.Send(&nodev1.StreamSearchContentResponse{Truncated: res.Truncated || pace.Truncated})
}
