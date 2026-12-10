package node

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/1molchuan/trizano/server/node/driver/pi"
)

const managedDelegationSkill = `---
name: trizano-delegation
description: Delegate parallel sub-tasks to other coding agents (Claude, Codex, Antigravity, OpenCode, Copilot) on this machine or remote machines connected to the Trizano hub, read session results, and watch for completion.
---

# Trizano Multi-Agent Orchestration

You are running inside Trizano. The environment already provides:
- ` + "`$TRIZANO_CLI`" + ` — path to the orchestration CLI
- ` + "`$TRIZANO_SOCKET`" + `, ` + "`$TRIZANO_SESSION`" + `, ` + "`$TRIZANO_SESSION_TOKEN`" + ` — bound to your current session

## Core Commands

1. **Discover machines, workspaces, and agents**
   ` + "```bash" + `
   "$TRIZANO_CLI" nodes
   ` + "```" + `

2. **Delegate a task as a real child session** (pass ` + "`--watch`" + ` to subscribe until the delegated turn finishes — intermediate ` + "`needs_input`" + ` and ` + "`stalled`" + ` notices do not consume the watch)
   ` + "```bash" + `
   "$TRIZANO_CLI" delegate start \
     --agent claude \
     --task-name "Audit webhook verification" \
     --watch \
     --task "Review src/webhook.ts for signature and replay bugs."
   ` + "```" + `
   Optional flags:
   - ` + "`--node <node-id>`" + ` and ` + "`--workspace <workspaces/...>`" + ` to delegate to another machine on the hub (max 1 cross-node hop)
   - ` + "`--model <id>`" + ` / ` + "`--mode <id>`" + ` to override the default model or permission mode
   - ` + "`--option id=value`" + ` (repeatable) to override agent options such as effort or fast mode; see ` + "`nodes`" + ` output for available option IDs and values
   - ` + "`--worktree <branch>`" + ` (and optional ` + "`--base <ref>`" + `) to isolate parallel code edits in ` + "`<repo>.worktrees/<branch>`" + `

3. **List and inspect sessions or earlier turns** (` + "`<ref>`" + ` is ` + "`sessions/<id>`" + ` or ` + "`<node>/sessions/<id>`" + `)
   ` + "```bash" + `
   "$TRIZANO_CLI" thread list [--node <node-id>] [--parent <sessions/...>]
   "$TRIZANO_CLI" thread read <ref>
   "$TRIZANO_CLI" thread read <ref> --messages --from 1 --to 5
   ` + "```" + `

4. **Follow up, answer a child's approval/question, wait, cancel, or manage watches**
   ` + "```bash" + `
   "$TRIZANO_CLI" thread send <ref> --watch [--steer | --interrupt] [--note "..."] --text "Please also add a regression test."
   "$TRIZANO_CLI" thread answer <ref> --item <item-id> [--option <option-id>] [--text "..."] [--answers-json '[["Option A"]]']
   "$TRIZANO_CLI" thread wait <ref> [--timeout 300s]
   "$TRIZANO_CLI" thread cancel <ref>
   "$TRIZANO_CLI" thread archive <ref>
   "$TRIZANO_CLI" thread watch <ref> [--note "..."]
   "$TRIZANO_CLI" thread unwatch <ref>
   "$TRIZANO_CLI" thread watches
   ` + "```" + `

   (For MCP-native tools, ` + "`\"$TRIZANO_CLI\" mcp`" + ` also exposes the same orchestration commands over stdio JSON-RPC.)

## Recommended Workflow
- For parallel tasks, launch all child sessions with ` + "`--watch`" + ` and finish your turn concisely; Trizano keeps each watch alive until that delegated turn (and any queued follow-ups) finishes, and coalesces callbacks into one follow-up turn once you are idle.
- When reporting delegation status or results to the user, reference each child session with a Markdown link ` + "`[task name](trizano-session://<node>/sessions/<id>)`" + ` (matching the watch callback format) so the client renders it as a clickable subagent link.
- Use ` + "`--worktree <branch>`" + ` only when multiple agents will edit files concurrently in the same Git repository; read-only reviews should share the current workspace directly.
- If a child reports ` + "`needs_input`" + `, the callback already lists the pending prompt title, ` + "`item`" + ` id, and option IDs so you can answer directly via ` + "`thread answer`" + ` (omitting ` + "`--option`" + ` selects the primary allow/submit option automatically) or ask the user. **The watch remains active after answering — do not re-run ` + "`thread watch`" + `.**
- A ` + "`thread send`" + ` to a child that is mid-turn waits until that turn ends. To correct a child going the wrong way without stopping it, add ` + "`--steer`" + `: Claude and Codex read it at their next step within the running turn; other agents have their turn interrupted and get it at once. ` + "`--interrupt`" + ` stops the turn first and sends the text as a new one.
- If a child reports ` + "`stalled`" + ` (no progress for 15 minutes), inspect it with ` + "`thread read <ref>`" + `, nudge it with ` + "`thread send`" + `, or stop it with ` + "`thread cancel`" + `; the watch still stays active until the turn ends or you call ` + "`thread unwatch <ref>`" + `.
- After reading a child's result with ` + "`thread read`" + `, confirming no follow-up is needed, and verifying it is not a failure awaiting investigation, archive it via ` + "`thread archive <ref>`" + ` to release its idle process; users can still open archived sessions via ` + "`trizano-session://`" + ` links.

## Multi-Agent Discussion Rooms

When you want multiple agents on this node to independently analyze a design, debate trade-offs, or review a proposal without manually relaying messages between them, open a **discussion room** (deterministic moderator: blind round → incremental cross-examination → chair synthesis; participants default to read-only):

1. **Start a discussion room with ` + "`--watch`" + `** (presets: ` + "`committee`" + `, ` + "`oxford`" + ` [pro/con/judge], ` + "`review`" + ` [author/reviewer]):
   ` + "```bash" + `
   "$TRIZANO_CLI" discuss start \
     --preset committee \
     --title "Auth redesign review" \
     --participant claude \
     --participant codex \
     --participant opencode \
     --watch \
     --topic "Compare JWT vs opaque session tokens for our hub API."
   ` + "```" + `
   - Repeatable ` + "`--participant agent[:model[:role[:name]]]`" + ` or ` + "`--participants-json '[...]'" + ` (supports per-participant ` + "`options`" + `) configures participants (min 2; same node).
   - End your turn concisely after starting with ` + "`--watch`" + `; Trizano will wake you automatically when the chair finishes synthesis (or if a participant triggers ` + "`needs_input`" + `, which you can answer on the room ref via ` + "`thread answer`" + `).

2. **Read the synthesis & entries, follow up, summarize early, or stop**:
   ` + "```bash" + `
   "$TRIZANO_CLI" discuss read <ref>
   "$TRIZANO_CLI" discuss post <ref> --watch --text "What about mobile offline refresh?"
   "$TRIZANO_CLI" discuss post <ref> --steer --text "Please also consider Windows compatibility."
   "$TRIZANO_CLI" discuss post <ref> --summarize --watch
   "$TRIZANO_CLI" discuss stop <ref>
   ` + "```" + `
`

const managedSkillMarker = ".trizano-sha256"

// ensureDelegationSkills writes the managed trizano-delegation SKILL.md into
// standard agent skill directories under homeDir, skipping any file that the
// user manually customized.
func ensureDelegationSkills(homeDir string) {
	if homeDir == "" {
		return
	}
	roots := []string{
		filepath.Join(homeDir, ".agents", "skills"),
		filepath.Join(homeDir, ".claude", "skills"),
	}
	roots = append(roots, hermesSkillRoots(homeDir, os.Getenv("HERMES_HOME"))...)
	for _, root := range roots {
		dir := filepath.Join(root, "trizano-delegation")
		if err := installManagedSkill(dir, managedDelegationSkill); err != nil {
			slog.Warn("install managed delegation skill", "dir", dir, "err", err)
			continue
		}
	}
}

// hermesSkillRoots returns Hermes Agent's active skills directory when its
// home directory already exists, respecting HERMES_HOME and active_profile.
func hermesSkillRoots(homeDir, hermesHomeEnv string) []string {
	target := strings.TrimSpace(hermesHomeEnv)
	if target == "" {
		base := filepath.Join(homeDir, ".hermes")
		target = base
		if raw, err := os.ReadFile(filepath.Join(base, "active_profile")); err == nil {
			profile := strings.TrimSpace(string(raw))
			if profile != "" && profile != "default" {
				target = filepath.Join(base, "profiles", profile)
			}
		}
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return nil
	}
	return []string{filepath.Join(target, "skills")}
}

func installManagedSkill(dir, content string) error {
	skillPath := filepath.Join(dir, "SKILL.md")
	markerPath := filepath.Join(dir, managedSkillMarker)
	wantHash := sha256Hex([]byte(content))

	if existing, err := os.ReadFile(skillPath); err == nil {
		curHash := sha256Hex(existing)
		if curHash == wantHash {
			return nil
		}
		recorded, merr := os.ReadFile(markerPath)
		if merr != nil || string(recorded) != curHash {
			// User modified or authored SKILL.md themselves; never overwrite.
			return nil
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(skillPath, []byte(content), 0o644); err != nil {
		return err
	}
	return writeFileAtomic(markerPath, []byte(wantHash), 0o644)
}

// ensurePiGuard writes Pi's bundled permission guard extension to path when
// missing or outdated (matched by content SHA-256).
func ensurePiGuard(path string) error {
	want := sha256Hex(pi.GuardScript)
	if cur, err := os.ReadFile(path); err == nil && sha256Hex(cur) == want {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, pi.GuardScript, 0o644)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".trizano-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
