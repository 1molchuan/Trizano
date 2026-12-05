package top.onemolchuan.code.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.BookmarkAdd
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import trizano.node.v1.Agent
import trizano.node.v1.DiscussionConfig
import trizano.node.v1.DiscussionEntry
import trizano.node.v1.DiscussionEntryKind
import trizano.node.v1.DiscussionGraph
import trizano.node.v1.DiscussionMode
import trizano.node.v1.DiscussionModeInfo
import trizano.node.v1.DiscussionProgress
import trizano.node.v1.DiscussionRole
import trizano.node.v1.DiscussionVoteStatus
import trizano.node.v1.Item
import trizano.node.v1.Session
import trizano.node.v1.SessionState
import trizano.node.v1.discussionConfig
import trizano.node.v1.discussionParticipant
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.NodeData

const val DISCUSSION_AGENT_ID = "discussion"

const val AUTHOR_MODE_PROMPT =
    "先运行 `\"\$TRIZANO_CLI\" discuss modes --guide` 了解写法，再在 `.trizano/` 下新增一个讨论模式：（在这里描述你想要的玩法）。写完运行 `\"\$TRIZANO_CLI\" discuss modes --check` 和 `\"\$TRIZANO_CLI\" discuss modes --dry-run <id>`，直到都通过。"

fun editDiscussionModePrompt(modeId: String, isBuiltin: Boolean): String = if (isBuiltin) {
    "先运行 `\"\$TRIZANO_CLI\" discuss modes --guide` 了解写法，先在 `.trizano/` 下为内置模式 $modeId 创建同 id 的覆盖版，再修改 `.trizano/` 下 id 为 $modeId 的讨论模式：（在这里描述要改什么）。改完运行 `\"\$TRIZANO_CLI\" discuss modes --check` 和 `\"\$TRIZANO_CLI\" discuss modes --dry-run $modeId`，直到都通过。"
} else {
    "先运行 `\"\$TRIZANO_CLI\" discuss modes --guide` 了解写法，再修改 `.trizano/` 下 id 为 $modeId 的讨论模式：（在这里描述要改什么）。改完运行 `\"\$TRIZANO_CLI\" discuss modes --check` 和 `\"\$TRIZANO_CLI\" discuss modes --dry-run $modeId`，直到都通过。"
}

private val BUILTIN_FIELD_KEYS = setOf("STANCE", "CONFIDENCE", "STATUS")

fun isDiscussionSession(session: Session?): Boolean = session?.agent == DISCUSSION_AGENT_ID

fun discussionModeSourceLabel(source: String, overridesBuiltin: Boolean = false): String = when {
    source == "workspace" && overridesBuiltin -> "已自定义"
    source == "builtin" -> "内置"
    source == "user" -> "用户"
    source == "workspace" -> "仓库"
    else -> source
}

fun discussionModeCanEdit(mode: DiscussionMode): Boolean = mode.rolesList.any { it.canEdit }

fun discussionRoleScopedWrite(role: DiscussionRole): Boolean = !role.canEdit && role.writeCount > 0

fun discussionModeScopedWrite(mode: DiscussionMode): Boolean =
    !discussionModeCanEdit(mode) && mode.rolesList.any(::discussionRoleScopedWrite)

fun maxRoundsCapForMode(mode: DiscussionMode): Int = maxOf(16, mode.defaults.maxRounds)

/** Picks [base], or `base #2`, `base #3`, ... skipping any name already present in [usedNames]. */
fun uniqueDiscussionName(base: String, usedNames: Set<String>): String {
    if (base !in usedNames) return base
    var n = 2
    while ("$base #$n" in usedNames) n++
    return "$base #$n"
}

fun discussionRoleLabel(mode: DiscussionMode, roleId: String): String =
    mode.rolesList.firstOrNull { it.id == roleId }?.label?.ifBlank { roleId } ?: roleId

fun discussionEntryKindLabel(kind: DiscussionEntryKind): String = when (kind) {
    DiscussionEntryKind.DISCUSSION_ENTRY_KIND_BLIND -> "独立盲答"
    DiscussionEntryKind.DISCUSSION_ENTRY_KIND_CROSS_EXAMINE -> "交叉质询"
    DiscussionEntryKind.DISCUSSION_ENTRY_KIND_VOTE -> "投票表态"
    DiscussionEntryKind.DISCUSSION_ENTRY_KIND_SYNTHESIS -> "主席总结"
    else -> "发言"
}

fun discussionEntryStageLabel(entry: DiscussionEntry): String =
    entry.stageName.ifBlank { discussionEntryKindLabel(entry.kind) }

/** Returns parsed output fields other than the three dedicated stance/confidence/status capsules. */
fun discussionExtraFields(entry: DiscussionEntry): List<Pair<String, String>> =
    entry.fieldsMap.entries
        .filter { it.key.uppercase() !in BUILTIN_FIELD_KEYS }
        .sortedBy { it.key }
        .map { it.key to it.value }

fun discussionConfidenceLabel(confidence: String): String = when (confidence.lowercase()) {
    "high" -> "高置信"
    "medium" -> "中置信"
    "low" -> "低置信"
    else -> ""
}

fun discussionVoteStatusLabel(status: DiscussionVoteStatus): String = when (status) {
    DiscussionVoteStatus.DISCUSSION_VOTE_STATUS_PASS -> "PASS"
    DiscussionVoteStatus.DISCUSSION_VOTE_STATUS_BLOCKED -> "阻塞"
    else -> ""
}

fun discussionParticipantStateLabel(state: String): String = when (state) {
    "running" -> "分析中"
    "needs_input" -> "待批准"
    "stalled" -> "可能卡住"
    "done" -> "已完成"
    "failed" -> "失败"
    "skipped" -> "已跳过"
    else -> state.ifBlank { "空闲" }
}

data class DraftDiscussionParticipant(
    val id: String,
    val name: String,
    val agent: String,
    val model: String,
    val role: String,
)

/** Builds the DiscussionConfig payload shared by CreateSession and PreviewDiscussion. */
fun buildDiscussionConfig(
    presetId: String,
    maxRounds: Int,
    chairId: String,
    participants: List<DraftDiscussionParticipant>,
    humanCheckpoints: Boolean,
): DiscussionConfig = discussionConfig {
    this.preset = presetId
    this.maxRounds = maxRounds
    this.chairParticipantId = chairId
    this.humanCheckpoints = humanCheckpoints
    this.participants += participants.map { p ->
        discussionParticipant {
            this.id = p.id
            this.name = p.name.trim()
            this.agent = p.agent
            this.model = p.model
            this.role = p.role
        }
    }
}

fun minParticipantsForMode(mode: DiscussionMode): Int =
    maxOf(2, mode.rolesList.sumOf { it.minCount })

/** Sum of role maxCount limits, or null when any role has unlimited (0) capacity. */
fun maxParticipantsForMode(mode: DiscussionMode): Int? =
    if (mode.rolesList.any { it.maxCount == 0 }) null else mode.rolesList.sumOf { it.maxCount }

/**
 * Picks the next default role in declaration order: fills every role's minCount first,
 * then assigns extras to the first role still under maxCount (0 means unlimited).
 */
fun pickDefaultDiscussionRole(roles: List<DiscussionRole>, counts: Map<String, Int>): String {
    for (r in roles) {
        if ((counts[r.id] ?: 0) < r.minCount) return r.id
    }
    for (r in roles) {
        if (r.maxCount == 0 || (counts[r.id] ?: 0) < r.maxCount) return r.id
    }
    return roles.first().id
}

fun validateDiscussionParticipants(
    mode: DiscussionMode,
    participants: List<DraftDiscussionParticipant>,
): String? {
    if (participants.size < 2) return "请先配置至少 2 位可用参与者"
    if (participants.any { it.agent.isBlank() }) return "请为每位参与者选择可用智能体"
    val counts = HashMap<String, Int>()
    for (p in participants) counts[p.role] = (counts[p.role] ?: 0) + 1
    for (r in mode.rolesList) {
        val cnt = counts[r.id] ?: 0
        val label = r.label.ifBlank { r.id }
        if (cnt < r.minCount) return "「$label」至少需要 ${r.minCount} 位（当前 $cnt 位）"
        if (r.maxCount > 0 && cnt > r.maxCount) return "「$label」最多允许 ${r.maxCount} 位（当前 $cnt 位）"
    }
    return null
}

fun defaultDiscussionParticipants(mode: DiscussionMode, agents: List<Agent>): List<DraftDiscussionParticipant> {
    val enabled = agents.filter { it.unavailableReason.isEmpty() }
    val minTotal = minParticipantsForMode(mode)
    val maxTotal = maxParticipantsForMode(mode)
    val desired = maxOf(minTotal, enabled.size.coerceAtMost(3))
    val count = if (maxTotal == null) desired else minOf(maxTotal, desired)

    val roleCounts = HashMap<String, Int>()
    val roles = ArrayList<String>(count)
    repeat(count) {
        val role = pickDefaultDiscussionRole(mode.rolesList, roleCounts)
        roles += role
        roleCounts[role] = (roleCounts[role] ?: 0) + 1
    }

    val used = HashSet<String>(count)
    return roles.mapIndexed { idx, role ->
        val a = enabled.getOrNull(idx % enabled.size.coerceAtLeast(1))
        val base = a?.let { agentShortName(it.id, it.title) } ?: "参与者 ${idx + 1}"
        val name = uniqueDiscussionName(base, used)
        used += name
        DraftDiscussionParticipant(
            id = "p${idx + 1}",
            name = name,
            agent = a?.id.orEmpty(),
            model = a?.defaultModel.orEmpty(),
            role = role,
        )
    }
}

fun defaultDiscussionChairId(mode: DiscussionMode, participants: List<DraftDiscussionParticipant>): String {
    val chairRoleIds = mode.rolesList.filter { it.isChair }.mapTo(HashSet()) { it.id }
    return participants.firstOrNull { it.role in chairRoleIds }?.id
        ?: participants.firstOrNull()?.id.orEmpty()
}

private fun isAsciiEmailLocalChar(ch: Char): Boolean =
    ch in 'a'..'z' || ch in 'A'..'Z' || ch in '0'..'9' || ch == '_' || ch == '.'

/**
 * Detects a trailing `@query` token at the end of [text] for participant mention completion.
 * Returns null when not currently typing an `@` mention (or inside an email address).
 */
fun mentionQueryOf(text: String): String? {
    val at = text.lastIndexOfAny(charArrayOf('@', '＠'))
    if (at < 0) return null
    if (at > 0 && isAsciiEmailLocalChar(text[at - 1])) return null
    val after = text.substring(at + 1)
    if (after.contains('\n')) return null
    // Stop completing after a space (user moved on).
    if (after.contains(' ')) return null
    return after
}

/** Replaces the trailing `@query` with `@name `. */
fun applyMentionCompletion(text: String, name: String): String {
    val at = text.lastIndexOfAny(charArrayOf('@', '＠'))
    if (at < 0) return text
    return text.substring(0, at) + "@$name "
}

@OptIn(ExperimentalLayoutApi::class, ExperimentalFoundationApi::class)
@Composable
fun DiscussionSetupSection(
    agents: List<Agent>,
    hasWorkspace: Boolean,
    modes: List<DiscussionModeInfo>,
    modesLoading: Boolean,
    selectedMode: DiscussionMode?,
    title: String,
    maxRounds: Int,
    humanCheckpoints: Boolean,
    chairId: String,
    participants: List<DraftDiscussionParticipant>,
    previewGraph: DiscussionGraph?,
    previewError: String?,
    previewLoading: Boolean,
    onSelectMode: (DiscussionMode) -> Unit,
    onAuthorMode: () -> Unit,
    onEditMode: (DiscussionModeInfo) -> Unit,
    onTitleChange: (String) -> Unit,
    onMaxRoundsChange: (Int) -> Unit,
    onHumanCheckpointsChange: (Boolean) -> Unit,
    onChairChange: (String) -> Unit,
    onParticipantsChange: (List<DraftDiscussionParticipant>) -> Unit,
) {
    val extra = LocalExtra.current
    val enabled = agents.filter { it.unavailableReason.isEmpty() }

    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        SectionHeading("讨论模式", Modifier.fillMaxWidth().padding(start = 0.dp))

        if (modesLoading && modes.isEmpty()) {
            Muted("正在加载讨论模式…")
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for (info in modes) {
                    val broken = info.error.isNotEmpty()
                    val mode = info.mode
                    val selected = !broken && selectedMode != null && mode.id == selectedMode.id
                    val canEdit = !broken && discussionModeCanEdit(mode)
                    val scopedWrite = !broken && discussionModeScopedWrite(mode)
                    val customized = info.source == "workspace" && info.overridesBuiltin
                    val modeTitle = mode.title.ifBlank { mode.id.ifBlank { info.path.ifBlank { "清单解析失败" } } }
                    var menuOpen by remember(info.source, mode.id, info.path) { mutableStateOf(false) }
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .alpha(if (broken) 0.6f else 1f)
                            .clip(CardShape)
                            .background(
                                when {
                                    broken -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f)
                                    selected -> ClaudeClay.copy(alpha = 0.12f)
                                    else -> extra.raised
                                },
                            )
                            .border(
                                width = if (selected) 1.5.dp else 1.dp,
                                color = if (selected) ClaudeClay else extra.ring,
                                shape = CardShape,
                            )
                            .clickable(enabled = !broken) { onSelectMode(mode) }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Row(
                            Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.Top,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            FlowRow(
                                Modifier.weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Text(
                                    text = modeTitle,
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                    color = when {
                                        broken -> MaterialTheme.colorScheme.onSurfaceVariant
                                        selected -> ClaudeClay
                                        else -> MaterialTheme.colorScheme.onSurface
                                    },
                                )
                                Text(
                                    text = discussionModeSourceLabel(info.source, info.overridesBuiltin),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = if (customized) ClaudeClay else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(if (customized) ClaudeClay.copy(alpha = 0.12f) else MaterialTheme.colorScheme.surface)
                                        .border(
                                            1.dp,
                                            if (customized) ClaudeClay.copy(alpha = 0.35f) else extra.ring,
                                            CircleShape,
                                        )
                                        .padding(horizontal = 6.dp, vertical = 1.dp),
                                )
                                if (canEdit || scopedWrite) {
                                    Text(
                                        text = if (canEdit) "可写" else "限定可写",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = extra.warning,
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(extra.warning.copy(alpha = 0.14f))
                                            .border(1.dp, extra.warning.copy(alpha = 0.35f), CircleShape)
                                            .padding(horizontal = 6.dp, vertical = 1.dp),
                                    )
                                }
                            }
                            if (hasWorkspace && mode.id.isNotBlank()) {
                                Box {
                                    IconButton(
                                        onClick = { menuOpen = true },
                                        modifier = Modifier.size(26.dp),
                                    ) {
                                        Icon(
                                            Icons.Filled.MoreVert,
                                            contentDescription = "更多操作",
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                    DropdownMenu(
                                        expanded = menuOpen,
                                        onDismissRequest = { menuOpen = false },
                                    ) {
                                        DropdownMenuItem(
                                            text = { Text("让智能体修改此模式") },
                                            onClick = {
                                                menuOpen = false
                                                onEditMode(info)
                                            },
                                        )
                                    }
                                }
                            }
                        }
                        if (broken) {
                            Text(
                                text = info.error,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.error,
                            )
                        } else if (mode.description.isNotBlank()) {
                            Text(
                                text = mode.description,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }

                // Dashed card for authoring a new custom mode via an agent
                val dashColor = extra.ring
                Column(
                    Modifier
                        .fillMaxWidth()
                        .alpha(if (hasWorkspace) 1f else 0.55f)
                        .clip(CardShape)
                        .background(MaterialTheme.colorScheme.surface.copy(alpha = 0.5f))
                        .drawBehind {
                            val strokePx = 1.dp.toPx()
                            val dashPx = 6.dp.toPx()
                            val gapPx = 4.dp.toPx()
                            val radiusPx = 16.dp.toPx()
                            drawRoundRect(
                                color = dashColor,
                                cornerRadius = CornerRadius(radiusPx, radiusPx),
                                style = Stroke(
                                    width = strokePx,
                                    pathEffect = PathEffect.dashPathEffect(floatArrayOf(dashPx, gapPx), 0f),
                                ),
                            )
                        }
                        .clickable(enabled = hasWorkspace) { onAuthorMode() }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(15.dp), tint = ClaudeClay)
                        Text(
                            text = "新建自定义模式",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                    }
                    Text(
                        text = if (hasWorkspace) "让智能体编写自定义讨论模式" else "请先选择工作区",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        if (selectedMode != null) {
            val editable = discussionModeCanEdit(selectedMode)
            val scopedWrite = discussionModeScopedWrite(selectedMode)
            val minParticipants = minParticipantsForMode(selectedMode)
            val maxParticipants = maxParticipantsForMode(selectedMode)
            val roundsCap = maxRoundsCapForMode(selectedMode)
            val validationError = validateDiscussionParticipants(selectedMode, participants)

            // Title + round cap row
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = title,
                    onValueChange = onTitleChange,
                    singleLine = true,
                    placeholder = { Text("讨论标题（可选）", style = MaterialTheme.typography.bodySmall) },
                    modifier = Modifier.weight(1f),
                    textStyle = MaterialTheme.typography.bodySmall,
                )
                Row(
                    Modifier
                        .clip(RoundedCornerShape(12.dp))
                        .background(extra.raised)
                        .border(1.dp, extra.ring, RoundedCornerShape(12.dp))
                        .padding(horizontal = 6.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text("轮数", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    IconButton(
                        onClick = { onMaxRoundsChange((maxRounds - 1).coerceAtLeast(1)) },
                        modifier = Modifier.size(26.dp),
                    ) { Text("-", style = MaterialTheme.typography.labelLarge) }
                    Text("$maxRounds", style = Mono, fontWeight = FontWeight.SemiBold)
                    IconButton(
                        onClick = { onMaxRoundsChange((maxRounds + 1).coerceAtMost(roundsCap)) },
                        modifier = Modifier.size(26.dp),
                    ) { Text("+", style = MaterialTheme.typography.labelLarge) }
                }
            }

            SurfaceGroup {
                GroupRow(
                    title = "每轮结束后由我决定",
                    note = "每轮结束后暂停，可以继续、追问指定成员或直接总结",
                    trailing = {
                        GroupSwitch(
                            checked = humanCheckpoints,
                            onCheckedChange = onHumanCheckpointsChange,
                            accent = ClaudeClay,
                        )
                    },
                    onClick = { onHumanCheckpointsChange(!humanCheckpoints) },
                )
            }

            // Participants list
            val writeModeLabel = when {
                editable -> "可写"
                scopedWrite -> "限定可写"
                else -> "全员只读"
            }
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                SectionHeading(
                    "参与者（$writeModeLabel · ${participants.size} 人）",
                    Modifier.weight(1f).padding(start = 0.dp),
                )
                if ((maxParticipants == null || participants.size < maxParticipants) && enabled.isNotEmpty()) {
                    PillChip(
                        label = "添加参与者",
                        onClick = {
                            val idx = participants.size
                            val a = enabled[idx % enabled.size]
                            val counts = HashMap<String, Int>()
                            for (p in participants) counts[p.role] = (counts[p.role] ?: 0) + 1
                            val defaultRole = pickDefaultDiscussionRole(selectedMode.rolesList, counts)
                            val base = agentShortName(a.id, a.title)
                            val used = participants.mapTo(HashSet()) { it.name.trim() }
                            onParticipantsChange(
                                participants + DraftDiscussionParticipant(
                                    id = "p${idx + 1}",
                                    name = uniqueDiscussionName(base, used),
                                    agent = a.id,
                                    model = a.defaultModel,
                                    role = defaultRole,
                                ),
                            )
                        },
                        leading = { Icon(Icons.Filled.Add, null, Modifier.size(14.dp), tint = ClaudeClay) },
                        textColor = ClaudeClay,
                        containerColor = ClaudeClay.copy(alpha = 0.12f),
                        borderColor = ClaudeClay.copy(alpha = 0.35f),
                    )
                }
            }

            if (validationError != null) {
                Text(
                    text = validationError,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }

            participants.forEachIndexed { idx, p ->
                val ag = enabled.firstOrNull { it.id == p.agent }
                val isChair = p.id == chairId
                Column(
                    Modifier
                        .fillMaxWidth()
                        .clip(CardShape)
                        .background(extra.raised)
                        .border(1.dp, if (isChair) ClaudeClay.copy(alpha = 0.45f) else extra.ring, CardShape)
                        .padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        IconButton(
                            onClick = { onChairChange(p.id) },
                            modifier = Modifier.size(28.dp),
                        ) {
                            Icon(
                                if (isChair) Icons.Filled.Star else Icons.Outlined.StarBorder,
                                contentDescription = if (isChair) "当前主席" else "设为主席",
                                tint = if (isChair) ClaudeClay else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                        AgentBrandIcon(p.agent, size = 18.dp)
                        OutlinedTextField(
                            value = p.name,
                            onValueChange = { nextName ->
                                onParticipantsChange(participants.mapIndexed { i, it -> if (i == idx) it.copy(name = nextName) else it })
                            },
                            singleLine = true,
                            placeholder = { Text("显示名（用于 @）", style = MaterialTheme.typography.bodySmall) },
                            modifier = Modifier.weight(1f),
                            textStyle = MaterialTheme.typography.bodySmall,
                        )
                        if (participants.size > minParticipants) {
                            IconButton(
                                onClick = {
                                    val next = participants.filterIndexed { i, _ -> i != idx }
                                    onParticipantsChange(next)
                                    if (isChair) onChairChange(next.firstOrNull()?.id.orEmpty())
                                },
                                modifier = Modifier.size(28.dp),
                            ) {
                                Icon(Icons.Filled.Close, contentDescription = "移除参与者", modifier = Modifier.size(16.dp))
                            }
                        }
                    }

                    // Agent selector chips
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        for (a in enabled) {
                            val sel = a.id == p.agent
                            PillChip(
                                label = agentShortName(a.id, a.title),
                                onClick = {
                                    if (sel) return@PillChip
                                    val used = participants.mapIndexedNotNullTo(HashSet()) { i, it ->
                                        if (i == idx) null else it.name.trim()
                                    }
                                    val nextName = uniqueDiscussionName(agentShortName(a.id, a.title), used)
                                    onParticipantsChange(
                                        participants.mapIndexed { i, it ->
                                            if (i == idx) it.copy(agent = a.id, model = a.defaultModel, name = nextName)
                                            else it
                                        },
                                    )
                                },
                                leading = { AgentBrandIcon(a.id, size = 14.dp) },
                                textColor = if (sel) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface,
                                containerColor = if (sel) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
                                borderColor = if (sel) MaterialTheme.colorScheme.primary else extra.ring,
                            )
                        }
                    }

                    // Role + Model pickers
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (selectedMode.rolesCount > 1) {
                            FlowRow(
                                Modifier.weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                for (r in selectedMode.rolesList) {
                                    val sel = r.id == p.role
                                    val roleText = r.label.ifBlank { r.id }
                                    val roleScoped = discussionRoleScopedWrite(r)
                                    var scopeMenuOpen by remember(p.id, r.id) { mutableStateOf(false) }
                                    Box {
                                        Row(
                                            Modifier
                                                .clip(CircleShape)
                                                .background(if (sel) ClaudeClay.copy(alpha = 0.14f) else MaterialTheme.colorScheme.surface)
                                                .border(
                                                    1.dp,
                                                    if (sel) ClaudeClay.copy(alpha = 0.45f) else extra.ring,
                                                    CircleShape,
                                                )
                                                .combinedClickable(
                                                    onClick = {
                                                        onParticipantsChange(
                                                            participants.mapIndexed { i, it -> if (i == idx) it.copy(role = r.id) else it },
                                                        )
                                                    },
                                                    onLongClick = if (roleScoped) {
                                                        { scopeMenuOpen = true }
                                                    } else {
                                                        null
                                                    },
                                                )
                                                .padding(horizontal = 11.dp, vertical = 6.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                                        ) {
                                            Text(
                                                text = if (r.canEdit) "$roleText（可写）" else roleText,
                                                style = MaterialTheme.typography.labelMedium,
                                                color = if (sel) ClaudeClay else MaterialTheme.colorScheme.onSurfaceVariant,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                            if (roleScoped) {
                                                Text(
                                                    text = "限定可写",
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = extra.warning,
                                                    modifier = Modifier
                                                        .clip(CircleShape)
                                                        .background(extra.warning.copy(alpha = 0.14f))
                                                        .border(1.dp, extra.warning.copy(alpha = 0.35f), CircleShape)
                                                        .padding(horizontal = 5.dp, vertical = 1.dp),
                                                )
                                            }
                                        }
                                        if (roleScoped) {
                                            WriteScopeDropdown(
                                                expanded = scopeMenuOpen,
                                                paths = r.writeList,
                                                onDismiss = { scopeMenuOpen = false },
                                            )
                                        }
                                    }
                                }
                            }
                        } else {
                            val singleRole = selectedMode.rolesList.firstOrNull { it.id == p.role }
                            val singleScoped = singleRole != null && discussionRoleScopedWrite(singleRole)
                            var scopeMenuOpen by remember(p.id, p.role) { mutableStateOf(false) }
                            Row(
                                Modifier.weight(1f),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Text(
                                    "角色：${discussionRoleLabel(selectedMode, p.role)}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                if (singleRole != null && (singleRole.canEdit || singleScoped)) {
                                    Box {
                                        Text(
                                            text = if (singleRole.canEdit) "可写" else "限定可写",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = extra.warning,
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(extra.warning.copy(alpha = 0.14f))
                                                .border(1.dp, extra.warning.copy(alpha = 0.35f), CircleShape)
                                                .then(
                                                    if (singleScoped) {
                                                        Modifier.combinedClickable(
                                                            onClick = { scopeMenuOpen = true },
                                                            onLongClick = { scopeMenuOpen = true },
                                                        )
                                                    } else {
                                                        Modifier
                                                    },
                                                )
                                                .padding(horizontal = 6.dp, vertical = 1.dp),
                                        )
                                        if (singleScoped) {
                                            WriteScopeDropdown(
                                                expanded = scopeMenuOpen,
                                                paths = singleRole.writeList,
                                                onDismiss = { scopeMenuOpen = false },
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        val visibleModels = ag?.modelsList.orEmpty().filter { !it.hidden }
                        if (visibleModels.isNotEmpty()) {
                            val curModelTitle = visibleModels.firstOrNull { it.id == p.model }?.title?.ifBlank { p.model } ?: "默认模型"
                            PillChip(
                                label = curModelTitle,
                                onClick = {
                                    val ids = listOf("") + visibleModels.map { it.id }
                                    val curIdx = ids.indexOf(p.model).coerceAtLeast(0)
                                    val nextModel = ids[(curIdx + 1) % ids.size]
                                    onParticipantsChange(
                                        participants.mapIndexed { i, it -> if (i == idx) it.copy(model = nextModel) else it },
                                    )
                                },
                                textColor = MaterialTheme.colorScheme.onSurfaceVariant,
                                containerColor = MaterialTheme.colorScheme.surface,
                                borderColor = extra.ring,
                            )
                        }
                    }
                }
            }

            DiscussionGraphCard(
                graph = previewGraph,
                title = "流程预览",
                note = "示意，实际以讨论为准",
                buttonLabel = "查看流程图",
                dialogTitle = "流程预览（示意）",
                error = previewError,
                loading = previewLoading,
            )
        }
    }
}

@Composable
private fun WriteScopeDropdown(
    expanded: Boolean,
    paths: List<String>,
    onDismiss: () -> Unit,
) {
    DropdownMenu(expanded = expanded, onDismissRequest = onDismiss) {
        Text(
            text = "限定可写路径",
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
        )
        for (path in paths) {
            Text(
                text = path,
                style = Mono,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 3.dp),
            )
        }
    }
}

/** Group-chat timeline card for a single participant's contribution in a discussion room. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DiscussionEntryCard(
    hub: Hub,
    nodeId: String,
    workspace: String?,
    entry: DiscussionEntry,
    mode: DiscussionMode,
    onOpenSession: ((targetNodeId: String, targetSession: String) -> Unit)? = null,
    onSaveAsPlan: (suspend (DiscussionEntry) -> Unit)? = null,
) {
    val extra = LocalExtra.current
    val scope = rememberCoroutineScope()
    val isSynthesis = entry.kind == DiscussionEntryKind.DISCUSSION_ENTRY_KIND_SYNTHESIS
    val roleText = discussionRoleLabel(mode, entry.role)
    val stageText = discussionEntryStageLabel(entry)
    val confText = discussionConfidenceLabel(entry.confidence)
    val statusText = discussionVoteStatusLabel(entry.status)
    val extraFields = discussionExtraFields(entry)
    val targetNode = entry.nodeId.ifBlank { nodeId }
    var savingPlan by remember(entry.entryId) { mutableStateOf(false) }

    Column(
        Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .clip(CardShape)
                .background(if (isSynthesis) ClaudeClay.copy(alpha = 0.08f) else extra.raised)
                .border(
                    width = if (isSynthesis) 1.5.dp else 1.dp,
                    color = if (isSynthesis) ClaudeClay.copy(alpha = 0.45f) else extra.ring,
                    shape = CardShape,
                )
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            // Header row: brand icon, participant name, role/round badges, jump to child session
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Box(
                    Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(if (isSynthesis) ClaudeClay.copy(alpha = 0.16f) else MaterialTheme.colorScheme.surfaceVariant),
                    contentAlignment = Alignment.Center,
                ) {
                    AgentBrandIcon(entry.agent, size = 16.dp)
                }
                Column(Modifier.weight(1f)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            entry.participantName.ifBlank { entry.participantId },
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (isSynthesis) {
                            Text(
                                stageText,
                                style = MaterialTheme.typography.labelSmall,
                                color = ClaudeClay,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(ClaudeClay.copy(alpha = 0.16f))
                                    .padding(horizontal = 7.dp, vertical = 1.dp),
                            )
                        } else if (roleText.isNotBlank()) {
                            Text(
                                roleText,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.surfaceVariant)
                                    .padding(horizontal = 7.dp, vertical = 1.dp),
                            )
                        }
                    }
                    val metaLine = buildString {
                        if (!isSynthesis) {
                            if (entry.round > 0) append("第 ${entry.round} 轮 · $stageText")
                            else append(stageText)
                        } else if (roleText.isNotBlank()) {
                            append(roleText)
                        }
                        if (entry.model.isNotBlank()) {
                            if (isNotEmpty()) append(" · ")
                            append(entry.model)
                        }
                        if (entry.durationMs >= 100L) {
                            if (isNotEmpty()) append(" · ")
                            append(String.format("%.1fs", entry.durationMs / 1000.0))
                        }
                    }
                    if (metaLine.isNotEmpty()) {
                        Text(
                            metaLine,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (entry.session.isNotBlank() && onOpenSession != null) {
                    Row(
                        Modifier
                            .clip(CircleShape)
                            .background(MaterialTheme.colorScheme.surface)
                            .border(1.dp, extra.ring, CircleShape)
                            .clickable { onOpenSession(targetNode, entry.session) }
                            .padding(horizontal = 8.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("子会话", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Icon(
                            Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            modifier = Modifier.size(14.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            // Stance, confidence, PASS/BLOCKED and custom output field capsules
            if (entry.stance.isNotBlank() || confText.isNotBlank() || statusText.isNotBlank() || extraFields.isNotEmpty()) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (entry.stance.isNotBlank()) {
                        Text(
                            "立场：${entry.stance}",
                            style = MaterialTheme.typography.labelSmall,
                            color = ClaudeClay,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(ClaudeClay.copy(alpha = 0.12f))
                                .border(1.dp, ClaudeClay.copy(alpha = 0.30f), CircleShape)
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                    if (confText.isNotBlank()) {
                        val confColor = when (entry.confidence.lowercase()) {
                            "high" -> extra.success
                            "medium" -> extra.warning
                            else -> MaterialTheme.colorScheme.onSurfaceVariant
                        }
                        Text(
                            confText,
                            style = MaterialTheme.typography.labelSmall,
                            color = confColor,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(confColor.copy(alpha = 0.12f))
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                    if (statusText.isNotBlank()) {
                        val stColor = if (entry.status == DiscussionVoteStatus.DISCUSSION_VOTE_STATUS_BLOCKED) {
                            MaterialTheme.colorScheme.error
                        } else {
                            extra.success
                        }
                        Text(
                            statusText,
                            style = Mono,
                            color = stColor,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(stColor.copy(alpha = 0.12f))
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                    for ((key, value) in extraFields) {
                        Text(
                            "$key: $value",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.surfaceVariant)
                                .border(1.dp, extra.ring, CircleShape)
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                }
            }

            StreamingMd(
                text = entry.text,
                streaming = false,
                modifier = Modifier.fillMaxWidth(),
                hub = hub,
                nodeId = nodeId,
                workspace = workspace,
            )

            if (isSynthesis && onSaveAsPlan != null) {
                Row(
                    Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.End,
                ) {
                    PillChip(
                        label = if (savingPlan) "保存中…" else "存为计划",
                        onClick = {
                            if (savingPlan) return@PillChip
                            scope.launch {
                                savingPlan = true
                                try {
                                    onSaveAsPlan(entry)
                                } finally {
                                    savingPlan = false
                                }
                            }
                        },
                        leading = { Icon(Icons.Outlined.BookmarkAdd, null, Modifier.size(14.dp), tint = ClaudeClay) },
                        textColor = ClaudeClay,
                        containerColor = ClaudeClay.copy(alpha = 0.12f),
                        borderColor = ClaudeClay.copy(alpha = 0.35f),
                    )
                }
            }
        }

        if (isSynthesis) {
            Text(
                text = "可继续发消息开始新一轮，或用 @成员 单独追问",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
        }
    }
}

/** Compact in-place progress card for the active discussion round. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DiscussionProgressCard(
    nodeId: String,
    progress: DiscussionProgress,
    onOpenSession: ((targetNodeId: String, targetSession: String) -> Unit)? = null,
) {
    val extra = LocalExtra.current
    val doneCount = progress.participantsList.count { it.state == "done" }
    val totalCount = progress.participantsCount
    val anyActive = progress.participantsList.any { it.state == "running" || it.state == "needs_input" || it.state == "stalled" }

    Column(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(extra.raised.copy(alpha = 0.85f))
            .border(1.dp, extra.ring, CardShape)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Dot(if (anyActive) ClaudeClay else extra.success, 7.dp)
            Text(
                buildString {
                    if (progress.round > 0) append("第 ${progress.round} 轮 · ")
                    append(progress.phaseName.ifBlank { "讨论进度" })
                },
                style = MaterialTheme.typography.labelLarge,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.weight(1f),
            )
            Text(
                "$doneCount/$totalCount 完成",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            for (p in progress.participantsList) {
                val targetNode = p.nodeId.ifBlank { nodeId }
                val stColor = when (p.state) {
                    "done" -> extra.success
                    "needs_input", "stalled" -> extra.warning
                    "failed" -> MaterialTheme.colorScheme.error
                    "running" -> ClaudeClay
                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                }
                Row(
                    Modifier
                        .clip(CircleShape)
                        .background(MaterialTheme.colorScheme.surface)
                        .border(1.dp, stColor.copy(alpha = 0.40f), CircleShape)
                        .clickable(enabled = p.session.isNotBlank() && onOpenSession != null) {
                            onOpenSession?.invoke(targetNode, p.session)
                        }
                        .padding(horizontal = 9.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    AgentBrandIcon(p.agent, size = 14.dp)
                    Text(
                        p.participantName.ifBlank { p.participantId },
                        style = MaterialTheme.typography.labelSmall,
                        fontWeight = FontWeight.Medium,
                    )
                    when (p.state) {
                        "done" -> Icon(Icons.Filled.Check, null, Modifier.size(12.dp), tint = extra.success)
                        "needs_input", "stalled" -> Icon(Icons.Outlined.WarningAmber, null, Modifier.size(12.dp), tint = extra.warning)
                        else -> Dot(stColor, 6.dp)
                    }
                    Text(
                        discussionParticipantStateLabel(p.state),
                        style = MaterialTheme.typography.labelSmall,
                        color = stColor,
                    )
                }
            }
        }
    }
}

/**
 * Renders discussion room participants inside the Android Side Panel's
 * Subagents & Tasks section, syncing live state from both the latest
 * DiscussionProgress item and each bound child session in [node].
 */
@Composable
fun DiscussionParticipantsPanelSection(
    nodeId: String,
    node: NodeData,
    session: Session,
    timelineItems: List<Item>,
    onOpenSession: (targetNodeId: String, targetSession: String) -> Unit,
) {
    if (!session.hasDiscussion() || session.discussion.participantsCount == 0) return
    val extra = LocalExtra.current
    val cfg = session.discussion
    val mode = cfg.modeSnapshot
    val latestProgress = timelineItems.lastOrNull { it.bodyCase == Item.BodyCase.DISCUSSION_PROGRESS }?.discussionProgress
    val progressById = latestProgress?.participantsList?.associateBy { it.participantId }.orEmpty()

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "讨论参与者 · ${mode.title}",
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.weight(1f),
            )
            Text(
                "${cfg.participantsCount} 人",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        SurfaceGroup {
            cfg.participantsList.forEachIndexed { idx, p ->
                if (idx > 0) GroupDivider(46.dp)
                val childSess = p.session.takeIf { it.isNotBlank() }?.let { node.sessions[it] }
                val progState = progressById[p.id]?.state.orEmpty()
                val liveState = when {
                    childSess?.attention == true -> "needs_input"
                    childSess?.state == SessionState.SESSION_STATE_RUNNING -> "running"
                    childSess?.state == SessionState.SESSION_STATE_FAILED -> "failed"
                    progState.isNotBlank() -> progState
                    p.session.isNotBlank() -> "done"
                    else -> ""
                }
                val stateColor = when (liveState) {
                    "running" -> ClaudeClay
                    "needs_input", "stalled" -> extra.warning
                    "failed" -> MaterialTheme.colorScheme.error
                    "done" -> extra.success
                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                }
                val isChair = p.id == cfg.chairParticipantId
                val targetNode = p.nodeId.ifBlank { nodeId }

                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable(enabled = p.session.isNotBlank()) {
                            onOpenSession(targetNode, p.session)
                        }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    AgentBrandIcon(p.agent, size = 20.dp)
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                p.name.ifBlank { p.id },
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (isChair) {
                                Text(
                                    "主席",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = ClaudeClay,
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(ClaudeClay.copy(alpha = 0.14f))
                                        .padding(horizontal = 6.dp, vertical = 1.dp),
                                )
                            }
                        }
                        val detail = listOfNotNull(
                            discussionRoleLabel(mode, p.role).takeIf { it.isNotBlank() },
                            p.model.takeIf { it.isNotBlank() },
                            discussionParticipantStateLabel(liveState).takeIf { liveState.isNotBlank() },
                        ).joinToString(" · ")
                        Text(
                            detail,
                            style = MaterialTheme.typography.labelSmall,
                            color = stateColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (p.session.isNotBlank()) {
                        Icon(
                            Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = "打开子会话",
                            modifier = Modifier.size(18.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
    }
}
