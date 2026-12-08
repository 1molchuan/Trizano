# Writing Discussion Modes

> 🌐 **English** · [简体中文](Discussion-Modes-Guide-zh.md)

This tutorial walks you from zero to advanced custom Discussion Modes using short, copy-paste-ready examples: starting with tweaking two prompts, all the way to hidden-information protocols, human decision gates, writable branches with read-only review, local dry-run debugging, and a complete primitive cheat sheet.

> [!TIP]
> For how Discussion Rooms differ from standard Delegation, the underlying single-owner architecture, read-only Approval proxying, and an overview of the five built-in modes, see [Discussion Rooms](Discussion-Rooms.md).

---

## 1. 5-Minute Quickstart: Tweak an Existing Mode

This chapter solves one problem: **get your first custom discussion mode running in five minutes without memorizing a spec first**.

A custom mode needs just two files:

1. **A manifest (`discussion-modes.json`)**: tells the setup page the mode's name, roles, participant counts, and default round/time limits.
2. **A script (`*.star`)**: Python-like code that spells out who speaks first, who sees what, when to stop, and who wraps up.

There are two fast ways to start:

- **Easiest (Web UI)**: Open the New Session page, switch to Discussion Room, and click **New custom mode** (「新建自定义模式」) at the end of the grid. You can start from the blank skeleton, copy any built-in mode, or switch to **Have an agent write it** (「让智能体帮我写」)—describe your workflow in plain language and Trizano pre-fills the IDE chat with instructions to read `--guide` and pass `--check` and `--dry-run`.
- **By hand (local files)**: Dump any built-in mode to copy from (`trizano-h3 discuss modes --dump committee`), or drop the minimal example below straight into your repo's `.trizano/` folder.

### Example 1: Quick Review (`quick-review` — swap prompts and go)

Create `.trizano/discussion-modes.json` and `.trizano/modes/quick_review.star` in your workspace. Swap the three prompt strings to "security check", "doc proofreading", or "API review" and you have a brand-new workflow.

```jsonc
// <workspace>/.trizano/discussion-modes.json
{
  "modes": [
    {
      "id": "quick-review",
      "title": "Quick Review",
      "description": "Independent answers first, cross-review until everyone passes, then chair wrap-up.",
      "script": "modes/quick_review.star",
      "roles": [
        {
          "id": "member",
          "label": "Reviewer",
          "prompt": "Ground every point in concrete code evidence and avoid vague hand-waving.",
          "minCount": 2,
          "maxCount": 4,
        },
      ],
      "defaults": { "maxRounds": 3, "maxWallSeconds": 900 },
    },
  ],
}
```

```python
# <workspace>/.trizano/modes/quick_review.star
load("@trizano//discussion.star", "all_pass", "can_stop")

META = {"STANCE": "text", "STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("Blind Draft")
    room.ask(
        room.participants,
        "Independently analyze the topic and give your conclusion with key evidence.",
        see = "none",
        outputs = META,
    )
    room.stage("Cross Review")
    while True:
        res = room.ask(
            room.participants,
            "Read the new replies from others, challenge weak spots, or add evidence; set STATUS to PASS if you have nothing new.",
            outputs = META,
        )
        if can_stop(room) and all_pass(res):
            return

def finale(room):
    room.stage("Chair Synthesis")
    room.ask(room.chair, "Summarize consensus, remaining disagreements, and concrete next steps.", see = "all")
```

From your workspace root, run two local commands (zero tokens spent, no session token needed):

```bash
# 1. Statically check manifest fields and script syntax
trizano-h3 discuss modes --check

# 2. Dry-run with mock participants and print the stage trace + ASCII graph
trizano-h3 discuss modes --dry-run quick-review --seed 42
```

Once `Blind Draft → Cross Review → Chair Synthesis` completes cleanly, refresh the setup page and **Quick Review** appears in the grid.

> [!NOTE]
> **Why didn't my edit change an existing room?** When a Discussion Room is created, its manifest entry and script source are frozen into a snapshot. Editing files in `.trizano/` never mutates already-open rooms—start a new room to pick up your changes.

---

## 2. Writing the Manifest (`discussion-modes.json`)

This chapter solves one problem: **know where manifest files live, how overrides work, and what each field controls**.

### Where Files Live and Override Order

Trizano loads manifests from three tiers. When two tiers share the same `id`, the higher tier wins (**Repository > User > Built-in**):

| Tier | Path | Best For |
|---|---|---|
| Built-in | Bundled in the binary (`committee`, `oxford`, `review`, `knockout`, `moderated`) | Ready out of the box |
| User-level | `~/.trizano/node/discussion-modes.json` (`<node-root>/discussion-modes.json`) | Personal modes reused across every repo |
| Repository-level | `<workspace>/.trizano/discussion-modes.json` | Committed to Git and shared with teammates |

Manifests use **JSONC** (`//` comments and trailing commas are allowed). The top-level object allows only `"$schema"` and `"modes"`. Each mode validates independently—a broken entry shows its error on that card alone without breaking sibling modes.

### Field Reference

**Mode entry fields:**

| Field | Required | Description |
|---|---|---|
| `id` | Yes | Unique identifier: lowercase letters, digits, `-`, `_`, starting with a letter or digit (`^[a-z0-9][a-z0-9_-]{0,63}$`) |
| `title` | Yes | Display name shown on the setup card |
| `description` | No | One-line summary shown under the title |
| `script` | Yes | Path to the `.star` file, **relative to the manifest's directory** |
| `writable` | No | Default `false` (read-only mode). Set `true` to open an isolated Git worktree branch and allow per-step `write=True` (see Chapter 7) |
| `roles` | Yes | Role definitions (at least one) |
| `defaults` | Yes | Default budgets (`maxRounds` required and ≥ 1; `maxWallSeconds` in seconds; `maxCostUsd` in USD, `0` = unlimited) |

**Role (`roles[]`) fields:**

| Field | Required | Description |
|---|---|---|
| `id` | Yes | Role ID (unique within the mode); scripts look it up via `room.by_role("...")` |
| `label` | No | Display label in the UI |
| `prompt` | No | Role persona and guidelines, automatically prepended whenever this role is asked |
| `isChair` | No | When `true`, participants in this role default to the room chair (`room.chair`) |
| `minCount` / `maxCount` | No | Participant bounds for this role; `maxCount: 0` means unlimited |

**How unassigned roles are filled automatically:** If a caller or `--dry-run` does not tag each participant with a role, the engine fills each role's `minCount` in declaration order first, then assigns remaining participants to the first role that has not reached `maxCount`.

Two quick rules to keep in mind:
- Never put `scriptSource` in a manifest (it is an internal snapshot field and fails validation).
- Legacy role-level `canEdit: true` is kept only for backward compatibility; for new modes, always use mode-level `"writable": true` plus per-step `ask(..., write=True)`.

---

## 3. Script Basics: If You Know Python, You Know `.star`

This chapter solves one problem: **understand how a script starts and finishes, and learn the only four ways Starlark differs from everyday Python**.

Mode scripts run on **Starlark**—think of it as a safe Python subset with no direct network or disk IO. Everything the script does goes through the `room` object passed in by the engine.

### Two Entry Points: `run` and `finale`

- **`def run(room):` (required)**: Your main discussion loop.
- **`def finale(room):` (optional)**: The wrap-up phase (usually the chair's synthesis). Whether `run(room)` returns normally, hits a round/time/cost budget, or receives `/summarize`, the engine stops `run` and executes `finale(room)` with its own **5-minute grace period** (exempt from normal budget limits). `finale` is skipped only if the user manually stops the run or the script raises an error.

### Core Patterns

Looking back at `quick_review.star` from Chapter 1, almost every script boils down to four habits:

1. **Pick speakers**: `room.participants` gives everyone in the run, `room.by_role("reviewer")` filters by role, and `room.chair` is the chair.
2. **Ask them**: `entries = room.ask(who, prompt, ...)`. By default `parallel=True` dispatches everyone at once so they cannot see each other's in-flight answers; pass `parallel=False` to go one by one in list order.
3. **Keep `prompt` focused on the current step**: The engine automatically assembles the topic, role `prompt`, per-participant custom instructions, read-only/writable rules, visible entries, user steers, and `outputs` formatting instructions. Your `prompt` string only needs to say what to do *in this step*.
4. **`while True` is safe**: After every `ask` batch, the engine checks `defaults.maxRounds`, wall-clock time, and cost. Hit any cap and `run` stops cleanly and hands off to `finale`.

### Four Differences Between Starlark and Python

| Python Habit | How to Write It in Starlark |
|---|---|
| `f"Round {i}: {a.name}"` (no f-strings) | `"Round %d: %s" % (i, a.name)` or `"Round {}: {}".format(i, a.name)` |
| `try: ... except: ...` (no exceptions) | Check expected missing values against `None`, e.g. `if e.fields["SCORE"] != None:` |
| `class Match:` (no classes) | Organize data with `dict`s and plain functions |
| `import json` / `load("./util.star", ...)` | External imports are disallowed; **only** `load("@trizano//discussion.star", ...)` is permitted |

(`while`, recursion, `set`, list comprehensions, and top-level global reassignment are all enabled.)

---

## 4. Controlling Visibility (`see`) and Convergence (`outputs`)

This chapter solves one problem: **keep agents from copying each other too early, and read structured fields from their replies to decide when to stop**.

### Controlling Who Sees What with `see`

The `see` parameter of `room.ask` decides which prior entries (excluding the speaker's own) the engine includes in each participant's context:

| `see` Value | Plain-English Meaning | Typical Use |
|---|---|---|
| `"none"` | Closed-book exam—show nothing | First-round blind answers to prevent anchoring |
| `"new"` (default) | Only entries this speaker has not seen yet | Cross-examination and follow-ups (saves tokens) |
| `"all"` | Every entry in this run so far | Chair synthesis in `finale` |
| `list[Entry]` | Exact list of entries to show | Judge seeing only the two contenders in one match (`see = es`) |
| `fn(participant) -> list[Entry]` | Dynamic per-speaker filter | **Hidden information**: each team sees only its own notes |

> [!IMPORTANT]
> **Watch out when combining `see = fn` with `parallel = False`**: `fn(participant)` is evaluated once for all speakers *before* the batch starts dispatching. If you also set `parallel = False`, `fn` will not see entries produced by earlier speakers in the same batch. When you want sequential speakers to immediately see the previous speaker, use the default `see = "new"`.

### Reading Structured Decisions with `outputs`

Never regex-parse prose to check whether everyone agrees. Pass `outputs` to `room.ask`:

```python
outputs = {
    "STANCE": "text",                           # short text
    "SCORE": "number",                          # parsed as float
    "DONE": "bool",                             # true / false
    "STATUS": ["CONTINUE", "PASS", "BLOCKED"],  # enum (case-insensitive, normalized)
}
```

The engine appends a `<!-- discussion-meta -->` footer instruction to the prompt, strips the footer from the displayed message, renders pills in the timeline, and populates `entry.fields`. If a model omits or mangles a field, its value is `None` rather than crashing the script.

### Convergence Helpers (`@trizano//discussion.star`)

Load common stopping checks from the built-in helper library instead of rewriting them:

- `all_pass(res)`: non-empty and every entry has `STATUS == "PASS"`
- `converged(res, "STANCE")`: at least 2 entries, none `BLOCKED`, and normalized stances match
- `majority(res, "VOTE")`: value appearing strictly more than half the time, else `None`
- `count(res, "STATUS", "BLOCKED")`: number of entries matching `value`
- `can_stop(room)`: `True` when no mid-run user steers are pending (`len(room.steers) == 0`). **Always check `can_stop(room)` before returning early**, so a steer the user just sent is never dropped.

### Example 2: Red/Blue Hidden-Info Audit (`red-blue-audit`)

This mode runs private red-team recon, blind blue-team audit, a single `Team Huddle` batch where `see = lambda p: ...` isolates each team to its own notes, and then a `Face-Off` stage where default `see = "new"` automatically reveals the other team's hidden entries for the first time.

```jsonc
// Add inside the "modes" array of .trizano/discussion-modes.json
{
  "id": "red-blue-audit",
  "title": "Red/Blue Hidden-Info Audit",
  "description": "Red team hunts exploits privately while Blue audits blind, each team huddles in secret, then both face off and score.",
  "script": "modes/red_blue_audit.star",
  "roles": [
    { "id": "red",   "label": "Red Team",  "minCount": 1, "maxCount": 2, "prompt": "Hunt concrete, exploitable edge cases and attack paths." },
    { "id": "blue",  "label": "Blue Team", "minCount": 1, "maxCount": 2, "prompt": "Audit defenses independently and propose concrete hardening." },
    { "id": "judge", "label": "Judge",     "minCount": 1, "maxCount": 1, "isChair": true, "prompt": "Weigh evidence from both sides and rank remediation priorities." },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 1800 },
}
```

```python
# <workspace>/.trizano/modes/red_blue_audit.star
load("@trizano//discussion.star", "can_stop")

def run(room):
    red = room.by_role("red")
    blue = room.by_role("blue")

    room.stage("Red Recon")
    room.ask(
        red,
        "Privately identify the top 3 high-risk vulnerabilities or edge cases with file paths and exploit sketches.",
        see = "none",
        outputs = {"SEVERITY": ["LOW", "HIGH", "CRITICAL"]},
    )

    room.stage("Blue Blind Audit")
    room.ask(
        blue,
        "Independently audit current defenses and weak points, and propose hardening measures.",
        see = "none",
    )

    room.stage("Team Huddle")
    # Key: filter per speaker—Red sees only Red notes, Blue sees only Blue notes
    room.ask(
        red + blue,
        "Consolidate your team's findings into the top 3 points (the opposing team's notes remain hidden).",
        see = lambda p: [e for e in room.entries if e.participant.role == p.role],
    )

    room.stage("Face-Off")
    # Default see="new": both teams receive the opposing team's hidden notes for the first time
    for _ in range(3):
        res = room.ask(
            red + blue,
            "Challenge the newly revealed findings point by point and rate the current security posture (1-10).",
            outputs = {"SCORE": "number"},
            parallel = False,
        )
        scores = [e.fields["SCORE"] for e in res if e.fields["SCORE"] != None]
        if can_stop(room) and scores and min(scores) >= 8:
            return

def finale(room):
    room.stage("Final Verdict")
    room.ask(room.chair, "Synthesize the exchange into a risk-ranked remediation checklist.", see = "all")
```

Dry-run with 5 participants (`trizano-h3 discuss modes --dry-run red-blue-audit --participants claude,codex,opencode,copilot,claude --seed 42`) to verify isolation directly in the trace:

```text
[阶段] Team Huddle（第 3 轮）
  - p1 (claude/red) -> e5 | 看到: e2
  - p4 (copilot/red) -> e6 | 看到: e1
  - p2 (codex/blue) -> e7 | 看到: e4
  - p5 (claude/blue) -> e8 | 看到: e3

[阶段] Face-Off（第 4 轮）
  - p1 (claude/red) -> e9 | 看到: e3, e4, e6, e7, e8 | 字段: SCORE=8
  - p4 (copilot/red) -> e10 | 看到: e3, e4, e5, e7, e8, e9 | 字段: SCORE=4
  - p2 (codex/blue) -> e11 | 看到: e1, e2, e5, e6, e8, e9, e10 | 字段: SCORE=9
  - p5 (claude/blue) -> e12 | 看到: e1, e2, e5, e6, e7, e9, e10, e11 | 字段: SCORE=10
```

Round 3 keeps Red (`p1`/`p4`) and Blue (`p2`/`p5`) strictly separated; Round 4 delivers the opposing team's hidden entries via `see="new"`, and `parallel=False` lets each speaker react to the immediately preceding speaker as well.

---

## 5. Shaping the Discussion Graph: Stages, Groups, and Links

This chapter solves one problem: **make brackets, sub-groups, and branching rounds easy to follow on the discussion graph without writing any layout code**.

The engine builds the discussion graph directly from your script calls using four lightweight primitives:

- **`room.stage("Stage Name")`**: Starts a top-level stage branch. At the beginning of a run, the engine pre-runs a quick dry run so upcoming stages appear as dashed `pending` nodes until reached.
- **`group = "Group Name"`** (argument to `room.ask`): Multiple `ask` calls sharing the same `group` inside the same stage visit merge into one visual box (for example, a matchup plus its verdict).
- **`room.link(a, b, label="", kind="link")`**: Draws a cross-edge between two `Entry` nodes; `kind="advance"` renders a highlighted tournament advancement edge.
- **`room.mark(entry, state)`**: Badges an entry node as `"winner"`, `"eliminated"`, or `"highlight"`.
- Any `@mention` inside a reply automatically adds a `reply` edge to that participant's latest visible entry.

### Built-in Excerpt 1: Match Groups and Advancement Edges (from `knockout`)

Run `trizano-h3 discuss modes --dump knockout` for the full script. The graph-shaping core is just a dozen lines:

```python
g = "%s vs %s" % (a.name, b.name)
es = room.ask([a, b], "Present your proposal and counter your opponent.", see = _match_see(prev_win, a, b), group = g)

# Connect each advancing contender's previous winning entry to their new entry
for p in [a, b]:
    if p.id in prev_win:
        cur = _find_entry(es, p.id)
        if cur != None:
            room.link(prev_win[p.id], cur, label = "晋级", kind = "advance")

# Passing the same group keeps the verdict inside the same match box
verdict = room.ask(room.chair, "Pick the match winner.", see = es, outputs = {"WINNER": [a.id, b.id]}, group = g)
for e in es:
    room.mark(e, "winner" if e.participant.id == win else "eliminated")
```

### Built-in Excerpt 2: Dynamic Speaker Selection (from `moderated`)

Instead of hard-coding speaker order, put participant IDs in an `outputs` enum and let the host pick who goes next (`trizano-h3 discuss modes --dump moderated` prints the full file):

```python
host_outputs = {"NEXT": [m.id for m in members], "DONE": "bool"}
h = room.ask(host, "Pose the next question and pick the next speaker in NEXT.", outputs = host_outputs)
done = h[0].fields["DONE"]
nxt_id = h[0].fields["NEXT"]
if step > 1 and can_stop(room) and done == True:
    return
target = _find_member(members, nxt_id) or _pick_least_spoken(members, counts)
room.ask(target, "The host called on you—answer the question directly.", see = "new")
```

---

## 6. Keeping a Human in the Loop: Checkpoints and Decision Gates

This chapter solves one problem: **stop agents from drifting off course by pausing for your sign-off or direction at the right moments**.

You have two ways to bring yourself into the loop (and can combine both):

1. **Optional checkpoint (`checkpoint(room)`)**: One line—`if not checkpoint(room): return`. It pauses **only** when you turn on **Let me decide after each round** (「每轮结束后由我决定」, which sets `room.human == True`), offering continue, follow up with specific members, summarize now, or direct free-text follow-up. When the toggle is off, it returns `True` immediately so the mode stays fully automatic.
2. **Custom decision gate (`room.ask_user(question, options=[], multi_select=False)`)**: Always pops up a question card in the timeline regardless of `room.human`. The wall-clock budget **pauses while waiting** for your answer. It returns an object with three fields: `choice` (first selected option), `choices` (list of selected options), and `text` (free-form input).

### Example 3: Human-Picked Proposal (`human-gate-design`)

Everyone submits an independent proposal first, then the room pauses so you pick the winning proposal to flesh out; the chosen author refines it while everyone else reviews, with an optional `checkpoint(room)` at the end of each round.

```jsonc
// Add inside the "modes" array of .trizano/discussion-modes.json
{
  "id": "human-gate-design",
  "title": "Human-Picked Design",
  "description": "Collect independent proposals, let you pick the lead proposal, then iterate with the author refining and others reviewing.",
  "script": "modes/human_gate_design.star",
  "roles": [
    { "id": "member", "label": "Designer", "minCount": 2, "maxCount": 5, "prompt": "Propose an actionable design with clear trade-offs and scope." },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 1800 },
}
```

```python
# <workspace>/.trizano/modes/human_gate_design.star
load("@trizano//discussion.star", "all_pass", "can_stop", "checkpoint")

META = {"STATUS": ["CONTINUE", "PASS"]}

def run(room):
    room.stage("Proposals")
    room.ask(room.participants, "Independently propose a technical design and key trade-offs.", see = "none")

    room.stage("Human Selection")
    ans = room.ask_user("Pick the lead proposal to refine:", options = [p.name for p in room.participants])
    owner = room.chair
    for p in room.participants:
        if p.name == ans.choice:
            owner = p
    others = [p for p in room.participants if p != owner]

    room.stage("Refine & Review")
    while True:
        room.ask(owner, "Flesh out your lead proposal and address reviewer feedback.")
        res = room.ask(others, "Review edge cases and risks in the lead proposal; set STATUS to PASS if unblocked.", outputs = META)
        if can_stop(room) and all_pass(res):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("Final Plan")
    room.ask(room.chair, "Summarize the chosen design, key trade-offs, and implementation steps.", see = "all")
```

### Handy Snippets: Multi-Select Follow-Up and `@mentions`

To let yourself check multiple participants *and* type a follow-up question in one prompt card, pass `multi_select = True`:

```python
picked = room.ask_user("Select members to follow up with and enter your question:", options = [p.name for p in room.participants], multi_select = True)
targets = [p for p in room.participants if p.name in picked.choices]
room.ask(targets, "User follow-up: " + picked.text, group = "Follow-Up")
```

Or let yourself `@mention` people directly in free text (falling back to everyone if nobody is mentioned) using the global builtin `parse_mentions`:

```python
targets = parse_mentions(ans.text, room.participants) or room.participants
room.ask(targets, "User follow-up: " + ans.text, group = "Follow-Up")
```

---

## 7. Letting Agents Edit Code: Writable Rooms, `write=True`, and `room.diff`

This chapter solves one problem: **let agents edit code and run tests inside a discussion, then have others review read-only—without ever dirtying your current Git branch**.

Modes are read-only by default (their card on the setup page says 「只读」, Read-only). To enable editing safely, remember three rules (see [Discussion Rooms](Discussion-Rooms.md#participant-child-sessions-and-approval-proxying) for the underlying worktree and posture-switching mechanics):

1. **Declare `"writable": true` in the manifest**: On room creation, the Node automatically creates an isolated Git worktree on branch `discussion/<session-id>`. Everyone runs inside it, **your current branch is never touched, and nothing is ever auto-committed**. Afterward you can review, commit, merge, or delete the worktree in the Git pane. (Creating a writable room in a non-Git workspace returns an error.)
2. **Grant write access per step with `write = True`**: Even inside a writable room, every step defaults to read-only. Only the speakers asked in a step with `room.ask(..., write = True)` can edit files and run commands; on the next read step the engine switches them back to read-only. When multiple speakers share a write step, pass `parallel = False` so they do not overwrite each other.
3. **Two special behaviors in writable rooms**:
   - Per-participant permission modes picked on the setup page are ignored—every step's read/write posture is controlled exclusively by `write = True/False` in your script.
   - Proxied Approval cards in write steps automatically strip "always allow" options so an approval cannot leak into subsequent read-only steps.

### Reading Changes and Saving Artifacts: `room.diff()`, `room.read()`, `room.write()`

- **`room.diff()`**: Returns the unified diff of the discussion worktree against its branch base (including uncommitted changes and untracked files, truncated with a notice beyond 256 KB)—ideal for feeding straight to read-only reviewers. Returns `""` for rooms without a worktree and during `--dry-run`.
- **`room.read(path)`**: Reads a workspace-relative file inside the room's workspace (or bound worktree). Returns `None` if missing, errors above 256 KB or if escaping the workspace, and always returns `None` during `--dry-run`.
- **`room.write(path, text)`**: Writes a report or summary into the room's **private directory `room.dir`** (under the Node data root, **outside the Git repo** so it never dirties your branch). Returns the absolute path, registers it in the graph card's **Artifacts** (「产出」) pill for read-only preview, and cleans it up when the room is deleted.

> [!WARNING]
> **Avoid `if not diff: return`**: During `--dry-run` (and live stage previews in the UI), `room.diff()` always returns `""`. Returning immediately when `diff` is empty causes dry runs and upcoming-stage previews to skip the entire review stage. Provide a fallback prompt when `diff` is empty, as in Example 4 below.

### Example 4: Discuss, Implement, and Review (`code-and-review`)

Align on the plan read-only → coder edits and tests on the isolated branch with `write = True` → read-only reviewers inspect `room.diff()` → loop until all pass (with optional `checkpoint`) → chair writes a change summary artifact via `room.write("summary.md", ...)`.

```jsonc
// Add inside the "modes" array of .trizano/discussion-modes.json
{
  "id": "code-and-review",
  "title": "Code & Review",
  "description": "Agree on a plan read-only, implement and test on an isolated branch, review via room.diff(), and save a summary artifact.",
  "writable": true,
  "script": "modes/code_and_review.star",
  "roles": [
    { "id": "coder",    "label": "Coder",    "minCount": 1, "maxCount": 1, "isChair": true, "prompt": "Implement the agreed plan on the discussion branch, run tests, and address review feedback." },
    { "id": "reviewer", "label": "Reviewer", "minCount": 1, "maxCount": 3, "prompt": "Review the branch diff read-only for correctness, edge cases, and regression risks." },
  ],
  "defaults": { "maxRounds": 6, "maxWallSeconds": 2400 },
}
```

```python
# <workspace>/.trizano/modes/code_and_review.star
load("@trizano//discussion.star", "all_pass", "can_stop", "checkpoint")

REVIEW_META = {"STATUS": ["CONTINUE", "PASS", "BLOCKED"]}

def run(room):
    coders = room.by_role("coder")
    reviewers = room.by_role("reviewer")

    room.stage("Plan Alignment")
    # No write=True: everyone stays read-only during planning
    room.ask(
        coders + reviewers,
        "Analyze the task read-only, list target files and test strategy—do not edit files yet.",
        see = "none",
    )

    while True:
        room.stage("Implementation")
        # Write permission is granted only for this step on branch discussion/<id>
        room.ask(
            coders,
            "Implement the plan (or address review comments), run tests, and report what changed.",
            write = True,
            parallel = False,
        )

        # Unified diff against branch base (returns "" during --dry-run)
        diff = room.diff()
        review_prompt = (
            "Review the branch diff below read-only; set STATUS to PASS if no blockers remain:\n\n" + diff
            if diff else
            "Review the coder's reported changes and test coverage read-only (no diff yet or dry-run); set STATUS to PASS if unblocked."
        )

        room.stage("Read-Only Review")
        res = room.ask(reviewers, review_prompt, outputs = REVIEW_META)
        if can_stop(room) and all_pass(res):
            return
        if not checkpoint(room):
            return

def finale(room):
    room.stage("Change Summary")
    res = room.ask(
        room.chair,
        "Summarize the branch changes, test results, and merge checklist.",
        see = "all",
    )
    # Writes to room.dir (outside Git) and registers an Artifacts preview pill on the graph card
    room.write("summary.md", res[0].text)
```

---

## 8. Debugging, Dry Runs, and Common Errors

This chapter solves one problem: **verify your mode locally at zero token cost and recognize real errors on sight**.

### Three-Step Local Loop

`trizano-h3 discuss modes` runs directly on your machine with no session token required:

```bash
# 1. List every resolved mode, its tier, and any validation error
trizano-h3 discuss modes

# 2. Statically check user and workspace manifests/scripts (non-zero exit on error)
trizano-h3 discuss modes --check

# 3. Zero-token dry run; vary --participants and --seed to exercise different branches
trizano-h3 discuss modes --dry-run code-and-review --participants claude,codex,opencode --seed 1
```

Running `code-and-review` with 3 participants prints the full stage trace, registered artifacts, and ASCII graph:

```text
结束原因：已达到轮数上限（6 轮）
产出：dryrun/summary.md

讨论树：
dry-run 试跑议题
├── Plan Alignment
│   ├── e1 claude (Coder)
│   ├── e2 codex (Reviewer)
│   └── e3 opencode (Reviewer)
├── Implementation
│   └── e4 claude (Coder)
├── Read-Only Review
│   ├── e5 codex (Reviewer · PASS)
│   └── e6 opencode (Reviewer · CONTINUE)
├── Implementation（第 2 次）
│   └── e7 claude (Coder)
...
└── Change Summary
    └── e11 claude (Coder)
```

Opening `.trizano/discussion-modes.json` or any referenced `.star` file in the **Web built-in IDE** automatically displays the Mode Preview Bar: every save re-runs validation and preview, and clicking an error jumps straight to the file and line (see [Discussion Rooms](Discussion-Rooms.md#creating-and-editing-modes-in-the-web-ui)). Prefer not to hand-write from scratch? Use **New custom mode → Have an agent write it** (「让智能体帮我写」) on the setup page so an agent writes the mode and runs `--check` and `--dry-run` for you.

### Common Errors Cheat Sheet

Every error string below is exact verbatim output from `trizano-h3 discuss modes --check` / `--dry-run` (Trizano's own CLI diagnostics are currently emitted in Chinese while Starlark runtime errors are in English):

| Verbatim Error Output | When It Happens | Cause & Fix |
|---|---|---|
| `脚本语法错误：modes/test.star:2:35: got string literal, want ','` | `--check` | Used a Python f-string (e.g. `f"hello {x}"`). Replace with `"hello %s" % x` or `"hello {}".format(x)`. |
| `modes/test.star:1:1: load 仅允许加载 "@trizano//discussion.star"（收到 "\"other.star\""）` | `--check` | Tried to `load` another file. Only `"@trizano//discussion.star"` is allowed. |
| `modes/test.star: 缺少顶层函数 def run(room)` | `--check` | Missing a top-level single-argument `def run(room):` (wrong name or arity triggers a similar error). |
| `Error: room has no .participant field or method (did you mean .participants?)` | `--dry-run` | Typo in an attribute or method name. Starlark has no static type checking—**always run `--dry-run`** to catch typos early. |
| `Error in room.ask: room.ask: 只读讨论模式不支持 write=True，请在模式清单中设置 writable: true` | `--dry-run` | Passed `write = True` in a read-only mode. Add `"writable": true` to the mode entry in `discussion-modes.json`. |
| `Error in room.read: room.read: 路径 "../secret.txt" 越出工作区` | `--dry-run` | `room.read` only reads relative paths inside the workspace; `..` or absolute paths escaping it error. |
| `Error in room.write: room.write: 路径 "../escape.md" 越出讨论室目录 ...` | `--dry-run` | `room.write` only writes inside `room.dir` (pass a relative path like `"summary.md"` or `"reports/a.md"`). |
| `Error: Starlark computation cancelled: too many steps` | `--dry-run` | Tight infinite loop without calling `room.ask` (e.g. `while True: pass`), exceeding the 1,000,000-step per-phase cap. |

Seeing `room.read(...)` return `None` or `room.diff()` return `""` during `--dry-run` is expected (dry runs never touch disk or open a real worktree); handle empty values gracefully as shown in Chapter 7.

---

## 9. Primitives & Helper Library Cheat Sheet

This chapter solves one problem: **look up exact attribute names, method defaults, and return types in one place** (matching `server/node/session/discussion/script.go` and `modes/discussion.star`).

### Read-Only `room` Attributes

| Attribute | Type | Meaning |
|---|---|---|
| `room.topic` | `str` | User message that started this run |
| `room.participants` | `list[Participant]` | Active participants in this run (narrowed to `@mentioned` + chair when 2+ are mentioned) |
| `room.chair` | `Participant` | Room chair |
| `room.entries` | `list[Entry]` | All entries in this run so far (full room history when `/summarize` triggers `finale` while idle) |
| `room.rounds` | `int` | Completed `ask` batches in this run |
| `room.cost` | `float` | Accumulated cost in USD for this run |
| `room.elapsed` | `int` | Elapsed seconds in this run (excluding paused `ask_user` wait time) |
| `room.budget` | `Budget` | Budget caps: `max_rounds`, `max_wall_seconds`, `max_cost_usd` |
| `room.steers` | `list[str]` | Undelivered mid-run user steers |
| `room.dir` | `str` | Absolute path to private room directory (`<node-root>/discussions/<date>-<session-id>`, outside Git) |
| `room.human` | `bool` | Whether human checkpoints are enabled on the room |

### `room` Methods

| Signature | Returns | Behavior |
|---|---|---|
| `room.by_role(role_id)` | `list[Participant]` | All participants with the given role ID |
| `room.ask(who, prompt, see="new", outputs=None, parallel=True, group="", write=None)` | `list[Entry]` | Ask one participant or a list; returns `[]` without consuming a round if `who` is empty; aborts run if every speaker in the batch fails |
| `room.ask_user(question, options=None, multi_select=False)` | `AskUserResult` | Emit a question card and wait for user input (pauses wall-clock timer) |
| `room.read(path)` | `str \| None` | Read a workspace-relative file (or bound worktree); `None` if missing; errors > 256 KB or on escape; `None` in dry runs |
| `room.write(path, text)` | `str` | Write inside `room.dir` (relative or prefixed with `room.dir`), return absolute path, and register in `artifacts`; records without writing in dry runs |
| `room.diff()` | `str` | Unified diff of the worktree branch against its base (including uncommitted & untracked files, truncated > 256 KB); `""` without worktree or in dry runs |
| `room.say(text)` | `None` | Post a moderator notice in the timeline |
| `room.stage(name)` | `None` | Switch the active stage name (progress card, entry tag, and discussion graph) |
| `room.link(a, b, label="", kind="link")` | `None` | Connect two `Entry` nodes; `kind` is `"link"` or `"advance"` |
| `room.mark(entry, state)` | `None` | Mark an `Entry` node as `"winner"`, `"eliminated"`, or `"highlight"` |

### Data Object Fields

| Type | Fields | Notes |
|---|---|---|
| `Participant` | `id`, `name`, `role`, `agent`, `model` | Supports `==` / `!=` and can be used as `dict` keys or `set` elements |
| `Entry` | `id`, `participant`, `stage`, `text`, `fields` | `fields` is a frozen `dict` containing every declared `outputs` key (`None` if missing) |
| `Budget` | `max_rounds` (`int`), `max_wall_seconds` (`int`), `max_cost_usd` (`float`) | Accessed via `room.budget` |
| `AskUserResult` | `choice` (`str`), `choices` (`list[str]`), `text` (`str`) | With `multi_select=True`, matched options go to `choices` (`choice` = first), free text goes to `text` |

### Global Builtin and Helper Module

- **Global builtin (no `load` needed)**: `parse_mentions(text, participants) -> list[Participant]` — resolves `@name` / `@id` mentions in `text`.
- **`load("@trizano//discussion.star", ...)`** (the only module allowed in `load`):
  - `all_pass(entries) -> bool`: non-empty and every entry has `STATUS == "PASS"`
  - `converged(entries, key="STANCE") -> bool`: at least 2 entries, none `BLOCKED`, and normalized `key` values match
  - `majority(entries, key) -> value | None`: value occurring strictly more than half the time, else `None`
  - `count(entries, key, value) -> int`: count of entries with `fields[key] == value`
  - `can_stop(room) -> bool`: equivalent to `len(room.steers) == 0`
  - `checkpoint(room, question="本轮结束，接下来？") -> bool`: returns `True` immediately when `room.human` is false; otherwise pauses for continue / follow-up / summarize (returns `False` on summarize)

### Built-In Limits

- `room.read` max file size: **256 KB** (errors if larger)
- `room.diff` max output size: **256 KB** (truncated with a notice)
- Max Starlark execution steps per phase: **1,000,000 steps** (`run` and `finale` counted separately)
- `finale(room)` grace period: **5 minutes** (exempt from normal round/wall-clock caps)
- Mode `id` pattern: `^[a-z0-9][a-z0-9_-]{0,63}$`
