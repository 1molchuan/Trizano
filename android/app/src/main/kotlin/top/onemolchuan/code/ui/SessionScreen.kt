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
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBar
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
                        Muted("${node.node.title} · ${workspace?.title ?: ""}")
                    }
                },
                actions = { IconButton(onClick = { confirmDelete = true }) { Icon(Icons.Filled.Delete, contentDescription = "删除会话") } },
            )
        },
    ) { insets ->
        Column(Modifier.fillMaxSize().padding(insets).imePadding()) {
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
                    items(items, key = { it.id }) { item ->
                        TimelineItem(hub, nodeId, item) { prompt, option, answers ->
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
            Composer(
                placeholder = if (running) "${agent?.title ?: session.agent} 正在工作…" else "继续对话",
                running = running,
                hub = hub,
                nodeId = nodeId,
                onSend = { text, attachments ->
                    attempt("发送失败") {
                        api.sendMessage(sendMessageRequest {
                            this.session = session.name
                            this.text = text
                            this.attachments += attachments
                        }).getOrThrow()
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

    if (confirmDelete) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("删除会话？") },
            text = { Text("「${session.title}」的记录会从节点上删除。") },
            confirmButton = {
                TextButton(onClick = {
                    confirmDelete = false
                    attempt("无法删除会话") {
                        api.deleteSession(deleteSessionRequest { name = session.name }).getOrThrow()
                        nav.back()
                    }
                }) { Text("删除", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = { TextButton(onClick = { confirmDelete = false }) { Text("取消") } },
        )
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
    onSend: (text: String, attachments: List<String>) -> Unit,
    onStop: () -> Unit,
    enabled: Boolean = true,
    hub: Hub? = null,
    nodeId: String? = null,
    options: @Composable () -> Unit,
) {
    var text by rememberSaveable { mutableStateOf("") }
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
            if (running && !hasContent && !uploading) {
                FilledIconButton(onClick = onStop) { Icon(Icons.Filled.Close, contentDescription = "停止") }
            } else {
                FilledIconButton(
                    onClick = {
                        onSend(text.trim(), readyIds)
                        text = ""
                        drafts.clear()
                    },
                    enabled = enabled && !uploading && hasContent,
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
