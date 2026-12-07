package top.onemolchuan.code.ui

import android.graphics.Bitmap
import android.util.LruCache
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.Build
import androidx.compose.material.icons.outlined.Cancel
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.DoNotDisturbOn
import androidx.compose.material.icons.outlined.Psychology
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import trizano.hub.v1.Node
import trizano.node.v1.Attachment
import trizano.node.v1.DiscussionEntry
import trizano.node.v1.DiscussionMode
import trizano.node.v1.FileChange
import trizano.node.v1.FileChangeKind
import trizano.node.v1.Item
import trizano.node.v1.NoticeLevel
import trizano.node.v1.PinnedKnowledge
import trizano.node.v1.Prompt
import trizano.node.v1.PromptKind
import trizano.node.v1.PromptOption
import trizano.node.v1.PromptOptionKind
import trizano.node.v1.PromptState
import trizano.node.v1.SessionHandoff
import trizano.node.v1.Task
import trizano.node.v1.TodoState
import trizano.node.v1.ToolCall
import trizano.node.v1.ToolStatus
import trizano.node.v1.TurnEnd
import trizano.node.v1.TurnOutcome
import trizano.node.v1.UserMessage
import trizano.node.v1.WatchCallback
import trizano.node.v1.WatchOutcome
import trizano.node.v1.getItemDetailsRequest
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.SubagentActivityKind
import top.onemolchuan.code.state.SubagentVisualState
import top.onemolchuan.code.state.formatTaskElapsed
import top.onemolchuan.code.state.formatTokens
import top.onemolchuan.code.state.isSubagentItem
import top.onemolchuan.code.state.liveSubagentActivity
import top.onemolchuan.code.state.resolveSubagentState
import top.onemolchuan.code.state.subagentRoleOf
import top.onemolchuan.code.state.taskEndMs
import top.onemolchuan.code.state.timestampMs

/** Groups consecutive tool calls into one collapsible block while keeping other items individual. */
sealed interface TimelineEntry {
    val key: String

    data class Single(val item: Item) : TimelineEntry {
        override val key: String get() = item.id
    }

    data class Tools(val items: List<Item>) : TimelineEntry {
        override val key: String get() = "tools:${items.first().id}"
    }
}

fun groupTimelineEntries(items: List<Item>): List<TimelineEntry> {
    val out = ArrayList<TimelineEntry>(items.size)
    val toolBuf = ArrayList<Item>()
    fun flush() {
        if (toolBuf.isNotEmpty()) {
            out += TimelineEntry.Tools(toolBuf.toList())
            toolBuf.clear()
        }
    }
    for (it in items) {
        if (it.parentToolId.isNotEmpty()) continue
        if (it.bodyCase == Item.BodyCase.BODY_NOT_SET) continue
        if (it.bodyCase == Item.BodyCase.TOOL && !isSubagentItem(it)) {
            toolBuf += it
        } else {
            flush()
            out += TimelineEntry.Single(it)
        }
    }
    flush()
    return out
}

/**
 * One entry of a session's timeline. [answer] replies to a pending prompt,
 * with per-question answers and optional freeform feedback text (e.g. plan revision notes).
 */
@Composable
fun TimelineItem(
    hub: Hub,
    nodeId: String,
    item: Item,
    workspace: String? = null,
    showThinking: Boolean = true,
    discussionMode: DiscussionMode? = null,
    tasksByToolItem: Map<String, Task> = emptyMap(),
    childrenByParent: Map<String, List<Item>> = emptyMap(),
    onOpenSession: ((targetNodeId: String, targetSession: String) -> Unit)? = null,
    onOpenFile: ((String) -> Unit)? = null,
    onSaveSynthesisAsPlan: (suspend (DiscussionEntry) -> Unit)? = null,
    onJumpToItem: ((String) -> Unit)? = null,
    onInspectTool: ((Item) -> Unit)? = null,
    onOpenSubagent: ((Item) -> Unit)? = null,
    onEditUser: ((Item) -> Unit)? = null,
    answer: (Item, PromptOption, List<List<String>>, String) -> Unit,
) {
    when (item.bodyCase) {
        Item.BodyCase.USER -> UserBubble(
            hub = hub,
            nodeId = nodeId,
            user = item.user,
            onOpenSession = onOpenSession,
            onEdit = onEditUser?.let { cb -> { cb(item) } },
        )
        Item.BodyCase.TEXT -> StreamingMd(
            text = item.text.text,
            streaming = item.text.streaming,
            modifier = Modifier.fillMaxWidth(),
            hub = hub,
            nodeId = nodeId,
            workspace = workspace,
        )
        Item.BodyCase.REASONING -> if (showThinking) {
            Disclosure("思考过程", item.reasoning.streaming) {
                Text(item.reasoning.text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Item.BodyCase.TOOL -> if (isSubagentItem(item)) {
            SubagentCard(
                item = item,
                call = item.tool,
                task = tasksByToolItem[item.id],
                children = childrenByParent[item.id].orEmpty(),
                onClick = { onOpenSubagent?.invoke(item) },
            )
        } else {
            ToolGroupCard(listOf(item), onInspect = onInspectTool ?: {})
        }
        Item.BodyCase.PROMPT -> PromptCard(item.prompt) { option, answers, feedback -> answer(item, option, answers, feedback) }
        Item.BodyCase.TODOS -> {
            val todos = item.todos.todosList
            val done = todos.count { it.state == TodoState.TODO_STATE_COMPLETED }
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(12.dp))
                    .background(MaterialTheme.colorScheme.surfaceContainer)
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                Text(
                    "本轮步骤（$done/${todos.size}）",
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                for (todo in todos) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        when (todo.state) {
                            TodoState.TODO_STATE_COMPLETED -> Icon(Icons.Filled.CheckCircle, null, Modifier.size(14.dp), tint = LocalExtra.current.success)
                            TodoState.TODO_STATE_IN_PROGRESS -> CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                            else -> Box(Modifier.size(12.dp).border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(50)))
                        }
                        Text(todo.text, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
        Item.BodyCase.NOTICE -> {
            val color = when (item.notice.level) {
                NoticeLevel.NOTICE_LEVEL_ERROR -> MaterialTheme.colorScheme.error
                NoticeLevel.NOTICE_LEVEL_WARNING -> LocalExtra.current.warning
                else -> MaterialTheme.colorScheme.onSurfaceVariant
            }
            Text(item.notice.text, style = MaterialTheme.typography.bodySmall, color = color)
        }
        Item.BodyCase.TURN_END -> TurnEndLine(item.turnEnd)
        Item.BodyCase.DISCUSSION -> DiscussionEntryCard(
            hub = hub,
            nodeId = nodeId,
            workspace = workspace,
            entry = item.discussion,
            mode = discussionMode!!,
            onOpenSession = onOpenSession,
            onSaveAsPlan = onSaveSynthesisAsPlan,
        )
        Item.BodyCase.DISCUSSION_PROGRESS -> DiscussionProgressCard(
            nodeId = nodeId,
            progress = item.discussionProgress,
            onOpenSession = onOpenSession,
        )
        Item.BodyCase.DISCUSSION_GRAPH -> DiscussionGraphCard(
            nodeId = nodeId,
            graph = item.discussionGraph,
            onJumpToItem = onJumpToItem ?: {},
            onOpenSession = onOpenSession,
            onOpenFile = onOpenFile,
        )
        else -> {}
    }
}

/**
 * Timeline card for a native subagent tool call; tapping opens its full detail view in the side panel.
 */
@Composable
fun SubagentCard(
    item: Item,
    call: ToolCall,
    task: Task?,
    children: List<Item>,
    onClick: () -> Unit,
) {
    val extra = LocalExtra.current
    val sub = if (call.hasSubagent()) call.subagent else null
    val visualState = resolveSubagentState(call, task)
    val running = visualState == SubagentVisualState.RUNNING
    val role = subagentRoleOf(call)
    val title = call.title.ifBlank { task?.title.orEmpty() }.ifBlank { role.ifBlank { "子代理" } }
    val childToolCount = children.count { it.bodyCase == Item.BodyCase.TOOL }
    val toolUses = maxOf(sub?.toolUses ?: 0, task?.toolUses ?: 0, childToolCount)
    val tokens = maxOf(sub?.tokens ?: 0L, task?.tokens ?: 0L)
    val background = sub?.background == true || task?.background == true
    val activity = remember(children, call, task) { liveSubagentActivity(children, call, task) }

    val startMs = when {
        task != null && task.hasCreateTime() -> timestampMs(task.createTime)
        item.hasCreateTime() -> timestampMs(item.createTime)
        else -> 0L
    }
    var nowMs by remember(item.id) { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(running, startMs) {
        if (!running || startMs <= 0L) return@LaunchedEffect
        while (true) {
            nowMs = System.currentTimeMillis()
            delay(1_000L)
        }
    }
    val elapsed = when {
        startMs <= 0L -> ""
        running -> formatTaskElapsed(startMs, nowMs)
        task != null && task.hasEndTime() -> formatTaskElapsed(startMs, taskEndMs(task))
        else -> ""
    }

    val borderColor = when (visualState) {
        SubagentVisualState.RUNNING -> MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
        SubagentVisualState.FAILED -> MaterialTheme.colorScheme.error.copy(alpha = 0.45f)
        else -> MaterialTheme.colorScheme.outlineVariant
    }
    val shape = RoundedCornerShape(14.dp)

    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, borderColor, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            when (visualState) {
                SubagentVisualState.RUNNING -> CircularProgressIndicator(
                    Modifier.size(14.dp),
                    strokeWidth = 1.8.dp,
                    color = MaterialTheme.colorScheme.primary,
                )
                SubagentVisualState.COMPLETED -> Icon(
                    Icons.Filled.CheckCircle,
                    contentDescription = "已完成",
                    modifier = Modifier.size(16.dp),
                    tint = extra.success,
                )
                SubagentVisualState.FAILED -> Icon(
                    Icons.Outlined.Cancel,
                    contentDescription = "失败",
                    modifier = Modifier.size(16.dp),
                    tint = MaterialTheme.colorScheme.error,
                )
                SubagentVisualState.CANCELED -> Icon(
                    Icons.Outlined.DoNotDisturbOn,
                    contentDescription = "已停止",
                    modifier = Modifier.size(16.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (role.isNotBlank()) {
                Text(
                    text = role,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(extra.chip)
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
            Text(
                text = title,
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Icon(
                Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = "查看子代理详情",
                modifier = Modifier.size(16.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        if (activity != null) {
            Row(
                Modifier.fillMaxWidth().padding(start = 22.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                val actIcon = when (activity.kind) {
                    SubagentActivityKind.THINKING -> Icons.Outlined.Psychology
                    SubagentActivityKind.TOOL -> Icons.Outlined.Build
                    else -> Icons.Outlined.SmartToy
                }
                Icon(
                    actIcon,
                    contentDescription = null,
                    modifier = Modifier.size(13.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = activity.text,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier
                        .weight(1f)
                        .then(
                            if (activity.live) Modifier.shimmer(extra.shimmerInk, extra.shimmerPeak, on = true)
                            else Modifier,
                        ),
                )
            }
        }

        val stats = buildList {
            if (toolUses > 0) add("$toolUses 次工具调用")
            if (tokens > 0L) add("${formatTokens(tokens)} tokens")
            if (elapsed.isNotEmpty()) add(elapsed)
            if (background) add("后台")
        }
        if (stats.isNotEmpty()) {
            Text(
                text = stats.joinToString(" · "),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(start = 22.dp),
            )
        }
    }
}

/**
 * Collapsible card for 1 or more consecutive tool calls; auto-expands while any tool is running,
 * and opens a full bottom-sheet detail inspector on tap.
 */
@Composable
fun ToolGroupCard(items: List<Item>, onInspect: (Item) -> Unit) {
    if (items.isEmpty()) return
    if (items.size == 1) {
        SingleToolRow(items.first().tool, onClick = { onInspect(items.first()) })
        return
    }
    val tools = remember(items) { items.map { it.tool } }
    val hasRunning = tools.any { it.status == ToolStatus.TOOL_STATUS_RUNNING }
    val hasFailed = tools.any { it.status == ToolStatus.TOOL_STATUS_FAILED }
    var open by rememberSaveable(tools.first().name, tools.size) { mutableStateOf(hasRunning) }
    LaunchedEffect(hasRunning) {
        if (hasRunning) open = true
    }
    val (adds, dels) = remember(tools) { sumToolDiffStats(tools) }
    val extra = LocalExtra.current
    val shape = RoundedCornerShape(12.dp)

    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .animateContentSize(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable { open = !open }
                .padding(horizontal = 12.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            when {
                hasRunning -> CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                hasFailed -> Icon(Icons.Filled.Close, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.error)
                else -> Icon(Icons.Filled.Check, null, Modifier.size(14.dp), tint = extra.success)
            }
            Text(
                "${tools.size} 次工具调用",
                Modifier.weight(1f),
                style = MaterialTheme.typography.labelMedium,
                fontWeight = FontWeight.Medium,
            )
            if (adds > 0 || dels > 0) {
                DiffStatBadge(adds, dels)
            }
            Icon(
                if (open) Icons.Filled.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                modifier = Modifier.size(16.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (open) {
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Column(Modifier.padding(vertical = 4.dp)) {
                for (item in items) {
                    CompactToolRow(item.tool, onClick = { onInspect(item) })
                }
            }
        }
    }
}

@Composable
private fun SingleToolRow(tool: ToolCall, onClick: () -> Unit) {
    val shape = RoundedCornerShape(12.dp)
    Box(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer),
    ) {
        CompactToolRow(tool, onClick = onClick)
    }
}

@Composable
private fun CompactToolRow(tool: ToolCall, onClick: () -> Unit) {
    val extra = LocalExtra.current
    val (adds, dels) = remember(tool) { sumToolDiffStats(listOf(tool)) }
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        when (tool.status) {
            ToolStatus.TOOL_STATUS_RUNNING -> CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
            ToolStatus.TOOL_STATUS_COMPLETED -> Icon(Icons.Filled.Check, null, Modifier.size(14.dp), tint = extra.success)
            ToolStatus.TOOL_STATUS_FAILED -> Icon(Icons.Filled.Close, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.error)
            else -> Icon(Icons.Filled.Warning, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Text(
            tool.title.ifBlank { tool.name },
            Modifier.weight(1f),
            style = Mono,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (adds > 0 || dels > 0) {
            DiffStatBadge(adds, dels)
        }
        Icon(
            Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = "查看详情",
            modifier = Modifier.size(15.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun DiffStatBadge(adds: Int, dels: Int) {
    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        if (adds > 0) Text("+$adds", style = MaterialTheme.typography.labelSmall, color = LocalExtra.current.success)
        if (dels > 0) Text("-$dels", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error)
    }
}

internal fun sumToolDiffStats(tools: List<ToolCall>): Pair<Int, Int> {
    var adds = 0
    var dels = 0
    for (tool in tools) {
        for (change in tool.fileChanges.changesList) {
            adds += change.additions
            dels += change.deletions
        }
    }
    return adds to dels
}

/** Matches the existing sheet output tail cap so Compose Text layout stays responsive. */
internal const val DETAIL_OUTPUT_MAX_CHARS = 12_000

/** Matches the node's maxToolOutputBytes; past this threshold the node stops pushing ItemDelta. */
internal const val MAX_STREAMED_TOOL_OUTPUT_BYTES = 256L * 1024L

internal sealed interface ToolDetailLoad {
    data object Idle : ToolDetailLoad
    data object Loading : ToolDetailLoad
    data class Loaded(val tool: ToolCall) : ToolDetailLoad
    data class Failed(val error: String) : ToolDetailLoad
}

internal sealed interface ToolOutputView {
    data object Empty : ToolOutputView
    data class Full(val text: String) : ToolOutputView
    data class Brief(
        val head: String,
        val tail: String,
        val omittedBytes: Long,
        val loading: Boolean,
        val error: String? = null,
    ) : ToolOutputView
}

internal sealed interface ToolDiffView {
    data object Empty : ToolDiffView
    data class Full(val unifiedDiff: String) : ToolDiffView
    data class Pending(
        val diffBytes: Long,
        val loading: Boolean,
        val error: String? = null,
    ) : ToolDiffView
}

internal data class ToolDetailView(
    val output: ToolOutputView,
    val diffs: List<Pair<FileChange, ToolDiffView>>,
)

internal fun hasBriefDiff(tool: ToolCall): Boolean =
    tool.fileChanges.changesList.any { it.diffBytes > 0L }

internal fun canKeepStreamedOutput(streamed: String?, tool: ToolCall): Boolean =
    streamed != null &&
        tool.outputTotalBytes > 0L &&
        tool.outputTotalBytes <= MAX_STREAMED_TOOL_OUTPUT_BYTES &&
        streamed.toByteArray().size.toLong() == tool.outputTotalBytes

internal fun resolveToolDetailView(
    tool: ToolCall,
    load: ToolDetailLoad,
    retainedOutput: String? = null,
): ToolDetailView {
    val active = if (load is ToolDetailLoad.Loaded) load.tool else tool
    val error = (load as? ToolDetailLoad.Failed)?.error
    val loading = error == null

    val output = when {
        active.outputTotalBytes > 0L && retainedOutput != null ->
            ToolOutputView.Full(retainedOutput.takeLast(DETAIL_OUTPUT_MAX_CHARS))
        active.outputTotalBytes > 0L -> {
            val headBytes = active.output.toByteArray().size.toLong()
            val tailBytes = active.outputTail.toByteArray().size.toLong()
            ToolOutputView.Brief(
                head = active.output,
                tail = active.outputTail,
                omittedBytes = (active.outputTotalBytes - headBytes - tailBytes).coerceAtLeast(0L),
                loading = loading,
                error = error,
            )
        }
        active.output.isNotEmpty() ->
            ToolOutputView.Full(active.output.takeLast(DETAIL_OUTPUT_MAX_CHARS))
        else -> ToolOutputView.Empty
    }

    val diffs = active.fileChanges.changesList.map { change ->
        val view = when {
            change.diffBytes > 0L -> ToolDiffView.Pending(
                diffBytes = change.diffBytes,
                loading = loading,
                error = error,
            )
            change.unifiedDiff.isNotBlank() -> ToolDiffView.Full(change.unifiedDiff)
            else -> ToolDiffView.Empty
        }
        change to view
    }

    return ToolDetailView(output = output, diffs = diffs)
}

/** Lazy bottom sheet showing full shell command, colored diffs, input, and output for a tool call. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ToolDetailSheet(
    hub: Hub,
    nodeId: String,
    node: Node?,
    sessionName: String,
    item: Item,
    onPreviewFile: ((String) -> Unit)? = null,
    onDismiss: () -> Unit,
) {
    val tool = item.tool
    val liveOutputRef = remember(item.id) { arrayOfNulls<String>(1) }
    if (tool.status == ToolStatus.TOOL_STATUS_RUNNING && tool.outputTotalBytes == 0L) {
        liveOutputRef[0] = tool.output
    }
    val keptOutput = if (canKeepStreamedOutput(liveOutputRef[0], tool)) liveOutputRef[0] else null
    val needsFetch = (tool.outputTotalBytes > 0L && keptOutput == null) || hasBriefDiff(tool)

    var load by remember(item.id) {
        mutableStateOf<ToolDetailLoad>(if (needsFetch) ToolDetailLoad.Loading else ToolDetailLoad.Idle)
    }
    var retryNonce by remember(item.id) { mutableIntStateOf(0) }

    LaunchedEffect(item.id, needsFetch, retryNonce) {
        if (!needsFetch || load is ToolDetailLoad.Loaded) return@LaunchedEffect
        load = ToolDetailLoad.Loading
        try {
            val res = hub.node(nodeId).sessions.getItemDetails(getItemDetailsRequest {
                this.session = sessionName
                itemIds += item.id
            }).getOrThrow()
            val full = res.itemsList.firstOrNull { it.id == item.id }?.takeIf { it.bodyCase == Item.BodyCase.TOOL }?.tool
            load = if (full != null) {
                ToolDetailLoad.Loaded(full)
            } else {
                ToolDetailLoad.Failed("节点未返回完整内容")
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            load = ToolDetailLoad.Failed(reason(e, node))
        }
    }

    val retry: () -> Unit = {
        load = ToolDetailLoad.Loading
        retryNonce++
    }
    val detailView = remember(tool, load, keptOutput) { resolveToolDetailView(tool, load, keptOutput) }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    tool.title.ifBlank { tool.name },
                    Modifier.weight(1f),
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (tool.hasShell() && tool.shell.command.isNotBlank()) {
                CodeBlockCard(language = "bash", code = tool.shell.command, wrap = true)
            }
            for ((change, diffView) in detailView.diffs) {
                val label = when (change.kind) {
                    FileChangeKind.FILE_CHANGE_KIND_ADD -> "新增"
                    FileChangeKind.FILE_CHANGE_KIND_DELETE -> "删除"
                    else -> "修改"
                }
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("$label ${change.path}", Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        if (onPreviewFile != null && change.kind != FileChangeKind.FILE_CHANGE_KIND_DELETE) {
                            PillChip(label = "预览文件", onClick = { onPreviewFile(change.path) })
                        }
                    }
                    when (diffView) {
                        ToolDiffView.Empty -> {}
                        is ToolDiffView.Full -> UnifiedDiffView(diffView.unifiedDiff, modifier = Modifier.heightIn(max = SHEET_DIFF_MAX_HEIGHT))
                        is ToolDiffView.Pending -> BriefDiffPlaceholder(diffView, onRetry = retry)
                    }
                }
            }
            if (tool.hasInput() && tool.input.fieldsCount > 0 && !tool.hasShell() && tool.fileChanges.changesCount == 0) {
                val inputText = tool.input.fieldsMap.entries.joinToString("\n") { (k, v) ->
                    val rendered = when (v.kindCase) {
                        com.google.protobuf.Value.KindCase.STRING_VALUE -> v.stringValue
                        com.google.protobuf.Value.KindCase.NUMBER_VALUE -> v.numberValue.toString()
                        com.google.protobuf.Value.KindCase.BOOL_VALUE -> v.boolValue.toString()
                        com.google.protobuf.Value.KindCase.NULL_VALUE -> "null"
                        else -> v.toString().trim()
                    }
                    "$k: $rendered"
                }
                CodeBlockCard(language = "input", code = inputText.take(6_000), wrap = true)
            }
            when (val outputView = detailView.output) {
                ToolOutputView.Empty -> {}
                is ToolOutputView.Full -> {
                    Text("输出", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    CodeBlockCard(language = "output", code = outputView.text)
                }
                is ToolOutputView.Brief -> {
                    Text("输出", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    BriefOutputCard(outputView, onRetry = retry)
                }
            }
            Spacer(Modifier.height(12.dp))
        }
    }
}

@Composable
private fun BriefOutputCard(view: ToolOutputView.Brief, onRetry: () -> Unit) {
    val cs = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(12.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, cs.outlineVariant, shape)
            .background(cs.surfaceContainer),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(cs.surfaceContainerHigh)
                .padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("output", style = MaterialTheme.typography.labelSmall, color = cs.onSurfaceVariant)
        }
        if (view.head.isNotEmpty()) {
            Text(
                text = view.head,
                modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(12.dp),
                style = Mono,
                color = cs.onSurface,
            )
        }
        BriefStatusRow(
            loading = view.loading,
            loadingText = "… 省略 ${formatBytes(view.omittedBytes)}，正在加载 …",
            error = view.error,
            onRetry = onRetry,
        )
        if (view.tail.isNotEmpty()) {
            Text(
                text = view.tail,
                modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(12.dp),
                style = Mono,
                color = cs.onSurface,
            )
        }
    }
}

@Composable
private fun BriefDiffPlaceholder(view: ToolDiffView.Pending, onRetry: () -> Unit) {
    val cs = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(12.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, cs.outlineVariant, shape)
            .background(cs.surfaceContainer),
    ) {
        BriefStatusRow(
            loading = view.loading,
            loadingText = "正在加载（共 ${formatBytes(view.diffBytes)}）…",
            error = view.error,
            onRetry = onRetry,
        )
    }
}

@Composable
private fun BriefStatusRow(
    loading: Boolean,
    loadingText: String,
    error: String?,
    onRetry: () -> Unit,
) {
    val cs = MaterialTheme.colorScheme
    val bg = if (error != null) cs.error.copy(alpha = 0.12f) else cs.surfaceContainerHigh
    Row(
        Modifier
            .fillMaxWidth()
            .background(bg)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (error != null) {
            Text(
                text = error,
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.labelSmall,
                color = cs.error,
            )
            TextButton(
                onClick = onRetry,
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
            ) {
                Text("重试", style = MaterialTheme.typography.labelSmall)
            }
        } else if (loading) {
            CircularProgressIndicator(Modifier.size(13.dp), strokeWidth = 1.6.dp)
            Text(
                text = loadingText,
                style = MaterialTheme.typography.labelSmall,
                color = cs.onSurfaceVariant,
            )
        }
    }
}

/** Collapsible Context Handoff banner shown at the top of a handed-off session. */
@Composable
fun HandoffBannerCard(
    nodeId: String,
    handoff: SessionHandoff,
    onOpenSource: ((targetNodeId: String, targetSession: String) -> Unit)? = null,
) {
    var open by rememberSaveable { mutableStateOf(false) }
    val srcNode = handoff.sourceNodeId.ifBlank { nodeId }
    Column(
        Modifier.fillMaxWidth()
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(14.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(14.dp))
            .padding(12.dp)
            .animateContentSize(),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            AgentBrandIcon(handoff.sourceAgent, 16.dp)
            Text(agentProductName(handoff.sourceAgent), style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
            Text("→", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            AgentBrandIcon(handoff.targetAgent, 16.dp)
            Text(agentProductName(handoff.targetAgent), style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
        }
        Muted(
            buildString {
                append("已交接第 ${handoff.cutoffTurn}/${handoff.sourceTotalTurns} 轮上下文（携带 ${handoff.includedTurns} 轮")
                if (handoff.omittedTurns > 0) append("，索引省略 ${handoff.omittedTurns} 轮")
                append("）")
            },
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (handoff.sourceSession.isNotBlank() && onOpenSource != null) {
                TextButton(onClick = { onOpenSource(srcNode, handoff.sourceSession) }) { Text("打开源会话") }
            }
            if (handoff.preview.isNotBlank()) {
                TextButton(onClick = { open = !open }) { Text(if (open) "收起预览" else "预览上下文") }
            }
        }
        if (open && handoff.preview.isNotBlank()) {
            Text(
                handoff.preview.take(4000),
                Modifier.fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surface, RoundedCornerShape(10.dp))
                    .padding(10.dp),
                style = Mono,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

private const val USER_BUBBLE_COLLAPSED_LINES = 4

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun UserBubble(
    hub: Hub,
    nodeId: String,
    user: UserMessage,
    onOpenSession: ((String, String) -> Unit)?,
    onEdit: (() -> Unit)? = null,
) {
    if (user.watchCallbacksCount > 0) {
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            for (cb in user.watchCallbacksList) {
                WatchCallbackCard(nodeId, cb, onOpenSession)
            }
        }
        return
    }
    val canCopy = user.text.isNotBlank()
    val hasMenu = onEdit != null || canCopy
    var menuOpen by remember { mutableStateOf(false) }
    val clipboard = LocalClipboardManager.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val haptic = LocalHapticFeedback.current
    val openMenu: (() -> Unit)? = if (hasMenu) {
        {
            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
            menuOpen = true
        }
    } else null

    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterEnd) {
        Column(
            horizontalAlignment = Alignment.End,
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (user.pinnedCount > 0) {
                FlowRow(
                    Modifier.widthIn(max = 320.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    for (pin in user.pinnedList) {
                        PinnedKnowledgePill(pin)
                    }
                }
            }
            if (user.attachmentsCount > 0) {
                FlowRow(
                    Modifier.widthIn(max = 320.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    for (att in user.attachmentsList) {
                        if (att.mimeType.startsWith("image/")) {
                            AttachmentImage(hub, nodeId, att, onLongClick = openMenu)
                        } else {
                            AttachmentChip(att, onLongClick = openMenu)
                        }
                    }
                }
            }
            if (user.text.isNotBlank()) {
                val extra = LocalExtra.current
                val formatted = remember(user.text) { formatDelegationText(user.text) }
                var expanded by rememberSaveable { mutableStateOf(false) }
                var overflowed by remember(user.text) { mutableStateOf(false) }
                Column(
                    Modifier.widthIn(max = 320.dp)
                        .clip(RoundedCornerShape(20.dp))
                        .background(extra.bubble)
                        .then(
                            if (openMenu != null) Modifier.combinedClickable(onClick = {}, onLongClick = openMenu)
                            else Modifier,
                        )
                        .animateContentSize()
                        .padding(horizontal = 15.dp, vertical = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        formatted,
                        style = MaterialTheme.typography.bodyLarge,
                        color = extra.bubbleText,
                        maxLines = if (expanded) Int.MAX_VALUE else USER_BUBBLE_COLLAPSED_LINES,
                        overflow = TextOverflow.Ellipsis,
                        onTextLayout = { result ->
                            if (!expanded) overflowed = result.hasVisualOverflow
                        },
                    )
                    if (overflowed || expanded) {
                        Text(
                            if (expanded) "收起" else "展开",
                            Modifier.align(Alignment.End)
                                .clip(RoundedCornerShape(6.dp))
                                .clickable { expanded = !expanded }
                                .padding(horizontal = 4.dp, vertical = 2.dp),
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Medium,
                            color = extra.bubbleText.copy(alpha = 0.8f),
                        )
                    }
                }
            }
        }
        if (hasMenu) {
            DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                if (onEdit != null) {
                    DropdownMenuItem(
                        text = { Text("编辑") },
                        leadingIcon = { Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(18.dp)) },
                        onClick = {
                            menuOpen = false
                            onEdit()
                        },
                    )
                }
                if (canCopy) {
                    DropdownMenuItem(
                        text = { Text("复制") },
                        leadingIcon = { Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(18.dp)) },
                        onClick = {
                            menuOpen = false
                            clipboard.setText(AnnotatedString(user.text))
                            scope.launch { snackbar.showSnackbar("已复制") }
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun WatchCallbackCard(
    nodeId: String,
    cb: WatchCallback,
    onOpenSession: ((String, String) -> Unit)?,
) {
    val targetNode = cb.nodeId.ifBlank { nodeId }
    val statusLabel = when (cb.outcome) {
        WatchOutcome.WATCH_OUTCOME_COMPLETED -> "已完成"
        WatchOutcome.WATCH_OUTCOME_FAILED -> "失败"
        WatchOutcome.WATCH_OUTCOME_INTERRUPTED -> "已中断"
        WatchOutcome.WATCH_OUTCOME_NEEDS_INPUT -> "等待回答"
        WatchOutcome.WATCH_OUTCOME_TIMED_OUT -> "超时"
        WatchOutcome.WATCH_OUTCOME_STALLED -> "长时间无进展"
        else -> "已更新"
    }
    Row(
        Modifier.fillMaxWidth()
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(14.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(14.dp))
            .clickable(enabled = cb.session.isNotBlank() && onOpenSession != null) {
                onOpenSession?.invoke(targetNode, cb.session)
            }
            .padding(horizontal = 12.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(Icons.Filled.Notifications, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.primary)
        if (cb.agent.isNotBlank()) AgentGlyph(cb.agent)
        Column(Modifier.weight(1f)) {
            Text(cb.title.ifBlank { cb.session }, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium)
            val sub = if (cb.note.isNotBlank()) "$statusLabel · ${cb.note}" else statusLabel
            Muted(sub)
        }
        if (cb.session.isNotBlank() && onOpenSession != null) {
            Text("打开", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
        }
    }
}

@Composable
private fun PinnedKnowledgePill(pin: PinnedKnowledge) {
    val extra = LocalExtra.current
    val fg = if (pin.attached) extra.clayEmphasized else MaterialTheme.colorScheme.onSurfaceVariant
    val bg = if (pin.attached) extra.clay.copy(alpha = 0.14f) else extra.chip
    val border = if (pin.attached) extra.clay.copy(alpha = 0.30f) else extra.rule
    Row(
        Modifier
            .widthIn(max = 260.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(bg)
            .border(1.dp, border, RoundedCornerShape(999.dp))
            .padding(horizontal = 9.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(Icons.Outlined.PushPin, contentDescription = null, modifier = Modifier.size(12.dp), tint = fg)
        Text(
            text = pin.title.ifBlank { pin.name },
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            style = MaterialTheme.typography.labelSmall,
            color = fg,
            textDecoration = if (pin.attached) TextDecoration.None else TextDecoration.LineThrough,
        )
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AttachmentChip(att: Attachment, onLongClick: (() -> Unit)? = null) {
    Row(
        Modifier
            .widthIn(max = 260.dp)
            .clip(RoundedCornerShape(12.dp))
            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .then(if (onLongClick != null) Modifier.combinedClickable(onClick = {}, onLongClick = onLongClick) else Modifier)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            att.name,
            Modifier.weight(1f, fill = false),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            style = MaterialTheme.typography.bodySmall,
        )
        if (att.size > 0) {
            Text(
                formatBytes(att.size),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

// 16 MiB holds ~20-40 timeline thumbnails at display density without pressuring the app heap.
private const val ATTACHMENT_THUMB_CACHE_BYTES = 16 * 1024 * 1024
// Matches AttachmentImage's maxWidth (220dp) so thumbnails decode at ~1:1 screen pixel density.
private val ATTACHMENT_THUMB_MAX_DP = 220.dp
// Fullscreen preview ceiling matching ImageViewer.kt so pinch-zoom stays crisp without holding raw 12MP photos.
private const val ATTACHMENT_FULL_MAX_DIM = 2048
// Bounds embedded diff height inside the scrollable bottom sheet (~half a phone screen) so LazyColumn gets finite constraints.
private val SHEET_DIFF_MAX_HEIGHT = 420.dp

private class CachedThumb(val image: ImageBitmap, val byteCount: Int)

private object AttachmentThumbCache {
    private val cache = object : LruCache<String, CachedThumb>(ATTACHMENT_THUMB_CACHE_BYTES) {
        override fun sizeOf(key: String, value: CachedThumb): Int = value.byteCount
    }

    fun get(key: String): ImageBitmap? = cache.get(key)?.image

    fun put(key: String, bitmap: Bitmap): ImageBitmap {
        val img = bitmap.asImageBitmap()
        cache.put(key, CachedThumb(img, bitmap.allocationByteCount))
        return img
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AttachmentImage(hub: Hub, nodeId: String, att: Attachment, onLongClick: (() -> Unit)? = null) {
    val thumbMaxPx = with(LocalDensity.current) { ATTACHMENT_THUMB_MAX_DP.roundToPx() }
    val cacheKey = "$nodeId:${att.id}:$thumbMaxPx"
    var bitmap by remember(cacheKey) { mutableStateOf(AttachmentThumbCache.get(cacheKey)) }
    var failed by remember(cacheKey) { mutableStateOf(false) }
    var preview by remember { mutableStateOf(false) }
    var fullBitmap by remember(nodeId, att.id) { mutableStateOf<ImageBitmap?>(null) }

    LaunchedEffect(cacheKey) {
        if (bitmap != null) return@LaunchedEffect
        val decoded = runCatching {
            val bytes = hub.fetchAttachmentBytes(nodeId, att.id)
            withContext(Dispatchers.Default) {
                decodeSampledAndroidBitmap(bytes, thumbMaxPx)?.let { AttachmentThumbCache.put(cacheKey, it) }
            }
        }.getOrNull()
        if (decoded != null) bitmap = decoded else failed = true
    }

    LaunchedEffect(preview, nodeId, att.id) {
        if (!preview) {
            fullBitmap = null
            return@LaunchedEffect
        }
        val decoded = runCatching {
            val bytes = hub.fetchAttachmentBytes(nodeId, att.id)
            withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, ATTACHMENT_FULL_MAX_DIM) }
        }.getOrNull()
        if (decoded != null) fullBitmap = decoded
    }

    if (failed) {
        AttachmentChip(att, onLongClick = onLongClick)
        return
    }
    val shape = RoundedCornerShape(12.dp)
    if (bitmap == null) {
        Box(
            Modifier.size(88.dp).clip(shape).border(1.dp, MaterialTheme.colorScheme.outline, shape),
            contentAlignment = Alignment.Center,
        ) { CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 1.5.dp) }
    } else {
        Image(
            bitmap = bitmap!!,
            contentDescription = att.name,
            contentScale = ContentScale.Crop,
            modifier = Modifier
                .sizeIn(maxWidth = ATTACHMENT_THUMB_MAX_DP, maxHeight = 180.dp)
                .clip(shape)
                .border(1.dp, MaterialTheme.colorScheme.outline, shape)
                .combinedClickable(onClick = { preview = true }, onLongClick = onLongClick),
        )
    }
    if (preview && bitmap != null) {
        FullscreenImageDialog(
            title = att.name,
            bitmap = fullBitmap ?: bitmap!!,
            onDismiss = { preview = false },
        )
    }
}

/** A labelled block that opens to show what is inside. */
@Composable
private fun Disclosure(label: String, busy: Boolean, content: @Composable () -> Unit) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.animateContentSize()) {
        Row(Modifier.clickable { open = !open }.padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Icon(if (open) Icons.Filled.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (busy) CircularProgressIndicator(Modifier.size(10.dp), strokeWidth = 1.5.dp)
        }
        if (open) Box(Modifier.padding(start = 20.dp, top = 4.dp)) { content() }
    }
}

@Composable
private fun Diff(diff: String) {
    val extra = LocalExtra.current
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .horizontalScroll(rememberScrollState())
            .padding(8.dp),
    ) {
        for (line in diff.lines().take(400)) {
            val bg = when {
                line.startsWith("+") && !line.startsWith("+++") -> extra.diffAdd
                line.startsWith("-") && !line.startsWith("---") -> extra.diffRemove
                else -> Color.Transparent
            }
            Text(line, Modifier.background(bg), style = Mono, color = MaterialTheme.colorScheme.onSurface)
        }
    }
}

@Composable
private fun PromptCard(prompt: Prompt, answer: (PromptOption, List<List<String>>, String) -> Unit) {
    val pending = prompt.state == PromptState.PROMPT_STATE_PENDING
    val shape = RoundedCornerShape(14.dp)
    Column(
        Modifier.fillMaxWidth()
            .border(1.dp, if (pending) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer, shape)
            .padding(14.dp)
            .animateContentSize(),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(prompt.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        if (prompt.body.isNotBlank()) {
            Box(Modifier.fillMaxWidth().heightIn(max = 280.dp).verticalScroll(rememberScrollState())) {
                StreamingMd(prompt.body, streaming = false, modifier = Modifier.fillMaxWidth())
            }
        }
        when {
            pending && prompt.questionsCount > 0 -> QuestionForm(prompt) { opt, ans -> answer(opt, ans, "") }
            pending && prompt.kind == PromptKind.PROMPT_KIND_PLAN -> PlanApprovalForm(prompt, answer)
            pending -> ApprovalActions(prompt) { opt -> answer(opt, emptyList(), "") }
            else -> {
                val chosen = prompt.optionsList.firstOrNull { it.id == prompt.answerOption }?.label ?: prompt.answerText
                Muted(if (prompt.state == PromptState.PROMPT_STATE_CANCELED) "已取消" else "已回应：$chosen")
                if (prompt.answerText.isNotBlank() && prompt.answerText != chosen) {
                    Muted("反馈：${prompt.answerText}")
                }
                for (q in prompt.questionsList.filter { it.answerCount > 0 }) Muted("${q.question}  ${q.answerList.joinToString("、")}")
            }
        }
    }
}

/**
 * Plan approval card with a feedback input field: typing revision notes dynamically switches
 * the secondary button to "要求修改…" and submits the note into AnswerPromptRequest.text.
 */
@Composable
private fun PlanApprovalForm(
    prompt: Prompt,
    answer: (PromptOption, List<List<String>>, String) -> Unit,
) {
    var feedback by remember(prompt.title, prompt.body) { mutableStateOf("") }
    var moreOpen by remember { mutableStateOf(false) }
    val allowOnce = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE }
        ?: prompt.optionsList.firstOrNull { it.kind != PromptOptionKind.PROMPT_OPTION_KIND_DENY }
    val deny = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_DENY }
    val extraAllows = prompt.optionsList.filter { it != allowOnce && it != deny }

    OutlinedTextField(
        value = feedback,
        onValueChange = { feedback = it },
        placeholder = { Text("计划反馈（选填，填写后可要求智能体按意见修改）") },
        minLines = 1,
        maxLines = 3,
        modifier = Modifier.fillMaxWidth(),
    )
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (deny != null) {
            OutlinedButton(
                onClick = { answer(deny, emptyList(), feedback.trim()) },
                modifier = Modifier.weight(1f),
            ) {
                Text(if (feedback.isNotBlank()) "要求修改…" else deny.label, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (allowOnce != null) {
            SplitPrimaryButton(
                label = allowOnce.label,
                hasMore = extraAllows.isNotEmpty(),
                moreOpen = moreOpen,
                onPrimary = { answer(allowOnce, emptyList(), feedback.trim()) },
                onToggleMore = { moreOpen = !moreOpen },
                modifier = Modifier.weight(1.2f),
            )
        }
    }
    AnimatedVisibility(visible = moreOpen && extraAllows.isNotEmpty()) {
        MoreChoicesCard(extraAllows) { opt -> answer(opt, emptyList(), feedback.trim()) }
    }
}

/**
 * Split approval controls keeping lasting "always allow" grants off the primary mistap path:
 * [Deny]  [Allow Once | ▾]  -> expands [MoreChoicesCard] below.
 */
@Composable
private fun ApprovalActions(prompt: Prompt, onPick: (PromptOption) -> Unit) {
    val allowOnce = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE }
    val deny = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_DENY }
    val more = prompt.optionsList.filter { it != allowOnce && it != deny }
    var moreOpen by remember { mutableStateOf(false) }

    if (allowOnce != null && (deny != null || more.isNotEmpty())) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (deny != null) {
                OutlinedButton(
                    onClick = { onPick(deny) },
                    modifier = Modifier.weight(1f),
                ) {
                    Text(deny.label, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            SplitPrimaryButton(
                label = allowOnce.label,
                hasMore = more.isNotEmpty(),
                moreOpen = moreOpen,
                onPrimary = { onPick(allowOnce) },
                onToggleMore = { moreOpen = !moreOpen },
                modifier = Modifier.weight(1.25f),
            )
        }
        AnimatedVisibility(visible = moreOpen && more.isNotEmpty()) {
            MoreChoicesCard(more, onPick)
        }
        return
    }

    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        for (option in prompt.optionsList) {
            when (option.kind) {
                PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE -> Button(onClick = { onPick(option) }) { Text(option.label) }
                PromptOptionKind.PROMPT_OPTION_KIND_DENY -> OutlinedButton(onClick = { onPick(option) }) { Text(option.label) }
                else -> FilledTonalButton(onClick = { onPick(option) }) { Text(option.label) }
            }
        }
    }
}

@Composable
private fun SplitPrimaryButton(
    label: String,
    hasMore: Boolean,
    moreOpen: Boolean,
    onPrimary: () -> Unit,
    onToggleMore: () -> Unit,
    modifier: Modifier = Modifier,
) {
    if (!hasMore) {
        Button(onClick = onPrimary, modifier = modifier) {
            Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        return
    }
    Row(modifier = modifier.height(40.dp)) {
        Button(
            onClick = onPrimary,
            shape = RoundedCornerShape(topStart = 20.dp, bottomStart = 20.dp, topEnd = 2.dp, bottomEnd = 2.dp),
            contentPadding = PaddingValues(horizontal = 12.dp),
            modifier = Modifier.weight(1f).fillMaxHeight(),
        ) {
            Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.width(1.5.dp))
        Button(
            onClick = onToggleMore,
            shape = RoundedCornerShape(topStart = 2.dp, bottomStart = 2.dp, topEnd = 20.dp, bottomEnd = 20.dp),
            contentPadding = PaddingValues(horizontal = 8.dp),
            colors = ButtonDefaults.buttonColors(
                containerColor = if (moreOpen) MaterialTheme.colorScheme.primary.copy(alpha = 0.85f) else MaterialTheme.colorScheme.primary,
            ),
            modifier = Modifier.width(38.dp).fillMaxHeight(),
        ) {
            Icon(Icons.Filled.ArrowDropDown, contentDescription = "更多选项", modifier = Modifier.size(18.dp))
        }
    }
}

@Composable
private fun MoreChoicesCard(options: List<PromptOption>, onPick: (PromptOption) -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Column(
        Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
            .background(MaterialTheme.colorScheme.surface)
            .padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Text("持久授权或更多方式", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        for (option in options) {
            FilledTonalButton(
                onClick = { onPick(option) },
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(option.label, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/** The agent's questions, each answered by its choices or in the person's own words. */
@Composable
private fun QuestionForm(prompt: Prompt, answer: (PromptOption, List<List<String>>) -> Unit) {
    val chosen = remember(prompt) { prompt.questionsList.map { mutableStateListOf<String>() } }
    val own = remember(prompt) { prompt.questionsList.map { mutableStateOf("") } }
    val answers = prompt.questionsList.indices.map { i ->
        val typed = own[i].value.trim()
        when {
            prompt.questionsList[i].multiSelect -> buildList {
                addAll(chosen[i])
                if (typed.isNotEmpty()) add(typed)
            }
            typed.isNotEmpty() -> listOf(typed)
            else -> chosen[i].toList()
        }
    }
    for ((i, q) in prompt.questionsList.withIndex()) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                buildString {
                    if (q.header.isNotBlank()) append("${q.header} · ")
                    append(q.question)
                    if (q.multiSelect) append("（可多选）")
                    if (q.optional) append("（选填）")
                },
                style = MaterialTheme.typography.bodyMedium,
            )
            if (q.choicesCount > 0) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    for (choice in q.choicesList) {
                        val isSelected = if (q.multiSelect) {
                            choice.label in chosen[i]
                        } else {
                            choice.label in chosen[i] && own[i].value.isBlank()
                        }
                        FilterChip(
                            selected = isSelected,
                            onClick = {
                                val labels = chosen[i]
                                when {
                                    !q.multiSelect -> {
                                        labels.clear()
                                        labels += choice.label
                                        own[i].value = ""
                                    }
                                    choice.label in labels -> labels -= choice.label
                                    else -> labels += choice.label
                                }
                            },
                            label = { Text(choice.label) },
                        )
                    }
                }
            }
            OutlinedTextField(
                value = own[i].value,
                onValueChange = { own[i].value = it },
                placeholder = { Text(if (q.choicesCount > 0) "或者用自己的话回答" else "输入回答") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    val submit = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE }
        ?: prompt.optionsList.firstOrNull { it.kind != PromptOptionKind.PROMPT_OPTION_KIND_DENY }
    val decline = prompt.optionsList.firstOrNull { it.kind == PromptOptionKind.PROMPT_OPTION_KIND_DENY }
    val ready = prompt.questionsList.indices.all { i -> prompt.questionsList[i].optional || answers[i].isNotEmpty() }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        if (submit != null) {
            Button(onClick = { answer(submit, answers) }, enabled = ready) { Text(submit.label) }
        }
        if (decline != null) {
            OutlinedButton(onClick = { answer(decline, emptyList()) }) { Text(decline.label) }
        }
    }
}

private val DELEGATE_LINK_RE = Regex("""\[([^\]]+)]\(trizano-delegate://[^)]+\)""")
private val SESSION_LINK_RE = Regex("""\[([^\]]+)]\(trizano-session://[^)]+\)""")

private fun formatDelegationText(raw: String): String = raw
    .replace(DELEGATE_LINK_RE) { m ->
        val label = m.groupValues[1]
        if (label.startsWith("#")) label else "#$label"
    }
    .replace(SESSION_LINK_RE) { m ->
        val label = m.groupValues[1]
        if (label.startsWith("@")) label else "@$label"
    }

@Composable
private fun TurnEndLine(end: TurnEnd) {
    val secs = if (end.hasDuration()) end.duration.seconds else 0L
    val durText = when {
        secs >= 3600 -> "${secs / 3600}小时${(secs % 3600) / 60}分"
        secs >= 60 -> "${secs / 60}分${secs % 60}秒"
        secs > 0 -> "${secs}秒"
        else -> ""
    }
    val parts = buildList {
        when (end.outcome) {
            TurnOutcome.TURN_OUTCOME_INTERRUPTED -> add(if (durText.isNotEmpty()) "已在 $durText 后停止" else "已停止")
            TurnOutcome.TURN_OUTCOME_FAILED -> add(if (durText.isNotEmpty()) "失败（$durText）" else "失败")
            else -> if (durText.isNotEmpty()) add("已工作 $durText")
        }
        if (end.outputTokensPerSec > 0) add("%.1f tok/s".format(end.outputTokensPerSec))
        if (end.costUsd > 0) add(if (end.costUsd < 0.01) "$%.4f".format(end.costUsd) else "$%.2f".format(end.costUsd))
    }
    if (parts.isEmpty()) return
    Muted(parts.joinToString(" · "), Modifier.padding(horizontal = 4.dp, vertical = 2.dp))
}
