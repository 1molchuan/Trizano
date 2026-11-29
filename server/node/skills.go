package node

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
)

const managedDelegationSkill = `---
name: molchuan-delegation
description: Delegate parallel sub-tasks to other coding agents (Claude, Codex, Antigravity, OpenCode, Gemini, Copilot) on this machine or remote machines connected to the 1molchuan hub, read session results, and watch for completion.
---

# 1molchuan Multi-Agent Orchestration

You are running inside 1molchuan-code. The environment already provides:
- ` + "`$MOLCHUAN_CLI`" + ` — path to the orchestration CLI
- ` + "`$MOLCHUAN_SOCKET`" + `, ` + "`$MOLCHUAN_SESSION`" + `, ` + "`$MOLCHUAN_SESSION_TOKEN`" + ` — bound to your current session

## Core Commands

1. **Discover machines, workspaces, and agents**
   ` + "```bash" + `
   "$MOLCHUAN_CLI" nodes
   ` + "```" + `

2. **Delegate a task as a real child session** (pass ` + "`--watch`" + ` so you are resumed automatically when child sessions finish)
   ` + "```bash" + `
   "$MOLCHUAN_CLI" delegate start \
     --agent claude \
     --task-name "Audit webhook verification" \
     --watch \
     --task "Review src/webhook.ts for signature and replay bugs."
   ` + "```" + `
   Optional flags:
   - ` + "`--node <node-id>`" + ` and ` + "`--workspace <workspaces/...>`" + ` to delegate to another machine on the hub (max 1 cross-node hop)
   - ` + "`--model <id>`" + ` / ` + "`--mode <id>`" + ` to override the default model or permission mode
   - ` + "`--worktree <branch>`" + ` (and optional ` + "`--base <ref>`" + `) to isolate parallel code edits in ` + "`<repo>.worktrees/<branch>`" + `

3. **List and inspect sessions or earlier turns** (` + "`<ref>`" + ` is ` + "`sessions/<id>`" + ` or ` + "`<node>/sessions/<id>`" + `)
   ` + "```bash" + `
   "$MOLCHUAN_CLI" thread list [--node <node-id>] [--parent <sessions/...>]
   "$MOLCHUAN_CLI" thread read <ref>
   "$MOLCHUAN_CLI" thread read <ref> --messages --from 1 --to 5
   ` + "```" + `

4. **Follow up, answer a child's approval/question, wait, or cancel**
   ` + "```bash" + `
   "$MOLCHUAN_CLI" thread send <ref> --watch [--interrupt] [--note "..."] --text "Please also add a regression test."
   "$MOLCHUAN_CLI" thread answer <ref> --item <item-id> [--option <option-id>] [--text "..."] [--answers-json '[["Option A"]]']
   "$MOLCHUAN_CLI" thread wait <ref> [--timeout 300s]
   "$MOLCHUAN_CLI" thread cancel <ref>
   "$MOLCHUAN_CLI" thread watch <ref> [--note "..."]
   "$MOLCHUAN_CLI" thread watches
   ` + "```" + `

   (For MCP-native tools, ` + "`\"$MOLCHUAN_CLI\" mcp`" + ` also exposes the same orchestration commands over stdio JSON-RPC.)

## Recommended Workflow
- For parallel tasks, launch all child sessions with ` + "`--watch`" + ` and finish your turn concisely; 1molchuan will coalesce completed child reports into one follow-up turn once they finish.
- Use ` + "`--worktree <branch>`" + ` only when multiple agents will edit files concurrently in the same Git repository; read-only reviews should share the current workspace directly.
- If a child reports ` + "`needs_input`" + `, call ` + "`thread read <ref>`" + ` to inspect ` + "`pendingQuestions`" + ` (which includes pending approvals, plans, and questions with their option IDs), then either answer via ` + "`thread answer`" + ` (omitting ` + "`--option`" + ` selects the primary allow/submit option automatically) or ask the user.
`

const managedSkillMarker = ".molchuan-sha256"

// ensureDelegationSkills writes the managed molchuan-delegation SKILL.md into
// standard agent skill directories under homeDir, skipping any file that the
// user manually customized.
func ensureDelegationSkills(homeDir string) {
	if homeDir == "" {
		return
	}
	dirs := []string{
		filepath.Join(homeDir, ".agents", "skills", "molchuan-delegation"),
		filepath.Join(homeDir, ".claude", "skills", "molchuan-delegation"),
	}
	for _, dir := range dirs {
		if err := installManagedSkill(dir, managedDelegationSkill); err != nil {
			slog.Warn("install managed delegation skill", "dir", dir, "err", err)
		}
	}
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

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".molchuan-skill-*")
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
