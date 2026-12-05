package top.onemolchuan.code.state

import trizano.node.v1.Note
import trizano.node.v1.Plan
import trizano.node.v1.ProjectTodo

/** Cached knowledge snapshot for one workspace; previous lists stay visible when a reload fails. */
data class WorkspaceKnowledge(
    val notes: List<Note> = emptyList(),
    val todos: List<ProjectTodo> = emptyList(),
    val plans: List<Plan> = emptyList(),
    val loaded: Boolean = false,
    val error: String? = null,
)

fun workspaceKey(nodeId: String, workspace: String): String = "$nodeId/$workspace"

/** First non-empty line of a note body with leading Markdown heading hashes stripped. */
fun noteTitle(body: String): String {
    for (raw in body.lineSequence()) {
        val s = raw.trimEnd('\r').trim()
        if (s.isEmpty()) continue
        val hashes = countLeading(s, '#')
        if (hashes in 1 until s.length && (s[hashes] == ' ' || s[hashes] == '\t')) {
            val heading = s.substring(hashes).trim()
            if (heading.isNotEmpty()) return heading
        }
        return s
    }
    return ""
}

/** Remaining note text after the title line, collapsed into a single preview line. */
fun noteExcerpt(body: String): String {
    var skippedTitle = false
    val parts = ArrayList<String>()
    for (raw in body.lineSequence()) {
        val s = raw.trimEnd('\r').trim()
        if (s.isEmpty()) continue
        if (!skippedTitle) {
            skippedTitle = true
            continue
        }
        parts += s
        if (parts.size >= 3) break
    }
    return parts.joinToString(" ")
}

/** Undone project todos first, done todos last, keeping each group's relative order. */
fun sortProjectTodos(todos: List<ProjectTodo>): List<ProjectTodo> {
    val undone = ArrayList<ProjectTodo>(todos.size)
    val done = ArrayList<ProjectTodo>()
    for (t in todos) {
        if (t.done) done += t else undone += t
    }
    undone.addAll(done)
    return undone
}

/** True when any dependency of [todo] is still undone. */
fun isTodoBlocked(todo: ProjectTodo, byName: Map<String, ProjectTodo>): Boolean =
    todo.dependsOnList.any { dep -> byName[dep]?.done == false }

/** A live note or plan pinned to a session (deleted resources are filtered out). */
data class ResolvedPin(
    val name: String,
    val title: String,
    val isPlan: Boolean,
)

/**
 * Resolves [pinNames] against loaded workspace knowledge, omitting notes or plans
 * that were deleted while still referenced by Session.knowledge_pins.
 */
fun resolveLivePins(pinNames: List<String>, knowledge: WorkspaceKnowledge?): List<ResolvedPin> {
    if (pinNames.isEmpty() || knowledge == null || !knowledge.loaded) return emptyList()
    val notesByName = knowledge.notes.associateBy { it.name }
    val plansByName = knowledge.plans.associateBy { it.name }
    val out = ArrayList<ResolvedPin>(pinNames.size)
    val seen = HashSet<String>(pinNames.size)
    for (name in pinNames) {
        if (!seen.add(name)) continue
        notesByName[name]?.let { note ->
            out += ResolvedPin(name = note.name, title = noteTitle(note.body).ifBlank { "无标题笔记" }, isPlan = false)
            continue
        }
        plansByName[name]?.let { plan ->
            out += ResolvedPin(name = plan.name, title = plan.title.ifBlank { "未命名计划" }, isPlan = true)
        }
    }
    return out
}

/** One checkbox item inside a plan's `## Steps` section. */
data class PlanStep(
    val lineIndex: Int,
    val checked: Boolean,
    val text: String,
)

/** Parses `- [ ]` / `- [x]` checkboxes strictly inside the `## Steps` section, skipping code fences. */
fun parsePlanSteps(text: String): List<PlanStep> {
    val out = ArrayList<PlanStep>()
    var inSteps = false
    var fenceChar = '\u0000'
    var fenceLen = 0
    val lines = text.split('\n')
    for (idx in lines.indices) {
        val line = lines[idx].trimEnd('\r')
        val trimmed = line.trimStart(' ', '\t')

        if (fenceChar != '\u0000') {
            val n = countLeading(trimmed, fenceChar)
            if (n >= fenceLen && trimmed.substring(n).trim().isEmpty()) {
                fenceChar = '\u0000'
                fenceLen = 0
            }
            continue
        }
        if (trimmed.length >= 3 && (trimmed[0] == '`' || trimmed[0] == '~')) {
            val n = countLeading(trimmed, trimmed[0])
            if (n >= 3) {
                fenceChar = trimmed[0]
                fenceLen = n
                continue
            }
        }

        val hashes = countLeading(trimmed, '#')
        if (hashes in 1..6 && (hashes == trimmed.length || trimmed[hashes] == ' ' || trimmed[hashes] == '\t')) {
            val heading = trimmed.substring(hashes).trimEnd('#', ' ', '\t').trim()
            if (hashes == 2 && heading.equals("Steps", ignoreCase = true)) {
                inSteps = true
            } else if (hashes <= 2) {
                inSteps = false
            }
            continue
        }

        if (!inSteps) continue
        if (trimmed.length >= 5 && trimmed[0] == '-' && trimmed[1] == ' ' && trimmed[2] == '[' && trimmed[4] == ']' &&
            (trimmed.length == 5 || trimmed[5] == ' ' || trimmed[5] == '\t')
        ) {
            val checked = when (trimmed[3]) {
                ' ' -> false
                'x', 'X' -> true
                else -> continue
            }
            out += PlanStep(
                lineIndex = idx,
                checked = checked,
                text = if (trimmed.length > 5) trimmed.substring(5).trim() else "",
            )
        }
    }
    return out
}

/** Toggles the checkbox marker (`[ ]` <-> `[x]`) on [lineIndex] of a plan file. */
fun togglePlanStep(text: String, lineIndex: Int): String {
    val lines = text.split('\n').toMutableList()
    if (lineIndex !in lines.indices) return text
    val raw = lines[lineIndex]
    val hasCr = raw.endsWith('\r')
    val line = if (hasCr) raw.dropLast(1) else raw
    val indent = line.indexOfFirst { it != ' ' && it != '\t' }
    if (indent < 0 || indent + 5 > line.length) return text
    val markerIdx = indent + 3
    val toggled = when (line[markerIdx]) {
        ' ' -> 'x'
        'x', 'X' -> ' '
        else -> return text
    }
    val next = line.substring(0, markerIdx) + toggled + line.substring(markerIdx + 1)
    lines[lineIndex] = if (hasCr) "$next\r" else next
    return lines.joinToString("\n")
}

/** Returns the slash path relative to [workspacePath] when [filePath] lies inside it, or null if external. */
fun workspaceRelativePath(filePath: String, workspacePath: String): String? {
    val file = filePath.replace('\\', '/')
    val ws = workspacePath.replace('\\', '/').trimEnd('/')
    if (ws.isEmpty() || !file.startsWith("$ws/")) return null
    return file.removePrefix("$ws/").takeIf { it.isNotEmpty() }
}

/** Compact display path for agent memory/rule files (workspace-relative or `~/.dir/...`). */
fun displayMemoryPath(filePath: String, workspacePath: String): String {
    workspaceRelativePath(filePath, workspacePath)?.let { return it }
    val norm = filePath.replace('\\', '/')
    val memIdx = norm.indexOf("/memory/")
    if (memIdx >= 0) return norm.substring(memIdx + 1)
    for (marker in HOME_MARKERS) {
        val i = norm.indexOf(marker)
        if (i >= 0) return "~${norm.substring(i)}"
    }
    return norm
}

private val HOME_MARKERS = listOf("/.claude/", "/.codex/", "/.gemini/", "/.agents/", "/.config/opencode/")

private fun countLeading(s: String, ch: Char): Int {
    var n = 0
    while (n < s.length && s[n] == ch) n++
    return n
}
