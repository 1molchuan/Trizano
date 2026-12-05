package top.onemolchuan.code.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.outlined.Assignment
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.CheckBox
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Psychology
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.connectrpc.Code
import com.connectrpc.ConnectException
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import trizano.node.v1.AgentMemoryFile
import trizano.node.v1.AgentMemoryKind
import trizano.node.v1.AgentMemoryScope
import trizano.node.v1.Note
import trizano.node.v1.NoteSource
import trizano.node.v1.Plan
import trizano.node.v1.ProjectTodo
import trizano.node.v1.SendMode
import trizano.node.v1.SessionState
import trizano.node.v1.clearDoneTodosRequest
import trizano.node.v1.createNoteRequest
import trizano.node.v1.createPlanRequest
import trizano.node.v1.createSessionRequest
import trizano.node.v1.createTodoRequest
import trizano.node.v1.deleteNoteRequest
import trizano.node.v1.deletePlanRequest
import trizano.node.v1.deleteTodoRequest
import trizano.node.v1.knowledgePins
import trizano.node.v1.listAgentMemoryRequest
import trizano.node.v1.projectTodoDependencies
import trizano.node.v1.readExternalFileRequest
import trizano.node.v1.readFileRequest
import trizano.node.v1.readPlanRequest
import trizano.node.v1.reorderTodosRequest
import trizano.node.v1.sendMessageRequest
import trizano.node.v1.setPlanSessionRequest
import trizano.node.v1.updateNoteRequest
import trizano.node.v1.updateSessionRequest
import trizano.node.v1.updateTodoRequest
import trizano.node.v1.writeExternalFileRequest
import trizano.node.v1.writeFileRequest
import trizano.node.v1.writePlanRequest
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.WorkspaceKnowledge
import top.onemolchuan.code.state.displayMemoryPath
import top.onemolchuan.code.state.isTodoBlocked
import top.onemolchuan.code.state.noteExcerpt
import top.onemolchuan.code.state.noteTitle
import top.onemolchuan.code.state.parsePlanSteps
import top.onemolchuan.code.state.sortProjectTodos
import top.onemolchuan.code.state.togglePlanStep
import top.onemolchuan.code.state.workspaceKey
import top.onemolchuan.code.state.workspaceRelativePath

enum class KnowledgeTab(val label: String, val icon: ImageVector) {
    NOTES("笔记", Icons.Outlined.Description),
    TODOS("项目待办", Icons.Outlined.CheckBox),
    PLANS("计划", Icons.AutoMirrored.Outlined.Assignment),
    MEMORY("记忆与规则", Icons.Outlined.Psychology),
}

private enum class DetailMode(val label: String) {
    PREVIEW("预览"),
    EDIT("编辑"),
}

private enum class MemoryScopeTab(val label: String) {
    PROJECT("当前项目"),
    GLOBAL("全局"),
}

private sealed interface KnowledgeDetail {
    data class NoteItem(val name: String, val startInEdit: Boolean = false) : KnowledgeDetail
    data class PlanItem(val name: String, val startInEdit: Boolean = false) : KnowledgeDetail
    data class MemoryFileItem(val file: AgentMemoryFile) : KnowledgeDetail
}

private data class WorktreePrompt(
    val title: String,
    val text: String,
    val planName: String? = null,
)

/**
 * Fullscreen mobile Project Knowledge screen:
 * Notes, Project Todos, Markdown Plans (.trizano/plans/), and Native Agent Memory & Rules.
 */
@Composable
fun KnowledgeScreen(
    store: Store,
    hub: Hub,
    state: AppState,
    route: Route.Knowledge,
    appScope: CoroutineScope,
    nav: Nav,
) {
    val extra = LocalExtra.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val attempt = rememberAttempt()

    val nodeData = state.nodes[route.nodeId]
    val nodeTitle = nodeData?.node?.title?.ifBlank { route.nodeId } ?: route.nodeId
    val workspaceObj = nodeData?.workspaces?.get(route.workspace)
    val workspacePath = workspaceObj?.path.orEmpty()
    val workspaceTitle = route.workspaceTitle.ifBlank { workspaceObj?.title.orEmpty().ifBlank { route.workspace } }
    val knowledge = state.knowledge[workspaceKey(route.nodeId, route.workspace)] ?: WorkspaceKnowledge()
    val boundSession = route.sessionName?.let { nodeData?.sessions?.get(it) }
    val sessionPins = remember(boundSession?.knowledgePinsList) { boundSession?.knowledgePinsList.orEmpty().toSet() }

    val knowledgeApi = hub.node(route.nodeId).knowledge
    val sessionsApi = hub.node(route.nodeId).sessions

    var activeTab by rememberSaveable { mutableStateOf(route.initialTab) }
    var searchOpen by rememberSaveable { mutableStateOf(false) }
    var searchQuery by rememberSaveable { mutableStateOf("") }
    var memoryScope by rememberSaveable { mutableStateOf(MemoryScopeTab.PROJECT) }
    var detail by remember {
        mutableStateOf<KnowledgeDetail?>(
            route.initialItemName?.let { itemName ->
                if (route.initialTab == KnowledgeTab.PLANS) KnowledgeDetail.PlanItem(itemName)
                else KnowledgeDetail.NoteItem(itemName)
            },
        )
    }

    var loadingKnowledge by remember { mutableStateOf(!knowledge.loaded) }
    var memoryFiles by remember { mutableStateOf<List<AgentMemoryFile>>(emptyList()) }
    var memoryLoaded by remember { mutableStateOf(false) }
    var memoryLoading by remember { mutableStateOf(false) }
    var memoryError by remember { mutableStateOf<String?>(null) }
    var memoryNonce by remember { mutableIntStateOf(0) }

    // Delayed deletions hidden immediately from UI; flushed if user leaves before 5s undo window.
    val pendingDeletes = remember { mutableStateMapOf<String, Job>() }
    val pendingCommits = remember { LinkedHashMap<String, suspend () -> Unit>() }

    DisposableEffect(Unit) {
        onDispose {
            val remaining = pendingCommits.values.toList()
            pendingCommits.clear()
            pendingDeletes.values.forEach { it.cancel() }
            pendingDeletes.clear()
            for (commit in remaining) {
                appScope.launch { runCatching { commit() } }
            }
        }
    }

    fun reloadKnowledge() {
        scope.launch {
            loadingKnowledge = true
            store.refreshKnowledge(route.nodeId, route.workspace)
            loadingKnowledge = false
        }
    }

    fun reloadMemory() {
        memoryNonce++
    }

    LaunchedEffect(route.nodeId, route.workspace) {
        loadingKnowledge = !knowledge.loaded
        store.refreshKnowledge(route.nodeId, route.workspace)
        loadingKnowledge = false
    }

    LaunchedEffect(route.nodeId, route.workspace, memoryNonce) {
        memoryLoading = true
        try {
            memoryFiles = knowledgeApi.listAgentMemory(listAgentMemoryRequest {
                workspace = route.workspace
            }).getOrThrow().filesList
            memoryLoaded = true
            memoryError = null
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            memoryError = reason(e)
        } finally {
            memoryLoading = false
        }
    }

    // Plans are plain Markdown files edited by agents on disk without events: refresh every 10s while visible.
    LaunchedEffect(activeTab, detail) {
        if (activeTab != KnowledgeTab.PLANS) return@LaunchedEffect
        while (true) {
            delay(10_000L)
            store.refreshKnowledge(route.nodeId, route.workspace)
        }
    }

    fun scheduleDelete(name: String, message: String, commit: suspend () -> Unit) {
        if (name in pendingDeletes) return
        pendingCommits[name] = commit
        val job = scope.launch {
            val res = withTimeoutOrNull(5_000L) {
                snackbar.showSnackbar(
                    message = message,
                    actionLabel = "撤销",
                    duration = SnackbarDuration.Indefinite,
                )
            }
            if (res == SnackbarResult.ActionPerformed) {
                pendingCommits.remove(name)
                pendingDeletes.remove(name)
                return@launch
            }
            pendingCommits.remove(name)
            try {
                commit()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                snackbar.showSnackbar("删除失败：${reason(e)}")
            } finally {
                pendingDeletes.remove(name)
            }
        }
        pendingDeletes[name] = job
    }

    fun toggleSessionPin(resourceName: String) {
        val sess = boundSession ?: return
        val current = sess.knowledgePinsList
        val pinned = resourceName in current
        val next = if (pinned) current.filterNot { it == resourceName } else current + resourceName
        attempt(if (pinned) "无法取消钉选" else "无法钉选到会话") {
            sessionsApi.updateSession(updateSessionRequest {
                name = sess.name
                knowledgePins = knowledgePins { names += next }
            }).getOrThrow()
        }
    }

    fun sendToCurrentSession(text: String) {
        val sess = boundSession ?: return
        attempt("发送失败") {
            val mode = if (sess.state == SessionState.SESSION_STATE_RUNNING) {
                SendMode.SEND_MODE_QUEUE
            } else {
                SendMode.SEND_MODE_UNSPECIFIED
            }
            sessionsApi.sendMessage(sendMessageRequest {
                session = sess.name
                this.text = text
                this.mode = mode
            }).getOrThrow()
            snackbar.showSnackbar("已发送到当前会话")
        }
    }

    fun createAndOpenSession(promptText: String, worktreeBranch: String = "", linkPlanName: String? = null) {
        val agents = nodeData?.agents.orEmpty()
        val chosen = boundSession?.agent?.let { id -> agents.firstOrNull { it.id == id && it.unavailableReason.isEmpty() } }
            ?: agents.firstOrNull { it.unavailableReason.isEmpty() }
        if (chosen == null) {
            scope.launch { snackbar.showSnackbar("当前机器没有可用的智能体") }
            return
        }
        attempt("无法新建会话") {
            val created = sessionsApi.createSession(createSessionRequest {
                workspace = route.workspace
                agent = chosen.id
                text = promptText
                if (worktreeBranch.isNotBlank()) this.worktreeBranch = worktreeBranch
            }).getOrThrow().session
            if (linkPlanName != null) {
                knowledgeApi.setPlanSession(setPlanSessionRequest {
                    name = linkPlanName
                    session = created.name
                }).getOrThrow()
            }
            store.putSession(route.nodeId, created)
            nav.push(Route.Session(route.nodeId, created.name))
        }
    }

    var worktreeDialog by remember { mutableStateOf<WorktreePrompt?>(null) }

    BackHandler(enabled = detail != null) { detail = null }

    // Detail screens take over full screen in place.
    when (val currentDetail = detail) {
        is KnowledgeDetail.NoteItem -> {
            val note = knowledge.notes.firstOrNull { it.name == currentDetail.name }
            if (note == null) {
                detail = null
            } else {
                NoteDetailScreen(
                    hub = hub,
                    nodeId = route.nodeId,
                    workspace = route.workspace,
                    note = note,
                    startInEdit = currentDetail.startInEdit,
                    canPin = boundSession != null,
                    pinned = note.name in sessionPins,
                    onTogglePin = { toggleSessionPin(note.name) },
                    onSave = { newBody ->
                        knowledgeApi.updateNote(updateNoteRequest {
                            name = note.name
                            body = newBody
                        }).getOrThrow()
                    },
                    onBack = { detail = null },
                )
                return
            }
        }
        is KnowledgeDetail.PlanItem -> {
            val plan = knowledge.plans.firstOrNull { it.name == currentDetail.name }
            val planTodos = remember(knowledge.todos, currentDetail.name, pendingDeletes.keys.toSet()) {
                sortProjectTodos(knowledge.todos.filter { it.plan == currentDetail.name && it.name !in pendingDeletes })
            }
            PlanDetailScreen(
                hub = hub,
                nodeId = route.nodeId,
                workspace = route.workspace,
                planName = currentDetail.name,
                summary = plan,
                planTodos = planTodos,
                startInEdit = currentDetail.startInEdit,
                canPin = boundSession != null,
                pinned = currentDetail.name in sessionPins,
                onTogglePin = { toggleSessionPin(currentDetail.name) },
                onImplementNewSession = { p ->
                    createAndOpenSession("请按计划文件 ${p.path} 实施。", linkPlanName = p.name)
                },
                onImplementWorktree = { p ->
                    worktreeDialog = WorktreePrompt(
                        title = "在新 worktree 中实施计划",
                        text = "请按计划文件 ${p.path} 实施。",
                        planName = p.name,
                    )
                },
                onOpenLinkedSession = { sessName -> nav.push(Route.Session(route.nodeId, sessName)) },
                onAddPlanTodo = { text ->
                    knowledgeApi.createTodo(createTodoRequest {
                        workspace = route.workspace
                        this.text = text
                        this.plan = currentDetail.name
                    }).getOrThrow()
                },
                onTogglePlanTodo = { todo ->
                    attempt("无法更新待办") {
                        knowledgeApi.updateTodo(updateTodoRequest {
                            name = todo.name
                            done = !todo.done
                        }).getOrThrow()
                    }
                },
                onBack = { detail = null },
            )
            worktreeDialog?.let { prompt ->
                WorktreeBranchDialog(
                    title = prompt.title,
                    onDismiss = { worktreeDialog = null },
                    onConfirm = { branch ->
                        worktreeDialog = null
                        createAndOpenSession(prompt.text, worktreeBranch = branch, linkPlanName = prompt.planName)
                    },
                )
            }
            return
        }
        is KnowledgeDetail.MemoryFileItem -> {
            MemoryFileDetailScreen(
                hub = hub,
                nodeId = route.nodeId,
                workspace = route.workspace,
                workspacePath = workspacePath,
                file = currentDetail.file,
                onSaved = { reloadMemory() },
                onBack = { detail = null },
            )
            return
        }
        null -> {}
    }

    val visibleNotes = remember(knowledge.notes, pendingDeletes.keys.toSet()) {
        knowledge.notes.filterNot { it.name in pendingDeletes }
    }
    val visibleTodos = remember(knowledge.todos, pendingDeletes.keys.toSet()) {
        sortProjectTodos(knowledge.todos.filterNot { it.name in pendingDeletes })
    }
    val visiblePlans = remember(knowledge.plans, pendingDeletes.keys.toSet()) {
        knowledge.plans.filterNot { it.name in pendingDeletes }
    }

    val q = searchQuery.trim()
    val filteredNotes = remember(visibleNotes, q) {
        if (q.isEmpty()) visibleNotes else visibleNotes.filter { it.body.contains(q, ignoreCase = true) }
    }
    val filteredTodos = remember(visibleTodos, q) {
        if (q.isEmpty()) visibleTodos else visibleTodos.filter { it.text.contains(q, ignoreCase = true) }
    }
    val filteredPlans = remember(visiblePlans, q) {
        if (q.isEmpty()) visiblePlans else visiblePlans.filter { it.title.contains(q, ignoreCase = true) }
    }
    val filteredMemory = remember(memoryFiles, q) {
        if (q.isEmpty()) memoryFiles
        else memoryFiles.filter {
            it.path.contains(q, ignoreCase = true) || agentProductName(it.agent).contains(q, ignoreCase = true)
        }
    }

    val tabCounts = mapOf(
        KnowledgeTab.NOTES to filteredNotes.size,
        KnowledgeTab.TODOS to if (q.isEmpty()) filteredTodos.count { !it.done } else filteredTodos.size,
        KnowledgeTab.PLANS to filteredPlans.size,
        KnowledgeTab.MEMORY to filteredMemory.size,
    )

    // Cross-tab search: when current tab has 0 hits, jump to the first tab that has hits.
    LaunchedEffect(q, tabCounts) {
        if (q.isNotEmpty() && (tabCounts[activeTab] ?: 0) == 0) {
            KnowledgeTab.entries.firstOrNull { (tabCounts[it] ?: 0) > 0 }?.let { activeTab = it }
        }
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        // Top app bar
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            RoundIconBtn(
                icon = Icons.AutoMirrored.Filled.ArrowBack,
                contentDescription = "返回",
                onClick = nav::back,
                size = 38.dp,
                iconSize = 18.dp,
            )
            Column(Modifier.weight(1f)) {
                Text(
                    "$workspaceTitle · ${activeTab.label}",
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    if (activeTab == KnowledgeTab.MEMORY) "$nodeTitle · 原生文件直读直写" else "$nodeTitle · 项目知识",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            RoundIconBtn(
                icon = if (searchOpen) Icons.Filled.Close else Icons.Filled.Search,
                contentDescription = if (searchOpen) "关闭搜索" else "跨标签搜索",
                onClick = {
                    searchOpen = !searchOpen
                    if (!searchOpen) searchQuery = ""
                },
                size = 36.dp,
                iconSize = 18.dp,
            )
            RoundIconBtn(
                icon = Icons.Filled.Refresh,
                contentDescription = "刷新",
                onClick = {
                    reloadKnowledge()
                    reloadMemory()
                },
                size = 36.dp,
                iconSize = 18.dp,
            )
        }

        // Sub-tab bar: icon + count on narrow screens, icon + label + count on wider screens.
        BoxWithConstraints(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp)
                .padding(bottom = 8.dp),
        ) {
            val narrow = maxWidth < 460.dp
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                for (tab in KnowledgeTab.entries) {
                    val active = tab == activeTab
                    val count = tabCounts[tab] ?: 0
                    val bg = if (active) MaterialTheme.colorScheme.primaryContainer else extra.raised
                    val border = if (active) MaterialTheme.colorScheme.primary.copy(alpha = 0.45f) else extra.ring
                    val fg = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant
                    Row(
                        Modifier
                            .weight(1f)
                            .height(38.dp)
                            .clip(RoundedCornerShape(11.dp))
                            .background(bg)
                            .border(1.dp, border, RoundedCornerShape(11.dp))
                            .clickable { activeTab = tab }
                            .semantics { contentDescription = "${tab.label} $count" },
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally),
                    ) {
                        Icon(tab.icon, contentDescription = null, modifier = Modifier.size(16.dp), tint = fg)
                        if (!narrow) {
                            Text(
                                tab.label,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                                color = fg,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Text(
                            count.toString(),
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = if (active) FontWeight.Bold else FontWeight.SemiBold,
                            color = fg,
                        )
                    }
                }
            }
        }

        if (searchOpen) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp)
                    .padding(bottom = 8.dp)
                    .height(40.dp)
                    .raisedSurface(CircleShape, lift = 2.dp)
                    .padding(horizontal = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(Icons.Filled.Search, contentDescription = null, modifier = Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                BasicTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    singleLine = true,
                    textStyle = MaterialTheme.typography.bodyMedium.copy(color = MaterialTheme.colorScheme.onSurface),
                    cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                    modifier = Modifier.weight(1f),
                    decorationBox = { inner ->
                        Box(contentAlignment = Alignment.CenterStart) {
                            if (searchQuery.isEmpty()) {
                                Text("搜索笔记、项目待办、计划或记忆文件…", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f))
                            }
                            inner()
                        }
                    },
                )
                if (searchQuery.isNotEmpty()) {
                    Icon(
                        Icons.Filled.Close,
                        contentDescription = "清除搜索",
                        modifier = Modifier.size(16.dp).clickable { searchQuery = "" },
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        val activeError = if (activeTab == KnowledgeTab.MEMORY) memoryError else knowledge.error
        if (activeError != null) {
            KnowledgeErrorBanner(
                message = activeError,
                onRetry = { if (activeTab == KnowledgeTab.MEMORY) reloadMemory() else reloadKnowledge() },
            )
        }

        Box(Modifier.weight(1f).fillMaxWidth()) {
            when (activeTab) {
                KnowledgeTab.NOTES -> NotesTabContent(
                    notes = filteredNotes,
                    loading = loadingKnowledge && !knowledge.loaded,
                    searching = q.isNotEmpty(),
                    canPin = boundSession != null,
                    sessionPins = sessionPins,
                    onCreateNote = { body ->
                        knowledgeApi.createNote(createNoteRequest {
                            workspace = route.workspace
                            this.body = body
                            source = NoteSource.NOTE_SOURCE_MANUAL
                        }).getOrThrow()
                    },
                    onOpenNote = { note, startEdit -> detail = KnowledgeDetail.NoteItem(note.name, startEdit) },
                    onTogglePin = { note -> toggleSessionPin(note.name) },
                    onDeleteNote = { note ->
                        val title = noteTitle(note.body).ifBlank { "无标题笔记" }
                        scheduleDelete(note.name, "已删除笔记「$title」") {
                            knowledgeApi.deleteNote(deleteNoteRequest { name = note.name }).getOrThrow()
                        }
                    },
                )
                KnowledgeTab.TODOS -> TodosTabContent(
                    todos = filteredTodos,
                    allWorkspaceTodos = knowledge.todos,
                    plans = visiblePlans,
                    loading = loadingKnowledge && !knowledge.loaded,
                    searching = q.isNotEmpty(),
                    hasBoundSession = boundSession != null,
                    onCreateTodo = { text ->
                        knowledgeApi.createTodo(createTodoRequest {
                            workspace = route.workspace
                            this.text = text
                        }).getOrThrow()
                    },
                    onToggleDone = { todo ->
                        attempt("无法更新待办") {
                            knowledgeApi.updateTodo(updateTodoRequest {
                                name = todo.name
                                done = !todo.done
                            }).getOrThrow()
                        }
                    },
                    onUpdateText = { todo, newText ->
                        attempt("无法编辑待办") {
                            knowledgeApi.updateTodo(updateTodoRequest {
                                name = todo.name
                                text = newText
                            }).getOrThrow()
                        }
                    },
                    onSetPlan = { todo, planName ->
                        attempt("无法更新计划关联") {
                            knowledgeApi.updateTodo(updateTodoRequest {
                                name = todo.name
                                plan = planName
                                if (planName.isEmpty()) dependsOn = projectTodoDependencies {}
                            }).getOrThrow()
                        }
                    },
                    onReorder = { orderedNames ->
                        attempt("无法调整顺序") {
                            knowledgeApi.reorderTodos(reorderTodosRequest {
                                workspace = route.workspace
                                names += orderedNames
                            }).getOrThrow()
                        }
                    },
                    onSendCurrent = { todo -> sendToCurrentSession(todo.text) },
                    onSendNewSession = { todo -> createAndOpenSession(todo.text) },
                    onSendWorktree = { todo ->
                        worktreeDialog = WorktreePrompt(title = "发到新 worktree 会话", text = todo.text)
                    },
                    onDeleteTodo = { todo ->
                        scheduleDelete(todo.name, "已删除待办「${todo.text}」") {
                            knowledgeApi.deleteTodo(deleteTodoRequest { name = todo.name }).getOrThrow()
                        }
                    },
                    onClearDone = {
                        attempt("无法清除已完成待办") {
                            knowledgeApi.clearDoneTodos(clearDoneTodosRequest { workspace = route.workspace }).getOrThrow()
                        }
                    },
                )
                KnowledgeTab.PLANS -> PlansTabContent(
                    plans = filteredPlans,
                    loading = loadingKnowledge && !knowledge.loaded,
                    searching = q.isNotEmpty(),
                    canPin = boundSession != null,
                    sessionPins = sessionPins,
                    onCreatePlan = { title ->
                        val created = knowledgeApi.createPlan(createPlanRequest {
                            workspace = route.workspace
                            this.title = title
                        }).getOrThrow().plan
                        detail = KnowledgeDetail.PlanItem(created.name, startInEdit = true)
                    },
                    onOpenPlan = { plan -> detail = KnowledgeDetail.PlanItem(plan.name) },
                    onTogglePin = { plan -> toggleSessionPin(plan.name) },
                    onImplementNewSession = { plan ->
                        createAndOpenSession("请按计划文件 ${plan.path} 实施。", linkPlanName = plan.name)
                    },
                    onImplementWorktree = { plan ->
                        worktreeDialog = WorktreePrompt(
                            title = "在新 worktree 中实施计划",
                            text = "请按计划文件 ${plan.path} 实施。",
                            planName = plan.name,
                        )
                    },
                    onOpenLinkedSession = { sessName -> nav.push(Route.Session(route.nodeId, sessName)) },
                    onDeletePlan = { plan ->
                        scheduleDelete(plan.name, "已删除计划「${plan.title}」") {
                            knowledgeApi.deletePlan(deletePlanRequest { name = plan.name }).getOrThrow()
                        }
                    },
                )
                KnowledgeTab.MEMORY -> MemoryTabContent(
                    files = filteredMemory,
                    workspacePath = workspacePath,
                    nodeTitle = nodeTitle,
                    scopeTab = memoryScope,
                    loading = memoryLoading && !memoryLoaded,
                    onSelectScope = { memoryScope = it },
                    onOpenFile = { file -> detail = KnowledgeDetail.MemoryFileItem(file) },
                )
            }
        }
    }

    worktreeDialog?.let { prompt ->
        WorktreeBranchDialog(
            title = prompt.title,
            onDismiss = { worktreeDialog = null },
            onConfirm = { branch ->
                worktreeDialog = null
                createAndOpenSession(prompt.text, worktreeBranch = branch, linkPlanName = prompt.planName)
            },
        )
    }
}

@Composable
private fun KnowledgeErrorBanner(message: String, onRetry: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.error.copy(alpha = 0.12f))
            .border(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.35f), RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            message,
            Modifier.weight(1f),
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.error,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        TextButton(onClick = onRetry, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) {
            Text("重试", style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
private fun QuickAddBar(
    value: String,
    placeholder: String,
    actionLabel: String,
    onValueChange: (String) -> Unit,
    onSubmit: () -> Unit,
) {
    val extra = LocalExtra.current
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(extra.raised)
            .border(1.dp, extra.ring, RoundedCornerShape(14.dp))
            .padding(start = 12.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = MaterialTheme.colorScheme.onSurface),
            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { if (value.isNotBlank()) onSubmit() }),
            modifier = Modifier.weight(1f),
            decorationBox = { inner ->
                Box(contentAlignment = Alignment.CenterStart) {
                    if (value.isEmpty()) {
                        Text(placeholder, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f))
                    }
                    inner()
                }
            },
        )
        Button(
            onClick = onSubmit,
            enabled = value.isNotBlank(),
            shape = CircleShape,
            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
            modifier = Modifier.height(30.dp),
        ) {
            Text(actionLabel, style = MaterialTheme.typography.labelMedium)
        }
    }
}

// ==================== Tab 1: Notes ====================

@Composable
private fun NotesTabContent(
    notes: List<Note>,
    loading: Boolean,
    searching: Boolean,
    canPin: Boolean,
    sessionPins: Set<String>,
    onCreateNote: suspend (String) -> Unit,
    onOpenNote: (Note, Boolean) -> Unit,
    onTogglePin: (Note) -> Unit,
    onDeleteNote: (Note) -> Unit,
) {
    val extra = LocalExtra.current
    val attempt = rememberAttempt()
    var draft by rememberSaveable { mutableStateOf("") }

    fun submit() {
        val body = draft.trim()
        if (body.isEmpty()) return
        draft = ""
        attempt("无法新建笔记") { onCreateNote(body) }
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "quick-add-note") {
            QuickAddBar(
                value = draft,
                placeholder = "快速记一条项目笔记…",
                actionLabel = "添加",
                onValueChange = { draft = it },
                onSubmit = ::submit,
            )
        }

        if (loading) {
            item(key = "notes-loading") { LoadingPlaceholder() }
        } else if (notes.isEmpty()) {
            item(key = "notes-empty") {
                Muted(
                    if (searching) "没有匹配的笔记" else "还没有项目笔记，记录约定、排查结论或设计要点。",
                    Modifier.padding(vertical = 28.dp, horizontal = 8.dp),
                )
            }
        } else {
            items(notes, key = { it.name }) { note ->
                val title = remember(note.body) { noteTitle(note.body).ifBlank { "无标题笔记" } }
                val excerpt = remember(note.body) { noteExcerpt(note.body) }
                val pinned = note.name in sessionPins
                var menuOpen by remember { mutableStateOf(false) }

                Column(
                    Modifier
                        .fillMaxWidth()
                        .raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp)
                        .clickable { onOpenNote(note, false) }
                        .padding(horizontal = 12.dp, vertical = 11.dp),
                    verticalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            title,
                            Modifier.weight(1f),
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (canPin && pinned) {
                            PinPill("当前会话")
                        }
                        if (canPin) {
                            SmallActionBtn(
                                icon = Icons.Outlined.PushPin,
                                contentDescription = if (pinned) "取消钉选" else "钉选到当前会话",
                                tint = if (pinned) extra.clayEmphasized else MaterialTheme.colorScheme.onSurfaceVariant,
                                bg = if (pinned) extra.clay.copy(alpha = 0.14f) else extra.chip,
                                onClick = { onTogglePin(note) },
                            )
                        } else {
                            SmallActionBtn(
                                icon = Icons.Filled.Edit,
                                contentDescription = "编辑笔记",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                bg = extra.chip,
                                onClick = { onOpenNote(note, true) },
                            )
                        }
                        Box {
                            SmallActionBtn(
                                icon = Icons.Filled.MoreVert,
                                contentDescription = "更多操作",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                bg = extra.chip,
                                onClick = { menuOpen = true },
                            )
                            DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                                DropdownMenuItem(
                                    text = { Text("打开详情") },
                                    onClick = {
                                        menuOpen = false
                                        onOpenNote(note, false)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("编辑") },
                                    onClick = {
                                        menuOpen = false
                                        onOpenNote(note, true)
                                    },
                                )
                                if (canPin) {
                                    DropdownMenuItem(
                                        text = { Text(if (pinned) "取消钉选" else "钉选到当前会话") },
                                        onClick = {
                                            menuOpen = false
                                            onTogglePin(note)
                                        },
                                    )
                                }
                                HorizontalDivider()
                                DropdownMenuItem(
                                    text = { Text("删除", color = MaterialTheme.colorScheme.error) },
                                    onClick = {
                                        menuOpen = false
                                        onDeleteNote(note)
                                    },
                                )
                            }
                        }
                    }

                    if (excerpt.isNotBlank()) {
                        Text(
                            excerpt,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }

                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        val meta = listOf(ago(note.updateTime), noteSourceLabel(note.source))
                            .filter { it.isNotBlank() }
                            .joinToString(" · ")
                        Text(meta, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text("${note.body.length} 字 ›", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
        item { Spacer(Modifier.height(16.dp)) }
    }
}

private fun noteSourceLabel(source: NoteSource): String = when (source) {
    NoteSource.NOTE_SOURCE_SELECTION -> "会话摘录"
    NoteSource.NOTE_SOURCE_AGENT -> "智能体写入"
    else -> "手动记录"
}

// ==================== Tab 2: Project Todos ====================

@Composable
private fun TodosTabContent(
    todos: List<ProjectTodo>,
    allWorkspaceTodos: List<ProjectTodo>,
    plans: List<Plan>,
    loading: Boolean,
    searching: Boolean,
    hasBoundSession: Boolean,
    onCreateTodo: suspend (String) -> Unit,
    onToggleDone: (ProjectTodo) -> Unit,
    onUpdateText: (ProjectTodo, String) -> Unit,
    onSetPlan: (ProjectTodo, String) -> Unit,
    onReorder: (List<String>) -> Unit,
    onSendCurrent: (ProjectTodo) -> Unit,
    onSendNewSession: (ProjectTodo) -> Unit,
    onSendWorktree: (ProjectTodo) -> Unit,
    onDeleteTodo: (ProjectTodo) -> Unit,
    onClearDone: () -> Unit,
) {
    val attempt = rememberAttempt()
    var draft by rememberSaveable { mutableStateOf("") }
    var editingTodo by remember { mutableStateOf<ProjectTodo?>(null) }
    var linkingTodo by remember { mutableStateOf<ProjectTodo?>(null) }

    val todosByName = remember(allWorkspaceTodos) { allWorkspaceTodos.associateBy { it.name } }
    val plansByName = remember(plans) { plans.associateBy { it.name } }
    val undone = remember(todos) { todos.filter { !it.done } }
    val done = remember(todos) { todos.filter { it.done } }

    fun submit() {
        val text = draft.trim()
        if (text.isEmpty()) return
        draft = ""
        attempt("无法添加待办") { onCreateTodo(text) }
    }

    fun moveTodo(todo: ProjectTodo, delta: Int) {
        val names = allWorkspaceTodos.map { it.name }.toMutableList()
        val idx = names.indexOf(todo.name)
        val target = idx + delta
        if (idx < 0 || target !in names.indices) return
        names.removeAt(idx)
        names.add(target, todo.name)
        onReorder(names)
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "quick-add-todo") {
            QuickAddBar(
                value = draft,
                placeholder = "添加项目待办，回车即存…",
                actionLabel = "+",
                onValueChange = { draft = it },
                onSubmit = ::submit,
            )
        }

        if (loading) {
            item(key = "todos-loading") { LoadingPlaceholder() }
        } else if (todos.isEmpty()) {
            item(key = "todos-empty") {
                Muted(
                    if (searching) "没有匹配的项目待办" else "还没有项目待办，添加后可一键发给智能体执行。",
                    Modifier.padding(vertical = 28.dp, horizontal = 8.dp),
                )
            }
        } else {
            if (undone.isNotEmpty()) {
                item(key = "undone-todos") {
                    SurfaceGroup {
                        undone.forEachIndexed { idx, todo ->
                            if (idx > 0) GroupDivider(14.dp)
                            val blocked = isTodoBlocked(todo, todosByName)
                            val planTitle = todo.plan.takeIf { it.isNotBlank() }?.let { plansByName[it]?.title }
                            TodoRow(
                                todo = todo,
                                blocked = blocked,
                                planTitle = planTitle,
                                hasBoundSession = hasBoundSession,
                                canMoveUp = !searching && idx > 0,
                                canMoveDown = !searching && idx < undone.lastIndex,
                                hasPlans = plans.isNotEmpty(),
                                onToggleDone = { onToggleDone(todo) },
                                onPrimarySend = { if (hasBoundSession) onSendCurrent(todo) else onSendNewSession(todo) },
                                onSendCurrent = { onSendCurrent(todo) },
                                onSendNewSession = { onSendNewSession(todo) },
                                onSendWorktree = { onSendWorktree(todo) },
                                onMoveUp = { moveTodo(todo, -1) },
                                onMoveDown = { moveTodo(todo, 1) },
                                onEdit = { editingTodo = todo },
                                onLinkPlan = { linkingTodo = todo },
                                onDelete = { onDeleteTodo(todo) },
                                onClearDone = onClearDone,
                            )
                        }
                    }
                }
            }

            if (done.isNotEmpty()) {
                item(key = "done-header") {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 2.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "已完成 · ${done.size}",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            "清除已完成",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .clickable(onClick = onClearDone)
                                .padding(horizontal = 6.dp, vertical = 2.dp),
                        )
                    }
                }
                item(key = "done-todos") {
                    SurfaceGroup {
                        done.forEachIndexed { idx, todo ->
                            if (idx > 0) GroupDivider(14.dp)
                            TodoRow(
                                todo = todo,
                                blocked = false,
                                planTitle = todo.plan.takeIf { it.isNotBlank() }?.let { plansByName[it]?.title },
                                hasBoundSession = hasBoundSession,
                                canMoveUp = false,
                                canMoveDown = false,
                                hasPlans = plans.isNotEmpty(),
                                onToggleDone = { onToggleDone(todo) },
                                onPrimarySend = { if (hasBoundSession) onSendCurrent(todo) else onSendNewSession(todo) },
                                onSendCurrent = { onSendCurrent(todo) },
                                onSendNewSession = { onSendNewSession(todo) },
                                onSendWorktree = { onSendWorktree(todo) },
                                onMoveUp = {},
                                onMoveDown = {},
                                onEdit = { editingTodo = todo },
                                onLinkPlan = { linkingTodo = todo },
                                onDelete = { onDeleteTodo(todo) },
                                onClearDone = onClearDone,
                            )
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(16.dp)) }
    }

    editingTodo?.let { target ->
        var text by remember(target.name) { mutableStateOf(target.text) }
        AlertDialog(
            onDismissRequest = { editingTodo = null },
            title = { Text("编辑项目待办") },
            text = {
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    singleLine = true,
                    shape = ControlShape,
                    modifier = Modifier.fillMaxWidth(),
                )
            },
            confirmButton = {
                TextButton(
                    enabled = text.isNotBlank(),
                    onClick = {
                        editingTodo = null
                        onUpdateText(target, text.trim())
                    },
                ) { Text("保存") }
            },
            dismissButton = { TextButton(onClick = { editingTodo = null }) { Text("取消") } },
        )
    }

    linkingTodo?.let { target ->
        AlertDialog(
            onDismissRequest = { linkingTodo = null },
            title = { Text("关联到计划") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    GroupRow(
                        title = "不关联计划",
                        trailing = { TickMark(target.plan.isEmpty()) },
                        onClick = {
                            linkingTodo = null
                            onSetPlan(target, "")
                        },
                    )
                    for (plan in plans) {
                        GroupDivider(8.dp)
                        GroupRow(
                            title = plan.title,
                            trailing = { TickMark(target.plan == plan.name) },
                            onClick = {
                                linkingTodo = null
                                onSetPlan(target, plan.name)
                            },
                        )
                    }
                }
            },
            confirmButton = { TextButton(onClick = { linkingTodo = null }) { Text("关闭") } },
        )
    }
}

@Composable
private fun TodoRow(
    todo: ProjectTodo,
    blocked: Boolean,
    planTitle: String?,
    hasBoundSession: Boolean,
    canMoveUp: Boolean,
    canMoveDown: Boolean,
    hasPlans: Boolean,
    onToggleDone: () -> Unit,
    onPrimarySend: () -> Unit,
    onSendCurrent: () -> Unit,
    onSendNewSession: () -> Unit,
    onSendWorktree: () -> Unit,
    onMoveUp: () -> Unit,
    onMoveDown: () -> Unit,
    onEdit: () -> Unit,
    onLinkPlan: () -> Unit,
    onDelete: () -> Unit,
    onClearDone: () -> Unit,
) {
    val extra = LocalExtra.current
    var menuOpen by remember { mutableStateOf(false) }

    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = 12.dp, end = 8.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(9.dp),
    ) {
        Box(
            Modifier
                .size(20.dp)
                .clip(RoundedCornerShape(6.dp))
                .background(if (todo.done) extra.success else Color.Transparent)
                .border(1.5.dp, if (todo.done) extra.success else MaterialTheme.colorScheme.outline, RoundedCornerShape(6.dp))
                .clickable(onClick = onToggleDone),
            contentAlignment = Alignment.Center,
        ) {
            if (todo.done) {
                Icon(Icons.Filled.Check, contentDescription = "已完成", modifier = Modifier.size(13.dp), tint = Color.White)
            }
        }

        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(
                text = todo.text,
                style = MaterialTheme.typography.bodySmall,
                color = if (todo.done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                textDecoration = if (todo.done) TextDecoration.LineThrough else TextDecoration.None,
            )
            if (planTitle != null || blocked) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (planTitle != null) {
                        Text(
                            planTitle,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.primary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(MaterialTheme.colorScheme.primaryContainer)
                                .padding(horizontal = 6.dp, vertical = 1.dp),
                        )
                    }
                    if (blocked) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                        ) {
                            Icon(Icons.Filled.Lock, contentDescription = "依赖未完成", modifier = Modifier.size(11.dp), tint = extra.warning)
                            Text("等待前置待办", style = MaterialTheme.typography.labelSmall, color = extra.warning)
                        }
                    }
                }
            }
        }

        if (!todo.done) {
            SmallActionBtn(
                icon = Icons.AutoMirrored.Filled.Send,
                contentDescription = if (hasBoundSession) "发到当前会话" else "发到新会话",
                tint = MaterialTheme.colorScheme.primary,
                bg = MaterialTheme.colorScheme.primaryContainer,
                onClick = onPrimarySend,
            )
        }

        Box {
            SmallActionBtn(
                icon = Icons.Filled.MoreVert,
                contentDescription = "更多操作",
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                bg = extra.chip,
                onClick = { menuOpen = true },
            )
            DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                if (!todo.done) {
                    if (hasBoundSession) {
                        DropdownMenuItem(
                            text = { Text("发到当前会话") },
                            onClick = {
                                menuOpen = false
                                onSendCurrent()
                            },
                        )
                    }
                    DropdownMenuItem(
                        text = { Text("发到新会话") },
                        onClick = {
                            menuOpen = false
                            onSendNewSession()
                        },
                    )
                    DropdownMenuItem(
                        text = { Text("发到新 worktree") },
                        onClick = {
                            menuOpen = false
                            onSendWorktree()
                        },
                    )
                    HorizontalDivider()
                }
                if (canMoveUp) {
                    DropdownMenuItem(
                        text = { Text("上移") },
                        onClick = {
                            menuOpen = false
                            onMoveUp()
                        },
                    )
                }
                if (canMoveDown) {
                    DropdownMenuItem(
                        text = { Text("下移") },
                        onClick = {
                            menuOpen = false
                            onMoveDown()
                        },
                    )
                }
                DropdownMenuItem(
                    text = { Text("编辑文字") },
                    onClick = {
                        menuOpen = false
                        onEdit()
                    },
                )
                if (hasPlans) {
                    DropdownMenuItem(
                        text = { Text("关联计划") },
                        onClick = {
                            menuOpen = false
                            onLinkPlan()
                        },
                    )
                }
                if (todo.done) {
                    DropdownMenuItem(
                        text = { Text("清除已完成") },
                        onClick = {
                            menuOpen = false
                            onClearDone()
                        },
                    )
                }
                HorizontalDivider()
                DropdownMenuItem(
                    text = { Text("删除", color = MaterialTheme.colorScheme.error) },
                    onClick = {
                        menuOpen = false
                        onDelete()
                    },
                )
            }
        }
    }
}

// ==================== Tab 3: Plans ====================

@Composable
private fun PlansTabContent(
    plans: List<Plan>,
    loading: Boolean,
    searching: Boolean,
    canPin: Boolean,
    sessionPins: Set<String>,
    onCreatePlan: suspend (String) -> Unit,
    onOpenPlan: (Plan) -> Unit,
    onTogglePin: (Plan) -> Unit,
    onImplementNewSession: (Plan) -> Unit,
    onImplementWorktree: (Plan) -> Unit,
    onOpenLinkedSession: (String) -> Unit,
    onDeletePlan: (Plan) -> Unit,
) {
    val extra = LocalExtra.current
    val attempt = rememberAttempt()
    var titleDraft by rememberSaveable { mutableStateOf("") }

    fun submit() {
        val title = titleDraft.trim()
        if (title.isEmpty()) return
        titleDraft = ""
        attempt("无法新建计划") { onCreatePlan(title) }
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "quick-add-plan") {
            QuickAddBar(
                value = titleDraft,
                placeholder = "新建计划标题（写入 .trizano/plans/）…",
                actionLabel = "新建",
                onValueChange = { titleDraft = it },
                onSubmit = ::submit,
            )
        }

        if (loading) {
            item(key = "plans-loading") { LoadingPlaceholder() }
        } else if (plans.isEmpty()) {
            item(key = "plans-empty") {
                Muted(
                    if (searching) "没有匹配的计划" else "还没有项目计划。计划以 Markdown 保存在 .trizano/plans/，进度按 ## Steps 勾选框统计。",
                    Modifier.padding(vertical = 28.dp, horizontal = 8.dp),
                )
            }
        } else {
            items(plans, key = { it.name }) { plan ->
                val pinned = plan.name in sessionPins
                var menuOpen by remember { mutableStateOf(false) }

                Column(
                    Modifier
                        .fillMaxWidth()
                        .raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp)
                        .clickable { onOpenPlan(plan) }
                        .padding(horizontal = 12.dp, vertical = 11.dp),
                    verticalArrangement = Arrangement.spacedBy(7.dp),
                ) {
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            plan.title.ifBlank { "未命名计划" },
                            Modifier.weight(1f),
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (canPin && pinned) {
                            PinPill("当前会话")
                        }
                        if (plan.hasProgress() && plan.progress.total > 0) {
                            Text(
                                "${plan.progress.done}/${plan.progress.total}",
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = extra.success,
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(extra.success.copy(alpha = 0.14f))
                                    .padding(horizontal = 7.dp, vertical = 2.dp),
                            )
                        }
                        if (canPin) {
                            SmallActionBtn(
                                icon = Icons.Outlined.PushPin,
                                contentDescription = if (pinned) "取消钉选" else "钉选到当前会话",
                                tint = if (pinned) extra.clayEmphasized else MaterialTheme.colorScheme.onSurfaceVariant,
                                bg = if (pinned) extra.clay.copy(alpha = 0.14f) else extra.chip,
                                onClick = { onTogglePin(plan) },
                            )
                        } else {
                            SmallActionBtn(
                                icon = Icons.Filled.PlayArrow,
                                contentDescription = "在新会话中实施",
                                tint = MaterialTheme.colorScheme.primary,
                                bg = MaterialTheme.colorScheme.primaryContainer,
                                onClick = { onImplementNewSession(plan) },
                            )
                        }
                        Box {
                            SmallActionBtn(
                                icon = Icons.Filled.MoreVert,
                                contentDescription = "更多操作",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                bg = extra.chip,
                                onClick = { menuOpen = true },
                            )
                            DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                                DropdownMenuItem(
                                    text = { Text("打开详情") },
                                    onClick = {
                                        menuOpen = false
                                        onOpenPlan(plan)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("在新会话中实施") },
                                    onClick = {
                                        menuOpen = false
                                        onImplementNewSession(plan)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("在新 worktree 中实施") },
                                    onClick = {
                                        menuOpen = false
                                        onImplementWorktree(plan)
                                    },
                                )
                                if (canPin) {
                                    DropdownMenuItem(
                                        text = { Text(if (pinned) "取消钉选" else "钉选到当前会话") },
                                        onClick = {
                                            menuOpen = false
                                            onTogglePin(plan)
                                        },
                                    )
                                }
                                if (plan.session.isNotBlank()) {
                                    DropdownMenuItem(
                                        text = { Text("打开关联会话") },
                                        onClick = {
                                            menuOpen = false
                                            onOpenLinkedSession(plan.session)
                                        },
                                    )
                                }
                                HorizontalDivider()
                                DropdownMenuItem(
                                    text = { Text("删除", color = MaterialTheme.colorScheme.error) },
                                    onClick = {
                                        menuOpen = false
                                        onDeletePlan(plan)
                                    },
                                )
                            }
                        }
                    }

                    if (plan.hasProgress() && plan.progress.total > 0) {
                        val ratio = (plan.progress.done.toFloat() / plan.progress.total.toFloat()).coerceIn(0f, 1f)
                        LinearProgressIndicator(
                            progress = { ratio },
                            modifier = Modifier.fillMaxWidth().height(5.dp).clip(CircleShape),
                            color = extra.success,
                            trackColor = extra.chip,
                            strokeCap = StrokeCap.Round,
                        )
                    }

                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(ago(plan.updateTime), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (plan.session.isNotBlank()) {
                            Text(
                                "查看关联会话 ›",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { onOpenLinkedSession(plan.session) }
                                    .padding(horizontal = 4.dp, vertical = 1.dp),
                            )
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(16.dp)) }
    }
}

// ==================== Tab 4: Memory & Rules ====================

@Composable
private fun MemoryTabContent(
    files: List<AgentMemoryFile>,
    workspacePath: String,
    nodeTitle: String,
    scopeTab: MemoryScopeTab,
    loading: Boolean,
    onSelectScope: (MemoryScopeTab) -> Unit,
    onOpenFile: (AgentMemoryFile) -> Unit,
) {
    val extra = LocalExtra.current
    val projectFiles = remember(files) { files.filter { it.scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_PROJECT } }
    val globalFiles = remember(files) { files.filter { it.scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_GLOBAL } }
    val shown = if (scopeTab == MemoryScopeTab.PROJECT) projectFiles else globalFiles
    val grouped = remember(shown) { shown.groupBy { it.agent } }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "memory-scope-seg") {
            SegmentedPill(
                options = listOf(
                    MemoryScopeTab.PROJECT to "当前项目 (${projectFiles.size})",
                    MemoryScopeTab.GLOBAL to "全局 (${globalFiles.size})",
                ),
                selected = scopeTab,
                onSelect = onSelectScope,
                modifier = Modifier.fillMaxWidth(),
                height = 36.dp,
            )
        }

        if (scopeTab == MemoryScopeTab.GLOBAL) {
            item(key = "global-scope-note") {
                Text(
                    "全局文件位于 $nodeTitle 主目录下，对该机器上所有工作区的对应智能体生效。保存时校验 sha256 防冲突。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(extra.chip)
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                )
            }
        }

        if (loading) {
            item(key = "memory-loading") { LoadingPlaceholder() }
        } else if (grouped.isEmpty()) {
            item(key = "memory-empty") {
                Muted(
                    if (scopeTab == MemoryScopeTab.PROJECT) "当前项目没有探测到智能体的指令或记忆文件。"
                    else "该节点没有探测到智能体的全局指令文件。",
                    Modifier.padding(vertical = 28.dp, horizontal = 8.dp),
                )
            }
        } else {
            for ((agentId, agentFiles) in grouped) {
                item(key = "mem-hdr:$scopeTab:$agentId") {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(7.dp),
                    ) {
                        AgentBrandIcon(agentId, size = 16.dp)
                        Text(
                            agentProductName(agentId),
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.weight(1f),
                        )
                        Text("${agentFiles.size} 个文件", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                item(key = "mem-grp:$scopeTab:$agentId") {
                    SurfaceGroup {
                        agentFiles.forEachIndexed { idx, file ->
                            if (idx > 0) GroupDivider(14.dp)
                            val shownPath = remember(file.path, workspacePath) { displayMemoryPath(file.path, workspacePath) }
                            val kindText = memoryKindLabel(file.kind, file.scope)
                            val meta = if (file.exists) {
                                listOf(kindText, formatBytes(file.size), ago(file.modifyTime))
                                    .filter { it.isNotBlank() }
                                    .joinToString(" · ")
                            } else {
                                "$kindText · 尚未创建 · 点击新建"
                            }
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .clickable { onOpenFile(file) }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(
                                        shownPath,
                                        style = Mono,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (file.exists) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        meta,
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                if (file.exists) {
                                    Icon(
                                        Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                        contentDescription = "打开文件",
                                        modifier = Modifier.size(18.dp),
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                } else {
                                    Text(
                                        "新建",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(extra.chip)
                                            .padding(horizontal = 8.dp, vertical = 2.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(16.dp)) }
    }
}

private fun memoryKindLabel(kind: AgentMemoryKind, scope: AgentMemoryScope): String = when (kind) {
    AgentMemoryKind.AGENT_MEMORY_KIND_RULE -> "规则"
    AgentMemoryKind.AGENT_MEMORY_KIND_MEMORY -> "自动记忆"
    else -> if (scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_GLOBAL) "用户级指令" else "项目指令"
}

// ==================== Detail Screens (Preview / Edit Switch) ====================

@Composable
private fun NoteDetailScreen(
    hub: Hub,
    nodeId: String,
    workspace: String,
    note: Note,
    startInEdit: Boolean,
    canPin: Boolean,
    pinned: Boolean,
    onTogglePin: () -> Unit,
    onSave: suspend (String) -> Unit,
    onBack: () -> Unit,
) {
    val extra = LocalExtra.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    var mode by rememberSaveable(note.name) { mutableStateOf(if (startInEdit) DetailMode.EDIT else DetailMode.PREVIEW) }
    var draft by rememberSaveable(note.name) { mutableStateOf(note.body) }
    var saving by remember { mutableStateOf(false) }
    val dirty = draft != note.body
    val title = remember(draft) { noteTitle(draft).ifBlank { "无标题笔记" } }

    // Keep draft synchronized when server updates and user has no local edits.
    LaunchedEffect(note.body) {
        if (!dirty) draft = note.body
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        DetailTopBar(
            title = title,
            subtitle = if (dirty) "正在编辑 · 未保存" else "笔记 · 已保存",
            subtitleWarning = dirty,
            mode = mode,
            onModeChange = { mode = it },
            onBack = onBack,
        )

        if (canPin) {
            SurfaceGroup(Modifier.padding(horizontal = 14.dp, vertical = 4.dp)) {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    if (pinned) PinPill("已钉到当前会话") else Muted("未钉选到当前会话")
                    OutlinedButton(
                        onClick = onTogglePin,
                        shape = CircleShape,
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                        modifier = Modifier.height(30.dp),
                    ) {
                        Text(if (pinned) "取消钉选" else "钉选到会话", style = MaterialTheme.typography.labelMedium)
                    }
                }
            }
        }

        if (mode == DetailMode.PREVIEW) {
            Column(
                Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(14.dp),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp)
                        .padding(14.dp),
                ) {
                    if (draft.isBlank()) {
                        Muted("笔记为空，切换到「编辑」写点内容。")
                    } else {
                        StreamingMd(draft, streaming = false, hub = hub, nodeId = nodeId, workspace = workspace)
                    }
                }
            }
        } else {
            MarkdownEditorBody(
                value = draft,
                onValueChange = { draft = it },
                dirty = dirty,
                saving = saving,
                canSave = draft.isNotBlank() && dirty,
                onDiscard = { draft = note.body },
                onSave = {
                    val toSave = draft
                    saving = true
                    scope.launch {
                        try {
                            onSave(toSave)
                            snackbar.showSnackbar("已保存笔记")
                        } catch (e: CancellationException) {
                            throw e
                        } catch (e: Exception) {
                            snackbar.showSnackbar("保存失败：${reason(e)}")
                        } finally {
                            saving = false
                        }
                    }
                },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun PlanDetailScreen(
    hub: Hub,
    nodeId: String,
    workspace: String,
    planName: String,
    summary: Plan?,
    planTodos: List<ProjectTodo>,
    startInEdit: Boolean,
    canPin: Boolean,
    pinned: Boolean,
    onTogglePin: () -> Unit,
    onImplementNewSession: (Plan) -> Unit,
    onImplementWorktree: (Plan) -> Unit,
    onOpenLinkedSession: (String) -> Unit,
    onAddPlanTodo: suspend (String) -> Unit,
    onTogglePlanTodo: (ProjectTodo) -> Unit,
    onBack: () -> Unit,
) {
    val extra = LocalExtra.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val attempt = rememberAttempt()
    val knowledgeApi = hub.node(nodeId).knowledge

    var mode by rememberSaveable(planName) { mutableStateOf(if (startInEdit) DetailMode.EDIT else DetailMode.PREVIEW) }
    var loadedPlan by remember(planName) { mutableStateOf(summary) }
    var serverText by remember(planName) { mutableStateOf("") }
    var draft by rememberSaveable(planName) { mutableStateOf("") }
    var sha256 by remember(planName) { mutableStateOf("") }
    var loading by remember(planName) { mutableStateOf(true) }
    var loadError by remember(planName) { mutableStateOf<String?>(null) }
    var conflict by remember(planName) { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    var implMenuOpen by remember { mutableStateOf(false) }
    var todoDraft by rememberSaveable(planName) { mutableStateOf("") }

    val dirty = !loading && draft != serverText

    fun load(overwriteDraft: Boolean) {
        scope.launch {
            loading = true
            try {
                val res = knowledgeApi.readPlan(readPlanRequest { name = planName }).getOrThrow()
                loadedPlan = res.plan
                serverText = res.text
                sha256 = res.sha256
                if (overwriteDraft || !dirty) draft = res.text
                conflict = false
                loadError = null
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                loadError = reason(e)
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(planName) { load(overwriteDraft = true) }

    fun writePlanText(textToWrite: String, forceOverwrite: Boolean) {
        saving = true
        scope.launch {
            try {
                val expected = if (forceOverwrite) {
                    knowledgeApi.readPlan(readPlanRequest { name = planName }).getOrThrow().sha256
                } else {
                    sha256
                }
                val res = knowledgeApi.writePlan(writePlanRequest {
                    name = planName
                    text = textToWrite
                    expectedSha256 = expected
                }).getOrThrow()
                loadedPlan = res.plan
                serverText = textToWrite
                draft = textToWrite
                sha256 = res.sha256
                conflict = false
                snackbar.showSnackbar("已保存计划")
            } catch (e: CancellationException) {
                throw e
            } catch (e: ConnectException) {
                if (e.code == Code.FAILED_PRECONDITION) {
                    conflict = true
                } else {
                    snackbar.showSnackbar("保存失败：${reason(e)}")
                }
            } catch (e: Exception) {
                snackbar.showSnackbar("保存失败：${reason(e)}")
            } finally {
                saving = false
            }
        }
    }

    val plan = loadedPlan ?: summary
    val steps = remember(draft) { parsePlanSteps(draft) }
    val doneSteps = steps.count { it.checked }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        DetailTopBar(
            title = plan?.title?.ifBlank { "计划" } ?: "计划",
            subtitle = when {
                conflict -> "磁盘文件已变动"
                dirty -> "计划 · 未保存"
                else -> "计划 · 已保存"
            },
            subtitleWarning = dirty || conflict,
            mode = mode,
            onModeChange = { mode = it },
            onBack = onBack,
        )

        if (conflict) {
            ConflictBanner(
                onReload = { load(overwriteDraft = true) },
                onOverwrite = { writePlanText(draft, forceOverwrite = true) },
            )
        }
        loadError?.let { err ->
            KnowledgeErrorBanner(message = err, onRetry = { load(overwriteDraft = true) })
        }

        // Status, pin & implement bar
        SurfaceGroup(Modifier.padding(horizontal = 14.dp, vertical = 4.dp)) {
            Column(Modifier.padding(horizontal = 12.dp, vertical = 9.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (canPin && pinned) PinPill("已钉到当前会话")
                    if (steps.isNotEmpty()) {
                        Text(
                            "进度 $doneSteps / ${steps.size}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Spacer(Modifier.weight(1f))
                    if (canPin) {
                        OutlinedButton(
                            onClick = onTogglePin,
                            shape = CircleShape,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
                            modifier = Modifier.height(28.dp),
                        ) {
                            Text(if (pinned) "取消钉选" else "钉选", style = MaterialTheme.typography.labelSmall)
                        }
                    }
                    if (plan != null) {
                        Box {
                            Button(
                                onClick = { implMenuOpen = true },
                                shape = CircleShape,
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
                                modifier = Modifier.height(28.dp),
                            ) {
                                Text("实施 ▾", style = MaterialTheme.typography.labelSmall)
                            }
                            DropdownMenu(expanded = implMenuOpen, onDismissRequest = { implMenuOpen = false }) {
                                DropdownMenuItem(
                                    text = { Text("在新会话中实施") },
                                    onClick = {
                                        implMenuOpen = false
                                        onImplementNewSession(plan)
                                    },
                                )
                                DropdownMenuItem(
                                    text = { Text("在新 worktree 中实施") },
                                    onClick = {
                                        implMenuOpen = false
                                        onImplementWorktree(plan)
                                    },
                                )
                                if (plan.session.isNotBlank()) {
                                    HorizontalDivider()
                                    DropdownMenuItem(
                                        text = { Text("打开关联会话") },
                                        onClick = {
                                            implMenuOpen = false
                                            onOpenLinkedSession(plan.session)
                                        },
                                    )
                                }
                            }
                        }
                    }
                }
                if (steps.isNotEmpty()) {
                    LinearProgressIndicator(
                        progress = { (doneSteps.toFloat() / steps.size.toFloat()).coerceIn(0f, 1f) },
                        modifier = Modifier.fillMaxWidth().height(5.dp).clip(CircleShape),
                        color = extra.success,
                        trackColor = extra.chip,
                        strokeCap = StrokeCap.Round,
                    )
                }
            }
        }

        if (loading && serverText.isEmpty()) {
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                LoadingPlaceholder()
            }
        } else if (mode == DetailMode.PREVIEW) {
            Column(
                Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (steps.isNotEmpty()) {
                    SurfaceGroup {
                        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("## Steps（$doneSteps/${steps.size}）", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold)
                            for (step in steps) {
                                Row(
                                    Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable(enabled = !saving) {
                                            val updated = togglePlanStep(draft, step.lineIndex)
                                            draft = updated
                                            writePlanText(updated, forceOverwrite = false)
                                        }
                                        .padding(vertical = 4.dp),
                                    verticalAlignment = Alignment.Top,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Box(
                                        Modifier
                                            .padding(top = 2.dp)
                                            .size(17.dp)
                                            .clip(RoundedCornerShape(5.dp))
                                            .background(if (step.checked) extra.success else Color.Transparent)
                                            .border(1.5.dp, if (step.checked) extra.success else MaterialTheme.colorScheme.outline, RoundedCornerShape(5.dp)),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        if (step.checked) {
                                            Icon(Icons.Filled.Check, contentDescription = null, modifier = Modifier.size(12.dp), tint = Color.White)
                                        }
                                    }
                                    Text(
                                        step.text,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = if (step.checked) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                                        textDecoration = if (step.checked) TextDecoration.LineThrough else TextDecoration.None,
                                    )
                                }
                            }
                        }
                    }
                }

                Box(
                    Modifier
                        .fillMaxWidth()
                        .raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp)
                        .padding(14.dp),
                ) {
                    if (draft.isBlank()) {
                        Muted("计划正文为空，切换到「编辑」编写步骤。")
                    } else {
                        StreamingMd(draft, streaming = false, hub = hub, nodeId = nodeId, workspace = workspace)
                    }
                }

                // Linked project todos below the plan body
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("关联的项目待办（${planTodos.size}）", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    QuickAddBar(
                        value = todoDraft,
                        placeholder = "为本计划添加一条待办…",
                        actionLabel = "+",
                        onValueChange = { todoDraft = it },
                        onSubmit = {
                            val t = todoDraft.trim()
                            if (t.isNotEmpty()) {
                                todoDraft = ""
                                attempt("无法添加待办") { onAddPlanTodo(t) }
                            }
                        },
                    )
                    if (planTodos.isNotEmpty()) {
                        SurfaceGroup {
                            planTodos.forEachIndexed { idx, t ->
                                if (idx > 0) GroupDivider(14.dp)
                                Row(
                                    Modifier
                                        .fillMaxWidth()
                                        .clickable { onTogglePlanTodo(t) }
                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Box(
                                        Modifier
                                            .size(17.dp)
                                            .clip(RoundedCornerShape(5.dp))
                                            .background(if (t.done) extra.success else Color.Transparent)
                                            .border(1.5.dp, if (t.done) extra.success else MaterialTheme.colorScheme.outline, RoundedCornerShape(5.dp)),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        if (t.done) {
                                            Icon(Icons.Filled.Check, contentDescription = null, modifier = Modifier.size(12.dp), tint = Color.White)
                                        }
                                    }
                                    Text(
                                        t.text,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = if (t.done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
                                        textDecoration = if (t.done) TextDecoration.LineThrough else TextDecoration.None,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        } else {
            MarkdownEditorBody(
                value = draft,
                onValueChange = { draft = it },
                dirty = dirty,
                saving = saving,
                canSave = dirty,
                onDiscard = {
                    draft = serverText
                    conflict = false
                },
                onSave = { writePlanText(draft, forceOverwrite = false) },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun MemoryFileDetailScreen(
    hub: Hub,
    nodeId: String,
    workspace: String,
    workspacePath: String,
    file: AgentMemoryFile,
    onSaved: () -> Unit,
    onBack: () -> Unit,
) {
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val filesApi = hub.node(nodeId).files
    val relPath = remember(file.path, workspacePath) { workspaceRelativePath(file.path, workspacePath) }
    val displayPath = remember(file.path, workspacePath) { displayMemoryPath(file.path, workspacePath) }

    var mode by rememberSaveable(file.path) { mutableStateOf(if (file.exists) DetailMode.PREVIEW else DetailMode.EDIT) }
    var serverText by remember(file.path) { mutableStateOf("") }
    var draft by rememberSaveable(file.path) { mutableStateOf("") }
    var sha256 by remember(file.path) { mutableStateOf("") }
    var existsOnDisk by remember(file.path) { mutableStateOf(file.exists) }
    var loading by remember(file.path) { mutableStateOf(file.exists) }
    var loadError by remember(file.path) { mutableStateOf<String?>(null) }
    var conflict by remember(file.path) { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }

    val dirty = !loading && (draft != serverText || (!existsOnDisk && draft.isNotEmpty()))

    fun load(overwriteDraft: Boolean) {
        scope.launch {
            loading = true
            try {
                if (relPath != null) {
                    val res = filesApi.readFile(readFileRequest {
                        this.workspace = workspace
                        this.path = relPath
                    }).getOrThrow()
                    serverText = res.text
                    sha256 = res.sha256
                } else {
                    val res = filesApi.readExternalFile(readExternalFileRequest {
                        this.path = file.path
                    }).getOrThrow()
                    serverText = res.text
                    sha256 = res.sha256
                }
                existsOnDisk = true
                if (overwriteDraft || !dirty) draft = serverText
                conflict = false
                loadError = null
            } catch (e: CancellationException) {
                throw e
            } catch (e: ConnectException) {
                if (e.code == Code.NOT_FOUND) {
                    existsOnDisk = false
                    serverText = ""
                    sha256 = ""
                    if (overwriteDraft) draft = ""
                    conflict = false
                    loadError = null
                } else {
                    loadError = reason(e)
                }
            } catch (e: Exception) {
                loadError = reason(e)
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(file.path) {
        if (file.exists) load(overwriteDraft = true)
    }

    fun save(forceOverwrite: Boolean) {
        saving = true
        scope.launch {
            try {
                val nextSha = if (relPath != null) {
                    filesApi.writeFile(writeFileRequest {
                        this.workspace = workspace
                        this.path = relPath
                        this.text = draft
                        if (!forceOverwrite) this.expectedSha256 = sha256
                        this.force = forceOverwrite
                    }).getOrThrow().sha256
                } else {
                    val expected = if (forceOverwrite) {
                        try {
                            filesApi.readExternalFile(readExternalFileRequest { path = file.path }).getOrThrow().sha256
                        } catch (e: ConnectException) {
                            if (e.code == Code.NOT_FOUND) "" else throw e
                        }
                    } else {
                        sha256
                    }
                    filesApi.writeExternalFile(writeExternalFileRequest {
                        this.path = file.path
                        this.text = draft
                        this.expectedSha256 = expected
                    }).getOrThrow().sha256
                }
                serverText = draft
                sha256 = nextSha
                existsOnDisk = true
                conflict = false
                onSaved()
                snackbar.showSnackbar("已保存 $displayPath")
            } catch (e: CancellationException) {
                throw e
            } catch (e: ConnectException) {
                if (e.code == Code.FAILED_PRECONDITION) {
                    conflict = true
                } else {
                    snackbar.showSnackbar("保存失败：${reason(e)}")
                }
            } catch (e: Exception) {
                snackbar.showSnackbar("保存失败：${reason(e)}")
            } finally {
                saving = false
            }
        }
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        DetailTopBar(
            title = displayPath,
            subtitle = buildString {
                append(agentProductName(file.agent))
                append(" · ")
                append(
                    when {
                        conflict -> "磁盘文件已变动"
                        !existsOnDisk -> "新建文件"
                        dirty -> "未保存"
                        else -> "已保存"
                    },
                )
            },
            subtitleWarning = dirty || conflict,
            mode = mode,
            onModeChange = { mode = it },
            onBack = onBack,
        )

        if (conflict) {
            ConflictBanner(
                onReload = { load(overwriteDraft = true) },
                onOverwrite = { save(forceOverwrite = true) },
            )
        }
        loadError?.let { err ->
            KnowledgeErrorBanner(message = err, onRetry = { load(overwriteDraft = true) })
        }

        if (loading) {
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                LoadingPlaceholder()
            }
        } else if (mode == DetailMode.PREVIEW) {
            Column(
                Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(14.dp),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp)
                        .padding(14.dp),
                ) {
                    if (draft.isBlank()) {
                        Muted("文件为空，切换到「编辑」编写内容。")
                    } else {
                        StreamingMd(draft, streaming = false, hub = hub, nodeId = nodeId, workspace = workspace)
                    }
                }
            }
        } else {
            MarkdownEditorBody(
                value = draft,
                onValueChange = { draft = it },
                dirty = dirty,
                saving = saving,
                canSave = dirty || !existsOnDisk,
                onDiscard = {
                    draft = serverText
                    conflict = false
                },
                onSave = { save(forceOverwrite = false) },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
        }
    }
}

// ==================== Shared Detail Components ====================

@Composable
private fun DetailTopBar(
    title: String,
    subtitle: String,
    subtitleWarning: Boolean,
    mode: DetailMode,
    onModeChange: (DetailMode) -> Unit,
    onBack: () -> Unit,
) {
    val extra = LocalExtra.current
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        RoundIconBtn(
            icon = Icons.AutoMirrored.Filled.ArrowBack,
            contentDescription = "返回列表",
            onClick = onBack,
            size = 38.dp,
            iconSize = 18.dp,
        )
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = if (subtitleWarning) extra.warning else MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        SegmentedPill(
            options = DetailMode.entries.map { it to it.label },
            selected = mode,
            onSelect = onModeChange,
            modifier = Modifier.width(116.dp),
            height = 32.dp,
        )
    }
}

@Composable
private fun ConflictBanner(onReload: () -> Unit, onOverwrite: () -> Unit) {
    val extra = LocalExtra.current
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(extra.warning.copy(alpha = 0.14f))
            .border(1.dp, extra.warning.copy(alpha = 0.35f), RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            "磁盘上的文件已被别处修改",
            Modifier.weight(1f),
            style = MaterialTheme.typography.labelSmall,
            color = extra.warning,
        )
        TextButton(onClick = onReload, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) {
            Text("重新载入", style = MaterialTheme.typography.labelSmall)
        }
        TextButton(onClick = onOverwrite, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) {
            Text("仍然覆盖", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error)
        }
    }
}

@Composable
private fun MarkdownEditorBody(
    value: String,
    onValueChange: (String) -> Unit,
    dirty: Boolean,
    saving: Boolean,
    canSave: Boolean,
    onDiscard: () -> Unit,
    onSave: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val extra = LocalExtra.current
    Column(
        modifier.padding(horizontal = 14.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(extra.raised)
                .border(1.dp, extra.ring, RoundedCornerShape(14.dp))
                .verticalScroll(rememberScrollState())
                .padding(12.dp),
        ) {
            BasicTextField(
                value = value,
                onValueChange = onValueChange,
                textStyle = Mono.copy(color = MaterialTheme.colorScheme.onSurface),
                cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                modifier = Modifier.fillMaxWidth().heightIn(min = 240.dp),
                decorationBox = { inner ->
                    Box {
                        if (value.isEmpty()) {
                            Text("输入 Markdown 内容…", style = Mono, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f))
                        }
                        inner()
                    }
                },
            )
        }
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                if (saving) "正在保存…" else "Markdown 纯文本",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(
                    onClick = onDiscard,
                    enabled = dirty && !saving,
                    shape = CircleShape,
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                    modifier = Modifier.height(34.dp),
                ) { Text("放弃", style = MaterialTheme.typography.labelMedium) }
                Button(
                    onClick = onSave,
                    enabled = canSave && !saving,
                    shape = CircleShape,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 0.dp),
                    modifier = Modifier.height(34.dp),
                ) { Text(if (saving) "保存中…" else "保存", style = MaterialTheme.typography.labelMedium) }
            }
        }
    }
}

@Composable
private fun WorktreeBranchDialog(
    title: String,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var branch by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Muted("输入新的 Git worktree 分支名：")
                OutlinedTextField(
                    value = branch,
                    onValueChange = { branch = it },
                    placeholder = { Text("例如 feat/todo-task") },
                    singleLine = true,
                    shape = ControlShape,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        },
        confirmButton = {
            TextButton(
                enabled = branch.isNotBlank(),
                onClick = { onConfirm(branch.trim()) },
            ) { Text("创建并发送") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("取消") } },
    )
}

@Composable
private fun PinPill(label: String) {
    val extra = LocalExtra.current
    Row(
        Modifier
            .clip(CircleShape)
            .background(extra.clay.copy(alpha = 0.14f))
            .padding(horizontal = 7.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Icon(Icons.Outlined.PushPin, contentDescription = null, modifier = Modifier.size(11.dp), tint = extra.clayEmphasized)
        Text(label, style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold, color = extra.clayEmphasized)
    }
}

@Composable
private fun SmallActionBtn(
    icon: ImageVector,
    contentDescription: String,
    tint: Color,
    bg: Color,
    onClick: () -> Unit,
) {
    Box(
        Modifier
            .size(30.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(bg)
            .clickable(onClick = onClick)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, modifier = Modifier.size(15.dp), tint = tint)
    }
}

@Composable
private fun LoadingPlaceholder() {
    Box(Modifier.fillMaxWidth().padding(36.dp), contentAlignment = Alignment.Center) {
        CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
    }
}
