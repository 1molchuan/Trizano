package top.onemolchuan.code.state

import com.google.protobuf.Timestamp
import com.google.protobuf.Value
import molchuan.node.v1.ContextCategory
import molchuan.node.v1.ContextCategoryKind
import molchuan.node.v1.ContextFile
import molchuan.node.v1.ContextUsage
import molchuan.node.v1.Item
import molchuan.node.v1.Task
import molchuan.node.v1.TaskState
import molchuan.node.v1.ToolCall
import molchuan.node.v1.ToolKind
import molchuan.node.v1.ToolStatus
import java.util.Locale
import kotlin.math.floor
import kotlin.math.max

/** Converts a protobuf [Timestamp] to epoch milliseconds on the producer's clock. */
fun timestampMs(ts: Timestamp): Long = ts.seconds * 1_000L + ts.nanos / 1_000_000L

/** End timestamp of a task on the node's clock (falling back to createTime if unset). */
fun taskEndMs(task: Task): Long =
    if (task.hasEndTime()) timestampMs(task.endTime) else timestampMs(task.createTime)

/** Tasks belonging to [sessionName], newest first (matching web's `useTasks`). */
fun sessionTasks(tasks: Map<String, Task>, sessionName: String): List<Task> {
    val prefix = "$sessionName/tasks/"
    return tasks.values
        .filter { it.name.startsWith(prefix) }
        .sortedByDescending { timestampMs(it.createTime) }
}

/** Running tasks of a session. */
fun runningTasks(tasks: List<Task>): List<Task> =
    tasks.filter { it.state == TaskState.TASK_STATE_RUNNING }

/**
 * Finished tasks that ended after [clearedAt], latest first (matching web's `tasks.ts`).
 * [clearedAt] is on the node's clock, taken from [clearedThrough].
 */
fun finishedTasks(tasks: List<Task>, clearedAt: Long): List<Task> =
    tasks
        .filter { it.state != TaskState.TASK_STATE_RUNNING && taskEndMs(it) > clearedAt }
        .sortedByDescending { taskEndMs(it) }

/** Latest end timestamp among [finished] (which [finishedTasks] lists latest first). */
fun clearedThrough(finished: List<Task>): Long = taskEndMs(finished.first())

/** Timeline items emitted inside the native subagent started by [toolItemId]. */
fun childItems(items: List<Item>, toolItemId: String): List<Item> =
    items.filter { it.parentToolId == toolItemId }

/** True when [item] is a native subagent tool call (matching web's `isSubagentItem`). */
fun isSubagentItem(item: Item): Boolean =
    item.bodyCase == Item.BodyCase.TOOL &&
        (item.tool.kind == ToolKind.TOOL_KIND_TASK || item.tool.hasSubagent())

enum class SubagentVisualState { RUNNING, COMPLETED, FAILED, CANCELED }

/** Resolves display state from the backing [task] when present, otherwise from [call]. */
fun resolveSubagentState(call: ToolCall?, task: Task?): SubagentVisualState {
    if (task != null) {
        return when (task.state) {
            TaskState.TASK_STATE_RUNNING -> SubagentVisualState.RUNNING
            TaskState.TASK_STATE_FAILED -> SubagentVisualState.FAILED
            TaskState.TASK_STATE_STOPPED -> SubagentVisualState.CANCELED
            TaskState.TASK_STATE_COMPLETED -> SubagentVisualState.COMPLETED
            else -> SubagentVisualState.RUNNING
        }
    }
    return when (call?.status) {
        ToolStatus.TOOL_STATUS_FAILED -> SubagentVisualState.FAILED
        ToolStatus.TOOL_STATUS_CANCELED -> SubagentVisualState.CANCELED
        ToolStatus.TOOL_STATUS_COMPLETED -> SubagentVisualState.COMPLETED
        else -> SubagentVisualState.RUNNING
    }
}

enum class SubagentActivityKind { THINKING, TOOL, SUMMARY, TEXT }

data class SubagentActivity(
    val kind: SubagentActivityKind,
    val text: String,
    val live: Boolean,
)

private val HEADING_RE = Regex("^#+\\s*")
private val LIST_RE = Regex("^[-*>]\\s+")
private val BOLD_STAR_RE = Regex("\\*\\*(.*?)\\*\\*")
private val BOLD_UNDER_RE = Regex("__(.*?)__")
private val INLINE_CODE_RE = Regex("`([^`]+)`")

/** First non-empty line stripped of simple markdown markers (matching web's `thoughtPreview`). */
fun thoughtPreview(text: String): String? {
    for (raw in text.lineSequence()) {
        val line = raw.trim()
            .replace(HEADING_RE, "")
            .replace(LIST_RE, "")
            .replace(BOLD_STAR_RE, "$1")
            .replace(BOLD_UNDER_RE, "$1")
            .replace(INLINE_CODE_RE, "$1")
            .trim()
        if (line.isNotEmpty()) return line
    }
    return null
}

private fun basenameOf(path: String): String =
    path.split('/', '\\').lastOrNull { it.isNotEmpty() } ?: path

private fun toolActivityLabel(call: ToolCall): String {
    val active = call.status == ToolStatus.TOOL_STATUS_RUNNING
    val verb = when (call.kind) {
        ToolKind.TOOL_KIND_SHELL -> if (active) "正在运行" else "运行了"
        ToolKind.TOOL_KIND_READ -> if (active) "正在读取" else "读取了"
        ToolKind.TOOL_KIND_EDIT -> if (active) "正在修改" else "修改了"
        ToolKind.TOOL_KIND_SEARCH -> if (active) "正在搜索" else "搜索了"
        ToolKind.TOOL_KIND_FETCH -> if (active) "正在访问" else "访问了"
        ToolKind.TOOL_KIND_TASK -> if (active) "子智能体：" else "子智能体完成："
        else -> if (active) "正在使用" else "使用了"
    }
    val target = when (call.kind) {
        ToolKind.TOOL_KIND_SHELL -> if (call.hasShell() && call.shell.command.isNotBlank()) call.shell.command else call.title
        ToolKind.TOOL_KIND_READ, ToolKind.TOOL_KIND_EDIT -> {
            val changes = if (call.hasFileChanges()) call.fileChanges.changesList else emptyList()
            if (changes.size > 1) "${changes.size} 个文件"
            else basenameOf(changes.firstOrNull()?.path ?: call.title)
        }
        ToolKind.TOOL_KIND_OTHER, ToolKind.TOOL_KIND_UNSPECIFIED -> call.name
        else -> call.title
    }.trim()
    return if (target.isNotEmpty()) "$verb $target" else verb
}

/**
 * Picks the single most informative live or latest activity line for a subagent
 * card/row: active thinking > running tool > task/detail progress > latest child step
 * (matching web's `liveSubagentActivity` in `workLog.ts`).
 */
fun liveSubagentActivity(
    children: List<Item>,
    call: ToolCall? = null,
    task: Task? = null,
): SubagentActivity? {
    for (i in children.indices.reversed()) {
        val it = children[i]
        when (it.bodyCase) {
            Item.BodyCase.REASONING -> if (it.reasoning.streaming) {
                val preview = thoughtPreview(it.reasoning.text)
                return SubagentActivity(
                    kind = SubagentActivityKind.THINKING,
                    text = if (preview != null) "思考中：$preview" else "思考中…",
                    live = true,
                )
            }
            Item.BodyCase.TOOL -> if (it.tool.status == ToolStatus.TOOL_STATUS_RUNNING) {
                return SubagentActivity(
                    kind = SubagentActivityKind.TOOL,
                    text = toolActivityLabel(it.tool),
                    live = true,
                )
            }
            else -> {}
        }
    }
    val sub = if (call != null && call.hasSubagent()) call.subagent else null
    val isRunning = if (task != null) task.state == TaskState.TASK_STATE_RUNNING else call?.status == ToolStatus.TOOL_STATUS_RUNNING
    val progress = (if (isRunning) task?.summary.orEmpty().ifBlank { sub?.progress.orEmpty() }
    else sub?.progress.orEmpty().ifBlank { task?.summary.orEmpty() }).trim()
    if (progress.isNotEmpty()) {
        return SubagentActivity(
            kind = SubagentActivityKind.SUMMARY,
            text = thoughtPreview(progress) ?: progress,
            live = isRunning,
        )
    }
    for (i in children.indices.reversed()) {
        val it = children[i]
        when (it.bodyCase) {
            Item.BodyCase.TOOL -> return SubagentActivity(
                kind = SubagentActivityKind.TOOL,
                text = toolActivityLabel(it.tool),
                live = false,
            )
            Item.BodyCase.REASONING -> {
                val preview = thoughtPreview(it.reasoning.text)
                if (preview != null) {
                    return SubagentActivity(
                        kind = SubagentActivityKind.THINKING,
                        text = "思考：$preview",
                        live = false,
                    )
                }
            }
            Item.BodyCase.TEXT -> {
                val preview = thoughtPreview(it.text.text)
                if (preview != null) {
                    return SubagentActivity(
                        kind = SubagentActivityKind.TEXT,
                        text = preview,
                        live = it.text.streaming,
                    )
                }
            }
            else -> {}
        }
    }
    val out = call?.output.orEmpty()
    if (out.isNotBlank()) {
        val preview = thoughtPreview(out)
        if (preview != null) {
            return SubagentActivity(SubagentActivityKind.TEXT, preview, live = false)
        }
    }
    return null
}

private val PROMPT_KEYS = listOf("prompt", "Prompt", "message", "Message", "task")

/** Extracts the prompt string from a subagent ToolCall's input Struct when `SubagentDetail.prompt` is empty. */
fun extractPromptFromInput(call: ToolCall): String {
    if (!call.hasInput()) return ""
    val fields = call.input.fieldsMap
    for (key in PROMPT_KEYS) {
        val v = fields[key] ?: continue
        if (v.kindCase == Value.KindCase.STRING_VALUE && v.stringValue.isNotBlank()) {
            return v.stringValue.trim()
        }
    }
    return ""
}

/** Resolves a display role badge for a subagent call. */
fun subagentRoleOf(call: ToolCall?): String {
    if (call == null) return ""
    if (call.hasSubagent() && call.subagent.subagentType.isNotBlank()) return call.subagent.subagentType
    val n = call.name
    return if (n.isNotBlank() && n != "Task" && n != "Agent" && n != "invoke_subagent") n else ""
}

/**
 * Resolves the final result markdown for a subagent detail view:
 * prefers [ToolCall.output] (deduped against the last child [Item.BodyCase.TEXT]),
 * falling back to [Task.summary] when output is empty.
 */
fun resolveSubagentResult(children: List<Item>, call: ToolCall?, task: Task?, running: Boolean): String? {
    val lastChildText = children.lastOrNull { it.bodyCase == Item.BodyCase.TEXT }?.text?.text?.trim().orEmpty()
    val trimmedOutput = call?.output?.trim().orEmpty()
    if (!running && trimmedOutput.isNotEmpty()) {
        return if (trimmedOutput == lastChildText) null else trimmedOutput
    }
    val summary = task?.summary?.trim().orEmpty()
    if (!running && summary.isNotEmpty() && summary != lastChildText) {
        return summary
    }
    return null
}

private val ANSI_RE = Regex("\u001B\\[[0-?]*[ -/]*[@-~]|\u001B\\][^\u0007\u001B]*(?:\u0007|\u001B\\\\)|\u001B[@-Z\\\\-_]")

/**
 * Output as a terminal would leave it on screen: escape sequences dropped,
 * CRLF normalized, and carriage-return line redraws keeping only their last segment
 * (matching web's `stripAnsi` in `TaskRow.tsx`).
 */
fun stripAnsi(text: String): String =
    text
        .replace(ANSI_RE, "")
        .replace("\r\n", "\n")
        .split('\n')
        .joinToString("\n") { line -> line.substringAfterLast('\r') }

/** 8948 -> "8,948"; from 10,000 on in 万 with one decimal and no trailing ".0": "22.5万", "80万". */
fun formatTokens(n: Long): String {
    if (n < 10_000L) return String.format(Locale.US, "%,d", n)
    val tenths = Math.round((n / 1_000.0))
    return if (tenths % 10L == 0L) "${tenths / 10L}万" else "${tenths / 10L}.${tenths % 10L}万"
}

/** A share in 0..1 formatted as "28.1%". */
fun formatPercent(share: Double): String =
    String.format(Locale.US, "%.1f%%", share * 100.0)

/** "12 秒", "1 分 05 秒", "1 小时 02 分" (matching web's `formatElapsed`). */
fun formatElapsed(totalSeconds: Double): String {
    val s = floor(max(0.0, totalSeconds)).toLong()
    val m = s / 60L
    val h = m / 60L
    return when {
        h > 0L -> String.format(Locale.US, "%d 小时 %02d 分", h, m % 60L)
        m > 0L -> String.format(Locale.US, "%d 分 %02d 秒", m, s % 60L)
        else -> "$s 秒"
    }
}

/** Elapsed label for a task row or detail view; under 1 second shows "不到 1 秒". */
fun formatTaskElapsed(startMs: Long, endMs: Long): String {
    val sec = max(0.0, (endMs - startMs) / 1000.0)
    return if (sec < 1.0) "不到 1 秒" else formatElapsed(sec)
}

/** Formats `/home/me/src` as `~/src` when inside [homeDir] (matching web's `tildify`). */
fun tildifyPath(path: String, homeDir: String): String {
    val home = homeDir.trimEnd('/')
    if (home.isEmpty()) return path
    val norm = path.trimEnd('/')
    return when {
        norm == home -> "~"
        norm.startsWith("$home/") -> "~" + norm.removePrefix(home)
        else -> path
    }
}

/** Parent directory of a slash-separated path, or the path itself at root. */
fun parentDirPath(path: String): String {
    val trimmed = path.trimEnd('/')
    val slash = trimmed.lastIndexOf('/')
    return if (slash <= 0) trimmed.ifEmpty { "/" } else trimmed.substring(0, slash)
}

enum class ContextColorRole { MESSAGES, MCP, TOOLS, SYSTEM, OTHER, BUFFER, TRACK }

private data class CategoryLook(val title: String, val colorRole: ContextColorRole, val hint: String? = null)

private val CONTEXT_LOOKS: Map<String, CategoryLook> = mapOf(
    "messages" to CategoryLook("消息", ContextColorRole.MESSAGES, "对话里的消息、工具调用与结果"),
    "mcp_tools" to CategoryLook("MCP工具", ContextColorRole.MCP, "已加载的 MCP 工具定义"),
    "system_tools" to CategoryLook("系统工具", ContextColorRole.TOOLS, "智能体内置工具的定义"),
    "system_prompt" to CategoryLook("系统提示", ContextColorRole.SYSTEM, "智能体的系统提示"),
    "skills" to CategoryLook("技能", ContextColorRole.OTHER, "已加载的技能说明"),
    "mcp_instructions" to CategoryLook("MCP 服务器说明", ContextColorRole.OTHER, "MCP 服务器附带的使用说明"),
    "memory_files" to CategoryLook("记忆文件", ContextColorRole.OTHER, "CLAUDE.md 等记忆文件"),
    "custom_agents" to CategoryLook("自定义智能体", ContextColorRole.OTHER),
    "autocompact_buffer" to CategoryLook("自动压缩缓冲区", ContextColorRole.BUFFER, "为自动压缩预留的空间"),
    "compact_buffer" to CategoryLook("自动压缩缓冲区", ContextColorRole.BUFFER, "为自动压缩预留的空间"),
    "free_space" to CategoryLook("可用空间", ContextColorRole.TRACK),
)

data class ContextCategoryRow(
    val id: String,
    val title: String,
    val colorRole: ContextColorRole,
    val hint: String?,
    val tokens: Long,
    val share: Double,
    val count: Int,
    val files: List<ContextFile>,
)

data class ContextBreakdown(
    val used: List<ContextCategoryRow>,
    val buffer: List<ContextCategoryRow>,
    val free: List<ContextCategoryRow>,
    val counted: List<ContextCategoryRow>,
)

/**
 * Breaks [ContextUsage.categoriesList] into the side panel's groups, leaving out
 * deferred categories (exact match with web's `breakdown` in `contextCategories.ts`).
 */
fun breakdownContext(usage: ContextUsage): ContextBreakdown {
    val size = usage.windowTokens.toDouble()
    fun toRow(c: ContextCategory): ContextCategoryRow {
        val look = CONTEXT_LOOKS[c.id] ?: CategoryLook(c.name.ifBlank { c.id }, ContextColorRole.OTHER)
        return ContextCategoryRow(
            id = c.id,
            title = look.title,
            colorRole = look.colorRole,
            hint = look.hint,
            tokens = c.tokens,
            share = if (size > 0.0) c.tokens / size else 0.0,
            count = c.count,
            files = c.filesList,
        )
    }
    fun ofKind(kind: ContextCategoryKind) = usage.categoriesList.filter { it.kind == kind }.map(::toRow)
    return ContextBreakdown(
        used = ofKind(ContextCategoryKind.CONTEXT_CATEGORY_KIND_USED),
        buffer = ofKind(ContextCategoryKind.CONTEXT_CATEGORY_KIND_BUFFER),
        free = ofKind(ContextCategoryKind.CONTEXT_CATEGORY_KIND_FREE),
        counted = usage.categoriesList
            .filter { it.kind != ContextCategoryKind.CONTEXT_CATEGORY_KIND_DEFERRED && it.count > 0 }
            .map(::toRow),
    )
}
