package top.onemolchuan.code.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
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
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.CheckBox
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Psychology
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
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
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.connectrpc.Code
import com.connectrpc.ConnectException
import kotlinx.coroutines.*
import trizano.hub.v1.Node
import trizano.node.v1.*
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.*

enum class KnowledgeTab(val label: String, val icon: ImageVector) {
    NOTES("笔记", Icons.Outlined.Description),
    TODOS("项目待办", Icons.Outlined.CheckBox),
    PLANS("计划", Icons.AutoMirrored.Outlined.Assignment),
    MEMORY("记忆与规则", Icons.Outlined.Psychology),
}

private enum class DetailMode(val label: String) { PREVIEW("预览"), EDIT("编辑") }
private enum class MemoryScopeTab(val label: String) { PROJECT("当前项目"), GLOBAL("全局") }

private sealed interface KnowledgeDetail {
    data class NoteItem(val name: String, val startInEdit: Boolean = false) : KnowledgeDetail
    data class PlanItem(val name: String, val startInEdit: Boolean = false) : KnowledgeDetail
    data class MemoryFileItem(val file: AgentMemoryFile) : KnowledgeDetail
}

private data class EditableDoc(val text: String, val sha256: String = "", val exists: Boolean = true)
private data class WorktreePrompt(val title: String, val text: String, val planName: String? = null)
private data class MenuEntry(val label: String, val danger: Boolean = false, val dividerBefore: Boolean = false, val onClick: () -> Unit)

/** Bundles workspace actions and navigation callbacks shared across the four tabs and detail views. */
private class KnowledgeHost(
    val hub: Hub,
    val node: Node?,
    val actions: KnowledgeActions,
    val boundSession: Session?,
    val sessionPins: Set<String>,
    val openDetail: (KnowledgeDetail) -> Unit,
    val openSession: (String) -> Unit,
    val togglePin: (String) -> Unit,
    val sendCurrent: (String) -> Unit,
    val startSession: (text: String, worktreeBranch: String, linkPlan: String?) -> Unit,
    val askWorktree: (WorktreePrompt) -> Unit,
    val scheduleDelete: (name: String, message: String, commit: suspend () -> Unit) -> Unit,
) {
    val canPin: Boolean get() = boundSession != null
    fun implementPlan(plan: Plan) = startSession("请按计划文件 ${plan.path} 实施。", "", plan.name)
    fun implementPlanWorktree(plan: Plan) = askWorktree(WorktreePrompt("在新 worktree 中实施计划", "请按计划文件 ${plan.path} 实施。", plan.name))
}

/** Fullscreen mobile Project Knowledge screen: Notes, Project Todos, Plans, and Native Agent Memory & Rules. */
@Composable
fun KnowledgeScreen(
    store: Store,
    hub: Hub,
    state: AppState,
    route: Route.Knowledge,
    appScope: CoroutineScope,
    nav: Nav,
) {
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val nodeData = state.nodes[route.nodeId]
    val node = nodeData?.node
    val attempt = rememberAttempt(node)
    val actions = remember(store, hub, route.nodeId, route.workspace) { KnowledgeActions(store, hub, route.nodeId, route.workspace) }

    val nodeTitle = node?.title ?: route.nodeId
    val homeDir = node?.info?.homeDir.orEmpty()
    val workspacePath = nodeData?.workspaces?.get(route.workspace)?.path.orEmpty()
    val knowledge = state.knowledge[workspaceKey(route.nodeId, route.workspace)] ?: WorkspaceKnowledge()
    val boundSession = route.sessionName?.let { nodeData?.sessions?.get(it) }
    val sessionPins = remember(boundSession?.knowledgePinsList) { boundSession?.knowledgePinsList.orEmpty().toSet() }

    var activeTab by rememberSaveable { mutableStateOf(route.initialTab) }
    var searchOpen by rememberSaveable { mutableStateOf(false) }
    var searchQuery by rememberSaveable { mutableStateOf("") }
    var memoryScope by rememberSaveable { mutableStateOf(MemoryScopeTab.PROJECT) }
    var detail by remember {
        mutableStateOf<KnowledgeDetail?>(
            route.initialItemName?.let {
                if (route.initialTab == KnowledgeTab.PLANS) KnowledgeDetail.PlanItem(it) else KnowledgeDetail.NoteItem(it)
            },
        )
    }

    var loadingKnowledge by remember { mutableStateOf(!knowledge.loaded) }
    var memoryFiles by remember { mutableStateOf<List<AgentMemoryFile>>(emptyList()) }
    var memoryLoaded by remember { mutableStateOf(false) }
    var memoryLoading by remember { mutableStateOf(false) }
    var memoryError by remember { mutableStateOf<String?>(null) }
    var memoryUnimplemented by remember { mutableStateOf(false) }
    var memoryNonce by remember { mutableIntStateOf(0) }
    var worktreeDialog by remember { mutableStateOf<WorktreePrompt?>(null) }

    val pendingDeletes = remember { mutableStateMapOf<String, Job>() }
    val pendingCommits = remember { LinkedHashMap<String, suspend () -> Unit>() }

    DisposableEffect(Unit) {
        onDispose {
            val remaining = pendingCommits.values.toList()
            pendingCommits.clear()
            pendingDeletes.values.forEach { it.cancel() }
            pendingDeletes.clear()
            remaining.forEach { commit -> appScope.attempt(snackbar, "删除失败", node) { commit() } }
        }
    }

    fun reloadKnowledge() = scope.launch {
        loadingKnowledge = true
        actions.refresh()
        loadingKnowledge = false
    }

    LaunchedEffect(route.nodeId, route.workspace) {
        loadingKnowledge = !knowledge.loaded
        actions.refresh()
        loadingKnowledge = false
    }

    LaunchedEffect(route.nodeId, route.workspace, memoryNonce) {
        memoryLoading = true
        try {
            memoryFiles = actions.listMemory()
            memoryLoaded = true
            memoryError = null
            memoryUnimplemented = false
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            memoryError = reason(e, node)
            memoryUnimplemented = e is ConnectException && e.code == Code.UNIMPLEMENTED
        } finally {
            memoryLoading = false
        }
    }

    // Plans are plain Markdown files edited directly by agents on disk without events: poll every 10s.
    LaunchedEffect(activeTab, detail) {
        if (activeTab != KnowledgeTab.PLANS) return@LaunchedEffect
        while (true) {
            delay(10_000L)
            actions.refresh()
        }
    }

    val host = KnowledgeHost(
        hub = hub,
        node = node,
        actions = actions,
        boundSession = boundSession,
        sessionPins = sessionPins,
        openDetail = { detail = it },
        openSession = { nav.push(Route.Session(route.nodeId, it)) },
        togglePin = { name ->
            boundSession?.let { sess ->
                attempt(if (name in sessionPins) "无法取消钉选" else "无法钉选到会话") { actions.togglePin(sess, name) }
            }
        },
        sendCurrent = { text ->
            boundSession?.let { sess ->
                attempt("发送失败") {
                    actions.sendToSession(sess, text)
                    snackbar.showSnackbar("已发送到当前会话")
                }
            }
        },
        startSession = { text, branch, linkPlan ->
            val agent = pickAvailableAgent(nodeData?.agents.orEmpty(), boundSession?.agent)
            if (agent == null) {
                scope.launch { snackbar.showSnackbar("当前机器没有可用的智能体") }
            } else {
                attempt("无法新建会话") {
                    val created = actions.startSession(agent.id, text, branch, linkPlan)
                    nav.push(Route.Session(route.nodeId, created.name))
                }
            }
        },
        askWorktree = { worktreeDialog = it },
        scheduleDelete = { name, message, commit ->
            if (name !in pendingDeletes) {
                pendingCommits[name] = commit
                pendingDeletes[name] = scope.launch {
                    val res = withTimeoutOrNull(5_000L) {
                        snackbar.showSnackbar(message, actionLabel = "撤销", duration = SnackbarDuration.Indefinite)
                    }
                    pendingCommits.remove(name)
                    if (res == SnackbarResult.ActionPerformed) {
                        pendingDeletes.remove(name)
                    } else {
                        attempt("删除失败") {
                            try {
                                commit()
                            } finally {
                                pendingDeletes.remove(name)
                            }
                        }
                    }
                }
            }
        },
    )

    BackHandler(enabled = detail != null) { detail = null }

    when (val d = detail) {
        is KnowledgeDetail.NoteItem -> {
            val note = knowledge.notes.firstOrNull { it.name == d.name }
            if (note == null) detail = null else NoteDetail(host, note, d.startInEdit) { detail = null }
        }
        is KnowledgeDetail.PlanItem -> {
            val plan = knowledge.plans.firstOrNull { it.name == d.name }
            val planTodos = remember(knowledge.todos, d.name, pendingDeletes.keys.toSet()) {
                sortProjectTodos(knowledge.todos.filter { it.plan == d.name && it.name !in pendingDeletes })
            }
            PlanDetail(host, d.name, plan, planTodos, d.startInEdit) { detail = null }
        }
        is KnowledgeDetail.MemoryFileItem -> MemoryFileDetail(host, workspacePath, homeDir, d.file, onSaved = { memoryNonce++ }) { detail = null }
        null -> {
            val deleted = pendingDeletes.keys.toSet()
            val visibleNotes = remember(knowledge.notes, deleted) { knowledge.notes.filterNot { it.name in deleted } }
            val visibleTodos = remember(knowledge.todos, deleted) { sortProjectTodos(knowledge.todos.filterNot { it.name in deleted }) }
            val visiblePlans = remember(knowledge.plans, deleted) { knowledge.plans.filterNot { it.name in deleted } }

            val q = searchQuery.trim()
            val filteredNotes = remember(visibleNotes, q) { if (q.isEmpty()) visibleNotes else visibleNotes.filter { it.body.contains(q, ignoreCase = true) } }
            val filteredTodos = remember(visibleTodos, q) { if (q.isEmpty()) visibleTodos else visibleTodos.filter { it.text.contains(q, ignoreCase = true) } }
            val filteredPlans = remember(visiblePlans, q) { if (q.isEmpty()) visiblePlans else visiblePlans.filter { it.title.contains(q, ignoreCase = true) } }
            val filteredMemory = remember(memoryFiles, q) {
                if (q.isEmpty()) memoryFiles else memoryFiles.filter { it.path.contains(q, ignoreCase = true) || agentProductName(it.agent).contains(q, ignoreCase = true) }
            }

            val tabCounts = mapOf(
                KnowledgeTab.NOTES to filteredNotes.size,
                KnowledgeTab.TODOS to if (q.isEmpty()) filteredTodos.count { !it.done } else filteredTodos.size,
                KnowledgeTab.PLANS to filteredPlans.size,
                KnowledgeTab.MEMORY to filteredMemory.size,
            )
            LaunchedEffect(q, tabCounts) {
                if (q.isNotEmpty() && tabCounts.getValue(activeTab) == 0) {
                    KnowledgeTab.entries.firstOrNull { tabCounts.getValue(it) > 0 }?.let { activeTab = it }
                }
            }

            Column(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).statusBarsPadding().navigationBarsPadding().imePadding()) {
                Row(Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    RoundIconBtn(Icons.AutoMirrored.Filled.ArrowBack, "返回", nav::back, size = 38.dp, iconSize = 18.dp)
                    Column(Modifier.weight(1f)) {
                        Text("${route.workspaceTitle} · ${activeTab.label}", style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(if (activeTab == KnowledgeTab.MEMORY) "$nodeTitle · 原生文件直读直写" else "$nodeTitle · 项目知识", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    RoundIconBtn(if (searchOpen) Icons.Filled.Close else Icons.Filled.Search, if (searchOpen) "关闭搜索" else "跨标签搜索", onClick = { searchOpen = !searchOpen; if (!searchOpen) searchQuery = "" }, size = 36.dp, iconSize = 18.dp)
                    RoundIconBtn(Icons.Filled.Refresh, "刷新", { reloadKnowledge(); memoryNonce++ }, size = 36.dp, iconSize = 18.dp)
                }

                KnowledgeTabBar(activeTab, tabCounts) { activeTab = it }
                if (searchOpen) SearchField(searchQuery) { searchQuery = it }

                val activeError = if (activeTab == KnowledgeTab.MEMORY) memoryError else knowledge.error
                val activeUnimplemented = if (activeTab == KnowledgeTab.MEMORY) memoryUnimplemented else knowledge.unimplemented
                if (activeError != null) {
                    KnowledgeErrorBanner(
                        message = activeError,
                        onRetry = { if (activeTab == KnowledgeTab.MEMORY) memoryNonce++ else reloadKnowledge() },
                        onOpenUpdate = if (activeUnimplemented) ({ nav.push(Route.About) }) else null,
                    )
                }

                Box(Modifier.weight(1f).fillMaxWidth()) {
                    when (activeTab) {
                        KnowledgeTab.NOTES -> NotesTabContent(host, filteredNotes, loadingKnowledge && !knowledge.loaded, q.isNotEmpty())
                        KnowledgeTab.TODOS -> TodosTabContent(host, filteredTodos, knowledge.todos, visiblePlans, loadingKnowledge && !knowledge.loaded, q.isNotEmpty())
                        KnowledgeTab.PLANS -> PlansTabContent(host, filteredPlans, loadingKnowledge && !knowledge.loaded, q.isNotEmpty())
                        KnowledgeTab.MEMORY -> MemoryTabContent(host, filteredMemory, workspacePath, homeDir, nodeTitle, memoryScope, memoryLoading && !memoryLoaded) { memoryScope = it }
                    }
                }
            }
        }
    }

    worktreeDialog?.let { p ->
        WorktreeBranchDialog(p.title, onDismiss = { worktreeDialog = null }) { branch ->
            worktreeDialog = null
            host.startSession(p.text, branch, p.planName)
        }
    }
}

@Composable
private fun KnowledgeTabBar(activeTab: KnowledgeTab, counts: Map<KnowledgeTab, Int>, onSelect: (KnowledgeTab) -> Unit) {
    val extra = LocalExtra.current
    BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 14.dp).padding(bottom = 8.dp)) {
        val narrow = maxWidth < 460.dp
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            for (tab in KnowledgeTab.entries) {
                val active = tab == activeTab
                val count = counts.getValue(tab)
                val fg = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant
                Row(
                    Modifier
                        .weight(1f).height(38.dp)
                        .clip(RoundedCornerShape(11.dp))
                        .background(if (active) MaterialTheme.colorScheme.primaryContainer else extra.raised)
                        .border(1.dp, if (active) MaterialTheme.colorScheme.primary.copy(alpha = 0.45f) else extra.ring, RoundedCornerShape(11.dp))
                        .clickable { onSelect(tab) }
                        .semantics { contentDescription = "${tab.label} $count" },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally),
                ) {
                    Icon(tab.icon, contentDescription = null, modifier = Modifier.size(16.dp), tint = fg)
                    if (!narrow) Text(tab.label, style = MaterialTheme.typography.labelMedium, fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium, color = fg, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(count.toString(), style = MaterialTheme.typography.labelSmall, fontWeight = if (active) FontWeight.Bold else FontWeight.SemiBold, color = fg)
                }
            }
        }
    }
}

@Composable
private fun SearchField(query: String, onQueryChange: (String) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 14.dp).padding(bottom = 8.dp).height(40.dp).raisedSurface(CircleShape, lift = 2.dp).padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(Icons.Filled.Search, contentDescription = null, modifier = Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        BasicTextField(
            value = query,
            onValueChange = onQueryChange,
            singleLine = true,
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = MaterialTheme.colorScheme.onSurface),
            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
            modifier = Modifier.weight(1f),
            decorationBox = { inner ->
                Box(contentAlignment = Alignment.CenterStart) {
                    if (query.isEmpty()) Text("搜索笔记、项目待办、计划或记忆文件…", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f))
                    inner()
                }
            },
        )
        if (query.isNotEmpty()) Icon(Icons.Filled.Close, contentDescription = "清除搜索", modifier = Modifier.size(16.dp).clickable { onQueryChange("") }, tint = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

// ==================== Tabs: Notes, Todos, Plans, Memory ====================

@Composable
private fun NotesTabContent(host: KnowledgeHost, notes: List<Note>, loading: Boolean, searching: Boolean) {
    val extra = LocalExtra.current
    val attempt = rememberAttempt(host.node)
    var draft by rememberSaveable { mutableStateOf("") }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp, 4.dp, 14.dp, 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        item(key = "add-note") {
            QuickAddBar(draft, "快速记一条项目笔记…", "添加", { draft = it }) {
                val body = draft.trim()
                if (body.isNotEmpty()) {
                    draft = ""
                    attempt("无法新建笔记") { host.actions.createNote(body) }
                }
            }
        }
        when {
            loading -> item(key = "loading") { LoadingPlaceholder() }
            notes.isEmpty() -> item(key = "empty") { Muted(if (searching) "没有匹配的笔记" else "还没有项目笔记，记录约定、排查结论或设计要点。", Modifier.padding(vertical = 28.dp, horizontal = 8.dp)) }
            else -> items(notes, key = { it.name }) { note ->
                val title = remember(note.body) { noteTitle(note.body).ifBlank { "无标题笔记" } }
                val excerpt = remember(note.body) { noteExcerpt(note.body) }
                val pinned = note.name in host.sessionPins
                val menu = buildList {
                    add(MenuEntry("打开详情") { host.openDetail(KnowledgeDetail.NoteItem(note.name)) })
                    add(MenuEntry("编辑") { host.openDetail(KnowledgeDetail.NoteItem(note.name, startInEdit = true)) })
                    if (host.canPin) add(MenuEntry(if (pinned) "取消钉选" else "钉选到当前会话") { host.togglePin(note.name) })
                    add(MenuEntry("删除", danger = true, dividerBefore = true) { host.scheduleDelete(note.name, "已删除笔记「$title」") { host.actions.deleteNote(note.name) } })
                }
                Column(
                    Modifier.fillMaxWidth().raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp).clickable { host.openDetail(KnowledgeDetail.NoteItem(note.name)) }.padding(horizontal = 12.dp, vertical = 11.dp),
                    verticalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        if (host.canPin && pinned) PinPill("当前会话")
                        if (host.canPin) {
                            SmallActionBtn(Icons.Outlined.PushPin, if (pinned) "取消钉选" else "钉选到当前会话", if (pinned) extra.clayEmphasized else MaterialTheme.colorScheme.onSurfaceVariant, if (pinned) extra.clay.copy(alpha = 0.14f) else extra.chip) { host.togglePin(note.name) }
                        } else {
                            SmallActionBtn(Icons.Filled.Edit, "编辑笔记", MaterialTheme.colorScheme.onSurfaceVariant, extra.chip) { host.openDetail(KnowledgeDetail.NoteItem(note.name, startInEdit = true)) }
                        }
                        OverflowMenuButton(menu)
                    }
                    if (excerpt.isNotBlank()) Text(excerpt, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        val source = when (note.source) {
                            NoteSource.NOTE_SOURCE_SELECTION -> "会话摘录"
                            NoteSource.NOTE_SOURCE_AGENT -> "智能体写入"
                            else -> "手动记录"
                        }
                        Text(listOf(ago(note.updateTime), source).filter { it.isNotBlank() }.joinToString(" · "), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text("${note.body.length} 字 ›", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}

@Composable
private fun TodosTabContent(
    host: KnowledgeHost,
    todos: List<ProjectTodo>,
    allWorkspaceTodos: List<ProjectTodo>,
    plans: List<Plan>,
    loading: Boolean,
    searching: Boolean,
) {
    val attempt = rememberAttempt(host.node)
    var draft by rememberSaveable { mutableStateOf("") }
    var editingTodo by remember { mutableStateOf<ProjectTodo?>(null) }
    var linkingTodo by remember { mutableStateOf<ProjectTodo?>(null) }

    val todosByName = remember(allWorkspaceTodos) { allWorkspaceTodos.associateBy { it.name } }
    val plansByName = remember(plans) { plans.associateBy { it.name } }
    val undone = remember(todos) { todos.filter { !it.done } }
    val done = remember(todos) { todos.filter { it.done } }

    fun moveTodo(todo: ProjectTodo, delta: Int) {
        val names = allWorkspaceTodos.map { it.name }.toMutableList()
        val idx = names.indexOf(todo.name)
        val target = idx + delta
        if (idx < 0 || target !in names.indices) return
        names.removeAt(idx)
        names.add(target, todo.name)
        attempt("无法调整顺序") { host.actions.reorderTodos(names) }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp, 4.dp, 14.dp, 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        item(key = "add-todo") {
            QuickAddBar(draft, "添加项目待办，回车即存…", "+", { draft = it }) {
                val text = draft.trim()
                if (text.isNotEmpty()) {
                    draft = ""
                    attempt("无法添加待办") { host.actions.createTodo(text) }
                }
            }
        }
        when {
            loading -> item(key = "loading") { LoadingPlaceholder() }
            todos.isEmpty() -> item(key = "empty") { Muted(if (searching) "没有匹配的项目待办" else "还没有项目待办，添加后可一键发给智能体执行。", Modifier.padding(vertical = 28.dp, horizontal = 8.dp)) }
            else -> {
                if (undone.isNotEmpty()) {
                    item(key = "undone") {
                        SurfaceGroup {
                            undone.forEachIndexed { idx, todo ->
                                if (idx > 0) GroupDivider(14.dp)
                                TodoRow(
                                    todo = todo,
                                    blocked = isTodoBlocked(todo, todosByName),
                                    planTitle = todo.plan.takeIf { it.isNotEmpty() }?.let { plansByName[it]?.title },
                                    hasBoundSession = host.canPin,
                                    menu = buildList {
                                        if (host.canPin) add(MenuEntry("发到当前会话") { host.sendCurrent(todo.text) })
                                        add(MenuEntry("发到新会话") { host.startSession(todo.text, "", null) })
                                        add(MenuEntry("发到新 worktree") { host.askWorktree(WorktreePrompt("发到新 worktree 会话", todo.text)) })
                                        if (!searching && idx > 0) add(MenuEntry("上移", dividerBefore = true) { moveTodo(todo, -1) })
                                        if (!searching && idx < undone.lastIndex) add(MenuEntry("下移", dividerBefore = searching || idx == 0) { moveTodo(todo, 1) })
                                        add(MenuEntry("编辑文字", dividerBefore = searching || undone.size == 1) { editingTodo = todo })
                                        if (plans.isNotEmpty()) add(MenuEntry("关联计划") { linkingTodo = todo })
                                        add(MenuEntry("删除", danger = true, dividerBefore = true) { host.scheduleDelete(todo.name, "已删除待办「${todo.text}」") { host.actions.deleteTodo(todo.name) } })
                                    },
                                    onToggleDone = { attempt("无法更新待办") { host.actions.toggleTodo(todo) } },
                                    onPrimarySend = { if (host.canPin) host.sendCurrent(todo.text) else host.startSession(todo.text, "", null) },
                                )
                            }
                        }
                    }
                }
                if (done.isNotEmpty()) {
                    item(key = "done-hdr") {
                        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 2.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                            Text("已完成 · ${done.size}", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Text("清除已完成", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary, modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable { attempt("无法清除已完成待办") { host.actions.clearDoneTodos() } }.padding(horizontal = 6.dp, vertical = 2.dp))
                        }
                    }
                    item(key = "done") {
                        SurfaceGroup {
                            done.forEachIndexed { idx, todo ->
                                if (idx > 0) GroupDivider(14.dp)
                                TodoRow(
                                    todo = todo,
                                    blocked = false,
                                    planTitle = todo.plan.takeIf { it.isNotEmpty() }?.let { plansByName[it]?.title },
                                    hasBoundSession = host.canPin,
                                    menu = buildList {
                                        add(MenuEntry("编辑文字") { editingTodo = todo })
                                        if (plans.isNotEmpty()) add(MenuEntry("关联计划") { linkingTodo = todo })
                                        add(MenuEntry("清除已完成") { attempt("无法清除已完成待办") { host.actions.clearDoneTodos() } })
                                        add(MenuEntry("删除", danger = true, dividerBefore = true) { host.scheduleDelete(todo.name, "已删除待办「${todo.text}」") { host.actions.deleteTodo(todo.name) } })
                                    },
                                    onToggleDone = { attempt("无法更新待办") { host.actions.toggleTodo(todo) } },
                                    onPrimarySend = {},
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    editingTodo?.let { target ->
        var text by remember(target.name) { mutableStateOf(target.text) }
        AlertDialog(
            onDismissRequest = { editingTodo = null },
            title = { Text("编辑项目待办") },
            text = { OutlinedTextField(text, { text = it }, singleLine = true, shape = ControlShape, modifier = Modifier.fillMaxWidth()) },
            confirmButton = { TextButton(enabled = text.isNotBlank(), onClick = { editingTodo = null; attempt("无法编辑待办") { host.actions.updateTodoText(target.name, text.trim()) } }) { Text("保存") } },
            dismissButton = { TextButton(onClick = { editingTodo = null }) { Text("取消") } },
        )
    }

    linkingTodo?.let { target ->
        AlertDialog(
            onDismissRequest = { linkingTodo = null },
            title = { Text("关联到计划") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    GroupRow("不关联计划", trailing = { TickMark(target.plan.isEmpty()) }) { linkingTodo = null; attempt("无法更新计划关联") { host.actions.setTodoPlan(target.name, "") } }
                    for (plan in plans) {
                        GroupDivider(8.dp)
                        GroupRow(plan.title, trailing = { TickMark(target.plan == plan.name) }) { linkingTodo = null; attempt("无法更新计划关联") { host.actions.setTodoPlan(target.name, plan.name) } }
                    }
                }
            },
            confirmButton = { TextButton(onClick = { linkingTodo = null }) { Text("关闭") } },
        )
    }
}

@Composable
private fun TodoRow(todo: ProjectTodo, blocked: Boolean, planTitle: String?, hasBoundSession: Boolean, menu: List<MenuEntry>, onToggleDone: () -> Unit, onPrimarySend: () -> Unit) {
    val extra = LocalExtra.current
    Row(Modifier.fillMaxWidth().padding(start = 12.dp, end = 8.dp, top = 10.dp, bottom = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(9.dp)) {
        CheckSquare(todo.done, 20.dp, onClick = onToggleDone)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(todo.text, style = MaterialTheme.typography.bodySmall, color = if (todo.done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface, textDecoration = if (todo.done) TextDecoration.LineThrough else TextDecoration.None)
            if (planTitle != null || blocked) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (planTitle != null) Text(planTitle, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.primaryContainer).padding(horizontal = 6.dp, vertical = 1.dp))
                    if (blocked) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                        Icon(Icons.Filled.Lock, contentDescription = "依赖未完成", modifier = Modifier.size(11.dp), tint = extra.warning)
                        Text("等待前置待办", style = MaterialTheme.typography.labelSmall, color = extra.warning)
                    }
                }
            }
        }
        if (!todo.done) SmallActionBtn(Icons.AutoMirrored.Filled.Send, if (hasBoundSession) "发到当前会话" else "发到新会话", MaterialTheme.colorScheme.primary, MaterialTheme.colorScheme.primaryContainer, onPrimarySend)
        OverflowMenuButton(menu)
    }
}

@Composable
private fun PlansTabContent(host: KnowledgeHost, plans: List<Plan>, loading: Boolean, searching: Boolean) {
    val extra = LocalExtra.current
    val attempt = rememberAttempt(host.node)
    var titleDraft by rememberSaveable { mutableStateOf("") }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp, 4.dp, 14.dp, 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        item(key = "add-plan") {
            QuickAddBar(titleDraft, "新建计划标题（写入 .trizano/plans/）…", "新建", { titleDraft = it }) {
                val title = titleDraft.trim()
                if (title.isNotEmpty()) {
                    titleDraft = ""
                    attempt("无法新建计划") { host.openDetail(KnowledgeDetail.PlanItem(host.actions.createPlan(title).name, startInEdit = true)) }
                }
            }
        }
        when {
            loading -> item(key = "loading") { LoadingPlaceholder() }
            plans.isEmpty() -> item(key = "empty") { Muted(if (searching) "没有匹配的计划" else "还没有项目计划。计划以 Markdown 保存在 .trizano/plans/，进度按 ## Steps 勾选框统计。", Modifier.padding(vertical = 28.dp, horizontal = 8.dp)) }
            else -> items(plans, key = { it.name }) { plan ->
                val pinned = plan.name in host.sessionPins
                val menu = buildList {
                    add(MenuEntry("打开详情") { host.openDetail(KnowledgeDetail.PlanItem(plan.name)) })
                    add(MenuEntry("在新会话中实施") { host.implementPlan(plan) })
                    add(MenuEntry("在新 worktree 中实施") { host.implementPlanWorktree(plan) })
                    if (host.canPin) add(MenuEntry(if (pinned) "取消钉选" else "钉选到当前会话") { host.togglePin(plan.name) })
                    if (plan.session.isNotBlank()) add(MenuEntry("打开关联会话") { host.openSession(plan.session) })
                    add(MenuEntry("删除", danger = true, dividerBefore = true) { host.scheduleDelete(plan.name, "已删除计划「${plan.title}」") { host.actions.deletePlan(plan.name) } })
                }
                Column(
                    Modifier.fillMaxWidth().raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp).clickable { host.openDetail(KnowledgeDetail.PlanItem(plan.name)) }.padding(horizontal = 12.dp, vertical = 11.dp),
                    verticalArrangement = Arrangement.spacedBy(7.dp),
                ) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(plan.title, Modifier.weight(1f), style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        if (host.canPin && pinned) PinPill("当前会话")
                        if (plan.hasProgress() && plan.progress.total > 0) {
                            Text("${plan.progress.done}/${plan.progress.total}", style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold, color = extra.success, modifier = Modifier.clip(CircleShape).background(extra.success.copy(alpha = 0.14f)).padding(horizontal = 7.dp, vertical = 2.dp))
                        }
                        if (host.canPin) {
                            SmallActionBtn(Icons.Outlined.PushPin, if (pinned) "取消钉选" else "钉选到当前会话", if (pinned) extra.clayEmphasized else MaterialTheme.colorScheme.onSurfaceVariant, if (pinned) extra.clay.copy(alpha = 0.14f) else extra.chip) { host.togglePin(plan.name) }
                        } else {
                            SmallActionBtn(Icons.Filled.PlayArrow, "在新会话中实施", MaterialTheme.colorScheme.primary, MaterialTheme.colorScheme.primaryContainer) { host.implementPlan(plan) }
                        }
                        OverflowMenuButton(menu)
                    }
                    if (plan.hasProgress() && plan.progress.total > 0) {
                        LinearProgressIndicator(progress = { (plan.progress.done.toFloat() / plan.progress.total.toFloat()).coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(5.dp).clip(CircleShape), color = extra.success, trackColor = extra.chip, strokeCap = StrokeCap.Round)
                    }
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Text(ago(plan.updateTime), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (plan.session.isNotBlank()) Text("查看关联会话 ›", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary, modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable { host.openSession(plan.session) }.padding(horizontal = 4.dp, vertical = 1.dp))
                    }
                }
            }
        }
    }
}

@Composable
private fun MemoryTabContent(
    host: KnowledgeHost,
    files: List<AgentMemoryFile>,
    workspacePath: String,
    homeDir: String,
    nodeTitle: String,
    scopeTab: MemoryScopeTab,
    loading: Boolean,
    onSelectScope: (MemoryScopeTab) -> Unit,
) {
    val extra = LocalExtra.current
    val projectFiles = remember(files) { files.filter { it.scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_PROJECT } }
    val globalFiles = remember(files) { files.filter { it.scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_GLOBAL } }
    val grouped = remember(projectFiles, globalFiles, scopeTab) {
        (if (scopeTab == MemoryScopeTab.PROJECT) projectFiles else globalFiles).groupBy { it.agent }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp, 4.dp, 14.dp, 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        item(key = "scope-seg") {
            SegmentedPill(listOf(MemoryScopeTab.PROJECT to "当前项目 (${projectFiles.size})", MemoryScopeTab.GLOBAL to "全局 (${globalFiles.size})"), scopeTab, onSelectScope, Modifier.fillMaxWidth(), 36.dp)
        }
        if (scopeTab == MemoryScopeTab.GLOBAL) {
            item(key = "global-note") {
                Text("全局文件位于 $nodeTitle 主目录下，对该机器上所有工作区的对应智能体生效。保存时校验 sha256 防冲突。", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(extra.chip).padding(horizontal = 10.dp, vertical = 8.dp))
            }
        }
        when {
            loading -> item(key = "loading") { LoadingPlaceholder() }
            grouped.isEmpty() -> item(key = "empty") { Muted(if (scopeTab == MemoryScopeTab.PROJECT) "当前项目没有探测到智能体的指令或记忆文件。" else "该节点没有探测到智能体的全局指令文件。", Modifier.padding(vertical = 28.dp, horizontal = 8.dp)) }
            else -> for ((agentId, agentFiles) in grouped) {
                item(key = "hdr:$scopeTab:$agentId") {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 2.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                        AgentBrandIcon(agentId, size = 16.dp)
                        Text(agentProductName(agentId), style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                        Text("${agentFiles.size} 个文件", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                item(key = "grp:$scopeTab:$agentId") {
                    SurfaceGroup {
                        agentFiles.forEachIndexed { idx, file ->
                            if (idx > 0) GroupDivider(14.dp)
                            val shownPath = remember(file.path, workspacePath, homeDir) { displayMemoryPath(file.path, workspacePath, homeDir) }
                            val kindText = when (file.kind) {
                                AgentMemoryKind.AGENT_MEMORY_KIND_RULE -> "规则"
                                AgentMemoryKind.AGENT_MEMORY_KIND_MEMORY -> "自动记忆"
                                else -> if (file.scope == AgentMemoryScope.AGENT_MEMORY_SCOPE_GLOBAL) "用户级指令" else "项目指令"
                            }
                            val meta = if (file.exists) listOf(kindText, formatBytes(file.size), ago(file.modifyTime)).filter { it.isNotBlank() }.joinToString(" · ") else "$kindText · 尚未创建 · 点击新建"
                            Row(Modifier.fillMaxWidth().clickable { host.openDetail(KnowledgeDetail.MemoryFileItem(file)) }.padding(horizontal = 14.dp, vertical = 11.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(shownPath, style = Mono, fontWeight = FontWeight.SemiBold, color = if (file.exists) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    Text(meta, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                }
                                if (file.exists) Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = "打开文件", modifier = Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                else Text("新建", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.clip(CircleShape).background(extra.chip).padding(horizontal = 8.dp, vertical = 2.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

// ==================== Detail Views (Unified Editor / Preview Shell) ====================

@Composable
private fun NoteDetail(host: KnowledgeHost, note: Note, startInEdit: Boolean, onBack: () -> Unit) {
    val pinned = note.name in host.sessionPins
    KnowledgeEditorScreen(
        host = host,
        docKey = note.name,
        title = { noteTitle(it).ifBlank { "无标题笔记" } },
        subtitle = { dirty, _, _ -> if (dirty) "正在编辑 · 未保存" else "笔记 · 已保存" },
        initialMode = if (startInEdit) DetailMode.EDIT else DetailMode.PREVIEW,
        emptyPreviewHint = "笔记为空，切换到「编辑」写点内容。",
        savedToast = "已保存笔记",
        canSaveEmpty = false,
        initialDoc = EditableDoc(note.body),
        saveDoc = { text, _, _ -> EditableDoc(host.actions.updateNote(note.name, text).body) },
        onBack = onBack,
        headerSlot = if (host.canPin) {
            { _, _, _ ->
                SurfaceGroup(Modifier.padding(horizontal = 14.dp, vertical = 4.dp)) {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 9.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        if (pinned) PinPill("已钉到当前会话") else Muted("未钉选到当前会话")
                        OutlinedButton(onClick = { host.togglePin(note.name) }, shape = CircleShape, contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp), modifier = Modifier.height(30.dp)) {
                            Text(if (pinned) "取消钉选" else "钉选到会话", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                }
            }
        } else null,
    )
}

@Composable
private fun PlanDetail(host: KnowledgeHost, planName: String, summary: Plan?, planTodos: List<ProjectTodo>, startInEdit: Boolean, onBack: () -> Unit) {
    val extra = LocalExtra.current
    val attempt = rememberAttempt(host.node)
    var loadedPlan by remember(planName) { mutableStateOf(summary) }
    var implMenuOpen by remember { mutableStateOf(false) }
    var todoDraft by rememberSaveable(planName) { mutableStateOf("") }
    val plan = loadedPlan ?: summary
    val pinned = planName in host.sessionPins

    KnowledgeEditorScreen(
        host = host,
        docKey = planName,
        title = { plan?.title ?: "计划" },
        subtitle = { dirty, conflict, _ -> if (conflict) "磁盘文件已变动" else if (dirty) "计划 · 未保存" else "计划 · 已保存" },
        initialMode = if (startInEdit) DetailMode.EDIT else DetailMode.PREVIEW,
        emptyPreviewHint = "计划正文为空，切换到「编辑」编写步骤。",
        savedToast = "已保存计划",
        loadDoc = {
            val res = host.actions.readPlan(planName)
            loadedPlan = res.plan
            EditableDoc(res.text, res.sha256)
        },
        saveDoc = { text, sha, force ->
            val res = host.actions.writePlan(planName, text, sha, force)
            loadedPlan = res.plan
            EditableDoc(text, res.sha256)
        },
        onBack = onBack,
        headerSlot = { draft, _, _ ->
            val steps = remember(draft) { parsePlanSteps(draft) }
            val doneSteps = steps.count { it.checked }
            SurfaceGroup(Modifier.padding(horizontal = 14.dp, vertical = 4.dp)) {
                Column(Modifier.padding(horizontal = 12.dp, vertical = 9.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        if (host.canPin && pinned) PinPill("已钉到当前会话")
                        if (steps.isNotEmpty()) Text("进度 $doneSteps / ${steps.size}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Spacer(Modifier.weight(1f))
                        if (host.canPin) {
                            OutlinedButton(onClick = { host.togglePin(planName) }, shape = CircleShape, contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp), modifier = Modifier.height(28.dp)) {
                                Text(if (pinned) "取消钉选" else "钉选", style = MaterialTheme.typography.labelSmall)
                            }
                        }
                        if (plan != null) {
                            Box {
                                Button(onClick = { implMenuOpen = true }, shape = CircleShape, contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp), modifier = Modifier.height(28.dp)) {
                                    Text("实施 ▾", style = MaterialTheme.typography.labelSmall)
                                }
                                DropdownMenu(expanded = implMenuOpen, onDismissRequest = { implMenuOpen = false }) {
                                    DropdownMenuItem(text = { Text("在新会话中实施") }, onClick = { implMenuOpen = false; host.implementPlan(plan) })
                                    DropdownMenuItem(text = { Text("在新 worktree 中实施") }, onClick = { implMenuOpen = false; host.implementPlanWorktree(plan) })
                                    if (plan.session.isNotBlank()) {
                                        HorizontalDivider()
                                        DropdownMenuItem(text = { Text("打开关联会话") }, onClick = { implMenuOpen = false; host.openSession(plan.session) })
                                    }
                                }
                            }
                        }
                    }
                    if (steps.isNotEmpty()) {
                        LinearProgressIndicator(progress = { (doneSteps.toFloat() / steps.size.toFloat()).coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth().height(5.dp).clip(CircleShape), color = extra.success, trackColor = extra.chip, strokeCap = StrokeCap.Round)
                    }
                }
            }
        },
        previewTopSlot = { draft, saving, writeNow ->
            val steps = remember(draft) { parsePlanSteps(draft) }
            if (steps.isNotEmpty()) {
                SurfaceGroup {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("## Steps（${steps.count { it.checked }}/${steps.size}）", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold)
                        for (step in steps) {
                            Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).clickable(enabled = !saving) { writeNow(togglePlanStep(draft, step.lineIndex)) }.padding(vertical = 4.dp), verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                CheckSquare(step.checked, 17.dp, Modifier.padding(top = 2.dp))
                                Text(step.text, style = MaterialTheme.typography.bodySmall, color = if (step.checked) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface, textDecoration = if (step.checked) TextDecoration.LineThrough else TextDecoration.None)
                            }
                        }
                    }
                }
            }
        },
        previewBottomSlot = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("关联的项目待办（${planTodos.size}）", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                QuickAddBar(todoDraft, "为本计划添加一条待办…", "+", { todoDraft = it }) {
                    val t = todoDraft.trim()
                    if (t.isNotEmpty()) {
                        todoDraft = ""
                        attempt("无法添加待办") { host.actions.createTodo(t, planName) }
                    }
                }
                if (planTodos.isNotEmpty()) {
                    SurfaceGroup {
                        planTodos.forEachIndexed { idx, t ->
                            if (idx > 0) GroupDivider(14.dp)
                            Row(Modifier.fillMaxWidth().clickable { attempt("无法更新待办") { host.actions.toggleTodo(t) } }.padding(horizontal = 12.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                CheckSquare(t.done, 17.dp)
                                Text(t.text, style = MaterialTheme.typography.bodySmall, color = if (t.done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface, textDecoration = if (t.done) TextDecoration.LineThrough else TextDecoration.None)
                            }
                        }
                    }
                }
            }
        },
    )
}

@Composable
private fun MemoryFileDetail(host: KnowledgeHost, workspacePath: String, homeDir: String, file: AgentMemoryFile, onSaved: () -> Unit, onBack: () -> Unit) {
    val displayPath = remember(file.path, workspacePath, homeDir) { displayMemoryPath(file.path, workspacePath, homeDir) }
    KnowledgeEditorScreen(
        host = host,
        docKey = file.path,
        title = { displayPath },
        subtitle = { dirty, conflict, exists ->
            "${agentProductName(file.agent)} · ${when { conflict -> "磁盘文件已变动"; !exists -> "新建文件"; dirty -> "未保存"; else -> "已保存" }}"
        },
        initialMode = if (file.exists) DetailMode.PREVIEW else DetailMode.EDIT,
        emptyPreviewHint = "文件为空，切换到「编辑」编写内容。",
        savedToast = "已保存 $displayPath",
        initialDoc = if (file.exists) null else EditableDoc("", "", exists = false),
        loadDoc = if (file.exists) { { val c = host.actions.readMemoryFile(file, workspacePath); EditableDoc(c.text, c.sha256, c.exists) } } else null,
        saveDoc = { text, sha, force ->
            val nextSha = host.actions.writeMemoryFile(file, workspacePath, text, sha, force)
            onSaved()
            EditableDoc(text, nextSha, exists = true)
        },
        onBack = onBack,
    )
}

/** Unified preview/edit shell managing loading, local draft, saving, and SHA-256 conflict resolution. */
@Composable
private fun KnowledgeEditorScreen(
    host: KnowledgeHost,
    docKey: Any,
    title: (String) -> String,
    subtitle: (dirty: Boolean, conflict: Boolean, exists: Boolean) -> String,
    initialMode: DetailMode,
    emptyPreviewHint: String,
    savedToast: String,
    canSaveEmpty: Boolean = true,
    initialDoc: EditableDoc? = null,
    loadDoc: (suspend () -> EditableDoc)? = null,
    saveDoc: suspend (text: String, sha256: String, force: Boolean) -> EditableDoc,
    onBack: () -> Unit,
    headerSlot: (@Composable (draft: String, saving: Boolean, writeNow: (String) -> Unit) -> Unit)? = null,
    previewTopSlot: (@Composable (draft: String, saving: Boolean, writeNow: (String) -> Unit) -> Unit)? = null,
    previewBottomSlot: (@Composable () -> Unit)? = null,
) {
    val extra = LocalExtra.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val attempt = rememberAttempt(host.node)

    var mode by rememberSaveable(docKey) { mutableStateOf(initialMode) }
    var serverDoc by remember(docKey) { mutableStateOf(initialDoc ?: EditableDoc("")) }
    var draft by rememberSaveable(docKey) { mutableStateOf(initialDoc?.text.orEmpty()) }
    var loading by remember(docKey) { mutableStateOf(loadDoc != null && initialDoc == null) }
    var loadError by remember(docKey) { mutableStateOf<String?>(null) }
    var conflict by remember(docKey) { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    val dirty = !loading && (draft != serverDoc.text || (!serverDoc.exists && draft.isNotEmpty()))

    LaunchedEffect(initialDoc?.text) {
        if (initialDoc != null && !dirty) {
            serverDoc = initialDoc
            draft = initialDoc.text
        }
    }

    fun reload() {
        val loader = loadDoc ?: return
        scope.launch {
            loading = true
            try {
                val doc = loader()
                serverDoc = doc
                draft = doc.text
                conflict = false
                loadError = null
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                loadError = reason(e, host.node)
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(docKey) { if (loadDoc != null) reload() }

    fun write(text: String, force: Boolean) {
        saving = true
        attempt("保存失败") {
            try {
                val updated = saveDoc(text, serverDoc.sha256, force)
                serverDoc = updated
                draft = updated.text
                conflict = false
                snackbar.showSnackbar(savedToast)
            } catch (e: ConnectException) {
                if (e.code == Code.FAILED_PRECONDITION) conflict = true else throw e
            } finally {
                saving = false
            }
        }
    }

    val writeNow: (String) -> Unit = { updated -> draft = updated; write(updated, force = false) }

    Column(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).statusBarsPadding().navigationBarsPadding().imePadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            RoundIconBtn(Icons.AutoMirrored.Filled.ArrowBack, "返回列表", onBack, size = 38.dp, iconSize = 18.dp)
            Column(Modifier.weight(1f)) {
                Text(title(draft), style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(subtitle(dirty, conflict, serverDoc.exists), style = MaterialTheme.typography.labelSmall, color = if (dirty || conflict) extra.warning else MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            SegmentedPill(DetailMode.entries.map { it to it.label }, mode, { mode = it }, modifier = Modifier.width(116.dp), height = 32.dp)
        }

        if (conflict) {
            Row(Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp).clip(RoundedCornerShape(12.dp)).background(extra.warning.copy(alpha = 0.14f)).border(1.dp, extra.warning.copy(alpha = 0.35f), RoundedCornerShape(12.dp)).padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("磁盘上的文件已被别处修改", Modifier.weight(1f), style = MaterialTheme.typography.labelSmall, color = extra.warning)
                TextButton(onClick = ::reload, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) { Text("重新载入", style = MaterialTheme.typography.labelSmall) }
                TextButton(onClick = { write(draft, force = true) }, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) { Text("仍然覆盖", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error) }
            }
        }
        loadError?.let { KnowledgeErrorBanner(it, ::reload) }
        headerSlot?.invoke(draft, saving, writeNow)

        if (loading) {
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) { LoadingPlaceholder() }
        } else if (mode == DetailMode.PREVIEW) {
            Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(14.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                previewTopSlot?.invoke(draft, saving, writeNow)
                Box(Modifier.fillMaxWidth().raisedSurface(RoundedCornerShape(14.dp), lift = 2.dp).padding(14.dp)) {
                    if (draft.isBlank()) Muted(emptyPreviewHint)
                    else StreamingMd(draft, streaming = false, hub = host.hub, nodeId = host.actions.nodeId, workspace = host.actions.workspace)
                }
                previewBottomSlot?.invoke()
            }
        } else {
            val canSave = (dirty || !serverDoc.exists) && (canSaveEmpty || draft.isNotBlank())
            Column(Modifier.weight(1f).fillMaxWidth().padding(horizontal = 14.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Box(Modifier.weight(1f).fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(extra.raised).border(1.dp, extra.ring, RoundedCornerShape(14.dp)).verticalScroll(rememberScrollState()).padding(12.dp)) {
                    BasicTextField(
                        value = draft,
                        onValueChange = { draft = it },
                        textStyle = Mono.copy(color = MaterialTheme.colorScheme.onSurface),
                        cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                        modifier = Modifier.fillMaxWidth().heightIn(min = 240.dp),
                        decorationBox = { inner ->
                            Box {
                                if (draft.isEmpty()) Text("输入 Markdown 内容…", style = Mono, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f))
                                inner()
                            }
                        },
                    )
                }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text(if (saving) "正在保存…" else "Markdown 纯文本", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(onClick = { draft = serverDoc.text; conflict = false }, enabled = dirty && !saving, shape = CircleShape, contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp), modifier = Modifier.height(34.dp)) { Text("放弃", style = MaterialTheme.typography.labelMedium) }
                        Button(onClick = { write(draft, force = false) }, enabled = canSave && !saving, shape = CircleShape, contentPadding = PaddingValues(horizontal = 16.dp, vertical = 0.dp), modifier = Modifier.height(34.dp)) { Text(if (saving) "保存中…" else "保存", style = MaterialTheme.typography.labelMedium) }
                    }
                }
            }
        }
    }
}

// ==================== Shared Primitives ====================

@Composable
private fun KnowledgeErrorBanner(message: String, onRetry: () -> Unit, onOpenUpdate: (() -> Unit)? = null) {
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.error.copy(alpha = 0.12f))
            .border(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.35f), RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(message, Modifier.weight(1f), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error)
            TextButton(onClick = onRetry, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) { Text("重试", style = MaterialTheme.typography.labelMedium) }
        }
        if (onOpenUpdate != null) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                Text("升级 Hub 后，各机器的节点会在任务结束时自动换成新版。", Modifier.weight(1f), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                TextButton(onClick = onOpenUpdate, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp)) { Text("查看 Hub 更新", style = MaterialTheme.typography.labelMedium) }
            }
        }
    }
}

@Composable
private fun QuickAddBar(value: String, placeholder: String, actionLabel: String, onValueChange: (String) -> Unit, onSubmit: () -> Unit) {
    val extra = LocalExtra.current
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(extra.raised).border(1.dp, extra.ring, RoundedCornerShape(14.dp)).padding(start = 12.dp, end = 6.dp, top = 6.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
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
                    if (value.isEmpty()) Text(placeholder, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.72f))
                    inner()
                }
            },
        )
        Button(onClick = onSubmit, enabled = value.isNotBlank(), shape = CircleShape, contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp), modifier = Modifier.height(30.dp)) { Text(actionLabel, style = MaterialTheme.typography.labelMedium) }
    }
}

@Composable
private fun CheckSquare(checked: Boolean, size: Dp, modifier: Modifier = Modifier, onClick: (() -> Unit)? = null) {
    val extra = LocalExtra.current
    Box(modifier.size(size).clip(RoundedCornerShape(5.dp)).background(if (checked) extra.success else Color.Transparent).border(1.5.dp, if (checked) extra.success else MaterialTheme.colorScheme.outline, RoundedCornerShape(5.dp)).then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier), contentAlignment = Alignment.Center) {
        if (checked) Icon(Icons.Filled.Check, contentDescription = null, modifier = Modifier.size(size * 0.68f), tint = Color.White)
    }
}

@Composable
private fun OverflowMenuButton(entries: List<MenuEntry>) {
    var open by remember { mutableStateOf(false) }
    Box {
        SmallActionBtn(Icons.Filled.MoreVert, "更多操作", MaterialTheme.colorScheme.onSurfaceVariant, LocalExtra.current.chip) { open = true }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            for (entry in entries) {
                if (entry.dividerBefore) HorizontalDivider()
                DropdownMenuItem(text = { Text(entry.label, color = if (entry.danger) MaterialTheme.colorScheme.error else Color.Unspecified) }, onClick = { open = false; entry.onClick() })
            }
        }
    }
}

@Composable
private fun WorktreeBranchDialog(title: String, onDismiss: () -> Unit, onConfirm: (String) -> Unit) {
    var branch by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Muted("输入新的 Git worktree 分支名：")
                OutlinedTextField(branch, { branch = it }, placeholder = { Text("例如 feat/todo-task") }, singleLine = true, shape = ControlShape, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = { TextButton(enabled = branch.isNotBlank(), onClick = { onConfirm(branch.trim()) }) { Text("创建并发送") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("取消") } },
    )
}

@Composable
private fun PinPill(label: String) {
    val extra = LocalExtra.current
    Row(Modifier.clip(CircleShape).background(extra.clay.copy(alpha = 0.14f)).padding(horizontal = 7.dp, vertical = 2.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
        Icon(Icons.Outlined.PushPin, contentDescription = null, modifier = Modifier.size(11.dp), tint = extra.clayEmphasized)
        Text(label, style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold, color = extra.clayEmphasized)
    }
}

@Composable
private fun SmallActionBtn(icon: ImageVector, contentDescription: String, tint: Color, bg: Color, onClick: () -> Unit) {
    Box(Modifier.size(30.dp).clip(RoundedCornerShape(8.dp)).background(bg).clickable(onClick = onClick).semantics { this.contentDescription = contentDescription }, contentAlignment = Alignment.Center) {
        Icon(icon, contentDescription = null, modifier = Modifier.size(15.dp), tint = tint)
    }
}

@Composable
private fun LoadingPlaceholder() {
    Box(Modifier.fillMaxWidth().padding(36.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp) }
}
