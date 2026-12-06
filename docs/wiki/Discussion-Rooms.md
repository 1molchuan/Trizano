# Discussion Rooms

> 🌐 **English** · [简体中文](Discussion-Rooms-zh.md)

This page covers Trizano's multi-agent Discussion Rooms: how they differ from standard Delegation, the underlying engine and Approval proxy architecture, the five built-in modes, three-tier configuration overrides and Starlark scripting primitives, CLI/MCP entry points, and the Web UI workflow for creating and editing custom modes.

## What Is a Discussion Room?

A Discussion Room is a virtual Session (`agent = "discussion"`) driven by a deterministic moderator engine inside the Node. Guided by a Starlark script, it coordinates multiple agents in the same Workspace through structured rounds of discussion and synthesizes a conclusion.

Compared with standard Delegation in [Multi-Agent Orchestration](Orchestration.md), the core difference is **control flow and visibility isolation**:

- **Standard Delegation**: A parent LLM decides whom to call, when to read results, and how to relay one agent's output to another. This is flexible, but depends on parent-model context and prompt stability and easily suffers from anchoring or premature convergence.
- **Discussion Room**: A deterministic Starlark script governs the protocol. The engine natively enforces per-participant visibility (`seen_entry_ids`—supporting blind first-round answers, incremental cross-examination, or staged reveals), hard budgets (rounds, wall clock, cost), Approval proxying, and a live discussion graph, with all participants protected as read-only by default.

## Architecture

Discussion Rooms are not registered in driver `factories` or `ListAgents`. Instead, the Node Session layer constructs a virtual connection implementing `driver.Conn`, `driver.Steerer`, and `driver.WatchReceiver` (`server/node/session/discussion/conn.go`), reusing the standard Session event stream, timeline, and watch infrastructure.

```mermaid
flowchart TB
    U["User / Parent Agent"] -->|"SendMessage / Steer / AnswerPrompt"| R["Discussion Room Session (agent=discussion)"]
    subgraph Engine["discussion.Conn (single-owner loop)"]
        L["Conn.loop()"] <-->|"scriptReq / reply"| ST["Starlark script goroutine (run / finale)"]
        L --> G["Graph layout (layout.go)"]
    end
    R --- L
    L -->|"Send + Watch (discussion.Backend)"| P1["Participant child p1 (read_only by default)"]
    L -->|"Send + Watch"| P2["Participant child p2 (read_only by default)"]
    P1 -.->|"watch callback / needs_input"| WM["watchManager"]
    P2 -.->|"watch callback / needs_input"| WM
    WM -->|"DeliverWatch"| L
    L -.->|"Proxied Prompt bubble-up"| R
```

### Moderation Loop and Script Execution

- **Single-owner model**: `Conn.loop()` owns all room state. Each run spawns a short-lived Starlark goroutine with its own `starlark.Thread`. Scripts have no direct IO; every primitive sends a `scriptReq` message to `loop()`: state reads, `stage`, `say`, `link`, `mark`, `read`, `write`, and `diff` return immediately; `ask` and `ask_user` block until the full batch finishes or the user answers.
- **Dispatch and budgets**: `ask` uses `discussion.Backend` (calling `session.Manager` directly on the same Node) to run `Send → Watch(armed_turn)` for each targeted participant. Before dispatching a batch, the engine snapshots visible entries so parallel speakers in the same batch cannot see one another's responses. After each batch, the engine checks round, wall-clock, and cost budgets. When `run(room)` returns normally, a budget is exhausted, or `/summarize` is received, the engine cancels the run context (`thread.Cancel`), stops active speakers, and executes `finale(room)` in a fresh thread with a `5m` synthesis grace period (`defaultSynthesisGrace`) exempt from normal budget cutoffs.
- **Steering and `@` mentions**: Sending a mid-turn steer (`SEND_MODE_STEER`) appends to `room.steers` for delivery on the next `ask`; if the room is already in `finale`, handling a single-participant direct message, or at the round limit, it returns `driver.ErrSteerQueue` to fall back to queuing. Mentioning (`@`) a single participant triggers direct-reply mode (skipping the script); mentioning two or more narrows `room.participants` to those mentioned plus the chair.
- **Discussion graph (`DiscussionGraph`) and artifacts**: The engine builds an execution tree (`topic → stage → group → entry / ask_user`) and recomputes coordinates live via `server/node/session/discussion/layout.go` (fixed 200×56 nodes with `tree`, `reply`, `link`, and `advance` edge types), upserting it at the top of the timeline for client rendering. At the start of a regular run, the engine dry-runs the room config once to collect all planned stages; while the run is active, unvisited stages are appended in `pending` state (shown as upcoming stage pills on the card and dashed-border nodes on the expanded canvas) and removed once the run finishes. Files written via `room.write` are recorded as absolute paths in `DiscussionGraph.artifacts` and rendered in an **Artifacts** (「产出」) row on the graph card (previewed read-only in clients via `ReadExternalFile`); chair summary (`SYNTHESIS`) entries also provide a **Save as plan** (「存为计划」) button to store the synthesis in Project Knowledge plans.
- **Private room directory**: Each Discussion Room is assigned a private directory under the Node data root, `<node-root>/discussions/<date>-<session-id>` (`DiscussionConfig.room_dir`, absolute path outside the repository, created lazily on first write rather than at room creation and deleted when the room is deleted), for `room.write` outputs without dirtying the Workspace or Git branches.

### Participant Child Sessions and Approval Proxying

- **Read-only vs. writable rooms**: Each participant is backed by a real child Session on the same Node.
  - **Read-only modes** (default; all five built-in modes are read-only): Participants spawn with `read_only = true` and run directly in the Workspace's current checkout (seeing uncommitted changes) without writing to the repository. `ResolveDiscussionMode()` (`server/node/session/policy.go`) picks a true read-only mode when available (Codex `read-only`, Pi `read-only`, OpenCode/Kimi/oh-my-pi/ZCode `plan`, and Grok Build `plan` via `--permission-mode plan`, where the ACP driver declines `_x.ai/exit_plan_mode` so the Session stays read-only) or an ask-each-time mode otherwise (Claude `default` plus `--disallowedTools Edit,Write,NotebookEdit`, Antigravity `default`), with read-only checks handled automatically by `readonly_policy.go` (see [Multi-Agent Orchestration](Orchestration.md)).
  - **Writable modes**: When a manifest declares mode-level `writable: true` (or legacy role-level `canEdit: true`), room creation opens a dedicated Git worktree on branch `discussion/<session-id>` (non-Git Workspaces fail immediately), and all participant children run inside it without `read_only`. If room creation specifies `worktree_path` (such as via **Start discussion** 「发起讨论」 on a card in the Web Git pane's Worktrees tab), that worktree is reused directly (this applies to read-only modes too). Rooms **never auto-commit**; you review, commit, merge, or remove the worktree in the Git pane without touching your current branch.
  - **Per-step write grants and posture switching**: In writable rooms, scripts grant write access per step via `room.ask(..., write=True)`—only the speakers asked in that step can edit (calling `write=True` in a read-only room errors; legacy `canEdit` roles default to `write=True` when omitted). Before each `ask` dispatch, the engine calls `Backend.SetWrite` to switch participant posture: write steps switch to the accept-edits mode (`ResolveDiscussionMode(agent, "", true)`), and read steps switch back to the read-only mode (`ResolveDiscussionMode(agent, "", false)`) with the session-level read-only policy enabled (in-memory `turnReadOnly`, re-applied every step); writable rooms ignore per-participant modes chosen on the setup page. Live-tested across Claude, Codex, OpenCode, and Antigravity: mode switching takes effect immediately within the same Session, and returning to read-only prevents further file writes.
- **Read-only rules and auto-retry on denial**: Participant prompts in read-only steps explicitly list the permitted read-only shell commands from `shellro.Summary()`. `server/internal/shellro/shellro.go` treats in-word braces as ordinary characters so brace expansion (e.g. `a/{b,c}`) and `${VAR}` are allowed (standalone `{ ... }` command groups are still rejected), and `readonly_policy.go` no longer rejects read-only commands solely for `BypassSandbox` once they pass `shellro`. When an action is blocked, the timeline notice includes the command/path and denial reason. Because ACP and Codex protocols carry no denial-reason field—causing agents to stop with an empty reply when denied—if a participant hits a denial and finishes without a valid reply, the engine keeps the speaker active and sends one automatic follow-up message (listing the denied operations and read-only rules, while rebasing usage so tokens and cost are not double-counted) so it can retry using allowed tools; the speaker is marked failed only if the retry also yields no reply.
- **Known read-only limitations**: If a read-only participant's resolved mode is neither `READ_ONLY` nor `ASK` (for example, Hermes Agent—whose `ask` mode still executes terminal commands without prompting—or a custom ACP agent with unknown mode levels), the Discussion Room still creates the participant Session and emits a `WARNING` notice on the room timeline noting that the agent may still modify files via terminal or other tools.
- **Approval bubbling and cancellation**: When a participant child triggers a human question or (during a write step) a tool Approval, `watchManager` delivers a `needs_input` callback carrying `pending_prompts`. The Discussion Room emits a proxied `Prompt` card (`proxy-<pid>-<itemId>`) in its own timeline. In writable rooms, proxied Approval cards strip "always allow" options (`PROMPT_OPTION_KIND_ALLOW_ALWAYS`) so an approval granted in a write step cannot leak into later read-only steps. Answering inside the room forwards via `Conn.Answer()` to the child; answering directly in the child Session triggers a cleanup callback that invalidates the proxy card automatically.
- **Operational boundaries**: The Discussion Room itself does not write rows to `usage_records` (avoiding double-counting with participant child Sessions, while still aggregating tokens and cost live for display and budgets). It supports handoff to a regular coding Session via `ExtractTurns`, explicitly rejects `ForkSession`, `RewindSession`, `PreviewEdit`, `EditMessage`, native terminals, and `UpdateSession` changes to `model`/`mode`/`plan`/`options`, removes its private `room_dir` on deletion, and archives (rather than hard-deleting) participant child Sessions when deleted.

## Built-in Modes

Five built-in modes are embedded via `go:embed` from `server/node/session/discussion/modes/` (manifest `discussion-modes.json` plus `.star` scripts), all written using the exact same Starlark primitives available to custom modes:

| Mode ID | Name | Roles & Counts | Default Budget | Workflow |
|---|---|---|---|---|
| `committee` | Roundtable (`圆桌会诊`) | `member` (2–6) | 3 rounds / 1800s | Everyone answers blindly with no shared context first, followed by incremental cross-examination rounds until no pending steers remain and everyone sets `STATUS=PASS` or `STANCE` converges; the chair then synthesizes consensus, disagreements, and recommendations. |
| `oxford` | Oxford Debate (`正反辩论`) | `pro` (1–2), `con` (1–2), `judge` (1, chair) | 3 rounds / 1800s | Pro and Con present independent opening arguments, then cross-examine over multiple rounds until everyone passes; the neutral judge delivers a verdict grounded in the full exchange. |
| `review` | Proposal Review (`方案评审`) | `author` (1, chair), `reviewer` (1–4) | 4 rounds / 1800s | The author presents the proposal first, reviewers conduct parallel blind reviews (hidden from each other), then author and reviewers iterate until all pass or stances converge, ending with a review checklist (all read-only). |
| `knockout` | Tournament (`方案淘汰赛`) | `contender` (2–8), `judge` (1, chair) | 16 rounds / 3600s | Contenders face off in pairs (odd contender gets a bye); the judge picks `WINNER` each match, marking `winner`/`eliminated` and drawing `advance` edges. If the judge fails to pick a valid winner, `ask_user` lets you break the tie; the judge concludes with champion commentary. |
| `moderated` | Host-Moderated (`主持人点名`) | `host` (1, chair), `member` (2–6) | 12 rounds / 1800s | Each round the host narrows the focus and names the next speaker via `NEXT` (defaulting to whoever has spoken least if omitted); that member responds incrementally until the host returns `DONE: true` (or names the same speaker consecutively), followed by the host's summary. |

All five built-in modes are read-only and do not write files to the repository or disk; each calls `checkpoint(room)` after every round (pausing only when human checkpoints are enabled, keeping default behavior unchanged). Conclusions remain in the timeline, and the chair summary card offers a **Save as plan** (「存为计划」) button to persist them into Project Knowledge plans.

## Three-Tier Configuration and Starlark Scripts

A discussion mode consists of a JSONC manifest plus a Starlark script, re-read live from disk on every mode listing or room creation (`server/node/session/discussion/modes.go`).

### Override Precedence

Entries sharing the same `id` override from lowest to highest priority: **Built-in < User-level < Repository-level**:

1. **Built-in**: Embedded `server/node/session/discussion/modes/discussion-modes.json`.
2. **User-level**: `<node-root>/discussion-modes.json` (default `~/.trizano/node/discussion-modes.json`).
3. **Repository-level**: `<workspace>/.trizano/discussion-modes.json` (can be committed to Git and shared with teammates).

Notes: Manifests use JSONC (comments and trailing commas allowed, standardized with `hujson.Standardize` and validated strictly with `protojson`; top-level keys are limited to `$schema` and `modes`). Each mode validates independently—an error in one mode attaches the raw error to that card without breaking other modes. Modes optionally support `"writable": true` (marking the mode as writable so room creation opens an isolated `discussion/<id>` worktree and scripts may pass `ask(..., write=True)` on selected steps; legacy role-level `canEdit: true` remains supported, implying a writable mode and defaulting `write=True` for that role when omitted, though new modes should use `writable` + `ask(write=True)`). When a room is created, its manifest metadata and script source are frozen into `DiscussionConfig.mode_snapshot`, so later edits never affect existing rooms.

### Starlark Primitives and Standard Helper Library

The Starlark dialect enables `while`, recursion, `set`, and global reassignment (no `try/except`, `class`, or f-strings—use `"%s" % x`). Every script must define top-level `def run(room):` and may optionally define `def finale(room):`:

- **Read-only fields**: `room.topic`, `room.participants`, `room.chair`, `room.by_role(id)`, `room.entries`, `room.rounds`, `room.cost`, `room.elapsed`, `room.budget` (`max_rounds`, `max_wall_seconds`, `max_cost_usd`), `room.steers`, `room.dir` (private room directory `<node-root>/discussions/<date>-<session-id>`, absolute path outside the repo, created lazily on first write), and `room.human` (whether human checkpoints are enabled, matching `DiscussionConfig.human_checkpoints`). `Participant` exposes `id`/`name`/`role`/`agent`/`model`; `Entry` exposes `id`/`participant`/`stage`/`text`/`fields` (missing fields return `None`).
- **Blocking actions**:
  - `room.ask(who, prompt, see="new", outputs={}, parallel=True, group="", write=False) -> list[Entry]`: `see` accepts `"none"`, `"new"` (incremental), `"all"`, `list[Entry]`, or a filter function `fn(participant)`. `outputs` declares trailing `<!-- discussion-meta -->` structured fields (`"text"`, `"number"`, `"bool"`, or an enum list), parsed fault-tolerantly by the engine. `write=True` grants file-edit and command permissions in the discussion worktree branch for that step alone before reverting to read-only (only allowed in writable modes; errors in read-only rooms; legacy `canEdit` roles default to `True` when omitted; `parallel=False` is recommended when multiple speakers edit the shared worktree).
  - `room.ask_user(question, options=[], multi_select=False) -> struct(choice, choices, text)`: Emits a question card in the room and pauses the wall-clock budget while waiting for your response. With `multi_select=True`, you can select multiple options and enter free text at the same time: matched options populate `choices` (`choice` holds the first), and remaining free text goes into `text`.
  - `room.read(path) -> str | None`: Reads a relative file inside the room's workspace (or its bound worktree); returns `None` if missing, and errors if the file exceeds 256 KB or escapes the workspace (always returns `None` during dry runs).
  - `room.write(path, text) -> str`: Writes a file under the private Node directory `room.dir` (outside the Git repository; `path` is relative to `room.dir` or an absolute path prefixed with `room.dir`; escaping `room.dir` errors), creates parent directories on demand, overwrites the file, returns its absolute path, and records it in `DiscussionGraph.artifacts` (previewed read-only in clients via `ReadExternalFile` and deleted with the room; dry runs record the path in memory without touching disk).
  - `room.diff() -> str`: Returns the unified diff of the discussion worktree branch against its base (including uncommitted and untracked files, truncated with a notice beyond 256 KB); returns `""` for rooms without a worktree and during dry runs.
  - `room.say(text)`: Posts a moderator notice in the timeline.
- **Display primitives**: `room.stage(name)` switches stages; `room.link(a, b, label="", kind="link")` adds cross edges (`"link"` or `"advance"`); `room.mark(entry, state)` marks an entry `"winner"`, `"eliminated"`, or `"highlight"`.
- **Built-in function and helper module**: Global builtin `parse_mentions(text, participants) -> list[Participant]` resolves `@name` / `@id` mentions in text. `load` is restricted to `@trizano//discussion.star`, which exports `all_pass(entries)`, `converged(entries, key="STANCE")`, `majority(entries, key)`, `count(entries, key, value)`, `can_stop(room)`, and `checkpoint(room, question="本轮结束，接下来？")`. When `room.human` is false, `checkpoint` returns `True` immediately; when true, it pauses to let you continue to the next round, follow up with specific participants (multi-select plus prompt), or summarize now (returning `False`), and also accepts direct free-text follow-ups to all participants or `@member` targeted follow-ups before returning to the checkpoint (skipping acts as continuing).

Minimal repository-level manifest and script example:

```jsonc
// <workspace>/.trizano/discussion-modes.json
{
  "modes": [
    {
      "id": "quick-pair",
      "title": "Pair Review",
      "description": "Independent analysis first, one cross-review round, then chair wrap-up.",
      "script": "modes/quick_pair.star",
      "roles": [
        { "id": "member", "label": "Member", "minCount": 2, "maxCount": 4, "prompt": "Focus on code evidence and concrete risks." }
      ],
      "defaults": { "maxRounds": 2, "maxWallSeconds": 900 }
    }
  ]
}
```

```python
# <workspace>/.trizano/modes/quick_pair.star
load("@trizano//discussion.star", "all_pass", "can_stop")

META = {"STANCE": "text", "STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("Blind Draft")
    room.ask(room.participants, "Independently propose an approach and list key risks.", see = "none", outputs = META)
    room.stage("Cross Review")
    res = room.ask(room.participants, "Challenge or supplement the other proposals; set STATUS to PASS if you have no objections.", outputs = META)
    if can_stop(room) and all_pass(res):
        return

def finale(room):
    room.stage("Synthesis")
    room.ask(room.chair, "Synthesize both perspectives into a concrete action plan.", see = "all")
```

## CLI and MCP Entry Points

Agents and users can drive Discussion Rooms and debug custom modes via `trizano-h3 discuss` (`server/cmd/trizano-h3/orch_cli.go`) and the built-in MCP tools (`server/cmd/trizano-h3/mcp.go`).

### Room Runtime Commands (In-Session Orchestration Channel)

| CLI Subcommand | MCP Tool | Key Flags & Behavior |
|---|---|---|
| `discuss start` | `trizano_discuss_start` | `--preset <id>` (default `committee`), `--topic`, `--title`, `--workspace`, repeatable `--participant agent[:model[:role[:name]]]` or `--participants-json`, `--max-rounds`, `--max-wall-seconds`, `--max-cost-usd`, `--chair`, `--watch`, `--note` |
| `discuss post <ref>` | `trizano_discuss_post` | `--text` (supports `@participant`), `--steer` (mid-turn steer), `--summarize` (stop further rounds and run `finale` immediately), `--watch`, `--note` |
| `discuss read <ref>` | `trizano_discuss_read` | Read room status, participants, structured entries, chair summary, and pending prompts |
| `discuss stop <ref>` | `trizano_discuss_stop` | Interrupt the currently running discussion round |

```bash
# Start a roundtable discussion with --watch to wake the parent Session on completion
"$TRIZANO_CLI" discuss start \
  --preset committee --title "Caching strategy evaluation" \
  --participant claude::member:Architect \
  --participant codex::member:PerfReviewer \
  --watch \
  --topic "Evaluate replacing the current in-memory cache with SQLite WAL."

# Steer mid-run, trigger early summary, and read results
"$TRIZANO_CLI" discuss post sessions/<id> --steer --text "Also account for Windows file-locking differences."
"$TRIZANO_CLI" discuss post sessions/<id> --summarize --watch
"$TRIZANO_CLI" discuss read sessions/<id>
```

### Mode Debugging Tool: `trizano-h3 discuss modes`

`discuss modes` runs locally and **requires no session token**, so you can invoke it from any shell or agent Session:

```bash
# List all resolved modes for the current Node and Workspace (including source tier and errors)
trizano-h3 discuss modes [--root <node-root>]

# Print the full embedded custom-mode authoring guide (bundled in the binary; read on demand)
trizano-h3 discuss modes --guide

# Dump any mode's manifest entry and Starlark script for copying and customization
trizano-h3 discuss modes --dump committee

# Statically validate user-level and Workspace manifests/scripts (JSONC, fields, roles, Starlark resolve, def run; non-zero exit on error)
trizano-h3 discuss modes --check

# Zero-token dry run using the real engine with mock participants; prints stage trace, per-speaker visibility, and an ASCII graph
trizano-h3 discuss modes --dry-run my-mode --participants claude,codex,opencode --seed 42
```

## Creating and Editing Modes in the Web UI

![Discussion Room setup page](../assets/shots/discussion.png)

> [!NOTE]
> The Trizano UI is currently in Chinese. Labels below show the English meaning followed by the exact Chinese text shown in the interface.

The Web client places discovery and launch on the New Session screen and editing/live validation inside the built-in IDE (currently editing repository-level `.trizano/` only; existing rooms are unaffected because their snapshot is frozen):

1. **Mode grid and card menu** (`web/src/components/DiscussionSetup.tsx`):
   - Switching to **Discussion Room** (「讨论室」) calls `ListDiscussionModes`, displays source badges (**Built-in** 「内置」 / **User** 「用户」 / **Repo** 「仓库」 / **Customized** 「已自定义」 when overriding a built-in) and mode write badges (**All read-only** 「全员只读」 / **Writable (isolated branch)** 「可写（独立分支）」), and renders a schematic flow graph via `PreviewDiscussion` (400 ms debounce). You can also click **Start discussion** (「发起讨论」) on a card in the Git pane's Worktrees tab to jump to the New Session page with its `worktree_path` pre-bound so the room runs in that worktree.
   - The setup form includes a **Let me decide after each round** (「每轮结束后由我决定」) toggle (`DiscussionConfig.human_checkpoints` → `room.human`): enabling it raises max rounds to the slider ceiling and passes it into `PreviewDiscussion` (so checkpoint nodes appear in the preview graph), while disabling it restores the mode default.
   - Opening the **⋯** menu on any valid card offers:
     - Built-in modes: **Customize this mode** (「自定义此模式」, calls `CreateDiscussionMode(override=true)` to create a same-ID override in `.trizano/` and opens the IDE) and **New mode based on this** (「基于此新建模式」).
     - Repo modes: **Edit in IDE** (「在 IDE 中编辑」), **New mode based on this** (「基于此新建模式」), and **Restore default** / **Delete mode** (「恢复默认」/「删除模式」, `DeleteDiscussionMode`).
     - User-level modes: **Copy to current repo to edit** (「复制到当前仓库以编辑」).
   - Broken repo mode cards render greyed out with the raw error and a **Fix in IDE** (「在 IDE 中修复」) button jumping straight to the failing manifest or script line.
2. **Create custom mode dialog** (`web/src/components/DiscussionModeCreateDialog.tsx`):
   - Clicking the dashed **New custom mode** (「新建自定义模式」) card at the end of the grid opens a two-tab dialog:
     - **Have an agent write it** (「让智能体帮我写」): Describe the desired workflow in plain language and click **Open IDE to start writing** (「打开 IDE 开始编写」); Trizano pre-fills the IDE chat draft with a task specifying `--guide`, `--check`, and `--dry-run` verification and opens the IDE.
     - **Create manually from template** (「手动从模板创建」): Pick the **Blank skeleton** (「空白骨架」, embedded `modes/skeleton.star`) or any valid mode as a template, enter a title and ID, and click **Create and open in IDE** (「创建并在 IDE 中打开」). The Node appends to the manifest via `hujson` patch (preserving existing comments and formatting), writes `.trizano/modes/<id>.star`, and opens it in the IDE.
3. **IDE mode preview bar** (`web/src/components/ide/DiscussionModePreviewBar.tsx`):
   - Appears automatically when opening `.trizano/discussion-modes.json` or any referenced `.star` file in the IDE. On open and on every save, it re-runs `ListDiscussionModes` and `PreviewDiscussion`, showing the stage chain along with **Re-run dry run** (「重新试跑」), **View flow graph** (「查看流程图」), and **Try in New Session ↗** (「去建房试用 ↗」). Errors highlight in red with clickable file/line jump links.
