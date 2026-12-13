// Parts ported from github.com/Licoy/huncrow internal/lsp/lifecycle.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// server is a language server of a workspace: its state between processes,
// and the process (run) while one runs.
type server struct {
	space *space
	spec  ServerSpec
	state nodev1.LanguageServerState
	// version, err and stderr are shown in the status.
	version, err, stderr string
	restarts             int
	rss                  int64
	run                  *run
	// docs counts the open documents it serves.
	docs int
	// firstPath is the document that last started it, which picks its root.
	firstPath string
	lastUsed  time.Time
	// changed is closed and replaced on every change of state.
	changed chan struct{}
	idle    Timer
	backoff Timer
	diags   map[string]*diagEntry
	// watch are the changed files to tell it about, by URI.
	watch      map[string]int
	watchTimer Timer
	recent     map[[32]byte]time.Time
}

// run is one process of a server.
type run struct {
	srv  *server
	proc *process
	rpc  *rpcClient
	// ctx ends when the run does, and with it the requests to it.
	ctx      context.Context
	end      context.CancelFunc
	settings map[string]any
	caps     capabilities
	ready    bool
	// cause is why the node killed it while it should have run on.
	cause error

	progress      []workProgress
	progressTimer Timer
	lastProgress  time.Time
	memory        Timer
	// applying is the code action under way, nil while none is.
	applying *applying
}

func (s *server) ready() *run {
	if s.run != nil && s.run.ready {
		return s.run
	}
	return nil
}

func (m *Manager) setState(s *server, state nodev1.LanguageServerState, msg string) {
	s.state, s.err = state, msg
	close(s.changed)
	s.changed = make(chan struct{})
	m.publishStatus(s)
}

func (m *Manager) publishStatus(s *server) {
	ev := m.statusEvent(s)
	for l := range s.space.leases {
		l.out.push(ev, "s/"+s.spec.Name)
	}
}

func (m *Manager) statusEvent(s *server) *nodev1.WatchLanguageResponse {
	st := &nodev1.LanguageServerStatus{
		Name: s.spec.Name, Languages: s.spec.Languages, State: s.state, Version: s.version,
		Error: s.err, Stderr: s.stderr, InstallHint: s.spec.InstallHint, Restarts: int32(s.restarts),
		ResidentBytes: s.rss, MemoryLimitBytes: m.memoryLimit(),
	}
	if r := s.run; r != nil {
		for _, p := range r.progress {
			st.Progress = append(st.Progress, p.status())
		}
		if r.ready {
			st.CompletionTriggers, st.Completion, st.Hover, st.Definition = r.caps.triggers, r.caps.completion, r.caps.hover, r.caps.definition
			st.DocumentSymbols, st.CodeActions, st.CodeActionKinds = r.caps.symbols, r.caps.actions, r.caps.actionKinds
			st.Rename, st.References, st.Implementation, st.TypeDefinition = r.caps.rename, r.caps.references, r.caps.implementation, r.caps.typeDefinition
			st.SignatureHelp, st.SignatureTriggers, st.SignatureRetriggers = r.caps.signatures, r.caps.sigTriggers, r.caps.sigRetriggers
			st.Formatting, st.RangeFormatting = r.caps.formatting, r.caps.rangeFormatting
			st.InlayHints, st.WorkspaceSymbols = r.caps.inlayHints, r.caps.workspaceSymbols
		}
	}
	return &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Status{Status: st}}
}

// startable tells whether opening a document starts a server in state: one
// that crashed or went over the memory limit waits for a restart.
func startable(state nodev1.LanguageServerState) bool {
	switch state {
	case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_UNSPECIFIED,
		nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED,
		nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING:
		return true
	}
	return false
}

// admit makes room for s to start: when as many servers run as the settings
// allow, the one idle longest stops; when none is idle, s may not start.
func (m *Manager) admit(s *server) error {
	limit := int(m.settings().GetMaxLanguageServers())
	if limit == 0 {
		limit = defaultMaxServers
	}
	running := 0
	var idle *server
	for _, sp := range m.spaces {
		for _, x := range sp.servers {
			if x.run == nil && x.backoff == nil {
				continue
			}
			running++
			if x.docs == 0 && (idle == nil || x.lastUsed.Before(idle.lastUsed)) {
				idle = x
			}
		}
	}
	if running < limit {
		return nil
	}
	if idle == nil {
		return connect.Errorf(connect.CodeResourceExhausted, "已有 %d 个语言服务器在运行，都有打开的文件，不能再启动 %s；关掉一些文件，或在节点设置里调高同时运行的上限", running, s.spec.Name)
	}
	if r := m.halt(idle); r != nil {
		go r.shutdown()
	}
	m.setState(idle, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, fmt.Sprintf("为启动 %s 让出位置", s.spec.Name))
	return nil
}

// start starts a process for s, which has none.
func (m *Manager) start(s *server) {
	exe, err := exec.LookPath(s.spec.Command)
	if err != nil {
		m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING, fmt.Sprintf("节点的 PATH 里没有 %s", s.spec.Command))
		return
	}
	root := serverRoot(s.space.root, s.firstPath, s.spec.RootMarkers)
	settings, err := decodeConfiguration(s.spec.Settings)
	var params map[string]any
	if err == nil {
		params, err = initializeParams(root, s.spec.InitOptions)
	}
	var p *process
	if err == nil {
		p, err = startProcess(exe, s.spec.Args, append(os.Environ(), s.spec.Env...), root)
	}
	if err != nil {
		m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED, fmt.Sprintf("启动 %s 失败：%v", s.spec.Name, err))
		return
	}
	ctx, end := context.WithCancel(context.Background())
	r := &run{srv: s, proc: p, ctx: ctx, end: end, settings: settings}
	r.rpc = newRPC(p.out, p.in, rpcOptions{
		notify: func(method string, params json.RawMessage) {
			m.post(func() { m.notification(r, method, params) })
		},
		configuration: func(section string) any { return configurationSection(settings, section) },
		refresh:       func() { m.post(func() { m.refresh(r) }) },
		applyEdit:     func(params json.RawMessage) any { return m.serverEdit(r, params) },
	})
	s.run, s.version, s.rss = r, "", 0
	msg := "" // A restart after a crash keeps saying why.
	if s.restarts > 0 {
		msg = s.err
	}
	m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING, msg)
	go func() {
		var res initializeResult
		err := r.rpc.call(ctx, "initialize", params, &res)
		m.post(func() { m.initialized(r, res, err) })
	}()
	go func() {
		<-p.exited
		m.post(func() { m.exited(r) })
	}()
	m.armMemory(r)
}

func (m *Manager) initialized(r *run, res initializeResult, err error) {
	s := r.srv
	if s.run != r {
		return
	}
	if err == nil {
		r.caps, err = decodeCapabilities(res)
	}
	if err != nil {
		r.cause = fmt.Errorf("初始化失败：%w", err)
		r.proc.kill()
		return
	}
	r.rpc.notify("initialized", struct{}{})
	if r.settings != nil {
		r.rpc.notify("workspace/didChangeConfiguration", map[string]any{"settings": r.settings})
	}
	r.ready = true
	s.version, s.stderr = truncateServerText(res.ServerInfo.displayVersion()), ""
	m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY, "")
	for _, d := range m.docsOf(s) {
		r.didOpen(d)
		m.pull(d, 0)
	}
}

// exited is told when a run's process ended. One the node did not stop is
// restarted after a backoff, up to three times.
func (m *Manager) exited(r *run) {
	r.end()
	s := r.srv
	if s.run != r {
		return
	}
	m.halt(s)
	if m.closing {
		return
	}
	cause := cmp.Or(r.cause, r.proc.waitErr, errors.New("没有出错就退出了"))
	s.stderr = r.proc.tail.String()
	if s.restarts == len(restartBackoff) {
		m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED, fmt.Sprintf("%s 重启 %d 次后仍然退出：%v", s.spec.Name, s.restarts, cause))
		return
	}
	delay := restartBackoff[s.restarts]
	s.restarts++
	var t Timer
	t = m.clock.AfterFunc(delay, func() {
		m.post(func() {
			if s.backoff != t {
				return
			}
			s.backoff = nil
			if s.docs == 0 {
				m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, "")
				return
			}
			m.start(s)
		})
	})
	s.backoff = t
	m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING, fmt.Sprintf("%s 退出了，%v 后重启：%v", s.spec.Name, delay, cause))
}

// halt detaches the run of s, if any, and returns it to be shut down; what
// the run said (progress, diagnostics, pending notifications) goes with it.
// The caller sets the state.
func (m *Manager) halt(s *server) *run {
	stopTimer(&s.backoff)
	r := s.run
	if r == nil {
		return nil
	}
	s.run, s.rss = nil, 0
	stopTimer(&r.memory)
	stopTimer(&r.progressTimer)
	stopTimer(&s.watchTimer)
	clear(s.watch)
	for _, d := range m.docsOf(s) {
		d.stopPull()
	}
	for _, e := range s.diags {
		e.utf8, e.utf16 = nil, nil
		for l := range s.space.leases {
			l.out.push(diagEvent(s, e, l), diagKey(s, e.path))
		}
	}
	s.diags = nil
	return r
}

// shutdown asks the server to exit, and kills its processes when it does
// not within shutdownWait or was not ready to be asked.
func (r *run) shutdown() {
	if r.ready {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownWait)
		if r.rpc.call(ctx, "shutdown", nil, nil) == nil {
			r.rpc.notify("exit", nil)
		}
		select {
		case <-r.proc.exited:
		case <-ctx.Done():
		}
		cancel()
	}
	r.proc.kill()
	<-r.proc.exited
	r.end()
}

func (m *Manager) armMemory(r *run) {
	r.memory = m.clock.AfterFunc(memoryCheck, func() {
		m.post(func() {
			if r.srv.run != r {
				return
			}
			go func() {
				rss, err := residentBytes(r.proc.pid)
				m.post(func() { m.measured(r, rss, err) })
			}()
		})
	})
}

// measured stops a server whose processes hold more memory than allowed.
func (m *Manager) measured(r *run, rss int64, err error) {
	s := r.srv
	if s.run != r {
		return
	}
	if err != nil {
		slog.Warn("measure language server memory", "server", s.spec.Name, "err", err)
		m.armMemory(r)
		return
	}
	if limit := m.memoryLimit(); rss > limit {
		m.halt(s)
		go r.shutdown()
		s.rss = rss
		m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY, fmt.Sprintf("%s 占用内存 %s，超过上限 %s，已停止", s.spec.Name, mib(rss), mib(limit)))
		return
	}
	s.rss = rss
	m.publishStatus(s)
	m.armMemory(r)
}

// armIdle stops s idleStop after its last document closed.
func (m *Manager) armIdle(s *server) {
	stopTimer(&s.idle)
	var t Timer
	t = m.clock.AfterFunc(idleStop, func() {
		m.post(func() {
			if s.idle != t {
				return
			}
			s.idle = nil
			if s.docs == 0 && (s.run != nil || s.backoff != nil) {
				if r := m.halt(s); r != nil {
					go r.shutdown()
				}
				m.setState(s, nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, "")
			}
		})
	})
	s.idle = t
}

// docsOf are the open documents s serves, by path.
func (m *Manager) docsOf(s *server) []*document {
	var out []*document
	for _, d := range s.space.docs {
		if d.srv == s {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b *document) int { return strings.Compare(a.path, b.path) })
	return out
}

// serverRoot returns the outermost directory from the workspace root down to
// path's that holds one of markers, or root. One server runs per workspace,
// so the module of a multi-module build (a Maven module's pom.xml below the
// reactor's, a Gradle subproject) must not become the root of the server
// that also serves its siblings.
func serverRoot(root, path string, markers []string) string {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || !filepath.IsLocal(rel) {
		return root
	}
	physicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return root
	}
	dirs := []string{root}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			dirs = append(dirs, filepath.Join(dirs[len(dirs)-1], part))
		}
	}
	for _, dir := range dirs {
		for _, marker := range markers {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				if localDirectory(physicalRoot, dir) {
					return dir
				}
				break
			}
		}
	}
	return root
}

// localDirectory tells whether dir, with symlinks resolved, stays inside the
// workspace: a server must not run outside it.
func localDirectory(physicalRoot, dir string) bool {
	physicalDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	path, err := filepath.Rel(physicalRoot, physicalDir)
	return err == nil && filepath.IsLocal(path)
}
