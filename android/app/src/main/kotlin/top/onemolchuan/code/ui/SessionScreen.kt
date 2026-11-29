package top.onemolchuan.code.ui

import android.content.ContentResolver
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import molchuan.hub.v1.NodeState
import molchuan.hub.v1.handoffSessionRequest
import molchuan.node.v1.ContextUsage
import molchuan.node.v1.Session
import molchuan.node.v1.SessionState
import molchuan.node.v1.answerPromptRequest
import molchuan.node.v1.deleteSessionRequest
import molchuan.node.v1.interruptRequest
import molchuan.node.v1.questionAnswer
import molchuan.node.v1.sendMessageRequest
import molchuan.node.v1.updateSessionRequest
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.net.UploadedAttachment
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.Stream
import top.onemolchuan.code.state.timelineKey
import java.io.ByteArrayOutputStream
import java.io.IOException

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionScreen(store: Store, hub: Hub, state: AppState, nodeId: String, sessionName: String, nav: Nav) {
    val node = state.nodes[nodeId]
    val session = node?.sessions?.get(sessionName)
    val timeline = state.timelines[timelineKey(nodeId, sessionName)]
    val live = state.stream == Stream.LIVE
    val attempt = rememberAttempt()

    LaunchedEffect(live, nodeId, sessionName, node != null) {
        if (live && node != null) attempt("无法打开会话") { store.loadTimeline(nodeId, sessionName) }
    }
    DisposableEffect(nodeId, sessionName) { onDispose { store.closeTimeline(nodeId, sessionName) } }

    if (node == null || session == null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            if (live) Muted("找不到这个会话") else CircularProgressIndicator(Modifier.size(24.dp))
        }
        return
    }
    val api = hub.node(nodeId).sessions
    val agent = node.agents.firstOrNull { it.id == session.agent }
    val workspace = node.workspaces[session.workspace]
    val running = session.state == SessionState.SESSION_STATE_RUNNING
    var confirmDelete by remember { mutableStateOf(false) }
    var showHandoff by remember { mutableStateOf(false) }

    val snackbar = LocalSnackbar.current
    val replaceSession: (String, String) -> Unit = { targetNode, targetSession ->
        if (targetNode != nodeId || targetSession != session.name) {
            nav.replace(Route.Session(targetNode, targetSession))
        }
    }
    val pushSession: (String, String) -> Unit = { targetNode, targetSession ->
        if (targetNode != nodeId || targetSession != session.name) {
            nav.push(Route.Session(targetNode, targetSession))
        }
    }

    Scaffold(
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = nav::back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") } },
                title = {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            AgentGlyph(session.agent)
                            Text(session.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.titleMedium)
                            SessionIndicator(session)
                        }
                        val sub = buildList {
                            add(node.node.title)
                            workspace?.title?.takeIf { it.isNotBlank() }?.let { add(it) }
                            session.worktreeBranch.takeIf { it.isNotBlank() }?.let { add("⎇ $it") }
                        }.joinToString(" · ")
                        Muted(sub)
                    }
                },
                actions = {
                    IconButton(onClick = { showHandoff = true }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, contentDescription = "交接上下文")
                    }
                    IconButton(onClick = { confirmDelete = true }) {
                        Icon(Icons.Filled.Delete, contentDescription = "删除会话")
                    }
                },
            )
        },
    ) { insets ->
        Column(Modifier.fillMaxSize().padding(insets).imePadding()) {
            QuickSessionStrip(state, nodeId, session, replaceSession)
            val items = timeline?.items
            if (items == null) {
                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) { CircularProgressIndicator(Modifier.size(24.dp)) }
            } else {
                val list = rememberLazyListState()
                // Follow new output while the reader is at the bottom; leave them be once they scroll up.
                val atBottom = !list.canScrollForward
                LaunchedEffect(items) { if (atBottom && items.isNotEmpty()) list.scrollToItem(items.lastIndex, Int.MAX_VALUE) }
                LazyColumn(
                    Modifier.weight(1f).fillMaxWidth(),
                    state = list,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    if (session.hasHandoff()) {
                        item(key = "handoff-banner") {
                            HandoffBannerCard(nodeId, session.handoff, pushSession)
                        }
                    }
                    items(items, key = { it.id }) { item ->
                        TimelineItem(hub, nodeId, item, onOpenSession = pushSession) { prompt, option, answers ->
                            attempt("无法回应") {
                                api.answerPrompt(answerPromptRequest {
                                    this.session = session.name
                                    this.item = prompt.id
                                    this.option = option.id
                                    this.answers += answers.map { questionAnswer { answer += it } }
                                }).getOrThrow()
                            }
                        }
                    }
                }
            }
            if (session.state == SessionState.SESSION_STATE_FAILED && session.error.isNotBlank()) {
                Text(session.error, Modifier.padding(horizontal = 16.dp, vertical = 4.dp), color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            }
            if (session.hasContext()) {
                SessionTelemetryLine(session.context)
            }
            Composer(
                placeholder = if (running) "${agent?.title ?: session.agent} 正在工作…" else "继续对话",
                running = running,
                hub = hub,
                nodeId = nodeId,
                onSend = { text, attachments ->
                    try {
                        api.sendMessage(sendMessageRequest {
                            this.session = session.name
                            this.text = text
                            this.attachments += attachments
                        }).getOrThrow()
                        true
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        snackbar.showSnackbar("发送失败：${reason(e)}")
                        false
                    }
                },
                onStop = { attempt("无法中断") { api.interrupt(interruptRequest { this.session = session.name }).getOrThrow() } },
            ) {
                if (agent != null) {
                    if (agent.modelsCount > 0) {
                        OptionPicker(session.model.ifBlank { agent.defaultModel }, agent.modelsList.map { it.id to it.title }, "模型") { model ->
                            attempt("无法切换模型") { api.updateSession(updateSessionRequest { name = session.name; this.model = model }).getOrThrow() }
                        }
                    }
                    if (agent.modesCount > 0) {
                        OptionPicker(session.mode.ifBlank { agent.defaultMode }, agent.modesList.map { it.id to it.title }, "模式") { mode ->
                            attempt("无法切换模式") { api.updateSession(updateSessionRequest { name = session.name; this.mode = mode }).getOrThrow() }
                        }
                    }
                }
            }
        }
    }

    if (showHandoff) {
        HandoffBottomSheet(
            store = store,
            hub = hub,
            state = state,
            sourceNodeId = nodeId,
            session = session,
            onDismiss = { showHandoff = false },
            onHandedOff = { targetNode, createdName ->
                showHandoff = false
                nav.push(Route.Session(targetNode, createdName))
            },
        )
    }

    if (confirmDelete) {
        var removeWorktree by remember(session.name) { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("删除会话？") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("「${session.title}」的记录会从节点上删除。")
                    if (session.worktreePath.isNotBlank()) {
                        Row(
                            Modifier.fillMaxWidth().clickable { removeWorktree = !removeWorktree },
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Checkbox(checked = removeWorktree, onCheckedChange = { removeWorktree = it })
                            Column {
                                Text("同时清理 Git Worktree 目录", style = MaterialTheme.typography.bodySmall)
                                Muted("仅在无未提交改动时安全移除：${session.worktreeBranch.ifBlank { session.worktreePath }}")
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    confirmDelete = false
                    attempt("无法删除会话") {
                        api.deleteSession(deleteSessionRequest {
                            name = session.name
                            this.removeWorktree = removeWorktree
                        }).getOrThrow()
                        nav.back()
                    }
                }) { Text("删除", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = { TextButton(onClick = { confirmDelete = false }) { Text("取消") } },
        )
    }
}

private data class QuickTab(val nodeId: String, val session: Session, val tag: String?)

@Composable
private fun QuickSessionStrip(
    state: AppState,
    nodeId: String,
    session: Session,
    onSelect: (String, String) -> Unit,
) {
    val tabs = remember(state.nodes, nodeId, session.name) {
        val seen = HashSet<String>()
        val out = ArrayList<QuickTab>()
        fun add(nid: String, s: Session?, tag: String?) {
            if (s == null || s.hasArchiveTime()) return
            val key = "$nid/${s.name}"
            if (seen.add(key)) out.add(QuickTab(nid, s, tag))
        }
        if (session.hasParent() && session.parent.session.isNotBlank()) {
            val pn = session.parent.nodeId.ifBlank { nodeId }
            add(pn, state.nodes[pn]?.sessions?.get(session.parent.session), "父")
        }
        add(nodeId, session, null)
        for ((nid, data) in state.nodes) {
            for (s in data.sessions.values.sortedByDescending { it.updateTime.seconds }) {
                if (s.hasParent() && s.parent.session == session.name && s.parent.nodeId.ifBlank { nid } == nodeId) {
                    add(nid, s, "子")
                }
            }
        }
        val sameWs = state.nodes[nodeId]?.sessions?.values
            ?.filter { it.workspace == session.workspace && !it.hasArchiveTime() }
            ?.sortedByDescending { it.updateTime.seconds }
            .orEmpty()
        for (s in sameWs) {
            if (out.size >= 8) break
            add(nodeId, s, null)
        }
        out
    }
    if (tabs.size < 2) return
    LazyRow(
        Modifier.fillMaxWidth().padding(vertical = 4.dp),
        contentPadding = PaddingValues(horizontal = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items(tabs, key = { "${it.nodeId}/${it.session.name}" }) { tab ->
            val selected = tab.nodeId == nodeId && tab.session.name == session.name
            FilterChip(
                selected = selected,
                onClick = { onSelect(tab.nodeId, tab.session.name) },
                leadingIcon = { AgentGlyph(tab.session.agent) },
                label = {
                    val prefix = tab.tag?.let { "$it · " } ?: ""
                    Text("$prefix${tab.session.title}", maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.widthIn(max = 140.dp))
                },
            )
        }
    }
}

@Composable
private fun SessionTelemetryLine(ctx: ContextUsage) {
    val parts = buildList {
        if (ctx.windowTokens > 0 && ctx.usedTokens > 0) {
            add("上下文 ${((ctx.usedTokens * 100) / ctx.windowTokens).coerceIn(0, 100)}%")
        }
        if (ctx.totalInputTokens > 0 && ctx.cacheReadTokens > 0) {
            add("缓存 ${((ctx.cacheReadTokens * 100) / ctx.totalInputTokens).coerceIn(0, 100)}%")
        }
        if (ctx.lastTokensPerSec > 0) {
            add("%.1f tok/s".format(ctx.lastTokensPerSec))
        }
        if (ctx.costUsd > 0) {
            add(if (ctx.costUsd < 0.01) "$%.4f".format(ctx.costUsd) else "$%.2f".format(ctx.costUsd))
        }
    }
    if (parts.isEmpty()) return
    Muted(parts.joinToString(" · "), Modifier.padding(horizontal = 16.dp, vertical = 2.dp))
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HandoffBottomSheet(
    store: Store,
    hub: Hub,
    state: AppState,
    sourceNodeId: String,
    session: Session,
    onDismiss: () -> Unit,
    onHandedOff: (targetNodeId: String, sessionName: String) -> Unit,
) {
    val onlineNodes = remember(state.nodes) {
        state.nodes.entries.filter { it.value.node.state == NodeState.NODE_STATE_ONLINE }.map { it.key to it.value }
    }
    var targetNodeId by remember { mutableStateOf(sourceNodeId) }
    val targetNode = state.nodes[targetNodeId]
    val targetAgents = remember(targetNode) { targetNode?.agents.orEmpty().filter { it.unavailableReason.isBlank() } }
    val targetWorkspaces = remember(targetNode) { targetNode?.workspaces?.values?.sortedBy { it.createTime.seconds }.orEmpty() }
    var targetWorkspace by remember { mutableStateOf(session.workspace) }
    var targetAgentId by remember {
        mutableStateOf(
            targetAgents.firstOrNull { it.id != session.agent }?.id
                ?: targetAgents.firstOrNull()?.id
                ?: session.agent,
        )
    }
    val chosenAgent = targetAgents.firstOrNull { it.id == targetAgentId } ?: targetAgents.firstOrNull()
    var targetModel by remember(targetNodeId, chosenAgent?.id) { mutableStateOf(chosenAgent?.defaultModel ?: "") }
    var submitting by remember { mutableStateOf(false) }
    val attempt = rememberAttempt()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            Modifier.fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("上下文交接（Context Handoff）", style = MaterialTheme.typography.titleMedium)
            Muted("零额外 Token 确定性打包当前会话上下文，在新会话中继续执行，原会话不受影响。")

            if (onlineNodes.size > 1) {
                Text("目标机器", style = MaterialTheme.typography.labelMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    for ((nid, data) in onlineNodes) {
                        FilterChip(
                            selected = nid == targetNodeId,
                            onClick = {
                                targetNodeId = nid
                                targetWorkspace = if (nid == sourceNodeId) session.workspace else data.workspaces.keys.firstOrNull().orEmpty()
                                val agents = data.agents.filter { it.unavailableReason.isBlank() }
                                targetAgentId = agents.firstOrNull { it.id == targetAgentId }?.id ?: agents.firstOrNull()?.id.orEmpty()
                            },
                            label = { Text(data.node.title) },
                        )
                    }
                }
            }

            if (targetWorkspaces.size > 1) {
                OptionPicker(
                    value = targetWorkspace,
                    options = targetWorkspaces.map { it.name to it.title },
                    label = "工作区",
                ) { targetWorkspace = it }
            }

            Text("目标智能体", style = MaterialTheme.typography.labelMedium)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (a in targetAgents) {
                    FilterChip(
                        selected = a.id == chosenAgent?.id,
                        onClick = {
                            targetAgentId = a.id
                            targetModel = a.defaultModel
                        },
                        leadingIcon = { AgentGlyph(a.id) },
                        label = { Text(a.title) },
                    )
                }
            }

            if (chosenAgent != null && chosenAgent.modelsCount > 0) {
                val visibleModels = chosenAgent.modelsList.filter { !it.hidden }
                if (visibleModels.isNotEmpty()) {
                    OptionPicker(
                        value = targetModel.ifBlank { chosenAgent.defaultModel },
                        options = visibleModels.map { it.id to it.title },
                        label = "模型",
                    ) { targetModel = it }
                }
            }

            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                OutlinedButton(onClick = onDismiss) { Text("取消") }
                Spacer(Modifier.size(8.dp))
                Button(
                    enabled = chosenAgent != null && targetWorkspace.isNotBlank() && !submitting,
                    onClick = {
                        submitting = true
                        attempt("无法交接上下文") {
                            try {
                                val res = hub.orchestration.handoffSession(handoffSessionRequest {
                                    sourceNode = sourceNodeId
                                    sourceSession = session.name
                                    this.targetNode = targetNodeId
                                    this.targetWorkspace = targetWorkspace
                                    targetAgent = chosenAgent!!.id
                                    this.targetModel = targetModel
                                }).getOrThrow()
                                store.putSession(res.targetNode, res.session)
                                onHandedOff(res.targetNode, res.session.name)
                            } finally {
                                submitting = false
                            }
                        }
                    },
                ) {
                    Text(if (submitting) "正在交接…" else "开始交接")
                }
            }
            Spacer(Modifier.height(12.dp))
        }
    }
}

private data class DraftAttachment(
    val key: Long,
    val name: String,
    val size: Long = 0L,
    val uploaded: UploadedAttachment? = null,
    val preview: ImageBitmap? = null,
)

/** The message box under a conversation, with attachments and the agent's options. */
@Composable
fun Composer(
    placeholder: String,
    running: Boolean,
    onSend: suspend (text: String, attachments: List<String>) -> Boolean,
    onStop: () -> Unit,
    enabled: Boolean = true,
    hub: Hub? = null,
    nodeId: String? = null,
    options: @Composable () -> Unit,
) {
    var text by rememberSaveable { mutableStateOf("") }
    var sending by remember { mutableStateOf(false) }
    val drafts = remember(nodeId) { mutableStateListOf<DraftAttachment>() }
    var nextKey by remember { mutableStateOf(0L) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val targetHub = hub ?: return@rememberLauncherForActivityResult
        val targetNode = nodeId ?: return@rememberLauncherForActivityResult
        for (uri in uris) {
            val key = ++nextKey
            val (name, size) = queryFileMeta(context.contentResolver, uri)
            val mime = context.contentResolver.getType(uri)
            drafts += DraftAttachment(key = key, name = name, size = size)
            scope.launch {
                try {
                    val bytes = withContext(Dispatchers.IO) { readUriBytes(context.contentResolver, uri) }
                    val uploaded = targetHub.uploadAttachment(targetNode, name, mime, bytes)
                    val preview = if (uploaded.mimeType.startsWith("image/")) {
                        withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, 256) }
                    } else {
                        null
                    }
                    val idx = drafts.indexOfFirst { it.key == key }
                    if (idx >= 0) {
                        drafts[idx] = drafts[idx].copy(
                            name = uploaded.name,
                            size = uploaded.size,
                            uploaded = uploaded,
                            preview = preview,
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    drafts.removeAll { it.key == key }
                    snackbar.showSnackbar("上传 $name 失败：${reason(e)}")
                }
            }
        }
    }

    val uploading = drafts.any { it.uploaded == null }
    val readyIds = drafts.mapNotNull { it.uploaded?.id }
    val hasContent = text.isNotBlank() || readyIds.isNotEmpty()

    Column(
        Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 12.dp, vertical = 8.dp)
            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(20.dp))
            .padding(start = 4.dp, end = 8.dp, top = 2.dp, bottom = 6.dp),
    ) {
        if (drafts.isNotEmpty()) {
            LazyRow(
                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                items(drafts, key = { it.key }) { draft ->
                    DraftAttachmentChip(draft) { drafts.removeAll { it.key == draft.key } }
                }
            }
        }
        TextField(
            value = text,
            onValueChange = { text = it },
            placeholder = { Text(placeholder) },
            enabled = enabled,
            maxLines = 6,
            colors = TextFieldDefaults.colors(
                focusedContainerColor = Color.Transparent,
                unfocusedContainerColor = Color.Transparent,
                disabledContainerColor = Color.Transparent,
                focusedIndicatorColor = Color.Transparent,
                unfocusedIndicatorColor = Color.Transparent,
                disabledIndicatorColor = Color.Transparent,
            ),
            modifier = Modifier.fillMaxWidth(),
        )
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (hub != null && nodeId != null) {
                IconButton(onClick = { picker.launch(arrayOf("*/*")) }, enabled = enabled) {
                    Icon(Icons.Filled.Add, contentDescription = "添加图片或文件")
                }
            }
            Row(
                Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) { options() }
            if (running) {
                FilledIconButton(onClick = onStop) { Icon(Icons.Filled.Close, contentDescription = "停止") }
            } else {
                FilledIconButton(
                    onClick = {
                        val trimmed = text.trim()
                        val ids = readyIds.toList()
                        sending = true
                        scope.launch {
                            val ok = try {
                                onSend(trimmed, ids)
                            } finally {
                                sending = false
                            }
                            if (ok) {
                                text = ""
                                drafts.clear()
                            }
                        }
                    },
                    enabled = enabled && !sending && !uploading && hasContent,
                ) { Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送") }
            }
        }
    }
}

@Composable
private fun DraftAttachmentChip(draft: DraftAttachment, onRemove: () -> Unit) {
    val shape = RoundedCornerShape(12.dp)
    Row(
        Modifier
            .widthIn(max = 220.dp)
            .clip(shape)
            .border(1.dp, MaterialTheme.colorScheme.outline, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .padding(start = 6.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        when {
            draft.preview != null -> Image(
                bitmap = draft.preview,
                contentDescription = draft.name,
                contentScale = ContentScale.Crop,
                modifier = Modifier.size(32.dp).clip(RoundedCornerShape(6.dp)),
            )
            draft.uploaded == null -> CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 1.5.dp)
        }
        Column(Modifier.weight(1f, fill = false)) {
            Text(draft.name, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall)
            if (draft.size > 0) {
                Text(formatBytes(draft.size), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Icon(
            Icons.Filled.Close,
            contentDescription = "移除 ${draft.name}",
            modifier = Modifier.size(18.dp).clickable(onClick = onRemove).padding(2.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private const val MAX_ATTACHMENT_BYTES = 50 * 1024 * 1024

private fun queryFileMeta(resolver: ContentResolver, uri: Uri): Pair<String, Long> {
    var name: String? = null
    var size = 0L
    resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
        if (c.moveToFirst()) {
            val nameIdx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
            if (nameIdx >= 0 && !c.isNull(nameIdx)) name = c.getString(nameIdx)
            val sizeIdx = c.getColumnIndex(OpenableColumns.SIZE)
            if (sizeIdx >= 0 && !c.isNull(sizeIdx)) size = c.getLong(sizeIdx)
        }
    }
    return (name?.takeIf { it.isNotBlank() } ?: uri.lastPathSegment?.substringAfterLast('/') ?: "file") to size
}

private fun readUriBytes(resolver: ContentResolver, uri: Uri): ByteArray {
    val stream = resolver.openInputStream(uri) ?: throw IOException("无法打开文件")
    stream.use { input ->
        val out = ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        var total = 0
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            total += n
            if (total > MAX_ATTACHMENT_BYTES) throw IOException("文件超过 50 MB 上限")
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }
}

/** A chip that picks one of an agent's models or modes. */
@Composable
fun OptionPicker(value: String, options: List<Pair<String, String>>, label: String, onChange: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        AssistChip(
            onClick = { open = true },
            label = { Text(options.firstOrNull { it.first == value }?.second ?: value.ifBlank { "默认$label" }, maxLines = 1) },
            trailingIcon = { Icon(Icons.Filled.ArrowDropDown, null, Modifier.size(16.dp)) },
        )
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            for ((id, title) in options) {
                DropdownMenuItem(text = { Text(title) }, onClick = {
                    open = false
                    if (id != value) onChange(id)
                })
            }
        }
    }
}
