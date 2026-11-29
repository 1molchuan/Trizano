package top.onemolchuan.code.ui

import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mikepenz.markdown.m3.Markdown
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import molchuan.node.v1.Attachment
import molchuan.node.v1.FileChangeKind
import molchuan.node.v1.Item
import molchuan.node.v1.NoticeLevel
import molchuan.node.v1.Prompt
import molchuan.node.v1.PromptOption
import molchuan.node.v1.PromptOptionKind
import molchuan.node.v1.PromptState
import molchuan.node.v1.SessionHandoff
import molchuan.node.v1.TodoState
import molchuan.node.v1.ToolCall
import molchuan.node.v1.ToolStatus
import molchuan.node.v1.TurnEnd
import molchuan.node.v1.TurnOutcome
import molchuan.node.v1.UserMessage
import molchuan.node.v1.WatchCallback
import molchuan.node.v1.WatchOutcome
import top.onemolchuan.code.net.Hub

/**
 * One entry of a session's timeline. answer replies to a pending prompt,
 * with one answer per question for prompts that ask questions.
 */
@Composable
fun TimelineItem(
    hub: Hub,
    nodeId: String,
    item: Item,
    onOpenSession: ((targetNodeId: String, targetSession: String) -> Unit)? = null,
    answer: (Item, PromptOption, List<List<String>>) -> Unit,
) {
    when (item.bodyCase) {
        Item.BodyCase.USER -> UserBubble(hub, nodeId, item.user, onOpenSession)
        Item.BodyCase.TEXT -> Markdown(item.text.text, modifier = Modifier.fillMaxWidth())
        Item.BodyCase.REASONING -> Disclosure("思考", item.reasoning.streaming) {
            Text(item.reasoning.text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Item.BodyCase.TOOL -> ToolCard(item.tool)
        Item.BodyCase.PROMPT -> PromptCard(item.prompt) { option, answers -> answer(item, option, answers) }
        Item.BodyCase.TODOS -> Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            for (todo in item.todos.todosList) {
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
        Item.BodyCase.NOTICE -> {
            val color = when (item.notice.level) {
                NoticeLevel.NOTICE_LEVEL_ERROR -> MaterialTheme.colorScheme.error
                NoticeLevel.NOTICE_LEVEL_WARNING -> LocalExtra.current.warning
                else -> MaterialTheme.colorScheme.onSurfaceVariant
            }
            Text(item.notice.text, style = MaterialTheme.typography.bodySmall, color = color)
        }
        Item.BodyCase.TURN_END -> TurnEndLine(item.turnEnd)
        else -> {}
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
            AgentGlyph(handoff.sourceAgent)
            Text(handoff.sourceAgent, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
            Text("→", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            AgentGlyph(handoff.targetAgent)
            Text(handoff.targetAgent, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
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

@Composable
private fun UserBubble(
    hub: Hub,
    nodeId: String,
    user: UserMessage,
    onOpenSession: ((String, String) -> Unit)?,
) {
    if (user.watchCallbacksCount > 0) {
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            for (cb in user.watchCallbacksList) {
                WatchCallbackCard(nodeId, cb, onOpenSession)
            }
        }
        return
    }
    Column(
        Modifier.fillMaxWidth(),
        horizontalAlignment = Alignment.End,
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        if (user.attachmentsCount > 0) {
            FlowRow(
                Modifier.widthIn(max = 320.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                for (att in user.attachmentsList) {
                    if (att.mimeType.startsWith("image/")) {
                        AttachmentImage(hub, nodeId, att)
                    } else {
                        AttachmentChip(att)
                    }
                }
            }
        }
        if (user.text.isNotBlank()) {
            Text(
                formatDelegationText(user.text),
                Modifier.widthIn(max = 320.dp)
                    .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(18.dp))
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                style = MaterialTheme.typography.bodyLarge,
            )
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
private fun AttachmentChip(att: Attachment) {
    Row(
        Modifier
            .widthIn(max = 260.dp)
            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(12.dp))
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

@Composable
private fun AttachmentImage(hub: Hub, nodeId: String, att: Attachment) {
    var bitmap by remember(nodeId, att.id) { mutableStateOf<ImageBitmap?>(null) }
    var failed by remember(nodeId, att.id) { mutableStateOf(false) }
    var preview by remember { mutableStateOf(false) }

    LaunchedEffect(nodeId, att.id) {
        val decoded = runCatching {
            val bytes = hub.fetchAttachmentBytes(nodeId, att.id)
            withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, 1600) }
        }.getOrNull()
        if (decoded != null) bitmap = decoded else failed = true
    }

    if (failed) {
        AttachmentChip(att)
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
                .sizeIn(maxWidth = 220.dp, maxHeight = 180.dp)
                .clip(shape)
                .border(1.dp, MaterialTheme.colorScheme.outline, shape)
                .clickable { preview = true },
        )
    }
    if (preview && bitmap != null) {
        AlertDialog(
            onDismissRequest = { preview = false },
            title = { Text(att.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
            text = {
                Image(
                    bitmap = bitmap!!,
                    contentDescription = att.name,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxWidth().heightIn(max = 420.dp),
                )
            },
            confirmButton = { TextButton(onClick = { preview = false }) { Text("关闭") } },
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
private fun ToolCard(tool: ToolCall) {
    var open by rememberSaveable { mutableStateOf(false) }
    val extra = LocalExtra.current
    Column(
        Modifier.fillMaxWidth()
            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
            .animateContentSize(),
    ) {
        Row(
            Modifier.fillMaxWidth().clickable { open = !open }.padding(horizontal = 12.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            when (tool.status) {
                ToolStatus.TOOL_STATUS_RUNNING -> CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                ToolStatus.TOOL_STATUS_COMPLETED -> Icon(Icons.Filled.Check, null, Modifier.size(14.dp), tint = extra.success)
                ToolStatus.TOOL_STATUS_FAILED -> Icon(Icons.Filled.Close, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.error)
                else -> Icon(Icons.Filled.Warning, null, Modifier.size(14.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Text(tool.title.ifBlank { tool.name }, Modifier.weight(1f), style = Mono, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Icon(if (open) Icons.Filled.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (open) {
            Column(
                Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(bottomStart = 12.dp, bottomEnd = 12.dp)).padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (tool.hasShell()) Text("$ ${tool.shell.command}", style = Mono)
                for (change in tool.fileChanges.changesList) {
                    Text(
                        "${mapOf(FileChangeKind.FILE_CHANGE_KIND_ADD to "新增", FileChangeKind.FILE_CHANGE_KIND_DELETE to "删除").getOrDefault(change.kind, "修改")} ${change.path}",
                        style = MaterialTheme.typography.labelMedium,
                    )
                    Diff(change.unifiedDiff)
                }
                if (tool.output.isNotEmpty()) {
                    Text(
                        tool.output.takeLast(8_000),
                        Modifier.heightIn(max = 320.dp).horizontalScroll(rememberScrollState()),
                        style = Mono,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

@Composable
private fun Diff(diff: String) {
    val extra = LocalExtra.current
    Column(Modifier.horizontalScroll(rememberScrollState())) {
        for (line in diff.lines().take(400)) {
            val bg = when {
                line.startsWith("+") && !line.startsWith("+++") -> extra.diffAdd
                line.startsWith("-") && !line.startsWith("---") -> extra.diffRemove
                else -> Color.Transparent
            }
            Text(line, Modifier.background(bg), style = Mono)
        }
    }
}

@Composable
private fun PromptCard(prompt: Prompt, answer: (PromptOption, List<List<String>>) -> Unit) {
    val pending = prompt.state == PromptState.PROMPT_STATE_PENDING
    Column(
        Modifier.fillMaxWidth()
            .border(1.dp, if (pending) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(prompt.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        if (prompt.body.isNotBlank()) Markdown(prompt.body, modifier = Modifier.fillMaxWidth().heightIn(max = 280.dp))
        when {
            pending && prompt.questionsCount > 0 -> QuestionForm(prompt, answer)
            pending -> FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (option in prompt.optionsList) {
                    when (option.kind) {
                        PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE -> Button(onClick = { answer(option, emptyList()) }) { Text(option.label) }
                        PromptOptionKind.PROMPT_OPTION_KIND_DENY -> OutlinedButton(onClick = { answer(option, emptyList()) }) { Text(option.label) }
                        else -> FilledTonalButton(onClick = { answer(option, emptyList()) }) { Text(option.label) }
                    }
                }
            }
            else -> {
                val chosen = prompt.optionsList.firstOrNull { it.id == prompt.answerOption }?.label ?: prompt.answerText
                Muted(if (prompt.state == PromptState.PROMPT_STATE_CANCELED) "已取消" else "已回应：$chosen")
                for (q in prompt.questionsList.filter { it.answerCount > 0 }) Muted("${q.question}  ${q.answerList.joinToString("、")}")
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

private val DELEGATE_LINK_RE = Regex("""\[([^\]]+)]\(molchuan-delegate://[^)]+\)""")
private val SESSION_LINK_RE = Regex("""\[([^\]]+)]\(molchuan-session://[^)]+\)""")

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
