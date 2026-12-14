# Agent Drivers

> 🌐 **English** · [简体中文](Agent-Drivers-zh.md)

This page documents the Node-side agent driver layer in Trizano: the required and optional `driver.Driver` / `driver.Conn` interfaces, the four built-in driver implementations, live capability and rate-limit probing, native session discovery and import, idle reclamation, event normalization, custom ACP agents, and how to integrate a new built-in ACP-compatible agent. It is aimed at contributors and advanced users customizing agent integrations.

## Overall Architecture

For each Session, the Node runs a dedicated actor goroutine (`server/node/session/session.go`) decoupled from specific agent CLIs via `driver.Driver` and `driver.Conn`. Each driver normalizes protocol-specific output into unified timeline items so clients do not need to know which underlying CLI produced them.

```mermaid
flowchart LR
    S["session.Session (actor)"] -->|"Agent / Probe / Start"| D["driver.Driver"]
    S -->|"Send / Interrupt / Answer / Apply"| C["driver.Conn"]
    C -->|"driver.Event (Upsert / Delta / ...)"| S
    D --> CL["claude (stream-json + control_request)"]
    D --> CX["codex (app-server JSON-RPC)"]
    D --> PI["pi (pi --mode rpc JSONL)"]
    D --> AC["acp (ACP v1 JSON-RPC 2.0)"]
    CX -.shared.-> RPC["driver/rpc"]
    AC -.shared.-> RPC
    D -->|"Interactive()"| T["TerminalService (PTY / tmux / ConPTY)"]
```

For the Node daemon and Session actor lifecycle, see [Node Internals](Node-Internals.md). For the unified display model and cross-client synchronization, see [Architecture](Architecture.md) and [Event Sync](Event-Sync.md).

## Core Interfaces and Optional Extensions

The driver contract lives in `server/node/driver/driver.go`. It consists of two required interfaces—`Driver` (static discovery and process launch) and `Conn` (a single running Session connection)—plus nine optional capability interfaces that the Session layer activates via type assertions.

### Required Interfaces

- **`driver.Driver`**:
  - `Agent(ctx) *nodev1.Agent`: Lightweight check for the binary path and version (or an unavailability reason); invoked on every refresh.
  - `Probe(ctx) (*nodev1.Agent, error)`: Queries models, options, permission modes, defaults, and slash commands from the CLI without starting a conversation Turn. Results are cached by the manager per CLI version.
  - `Start(ctx, spec Spec) (Conn, error)`: Starts or attaches to an agent subprocess. `Spec` carries the working directory (`Cwd`), resume handle (`Resume`), native fork flag (`Fork`), truncation anchor (`ResumeAt`), read-only flag (`ReadOnly`), settings (`Settings`: model, mode, Plan, and custom options), process-level environment variables (`Env`), per-session identity variables (`SessionEnv`), process-sharing pool key (`Pool`), per-session wrapper script path (`SessionCLI`), and persisted session-level allow rules (`SessionAllows`).
  - `Interactive() []string`: Declares the command line used to launch the agent's native interactive TUI.
- **`driver.Conn`**:
  - `Events() <-chan Event` and `Err() error`: Streams normalized events; closes the channel when the process exits, with `Err()` returning the exit cause.
  - `Send(in Input) error`: Starts a new Turn. `Input` accepts text and attachments (images are inlined as base64 within each driver's byte and MIME limits; other files are appended to the prompt as paths).
  - `Interrupt() error`: Cancels the currently running Turn.
  - `Answer(prompt, option, text) error`: Responds to an Approval, question, or plan card; returns `ErrPromptNotPending` if the prompt is no longer active in the driver.
  - `Apply(s Settings) <-chan error`: Applies model, mode, Plan, or option changes live. If a setting can only take effect by restarting the process (such as toggling Claude extended thinking or Antigravity skip-permissions mode), it returns `driver.ErrRestart`, and the Session layer restarts and resumes via the native handle automatically.
  - `Resumable() bool`: Reports whether closing this connection and starting a new one with the session's native handle resumes without losing context.
  - `Close() error`: Closes the session connection (stopping the subprocess if dedicated, or closing only this session on a shared process).

### Optional Extension Interfaces

All optional interfaces are defined in `server/node/driver/driver.go` and implemented selectively according to each protocol's capabilities:

| Interface | Implemented On | Methods | Purpose | Implementations |
|---|---|---|---|---|
| `Importer` | `Driver` | `Conversations(ctx, cwd)`, `Read(ctx, cwd, handle)` | List and replay historical conversations managed by the agent itself | `acp`, `pi` |
| `RateLimitReader` | `Driver` | `ReadRateLimits(ctx)` | Actively query subscription rate-limit windows for the current account | `claude`, `codex`, `acp` (Antigravity only) |
| `Truncator` | `Driver` | `ResumePoint(cwd, handle, id)` | Locate the native resume anchor before a dropped Turn for in-place truncation | `claude` |
| `Sharer` | `Driver` | `Shares()` | Declare whether the agent can host multiple Sessions in one shared process | `codex`, `acp` (Antigravity only) |
| `Tasks` | `Conn` | `StopTask(id)`, `TaskOutput(id)` | Stop a background task and read its trailing output | `claude`, `codex` |
| `Steerer` | `Conn` | `Steer(in Input)` | Inject a mid-turn instruction without interrupting the active Turn (may return `ErrSteerQueue` to fall back to queuing) | `claude`, `codex`, Discussion Room `Conn` |
| `WatchReceiver` | `Conn` | `DeliverWatch(callbacks)` | Consume watch callbacks while the Session is `RUNNING` without waiting for idle | Discussion Room `Conn` |
| `Forker` | `Conn` | `Fork(ctx) (string, error)` | Fork an active Session in place and return a new native handle | `codex` |
| `Rollbacker` | `Conn` | `Rollback(ctx, numTurns)` | Natively roll back the latest `numTurns` Turns (used for message editing and withdrawal) | `codex` |

Note: Claude forks via launch flags (`--resume <id> --fork-session`) and Pi forks via `--fork <path>` rather than `Forker`. For drivers that do not implement `Steerer`, steering interrupts the active Turn and re-sends immediately at the Session layer.

## Built-in Driver Implementations

The Node registers driver factories in `factories()` (`server/node/settings.go`): `claude`, `codex`, `pi`, every built-in ACP agent in `acp.Agents`, plus any user-defined ACP agents from `NodeSettings.custom_agents`. Executable paths for all drivers can be overridden in Node settings.

### `claude` (`server/node/driver/claude/`)

The Claude driver launches the `claude` CLI directly and communicates bidirectionally over stdio, using the stream-json and control protocol underlying the Claude Agent SDK:

- **Launch flags**: `claude -p --output-format stream-json --verbose --input-format stream-json --permission-prompt-tool=stdio --include-partial-messages --thinking-display summarized`, appending `--model`, `--effort`, `--settings '{"fastMode":...}'`, `--permission-mode`, `--thinking disabled`, and `--session-id` / `--resume` / `--fork-session` / `--resume-session-at` per `Spec`. Read-only Sessions additionally pass `--disallowedTools Edit,Write,NotebookEdit`. Outgoing user messages carry a deterministic UUID derived from the item ID so that after truncation `Truncator.ResumePoint` can locate the anchor and resume in place via `--resume-session-at`.
- **Control protocol**: Outgoing `control_request` frames cover `initialize`, `get_settings`, `set_model`, `set_permission_mode`, `apply_flag_settings`, `interrupt`, `stop_task`, and `get_usage`. Incoming `control_request` frames from the CLI cover tool Approvals (`can_use_tool`) and structured forms (`elicitation`), answered via `control_response`. Mid-turn steering sends a user message frame with `priority: "now"`.
- **Background subagent continuation**: When the primary `result` arrives while background subagents (`TASK_KIND_AGENT` with `background=true`) are still running, the driver holds off emitting `TurnEnded`. It finishes the Turn and accumulates usage only after subagent completions trigger `origin=task-notification` continuations and no background subagents remain active. Background shell tasks do not block Turn completion.
- **Root-user branch** (`server/node/driver/claude/catalog.go`): Claude Code refuses to skip permission checks when running as root by default. The driver checks `asRoot = os.Geteuid() == 0`; when running as root, `bypassPermissionsAvailable()` exposes `bypassPermissions` and passes `--allow-dangerously-skip-permissions` only if the process or Session environment sets `IS_SANDBOX=1` or a truthy `CLAUDE_CODE_BUBBLEWRAP` (`1`/`true`/`yes`/`on`), hiding the mode otherwise.

### `codex` (`server/node/driver/codex/`)

The Codex driver runs `codex app-server` and exchanges JSONL JSON-RPC messages (omitting the `"jsonrpc"` field) over stdio through the shared `server/node/driver/rpc` package:

- **Handshake and Turns**: Calls `initialize`, sends the `initialized` notification, reads `config/read`, and invokes `thread/start` or `thread/resume`. Messages use `turn/start`, steering uses `turn/steer`, cancellation uses `turn/interrupt`, live setting updates use `thread/settings/update`, fork uses `thread/fork`, and message editing/withdrawal uses `thread/revert`.
- In Plan mode, both `item/tool/requestUserInput` and assistant messages with `delivery: "async"` and `questions` appear as question cards. Codex can continue working while an async question is open. Submitting sends the answers via `turn/steer` to the Turn that asked. Skipping the question or ending that Turn dismisses the card.
- Speed choices come from the current provider's `serviceTiers`, filtered by Codex feature flags and managed requirements. Older versions that omit this field use `additionalSpeedTiers`. Fast requests `priority` and Ultrafast requests `ultrafast`. The upstream service determines the actual processing speed.
- **Permission mode mapping** (`server/node/driver/codex/settings.go`): Exposes four modes: `read-only` (read-only sandbox, `untrusted`), `default` (`workspace-write`, `on-request`), `auto` (`workspace-write` + `auto_review` reviewer), and `full-access` (`danger-full-access` with fine-grained approval policy while preserving MCP elicitation prompts).
- **Background tasks**: Only background shell commands declare `Task.stoppable = true` and support stopping and reading output through the `Tasks` interface.
- Each built-in Codex subagent has a card in the parent timeline. Open it to see steps and replies from the child thread. After the Turn ends, expand its work log to find the card. For cards missed by older Nodes, Trizano can recover the task brief and final reply from the local Codex transcript.
- **Process pooling** (`server/node/driver/codex/host.go`): Implements `driver.Sharer` (`Shares() = true`). When `spec.Pool` is set, conversations share a `codex app-server` host grouped by `(Pool, ReadOnly, sorted Env)`. Per-conversation identity (`TRIZANO_SESSION`, `TRIZANO_SESSION_TOKEN`) plus `TRIZANO_CLI`, `TRIZANO_SOCKET`, and `TRIZANO_NODE` are passed on `thread/start` and `thread/resume` via `config.shell_environment_policy.set` instead of the shared process environment. Codex sandboxing runs per conversation (write boundaries stay isolated per thread `cwd`). Closing a shared conversation interrupts any active turn (`turn/interrupt`) and calls `thread/unsubscribe`.

### `pi` (`server/node/driver/pi/`)

The Pi driver speaks Pi's native JSONL RPC protocol directly (`pi --mode rpc --no-themes`) instead of going through an ACP wrapper, so the user's `~/.pi/agent/` configuration, extensions, skills, and prompt templates remain untouched:

- **Installation and updates**: Install with `npm i -g @earendil-works/pi-coding-agent`. Pi has no forced auto-updater; short-lived probes pass `--no-session --offline` so probing never writes a session file or rotates OAuth tokens.
- **Permission modes**: Pi itself has no built-in permission modes, so Trizano exposes three modes on top of it:
  - `default` (`MODE_LEVEL_FULL_ACCESS`): launches Pi untouched with zero extension injection, respecting the user's own config and extensions.
  - `ask` (`MODE_LEVEL_ASK`): prompts before file edits and shell commands while letting read-only tools (`read`, `grep`, `find`, `ls`) proceed.
  - `read-only` (`MODE_LEVEL_READ_ONLY`): blocks `edit`/`write` outright and routes non-readonly tools (such as `bash`) through confirmation so Trizano's read-only policy can gate them.
- **Guard extension**: The bundled guard extension lives at `server/node/driver/pi/guard.js` and is materialized to `<root>/pi/trizano-guard.js` on Node startup (`ensurePiGuard`). It is attached via `-e` (with `TRIZANO_PI_MODE`) **only** in `ask` and `read-only` modes—never in `default` mode. Confirmations from the user's own Pi extensions continue to surface as normal prompts.
- **Resume, fork, and import**: Sessions resume via `--session <path>` and fork via `--fork <path>`. `driver/pi/import.go` implements `driver.Importer` by reading Pi's on-disk JSONL sessions directly without spawning a subprocess.

### `acp` (`server/node/driver/acp/`)

The ACP driver implements an Agent Client Protocol v1 client, sharing `server/node/driver/rpc` with `codex` (ACP includes `"jsonrpc": "2.0"`), to support any coding agent that speaks ACP.

Built-in registrations live in the declarative `Agents` slice in `server/node/driver/acp/acp.go`:

| Agent ID | Display Name | Install | Launch Command | Disabling Auto-Update / Key Env & Flags |
|---|---|---|---|---|
| `antigravity` | Antigravity | Antigravity CLI (`agy`) | `agy acp` | `AGY_CLI_DISABLE_AUTO_UPDATE=true`; passes `--add-dir` for `<root>/orch/` |
| `opencode` | OpenCode | OpenCode CLI (`opencode`) | `opencode acp` | `OPENCODE_CLIENT=acp`, `OPENCODE_ENABLE_QUESTION_TOOL=false` |
| `copilot` | GitHub Copilot | GitHub Copilot CLI (`copilot`) | `copilot --acp` | Scrubs `COPILOT_ALLOW_ALL` (`-COPILOT_ALLOW_ALL`) before launch |
| `kimi` | Kimi Code | `npm i -g @moonshot-ai/kimi-code` | `kimi acp` | `KIMI_CODE_NO_AUTO_UPDATE=1`; maps `plan`/`yolo`/`auto` mode levels |
| `grok` | Grok Build | `npm i -g @xai-official/grok` | `grok --no-auto-update agent stdio` | `--no-auto-update`; trailing `Subcommand: ["agent","stdio"]` lets `--permission-mode plan` and `--add-dir` sit before `agent`; `yolo` uses `SessionMeta: {"yoloMode": true}` |
| `omp` | oh-my-pi | GitHub Releases binary `omp` or `bun i -g @oh-my-pi/pi-coding-agent` | `omp acp` | No universal auto-update env var; sets `PI_NO_PTY=1`, `--add-dir`, and `--session-dir <probeDir>` during probes |
| `hermes` | Hermes Agent | Official installer or community npm wrapper `npm i -g hermes-agent` | `hermes acp` | No universal auto-update env var (npm bridge supports `HERMES_NPM_AUTO_SETUP=0`); `ask` and `workspace_session` map to `AUTO`, `session` to `FULL_ACCESS` |
| `zcode` | ZCode | Install the official ZCode desktop app and Node.js 22+, then run `npm i -g zcode-acp-server` to install the community bridge [william0wang/zcode-acp](https://github.com/william0wang/zcode-acp) | `zcode-acp-server server` | Bridge has no auto-updater; sets `ZCODE_ACP_REMOTE=0`, `ZCODE_ACP_RUNTIME=node`; `Interactive()` runs `zcode-acp` |

Key implementation details:

- **Declarative `acp.Agent` fields**: Agent-specific behavior is declared on `acp.Agent` (`Subcommand`, `InteractiveArgs`, `Env`/`ProbeEnv`, `ProbeSessionDirFlag`, `AddDirFlag`, `LaunchModes` with CLI `Args` or `SessionMeta`, `ModeLevels`, `AllowedImageTypes`, `InputTokensExcludeCache`, `Shares`, and `SessionOpenMeta`) rather than branching on agent IDs across the driver.
- **Opening and resuming Sessions**: After `initialize`, the driver prefers `session/resume` when advertised, then `session/load` (ignoring replayed `session/update` frames during load so already-persisted Node items are not duplicated), with a notice on failure. Hermes directs you to resume the original conversation in the terminal. Other ACP drivers start a new session via `session/new`.
- **Permissions, forms, and notices**: The client does not advertise filesystem or terminal proxy capabilities; agents use their own tools and emit `session/request_permission` (plus optional `elicitation` forms), mapped to `Prompt` cards. Pending requests are cancelled per protocol on Turn end or interruption. The driver also advertises `session.notices` to render `notice` updates and closes idle autonomous-turn streams (Kimi `usage_update`, Grok `_x.ai/session_notification` `turn_completed`).
- **Configuration negotiation**: Parses `configOptions` (matching `category` or `id` such as `model`, `mode`, `thought_level`, `thinking`, `model_config`, with fallback for legacy `models`/`modes`), dynamically updating available options via `driver.Catalog` and `driver.Selection`.
- **Read-only plan handling for Grok**: In `--permission-mode plan`, Grok emits a reverse `_x.ai/exit_plan_mode` RPC when the model finishes planning; the driver replies `{"approved": false, "abandoned": false}` so plan mode stays active and the Turn finishes cleanly without hanging.
- **Antigravity specifics**: Automatically passes `<root>/orch/` via `--add-dir` into the sandbox so the agent can invoke `"$TRIZANO_CLI"` directly, supports injecting orchestration guidance via `systemPrompt.append`, provides a `dangerously-skip-permissions` mode (returning `ErrRestart` when toggled so the Session restarts and resumes), and is currently the only built-in ACP agent with `Shares: true` (process pooling). When pooled, `<root>/orch/s/<session-id>/` is mounted via `additionalDirectories`, `systemPrompt.append` directs the agent to invoke the per-session wrapper script instead of `"$TRIZANO_CLI"` (and never read or print the wrapper script or token), and `conn.cliPath` adopts `spec.SessionCLI` for permission auto-approval. Note that Antigravity's sandbox is process-level, so Sessions sharing one `agy acp` process are not sandbox-isolated from each other.

### Agent Process Pooling (`acp/pool.go`, `codex/host.go`)

Because modern agent CLIs hold hundreds of megabytes of resident memory per process, drivers implementing `driver.Sharer` can host multiple Sessions inside one process:

- **Scope setting (`NodeSettings.agent_pool_scope`)**: Configured per Node in Web/Desktop **Settings → Agents** (not available in Android):
  - `AGENT_POOL_SCOPE_NONE`: Dedicated process per Session.
  - `AGENT_POOL_SCOPE_REPO` (default): Sessions in the same Git repository (the main checkout and all linked worktrees, resolved via `git.CommonDir`) share a process; non-Git directories group by cleaned canonical path.
  - `AGENT_POOL_SCOPE_ALL`: All eligible Sessions on the Node share a process regardless of working directory.
- **Driver eligibility**: Currently enabled for **Antigravity** (`acp`) and **Codex** (`codex`). Claude Code and Pi protocols do not support multiple Sessions per process. Other built-in ACP agents and custom ACP agents default to `Shares = false` (not yet concurrency-verified).
- **Host grouping and routing**: Sessions share a host when agent, ACP launch mode, `ReadOnly`, pool key (`Spec.Pool`), and process-level environment all match. Pooled hosts run with the `orch/` directory (`filepath.Dir(TRIZANO_SOCKET)`) as working directory (falling back to `os.TempDir()` for ACP and `spec.Cwd` for Codex when `TRIZANO_SOCKET` is absent). Each host runs a single stdout reader goroutine that routes notifications and server requests by `sessionId` (ACP) or `threadId` (Codex) into each Session's own unbounded FIFO queue so a slow consumer never blocks sibling Sessions; cancel/resolved notifications lacking a session/thread ID (`$/cancel_request`, `serverRequest/resolved`) are routed by tracked `requestId`.
- **Lifecycle and session cap**: Closing a pooled Session tears down only that Session (ACP sends `session/cancel` if a turn is active followed by `session/close`; Codex sends `turn/interrupt` if active followed by `thread/unsubscribe`). Because neither agent releases memory when sessions close, a host waits `pooledIdleGrace = 30s` after its last Session leaves before exiting, and retires once it has served `maxPooledSessions = 16` cumulative Sessions (accepting no new Sessions and exiting immediately when its last Session leaves). If the host process exits unexpectedly, every attached Session receives the exit event.
- **Measured memory impact (Linux, real messages)**:
  - `agy` 1.5.25: ~340 MB per dedicated process vs. **308 MB** RSS for 4 sessions that ran messages in 1 shared process.
  - `codex` 0.172.0: **269 MB** PSS for 4 sessions sharing 1 `codex app-server` process vs. **473–720 MB** PSS across 4 separate processes (473 MB for 4 empty processes; ~620–720 MB once all 4 run messages).

### Shared JSON-RPC Layer (`server/node/driver/rpc/rpc.go`)

`rpc.Peer` implements newline-delimited bidirectional JSON-RPC: it correlates requests and responses via an atomically incremented ID, dispatches peer-initiated requests and notifications to `rpc.Handler`, and wakes pending calls immediately on subprocess exit or context cancellation (returning `rpc.ErrExited` or `ctx.Err()`). Non-JSON stdout noise occasionally printed by CLIs or late responses are logged at debug level and skipped by `Dispatch` without terminating a live Session.

## Capability Probing and Rate-Limit Queries

Model lists, reasoning effort levels, Fast/service tiers, permission modes, and slash commands are always probed live from the CLI—never hardcoded in the Node or clients.

### Capability Probing (`probe.go` per driver)

The Node manager (`server/node/session/manager.go`) calls each driver's `Probe(ctx)` asynchronously at startup and on refresh, caching catalogs per CLI version for up to `catalogMaxAge = 1h`. Empty catalogs and those with warnings become eligible for another probe after one minute. On manual refresh, `ListAgents` returns cached entries with each agent's `catalog_refreshing` status. `AgentsChanged` delivers results as each probe finishes. Default probe timeouts are 20s for `claude`, 15s for `codex`, and 45s for `acp`.

- **Claude** (`server/node/driver/claude/probe.go`): Starts an ephemeral, non-persistent process in a temporary directory (`--no-session-persistence --strict-mcp-config --settings '{"disableAllHooks":true}' --permission-mode default`) and sends `initialize` and `get_settings` concurrently to extract models, effort levels, Fast, Ultracode, extended thinking toggle, and slash commands.
- **Codex** (`server/node/driver/codex/probe.go`): Starts a short-lived `codex app-server` and calls `model/list` (paginated), `config/read`, `account/read`, and optional `collaborationMode/list` and skills endpoints to map `reasoningEffort`, `serviceTier`, Plan mode support, and sign-in warnings.
- **Pi** (`server/node/driver/pi/probe.go`): Starts a short-lived offline RPC process (`pi --mode rpc --no-themes --no-session --offline`) in a temporary directory and queries `get_state`, `get_available_models`, and `get_commands` while keeping the user's extensions, skills, and prompts intact.
- **ACP** (`server/node/driver/acp/probe.go`): Launches the CLI in a persistent probe directory, calling `initialize` and `session/new` (error code `-32000` reports a sign-in warning). When a `model` config option exists, it iterates through models within a 30s `learnBudget` to discover per-model options, restores the default model, and cleans up with `session/delete` or `session/close`.

### Rate-Limit Queries

Drivers can optionally implement `driver.RateLimitReader`. A single-owner Node goroutine (`rateLimits` in `server/node/rate_limits.go`) maintains snapshots:

- **Claude** (`server/node/driver/claude/rate_limits.go`): Reuses `probeControl` to send `initialize` + `get_usage`, fetching 5-hour, 7-day, per-model quotas, and monthly extra usage; live Sessions passively merge `rate_limit_event` frames.
- **Codex** (`server/node/driver/codex/rate_limits.go`): Spawns a short-lived `codex app-server` to call `account/read` + `account/rateLimits/read`; API-key accounts are marked `USAGE_BILLED`; live Sessions passively update from `account/rateLimits/updated`.
- **Antigravity** (`server/node/driver/acp/rate_limits.go`): Runs `agy usage --json` (available since agy 1.5.24). Each model group (such as Gemini, or Claude and GPT) has a 5-hour and a weekly window, labelled "group · duration". `agy usage` does not report the account email, so the Node reads it from agy's stored sign-in (`id_token_email`): the macOS keychain item `gemini`/`antigravity` through `/usr/bin/security`, the Windows Credential Manager target `gemini:antigravity`, else `~/.gemini/antigravity-cli/antigravity-oauth-token`. Clients then merge one account across Nodes; when no email can be read they keep it apart per Node. Only antigravity gets a wrapping driver type that implements the interface; other ACP agents do not read rate limits.
- **Refresh policy**: Updated only on Node startup, Turn end, passive events, or explicit `UsageService.GetRateLimits(refresh=true)` calls—never via background polling. Each read times out after 20s; failures preserve the previous window and mark status as `ERROR`.

## Native TUI (`Interactive()`)

Opening an agent's native terminal UI is not a separate driver—it reuses the Node terminal service (`TerminalService.CreateTerminal`). The Session manager calls `driver.Interactive()` to get the command (such as `["claude"]`, `["codex"]`, `["pi"]`, `["agy"]`, `["opencode"]`, `["copilot"]`, `["kimi"]`, `["grok"]`, `["omp"]`, `["hermes"]`, or `["zcode-acp"]`) and launches the native TUI in a Workspace PTY. It shares the 256 KiB scrollback snapshot, WebSocket bridge, and Unix `tmux` persistence with regular shell terminals. See [Node Internals](Node-Internals.md) and [Daily Use](Daily-Use.md).

## Native Session Discovery and Import

Trizano can import historical conversations started outside the Trizano UI on the Node host into regular, resumable Trizano Sessions (`server/node/session/discover.go`):

- **Discovery (`DiscoverNativeSessions`)**:
  - **Claude Code, Codex, and Pi**: Scans on-disk transcripts read-only (`~/.claude/projects/*/*.jsonl`, `~/.codex/sessions/**`, and Pi's `~/.pi/agent/sessions/**` via `driver/pi/import.go`) matching the normalized Workspace path without spawning any subprocess. Files modified within the last 3 seconds are flagged as active.
  - **ACP agents**: Calls `Conversations(ctx, cwd)` in parallel on enabled drivers implementing `driver.Importer`, listing via `session/list` and filtering by Workspace path in the Session layer. Agents that do not advertise `list` + `loadSession` or are not signed in return no entries.
- **Import and incremental refresh (`ImportNativeSession`)**:
  - On first import, Claude/Codex transcripts are parsed locally while ACP invokes `driver.Importer.Read` (`session/load`), passing through the same event normalization pipeline to produce historical `Item`s. The Node creates a regular `IDLE` Session bound to `native_handle`; sending a new message resumes the conversation natively.
  - If the native Session was already imported and `refresh=true` is requested, the Node requires the Session not to be running, re-reads native history, appends only items missing from `sess.index`, increments `rev`, and broadcasts `ItemsChanged` for incremental sync.

## Idle Reclamation

To keep long-running Nodes from exhausting memory, process slots, or inotify watches across historical and delegated Sessions, `session.Session` (`server/node/session/session.go`) enforces two idle timers:

- **Timeline memory eviction (`timelineIdle = 2m`)**: At startup, the Node loads only Session metadata; timelines load on demand from SQLite. A Session with no live agent process evicts its in-memory timeline after 2 minutes without access (lightweight operations like listing, pinning, archiving, snapshots, `GetItemDetails`, and `SearchItems` use the `look()` path and do not wake the timeline).
- **Driver tool tables are pruned at Turn end**: To merge later updates into the same tool item, each driver keeps a table of full items by id (`c.tools` in `acp`, `claude`, and `pi`; `c.items` in `codex`). When a Turn ends, finished entries are dropped; only tools still running (a background command that spans Turns keeps receiving updates) and subagent parent tools (task kind, which background subagent steps attach to) stay. The `codex` table also holds text, reasoning, and approval prompts, so items still streaming and prompts still pending stay as well. A long-lived connection therefore no longer pins the full output of every tool call it has seen.
- **Agent process shutdown (`agentIdle = 10m` / `nonResumableAgentIdle = 30m` / `childAgentIdle = 30s`)**: When a Session is idle (not `RUNNING`, no running background tasks, no pending prompts, no queued messages or pending edits/steers, not watching other Sessions, and not participating in an active Discussion Room), a resumable connection (`handle != ""` and `Conn.Resumable()`) closes after 10 minutes of inactivity, a non-resumable connection stays alive for 30 minutes, and a delegated child Session closes after a 30-second grace window once its Turn ends and its watch callback is delivered to the parent. Closing the connection also puts the timeline to sleep; the next message respawns and resumes via `native_handle` while preserving Node-side `Spec.SessionAllows`.

## Event Normalization, Diffs, and Brief Tool Items

Drivers translate CLI output into `driver.Event`, and the Session actor normalizes, caps, abbreviates, batches, persists, and broadcasts them (`server/node/session/session.go`, `tool_output.go`):

1. **Driver event kinds**: `Upsert` (insert or replace an item), `Delta` (append streaming text to an item), `Handle` (persist native resume handle), `Catalog`/`Selection` (update available options and current selection), `Context` (context window usage), `TaskUpdate`, `Commands`, `RateLimits`, and `TurnEnded` (close the Turn with token, cost, and throughput totals).
2. **Unified diff generation (`server/node/driver/diff`)**: `diff.Unified(path, before, after)` strips matching prefix and suffix lines first (returning `""` when lines are identical), diffs the trimmed middle with Myers O(ND) capped at `myersMaxD = 1000` (bounding worst-case `int32` trace to ~4 MiB and falling back to replacing only the trimmed middle above the cap), and formats standard multi-hunk unified diffs with 3 lines of context and numeric hunk headers reflecting the input text's line numbers (file line numbers for whole-file agents like Antigravity and Codex add/delete; fragment line numbers for fragment-based agents like Claude).
3. **Tool item capping and input trimming (`capToolItem`)**: At the Session boundary, single-item output is capped at 256 KiB (32 KiB head + omitted marker + 224 KiB tail), `FileChange.additions` and `deletions` are computed from inline diffs, and `ToolCall.input` is cleared whenever an `EDIT` tool carries `file_changes` or a tool carries a non-empty `shell.command` (clients do not render raw `input` when structured diffs or commands are present).
4. **Brief tool items**: Terminal tool items whose output exceeds 2 KiB (`TOOL_KIND_TASK` exempt) are abbreviated to 1 KiB head (`output`) + 1 KiB tail (`output_tail`) with `output_total_bytes` set; `FileChange.unified_diff` values over 16 KiB are omitted with `diff_bytes` set. Running tools are never abbreviated. Awake memory and events hold only the brief form while full items live in SQLite `item_details` (see [Node Internals](Node-Internals.md) and [Event Sync](Event-Sync.md)).
5. **Unified `Item` model** (`proto/trizano/node/v1/item.proto`): Every item has a per-Session `id`, `turn`, timestamp, and optional `parent_tool_id` (nesting native subagent steps under their parent tool call). Its `body` covers `UserMessage`, `AssistantText`, `Reasoning` (the Node computes `duration` when reasoning finishes), `ToolCall` (`ShellDetail`, `FileChangesDetail`, `SubagentDetail`), `Prompt` (tool Approval, question, plan), `TodoList`, `Notice`, `TurnEnd`, and Discussion Room items.
6. **To-do sources**: Each Turn has at most one `TodoList`, updated in place as it changes. Claude edits its list one task at a time with `TaskCreate` / `TaskUpdate`; the Node does not show these as tool rows but, after each call returns, reads back the list the CLI stores in `<config dir>/tasks/<session id>/*.json` (config dir from `CLAUDE_CONFIG_DIR`, `~/.claude` by default) and shows it whole in id order, so the list is complete after `--resume` too. A subagent's `TodoWrite` never replaces the main Session's list. Codex lists come from `turn/plan/updated`, ACP agents' from standard `plan` updates, and Antigravity's own `update_steps` tool (which sends the whole list each time) becomes a to-do list as well.
7. **50 ms streaming batching**: `Delta` chunks are not broadcast character by character. They accumulate in memory for up to `streamWindow = 50ms` and flush as a single `ItemDelta` per item; any non-`Delta` event or incoming request flushes immediately so streaming deltas stay strictly ordered with `rev`.

## Custom ACP Agents (Settings)

Any ACP-compatible CLI can be added per Node in Web or Desktop **Settings → Agents** without modifying code. Saving writes the entry to `NodeSettings.custom_agents` and immediately probes models, modes, and slash commands over ACP:

- **ID**: Unique identifier using lowercase ASCII letters, digits, and hyphens (`[a-z0-9-]+`); cannot collide with built-in agent IDs and is also used for `#agent` delegation mentions.
- **Title**: Display name shown in clients.
- **Command**: Executable name on `PATH` or an absolute path.
- **Args**: Launch arguments, one per line (leave empty for none).
- **Env**: Extra environment variables in `KEY=VALUE` format, one per line.

Known limitations of custom ACP agents:

- **Permission level inference**: Custom agents have no agent-specific `ModeLevels` table; permission levels are inferred solely from generic mode ID conventions (`modeLevel()` in `server/node/driver/acp/config.go`).
- **Read-only Discussion Rooms**: Because custom mode IDs or CLI enforcement semantics may not be known, read-only isolation in Discussion Rooms cannot always be guaranteed. Whenever a read-only participant's resolved mode is neither `READ_ONLY` nor `ASK` (including `UNSPECIFIED`), the room still launches the participant and posts a `WARNING` notice on the room timeline.
- **Editing on Android**: The Android client can use custom ACP agents configured on a Node, but adding or editing them is only available in Web and Desktop Settings.
- **Process pooling**: Custom ACP agents default to `Shares = false` (one process per Session) because multi-session concurrency and sandbox isolation have not been verified for arbitrary CLIs.

## Adding a New Built-in ACP Agent

If a coding CLI implements standard ACP (JSON-RPC 2.0 over stdio) and warrants first-class support (custom mode levels, launch flags, or icons), integrating it usually takes only a small set of registrations:

1. **Register the ACP agent**: Append an `Agent` entry to `Agents` in `server/node/driver/acp/acp.go` (setting `ID`, `Title`, `Command`, `Args`, and optional declarative fields such as `Subcommand`, `InteractiveArgs`, `Env`, `ProbeEnv`, `ProbeSessionDirFlag`, `AddDirFlag`, `LaunchModes`, `ModeLevels`, and `InputTokensExcludeCache`). `factories()` in `server/node/settings.go` iterates over `acp.Agents` automatically, and `#agent` delegation IDs are derived from the registered drivers—no routing or protobuf changes are needed.
2. **Verify mode levels and usage accounting (if needed)**:
   - Set `Agent.ModeLevels` for any mode IDs whose real behavior differs from the generic defaults in `modeLevel()` (`server/node/driver/acp/config.go`), so Delegation and read-only Discussion Rooms pick the right mode.
   - Set `Agent.InputTokensExcludeCache: true` if the agent's `session/prompt` response reports `usage.inputTokens` excluding cached tokens and omits `totalTokens`.
3. **Add client brand icons (optional)**: Add an icon in `web/src/components/AgentIcon.tsx` (Web/Desktop) and `android/app/src/main/kotlin/top/onemolchuan/code/ui/AgentBrand.kt` (Android); otherwise clients fall back to a letter-badge icon hashed from the agent ID.
4. **Rebuild and verify**: Follow [Development](Development.md) to rebuild `trizano-h3` (including `bin/dist/*`) and test `Probe`, chat, Approvals, and native import.
