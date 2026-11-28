package top.onemolchuan.code.ui

import androidx.compose.animation.animateContentSize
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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.mikepenz.markdown.m3.Markdown
import molchuan.node.v1.FileChangeKind
import molchuan.node.v1.Item
import molchuan.node.v1.Prompt
import molchuan.node.v1.PromptOption
import molchuan.node.v1.PromptOptionKind
import molchuan.node.v1.PromptState
import molchuan.node.v1.TodoState
import molchuan.node.v1.ToolCall
import molchuan.node.v1.ToolStatus

/** One entry of a session's timeline. answer replies to a pending prompt. */
@Composable
fun TimelineItem(item: Item, answer: (Item, PromptOption) -> Unit) {
    when (item.bodyCase) {
        Item.BodyCase.USER -> UserBubble(item.user.text)
        Item.BodyCase.TEXT -> Markdown(item.text.text, modifier = Modifier.fillMaxWidth())
        Item.BodyCase.REASONING -> Disclosure("思考", item.reasoning.streaming) {
            Text(item.reasoning.text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Item.BodyCase.TOOL -> ToolCard(item.tool)
        Item.BodyCase.PROMPT -> PromptCard(item.prompt) { answer(item, it) }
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
        Item.BodyCase.NOTICE -> Muted(item.notice.text)
        else -> {}
    }
}

@Composable
private fun UserBubble(text: String) {
    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterEnd) {
        Text(
            text,
            Modifier.widthIn(max = 320.dp)
                .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(18.dp))
                .padding(horizontal = 14.dp, vertical = 9.dp),
            style = MaterialTheme.typography.bodyLarge,
        )
    }
}

/** A labelled block that opens to show what is inside. */
@Composable
private fun Disclosure(label: String, busy: Boolean, content: @Composable () -> Unit) {
    var open by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.animateContentSize()) {
        Row(Modifier.clickable { open = !open }.padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Icon(if (open) Icons.Filled.KeyboardArrowDown else Icons.Filled.KeyboardArrowRight, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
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
            Icon(if (open) Icons.Filled.KeyboardArrowDown else Icons.Filled.KeyboardArrowRight, null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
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
private fun PromptCard(prompt: Prompt, answer: (PromptOption) -> Unit) {
    val pending = prompt.state == PromptState.PROMPT_STATE_PENDING
    Column(
        Modifier.fillMaxWidth()
            .border(1.dp, if (pending) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(prompt.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
        if (prompt.body.isNotBlank()) Markdown(prompt.body, modifier = Modifier.fillMaxWidth().heightIn(max = 280.dp))
        if (pending) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (option in prompt.optionsList) {
                    when (option.kind) {
                        PromptOptionKind.PROMPT_OPTION_KIND_ALLOW_ONCE -> Button(onClick = { answer(option) }) { Text(option.label) }
                        PromptOptionKind.PROMPT_OPTION_KIND_DENY -> OutlinedButton(onClick = { answer(option) }) { Text(option.label) }
                        else -> FilledTonalButton(onClick = { answer(option) }) { Text(option.label) }
                    }
                }
            }
        } else {
            val chosen = prompt.optionsList.firstOrNull { it.id == prompt.answerOption }?.label ?: prompt.answerText
            Muted(if (prompt.state == PromptState.PROMPT_STATE_CANCELED) "已取消" else "已回应：$chosen")
        }
    }
}
