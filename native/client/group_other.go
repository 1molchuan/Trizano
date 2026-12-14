//go:build !js

package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

const (
	// ticketHeader carries the ticket the hub renews the one sent with.
	ticketHeader = "X-Trizano-Token"

	// dialTimeout is how long a connection to an entry may take to be made.
	dialTimeout = 15 * time.Second
	// happyEyeballsDelay is how long the current entry has to answer Hello
	// before the next is asked too, as in RFC 8305.
	happyEyeballsDelay = 250 * time.Millisecond
	watchPath          = "/trizano.hub.v1.EventService/Watch"
	// watchAnswerTimeout is how long an entry has to answer the event stream
	// (connection, TLS and headers): a stream is open for hours, so it cannot
	// be told from a dead entry otherwise.
	watchAnswerTimeout = 5 * time.Second
	// maxReplayBodyBytes caps in-memory buffering for multi-entry failover
	// replay: 4 MiB covers Connect RPCs and small attachments while larger
	// uploads stream directly without spiking memory.
	maxReplayBodyBytes = 4 << 20
)

type verifiedKey struct {
	origin, key string
}

// entry is one origin of the hub's group and its pinned key.
type entry struct {
	origin, key string
}

// route is the vault's group, read for one request.
type route struct {
	entries []entry
	current int
	remote  bool
	ticket  string
}

// group is the transport of a hub: it sends each request through the hub's
// group, the current entry first, failing over to the next reachable entry
// (and racing Hello when a multi-entry group has not been reached yet).
// Remote entries prove their pinned identity key with Hello before ever
// receiving the ticket. Before the first request, the device signs in again
// with its key if the hub no longer takes the ticket. A ticket the hub renews
// is kept in the vault and goes with the next requests; the response that
// brought it goes on without it.
type group struct {
	vault Vault
	// prefix is the address the hub's requests start with, the vault's URL.
	prefix string
	// http sends to the entries, watch the event stream, which must be
	// answered in time, files the bytes of a node's files. None follows
	// redirects: the Hub's client does.
	http, watch, files *http.Client

	signing  sync.Mutex
	signedIn bool

	mu       sync.Mutex
	verified map[verifiedKey]struct{}
	reached  bool
}

func newGroup(v Vault) (*group, error) {
	prefix, _, _, _, _, err := v.Group()
	if err != nil {
		return nil, err
	}
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = (&net.Dialer{Timeout: dialTimeout}).DialContext
	watch := base.Clone()
	watch.DialContext = (&net.Dialer{Timeout: watchAnswerTimeout}).DialContext
	watch.TLSHandshakeTimeout = watchAnswerTimeout
	watch.ResponseHeaderTimeout = watchAnswerTimeout
	// A file goes over a connection of its own. On the HTTP/2 connection the
	// calls share, megabytes of a file already sent stand in the line before
	// every answer that follows, and stay there after the file is no longer
	// wanted: over a slow link each call then waits for them.
	files := base.Clone()
	files.Protocols = new(http.Protocols)
	files.Protocols.SetHTTP1(true)
	files.ForceAttemptHTTP2 = false
	files.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	if files.TLSClientConfig != nil {
		// What the clone took of a transport already used asks for HTTP/2.
		files.TLSClientConfig.NextProtos = nil
	}
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &group{
		vault:    v,
		prefix:   prefix,
		http:     &http.Client{Transport: base, CheckRedirect: noRedirect},
		watch:    &http.Client{Transport: watch, CheckRedirect: noRedirect},
		files:    &http.Client{Transport: files, CheckRedirect: noRedirect},
		verified: map[verifiedKey]struct{}{},
	}, nil
}

// Open is the hub the vault holds, which signs in with it.
func Open(v Vault) (*Hub, error) { return open(v, false) }

func open(v Vault, signedIn bool) (*Hub, error) {
	g, err := newGroup(v)
	if err != nil {
		return nil, err
	}
	g.signedIn = signedIn
	return &Hub{BaseURL: g.prefix, HTTP: &http.Client{Transport: g}}, nil
}

// SetEntries has the hub's group follow the roster: the entries it is told
// of replace the group's other entries, in the vault. A hub that was not
// opened with a vault has no group to follow the roster.
func (h *Hub) SetEntries(entries []*hubv1.Entry) error {
	if g, ok := h.HTTP.(*http.Client).Transport.(*group); ok {
		return g.vault.SetEntries(entries)
	}
	return nil
}

func (g *group) route() (route, error) {
	url, key, others, current, remote, err := g.vault.Group()
	if err != nil {
		return route{}, err
	}
	ticket, _, err := g.vault.Ticket()
	if err != nil {
		return route{}, err
	}
	entries := []entry{{url, key}}
	for _, e := range others {
		entries = append(entries, entry{e.Origin, base64.StdEncoding.EncodeToString(e.PublicKey)})
	}
	return route{entries: entries, current: current, remote: remote, ticket: ticket}, nil
}

func (g *group) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := g.signIn(req.Context()); err != nil {
		return nil, err
	}
	return g.send(req, true)
}

// signIn runs before the first request goes: with Me, the hub proves its
// identity and takes the ticket or not; if not, the device signs in again with
// its key and the new ticket is kept.
func (g *group) signIn(ctx context.Context) error {
	g.signing.Lock()
	defer g.signing.Unlock()
	if g.signedIn {
		return nil
	}
	auth := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(sender{g, true}, g.prefix)))
	_, err := auth.Me(ctx, &hubv1.MeRequest{})
	if connect.CodeOf(err) == connect.CodeUnauthenticated {
		// The ticket expired, or was logged out.
		err = g.login(ctx)
	}
	if err != nil {
		return err
	}
	g.signedIn = true
	return nil
}

// login signs the device in again and keeps the new ticket. The calls go
// without the ticket, to an entry that proved itself, which no impostor can
// relay to the hub.
func (g *group) login(ctx context.Context) error {
	_, device, err := g.vault.Ticket()
	if err != nil {
		return err
	}
	auth := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(sender{g, false}, g.prefix)))
	ticket, err := login(ctx, auth, g.vault, device)
	if err != nil {
		return err
	}
	return g.vault.SetTicket(ticket)
}

// sender sends a request through the group, with the ticket or, for the calls
// that sign in, without it but only to entries that proved themselves.
type sender struct {
	g      *group
	ticket bool
}

func (s sender) Do(req *http.Request) (*http.Response, error) { return s.g.send(req, s.ticket) }

type upstreamBody struct {
	buffered      []byte
	stream        io.ReadCloser
	contentLength int64
}

func (b upstreamBody) replayable() bool { return b.stream == nil }

func (b upstreamBody) reader() io.Reader {
	if b.stream != nil {
		return b.stream
	}
	return bytes.NewReader(b.buffered)
}

// send sends req to the group. ticket says whether the ticket goes with it.
func (g *group) send(req *http.Request, ticket bool) (*http.Response, error) {
	rt, err := g.route()
	if err != nil {
		return nil, err
	}
	rel := strings.TrimPrefix(req.URL.String(), g.prefix)

	// Buffer bodies up to maxReplayBodyBytes so failover can replay them;
	// larger payloads stream directly to a single entry without replay.
	var body upstreamBody
	switch {
	case req.Body == nil:
	case req.ContentLength > maxReplayBodyBytes:
		body = upstreamBody{stream: req.Body, contentLength: req.ContentLength}
	default:
		prefix, err := io.ReadAll(io.LimitReader(req.Body, maxReplayBodyBytes+1))
		if err != nil {
			req.Body.Close()
			return nil, fmt.Errorf("读取请求失败：%w", err)
		}
		if len(prefix) > maxReplayBodyBytes {
			body = upstreamBody{
				stream: struct {
					io.Reader
					io.Closer
				}{io.MultiReader(bytes.NewReader(prefix), req.Body), req.Body},
				contentLength: req.ContentLength,
			}
		} else {
			req.Body.Close()
			body = upstreamBody{buffered: prefix}
		}
	}

	pageOrigin := req.Header.Get("Origin") != ""
	watch := strings.HasPrefix(rel, watchPath)
	client := g.http
	switch {
	case watch:
		client = g.watch
	case carriesFile(req.URL.Path):
		client = g.files
	}

	resp, err := viaGroup(req.Context(), g, rt, !ticket, func(ctx context.Context, base string) attempt[*http.Response] {
		out, err := http.NewRequestWithContext(ctx, req.Method, base+rel, body.reader())
		if err != nil {
			return attempt[*http.Response]{err: fmt.Errorf("无法连接 Hub (%s)：%w", base, err)}
		}
		if !body.replayable() {
			out.ContentLength = body.contentLength
		}
		for name, vals := range req.Header {
			out.Header[name] = slices.Clone(vals)
		}
		out.Header.Del("Authorization")
		if pageOrigin {
			if orig := originOf(base); orig != "" {
				out.Header.Set("Origin", orig)
			}
		}
		if ticket && rt.ticket != "" {
			out.Header.Set("Authorization", "Bearer "+rt.ticket)
		}

		resp, err := client.Do(out)
		if err != nil {
			if ctx.Err() != nil {
				return attempt[*http.Response]{err: fmt.Errorf("无法连接 Hub (%s)：%w", base, err)}
			}
			if !body.replayable() {
				if isUnreachableErr(err) || (watch && isTimeoutErr(err)) {
					g.markUnreachable()
				}
				return attempt[*http.Response]{err: fmt.Errorf("无法连接 Hub (%s)：%w", base, err)}
			}
			if watch && isTimeoutErr(err) {
				return attempt[*http.Response]{unreachable: "入口没有应答事件流"}
			}
			if isUnreachableErr(err) {
				return attempt[*http.Response]{unreachable: err.Error()}
			}
			return attempt[*http.Response]{err: fmt.Errorf("无法连接 Hub (%s)：%w", base, err)}
		}
		if isGatewayError(resp.StatusCode, resp.Header) {
			_ = resp.Body.Close()
			if !body.replayable() {
				g.markUnreachable()
				return attempt[*http.Response]{err: fmt.Errorf("无法连接 Hub (%s)：%s", base, resp.Status)}
			}
			return attempt[*http.Response]{unreachable: resp.Status}
		}
		return attempt[*http.Response]{value: resp}
	})
	if err != nil {
		return nil, err
	}
	if err := g.keepTicket(resp.Header); err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	return resp, nil
}

// carriesFile says a request reads or writes a node's file, as the bytes of
// its body: /nodes/{node}/raw, /media and /attachments.
func carriesFile(path string) bool {
	_, rest, _ := strings.Cut(path, "/nodes/")
	_, rest, _ = strings.Cut(rest, "/")
	name, _, _ := strings.Cut(rest, "/")
	return name == "raw" || name == "media" || name == "attachments"
}

// keepTicket keeps the ticket the hub renewed, and takes it from the response.
func (g *group) keepTicket(h http.Header) error {
	ticket := h.Get(ticketHeader)
	if ticket == "" {
		return nil
	}
	h.Del(ticketHeader)
	return g.vault.SetTicket(ticket)
}

// dialWS opens a WebSocket of the hub at rel through the group, as send does
// a request.
func (g *group) dialWS(ctx context.Context, rel string) (*websocket.Conn, error) {
	rt, err := g.route()
	if err != nil {
		return nil, err
	}
	type dialed struct {
		conn   *websocket.Conn
		header http.Header
	}
	d, err := viaGroup(ctx, g, rt, false, func(ctx context.Context, base string) attempt[dialed] {
		wsBase := base
		if rest, ok := strings.CutPrefix(base, "https://"); ok {
			wsBase = "wss://" + rest
		} else if rest, ok := strings.CutPrefix(base, "http://"); ok {
			wsBase = "ws://" + rest
		}
		hdr := make(http.Header)
		if rt.ticket != "" {
			hdr.Set("Authorization", "Bearer "+rt.ticket)
		}
		if orig := originOf(base); orig != "" {
			hdr.Set("Origin", orig)
		}
		conn, resp, err := websocket.Dial(ctx, wsBase+rel, &websocket.DialOptions{HTTPHeader: hdr, HTTPClient: g.http})
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if resp != nil && isGatewayError(resp.StatusCode, resp.Header) {
				return attempt[dialed]{unreachable: resp.Status}
			}
			if ctx.Err() == nil && isUnreachableErr(err) {
				return attempt[dialed]{unreachable: err.Error()}
			}
			return attempt[dialed]{err: fmt.Errorf("upstream ws dial failed: %w", err)}
		}
		return attempt[dialed]{value: dialed{conn, resp.Header}}
	})
	if err != nil {
		return nil, err
	}
	if err := g.keepTicket(d.header); err != nil {
		_ = d.conn.CloseNow()
		return nil, err
	}
	d.conn.SetReadLimit(-1)
	return d.conn, nil
}

type attempt[T any] struct {
	value       T
	err         error
	unreachable string
}

type raceResult struct {
	key string
	err error
}

// raceHello starts Hello on current immediately and starts the next entry after
// 250ms (or immediately if current fails sooner). The first valid answer wins.
func raceHello(
	ctx context.Context,
	entries []entry,
	current int,
	check func(context.Context, entry) (string, error),
) (int, string, error) {
	next := (current + 1) % len(entries)
	raceCtx, cancelRace := context.WithCancel(ctx)
	defer cancelRace()

	firstCh := make(chan raceResult, 1)
	go func() {
		key, err := check(raceCtx, entries[current])
		firstCh <- raceResult{key: key, err: err}
	}()

	timer := time.NewTimer(happyEyeballsDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return 0, "", ctx.Err()
	case r1 := <-firstCh:
		if r1.err == nil {
			return current, r1.key, nil
		}
		key2, err2 := check(raceCtx, entries[next])
		if err2 == nil {
			return next, key2, nil
		}
		return 0, "", fmt.Errorf("%v；%v", r1.err, err2)
	case <-timer.C:
	}

	secondCh := make(chan raceResult, 1)
	go func() {
		key, err := check(raceCtx, entries[next])
		secondCh <- raceResult{key: key, err: err}
	}()

	select {
	case <-ctx.Done():
		return 0, "", ctx.Err()
	case r1 := <-firstCh:
		if r1.err == nil {
			return current, r1.key, nil
		}
		select {
		case <-ctx.Done():
			return 0, "", ctx.Err()
		case r2 := <-secondCh:
			if r2.err == nil {
				return next, r2.key, nil
			}
			return 0, "", fmt.Errorf("%v；%v", r1.err, r2.err)
		}
	case r2 := <-secondCh:
		if r2.err == nil {
			return next, r2.key, nil
		}
		select {
		case <-ctx.Done():
			return 0, "", ctx.Err()
		case r1 := <-firstCh:
			if r1.err == nil {
				return current, r1.key, nil
			}
			return 0, "", fmt.Errorf("%v；%v", r1.err, r2.err)
		}
	}
}

// isGatewayError reports whether a response is a reverse-proxy/tunnel error
// page (502/530 without JSON) rather than a Connect error from the entry.
func isGatewayError(status int, h http.Header) bool {
	if status != http.StatusBadGateway && status != 530 {
		return false
	}
	ct, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	return err != nil || !strings.EqualFold(ct, "application/json")
}

func isUnreachableErr(err error) bool {
	var opErr *net.OpError
	var dnsErr *net.DNSError
	return errors.As(err, &opErr) || errors.As(err, &dnsErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func isTimeoutErr(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// viaGroup sends through the route's group: current entry first, failing over to
// the next reachable entry (and racing Hello when a multi-entry group has not
// been reached yet). Remote entries prove their pinned identity key via Hello
// before ever receiving the ticket; verify has them prove it even when there is
// no ticket to send, for a sign-in that must not be relayed by an impostor.
func viaGroup[T any](
	ctx context.Context,
	g *group,
	rt route,
	verify bool,
	send func(context.Context, string) attempt[T],
) (T, error) {
	var zero T
	var failures []string
	current := rt.current
	racedIdx := -1
	skip := 0

	if len(rt.entries) > 1 && !g.isReached() {
		winner, key, err := raceHello(ctx, rt.entries, current, func(rctx context.Context, e entry) (string, error) {
			k, hErr := hello(rctx, g.http, e.origin, e.key)
			if hErr != nil {
				return "", fmt.Errorf("%s：%w", e.origin, hErr)
			}
			return k, nil
		})
		if err == nil {
			e := rt.entries[winner]
			if winner != current {
				if err := g.vault.SetCurrent(e.origin); err != nil {
					return zero, err
				}
				current = winner
			}
			if err := g.recordVerified(e, key); err != nil {
				return zero, err
			}
			racedIdx = winner
		} else {
			failures = append(failures, err.Error())
			skip = 2
		}
	}

	for k := skip; k < len(rt.entries); k++ {
		i := (current + k) % len(rt.entries)
		e := rt.entries[i]

		if racedIdx != i && rt.remote && (rt.ticket != "" || verify) && !g.isVerified(e) {
			key, err := hello(ctx, g.http, e.origin, e.key)
			if err != nil {
				g.markUnreachable()
				failures = append(failures, fmt.Sprintf("%s：%v", e.origin, err))
				continue
			}
			if err := g.recordVerified(e, key); err != nil {
				return zero, err
			}
		}

		att := send(ctx, e.origin)
		if att.unreachable != "" {
			g.markUnreachable()
			failures = append(failures, fmt.Sprintf("%s：%s", e.origin, att.unreachable))
			continue
		}
		if att.err != nil {
			return zero, att.err
		}
		if i != current {
			if err := g.vault.SetCurrent(e.origin); err != nil {
				return zero, err
			}
		}
		g.markReached()
		return att.value, nil
	}
	return zero, fmt.Errorf("无法连接 Hub：%s", strings.Join(failures, "；"))
}

func (g *group) isVerified(e entry) bool {
	if e.key == "" {
		return false
	}
	g.mu.Lock()
	_, ok := g.verified[verifiedKey{e.origin, e.key}]
	g.mu.Unlock()
	return ok
}

// recordVerified notes that the entry proved key, and pins it if none was.
func (g *group) recordVerified(e entry, key string) error {
	if e.key == "" {
		if err := g.vault.PinKey(e.origin, key); err != nil {
			return err
		}
	}
	g.mu.Lock()
	g.verified[verifiedKey{e.origin, key}] = struct{}{}
	g.mu.Unlock()
	return nil
}

func (g *group) isReached() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reached
}

func (g *group) markReached() {
	g.mu.Lock()
	g.reached = true
	g.mu.Unlock()
}

func (g *group) markUnreachable() {
	g.mu.Lock()
	g.reached = false
	g.mu.Unlock()
}

func originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
