// Package acp drives any agent that speaks the Agent Client Protocol over
// stdio: Antigravity (agy acp), OpenCode, Copilot and others.
package acp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/diff"
	"github.com/1molchuan/trizano/server/node/driver/elicitation"
	"github.com/1molchuan/trizano/server/node/driver/proc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

// LaunchMode is a synthetic mode enabled via CLI launch flags or session open
// _meta and therefore requires restarting the agent process when toggled.
type LaunchMode struct {
	ID          string
	Title       string
	Description string
	Level       nodev1.ModeLevel
	Args        []string
	SessionMeta map[string]any
}

// Agent is how to launch one ACP agent.
type Agent struct {
	ID                      string
	Title                   string
	Command                 string
	Args                    []string
	Subcommand              []string // trailing args appended after LaunchMode.Args, AddDirFlag, and ProbeSessionDirFlag
	InteractiveArgs         []string // command + args for Interactive(); empty defaults to [Command]
	Env                     []string // extra KEY=VALUE or -KEY (scrub) entries for live sessions & probes
	ProbeEnv                []string // extra KEY=VALUE entries used only during background probes
	ProbeSessionDirFlag     string   // optional flag pointing Probe at probeDir (e.g. omp "--session-dir")
	AddDirFlag              string
	LaunchModes             []LaunchMode
	ModeLevels              map[string]nodev1.ModeLevel
	AllowedImageTypes       map[string]bool
	InputTokensExcludeCache bool
	Shares                  bool
	SessionOpenMeta         func(init initializeResult, cliPath, sessionCLI string) map[string]any
}

func (a Agent) launchMode(id string) *LaunchMode {
	for i := range a.LaunchModes {
		if a.LaunchModes[i].ID == id {
			return &a.LaunchModes[i]
		}
	}
	return nil
}

func (a Agent) defaultLaunchMode() *LaunchMode {
	for i := range a.LaunchModes {
		if len(a.LaunchModes[i].Args) == 0 && len(a.LaunchModes[i].SessionMeta) == 0 {
			return &a.LaunchModes[i]
		}
	}
	return nil
}

// Agents are the ACP agents a node offers when their CLI is installed.
var Agents = []Agent{
	{
		ID:         "antigravity",
		Title:      "Antigravity",
		Command:    "agy",
		Args:       []string{"acp"},
		Env:        []string{"AGY_CLI_DISABLE_AUTO_UPDATE=true"},
		AddDirFlag: "--add-dir",
		LaunchModes: []LaunchMode{{
			ID:          "dangerously-skip-permissions",
			Title:       "完全放行",
			Description: "跳过权限检查，自动批准所有工具操作（需重启智能体进程生效）",
			Level:       nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
			Args:        []string{"--dangerously-skip-permissions"},
		}},
		AllowedImageTypes:       agyImageTypes,
		InputTokensExcludeCache: true,
		Shares:                  true,
		SessionOpenMeta:         antigravitySessionOpenMeta,
	},
	{
		ID:                      "opencode",
		Title:                   "OpenCode",
		Command:                 "opencode",
		Args:                    []string{"acp"},
		Env:                     []string{"OPENCODE_CLIENT=acp", "OPENCODE_ENABLE_QUESTION_TOOL=false"},
		ModeLevels:              map[string]nodev1.ModeLevel{"plan": nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		InputTokensExcludeCache: true,
	},
	{
		ID:      "copilot",
		Title:   "GitHub Copilot",
		Command: "copilot",
		Args:    []string{"--acp"},
		Env:     []string{"-COPILOT_ALLOW_ALL"},
	},
	{
		ID:      "kimi",
		Title:   "Kimi Code",
		Command: "kimi",
		Args:    []string{"acp"},
		Env:     []string{"KIMI_CODE_NO_AUTO_UPDATE=1"},
		ModeLevels: map[string]nodev1.ModeLevel{
			"plan": nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
			"yolo": nodev1.ModeLevel_MODE_LEVEL_AUTO,
			"auto": nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
		},
	},
	{
		ID:         "grok",
		Title:      "Grok Build",
		Command:    "grok",
		Args:       []string{"--no-auto-update"},
		Subcommand: []string{"agent", "stdio"},
		AddDirFlag: "--add-dir",
		LaunchModes: []LaunchMode{
			{
				ID:          "default",
				Title:       "默认",
				Description: "工作区内改文件和执行命令自动放行，工作区外操作需审批",
				Level:       nodev1.ModeLevel_MODE_LEVEL_AUTO,
			},
			{
				ID:          "plan",
				Title:       "只读计划",
				Description: "仅允许读取与制定计划，禁止修改工作区文件（需重启智能体进程生效）",
				Level:       nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
				// Verified in real/grok/03-readonly.jsonl and real/grok/11-plan-exit-reject.jsonl.
				Args: []string{"--permission-mode", "plan"},
			},
			{
				ID:          "yolo",
				Title:       "完全放行",
				Description: "跳过权限检查，自动批准所有工具操作（需重启智能体进程生效）",
				Level:       nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
				// Verified in real/grok/10-meta-yoloMode.jsonl.
				SessionMeta: map[string]any{"yoloMode": true},
			},
		},
		// --permission-mode plan causes session/new to also report native modes
		// [default, plan] (real/grok/11-plan-exit-reject.jsonl L21).
		ModeLevels: map[string]nodev1.ModeLevel{
			"default": nodev1.ModeLevel_MODE_LEVEL_AUTO,
			"plan":    nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
		},
	},
	{
		ID:                      "omp",
		Title:                   "oh-my-pi",
		Command:                 "omp",
		Args:                    []string{"acp"},
		Env:                     []string{"PI_NO_PTY=1"},
		ProbeSessionDirFlag:     "--session-dir",
		AddDirFlag:              "--add-dir",
		ModeLevels:              map[string]nodev1.ModeLevel{"plan": nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		InputTokensExcludeCache: true,
	},
	{
		ID:      "hermes",
		Title:   "Hermes Agent",
		Command: "hermes",
		Args:    []string{"acp"},
		// Hermes edit_approval_policy only gates file-edit tools; terminal
		// commands run without approval even in "ask" mode
		// (see real/hermes/07-ask-terminal-touch.jsonl L43-L44).
		ModeLevels: map[string]nodev1.ModeLevel{
			"ask":               nodev1.ModeLevel_MODE_LEVEL_AUTO,
			"workspace_session": nodev1.ModeLevel_MODE_LEVEL_AUTO,
			"session":           nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
		},
		InputTokensExcludeCache: true,
	},
	{
		ID:              "zcode",
		Title:           "ZCode",
		Command:         "zcode-acp-server",
		Args:            []string{"server"},
		InteractiveArgs: []string{"zcode-acp"},
		Env:             []string{"ZCODE_ACP_REMOTE=0", "ZCODE_ACP_RUNTIME=node"},
		ModeLevels: map[string]nodev1.ModeLevel{
			"plan":    nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
			"build":   nodev1.ModeLevel_MODE_LEVEL_ASK,
			"edit":    nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS,
			"guarded": nodev1.ModeLevel_MODE_LEVEL_AUTO,
			"yolo":    nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
		},
	},
}

type Driver struct {
	agent Agent
	// probeDir is where Probe opens its session. It lasts, as agents that
	// keep a project per directory (OpenCode) keep the probe's.
	probeDir string

	poolMu sync.Mutex
	hosts  map[poolKey]*host
}

// New runs command instead of a.Command when it is not empty.
func New(a Agent, probeDir, command string) driver.Driver {
	a.Command = cmp.Or(command, a.Command)
	d := &Driver{agent: a, probeDir: probeDir, hosts: make(map[poolKey]*host)}
	if a.ID == "antigravity" {
		return &antigravityDriver{d}
	}
	return d
}

// Shares reports whether this agent can host multiple sessions in one process.
func (d *Driver) Shares() bool { return d.agent.Shares }

// Agent reports the CLI's version. Probe learns what it offers, and a
// conversation reports changes to that as driver.Catalog.
func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{Id: d.agent.ID, Title: d.agent.Title}
	path, err := exec.LookPath(d.agent.Command)
	if err == nil {
		agent.Path = filepath.ToSlash(path)
		agent.Version, err = proc.Version(ctx, path)
	}
	if err != nil {
		agent.UnavailableReason = proc.Unavailable(d.agent.Command, err)
	}
	return agent
}

func (d *Driver) Interactive() []string {
	if len(d.agent.InteractiveArgs) > 0 {
		return append([]string(nil), d.agent.InteractiveArgs...)
	}
	return []string{d.agent.Command}
}

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	lm := d.agent.launchMode(spec.Settings.Mode)
	if lm == nil {
		lm = d.agent.defaultLaunchMode()
	}
	lmID := ""
	if lm != nil {
		lmID = lm.ID
	}
	envCLI := envValue(spec.Env, "TRIZANO_CLI")
	socketPath := envValue(spec.Env, "TRIZANO_SOCKET")

	pooled := spec.Pool != ""
	var procEnv []string
	var hostCwd string
	var launchExtraDirs []string
	if pooled {
		procEnv = slices.Concat(d.agent.Env, spec.Env, []string{"-TRIZANO_SESSION", "-TRIZANO_SESSION_TOKEN"})
		if socketPath != "" {
			hostCwd = filepath.Dir(socketPath)
		} else {
			hostCwd = os.TempDir()
		}
		launchExtraDirs = orchExtraDirs(envCLI, socketPath, "")
	} else {
		procEnv = slices.Concat(d.agent.Env, spec.Env, spec.SessionEnv)
		hostCwd = spec.Cwd
		launchExtraDirs = orchExtraDirs(envCLI, socketPath, spec.Cwd)
	}

	c := newConnWithPeer(nil, spec)
	c.agent = d.agent
	c.launchMode = lmID
	c.extraDirs = orchExtraDirs(envCLI, socketPath, spec.Cwd, spec.SessionCLI)

	key := poolKey{
		agentID:    d.agent.ID,
		launchMode: lmID,
		readOnly:   spec.ReadOnly,
		pool:       spec.Pool,
		env:        strings.Join(procEnv, "\x00"),
	}
	if _, err := d.acquireHost(key, pooled, hostCwd, procEnv, buildLaunchArgs(d.agent, launchExtraDirs, lm), c); err != nil {
		return nil, err
	}
	go c.work()
	c.goEmit(c.handshake)
	return c, nil
}

func buildLaunchArgs(a Agent, extraDirs []string, lm *LaunchMode) []string {
	args := append([]string(nil), a.Args...)
	if lm != nil {
		args = append(args, lm.Args...)
	}
	if a.AddDirFlag != "" {
		for _, dir := range extraDirs {
			args = append(args, a.AddDirFlag, dir)
		}
	}
	args = append(args, a.Subcommand...)
	return args
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], prefix); ok {
			return v
		}
	}
	return ""
}

// orchExtraDirs returns the narrow runtime directories containing TRIZANO_CLI
// and TRIZANO_SOCKET so sandboxed ACP agents (such as agy) can invoke
// "$TRIZANO_CLI" on the first attempt without failing and retrying outside the
// sandbox. Standard system directories, /, $HOME, and ancestors of cwd are
// never added.
func orchExtraDirs(cliPath, socketPath, cwd string, extra ...string) []string {
	home, _ := os.UserHomeDir()
	cleanHome := filepath.Clean(home)
	cleanCwd := filepath.Clean(cwd)
	systemDirs := map[string]bool{
		"/": true, "/bin": true, "/sbin": true, "/usr": true,
		"/usr/bin": true, "/usr/sbin": true, "/usr/local": true,
		"/usr/local/bin": true, "/usr/local/sbin": true,
		"/opt/homebrew/bin": true, "/tmp": true, "/var": true,
	}
	seen := make(map[string]bool)
	var dirs []string
	for _, p := range append([]string{cliPath, socketPath}, extra...) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		dir := filepath.Clean(filepath.Dir(p))
		if dir == "" || dir == "." || seen[dir] || systemDirs[dir] {
			continue
		}
		if home != "" && dir == cleanHome {
			continue
		}
		if cwd != "" && (dir == cleanCwd || strings.HasPrefix(cleanCwd, dir+string(filepath.Separator))) {
			continue
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}
	return dirs
}

const antigravityDelegationPrompt = `This session runs inside Trizano.
When delegating or inspecting child sessions, invoke "$TRIZANO_CLI" with the inherited TRIZANO_CLI, TRIZANO_SOCKET, TRIZANO_SESSION, and TRIZANO_SESSION_TOKEN environment variables (the CLI binary and runtime socket directories are mounted into the session sandbox, so run "$TRIZANO_CLI" directly inside the sandbox without BypassSandbox unless it fails). Never print TRIZANO_SESSION_TOKEN.`

const antigravityPooledDelegationPrompt = `This session runs inside Trizano, sharing this agent process with other sessions.
TRIZANO_SESSION and TRIZANO_SESSION_TOKEN are NOT set in the environment.
Wherever any instruction, skill, or prompt tells you to run "$TRIZANO_CLI", you MUST run "%s" instead (for example: "%s" nodes). Do NOT invoke "$TRIZANO_CLI" directly; only "%s" carries this session's identity. It is mounted into the session sandbox, so run it directly inside the sandbox without BypassSandbox unless it fails. Never read or print the wrapper script or any session token.`

func antigravitySessionOpenMeta(init initializeResult, cliPath, sessionCLI string) map[string]any {
	if (cliPath == "" && sessionCLI == "") || !antigravitySupportsSystemPromptAppend(init.AgentCapabilities.Meta) {
		return nil
	}
	prompt := antigravityDelegationPrompt
	if sessionCLI != "" {
		prompt = fmt.Sprintf(antigravityPooledDelegationPrompt, sessionCLI, sessionCLI, sessionCLI)
	}
	return map[string]any{
		"antigravity": map[string]any{
			"systemPrompt": map[string]any{
				"append": prompt,
			},
		},
	}
}

func antigravitySupportsSystemPromptAppend(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var meta struct {
		Antigravity *struct {
			SystemPrompt *struct {
				Append bool `json:"append"`
			} `json:"systemPrompt"`
		} `json:"antigravity"`
	}
	return json.Unmarshal(raw, &meta) == nil && meta.Antigravity != nil && meta.Antigravity.SystemPrompt != nil && meta.Antigravity.SystemPrompt.Append
}

// handshakeTimeout bounds opening the session; an agent stuck there would
// keep the conversation running forever.
const handshakeTimeout = 60 * time.Second

type pendingRequest struct {
	id          json.RawMessage
	toolCallID  string
	ruleKey     string
	allowOnceID string
	item        *nodev1.Item
	reply       func(prompt *nodev1.Prompt, option string) (any, error)
	cancel      func() any
}

type conn struct {
	connID     string
	agent      Agent
	launchMode string
	cliPath    string
	extraDirs  []string
	host       *host
	peer       *rpc.Peer
	spec       driver.Spec
	events     chan driver.Event
	err        error

	// emitters counts goroutines besides the input worker that may emit;
	// events is closed only after the worker and all emitters finish.
	emitters  sync.WaitGroup
	emitMu    sync.Mutex
	emitDone  bool
	ready     chan struct{}
	readyErr  error
	failed    atomic.Pointer[error]
	exitErr   atomic.Pointer[error]
	ctx       context.Context
	cancel    context.CancelFunc
	closing   chan struct{}
	closeOnce sync.Once
	stopOnce  sync.Once

	inMu     sync.Mutex
	inQueue  []incoming
	inNotify chan struct{}
	inClosed bool
	inDone   chan struct{}

	agyHome string // empty uses ~/.gemini/antigravity-cli; overridable in tests
	// loading is set while session/load replays history the session already has.
	loading atomic.Bool
	// inPrompt is set while a session/prompt RPC is in flight so idle
	// autonomous-turn notifications know when to close their trailing stream.
	inPrompt atomic.Bool
	// replay is set for a conn that reads a conversation back (see Read):
	// what the user said is part of the replay then, and items the agent
	// does not name are named by their place in it.
	replay          bool
	replayed        atomic.Int64
	sessionID       string             // written before ready is closed
	promptCaps      promptCapabilities // written before ready is closed
	hasSessionClose bool               // written before ready is closed
	resumed         bool               // written before ready is closed
	canResume       atomic.Bool

	mu                    sync.Mutex
	pending               map[string]pendingRequest // prompt item id → pending request
	sessionAllows         map[string]bool           // driver-level session allow rules (when agent lacks allow_always)
	stream                *stream
	supportsChildSessions bool
	activeTaskToolID      string
	childSessionTool      map[string]string
	childStreams          map[string]*stream
	subagentTasks         map[string]*nodev1.Task
	watchedAgySubagents   map[string]bool
	subagentParentTools   map[string]*nodev1.Item
	// What the conversation runs with, as the agent last told.
	modelConfig     string // id of the config option choosing the model, if the agent has one
	modeConfig      string // id of the config option choosing the mode, if the agent has one
	booleans        map[string]bool
	model           string
	mode            string
	values          map[string]string // config option id → current value
	cost            float64           // US dollars the session has cost so far
	costInitialized bool

	// planID names the plan item of the current turn.
	planID atomic.Pointer[string]

	// Owned by the run goroutine.
	tools map[string]*nodev1.Item
}

// stream is the text or thought item chunks are being appended to.
type stream struct {
	id        string
	kind      string // "text" or "thought"
	messageID string
	text      strings.Builder
}

func newConn(w rpc.Writer, exited <-chan struct{}, spec driver.Spec) *conn {
	return newConnWithPeer(rpc.New(w, exited, "2.0"), spec)
}

func newConnWithPeer(peer *rpc.Peer, spec driver.Spec) *conn {
	ctx, cancel := context.WithCancel(context.Background())
	sessionAllows := spec.SessionAllows
	if sessionAllows == nil {
		sessionAllows = make(map[string]bool)
	}
	return &conn{
		connID:              ids.New()[:8],
		peer:                peer,
		spec:                spec,
		cliPath:             cmp.Or(spec.SessionCLI, envValue(spec.Env, "TRIZANO_CLI")),
		events:              make(chan driver.Event, 256),
		ready:               make(chan struct{}),
		ctx:                 ctx,
		cancel:              cancel,
		closing:             make(chan struct{}),
		inNotify:            make(chan struct{}, 1),
		inDone:              make(chan struct{}),
		pending:             make(map[string]pendingRequest),
		sessionAllows:       sessionAllows,
		childSessionTool:    make(map[string]string),
		childStreams:        make(map[string]*stream),
		subagentTasks:       make(map[string]*nodev1.Task),
		watchedAgySubagents: make(map[string]bool),
		subagentParentTools: make(map[string]*nodev1.Item),
		tools:               make(map[string]*nodev1.Item),
	}
}

func (c *conn) permID(id json.RawMessage) string   { return "perm-" + c.connID + "-" + rpc.Key(id) }
func (c *conn) elicitID(id json.RawMessage) string { return "elicit-" + c.connID + "-" + rpc.Key(id) }

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }
func (c *conn) Resumable() bool             { return c.canResume.Load() }

func (c *conn) enqueue(msg incoming) {
	c.inMu.Lock()
	if c.inClosed {
		c.inMu.Unlock()
		return
	}
	c.inQueue = append(c.inQueue, msg)
	c.inMu.Unlock()
	select {
	case c.inNotify <- struct{}{}:
	default:
	}
}

func (c *conn) closeInput() {
	c.inMu.Lock()
	c.inClosed = true
	c.inMu.Unlock()
	select {
	case c.inNotify <- struct{}{}:
	default:
	}
}

// runOnInput runs fn on the input worker after every message enqueued before
// this call has been processed, preserving order with notifications.
func (c *conn) runOnInput(fn func()) {
	if c.host == nil {
		if fn != nil {
			fn()
		}
		return
	}
	done := make(chan struct{})
	c.enqueue(incoming{fn: fn, barrier: done})
	select {
	case <-done:
	case <-c.inDone:
	}
}

func (c *conn) syncInput() { c.runOnInput(nil) }

// pruneTools drops finished non-task tool entries once a turn ends; running
// tools and subagent parent tools stay so later updates still resolve them.
func (c *conn) pruneTools() {
	for id, it := range c.tools {
		call := it.GetTool()
		if call.Status != nodev1.ToolStatus_TOOL_STATUS_RUNNING && call.Kind != nodev1.ToolKind_TOOL_KIND_TASK {
			delete(c.tools, id)
		}
	}
}

func (c *conn) work() {
	defer close(c.inDone)
	for {
		c.inMu.Lock()
		if len(c.inQueue) == 0 {
			closed := c.inClosed
			c.inMu.Unlock()
			if closed {
				return
			}
			<-c.inNotify
			continue
		}
		batch := c.inQueue
		c.inQueue = nil
		c.inMu.Unlock()
		for _, msg := range batch {
			if msg.barrier != nil {
				if msg.fn != nil {
					msg.fn()
				}
				close(msg.barrier)
				continue
			}
			if msg.id != nil {
				_ = c.Request(msg.id, msg.method, msg.params)
			} else {
				_ = c.Notification(msg.method, msg.params)
			}
		}
	}
}

func (c *conn) hostExited(err error) {
	c.cancel()
	c.startFinish(err)
}

func (c *conn) startFinish(err error) {
	if err != nil {
		c.exitErr.CompareAndSwap(nil, &err)
	}
	c.stopOnce.Do(func() {
		go func() {
			c.closeInput()
			<-c.inDone
			c.emitMu.Lock()
			c.emitDone = true
			c.emitMu.Unlock()
			c.emitters.Wait()
			var errs []error
			if e := c.failed.Load(); e != nil {
				errs = append(errs, *e)
			}
			if e := c.exitErr.Load(); e != nil {
				errs = append(errs, *e)
			}
			c.err = errors.Join(errs...)
			close(c.events)
		}()
	})
}

// goEmit runs f on its own goroutine, which may emit until f returns. Once
// finish stopped waiting for emitters there is no one to tell, and f does not run.
func (c *conn) goEmit(f func()) {
	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	if c.emitDone {
		return
	}
	c.emitters.Add(1)
	go func() {
		defer c.emitters.Done()
		f()
	}()
}

func (c *conn) handshake() {
	ctx, cancel := context.WithTimeout(c.ctx, handshakeTimeout)
	defer cancel()
	init, err := c.host.waitInit(ctx)
	if err == nil {
		err = c.openSession(ctx, init)
	}
	if err != nil {
		if errors.Is(err, rpc.ErrExited) {
			err = errors.Join(err, c.host.p.Wait())
		}
		c.failed.Store(&err)
		c.readyErr = err
		close(c.ready)
		c.host.detach(c)
		c.startFinish(nil)
		return
	}
	close(c.ready)
	c.emit(driver.Handle{Value: c.sessionID})
}

// opened tells whether the session is open.
func (c *conn) opened() bool {
	select {
	case <-c.ready:
		return c.readyErr == nil
	default:
		return false
	}
}

func initialize(ctx context.Context, peer *rpc.Peer, caps clientCapabilities) (initializeResult, error) {
	var init initializeResult
	raw, err := peer.CallContext(ctx, "initialize", initializeParams{
		ProtocolVersion:    protocolVersion,
		ClientCapabilities: caps,
		ClientInfo:         implementation{Name: "trizano", Title: "Trizano", Version: version.Version},
	})
	if err != nil {
		return init, fmt.Errorf("initialize: %w", err)
	}
	return init, json.Unmarshal(raw, &init)
}

func (c *conn) callNewSession(ctx context.Context, params newSessionParams) (json.RawMessage, error) {
	if c.host != nil {
		if err := c.host.beginNew(ctx, c); err != nil {
			return nil, err
		}
		defer c.host.endNew(c)
	}
	raw, err := c.peer.CallContext(ctx, "session/new", params)
	if err != nil {
		return nil, err
	}
	var setup struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(raw, &setup) == nil && setup.SessionID != "" && c.host != nil {
		c.host.bindSession(setup.SessionID, c)
	}
	return raw, nil
}

func (c *conn) openSession(ctx context.Context, init initializeResult) error {
	c.promptCaps = init.AgentCapabilities.PromptCapabilities
	c.hasSessionClose = init.AgentCapabilities.SessionCapabilities.Close != nil
	c.canResume.Store(init.AgentCapabilities.SessionCapabilities.Resume != nil || init.AgentCapabilities.LoadSession)
	c.mu.Lock()
	c.supportsChildSessions = supportsOpenCodeChildSessions(init.AgentCapabilities.Meta)
	c.mu.Unlock()
	var addDirs []string
	if init.AgentCapabilities.SessionCapabilities.AdditionalDirectories != nil && len(c.extraDirs) > 0 {
		addDirs = c.extraDirs
	}
	var meta map[string]any
	if c.agent.SessionOpenMeta != nil {
		meta = c.agent.SessionOpenMeta(init, c.cliPath, c.spec.SessionCLI)
	}
	if lm := c.agent.launchMode(c.launchMode); lm != nil && len(lm.SessionMeta) > 0 {
		if meta == nil {
			meta = make(map[string]any, len(lm.SessionMeta))
		}
		maps.Copy(meta, lm.SessionMeta)
	}
	newParams := newSessionParams{
		Cwd:                   c.spec.Cwd,
		McpServers:            []any{},
		AdditionalDirectories: addDirs,
		Meta:                  meta,
	}
	loadParams := loadSessionParams{
		SessionID:             c.spec.Resume,
		Cwd:                   c.spec.Cwd,
		McpServers:            []any{},
		AdditionalDirectories: addDirs,
		Meta:                  meta,
	}
	var setup sessionSetup
	var raw json.RawMessage
	var err error
	var boundResume bool
	switch {
	case c.spec.Resume != "" && init.AgentCapabilities.SessionCapabilities.Resume != nil:
		if c.host != nil {
			c.host.bindSession(c.spec.Resume, c)
			boundResume = true
		}
		raw, err = c.peer.CallContext(ctx, "session/resume", loadParams)
		if err != nil {
			if boundResume {
				c.host.unbindSession(c.spec.Resume, c)
				boundResume = false
			}
			slog.Warn("acp session/resume failed, falling back to session/new", "agent", c.agent.ID, "err", err)
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "无法恢复之前的对话，已开始新的对话："+err.Error()))
			raw, err = c.callNewSession(ctx, newParams)
		} else {
			setup.SessionID = c.spec.Resume
			c.resumed = true
		}
	case c.spec.Resume != "" && init.AgentCapabilities.LoadSession:
		if c.host != nil {
			c.host.bindSession(c.spec.Resume, c)
			boundResume = true
		}
		c.loading.Store(true)
		raw, err = c.peer.CallContext(ctx, "session/load", loadParams)
		c.syncInput()
		c.loading.Store(false)
		if err != nil {
			if boundResume {
				c.host.unbindSession(c.spec.Resume, c)
				boundResume = false
			}
			slog.Warn("acp session/load failed, falling back to session/new", "agent", c.agent.ID, "err", err)
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "无法恢复之前的对话，已开始新的对话："+err.Error()))
			raw, err = c.callNewSession(ctx, newParams)
		} else {
			setup.SessionID = c.spec.Resume
			c.resumed = true
		}
	default:
		if c.spec.Resume != "" {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "这个智能体不能恢复之前的对话，已开始新的对话"))
		}
		raw, err = c.callNewSession(ctx, newParams)
	}
	if err != nil {
		return fmt.Errorf("open session: %w", err)
	}
	if err := json.Unmarshal(raw, &setup); err != nil {
		return err
	}
	if setup.SessionID == "" {
		setup.SessionID = c.spec.Resume
	}
	if setup.SessionID == "" {
		return errors.New("open session: agent returned empty sessionId")
	}
	if boundResume && setup.SessionID != c.spec.Resume && c.host != nil {
		c.host.unbindSession(c.spec.Resume, c)
		c.host.bindSession(setup.SessionID, c)
	}
	c.mu.Lock()
	c.sessionID = setup.SessionID
	c.mu.Unlock()
	c.updateConfig(setup.ConfigOptions, setup.Modes, setup.Models)
	if err := c.apply(ctx, c.spec.Settings); err != nil {
		slog.Warn("acp initial apply partial failure", "agent", c.agent.ID, "err", err)
	}
	return nil
}

// learnConfig records what the agent offers and runs with; c.mu is held.
func (c *conn) learnConfig(config []configOption, legacyModes *modeState, legacyModels *modelState) (driver.Catalog, driver.Selection) {
	o := parseOffer(c.agent.ModeLevels, config, legacyModes, legacyModels)
	o.catalog.Modes, o.selection.Mode = applyLaunchModes(o.catalog.Modes, o.selection.Mode, c.agent)
	if o.modelConfig != "" || legacyModels != nil {
		c.modelConfig = o.modelConfig
	}
	if o.modeConfig != "" || legacyModes != nil {
		c.modeConfig = o.modeConfig
	}
	if len(o.booleans) > 0 || len(config) > 0 {
		c.booleans = o.booleans
	}
	if len(o.selection.Options) > 0 || len(config) > 0 {
		c.values = o.selection.Options
	}
	if o.selection.Model != "" {
		c.model = o.selection.Model
	}
	if c.launchMode != "" {
		c.mode = c.launchMode
		o.selection.Mode = c.launchMode
	} else if o.selection.Mode != "" {
		c.mode = o.selection.Mode
	}
	return o.catalog, o.selection
}

// updateConfig learns a new option set and reports it.
func (c *conn) updateConfig(config []configOption, legacyModes *modeState, legacyModels *modelState) {
	c.mu.Lock()
	catalog, selection := c.learnConfig(config, legacyModes, legacyModels)
	c.mu.Unlock()
	c.emit(catalog)
	c.emit(selection)
}

// apply selects what s asks for and the agent does not run with yet: the
// model first, since the options may depend on it, then options and mode.
func (c *conn) apply(ctx context.Context, s driver.Settings) error {
	c.mu.Lock()
	model := c.model
	c.mu.Unlock()
	if s.Model != "" && s.Model != model {
		if err := c.selectModel(ctx, s.Model); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.Options)) {
		c.mu.Lock()
		value, offered := c.values[id]
		c.mu.Unlock()
		if offered && value != s.Options[id] {
			if err := c.setConfig(ctx, id, s.Options[id]); err != nil {
				return err
			}
		}
	}
	c.mu.Lock()
	mode := c.mode
	c.mu.Unlock()
	if s.Mode != "" && s.Mode != mode {
		wantLaunch := ""
		if lm := c.agent.launchMode(s.Mode); lm != nil {
			wantLaunch = lm.ID
		} else if def := c.agent.defaultLaunchMode(); def != nil {
			wantLaunch = def.ID
		}
		if wantLaunch != c.launchMode {
			// Launch modes take effect via CLI startup flags or session open _meta;
			// restart and seamlessly resume the session on the next turn.
			return driver.ErrRestart
		}
		if c.launchMode == "" {
			return c.selectMode(ctx, s.Mode)
		}
	}
	return nil
}

func (c *conn) selectModel(ctx context.Context, model string) error {
	c.mu.Lock()
	config := c.modelConfig
	c.mu.Unlock()
	if config != "" {
		return c.setConfig(ctx, config, model)
	}
	if _, err := c.peer.CallContext(ctx, "session/set_model", setModelParams{SessionID: c.sessionID, ModelID: model}); err != nil {
		return fmt.Errorf("select model %s: %w", model, err)
	}
	c.mu.Lock()
	c.model = model
	c.mu.Unlock()
	c.emit(driver.Selection{Model: model})
	return nil
}

func (c *conn) selectMode(ctx context.Context, mode string) error {
	c.mu.Lock()
	config := c.modeConfig
	c.mu.Unlock()
	if config != "" {
		return c.setConfig(ctx, config, mode)
	}
	if _, err := c.peer.CallContext(ctx, "session/set_mode", setModeParams{SessionID: c.sessionID, ModeID: mode}); err != nil {
		return fmt.Errorf("select mode %s: %w", mode, err)
	}
	c.mu.Lock()
	c.mode = mode
	c.mu.Unlock()
	c.emit(driver.Selection{Mode: mode})
	return nil
}

// setConfig sets a config option and learns the option set the agent
// answers with, which for a new model carries that model's options.
func (c *conn) setConfig(ctx context.Context, id, value string) error {
	c.mu.Lock()
	boolean := c.booleans[id]
	c.mu.Unlock()
	params := setConfigOptionParams{SessionID: c.sessionID, ConfigID: id, Value: wireValue(boolean, value)}
	if boolean {
		params.Type = "boolean"
	}
	raw, err := c.peer.CallContext(ctx, "session/set_config_option", params)
	if err != nil {
		return fmt.Errorf("set %s to %s: %w", id, value, err)
	}
	var res configOptionUpdate
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	// Some agents reply {} and push the updated options via config_option_update.
	if res.ConfigOptions != nil {
		c.updateConfig(res.ConfigOptions, nil, nil)
	}
	return nil
}

var acpImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
	"image/bmp":  true,
}

var agyImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/bmp":  true,
}

const maxEmbeddedTextBytes = 256 << 10

func (c *conn) buildPrompt(in driver.Input) []any {
	if len(in.Attachments) == 0 {
		return []any{textBlock{Type: "text", Text: in.Text}}
	}
	allowedImages := acpImageTypes
	if c.agent.AllowedImageTypes != nil {
		allowedImages = c.agent.AllowedImageTypes
	}
	var media []any
	var pathOnly []driver.Attachment
	for _, a := range in.Attachments {
		if c.promptCaps.Image {
			if mime, data, ok := driver.ReadImageBase64(a, allowedImages); ok {
				media = append(media, imageBlock{Type: "image", Data: data, MimeType: mime})
				continue
			}
		}
		pathOnly = append(pathOnly, a)
		if c.promptCaps.EmbeddedContext {
			if text, ok := readSmallText(a); ok {
				media = append(media, resourceBlock{
					Type: "resource",
					Resource: embeddedResource{
						URI:      "file://" + (&url.URL{Path: a.Path}).EscapedPath(),
						MimeType: a.MimeType,
						Text:     text,
					},
				})
			}
		}
	}
	var blocks []any
	if text := driver.TextWithFiles(in.Text, pathOnly); text != "" {
		blocks = append(blocks, textBlock{Type: "text", Text: text})
	}
	return append(blocks, media...)
}

func readSmallText(a driver.Attachment) (string, bool) {
	if a.Size > maxEmbeddedTextBytes {
		return "", false
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxEmbeddedTextBytes+1))
	if err != nil || len(data) == 0 || int64(len(data)) > maxEmbeddedTextBytes || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}

func (c *conn) Send(in driver.Input) error {
	c.goEmit(func() {
		<-c.ready
		if c.readyErr != nil {
			return
		}
		planID := "plan-" + ids.New()
		c.planID.Store(&planID)
		c.mu.Lock()
		spent := c.cost
		hadCost := c.costInitialized
		c.mu.Unlock()
		c.inPrompt.Store(true)
		raw, err := c.peer.CallContext(c.ctx, "session/prompt", promptParams{SessionID: c.sessionID, Prompt: c.buildPrompt(in)})
		c.inPrompt.Store(false)
		if errors.Is(err, rpc.ErrExited) || c.ctx.Err() != nil {
			// The session ends the turn of an agent that exited or closed, and tells why.
			return
		}
		c.runOnInput(c.pruneTools)
		c.endStream()
		c.cancelAllPending(false)
		c.mu.Lock()
		var costDelta float64
		if c.costInitialized {
			if !hadCost && c.resumed {
				// First cost sample on a resumed session includes prior history; seed baseline only.
				costDelta = 0
			} else {
				costDelta = max(c.cost-spent, 0)
			}
		}
		usage := driver.Usage{CostUSD: costDelta}
		c.mu.Unlock()
		if err != nil {
			c.emit(driver.TurnEnded{Err: err, Usage: usage})
			return
		}
		var res promptResult
		if uerr := json.Unmarshal(raw, &res); uerr != nil {
			c.emit(driver.TurnEnded{Err: fmt.Errorf("invalid prompt result: %w", uerr), Usage: usage})
			return
		}
		pu := res.Usage
		if pu == nil && res.Meta != nil {
			pu = res.Meta.Usage
		}
		if pu != nil {
			in, out, cacheRead, cacheWrite := normalizeACPUsage(c.agent.InputTokensExcludeCache, pu)
			usage.InputTokens = in
			usage.OutputTokens = out
			usage.CacheReadTokens = cacheRead
			usage.CacheWriteTokens = cacheWrite
		}
		c.emit(driver.TurnEnded{Err: stopError(res.StopReason), Usage: usage})
	})
	return nil
}

// normalizeACPUsage converts an ACP promptResult.Usage payload to driver.Usage
// semantics where inputTokens is total prompt tokens (uncached + cacheRead +
// cacheWrite). Different ACP agents disagree on whether inputTokens includes
// cachedReadTokens/cachedWriteTokens (e.g. Antigravity and Anthropic-backed
// OpenCode report uncached-only inputTokens, whereas Gemini reports inclusive
// promptTokenCount). When totalTokens is provided we disambiguate via the
// arithmetic identity; otherwise we fall back to known exclusive agents and
// the invariant that cached tokens cannot exceed total input.
func normalizeACPUsage(excludeCache bool, u *promptUsage) (in, out, cacheRead, cacheWrite int64) {
	in = max(u.InputTokens, 0)
	out = max(u.OutputTokens, 0)
	thought := max(u.ThoughtTokens, u.ReasoningTokens, 0)
	cacheRead = max(u.CachedReadTokens, 0)
	cacheWrite = max(u.CachedWriteTokens, u.CacheCreationTokens, 0)
	tot := max(u.TotalTokens, 0)

	cached := cacheRead + cacheWrite
	if cached > 0 {
		if tot > 0 {
			exclDist := min(abs64(tot-(in+cached+out)), abs64(tot-(in+cached+out+thought)))
			inclDist := min(abs64(tot-(in+out)), abs64(tot-(in+out+thought)))
			if exclDist < inclDist || cached > in {
				in += cached
			}
		} else if excludeCache || cached > in {
			in += cached
		}
	}
	return in, out, cacheRead, cacheWrite
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func stopError(reason string) error {
	switch reason {
	case "end_turn", "cancelled":
		return nil
	case "refusal":
		return errors.New("智能体拒绝了这个请求")
	case "max_tokens":
		return errors.New("回复达到了长度上限")
	case "max_turn_requests":
		return errors.New("达到了单轮的请求上限")
	default:
		return fmt.Errorf("回合结束：%s", reason)
	}
}

// cancelAllPending settles every still-pending permission/elicitation request as cancelled.
func (c *conn) cancelAllPending(emitCanceled bool) error {
	c.mu.Lock()
	pending := c.pending
	c.pending = make(map[string]pendingRequest)
	c.mu.Unlock()
	var firstErr error
	var canceled []*nodev1.Item
	for _, req := range pending {
		if err := c.reply(req.id, req.cancel()); err != nil && firstErr == nil {
			firstErr = err
		}
		if emitCanceled && req.item != nil {
			cp := proto.Clone(req.item).(*nodev1.Item)
			if p := cp.GetPrompt(); p != nil {
				p.State = nodev1.PromptState_PROMPT_STATE_CANCELED
			}
			canceled = append(canceled, cp)
		}
	}
	// The caller may be the session's goroutine, which is who takes the events.
	if len(canceled) > 0 {
		c.goEmit(func() {
			for _, it := range canceled {
				c.emitItem(it)
			}
		})
	}
	return firstErr
}

// Interrupt cancels the turn; ACP has the client settle any open permission
// or elicitation requests as cancelled. Before the session is open there is
// no turn to cancel, so it aborts this session's handshake (and ends the
// process only if exclusive).
func (c *conn) Interrupt() error {
	if !c.opened() {
		c.cancel()
		return nil
	}
	replyErr := c.cancelAllPending(true)
	notifyErr := c.peer.Notify("session/cancel", sessionParams{SessionID: c.sessionID})
	return errors.Join(replyErr, notifyErr)
}

func (c *conn) Apply(s driver.Settings) <-chan error {
	done := make(chan error, 1)
	c.goEmit(func() {
		<-c.ready
		if c.readyErr != nil {
			done <- c.readyErr
			return
		}
		done <- c.apply(c.ctx, s)
	})
	return done
}

func (c *conn) Close() error {
	c.closeOnce.Do(func() {
		running := c.inPrompt.Load()
		close(c.closing)
		c.cancel()
		if c.opened() {
			_ = c.cancelAllPending(false)
			if running && c.sessionID != "" {
				_ = c.peer.Notify("session/cancel", sessionParams{SessionID: c.sessionID})
			}
			if c.hasSessionClose && c.sessionID != "" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				_, _ = c.peer.CallContext(ctx, "session/close", sessionParams{SessionID: c.sessionID})
				cancel()
			}
		}
		c.host.detach(c)
		c.startFinish(nil)
	})
	return nil
}

func (c *conn) Answer(prompt *nodev1.Item, option, text string) error {
	c.mu.Lock()
	req, ok := c.pending[prompt.Id]
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("prompt %s: %w", prompt.Id, driver.ErrPromptNotPending)
	}
	res, err := req.reply(prompt.GetPrompt(), option)
	if err != nil {
		return err
	}
	// Re-check under lock so a concurrent Interrupt() never causes a double JSON-RPC reply.
	var siblings []pendingRequest
	ruleKey, isSessionAllow := strings.CutPrefix(option, sessionAllowPrefix)
	c.mu.Lock()
	if _, stillPending := c.pending[prompt.Id]; !stillPending {
		c.mu.Unlock()
		return fmt.Errorf("prompt %s: %w", prompt.Id, driver.ErrPromptNotPending)
	}
	delete(c.pending, prompt.Id)
	if isSessionAllow && ruleKey != "" {
		for id, other := range c.pending {
			if other.ruleKey == ruleKey && other.allowOnceID != "" {
				delete(c.pending, id)
				siblings = append(siblings, other)
			}
		}
	}
	c.mu.Unlock()
	if err := c.reply(req.id, res); err != nil {
		return err
	}
	if len(siblings) > 0 {
		var settled []*nodev1.Item
		for _, sib := range siblings {
			_ = c.reply(sib.id, permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: sib.allowOnceID}})
			if sib.item != nil {
				cp := proto.Clone(sib.item).(*nodev1.Item)
				if p := cp.GetPrompt(); p != nil {
					p.State = nodev1.PromptState_PROMPT_STATE_ANSWERED
					p.AnswerOption = option
				}
				settled = append(settled, cp)
			}
		}
		if len(settled) > 0 {
			c.goEmit(func() {
				for _, it := range settled {
					c.emitItem(it)
				}
			})
		}
	}
	return nil
}

func (c *conn) reply(id json.RawMessage, value any) error {
	if c.host != nil {
		c.host.forgetRequest(id)
	}
	return c.peer.Reply(id, value)
}

func (c *conn) replyError(id json.RawMessage, code int, msg string) error {
	if c.host != nil {
		c.host.forgetRequest(id)
	}
	return c.peer.ReplyError(id, code, msg)
}

func (c *conn) emit(ev driver.Event) {
	select {
	case c.events <- ev:
	case <-c.closing:
	}
}

func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

// Request handles the agent asking the client: permissions and form
// elicitations (ask_question). The client advertises no file system or terminal.
func (c *conn) Request(id json.RawMessage, method string, params json.RawMessage) error {
	switch method {
	case "session/request_permission":
		return c.handlePermission(id, params)
	case "elicitation/create", "session/elicitation", "_session/elicitation":
		return c.handleElicitation(id, method, params)
	case "_x.ai/exit_plan_mode":
		// Grok Build in --permission-mode plan sends a reverse RPC when the model
		// calls exit_plan_mode (see real/grok/11-plan-exit-reject.jsonl L431-L502).
		// Returning approved=false, abandoned=false keeps plan mode active and lets
		// the turn end cleanly with stopReason=end_turn instead of hanging.
		return c.reply(id, map[string]bool{"approved": false, "abandoned": false})
	default:
		return c.replyError(id, rpc.MethodNotFound, "Trizano does not handle "+method)
	}
}

func (c *conn) handlePermission(id json.RawMessage, params json.RawMessage) error {
	var p permissionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return c.replyError(id, -32602, err.Error())
	}
	c.endStream()
	if strings.HasPrefix(p.ToolCall.ToolCallID, "interaction_") {
		return c.handleInteractionQuestion(id, &p)
	}
	call := c.updateTool(&p.ToolCall)
	if p.ToolCall.ToolCallID != "" {
		if toolIt, ok := c.tools[p.ToolCall.ToolCallID]; ok {
			c.emitItem(toolIt)
		}
	}

	var allowOnceID string
	var hasAllowAlways bool
	for _, o := range p.Options {
		kind := optionKind(o.Kind)
		if kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE && allowOnceID == "" {
			allowOnceID = o.OptionID
		}
		if kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS {
			hasAllowAlways = true
		}
	}

	// Auto-approve clean invocations of Trizano's own authenticated orchestration CLI
	// (nodes/delegate/thread) so multi-agent coordination never spams the user with
	// redundant approval dialogs when an agent invokes "$TRIZANO_CLI".
	if !c.spec.ReadOnly && allowOnceID != "" && c.cliPath != "" && call.Kind == nodev1.ToolKind_TOOL_KIND_SHELL {
		c.mu.Lock()
		mode := c.mode
		c.mu.Unlock()
		if mode != "plan" && mode != "read-only" {
			cmd := strings.TrimSpace(firstNonEmpty(call.GetShell().GetCommand(), call.Title))
			if _, ok := isTrizanoOrchInvocation(cmd, c.cliPath); ok {
				return c.reply(id, permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: allowOnceID}})
			}
		}
	}

	rule := sessionRuleForWithCLI(call, p.ToolCall.RawInput, c.cliPath)
	if allowOnceID != "" && rule.Key != "" {
		c.mu.Lock()
		alreadyAllowed := c.sessionAllows[rule.Key]
		c.mu.Unlock()
		if alreadyAllowed {
			return c.reply(id, permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: allowOnceID}})
		}
	}

	body := approvalBody(call)
	if warning := extractSecurityWarning(p.Options); warning != "" {
		if body != "" {
			body = "> **安全提示**：" + warning + "\n\n" + body
		} else {
			body = "> **安全提示**：" + warning
		}
	}

	prompt := &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    "允许" + approvalTitle(call, p.ToolCall.Content) + "？",
		ToolItem: p.ToolCall.ToolCallID,
		Body:     body,
	}
	syntheticInserted := false
	for _, o := range p.Options {
		kind := optionKind(o.Kind)
		prompt.Options = append(prompt.Options, &nodev1.PromptOption{
			Id:    o.OptionID,
			Label: optionLabel(o, kind),
			Kind:  kind,
		})
		if !hasAllowAlways && !syntheticInserted && kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE && rule.Key != "" {
			prompt.Options = append(prompt.Options, &nodev1.PromptOption{
				Id:    sessionAllowPrefix + rule.Key,
				Label: rule.Label,
				Kind:  nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS,
			})
			syntheticInserted = true
		}
	}
	it := &nodev1.Item{Id: c.permID(id), Body: &nodev1.Item_Prompt{Prompt: prompt}}
	c.mu.Lock()
	c.pending[it.Id] = pendingRequest{
		id:          id,
		toolCallID:  p.ToolCall.ToolCallID,
		ruleKey:     rule.Key,
		allowOnceID: allowOnceID,
		item:        it,
		reply: func(_ *nodev1.Prompt, option string) (any, error) {
			if ruleKey, ok := strings.CutPrefix(option, sessionAllowPrefix); ok {
				c.mu.Lock()
				c.sessionAllows[ruleKey] = true
				c.mu.Unlock()
				return permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: allowOnceID}}, nil
			}
			return permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: option}}, nil
		},
		cancel: func() any {
			return permissionResult{Outcome: permissionOutcome{Outcome: "cancelled"}}
		},
	}
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

// handleInteractionQuestion renders formless Antigravity interaction_ permission
// requests as interactive question cards.
func (c *conn) handleInteractionQuestion(id json.RawMessage, p *permissionParams) error {
	q := &nodev1.PromptQuestion{Question: firstNonEmpty(deref(p.ToolCall.Title), "请选择")}
	optionByLabel := make(map[string]string, len(p.Options))
	optionByID := make(map[string]bool, len(p.Options))
	for _, o := range p.Options {
		label := firstNonEmpty(o.Name, o.OptionID)
		q.Choices = append(q.Choices, &nodev1.PromptChoice{Label: label})
		if _, dup := optionByLabel[label]; !dup {
			optionByLabel[label] = o.OptionID
		}
		optionByID[o.OptionID] = true
	}
	prompt := &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_QUESTION,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    firstNonEmpty(c.agent.Title, "智能体") + " 想问你",
		ToolItem: p.ToolCall.ToolCallID,
		Options: []*nodev1.PromptOption{
			{Id: elicitation.OptionAllow, Label: "提交回答", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: elicitation.OptionDeny, Label: "不回答", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		},
		Questions: []*nodev1.PromptQuestion{q},
	}
	it := &nodev1.Item{Id: c.permID(id), Body: &nodev1.Item_Prompt{Prompt: prompt}}
	c.mu.Lock()
	c.pending[it.Id] = pendingRequest{
		id:   id,
		item: it,
		reply: func(answered *nodev1.Prompt, option string) (any, error) {
			if option != elicitation.OptionAllow {
				return permissionResult{Outcome: permissionOutcome{Outcome: "cancelled"}}, nil
			}
			ans := answered.Questions[0].Answer
			if len(ans) != 1 {
				return nil, errors.New("请选择一个选项")
			}
			oid, ok := optionByLabel[ans[0]]
			if !ok && optionByID[ans[0]] {
				oid, ok = ans[0], true
			}
			if !ok {
				return nil, errors.New("这个问题只能从给出的选项中选择")
			}
			return permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: oid}}, nil
		},
		cancel: func() any {
			return permissionResult{Outcome: permissionOutcome{Outcome: "cancelled"}}
		},
	}
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

func (c *conn) handleElicitation(id json.RawMessage, method string, params json.RawMessage) error {
	form, err := elicitation.Parse(params, firstNonEmpty(c.agent.Title, "智能体")+" 想问你")
	if err != nil {
		return c.replyError(id, -32602, err.Error())
	}
	c.endStream()
	wrap := func(res elicitation.Result) any {
		if method == "session/elicitation" || method == "_session/elicitation" {
			return legacyElicitationResult{Action: res}
		}
		return res
	}
	it := &nodev1.Item{Id: c.elicitID(id), Body: &nodev1.Item_Prompt{Prompt: form.Prompt}}
	c.mu.Lock()
	c.pending[it.Id] = pendingRequest{
		id:   id,
		item: it,
		reply: func(answered *nodev1.Prompt, option string) (any, error) {
			res, err := form.Reply(answered, option)
			if err != nil {
				return nil, err
			}
			return wrap(res), nil
		},
		cancel: func() any { return wrap(elicitation.Cancel()) },
	}
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Notification handles session/update and $/cancel_request. Decode errors are
// logged and skipped so unexpected agent payloads never kill a live session.
func (c *conn) Notification(method string, params json.RawMessage) error {
	if method == "$/cancel_request" {
		var n cancelRequestNotification
		if json.Unmarshal(params, &n) == nil && len(n.RequestID) > 0 {
			c.cancelRequestByID(n.RequestID)
		}
		return nil
	}
	// Grok Build ends autonomous background-task turns via a top-level
	// _x.ai/session_notification with sessionUpdate == "turn_completed"
	// (see real/grok/07-autonomous-turn.jsonl L1548).
	if method == "_x.ai/session_notification" {
		var n sessionNotification
		var kind updateKind
		if json.Unmarshal(params, &n) == nil && json.Unmarshal(n.Update, &kind) == nil &&
			kind.SessionUpdate == "turn_completed" && !c.inPrompt.Load() {
			c.endStream()
			c.pruneTools()
		}
		return nil
	}
	if method != "session/update" {
		return nil
	}
	var n sessionNotification
	if err := json.Unmarshal(params, &n); err != nil {
		slog.Debug("acp ignoring malformed session/update", "err", err)
		return nil
	}
	c.mu.Lock()
	sid := c.sessionID
	c.mu.Unlock()
	if n.SessionID != "" && sid != "" && n.SessionID != sid {
		if parentToolID := c.resolveChildSessionParent(n.SessionID, n.Update); parentToolID != "" {
			c.handleChildSessionUpdate(n.SessionID, parentToolID, n.Update)
		}
		return nil
	}
	var kind updateKind
	if err := json.Unmarshal(n.Update, &kind); err != nil {
		slog.Debug("acp ignoring malformed update kind", "err", err)
		return nil
	}
	if c.loading.Load() {
		switch kind.SessionUpdate {
		case "available_commands_update", "config_option_update", "current_mode_update", "usage_update":
		default:
			return nil
		}
	}
	switch kind.SessionUpdate {
	case "agent_message_chunk", "agent_thought_chunk":
		var chunk contentChunk
		if err := json.Unmarshal(n.Update, &chunk); err != nil {
			slog.Debug("acp ignoring malformed content chunk", "err", err)
			return nil
		}
		if chunk.Content.Type == "text" && chunk.Content.Text != "" {
			c.appendStream(strings.TrimSuffix(strings.TrimPrefix(kind.SessionUpdate, "agent_"), "_chunk"), chunk.MessageID, chunk.Content.Text)
		}
	case "user_message_chunk":
		// A live session holds what the user said already.
		if !c.replay {
			return nil
		}
		var chunk contentChunk
		if err := json.Unmarshal(n.Update, &chunk); err != nil {
			slog.Debug("acp ignoring malformed content chunk", "err", err)
			return nil
		}
		if chunk.Content.Type == "text" && chunk.Content.Text != "" {
			// Each message of the user opens a turn, which has a plan of its own.
			c.planID.Store(nil)
			c.appendStream("user", chunk.MessageID, chunk.Content.Text)
		}
	case "tool_call", "tool_call_update":
		var u toolCallUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			slog.Debug("acp ignoring malformed tool_call", "err", err)
			return nil
		}
		c.endStream()
		call := c.updateTool(&u)
		// agy keeps its plan with its own update_steps tool, which sends the whole list.
		if c.agent.ID == "antigravity" && call.Name == "update_steps" {
			if call.Input != nil {
				c.emitItem(stepsItem(c.turnPlanID(), call.Input))
			}
			return nil
		}
		c.emitItem(c.tools[u.ToolCallID])
		if call.Status == nodev1.ToolStatus_TOOL_STATUS_COMPLETED ||
			call.Status == nodev1.ToolStatus_TOOL_STATUS_FAILED ||
			call.Status == nodev1.ToolStatus_TOOL_STATUS_CANCELED {
			c.settlePendingForTool(u.ToolCallID, call.Status)
		}
	case "plan":
		var u planUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			slog.Debug("acp ignoring malformed plan", "err", err)
			return nil
		}
		c.endStream()
		c.emitItem(planItem(c.turnPlanID(), &u))
	case "current_mode_update":
		var u modeUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil || u.CurrentModeID == "" {
			return nil
		}
		if c.launchMode != "" {
			return nil
		}
		c.mu.Lock()
		c.mode = u.CurrentModeID
		c.mu.Unlock()
		c.emit(driver.Selection{Mode: u.CurrentModeID})
	case "config_option_update":
		var u configOptionUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return nil
		}
		c.updateConfig(u.ConfigOptions, nil, nil)
	case "available_commands_update":
		var u commandsUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return nil
		}
		c.emit(driver.Commands{List: slashCommands(&u)})
	case "usage_update":
		var u usageUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return nil
		}
		if u.Cost != nil && strings.EqualFold(u.Cost.Currency, "USD") {
			c.mu.Lock()
			c.cost = u.Cost.Amount
			c.costInitialized = true
			c.mu.Unlock()
		}
		if u.Size > 0 {
			c.emit(driver.Context{UsedTokens: u.Used, WindowTokens: u.Size})
		}
		// Kimi Code ends autonomous background-task turns with a usage_update
		// while no session/prompt is in flight (see real/kimi/07-autonomous-turn.jsonl L69).
		if !c.inPrompt.Load() {
			c.endStream()
			c.pruneTools()
		}
	case "notice":
		var u noticeUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			slog.Debug("acp ignoring malformed notice", "err", err)
			return nil
		}
		text := strings.TrimSpace(u.Title)
		if desc := strings.TrimSpace(u.Description); desc != "" {
			if text != "" {
				text += " — " + desc
			} else {
				text = desc
			}
		}
		if text != "" {
			c.emitItem(notice(noticeLevel(u.Severity), text))
		}
	}
	return nil
}

func (c *conn) cancelRequestByID(reqID json.RawMessage) {
	var item *nodev1.Item
	c.mu.Lock()
	for _, id := range []string{c.permID(reqID), c.elicitID(reqID)} {
		if req, ok := c.pending[id]; ok {
			delete(c.pending, id)
			item = req.item
			break
		}
	}
	c.mu.Unlock()
	if item != nil {
		cp := proto.Clone(item).(*nodev1.Item)
		if p := cp.GetPrompt(); p != nil {
			p.State = nodev1.PromptState_PROMPT_STATE_CANCELED
		}
		c.emitItem(cp)
	}
}

// settlePendingForTool retires any still-pending prompt bound to toolCallID once
// the agent reports the tool reached a terminal status (e.g. auto-approved or
// cancelled internally without a separate $/cancel_request), so already-resolved
// commands never stay stuck on the UI asking the user to approve them.
func (c *conn) settlePendingForTool(toolCallID string, status nodev1.ToolStatus) {
	if toolCallID == "" {
		return
	}
	var settled []*nodev1.Item
	var forgotten []json.RawMessage
	c.mu.Lock()
	for id, req := range c.pending {
		if req.toolCallID != toolCallID {
			continue
		}
		delete(c.pending, id)
		forgotten = append(forgotten, req.id)
		if req.item == nil {
			continue
		}
		cp := proto.Clone(req.item).(*nodev1.Item)
		if p := cp.GetPrompt(); p != nil {
			if status == nodev1.ToolStatus_TOOL_STATUS_COMPLETED &&
				p.Kind == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL &&
				req.allowOnceID != "" {
				p.State = nodev1.PromptState_PROMPT_STATE_ANSWERED
				p.AnswerOption = req.allowOnceID
			} else {
				p.State = nodev1.PromptState_PROMPT_STATE_CANCELED
			}
		}
		settled = append(settled, cp)
	}
	c.mu.Unlock()
	if c.host != nil {
		for _, rid := range forgotten {
			c.host.forgetRequest(rid)
		}
	}
	for _, it := range settled {
		c.emitItem(it)
	}
}

// slashCommands maps the commands an agent offers; a client calls one by
// sending "/name args" as the prompt.
func slashCommands(u *commandsUpdate) []*nodev1.SlashCommand {
	list := make([]*nodev1.SlashCommand, 0, len(u.AvailableCommands))
	for _, ac := range u.AvailableCommands {
		cmd := &nodev1.SlashCommand{Name: ac.Name, Description: ac.Description}
		if ac.Input != nil {
			cmd.ArgumentHint = ac.Input.Hint
		}
		list = append(list, cmd)
	}
	return list
}

// appendStream adds a chunk to the open text or thought item, opening a new
// one when the kind or the message changes. The stream is shared with the
// goroutine that ends turns, so it changes under c.mu; events go out after
// the lock is released, since the session may be waiting on it.
func (c *conn) appendStream(kind, messageID, text string) {
	var events []driver.Event
	c.mu.Lock()
	s := c.stream
	if s == nil || s.kind != kind || (messageID != "" && messageID != s.messageID) {
		if s != nil {
			events = append(events, driver.Upsert{Item: streamItem(s, false)})
		}
		s = &stream{id: c.newItemID("acp"), kind: kind, messageID: messageID}
		c.stream = s
		events = append(events, driver.Upsert{Item: streamItem(s, true)})
	}
	s.text.WriteString(text)
	c.mu.Unlock()
	for _, ev := range append(events, driver.Delta{Item: s.id, Text: text}) {
		c.emit(ev)
	}
}

// endStream finishes the open text or thought item, if any.
func (c *conn) endStream() {
	c.mu.Lock()
	s := c.stream
	c.stream = nil
	var final *nodev1.Item
	if s != nil {
		final = streamItem(s, false)
	}
	c.mu.Unlock()
	if final != nil {
		c.emit(driver.Upsert{Item: final})
	}
}

func streamItem(s *stream, streaming bool) *nodev1.Item {
	switch s.kind {
	case "thought":
		return &nodev1.Item{Id: s.id, Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: s.text.String(), Streaming: streaming}}}
	case "user":
		return &nodev1.Item{Id: s.id, Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: s.text.String()}}}
	}
	return &nodev1.Item{Id: s.id, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: s.text.String(), Streaming: streaming}}}
}

// newItemID names an item the agent does not name. The items of a replayed
// conversation are named by their place in it, so that reading it again
// names them the same.
func (c *conn) newItemID(prefix string) string {
	if c.replay {
		return prefix + "-r" + strconv.FormatInt(c.replayed.Add(1), 10)
	}
	return prefix + "-" + ids.New()
}

// updateTool merges a tool call or an update of one into the tool's item.
func (c *conn) updateTool(u *toolCallUpdate) *nodev1.ToolCall {
	it, ok := c.tools[u.ToolCallID]
	if !ok {
		it = &nodev1.Item{Id: u.ToolCallID, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Kind:   nodev1.ToolKind_TOOL_KIND_OTHER,
			Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		}}}
		c.tools[u.ToolCallID] = it
	}
	call := it.GetTool()
	if u.Kind != nil {
		call.Kind = toolKind(*u.Kind)
		if call.Name == "" {
			call.Name = *u.Kind
		}
	}
	if u.Name != nil && *u.Name != "" {
		call.Name = *u.Name
	}
	if u.Title != nil && *u.Title != "" {
		call.Title = *u.Title
	}
	if call.Title == "" && len(u.Locations) > 0 && u.Locations[0].Path != "" {
		call.Title = u.Locations[0].Path
	}
	if u.Status != nil {
		call.Status = toolStatus(*u.Status)
	}
	rawIn := u.RawInput
	if len(rawIn) == 0 || bytes.Equal(bytes.TrimSpace(rawIn), []byte("null")) {
		rawIn = u.Args
	}
	if len(rawIn) > 0 && !bytes.Equal(bytes.TrimSpace(rawIn), []byte("null")) {
		call.Input = structOf(rawIn)
		if call.Kind == nodev1.ToolKind_TOOL_KIND_SHELL {
			var in map[string]any
			if json.Unmarshal(rawIn, &in) == nil {
				cmd := firstPresent(in, "command", "CommandLine", "command_line", "commandLine")
				cwd, _ := firstPresent(in, "cwd", "Cwd", "WorkingDirectory", "working_dir").(string)
				desc, _ := firstPresent(in, "toolSummary", "tool_summary", "description").(string)
				sh := call.GetShell()
				if sh == nil {
					sh = &nodev1.ShellDetail{}
					call.Detail = &nodev1.ToolCall_Shell{Shell: sh}
				}
				sh.Command = commandText(cmd, call.Title)
				if cwd != "" {
					sh.Cwd = cwd
				}
				if desc != "" {
					call.Title = desc
				}
			}
		}
	}
	if u.Content != nil {
		applyContent(call, *u.Content)
	}
	if len(u.RawOutput) > 0 && !bytes.Equal(bytes.TrimSpace(u.RawOutput), []byte("null")) {
		applyRawOutput(call, u.RawOutput, u.Content != nil)
	}
	if it.ParentToolId == "" {
		c.applySubagentMeta(it, call, u)
	}
	return call
}

func firstPresent(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, isStr := v.(string); isStr && s == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func applyRawOutput(call *nodev1.ToolCall, raw json.RawMessage, hadContent bool) {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		if call.Kind == nodev1.ToolKind_TOOL_KIND_SHELL {
			if code, ok := extractExitCode(obj); ok {
				sh := call.GetShell()
				if sh == nil {
					sh = &nodev1.ShellDetail{Command: call.Title}
					call.Detail = &nodev1.ToolCall_Shell{Shell: sh}
				}
				sh.ExitCode = &code
			}
		}
		if !hadContent {
			if text := extractStructuredOutput(obj); text != "" {
				call.Output = text
				return
			}
		}
	}
	if !hadContent && call.Output == "" {
		call.Output = rawText(raw)
	}
}

func extractExitCode(obj map[string]any) (int32, bool) {
	for _, k := range []string{"exitCode", "exit_code", "exit"} {
		if n, ok := asInt32(obj[k]); ok {
			return n, true
		}
	}
	if meta, ok := obj["metadata"].(map[string]any); ok {
		for _, k := range []string{"exit", "exitCode", "exit_code"} {
			if n, ok := asInt32(meta[k]); ok {
				return n, true
			}
		}
	}
	return 0, false
}

func extractStructuredOutput(obj map[string]any) string {
	for _, k := range []string{"combinedOutput", "combined_output", "output", "stdout"} {
		if s, ok := obj[k].(string); ok && s != "" {
			return s
		}
	}
	if meta, ok := obj["metadata"].(map[string]any); ok {
		if s, ok := meta["output"].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func asInt32(v any) (int32, bool) {
	switch n := v.(type) {
	case float64:
		return int32(n), true
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 32)
		if err == nil {
			return int32(i), true
		}
	}
	return 0, false
}

// applyContent merges the call's output and file changes with content.
func applyContent(call *nodev1.ToolCall, content []toolContent) {
	var out []string
	var changes []*nodev1.FileChange
	for _, tc := range content {
		switch tc.Type {
		case "content":
			if tc.Content != nil && tc.Content.Type == "text" {
				out = append(out, tc.Content.Text)
			}
		case "diff":
			change := &nodev1.FileChange{Path: tc.Path, Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE}
			old := ""
			if tc.OldText == nil {
				change.Kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
			} else {
				old = *tc.OldText
			}
			change.UnifiedDiff = diff.Unified(tc.Path, old, tc.NewText)
			changes = append(changes, change)
		}
	}
	if len(out) > 0 {
		call.Output = strings.Join(out, "\n")
	}
	if len(changes) > 0 {
		call.Detail = &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: changes}}
	}
}

func approvalBody(call *nodev1.ToolCall) string {
	if changes := call.GetFileChanges().GetChanges(); len(changes) > 0 {
		var b strings.Builder
		for _, ch := range changes {
			fmt.Fprintf(&b, "```diff\n%s```\n", ch.UnifiedDiff)
		}
		return b.String()
	}
	if cmd := call.GetShell().GetCommand(); cmd != "" {
		return fmt.Sprintf("```sh\n%s\n```", cmd)
	}
	if call.Input != nil {
		pretty, _ := json.MarshalIndent(call.Input.AsMap(), "", "  ")
		return fmt.Sprintf("```json\n%s\n```", pretty)
	}
	return ""
}

// turnPlanID names the plan item of the current turn, made on first use.
func (c *conn) turnPlanID() string {
	if c.planID.Load() == nil {
		fresh := c.newItemID("plan")
		c.planID.CompareAndSwap(nil, &fresh)
	}
	return *c.planID.Load()
}

func planItem(id string, u *planUpdate) *nodev1.Item {
	list := &nodev1.TodoList{}
	for _, e := range u.Entries {
		list.Todos = append(list.Todos, &nodev1.Todo{Text: e.Content, State: todoState(e.Status)})
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Todos{Todos: list}}
}

// stepsItem is the plan item for agy's update_steps input, {"steps":[{"title","status"}]}.
func stepsItem(id string, in *structpb.Struct) *nodev1.Item {
	list := &nodev1.TodoList{}
	for _, v := range in.Fields["steps"].GetListValue().GetValues() {
		step := v.GetStructValue().GetFields()
		list.Todos = append(list.Todos, &nodev1.Todo{Text: step["title"].GetStringValue(), State: todoState(step["status"].GetStringValue())})
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Todos{Todos: list}}
}

// todoState reads ACP's plan statuses and agy's update_steps ones, which end in "done".
func todoState(status string) nodev1.TodoState {
	switch status {
	case "in_progress":
		return nodev1.TodoState_TODO_STATE_IN_PROGRESS
	case "completed", "done":
		return nodev1.TodoState_TODO_STATE_COMPLETED
	}
	return nodev1.TodoState_TODO_STATE_PENDING
}

func toolKind(kind string) nodev1.ToolKind {
	switch kind {
	case "execute":
		return nodev1.ToolKind_TOOL_KIND_SHELL
	case "read":
		return nodev1.ToolKind_TOOL_KIND_READ
	case "edit", "delete", "move":
		return nodev1.ToolKind_TOOL_KIND_EDIT
	case "search":
		return nodev1.ToolKind_TOOL_KIND_SEARCH
	case "fetch":
		return nodev1.ToolKind_TOOL_KIND_FETCH
	default:
		return nodev1.ToolKind_TOOL_KIND_OTHER
	}
}

func toolStatus(status string) nodev1.ToolStatus {
	switch status {
	case "completed":
		return nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	case "failed":
		return nodev1.ToolStatus_TOOL_STATUS_FAILED
	case "cancelled", "canceled":
		return nodev1.ToolStatus_TOOL_STATUS_CANCELED
	default:
		return nodev1.ToolStatus_TOOL_STATUS_RUNNING
	}
}

func optionKind(kind string) nodev1.PromptOptionKind {
	switch kind {
	case "allow_once":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE
	case "allow_always", "allow_session", "allow_for_session":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS
	case "reject_once", "reject_always":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY
	default:
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_CHOICE
	}
}

// commandText renders a shell command given as a string or an argv list.
func commandText(cmd any, fallback string) string {
	switch v := cmd.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, len(v))
		for i, p := range v {
			parts[i] = fmt.Sprint(p)
		}
		return strings.Join(parts, " ")
	default:
		return fallback
	}
}

// rawText shows a raw tool output: strings as they are, anything else as JSON.
func rawText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func structOf(raw json.RawMessage) *structpb.Struct {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func approvalTitle(call *nodev1.ToolCall, content *[]toolContent) string {
	title := firstNonEmpty(call.Title, call.Name)
	if content != nil && (title == "" || !strings.ContainsRune(title, ' ')) {
		// Kimi Code puts only the bare tool name in toolCall.title and the
		// concrete action in a "Requesting approval to ..." text block
		// (see real/kimi/02-tools-approval.jsonl L139, L182).
		for _, tc := range *content {
			if tc.Type == "content" && tc.Content != nil && tc.Content.Type == "text" {
				if action, ok := strings.CutPrefix(strings.TrimSpace(tc.Content.Text), "Requesting approval to "); ok && action != "" {
					return action
				}
			}
		}
	}
	return firstNonEmpty(title, "这个操作")
}

func noticeLevel(severity string) nodev1.NoticeLevel {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "error":
		return nodev1.NoticeLevel_NOTICE_LEVEL_ERROR
	case "warning":
		return nodev1.NoticeLevel_NOTICE_LEVEL_WARNING
	default:
		return nodev1.NoticeLevel_NOTICE_LEVEL_INFO
	}
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}
