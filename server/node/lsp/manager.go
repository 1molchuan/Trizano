// Package lsp runs language servers for the node's workspaces and keeps the
// documents clients edit in sync with them; LanguageService is its API.
//
// One goroutine, the manager's loop, owns every lease, document and server:
// methods hand it closures (do), and the goroutines that wait on processes,
// timers and answers report back the same way (post). A server is one
// process per workspace and server name, shared by every client. The parts
// that speak LSP are ported from huncrow (github.com/Licoy/huncrow
// internal/lsp, v0.6.0); its per-workspace manager became this per-node one.
package lsp

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

const (
	// idleStop is how long a server runs without open documents: long
	// enough to switch files and come back, short enough not to keep a
	// gopls of several hundred MB for a project nobody looks at.
	idleStop = 10 * time.Minute
	// memoryCheck is how often a server's resident memory is measured; a
	// scan of /proc or ps every 15 seconds costs next to nothing.
	memoryCheck = 15 * time.Second
	// defaultMaxServers is how many servers run at once when the settings
	// do not say: a few languages in a couple of workspaces.
	defaultMaxServers = 4
	// defaultMemoryLimit is the resident memory a server may hold when the
	// settings do not say: gopls held 1.9 GiB of a module of this
	// repository's size, so twice that.
	defaultMemoryLimit = 4 << 30
	// historySize is how many earlier versions of a document diagnostics
	// may still be about, as huncrow keeps.
	historySize = 16
	// maxDiskText bounds the files read to place diagnostics and
	// definitions in: four times what the editor opens.
	maxDiskText = 4 << 20
)

// restartBackoff are the waits before restarting a server that exited
// unexpectedly, as huncrow has them; after the last it stays crashed.
var restartBackoff = [...]time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// shutdownWait is how long a stopping server has to answer shutdown and
// exit before its processes are killed.
var shutdownWait = 2 * time.Second

var errClosed = connect.NewError(connect.CodeUnavailable, "节点的语言服务已关闭")

// Writer writes a file of a workspace with text, as FileService.WriteFile
// does, failing with FAILED_PRECONDITION when the file's bytes on disk do not
// hash as sha.
type Writer func(ctx context.Context, workspace, path, text, sha string) error

// Manager runs the node's language servers.
type Manager struct {
	index    files.Index
	clock    Clock
	settings func() *nodev1.NodeSettings
	write    Writer
	cmds     chan func()
	quit     chan struct{}
	stopped  chan struct{}

	// Owned by the loop.
	leases  map[string]*lease
	spaces  map[string]*space
	lists   uint64
	closing bool
}

// space is a workspace that has had a lease.
type space struct {
	name string
	// root is the workspace's directory, real the same with symlinks
	// resolved, as servers may report paths.
	root, real string
	leases     map[*lease]bool
	docs       map[string]*document
	servers    map[string]*server
	order      []*server
}

// lease is one client's WatchLanguage stream.
type lease struct {
	id    string
	space *space
	enc   PosEncoding
	out   *outbox
	opens map[*document]int
	list  *completionList
	// actions are its last lists of code actions, the newest last.
	actions []*actionList
}

// NewManager starts a manager. settings gives the node's current settings,
// which name the servers and the limits; write writes the files code actions
// edit that no client has open.
func NewManager(settings func() *nodev1.NodeSettings, write Writer, clock Clock) *Manager {
	m := &Manager{
		clock:    clock,
		settings: settings,
		write:    write,
		// Room for a burst of notifications, so a server's reader rarely
		// waits on the loop.
		cmds:    make(chan func(), 64),
		quit:    make(chan struct{}),
		stopped: make(chan struct{}),
		leases:  make(map[string]*lease),
		spaces:  make(map[string]*space),
	}
	go m.loop()
	return m
}

func (m *Manager) loop() {
	defer close(m.stopped)
	for {
		select {
		case f := <-m.cmds:
			f()
		case <-m.quit:
			return
		}
	}
}

// do runs f on the loop and returns its error. Nothing on the loop blocks,
// so once f is queued it is waited for.
func (m *Manager) do(ctx context.Context, f func() error) error {
	done := make(chan error, 1)
	select {
	case m.cmds <- func() { done <- f() }:
	case <-m.stopped:
		return errClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
	case <-m.stopped:
		return errClosed
	}
}

// post runs f on the loop later; it is dropped once the manager stopped. Not
// to be called from the loop.
func (m *Manager) post(f func()) {
	select {
	case m.cmds <- f:
	case <-m.stopped:
	}
}

// Done is closed once the manager stopped.
func (m *Manager) Done() <-chan struct{} { return m.stopped }

// Close stops every server, giving each shutdownWait to exit, and the loop.
func (m *Manager) Close() {
	var runs []*run
	m.do(context.Background(), func() error {
		m.closing = true
		for _, sp := range m.spaces {
			for _, s := range sp.servers {
				if r := m.halt(s); r != nil {
					runs = append(runs, r)
				}
				stopTimer(&s.idle)
			}
		}
		return nil
	})
	for _, r := range runs {
		go r.shutdown()
	}
	for _, r := range runs {
		<-r.proc.exited
	}
	close(m.quit)
	<-m.stopped
}

// Watch serves a lease on the workspace at root until ctx ends, sending its
// events through send: first the lease, then what the workspace's servers
// have, then their changes.
func (m *Manager) Watch(ctx context.Context, workspace, root string, enc nodev1.PositionEncoding, send func(*nodev1.WatchLanguageResponse) error) error {
	l := &lease{id: rand.Text(), enc: PositionUTF16, out: newOutbox(), opens: make(map[*document]int)}
	if enc == nodev1.PositionEncoding_POSITION_ENCODING_UTF8 {
		l.enc = PositionUTF8
	}
	if err := m.do(ctx, func() error { m.addLease(l, workspace, root); return nil }); err != nil {
		return err
	}
	defer m.post(func() { m.endLease(l) })
	for {
		select {
		case <-l.out.ready:
		case <-ctx.Done():
			return ctx.Err()
		case <-m.stopped:
			return errClosed
		}
		for _, ev := range l.out.take() {
			if err := send(ev); err != nil {
				return err
			}
		}
	}
}

func (m *Manager) addLease(l *lease, workspace, root string) {
	sp := m.spaces[workspace]
	if sp == nil {
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			real = root
		}
		sp = &space{name: workspace, root: root, real: real, leases: make(map[*lease]bool), docs: make(map[string]*document), servers: make(map[string]*server)}
		m.spaces[workspace] = sp
	}
	l.space = sp
	sp.leases[l] = true
	m.leases[l.id] = l
	l.out.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Lease{Lease: l.id}}, "")
	for _, s := range sp.order {
		l.out.push(m.statusEvent(s), "s/"+s.spec.Name)
		for _, e := range s.diags {
			l.out.push(diagEvent(s, e, l), diagKey(s, e.path))
		}
	}
}

func (m *Manager) endLease(l *lease) {
	delete(m.leases, l.id)
	delete(l.space.leases, l)
	for _, d := range sortedDocs(l.opens) {
		m.closeDoc(l, d, l.opens[d])
	}
}

func (m *Manager) lease(id string) (*lease, error) {
	l := m.leases[id]
	if l == nil {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "语言服务的租约 %q 已失效，请重新连接", id)
	}
	return l, nil
}

// document is the open document ref names, which its lease must have open.
func (m *Manager) document(ref *nodev1.DocumentRef) (*lease, *document, error) {
	l, err := m.lease(ref.GetLease())
	if err != nil {
		return nil, nil, err
	}
	p, err := cleanPath(ref.GetPath())
	if err != nil {
		return nil, nil, err
	}
	d := l.space.docs[p]
	if d == nil || l.opens[d] == 0 {
		return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 没有在语言服务里打开", p)
	}
	return l, d, nil
}

// cleanPath is a client's path relative to the workspace, with slashes.
func cleanPath(p string) (string, error) {
	p = path.Clean(strings.ReplaceAll(p, `\`, "/"))
	if p == "." || !filepath.IsLocal(filepath.FromSlash(p)) {
		return "", connect.Errorf(connect.CodeInvalidArgument, "路径 %q 不在工作区内", p)
	}
	return p, nil
}

// rel is how the node names path to clients: relative to the workspace when
// inside it, else absolute, with slashes either way.
func (sp *space) rel(abs string) string {
	for _, root := range []string{sp.root, sp.real} {
		if r, err := filepath.Rel(root, abs); err == nil && filepath.IsLocal(r) {
			return filepath.ToSlash(r)
		}
	}
	return filepath.ToSlash(abs)
}

func (sp *space) contains(abs string) bool {
	return !filepath.IsAbs(filepath.FromSlash(sp.rel(abs)))
}

// specs are the node's servers under its current settings.
func (m *Manager) specs() []ServerSpec {
	return Specs(m.settings().GetLanguageServers(), runtime.GOOS)
}

func (m *Manager) memoryLimit() int64 {
	return cmp.Or(m.settings().GetLanguageServerMemoryLimit(), defaultMemoryLimit)
}

// pick is the server for lang: the first enabled one installed, else the
// first enabled one, which is then missing.
func pick(specs []ServerSpec, lang string) (ServerSpec, bool) {
	var first *ServerSpec
	for i := range specs {
		s := &specs[i]
		if s.Disabled || !slices.Contains(s.Languages, lang) {
			continue
		}
		if _, err := exec.LookPath(s.Command); err == nil {
			return *s, true
		}
		if first == nil {
			first = s
		}
	}
	if first == nil {
		return ServerSpec{}, false
	}
	return *first, true
}

// Serving tells whether a server runs for the workspace.
func (m *Manager) Serving(ctx context.Context, workspace string) bool {
	var serving bool
	m.do(ctx, func() error {
		if sp := m.spaces[workspace]; sp != nil {
			for _, s := range sp.servers {
				serving = serving || s.run != nil
			}
		}
		return nil
	})
	return serving
}

// RestartServer stops a server of the lease's workspace and starts it anew
// with the current settings, if a document of its languages is open.
func (m *Manager) RestartServer(ctx context.Context, req *nodev1.RestartLanguageServerRequest) error {
	return m.do(ctx, func() error {
		l, err := m.lease(req.Lease)
		if err != nil {
			return err
		}
		s := l.space.servers[req.Server]
		if s == nil {
			return connect.Errorf(connect.CodeNotFound, "工作区里没有语言服务器 %s", req.Server)
		}
		if r := m.halt(s); r != nil {
			go r.shutdown()
		}
		s.restarts = 0
		specs := m.specs()
		if i := slices.IndexFunc(specs, func(spec ServerSpec) bool { return spec.Name == s.spec.Name }); i >= 0 {
			s.spec = specs[i]
		}
		if s.docs == 0 {
			m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, "")
			return nil
		}
		if err := m.admit(s); err != nil {
			m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, "")
			return err
		}
		m.start(s)
		return nil
	})
}

func sortedDocs[V any](docs map[*document]V) []*document {
	out := make([]*document, 0, len(docs))
	for d := range docs {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *document) int { return strings.Compare(a.path, b.path) })
	return out
}

func stopTimer(t *Timer) {
	if *t != nil {
		(*t).Stop()
		*t = nil
	}
}

func mib(n int64) string { return fmt.Sprintf("%d MiB", n>>20) }
