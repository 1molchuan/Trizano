package top.onemolchuan.code.ui

import android.content.ContentResolver
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.HideImage
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.MyLocation
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.VerticalDivider
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.consumeEach
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import trizano.hub.v1.NodeState
import trizano.hub.v1.handoffSessionRequest
import trizano.node.v1.Agent
import trizano.node.v1.AgentMode
import trizano.node.v1.AgentOption
import trizano.node.v1.CheckpointAvailability
import trizano.node.v1.ContextUsage
import trizano.node.v1.ConversationTruncation
import trizano.node.v1.DiscussionEntry
import trizano.node.v1.DiscussionMode
import trizano.node.v1.DiscussionParticipant
import trizano.node.v1.Item
import trizano.node.v1.ListeningPort
import trizano.node.v1.ModeLevel
import trizano.node.v1.PreviewEditResponse
import trizano.node.v1.PromptState
import trizano.node.v1.QueuedMessage
import trizano.node.v1.SendMode
import trizano.node.v1.Session
import trizano.node.v1.SessionState
import trizano.node.v1.Skill
import trizano.node.v1.SlashCommand
import trizano.node.v1.TaskState
import trizano.node.v1.ToolStatus
import trizano.node.v1.Workspace
import trizano.node.v1.answerPromptRequest
import trizano.node.v1.createPlanRequest
import trizano.node.v1.deleteQueuedMessageRequest
import trizano.node.v1.deleteSessionRequest
import trizano.node.v1.editMessageRequest
import trizano.node.v1.forkSessionRequest
import trizano.node.v1.interruptRequest
import trizano.node.v1.knowledgePins
import trizano.node.v1.listSkillsRequest
import trizano.node.v1.previewEditRequest
import trizano.node.v1.questionAnswer
import trizano.node.v1.regenerateSessionTitleRequest
import trizano.node.v1.sendMessageRequest
import trizano.node.v1.updateQueuedMessageRequest
import trizano.node.v1.updateSessionRequest
import trizano.node.v1.watchPortsRequest
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.ComposerDraft
import top.onemolchuan.code.state.DraftAttachment
import top.onemolchuan.code.state.EditDraft
import top.onemolchuan.code.state.ResolvedPin
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.Stream
import top.onemolchuan.code.state.WebAnnotation
import top.onemolchuan.code.state.beginEdit
import top.onemolchuan.code.state.editableUserTurns
import top.onemolchuan.code.state.elapsedTurnSeconds
import top.onemolchuan.code.state.exitEdit
import top.onemolchuan.code.state.formatLiveDuration
import top.onemolchuan.code.state.formatWebAnnotationsForPrompt
import top.onemolchuan.code.state.newDraftAttachmentKey
import top.onemolchuan.code.state.prependWithdrawn
import top.onemolchuan.code.state.resolveLivePins
import top.onemolchuan.code.state.sessionTasks
import top.onemolchuan.code.state.timelineKey
import top.onemolchuan.code.state.workspaceKey
import java.io.ByteArrayOutputStream
import java.io.IOException
import kotlin.math.roundToInt

/** One slash command or discovered cross-agent SKILL.md entry for the Composer `/` menu. */
data class SlashMenuItem(
    val name: String,
    val description: String = "",
    val argumentHint: String = "",
)

/** Extracts the active `/prefix` query when the draft starts with `/` and has no whitespace yet. */
internal fun slashQueryOf(text: String): String? {
    if (!text.startsWith("/")) return null
    if (text.any { it.isWhitespace() }) return null
    return text.substring(1)
}

internal fun mergeSlashMenuItems(
    sessionCommands: List<SlashCommand>,
    agentCommands: List<SlashCommand>,
    skills: List<Skill>,
): List<SlashMenuItem> {
    val seen = HashSet<String>()
    val out = ArrayList<SlashMenuItem>()
    fun addCmd(c: SlashCommand) {
        if (seen.add(c.name.lowercase())) {
            out += SlashMenuItem(c.name, c.description, c.argumentHint)
        }
    }
    sessionCommands.forEach(::addCmd)
    agentCommands.forEach(::addCmd)
    for (sk in skills) {
        if (seen.add(sk.name.lowercase())) {
            val tag = if (sk.source == "workspace") "[工作区 Skill]" else "[全局 Skill]"
            val desc = if (sk.description.isNotBlank()) "$tag ${sk.description}" else tag
            out += SlashMenuItem(sk.name, desc, sk.argumentHint)
        }
    }
    return out
}

@Composable
private fun modeLevelColor(level: ModeLevel?): Color = when (level) {
    ModeLevel.MODE_LEVEL_ASK -> LocalExtra.current.warning
    ModeLevel.MODE_LEVEL_FULL_ACCESS -> MaterialTheme.colorScheme.error
    else -> MaterialTheme.colorScheme.onSurface
}

private fun currentModelTitle(agent: Agent?, session: Session): String {
    val active = session.model.ifBlank { agent?.defaultModel.orEmpty() }
    val matched = agent?.modelsList?.firstOrNull { it.id == active }?.title
    return matched?.takeIf { it.isNotBlank() }
        ?: compactModelLabel(session.resolvedModel.ifBlank { active }).ifBlank { "默认模型" }
}

private fun currentModeObj(agent: Agent?, session: Session): AgentMode? {
    val active = session.mode.ifBlank { agent?.defaultMode.orEmpty() }
    return agent?.modesList?.firstOrNull { it.id == active }
}

private fun activeAgentOptions(agent: Agent?, session: Session): List<AgentOption> {
    if (agent == null) return emptyList()
    val modelId = session.model.ifBlank { agent.defaultModel }
    val modelObj = agent.modelsList.firstOrNull { it.id == modelId }
    val seen = HashSet<String>()
    val out = ArrayList<AgentOption>()
    for (o in modelObj?.optionsList.orEmpty()) if (seen.add(o.id)) out += o
    for (o in agent.optionsList) if (seen.add(o.id)) out += o
    return out
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionScreen(store: Store, hub: Hub, state: AppState, nodeId: String, sessionName: String, nav: Nav) {
    val node = state.nodes[nodeId]
    val session = node?.sessions?.get(sessionName)
    val timeline = state.timelines[timelineKey(nodeId, sessionName)]
    val live = state.stream == Stream.LIVE
    val attempt = rememberAttempt(node?.node)
    val scope = rememberCoroutineScope()
    val extra = LocalExtra.current

    // Loads the timeline while it is missing: on opening, once the stream is live, and after each
    // hello of the node, which may come back from being away with the timeline still unloaded.
    LaunchedEffect(live, nodeId, sessionName, node != null, node?.hellos) {
        if (live && node != null && timeline == null) attempt("无法打开会话") { store.loadTimeline(nodeId, sessionName) }
    }
    DisposableEffect(nodeId, sessionName) { onDispose { store.closeTimeline(nodeId, sessionName) } }

    if (node == null || session == null) {
        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background), contentAlignment = Alignment.Center) {
            if (live) Muted("找不到这个会话") else CircularProgressIndicator(Modifier.size(24.dp))
        }
        return
    }
    val api = hub.node(nodeId).sessions
    val seenStore = LocalSeenStore.current
    LaunchedEffect(nodeId, session.name, session.rev) {
        seenStore?.markSeen(nodeId, session.name, session.rev)
    }
    val wsKnowledge = state.knowledge[workspaceKey(nodeId, session.workspace)]
    LaunchedEffect(live, nodeId, session.workspace, node.hellos) {
        if (live && wsKnowledge?.loaded != true) {
            store.refreshKnowledge(nodeId, session.workspace)
        }
    }
    val livePins = remember(session.knowledgePinsList, wsKnowledge) {
        resolveLivePins(session.knowledgePinsList, wsKnowledge)
    }
    val agent = node.agents.firstOrNull { it.id == session.agent }
    val workspace = node.workspaces[session.workspace]
    val running = session.state == SessionState.SESSION_STATE_RUNNING
    val isClaude = isClaudeAgent(session.agent)
    val isDiscussion = isDiscussionSession(session)
    val tasks = remember(node.tasks, session.name) { sessionTasks(node.tasks, session.name) }
    val tasksByToolItem = remember(tasks) {
        buildMap {
            for (t in tasks) {
                if (t.toolItem.isNotEmpty() && t.toolItem !in this) put(t.toolItem, t)
            }
        }
    }
    val childrenByParent = remember(timeline?.items) {
        timeline?.items.orEmpty()
            .filter { it.parentToolId.isNotEmpty() }
            .groupBy { it.parentToolId }
    }

    var drawerOpen by remember { mutableStateOf(false) }
    var sheetPage by remember { mutableStateOf<String?>(null) }
    var showThinking by rememberSaveable { mutableStateOf(true) }
    var confirmDelete by remember { mutableStateOf(false) }
    var showHandoff by remember { mutableStateOf(false) }
    var showPreviewPicker by remember { mutableStateOf(false) }
    var inspectingToolId by remember(nodeId, sessionName) { mutableStateOf<String?>(null) }
    var skills by remember(nodeId, session.workspace) { mutableStateOf<List<Skill>>(emptyList()) }

    // Clawd animation state: tracks composer focus/typing warm-up, idle nap time & active turn elapsed time
    val activity = remember(nodeId, sessionName) { ClawdActivityState(running) }

    LaunchedEffect(running) {
        val now = System.currentTimeMillis()
        if (running) {
            if (activity.runStartMs == 0L) activity.runStartMs = now
            activity.lastTouchedMs = now
        } else {
            activity.runStartMs = 0L
            activity.lastTouchedMs = now
        }
    }

    LaunchedEffect(nodeId, session.workspace) {
        skills = runCatching {
            api.listSkills(listSkillsRequest { this.workspace = session.workspace }).getOrThrow().skillsList
        }.getOrDefault(emptyList())
    }

    val slashMenuItems = remember(timeline?.commands, agent?.commandsList, skills) {
        mergeSlashMenuItems(timeline?.commands.orEmpty(), agent?.commandsList.orEmpty(), skills)
    }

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

    val webAnnotations = state.webAnnotations[timelineKey(nodeId, sessionName)].orEmpty()
    val draft = state.drafts[timelineKey(nodeId, sessionName)] ?: ComposerDraft()
    val edit = draft.edit
    val isEditing = edit != null
    var composerFocusTrigger by remember(nodeId, sessionName) { mutableIntStateOf(0) }
    var stoppingCount by remember(nodeId, sessionName) { mutableIntStateOf(0) }
    var editConfirm by remember(nodeId, sessionName) { mutableStateOf<PendingEditConfirm?>(null) }
    var editSubmitting by remember(nodeId, sessionName) { mutableStateOf(false) }

    val loadedItems = timeline?.items
    LaunchedEffect(edit?.item, loadedItems) {
        if (edit != null && loadedItems != null && loadedItems.none { it.id == edit.item }) {
            editConfirm = null
            store.updateDraft(nodeId, sessionName) { it.exitEdit() }
        }
    }
    BackHandler(enabled = isEditing) {
        editConfirm = null
        store.updateDraft(nodeId, sessionName) { it.exitEdit() }
    }

    suspend fun sendWithMode(
        text: String,
        attachments: List<String>,
        mode: SendMode,
        includeAnnotations: Boolean = false,
    ): Boolean = try {
        val pending = if (includeAnnotations) webAnnotations else emptyList()
        val formatted = formatWebAnnotationsForPrompt(pending, text)
        val finalAttachments = attachments + formatted.attachments.map { it.id }
        api.sendMessage(sendMessageRequest {
            this.session = session.name
            this.text = formatted.text
            this.attachments += finalAttachments
            this.mode = mode
        }).getOrThrow()
        if (pending.isNotEmpty()) {
            store.clearWebAnnotations(nodeId, session.name, pending.map { it.id }.toSet())
        }
        activity.lastTouchedMs = System.currentTimeMillis()
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        snackbar.showSnackbar("发送失败：${reason(e, node.node)}")
        false
    }

    suspend fun executeEdit(
        target: EditDraft,
        text: String,
        attachments: List<String>,
        restoreFiles: Boolean,
    ): Boolean {
        val withdraw = text.isEmpty() && attachments.isEmpty()
        return try {
            val res = api.editMessage(editMessageRequest {
                this.session = session.name
                this.item = target.item
                this.text = text
                this.attachments += attachments
                this.restoreFiles = restoreFiles
            }).getOrThrow()
            store.putSession(nodeId, res.session)
            store.updateDraft(nodeId, sessionName) { it.exitEdit() }
            activity.lastTouchedMs = System.currentTimeMillis()
            snackbar.showSnackbar(
                when {
                    withdraw -> "已撤回消息"
                    restoreFiles -> "已重新发送并回退文件"
                    else -> "已重新发送"
                },
            )
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            snackbar.showSnackbar("${if (withdraw) "撤回失败" else "编辑失败"}：${reason(e)}")
            false
        }
    }

    suspend fun submitEdit(target: EditDraft, text: String, attachments: List<String>): Boolean {
        val withdraw = text.isEmpty() && attachments.isEmpty()
        val preview = try {
            api.previewEdit(previewEditRequest {
                this.session = session.name
                this.item = target.item
            }).getOrThrow()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            snackbar.showSnackbar("${if (withdraw) "撤回失败" else "编辑失败"}：${reason(e)}")
            return false
        }
        if (!needsEditConfirm(preview, withdraw)) {
            return executeEdit(target, text, attachments, restoreFiles = false)
        }
        editConfirm = PendingEditConfirm(target, text, attachments, preview)
        return false
    }

    val openPreview: (Int, String) -> Unit = { port, title ->
        nav.push(Route.Preview(nodeId = nodeId, sessionName = session.name, port = port, title = title))
    }

    val openWorkspaceTools: (WorkspaceToolTab, String?) -> Unit = { tab, initialPath ->
        nav.push(
            Route.WorkspaceTools(
                nodeId = nodeId,
                workspace = session.workspace,
                workspaceTitle = workspace?.title?.ifBlank { session.workspace } ?: session.workspace,
                initialTab = tab,
                initialFilePath = initialPath,
            ),
        )
    }

    val openKnowledge: (KnowledgeTab, String?) -> Unit = { tab, itemName ->
        nav.push(
            Route.Knowledge(
                nodeId = nodeId,
                workspace = session.workspace,
                workspaceTitle = workspace?.title?.ifBlank { session.workspace } ?: session.workspace,
                sessionName = session.name,
                initialTab = tab,
                initialItemName = itemName,
            ),
        )
    }

    val saveSynthesisAsPlan: suspend (DiscussionEntry) -> Unit = { entry ->
        val created = try {
            hub.node(nodeId).knowledge.createPlan(
                createPlanRequest {
                    this.workspace = session.workspace
                    this.title = session.title
                    this.body = entry.text
                },
            ).getOrThrow().plan
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            scope.launch { snackbar.showSnackbar("存为计划失败：${reason(e)}") }
            null
        }
        if (created != null) {
            scope.launch {
                val res = snackbar.showSnackbar(
                    message = "已存为计划",
                    actionLabel = "查看计划",
                    duration = SnackbarDuration.Short,
                )
                if (res == SnackbarResult.ActionPerformed) {
                    openKnowledge(KnowledgeTab.PLANS, created.name)
                }
            }
        }
    }

    val headerSub = buildList {
        if (isDiscussion && session.hasDiscussion()) {
            add("${session.discussion.modeSnapshot.title} · ${session.discussion.participantsCount}人")
        } else {
            add(agentShortName(session.agent, agent?.title.orEmpty()))
        }
        val loc = listOf(node.node.title, workspace?.title.orEmpty()).filter { it.isNotBlank() }.joinToString("/")
        if (loc.isNotBlank()) add(loc)
        if (session.hasContext() && session.context.windowTokens > 0 && session.context.usedTokens > 0) {
            val pct = ((session.context.usedTokens * 100) / session.context.windowTokens).coerceIn(0, 100)
            add("${pct}%")
        }
        session.worktreeBranch.takeIf { it.isNotBlank() }?.let { add("⎇ $it") }
    }.joinToString(" · ")

    val runningTaskCount = remember(tasks, isDiscussion, session, node.sessions, timeline?.items) {
        val base = tasks.count { it.state == TaskState.TASK_STATE_RUNNING }
        if (!isDiscussion || !session.hasDiscussion()) {
            base
        } else {
            val latestProgress = timeline?.items?.lastOrNull { it.bodyCase == Item.BodyCase.DISCUSSION_PROGRESS }?.discussionProgress
            val activeParticipants = session.discussion.participantsList.count { p ->
                val child = if (p.session.isNotBlank()) node.sessions[p.session] else null
                val progressState = latestProgress?.participantsList?.firstOrNull { it.participantId == p.id }?.state.orEmpty()
                child?.state == SessionState.SESSION_STATE_RUNNING ||
                    child?.attention == true ||
                    progressState == "running" ||
                    progressState == "needs_input"
            }
            base + activeParticipants
        }
    }
    val timelineListState = rememberLazyListState()
    val timelineEntries = remember(timeline?.items) { timeline?.items?.let(::groupTimelineEntries) }
    val editableTurns = remember(timeline?.items, timeline?.earlier, isDiscussion) {
        editableUserTurns(timeline?.items.orEmpty(), timeline?.earlier ?: 0, isDiscussion)
    }
    val editEntryIdx = remember(edit?.item, timelineEntries) {
        if (edit == null || timelineEntries == null) -1
        else timelineEntries.indexOfFirst { it is TimelineEntry.Single && it.item.id == edit.item }
    }
    val answerPromptAction: (Item, trizano.node.v1.PromptOption, List<List<String>>, String) -> Unit = { prompt, option, answers, feedback ->
        attempt("无法回应") {
            api.answerPrompt(answerPromptRequest {
                this.session = session.name
                this.item = prompt.id
                this.option = option.id
                this.answers += answers.map { questionAnswer { answer += it } }
                if (feedback.isNotBlank()) this.text = feedback
            }).getOrThrow()
        }
    }
    val locateInTimeline: (String) -> Unit = { targetId ->
        val entries = timelineEntries.orEmpty()
        val idx = entries.indexOfFirst { entry ->
            when (entry) {
                is TimelineEntry.Single -> entry.item.id == targetId
                is TimelineEntry.Tools -> entry.items.any { it.id == targetId }
            }
        }
        if (idx >= 0) {
            val earlier = timeline?.earlier ?: 0
            val leading = 1 + (if (session.hasHandoff()) 1 else 0) + (if (earlier > 0) 1 else 0)
            scope.launch { timelineListState.animateScrollToItem(leading + idx) }
        }
    }

    BoxWithConstraints(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
        val isWide = maxWidth >= 840.dp
        var panelOpen by rememberSaveable(nodeId, sessionName, isWide) { mutableStateOf(isWide) }
        var panelPage by remember(nodeId, sessionName) { mutableStateOf<SidePanelPage>(SidePanelPage.Overview) }
        val openSubagentDetail: (Item) -> Unit = { subItem ->
            drawerOpen = false
            panelPage = SidePanelPage.Detail(
                taskName = tasksByToolItem[subItem.id]?.name,
                toolItemId = subItem.id,
            )
            panelOpen = true
        }
        val activeCommands = remember(timeline?.commands, agent?.commandsList) {
            val told = timeline?.commands.orEmpty()
            told.ifEmpty { agent?.commandsList.orEmpty() }
        }

        Row(Modifier.fillMaxSize()) {
            Column(Modifier.weight(1f).fillMaxHeight().imePadding()) {
                // Main transcript box with ccd-android floating pill header overlaid on top
                Box(Modifier.weight(1f).fillMaxWidth()) {
                    val items = timeline?.items
                    val entries = timelineEntries
                    if (items == null || entries == null) {
                        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                if (isClaude) Clawd("walk", ClawdSize.Inline)
                                else AgentBrandIcon(session.agent, 28.dp)
                                Muted("正在载入会话…")
                            }
                        }
                    } else {
                        val atBottom = !timelineListState.canScrollForward
                        // Earlier turns load above what is shown: the entry that was the
                        // first stays where it is.
                        val earlier = timeline.earlier
                        val leading = 1 + (if (session.hasHandoff()) 1 else 0) + (if (earlier > 0) 1 else 0)
                        var firstShown by remember { mutableStateOf<String?>(null) }
                        LaunchedEffect(earlier) {
                            val index = entries.indexOfFirst { it.key == firstShown }
                            firstShown = null
                            if (index > 0) timelineListState.scrollToItem(leading + index)
                        }
                        LaunchedEffect(entries.size, items.lastOrNull()) {
                            if (atBottom && entries.isNotEmpty()) timelineListState.scrollToItem(leading + entries.lastIndex, Int.MAX_VALUE)
                        }
                        LazyColumn(
                            Modifier.fillMaxSize(),
                            state = timelineListState,
                            contentPadding = PaddingValues(
                                start = 16.dp,
                                end = 16.dp,
                                top = 104.dp,
                                bottom = 14.dp,
                            ),
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            item(key = "quick-strip") {
                                Row(
                                    Modifier.fillMaxWidth().padding(bottom = 2.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    PillChip(
                                        label = "Diff",
                                        onClick = { openWorkspaceTools(WorkspaceToolTab.DIFF, null) },
                                        containerColor = extra.raised,
                                        borderColor = extra.ring,
                                    )
                                    PillChip(
                                        label = "文件",
                                        onClick = { openWorkspaceTools(WorkspaceToolTab.FILES, null) },
                                        containerColor = extra.raised,
                                        borderColor = extra.ring,
                                    )
                                    PillChip(
                                        label = "预览",
                                        onClick = { showPreviewPicker = true },
                                        containerColor = extra.raised,
                                        borderColor = extra.ring,
                                    )
                                    Box(Modifier.weight(1f)) {
                                        QuickSessionStrip(state, nodeId, session, replaceSession)
                                    }
                                }
                            }
                            if (session.hasHandoff()) {
                                item(key = "handoff-banner") {
                                    HandoffBannerCard(nodeId, session.handoff, pushSession)
                                }
                            }
                            if (earlier > 0) {
                                item(key = "earlier-turns") {
                                    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                                        PillChip(
                                            label = "显示更早的 $earlier 轮对话",
                                            onClick = {
                                                firstShown = entries.firstOrNull()?.key
                                                attempt("无法加载更早的对话") { store.loadTimeline(nodeId, sessionName, all = true) }
                                            },
                                            containerColor = extra.raised,
                                            borderColor = extra.ring,
                                        )
                                    }
                                }
                            }
                            itemsIndexed(entries, key = { _, it -> it.key }) { idx, entry ->
                                if (isEditing &&
                                    entry is TimelineEntry.Single &&
                                    entry.item.bodyCase == Item.BodyCase.PROMPT &&
                                    entry.item.prompt.state == PromptState.PROMPT_STATE_PENDING
                                ) {
                                    return@itemsIndexed
                                }
                                val dimmed = editEntryIdx >= 0 && idx > editEntryIdx
                                Box(if (dimmed) Modifier.fillMaxWidth().alpha(0.4f) else Modifier.fillMaxWidth()) {
                                    when (entry) {
                                        is TimelineEntry.Tools -> ToolGroupCard(
                                            items = entry.items,
                                            onInspect = { inspectingToolId = it.id },
                                        )
                                        is TimelineEntry.Single -> {
                                            val turnIdx = editableTurns[entry.item.id]
                                            TimelineItem(
                                                hub = hub,
                                                nodeId = nodeId,
                                                item = entry.item,
                                                workspace = session.workspace,
                                                showThinking = showThinking,
                                                tasksByToolItem = tasksByToolItem,
                                                childrenByParent = childrenByParent,
                                                discussionMode = if (isDiscussion && session.hasDiscussion()) session.discussion.modeSnapshot else null,
                                                onOpenSession = pushSession,
                                                onOpenFile = { path -> openWorkspaceTools(WorkspaceToolTab.FILES, path) },
                                                onSaveSynthesisAsPlan = saveSynthesisAsPlan,
                                                onJumpToItem = locateInTimeline,
                                                onInspectTool = { inspectingToolId = it.id },
                                                onOpenSubagent = openSubagentDetail,
                                                onEditUser = turnIdx?.let { ti ->
                                                    { target ->
                                                        editConfirm = null
                                                        store.updateDraft(nodeId, sessionName) { it.beginEdit(target.id, ti, target.user) }
                                                        composerFocusTrigger++
                                                    }
                                                },
                                                answer = answerPromptAction,
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        if (!atBottom && entries.isNotEmpty()) {
                            Row(
                                Modifier
                                    .align(Alignment.BottomCenter)
                                    .padding(bottom = 10.dp)
                                    .raisedSurface(CircleShape, lift = 6.dp)
                                    .clickable { scope.launch { timelineListState.animateScrollToItem(leading + entries.lastIndex) } }
                                    .padding(horizontal = 13.dp, vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Icon(Icons.Filled.KeyboardArrowDown, contentDescription = null, modifier = Modifier.size(16.dp))
                                Text("回到底部", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    }

                    // Soft vertical fade under the floating pill header
                    val pageBg = MaterialTheme.colorScheme.background
                    Box(
                        Modifier
                            .align(Alignment.TopCenter)
                            .fillMaxWidth()
                            .height(104.dp)
                            .background(
                                Brush.verticalGradient(
                                    0f to pageBg,
                                    0.68f to pageBg.copy(alpha = 0.92f),
                                    1f to pageBg.copy(alpha = 0f),
                                ),
                            ),
                    )

                    // ccd-android style floating pill header: [Drawer ☰] [Agent Icon + Title + Meta Pill] [Tasks ≡] [Menu ⋯]
                    Row(
                        Modifier
                            .align(Alignment.TopCenter)
                            .fillMaxWidth()
                            .statusBarsPadding()
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        RoundIconBtn(
                            icon = Icons.Filled.Menu,
                            contentDescription = "打开会话列表",
                            onClick = {
                                if (!isWide) panelOpen = false
                                drawerOpen = true
                            },
                            size = 42.dp,
                            iconSize = 20.dp,
                        )
                        Row(
                            Modifier
                                .weight(1f)
                                .height(48.dp)
                                .raisedSurface(CircleShape, lift = 8.dp)
                                .clickable(plainInteraction(), null) { sheetPage = "menu" }
                                .padding(horizontal = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            AgentBrandIcon(agent = session.agent, size = 20.dp)
                            Column(Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    if (session.titleGenerating) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(12.dp),
                                            strokeWidth = 1.6.dp,
                                            color = MaterialTheme.colorScheme.primary,
                                        )
                                    }
                                    Text(
                                        text = session.title.ifBlank { "未命名会话" },
                                        modifier = Modifier.weight(1f, fill = false),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        style = MaterialTheme.typography.titleSmall,
                                        color = MaterialTheme.colorScheme.onSurface.copy(
                                            alpha = if (session.titleGenerating) 0.72f else 1f,
                                        ),
                                    )
                                }
                                Text(
                                    text = if (session.titleGenerating) "正在自动生成标题…" else headerSub,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            if (session.plan) {
                                Text(
                                    "Plan",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(MaterialTheme.colorScheme.primaryContainer)
                                        .padding(horizontal = 6.dp, vertical = 2.dp),
                                )
                            }
                        }
                        Box {
                            RoundIconBtn(
                                icon = Icons.AutoMirrored.Outlined.List,
                                contentDescription = "环境与任务侧栏",
                                onClick = {
                                    drawerOpen = false
                                    if (panelOpen && panelPage is SidePanelPage.Overview) {
                                        panelOpen = false
                                    } else {
                                        panelPage = SidePanelPage.Overview
                                        panelOpen = true
                                    }
                                },
                                size = 42.dp,
                                iconSize = 20.dp,
                                tint = if (panelOpen) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            )
                            if (runningTaskCount > 0) {
                                Box(
                                    Modifier
                                        .align(Alignment.TopEnd)
                                        .clip(CircleShape)
                                        .background(MaterialTheme.colorScheme.primary)
                                        .padding(horizontal = 5.dp, vertical = 1.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        if (runningTaskCount > 9) "9+" else runningTaskCount.toString(),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onPrimary,
                                    )
                                }
                            }
                        }
                        RoundIconBtn(
                            icon = Icons.Filled.MoreVert,
                            contentDescription = "会话菜单",
                            onClick = { sheetPage = "menu" },
                            size = 42.dp,
                            iconSize = 20.dp,
                        )
                    }
                }

            if (session.state == SessionState.SESSION_STATE_FAILED && session.error.isNotBlank()) {
                Text(
                    session.error,
                    Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodySmall,
                )
            }

            if (session.queuedMessagesCount > 0) {
                QueuedMessagesStrip(
                    queued = session.queuedMessagesList,
                    canSteer = !isEditing,
                    onSteer = { q ->
                        attempt("立即插话失败") {
                            val res = api.updateQueuedMessage(updateQueuedMessageRequest {
                                this.session = session.name
                                this.id = q.id
                                this.mode = SendMode.SEND_MODE_STEER
                            }).getOrThrow()
                            if (res.hasSession()) store.putSession(nodeId, res.session)
                        }
                    },
                    onDelete = { q ->
                        attempt("移除排队消息失败") {
                            val res = api.deleteQueuedMessage(deleteQueuedMessageRequest {
                                this.session = session.name
                                this.id = q.id
                            }).getOrThrow()
                            if (res.hasSession()) store.putSession(nodeId, res.session)
                        }
                    },
                )
            }

            // Clawd animated crab strip (for Claude) or Brand working strip (for Antigravity / Codex / Gemini / etc.)
            AgentActivityStrip(
                session = session,
                agent = agent,
                items = timeline?.items.orEmpty(),
                online = live,
                running = running,
                activity = activity,
            )

            val hasCustomAccent = LocalAppearanceConfig.current.customAccentHex != null
            val hasDiscussionEntries = remember(timeline?.items) {
                timeline?.items?.any { it.bodyCase == Item.BodyCase.DISCUSSION } == true
            }
            if (webAnnotations.isNotEmpty()) {
                WebAnnotationDock(
                    annotations = webAnnotations,
                    onRemove = { id -> store.removeWebAnnotation(nodeId, session.name, id) },
                    onRemoveScreenshot = { id -> store.dropWebAnnotationScreenshot(nodeId, session.name, id) },
                    onClear = { store.clearWebAnnotations(nodeId, session.name) },
                )
            }
            if (livePins.isNotEmpty()) {
                PinnedKnowledgeDock(
                    pins = livePins,
                    onOpen = { pin -> openKnowledge(if (pin.isPlan) KnowledgeTab.PLANS else KnowledgeTab.NOTES, pin.name) },
                    onUnpin = { target ->
                        val next = livePins.map { it.name }.filterNot { it == target.name }
                        attempt("无法取消钉选") {
                            api.updateSession(updateSessionRequest {
                                name = session.name
                                knowledgePins = knowledgePins { names += next }
                            }).getOrThrow()
                        }
                    },
                )
            }

            Composer(
                placeholder = when {
                    isEditing -> "修改消息，清空发送即撤回…"
                    isDiscussion && running -> "插话将影响下一轮 · 长按立即注入 · @ 参与者"
                    isDiscussion -> "向讨论室发言（@ 参与者 · /summarize 立即总结）"
                    running -> "发送将排队 · 长按发送立即插话"
                    else -> "输入 / 调用命令或 Skill…"
                },
                running = running,
                text = draft.text,
                onTextChange = { next -> store.updateDraft(nodeId, sessionName) { it.copy(text = next) } },
                attachments = draft.attachments,
                onUpdateAttachments = { f -> store.updateDraft(nodeId, sessionName) { it.copy(attachments = f(it.attachments)) } },
                editingTurn = edit?.turnIndex,
                onCancelEdit = {
                    editConfirm = null
                    store.updateDraft(nodeId, sessionName) { it.exitEdit() }
                },
                stopping = stoppingCount > 0,
                submitting = editSubmitting,
                focusTrigger = composerFocusTrigger,
                accentColor = if ((isClaude || isDiscussion) && !hasCustomAccent) extra.clayEmphasized else MaterialTheme.colorScheme.primary,
                allowQueueWhileRunning = true,
                extraHasContent = !isEditing && webAnnotations.isNotEmpty(),
                commands = slashMenuItems,
                mentionParticipants = if (isDiscussion && session.hasDiscussion()) session.discussion.participantsList else emptyList(),
                discussionMode = if (isDiscussion && session.hasDiscussion()) session.discussion.modeSnapshot else null,
                hub = hub,
                nodeId = nodeId,
                onTypingActivity = { focused, typed ->
                    val t = System.currentTimeMillis()
                    if (focused && !activity.composing) {
                        activity.composing = true
                        activity.warmUpAtMs = t
                        activity.lastTouchedMs = t
                    } else if (!focused) {
                        activity.composing = false
                        activity.lastTouchedMs = t
                    }
                    if (typed) {
                        if (t - activity.lastTouchedMs >= CLAWD_NAP_AFTER_MS) activity.warmUpAtMs = t
                        activity.lastTouchedMs = t
                    }
                },
                onSend = { text, attachments ->
                    val activeEdit = edit
                    if (activeEdit != null) {
                        submitEdit(activeEdit, text, attachments)
                    } else {
                        sendWithMode(
                            text,
                            attachments,
                            if (running) SendMode.SEND_MODE_QUEUE else SendMode.SEND_MODE_UNSPECIFIED,
                            includeAnnotations = true,
                        )
                    }
                },
                onSteer = if (isEditing) null else { text, attachments ->
                    sendWithMode(text, attachments, SendMode.SEND_MODE_STEER, includeAnnotations = true)
                },
                onStop = {
                    stoppingCount++
                    scope.launch {
                        try {
                            val res = api.interrupt(interruptRequest {
                                this.session = session.name
                                this.withdrawIfOnlyThinking = true
                            }).getOrThrow()
                            if (res.hasWithdrawnMessage()) {
                                store.updateDraft(nodeId, sessionName) { it.prependWithdrawn(res.withdrawnMessage) }
                                composerFocusTrigger++
                            }
                        } catch (e: CancellationException) {
                            throw e
                        } catch (e: Exception) {
                            snackbar.showSnackbar("无法中断：${reason(e)}")
                        } finally {
                            stoppingCount--
                        }
                    }
                },
            ) {
                if (isDiscussion && session.hasDiscussion()) {
                    PillChip(
                        label = "${session.discussion.modeSnapshot.title} · ${session.discussion.participantsCount}人",
                        onClick = {
                            drawerOpen = false
                            panelPage = SidePanelPage.Overview
                            panelOpen = true
                        },
                        containerColor = extra.chip,
                        borderColor = extra.rule,
                    )
                    if (running || hasDiscussionEntries) {
                        PillChip(
                            label = "立即总结",
                            onClick = {
                                scope.launch {
                                    sendWithMode(
                                        "/summarize",
                                        emptyList(),
                                        if (running) SendMode.SEND_MODE_STEER else SendMode.SEND_MODE_UNSPECIFIED,
                                    )
                                }
                            },
                            textColor = extra.clayEmphasized,
                            containerColor = extra.clay.copy(alpha = 0.14f),
                            borderColor = extra.clay.copy(alpha = 0.35f),
                        )
                    }
                } else if (agent != null) {
                    if (agent.modelsCount > 0) {
                        PillChip(
                            label = currentModelTitle(agent, session),
                            onClick = { sheetPage = "model" },
                            modifier = Modifier.widthIn(max = 160.dp),
                        )
                    }
                    if (agent.modesCount > 0) {
                        val modeObj = currentModeObj(agent, session)
                        PillChip(
                            label = modeObj?.title ?: session.mode.ifBlank { "默认模式" },
                            onClick = { sheetPage = "mode" },
                            textColor = modeLevelColor(modeObj?.level),
                        )
                    }
                    if (agent.supportsPlan && session.plan) {
                        PillChip(
                            label = "Plan",
                            onClick = { sheetPage = "menu" },
                            textColor = MaterialTheme.colorScheme.primary,
                            containerColor = MaterialTheme.colorScheme.primaryContainer,
                            borderColor = Color.Transparent,
                        )
                    }
                }
            }
            } // end chat Column

            if (isWide && panelOpen) {
                BackHandler(enabled = panelPage is SidePanelPage.Detail) {
                    panelPage = SidePanelPage.Overview
                }
                VerticalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Box(
                    Modifier
                        .width(360.dp)
                        .fillMaxHeight()
                        .statusBarsPadding()
                        .navigationBarsPadding(),
                ) {
                    SessionSidePanelContent(
                        page = panelPage,
                        hub = hub,
                        nodeId = nodeId,
                        node = node,
                        session = session,
                        workspace = workspace,
                        tasks = tasks,
                        timelineItems = timeline?.items.orEmpty(),
                        tasksByToolItem = tasksByToolItem,
                        childrenByParent = childrenByParent,
                        commands = activeCommands,
                        showThinking = showThinking,
                        onNavigate = { panelPage = it },
                        onClose = { panelOpen = false },
                        onOpenFiles = { path -> openWorkspaceTools(WorkspaceToolTab.FILES, path) },
                        onOpenDiff = { openWorkspaceTools(WorkspaceToolTab.DIFF, null) },
                        onOpenPreview = openPreview,
                        onSendCompact = {
                            scope.launch {
                                sendWithMode("/compact", emptyList(), if (running) SendMode.SEND_MODE_QUEUE else SendMode.SEND_MODE_UNSPECIFIED)
                            }
                        },
                        onInspectTool = { inspectingToolId = it.id },
                        onOpenSession = pushSession,
                        onAnswerPrompt = answerPromptAction,
                        onLocateInTimeline = locateInTimeline,
                    )
                }
            }
        } // end Row

        // Slide-out left session switcher drawer (ccd-android style)
        SessionDrawer(
            open = drawerOpen,
            state = state,
            currentNodeId = nodeId,
            currentSessionName = session.name,
            onDismiss = { drawerOpen = false },
            onOpenSession = replaceSession,
            onNewSession = { nid, ws -> nav.push(Route.NewSession(nid, ws)) },
            onGoHome = { nav.popToHome() },
            onOpenUsage = { nav.push(Route.Usage()) },
        )

        if (!isWide) {
            SessionSidePanelOverlay(
                open = panelOpen,
                page = panelPage,
                hub = hub,
                nodeId = nodeId,
                node = node,
                session = session,
                workspace = workspace,
                tasks = tasks,
                timelineItems = timeline?.items.orEmpty(),
                tasksByToolItem = tasksByToolItem,
                childrenByParent = childrenByParent,
                commands = activeCommands,
                showThinking = showThinking,
                onNavigate = { panelPage = it },
                onDismiss = { panelOpen = false },
                onOpenFiles = { path -> openWorkspaceTools(WorkspaceToolTab.FILES, path) },
                onOpenDiff = { openWorkspaceTools(WorkspaceToolTab.DIFF, null) },
                onOpenPreview = openPreview,
                onSendCompact = {
                    scope.launch {
                        sendWithMode("/compact", emptyList(), if (running) SendMode.SEND_MODE_QUEUE else SendMode.SEND_MODE_UNSPECIFIED)
                    }
                },
                onInspectTool = { inspectingToolId = it.id },
                onOpenSession = pushSession,
                onAnswerPrompt = answerPromptAction,
                onLocateInTimeline = locateInTimeline,
            )
        }

        // ccd-android floating rounded Session Menu Bottom Sheet
        SessionMenuSheet(
            page = sheetPage,
            session = session,
            agent = agent,
            nodeTitle = node.node.title,
            workspaceTitle = workspace?.title.orEmpty(),
            showThinking = showThinking,
            onToggleThinking = { showThinking = !showThinking },
            onNavigate = { sheetPage = it },
            onDismiss = { sheetPage = null },
            refreshingModels = node.probingAgents,
            onRefreshModels = { attempt("无法刷新模型列表") { store.refreshAgents(nodeId) } },
            onSelectModel = { modelId ->
                attempt("无法切换模型") {
                    api.updateSession(updateSessionRequest { name = session.name; this.model = modelId }).getOrThrow()
                }
            },
            onSelectMode = { modeId ->
                sheetPage = null
                attempt("无法切换模式") {
                    api.updateSession(updateSessionRequest { name = session.name; this.mode = modeId }).getOrThrow()
                }
            },
            onSetOption = { optId, optVal ->
                attempt("无法更新参数") {
                    api.updateSession(updateSessionRequest {
                        name = session.name
                        options.put(optId, optVal)
                    }).getOrThrow()
                }
            },
            onTogglePlan = { enabled ->
                attempt("无法切换计划模式") {
                    api.updateSession(updateSessionRequest { name = session.name; plan = enabled }).getOrThrow()
                }
            },
            onTogglePinned = { pinned ->
                attempt("无法更新置顶状态") {
                    api.updateSession(updateSessionRequest { name = session.name; this.pinned = pinned }).getOrThrow()
                }
            },
            onRename = { newTitle ->
                sheetPage = null
                attempt("重命名失败") {
                    api.updateSession(updateSessionRequest { name = session.name; title = newTitle }).getOrThrow()
                }
            },
            onRegenerateTitle = {
                sheetPage = null
                attempt("自动生成标题失败") {
                    val res = api.regenerateSessionTitle(regenerateSessionTitleRequest { name = session.name }).getOrThrow()
                    val nextTitle = res.session.title.ifBlank { "已更新" }
                    snackbar.showSnackbar("标题已更新：$nextTitle")
                }
            },
            onSendSlash = { cmd ->
                sheetPage = null
                scope.launch {
                    val mode = when {
                        running && isDiscussion && cmd == "/summarize" -> SendMode.SEND_MODE_STEER
                        running -> SendMode.SEND_MODE_QUEUE
                        else -> SendMode.SEND_MODE_UNSPECIFIED
                    }
                    sendWithMode(cmd, emptyList(), mode)
                }
            },
            onHandoff = {
                sheetPage = null
                showHandoff = true
            },
            onFork = {
                sheetPage = null
                attempt("分叉会话失败") {
                    val res = api.forkSession(forkSessionRequest {
                        this.session = session.name
                        cutoffTurn = 0
                    }).getOrThrow()
                    store.putSession(nodeId, res.session)
                    nav.push(Route.Session(nodeId, res.session.name))
                }
            },
            onArchive = {
                sheetPage = null
                attempt("归档会话失败") {
                    api.updateSession(updateSessionRequest { name = session.name; archived = true }).getOrThrow()
                    nav.back()
                }
            },
            onDelete = {
                sheetPage = null
                confirmDelete = true
            },
            knowledgeSummary = wsKnowledge?.takeIf { it.loaded }?.let { k ->
                val activeTodos = k.todos.count { !it.done }
                buildList {
                    if (k.notes.isNotEmpty()) add("${k.notes.size} 笔记")
                    if (activeTodos > 0) add("$activeTodos 项目待办")
                }.joinToString(" · ").takeIf { it.isNotEmpty() }
            },
            onOpenKnowledge = {
                sheetPage = null
                openKnowledge(KnowledgeTab.NOTES, null)
            },
            onOpenDiff = {
                sheetPage = null
                openWorkspaceTools(WorkspaceToolTab.DIFF, null)
            },
            onOpenFiles = {
                sheetPage = null
                openWorkspaceTools(WorkspaceToolTab.FILES, null)
            },
            onOpenPreview = {
                sheetPage = null
                showPreviewPicker = true
            },
        )
    }

    if (showPreviewPicker) {
        PreviewPickerSheet(
            hub = hub,
            nodeId = nodeId,
            node = node.node,
            online = node.node.state == NodeState.NODE_STATE_ONLINE,
            currentWorkspace = session.workspace,
            workspaces = node.workspaces,
            onDismiss = { showPreviewPicker = false },
            onOpenPort = { port, title ->
                showPreviewPicker = false
                openPreview(port, title)
            },
        )
    }

    val inspectingItem = inspectingToolId?.let { id ->
        timeline?.items?.firstOrNull { it.id == id && it.bodyCase == Item.BodyCase.TOOL }
    }
    inspectingItem?.let { item ->
        ToolDetailSheet(
            hub = hub,
            nodeId = nodeId,
            node = node.node,
            sessionName = session.name,
            item = item,
            onPreviewFile = { relPath ->
                inspectingToolId = null
                openWorkspaceTools(WorkspaceToolTab.FILES, relPath)
            },
            onDismiss = { inspectingToolId = null },
        )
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

    editConfirm?.let { pending ->
        EditConfirmDialog(
            pending = pending,
            agentName = agentProductName(session.agent, agent?.title.orEmpty()),
            onDismiss = { editConfirm = null },
            onConfirm = { restoreFiles ->
                editConfirm = null
                editSubmitting = true
                scope.launch {
                    try {
                        executeEdit(pending.edit, pending.text, pending.attachments, restoreFiles)
                    } finally {
                        editSubmitting = false
                    }
                }
            },
        )
    }

    if (confirmDelete) {
        var removeWorktree by remember(session.name) { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text(if (isDiscussion) "删除讨论室？" else "删除会话？") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        if (isDiscussion) {
                            "「${session.title}」的讨论室记录会从节点上删除，参与者子会话将保留并自动归档。"
                        } else {
                            "「${session.title}」的记录会从节点上删除。"
                        },
                    )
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

private class ClawdActivityState(initialRunning: Boolean) {
    var composing by mutableStateOf(false)
    var lastTouchedMs by mutableLongStateOf(System.currentTimeMillis())
    var warmUpAtMs by mutableLongStateOf(0L)
    var runStartMs by mutableLongStateOf(if (initialRunning) System.currentTimeMillis() else 0L)
}

/**
 * Animated activity bar directly above the Composer:
 * - For Claude sessions: renders the animated pixel Clawd crab (laptop / walk / stretch / snooze / stand)
 *   plus shimmering status text & live elapsed seconds!
 * - For other agents (Antigravity, Codex, Gemini, OpenCode, etc.): renders their real brand icon,
 *   breathing `WorkingMark`, and product-named shimmering status line!
 */
@Composable
private fun AgentActivityStrip(
    session: Session,
    agent: Agent?,
    items: List<Item>,
    online: Boolean,
    running: Boolean,
    activity: ClawdActivityState,
) {
    val extra = LocalExtra.current
    val isClaude = isClaudeAgent(session.agent)
    val isDiscussion = isDiscussionSession(session)
    val product = agentProductName(session.agent, agent?.title.orEmpty())
    val lastItem = items.lastOrNull { it.parentToolId.isEmpty() }
    val latestProgress = items.lastOrNull { it.bodyCase == Item.BodyCase.DISCUSSION_PROGRESS }?.discussionProgress
    val runningTool = lastItem?.takeIf { it.bodyCase == Item.BodyCase.TOOL && it.tool.status == ToolStatus.TOOL_STATUS_RUNNING }?.tool
    val streamingReasoning = lastItem?.bodyCase == Item.BodyCase.REASONING && lastItem.reasoning.streaming
    val telemetry = remember(session.context) { if (session.hasContext()) formatTelemetryShort(session.context) else "" }

    if (!isClaude && !running && !session.attention && telemetry.isBlank()) return

    // Wake only on Clawd's warm-up (5.9s) and nap (20s) deadlines while idle instead of polling every second.
    val needClawdTimer = isClaude && online && !running && !session.attention
    val composing = if (needClawdTimer) activity.composing else false
    val warmUpAtMs = if (needClawdTimer) activity.warmUpAtMs else 0L
    val lastTouchedMs = if (needClawdTimer) activity.lastTouchedMs else 0L
    var clawdNowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(needClawdTimer, composing, warmUpAtMs, lastTouchedMs) {
        if (!needClawdTimer) return@LaunchedEffect
        clawdNowMs = System.currentTimeMillis()
        while (true) {
            val warmEnd = if (composing && warmUpAtMs > 0L) warmUpAtMs + CLAWD_WARM_UP_MS else Long.MAX_VALUE
            val napAt = lastTouchedMs + CLAWD_NAP_AFTER_MS
            val next = minOf(
                if (warmEnd > clawdNowMs) warmEnd else Long.MAX_VALUE,
                if (napAt > clawdNowMs) napAt else Long.MAX_VALUE,
            )
            if (next == Long.MAX_VALUE) break
            delay((next - clawdNowMs).coerceAtLeast(1L))
            clawdNowMs = System.currentTimeMillis()
        }
    }
    val warming = needClawdTimer && composing && warmUpAtMs > 0L && (clawdNowMs - warmUpAtMs) < CLAWD_WARM_UP_MS
    val idleMs = if (needClawdTimer) (clawdNowMs - lastTouchedMs).coerceAtLeast(0L) else 0L

    val statusText = when {
        !online -> "已离线 · 重连中"
        session.attention -> "等待你的决定"
        isDiscussion && running -> latestProgress?.phaseName?.takeIf { it.isNotBlank() }?.let { "讨论室 · $it" } ?: "讨论室正在推进…"
        running && runningTool != null -> "正在执行 ${runningTool.title.ifBlank { runningTool.name }}"
        running && streamingReasoning -> "$product 正在深度思考…"
        running -> "$product 正在编写…"
        isClaude && warming -> "热身准备中…"
        isClaude && idleMs >= CLAWD_NAP_AFTER_MS -> "打个盹…"
        else -> product
    }

    val activeShimmer = online && (running || session.attention)

    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = 18.dp, end = 18.dp, top = 2.dp, bottom = 2.dp),
        verticalAlignment = Alignment.Bottom,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (isClaude) {
            val pose = clawdPose(
                online = online,
                working = running,
                waiting = session.attention,
                warming = warming,
                idleMs = idleMs,
            )
            Box(
                Modifier.width(68.dp).height(46.dp),
                contentAlignment = Alignment.BottomStart,
            ) {
                val on = Modifier.wrapContentHeight(Alignment.Bottom, unbounded = true).offset(y = 1.dp)
                when (pose) {
                    "laptop" -> Clawd("laptop", ClawdSize.Inline, on, flush = true)
                    "walk" -> Clawd("walk", ClawdSize.Inline, on, flush = true)
                    "stretch" -> Clawd("stretch", ClawdSize.Inline, on, flush = true)
                    "snooze" -> Clawd("snooze", ClawdSize.Inline, on, flush = true)
                    else -> Clawd("front", ClawdSize.Inline, on, rest = 7000, flush = true)
                }
            }
        } else {
            Row(
                Modifier.padding(bottom = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                AgentBrandIcon(agent = session.agent, size = 16.dp)
                if (running || session.attention) {
                    WorkingMark(
                        size = 15.dp,
                        color = if (session.attention) extra.warning else agentBrandTint(session.agent),
                        blocked = session.attention,
                    )
                }
            }
        }

        Row(
            Modifier
                .weight(1f)
                .padding(bottom = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Text(
                text = statusText,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.labelMedium,
                color = extra.shimmerInk,
                modifier = Modifier
                    .weight(1f, fill = false)
                    .shimmer(extra.shimmerInk, extra.shimmerPeak, on = activeShimmer),
            )
            if (running) {
                ElapsedTurnText(
                    turnStartTime = if (session.hasTurnStartTime()) session.turnStartTime else null,
                    runStartMs = { activity.runStartMs },
                )
            }
        }

        if (telemetry.isNotBlank()) {
            Text(
                text = telemetry,
                maxLines = 1,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(bottom = 3.dp),
            )
        }
    }
}

@Composable
private fun ElapsedTurnText(
    turnStartTime: com.google.protobuf.Timestamp?,
    runStartMs: () -> Long,
) {
    var nowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1_000L)
            nowMs = System.currentTimeMillis()
        }
    }
    val startMs = runStartMs()
    val elapsedSec = turnStartTime?.let { elapsedTurnSeconds(it, nowMs) }
        ?: if (startMs > 0L) ((nowMs - startMs) / 1000L).coerceAtLeast(0L) else 0L
    if (elapsedSec > 0L) {
        Text(
            text = formatLiveDuration(elapsedSec),
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun formatTelemetryShort(ctx: ContextUsage): String = buildList {
    if (ctx.windowTokens > 0 && ctx.usedTokens > 0) {
        add("上下文 ${((ctx.usedTokens * 100) / ctx.windowTokens).coerceIn(0, 100)}%")
    }
    if (ctx.lastTokensPerSec > 0) {
        add("%.0f t/s".format(ctx.lastTokensPerSec))
    }
    if (ctx.costUsd > 0) {
        add(if (ctx.costUsd < 0.01) "$%.3f".format(ctx.costUsd) else "$%.2f".format(ctx.costUsd))
    }
}.joinToString(" · ")

/**
 * Multi-page floating Session Menu Sheet modeled directly on ccd-android's `SessionSheet`,
 * adding Claude quick commands (/compact, /clear), effort/thinking options, model & permission pickers,
 * rename, pin, handoff, fork, archive, and delete.
 */
@Composable
private fun SessionMenuSheet(
    page: String?,
    session: Session,
    agent: Agent?,
    nodeTitle: String,
    workspaceTitle: String,
    showThinking: Boolean,
    onToggleThinking: () -> Unit,
    onNavigate: (String) -> Unit,
    onDismiss: () -> Unit,
    refreshingModels: Boolean,
    onRefreshModels: () -> Unit,
    onSelectModel: (String) -> Unit,
    onSelectMode: (String) -> Unit,
    onSetOption: (String, String) -> Unit,
    onTogglePlan: (Boolean) -> Unit,
    onTogglePinned: (Boolean) -> Unit,
    onRename: (String) -> Unit,
    onRegenerateTitle: () -> Unit,
    onSendSlash: (String) -> Unit,
    onHandoff: () -> Unit,
    onFork: () -> Unit,
    onArchive: () -> Unit,
    onDelete: () -> Unit,
    knowledgeSummary: String?,
    onOpenKnowledge: () -> Unit,
    onOpenDiff: () -> Unit,
    onOpenFiles: () -> Unit,
    onOpenPreview: () -> Unit,
) {
    val visible = page != null
    val activePage = page ?: "menu"
    val isClaude = isClaudeAgent(session.agent)
    val product = agentProductName(session.agent, agent?.title.orEmpty())
    val extra = LocalExtra.current
    val sheetAccent = if (isClaude) extra.clay else MaterialTheme.colorScheme.primary

    val title = when (activePage) {
        "model" -> "模型与参数"
        "mode" -> "权限模式"
        "rename" -> "重命名会话"
        else -> session.title.ifBlank { product }
    }
    val subtitle = when (activePage) {
        "model" -> product
        "mode" -> "控制 $product 在本会话中的自动执行权限"
        "rename" -> null
        else -> listOf(product, nodeTitle, workspaceTitle).filter { it.isNotBlank() }.joinToString(" · ")
    }

    FloatingSheet(
        visible = visible,
        onDismiss = {
            if (activePage != "menu") onNavigate("menu") else onDismiss()
        },
        title = title,
        subtitle = subtitle,
        leading = if (activePage == "menu") {
            {
                if (isClaude) Clawd("front", unit = ClawdSize.Mark, rest = 7000)
                else AgentBrandIcon(session.agent, 18.dp)
            }
        } else null,
    ) {
        when (activePage) {
            "model" -> {
                var showHidden by remember(session.name) { mutableStateOf(false) }
                val allModels = agent?.modelsList.orEmpty()
                val visibleModels = allModels.filter { !it.hidden || it.id == session.model }
                val hiddenModels = allModels.filter { it.hidden && it.id != session.model }
                val activeModel = session.model.ifBlank { agent?.defaultModel.orEmpty() }

                RefreshModelsButton(refreshingModels, onRefreshModels)
                agent?.warning?.takeIf { it.isNotBlank() }?.let { Muted(it, Modifier.padding(12.dp)) }
                if (visibleModels.isNotEmpty()) {
                    SurfaceGroup {
                        visibleModels.forEachIndexed { i, m ->
                            if (i > 0) GroupDivider()
                            GroupRow(
                                title = m.title.ifBlank { m.id },
                                note = m.description.takeIf { it.isNotBlank() },
                                trailing = { TickMark(m.id == activeModel, tint = sheetAccent) },
                                onClick = { onSelectModel(m.id) },
                            )
                        }
                        if (hiddenModels.isNotEmpty()) {
                            GroupDivider()
                            GroupRow(
                                title = if (showHidden) "收起更多模型" else "更多 / 旧版模型 (${hiddenModels.size})",
                                chevron = !showHidden,
                                onClick = { showHidden = !showHidden },
                            )
                            if (showHidden) {
                                hiddenModels.forEach { m ->
                                    GroupDivider()
                                    GroupRow(
                                        title = m.title.ifBlank { m.id },
                                        note = m.description.takeIf { it.isNotBlank() },
                                        trailing = { TickMark(m.id == activeModel, tint = sheetAccent) },
                                        onClick = { onSelectModel(m.id) },
                                    )
                                }
                            }
                        }
                    }
                } else if (!refreshingModels) {
                    Muted("当前智能体未公布可选模型列表。", Modifier.padding(12.dp))
                }

                // Model & agent options (Effort segments, Fast/Thinking switches — just like ccd-android!)
                val opts = activeAgentOptions(agent, session)
                for (opt in opts) {
                    val cur = session.optionsMap[opt.id]?.takeIf { it.isNotBlank() } ?: opt.defaultValue
                    if (opt.choicesCount == 0) {
                        SectionHeading(opt.title.ifBlank { opt.id })
                        SurfaceGroup {
                            val checked = cur.equals("true", ignoreCase = true)
                            GroupRow(
                                title = opt.title.ifBlank { opt.id },
                                note = opt.description.takeIf { it.isNotBlank() },
                                trailing = { GroupSwitch(checked = checked, onCheckedChange = { onSetOption(opt.id, it.toString()) }, accent = sheetAccent) },
                                onClick = { onSetOption(opt.id, (!checked).toString()) },
                            )
                        }
                    } else if (opt.choicesCount <= 4) {
                        SectionHeading(opt.title.ifBlank { opt.id })
                        SegmentedPill(
                            options = opt.choicesList.map { it.id to it.title.ifBlank { it.id } },
                            selected = cur,
                            onSelect = { onSetOption(opt.id, it) },
                            modifier = Modifier.fillMaxWidth(),
                            height = 40.dp,
                        )
                    } else {
                        SectionHeading(opt.title.ifBlank { opt.id })
                        SurfaceGroup {
                            opt.choicesList.forEachIndexed { idx, ch ->
                                if (idx > 0) GroupDivider()
                                GroupRow(
                                    title = ch.title.ifBlank { ch.id },
                                    note = ch.description.takeIf { it.isNotBlank() },
                                    trailing = { TickMark(ch.id == cur, tint = sheetAccent) },
                                    onClick = { onSetOption(opt.id, ch.id) },
                                )
                            }
                        }
                    }
                }
            }

            "mode" -> {
                val modes = agent?.modesList.orEmpty()
                val activeMode = session.mode.ifBlank { agent?.defaultMode.orEmpty() }
                if (modes.isNotEmpty()) {
                    SurfaceGroup {
                        modes.forEachIndexed { i, m ->
                            if (i > 0) GroupDivider()
                            GroupRow(
                                title = m.title.ifBlank { m.id },
                                note = m.description.takeIf { it.isNotBlank() },
                                titleColor = modeLevelColor(m.level),
                                trailing = { TickMark(m.id == activeMode, tint = sheetAccent) },
                                onClick = { onSelectMode(m.id) },
                            )
                        }
                    }
                } else {
                    Muted("当前智能体未公布可选权限模式。", Modifier.padding(12.dp))
                }
            }

            "rename" -> {
                var draftTitle by remember(session.name, session.title) { mutableStateOf(session.title) }
                OutlinedTextField(
                    value = draftTitle,
                    onValueChange = { draftTitle = it },
                    label = { Text("会话名称") },
                    singleLine = true,
                    shape = ControlShape,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(
                    Modifier.fillMaxWidth().padding(top = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedButton(
                        onClick = { onNavigate("menu") },
                        shape = CircleShape,
                        modifier = Modifier.weight(1f),
                    ) { Text("取消") }
                    Button(
                        onClick = { onRename(draftTitle.trim()) },
                        enabled = draftTitle.isNotBlank(),
                        shape = CircleShape,
                        modifier = Modifier.weight(1f),
                    ) { Text("保存") }
                }
            }

            else -> {
                // Group 1: Model, Permission Mode, Plan toggle
                val modeObj = currentModeObj(agent, session)
                val activeOpts = activeAgentOptions(agent, session)
                val optSummary = activeOpts.mapNotNull { opt ->
                    val v = session.optionsMap[opt.id]?.takeIf { it.isNotBlank() } ?: opt.defaultValue
                    opt.choicesList.firstOrNull { it.id == v }?.let { it.title.ifBlank { it.id } }
                }.firstOrNull()
                val modelValue = listOfNotNull(currentModelTitle(agent, session), optSummary).joinToString(" · ")

                if (agent != null && !isDiscussionSession(session) &&
                    (agent.modelsCount > 0 || activeOpts.isNotEmpty() || agent.modesCount > 0 || agent.supportsPlan)
                ) {
                    SurfaceGroup {
                        if (agent.modelsCount > 0 || activeOpts.isNotEmpty()) {
                            GroupRow(
                                title = "模型与参数",
                                value = modelValue,
                                chevron = true,
                                leading = { Icon(Icons.Filled.Settings, null, Modifier.size(18.dp), tint = sheetAccent) },
                                onClick = { onNavigate("model") },
                            )
                            if (agent.modesCount > 0 || agent.supportsPlan) GroupDivider(50.dp)
                        }
                        if (agent.modesCount > 0) {
                            GroupRow(
                                title = "权限模式",
                                value = modeObj?.title ?: session.mode.ifBlank { "默认" },
                                titleColor = MaterialTheme.colorScheme.onSurface,
                                chevron = true,
                                leading = { Dot(modeLevelColor(modeObj?.level), 9.dp) },
                                onClick = { onNavigate("mode") },
                            )
                            if (agent.supportsPlan) GroupDivider(50.dp)
                        }
                        if (agent.supportsPlan) {
                            GroupRow(
                                title = "计划模式 (Plan)",
                                note = "先产出执行方案，经你批准后再改代码",
                                trailing = { GroupSwitch(checked = session.plan, onCheckedChange = onTogglePlan, accent = sheetAccent) },
                                onClick = { onTogglePlan(!session.plan) },
                            )
                        }
                    }
                }

                if (isDiscussionSession(session)) {
                    SectionHeading("讨论室控制")
                    SurfaceGroup {
                        GroupRow(
                            title = "立即总结 (/summarize)",
                            note = "跳过剩余轮次，由主席直接汇总共识与分歧",
                            leading = { AgentBrandIcon(DISCUSSION_AGENT_ID, 17.dp) },
                            onClick = { onSendSlash("/summarize") },
                        )
                    }
                }

                // Group 2: Claude Code ccd-android style quick menu!
                if (isClaude) {
                    SectionHeading("Claude Code 快捷菜单")
                    SurfaceGroup {
                        GroupRow(
                            title = "压缩上下文 (/compact)",
                            note = "总结历史对话以释放上下文窗口",
                            leading = { ClaudeSparkIcon(size = 17.dp) },
                            onClick = { onSendSlash("/compact") },
                        )
                        GroupDivider(50.dp)
                        GroupRow(
                            title = "清空上下文 (/clear)",
                            note = "在当前会话中重置上下文从头开始",
                            leading = { Icon(Icons.Filled.Refresh, null, Modifier.size(18.dp), tint = extra.clay) },
                            onClick = { onSendSlash("/clear") },
                        )
                    }
                }

                // Group 3: Workspace Tools & Session Lifecycle (exact ccd-android layout!)
                val openAppearance = LocalOpenAppearance.current
                SectionHeading("工作区与显示")
                SurfaceGroup {
                    GroupRow(
                        title = "项目知识",
                        note = "笔记、项目待办、计划与原生记忆规则",
                        value = knowledgeSummary,
                        leading = { Icon(Icons.Outlined.Description, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary) },
                        chevron = true,
                        onClick = onOpenKnowledge,
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "查看 Git Diff",
                        note = "查看未提交改动、文件差异与最近提交记录",
                        chevron = true,
                        onClick = onOpenDiff,
                    )
                    GroupDivider(16.dp)
                    GroupRow(
                        title = "浏览与预览文件",
                        note = "浏览工作区目录、搜索文件、预览代码 / Markdown / 图片",
                        chevron = true,
                        onClick = onOpenFiles,
                    )
                    GroupDivider(16.dp)
                    GroupRow(
                        title = "网页预览",
                        note = "将节点开发服务器转发到本机渲染并做网页批注",
                        chevron = true,
                        onClick = onOpenPreview,
                    )
                    GroupDivider(16.dp)
                    GroupRow(
                        title = "外观与系统颜色",
                        note = "自由调整背景底色、纯黑模式与系统强调色",
                        leading = { Dot(MaterialTheme.colorScheme.primary, 10.dp) },
                        chevron = true,
                        onClick = {
                            onDismiss()
                            openAppearance()
                        },
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "显示思考过程",
                        note = "展开或隐藏智能体的推理折叠块",
                        trailing = { GroupSwitch(checked = showThinking, onCheckedChange = { onToggleThinking() }, accent = sheetAccent) },
                        onClick = onToggleThinking,
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = if (session.titleGenerating) "正在生成标题…" else "AI 自动生成标题",
                        note = "仿照 T3code 根据当前对话内容重新总结简洁标题",
                        leading = {
                            if (session.titleGenerating) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 1.8.dp,
                                    color = MaterialTheme.colorScheme.primary,
                                )
                            } else {
                                Icon(Icons.Filled.Refresh, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary)
                            }
                        },
                        enabled = !session.titleGenerating,
                        onClick = onRegenerateTitle,
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "重命名会话",
                        leading = { Icon(Icons.Filled.Edit, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant) },
                        chevron = true,
                        onClick = { onNavigate("rename") },
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "上下文交接 (Handoff)",
                        note = "零额外 Token 切换至其它智能体或机器继续",
                        leading = { Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary) },
                        chevron = true,
                        onClick = onHandoff,
                    )
                    if (!isDiscussionSession(session)) {
                        GroupDivider(50.dp)
                        GroupRow(
                            title = "分叉当前会话 (Fork)",
                            note = "保留当前进度并派生一条独立分支",
                            leading = { Icon(Icons.Filled.Add, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant) },
                            onClick = onFork,
                        )
                    }
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "置顶会话",
                        leading = { Icon(Icons.Filled.Star, null, Modifier.size(18.dp), tint = if (session.pinned) extra.warning else MaterialTheme.colorScheme.onSurfaceVariant) },
                        trailing = { GroupSwitch(checked = session.pinned, onCheckedChange = onTogglePinned, accent = sheetAccent) },
                        onClick = { onTogglePinned(!session.pinned) },
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "归档会话",
                        note = "从首页列表隐藏，记录保留在节点上",
                        leading = { Icon(Icons.AutoMirrored.Filled.ArrowBack, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant) },
                        onClick = onArchive,
                    )
                    GroupDivider(50.dp)
                    GroupRow(
                        title = "删除会话",
                        titleColor = MaterialTheme.colorScheme.error,
                        leading = { Icon(Icons.Filled.Delete, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.error) },
                        onClick = onDelete,
                    )
                }
            }
        }
    }
}

/** Live pinned notes/plans strip above the Composer, omitting deleted resources. */
@Composable
private fun PinnedKnowledgeDock(
    pins: List<ResolvedPin>,
    onOpen: (ResolvedPin) -> Unit,
    onUnpin: (ResolvedPin) -> Unit,
) {
    val extra = LocalExtra.current
    LazyRow(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp, vertical = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        items(pins, key = { it.name }) { pin ->
            Row(
                Modifier
                    .widthIn(max = 220.dp)
                    .clip(CircleShape)
                    .background(extra.clay.copy(alpha = 0.14f))
                    .border(1.dp, extra.clay.copy(alpha = 0.30f), CircleShape)
                    .clickable { onOpen(pin) }
                    .padding(start = 10.dp, end = 6.dp, top = 5.dp, bottom = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                Icon(Icons.Outlined.PushPin, contentDescription = null, modifier = Modifier.size(13.dp), tint = extra.clayEmphasized)
                Text(
                    text = pin.title,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.labelSmall,
                    color = extra.clayEmphasized,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Icon(
                    Icons.Filled.Close,
                    contentDescription = "取消钉选",
                    modifier = Modifier
                        .size(14.dp)
                        .clip(CircleShape)
                        .clickable { onUnpin(pin) },
                    tint = extra.clayEmphasized,
                )
            }
        }
    }
}

/** Server-backed pending follow-up queue rendered above the Composer, synced across Web & Android. */
@Composable
private fun QueuedMessagesStrip(
    queued: List<QueuedMessage>,
    canSteer: Boolean = true,
    onSteer: (QueuedMessage) -> Unit,
    onDelete: (QueuedMessage) -> Unit,
) {
    Column(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        for (q in queued) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .raisedSurface(ControlShape, lift = 2.dp)
                    .padding(start = 12.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text("排队中", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary)
                Text(
                    q.text.ifBlank { "${q.attachmentsCount} 个附件" },
                    Modifier.weight(1f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.bodySmall,
                )
                TextButton(
                    onClick = { onSteer(q) },
                    enabled = canSteer,
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                ) {
                    Text("立即插话", style = MaterialTheme.typography.labelSmall)
                }
                IconButton(onClick = { onDelete(q) }, modifier = Modifier.size(28.dp)) {
                    Icon(Icons.Filled.Close, contentDescription = "移出队列", modifier = Modifier.size(15.dp))
                }
            }
        }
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
            if (s == null || s.hasArchiveTime() || s.sideSessionOf.isNotEmpty()) return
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
    val extra = LocalExtra.current
    LazyRow(
        Modifier.fillMaxWidth().padding(bottom = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items(tabs, key = { "${it.nodeId}/${it.session.name}" }) { tab ->
            val selected = tab.nodeId == nodeId && tab.session.name == session.name
            val prefix = tab.tag?.let { "$it · " } ?: ""
            PillChip(
                label = "$prefix${tab.session.title}",
                onClick = { onSelect(tab.nodeId, tab.session.name) },
                leading = { AgentBrandIcon(tab.session.agent, 15.dp) },
                textColor = if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface,
                containerColor = if (selected) MaterialTheme.colorScheme.primaryContainer else extra.raised,
                borderColor = if (selected) MaterialTheme.colorScheme.primary.copy(alpha = 0.35f) else extra.ring,
                modifier = Modifier.widthIn(max = 176.dp),
            )
        }
    }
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
                        leadingIcon = { AgentBrandIcon(a.id, 16.dp) },
                        label = { Text(agentProductName(a.id, a.title)) },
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
                OutlinedButton(onClick = onDismiss, shape = CircleShape) { Text("取消") }
                Spacer(Modifier.size(8.dp))
                Button(
                    enabled = chosenAgent != null && targetWorkspace.isNotBlank() && !submitting,
                    shape = CircleShape,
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

private data class PendingEditConfirm(
    val edit: EditDraft,
    val text: String,
    val attachments: List<String>,
    val preview: PreviewEditResponse,
)

private fun needsEditConfirm(preview: PreviewEditResponse, withdraw: Boolean): Boolean {
    val hasFiles = preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_AVAILABLE &&
        preview.filesCount > 0
    val filesUnavailable = preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_TOO_LARGE ||
        preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_UNAVAILABLE
    return withdraw ||
        hasFiles ||
        filesUnavailable ||
        preview.droppedTurns > 1 ||
        preview.running ||
        preview.truncation == ConversationTruncation.CONVERSATION_TRUNCATION_REBUILD ||
        preview.queuedMessages > 0
}

@Composable
private fun EditConfirmDialog(
    pending: PendingEditConfirm,
    agentName: String,
    onDismiss: () -> Unit,
    onConfirm: (restoreFiles: Boolean) -> Unit,
) {
    val preview = pending.preview
    val withdraw = pending.text.isEmpty() && pending.attachments.isEmpty()
    val hasFiles = preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_AVAILABLE &&
        preview.filesCount > 0
    val filesUnavailable = preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_TOO_LARGE ||
        preview.filesAvailability == CheckpointAvailability.CHECKPOINT_AVAILABILITY_UNAVAILABLE
    val laterTurns = preview.droppedTurns - 1
    val keptTurns = pending.edit.turnIndex - 1
    val extra = LocalExtra.current

    val notices = buildList {
        if (preview.running) add("会先停止当前这一轮")
        if (laterTurns > 0) add("将清掉之后的 $laterTurns 轮对话")
        if (preview.queuedMessages > 0) add("排队中的 ${preview.queuedMessages} 条消息也会清掉")
        if (preview.truncation == ConversationTruncation.CONVERSATION_TRUNCATION_REBUILD) {
            add("$agentName 不支持原生截断，会开新会话并用前 $keptTurns 轮记录重建上下文")
        }
        if (filesUnavailable) add(preview.filesUnavailableReason)
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Text(if (withdraw) "撤回这条消息？" else "编辑第 ${pending.edit.turnIndex} 轮消息？")
        },
        text = if (notices.isNotEmpty() || hasFiles) {
            {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    for (line in notices) {
                        Text(line, style = MaterialTheme.typography.bodyMedium)
                    }
                    if (hasFiles) {
                        Text(
                            "将回退以下 ${preview.filesCount} 个文件：",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Column(
                            Modifier
                                .fillMaxWidth()
                                .heightIn(max = 180.dp)
                                .verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            for (f in preview.filesList) {
                                Row(
                                    Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Text(
                                        f.path,
                                        Modifier.weight(1f),
                                        style = Mono,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    if (f.binary) {
                                        Text("二进制", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    } else {
                                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                            if (f.added > 0) Text("+${f.added}", style = MaterialTheme.typography.labelSmall, color = extra.success)
                                            if (f.removed > 0) Text("-${f.removed}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.error)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        } else null,
        confirmButton = {
            when {
                hasFiles -> Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    TextButton(onClick = { onConfirm(false) }) { Text("不回退文件") }
                    Button(onClick = { onConfirm(true) }) { Text("回退文件") }
                }
                filesUnavailable -> Button(onClick = { onConfirm(false) }) { Text("仅截断对话") }
                withdraw -> Button(onClick = { onConfirm(false) }) { Text("撤回") }
                else -> Button(onClick = { onConfirm(false) }) { Text("确定") }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        },
    )
}

/**
 * Floating elevated message composer matching ccd-android's tactile card styling,
 * supporting attachments, `/` slash commands & skills, server-side queue, long-press steering,
 * and message edit/withdraw mode.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Composer(
    placeholder: String,
    running: Boolean,
    onSend: suspend (text: String, attachments: List<String>) -> Boolean,
    onStop: () -> Unit,
    onSteer: (suspend (text: String, attachments: List<String>) -> Boolean)? = null,
    allowQueueWhileRunning: Boolean = false,
    extraHasContent: Boolean = false,
    text: String? = null,
    onTextChange: ((String) -> Unit)? = null,
    attachments: List<DraftAttachment>? = null,
    onUpdateAttachments: (((List<DraftAttachment>) -> List<DraftAttachment>) -> Unit)? = null,
    editingTurn: Int? = null,
    onCancelEdit: (() -> Unit)? = null,
    stopping: Boolean = false,
    submitting: Boolean = false,
    focusTrigger: Int = 0,
    commands: List<SlashMenuItem> = emptyList(),
    mentionParticipants: List<DiscussionParticipant> = emptyList(),
    discussionMode: DiscussionMode? = null,
    enabled: Boolean = true,
    accentColor: Color = MaterialTheme.colorScheme.primary,
    onTypingActivity: ((focused: Boolean, typed: Boolean) -> Unit)? = null,
    hub: Hub? = null,
    nodeId: String? = null,
    options: @Composable () -> Unit,
) {
    var ownText by rememberSaveable { mutableStateOf("") }
    val currentText = text ?: ownText
    val setText: (String) -> Unit = { next ->
        if (onTextChange != null) onTextChange(next) else ownText = next
    }
    var ownAttachments by remember(nodeId) { mutableStateOf<List<DraftAttachment>>(emptyList()) }
    val drafts = attachments ?: ownAttachments
    val updateAttachments: ((List<DraftAttachment>) -> List<DraftAttachment>) -> Unit = { f ->
        if (onUpdateAttachments != null) onUpdateAttachments(f) else ownAttachments = f(ownAttachments)
    }
    var sending by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    val haptic = LocalHapticFeedback.current
    val extra = LocalExtra.current
    val focus = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current
    var hadFocus by remember { mutableStateOf(false) }

    LaunchedEffect(focusTrigger) {
        if (focusTrigger > 0) {
            focus.requestFocus()
            keyboard?.show()
        }
    }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val targetHub = hub ?: return@rememberLauncherForActivityResult
        val targetNode = nodeId ?: return@rememberLauncherForActivityResult
        for (uri in uris) {
            val key = newDraftAttachmentKey()
            val (name, size) = queryFileMeta(context.contentResolver, uri)
            val mime = context.contentResolver.getType(uri)
            updateAttachments { it + DraftAttachment(key = key, name = name, mimeType = mime.orEmpty(), size = size) }
            scope.launch {
                try {
                    val bytes = withContext(Dispatchers.IO) { readUriBytes(context.contentResolver, uri) }
                    val uploaded = targetHub.uploadAttachment(targetNode, name, mime, bytes)
                    val preview = if (uploaded.mimeType.startsWith("image/")) {
                        withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, 256) }
                    } else {
                        null
                    }
                    updateAttachments { list ->
                        list.map {
                            if (it.key == key) {
                                it.copy(
                                    name = uploaded.name,
                                    mimeType = uploaded.mimeType,
                                    size = uploaded.size,
                                    uploaded = uploaded,
                                    preview = preview,
                                )
                            } else it
                        }
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    updateAttachments { list -> list.filterNot { it.key == key } }
                    snackbar.showSnackbar("上传 $name 失败：${reason(e)}")
                }
            }
        }
    }

    val isEditing = editingTurn != null
    val uploading = drafts.any { it.uploaded == null }
    val readyIds = drafts.mapNotNull { it.uploaded?.id }
    val hasOwnContent = currentText.isNotBlank() || readyIds.isNotEmpty()
    val hasContent = hasOwnContent || (!isEditing && extraHasContent)
    val isWithdraw = isEditing && !hasOwnContent
    val busy = sending || submitting
    val canSubmit = enabled && !busy && !uploading && (isEditing || hasContent)

    val slashQuery = slashQueryOf(currentText)
    val matchedCommands = remember(slashQuery, commands) {
        if (slashQuery == null) emptyList()
        else commands.filter {
            slashQuery.isEmpty() ||
                it.name.contains(slashQuery, ignoreCase = true) ||
                it.description.contains(slashQuery, ignoreCase = true)
        }.take(8)
    }

    val mentionQuery = if (mentionParticipants.isNotEmpty() && matchedCommands.isEmpty()) mentionQueryOf(currentText) else null
    val matchedMentions = remember(mentionQuery, mentionParticipants) {
        if (mentionQuery == null) emptyList()
        else mentionParticipants.filter { p ->
            mentionQuery.isEmpty() ||
                p.name.contains(mentionQuery, ignoreCase = true) ||
                p.id.contains(mentionQuery, ignoreCase = true) ||
                p.role.contains(mentionQuery, ignoreCase = true)
        }.take(8)
    }

    fun dispatch(action: suspend (String, List<String>) -> Boolean) {
        if (!canSubmit) return
        val trimmed = currentText.trim()
        val ids = readyIds.toList()
        val editingAtDispatch = isEditing
        sending = true
        scope.launch {
            val ok = try {
                action(trimmed, ids)
            } finally {
                sending = false
            }
            if (ok && !editingAtDispatch) {
                setText("")
                updateAttachments { emptyList() }
            }
        }
    }

    Column(Modifier.fillMaxWidth().navigationBarsPadding()) {
        if (matchedCommands.isNotEmpty()) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 4.dp)
                    .raisedSurface(CardShape, lift = 8.dp)
                    .heightIn(max = 220.dp)
                    .verticalScroll(rememberScrollState()),
            ) {
                matchedCommands.forEachIndexed { idx, cmd ->
                    if (idx > 0) GroupDivider(14.dp)
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clickable { setText("/${cmd.name} ") }
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                    ) {
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text("/${cmd.name}", style = Mono, fontWeight = FontWeight.SemiBold, color = accentColor)
                            if (cmd.argumentHint.isNotBlank()) {
                                Text(cmd.argumentHint, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                        if (cmd.description.isNotBlank()) {
                            Text(
                                cmd.description,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }

        if (matchedMentions.isNotEmpty()) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 4.dp)
                    .raisedSurface(CardShape, lift = 8.dp)
                    .heightIn(max = 220.dp)
                    .verticalScroll(rememberScrollState()),
            ) {
                matchedMentions.forEachIndexed { idx, p ->
                    if (idx > 0) GroupDivider(14.dp)
                    val displayName = p.name.ifBlank { p.id }
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clickable { setText(applyMentionCompletion(currentText, displayName)) }
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        AgentBrandIcon(p.agent, 18.dp)
                        Text(
                            "@$displayName",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = accentColor,
                            modifier = Modifier.weight(1f),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            discussionMode?.let { discussionRoleLabel(it, p.role) }.orEmpty(),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }

        // Elevated floating composer card
        Column(
            Modifier
                .fillMaxWidth()
                .padding(start = 12.dp, end = 12.dp, top = 2.dp, bottom = 10.dp)
                .raisedSurface(LargeShape, lift = 12.dp),
        ) {
            if (editingTurn != null) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(start = 16.dp, end = 8.dp, top = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(14.dp), tint = accentColor)
                        Text(
                            "正在编辑第 ${editingTurn} 轮的消息",
                            style = MaterialTheme.typography.labelMedium,
                            color = accentColor,
                        )
                    }
                    TextButton(
                        onClick = { onCancelEdit?.invoke() },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    ) {
                        Text("取消", style = MaterialTheme.typography.labelMedium)
                    }
                }
            }

            if (drafts.isNotEmpty()) {
                LazyRow(
                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = if (isEditing) 6.dp else 12.dp, bottom = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(drafts, key = { it.key }) { draft ->
                        DraftAttachmentChip(draft, hub, nodeId) {
                            updateAttachments { list -> list.filterNot { it.key == draft.key } }
                        }
                    }
                }
            }

            Box(
                Modifier
                    .fillMaxWidth()
                    .pointerInput(enabled) {
                        if (enabled) detectTapGestures { focus.requestFocus(); keyboard?.show() }
                    }
                    .padding(start = 16.dp, end = 16.dp, top = if (isEditing && drafts.isEmpty()) 6.dp else 14.dp, bottom = 8.dp),
                contentAlignment = Alignment.CenterStart,
            ) {
                BasicTextField(
                    value = currentText,
                    onValueChange = {
                        setText(it)
                        onTypingActivity?.invoke(true, true)
                    },
                    enabled = enabled,
                    maxLines = 6,
                    textStyle = MaterialTheme.typography.bodyLarge.copy(color = MaterialTheme.colorScheme.onSurface),
                    cursorBrush = SolidColor(accentColor),
                    modifier = Modifier
                        .fillMaxWidth()
                        .focusRequester(focus)
                        .onFocusChanged { f ->
                            if (f.isFocused && !hadFocus) onTypingActivity?.invoke(true, false)
                            else if (!f.isFocused && hadFocus) onTypingActivity?.invoke(false, false)
                            hadFocus = f.isFocused
                        },
                    decorationBox = { inner ->
                        Box {
                            if (currentText.isEmpty()) {
                                Text(
                                    placeholder,
                                    style = MaterialTheme.typography.bodyLarge,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.68f),
                                )
                            }
                            inner()
                        }
                    },
                )
            }

            if (running && stopping && !isEditing) {
                Text(
                    "正在停止… 再按一次强制结束",
                    Modifier.padding(horizontal = 16.dp).padding(bottom = 4.dp),
                    style = MaterialTheme.typography.labelSmall,
                    color = extra.warning,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            } else if (!isEditing && running && allowQueueWhileRunning && currentText.isNotBlank() && !currentText.startsWith("/")) {
                Text(
                    "发送将自动排队 · 长按发送按钮立即插话",
                    Modifier.padding(horizontal = 16.dp).padding(bottom = 4.dp),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }

            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(start = 8.dp, end = 8.dp, bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                if (hub != null && nodeId != null) {
                    RoundIconBtn(
                        icon = Icons.Filled.Add,
                        contentDescription = "添加图片或文件",
                        onClick = { picker.launch(arrayOf("*/*")) },
                        size = 36.dp,
                        iconSize = 18.dp,
                        flat = true,
                        enabled = enabled,
                    )
                }
                Row(
                    Modifier
                        .weight(1f)
                        .horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) { options() }

                val showStop = !isEditing && running && (!allowQueueWhileRunning || !hasContent)
                val buttonMode = when {
                    showStop -> 0
                    isWithdraw -> 1
                    else -> 2
                }
                AnimatedContent(
                    targetState = buttonMode,
                    transitionSpec = {
                        (fadeIn(tween(120)) + scaleIn(tween(150, easing = EaseSnap), initialScale = 0.7f)) togetherWith fadeOut(tween(80))
                    },
                    label = "composerKey",
                ) { mode ->
                    val src = remember { MutableInteractionSource() }
                    when (mode) {
                        0 -> Box(
                            Modifier
                                .size(38.dp)
                                .pressFeel(src, HapticFeedbackType.LongPress, 0.9f)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.onSurface)
                                .semantics {
                                    contentDescription = if (stopping) "正在停止… 再按一次强制结束" else "停止"
                                    role = Role.Button
                                }
                                .clickable(interactionSource = src, indication = null, onClick = onStop),
                            contentAlignment = Alignment.Center,
                        ) {
                            Box(
                                Modifier
                                    .size(12.dp)
                                    .clip(RoundedCornerShape(3.dp))
                                    .background(MaterialTheme.colorScheme.surface),
                            )
                        }
                        1 -> {
                            val bg = if (canSubmit) MaterialTheme.colorScheme.error else extra.chip
                            val fg = if (canSubmit) MaterialTheme.colorScheme.onError else MaterialTheme.colorScheme.onSurfaceVariant
                            Box(
                                Modifier
                                    .height(38.dp)
                                    .pressFeel(src, if (canSubmit) HapticFeedbackType.TextHandleMove else null, 0.92f)
                                    .clip(CircleShape)
                                    .background(bg)
                                    .semantics {
                                        contentDescription = "撤回"
                                        role = Role.Button
                                    }
                                    .clickable(interactionSource = src, indication = null, enabled = canSubmit) { dispatch(onSend) }
                                    .padding(horizontal = 14.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("撤回", style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, color = fg)
                            }
                        }
                        else -> {
                            val bg = if (canSubmit) accentColor else extra.chip
                            val fg = if (canSubmit) contrastForeground(accentColor) else MaterialTheme.colorScheme.onSurfaceVariant
                            Box(
                                Modifier
                                    .size(38.dp)
                                    .pressFeel(src, if (canSubmit) HapticFeedbackType.TextHandleMove else null, 0.9f)
                                    .clip(CircleShape)
                                    .background(bg)
                                    .semantics {
                                        contentDescription = when {
                                            isEditing -> "发送修改"
                                            running && allowQueueWhileRunning -> "排队发送（长按立即插话）"
                                            else -> "发送"
                                        }
                                        role = Role.Button
                                    }
                                    .combinedClickable(
                                        interactionSource = src,
                                        indication = null,
                                        enabled = canSubmit,
                                        onClick = { dispatch(onSend) },
                                        onLongClick = if (!isEditing && running && allowQueueWhileRunning && onSteer != null) {
                                            {
                                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                                dispatch(onSteer)
                                            }
                                        } else null,
                                    ),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.AutoMirrored.Filled.Send, contentDescription = null, tint = fg, modifier = Modifier.size(17.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DraftAttachmentChip(
    draft: DraftAttachment,
    hub: Hub?,
    nodeId: String?,
    onRemove: () -> Unit,
) {
    val shape = ControlShape
    val extra = LocalExtra.current
    val uploaded = draft.uploaded
    var remotePreview by remember(nodeId, uploaded?.id) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(hub, nodeId, uploaded?.id, draft.preview) {
        if (draft.preview == null && hub != null && nodeId != null && uploaded != null && uploaded.mimeType.startsWith("image/")) {
            remotePreview = runCatching {
                val bytes = hub.fetchAttachmentBytes(nodeId, uploaded.id)
                withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, 256) }
            }.getOrNull()
        }
    }
    val thumb = draft.preview ?: remotePreview
    Row(
        Modifier
            .widthIn(max = 220.dp)
            .clip(shape)
            .border(1.dp, extra.rule, shape)
            .background(extra.chip)
            .padding(start = 6.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        when {
            thumb != null -> Image(
                bitmap = thumb,
                contentDescription = draft.name,
                contentScale = ContentScale.Crop,
                modifier = Modifier.size(32.dp).clip(RoundedCornerShape(8.dp)),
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

/**
 * Pending web annotation cards docked above the Composer. Each card can have its
 * cropped screenshot removed or be deleted individually before sending.
 */
@Composable
private fun WebAnnotationDock(
    annotations: List<WebAnnotation>,
    onRemove: (String) -> Unit,
    onRemoveScreenshot: (String) -> Unit,
    onClear: () -> Unit,
) {
    val extra = LocalExtra.current
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                "网页批注 (${annotations.size})",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (annotations.size > 1) {
                Text(
                    "清空批注",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(onClick = onClear)
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }
        }
        LazyRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            contentPadding = PaddingValues(horizontal = 2.dp),
        ) {
            items(annotations.size, key = { annotations[it].id }) { idx ->
                val ann = annotations[idx]
                val title = ann.element?.let { el ->
                    "<${el.tag}>${if (el.text.isNotEmpty()) " \"${el.text}\"" else ""}"
                } ?: "框选区域 ${ann.bounds.width.roundToInt()}×${ann.bounds.height.roundToInt()}"
                val detail = ann.element?.let { el ->
                    el.source.ifEmpty { el.selector }
                } ?: if (ann.ancestorSelector.isNotEmpty() &&
                    !ann.ancestorSelector.equals("body", ignoreCase = true) &&
                    !ann.ancestorSelector.equals("html", ignoreCase = true)
                ) {
                    ann.ancestorSelector
                } else {
                    "${ann.items.size} 个元素"
                }
                val hasShot = ann.includeScreenshot && ann.attachment != null

                Row(
                    Modifier
                        .widthIn(min = 180.dp, max = 280.dp)
                        .raisedSurface(ControlShape, lift = 2.dp)
                        .padding(start = 8.dp, end = 4.dp, top = 6.dp, bottom = 6.dp),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (hasShot && ann.thumbnail != null) {
                        Box(
                            Modifier
                                .size(44.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .border(1.dp, extra.rule, RoundedCornerShape(8.dp)),
                        ) {
                            Image(
                                bitmap = ann.thumbnail,
                                contentDescription = "批注 #${idx + 1} 截图",
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize(),
                            )
                            Box(
                                Modifier
                                    .align(Alignment.TopEnd)
                                    .padding(2.dp)
                                    .size(16.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.surface.copy(alpha = 0.9f))
                                    .clickable { onRemoveScreenshot(ann.id) },
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    Icons.Outlined.HideImage,
                                    contentDescription = "移除批注 #${idx + 1} 的截图",
                                    modifier = Modifier.size(10.dp),
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Box(
                                Modifier
                                    .size(16.dp)
                                    .clip(CircleShape)
                                    .background(MaterialTheme.colorScheme.primaryContainer),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    "${idx + 1}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.primary,
                                    fontWeight = FontWeight.SemiBold,
                                )
                            }
                            Icon(
                                Icons.Outlined.MyLocation,
                                contentDescription = null,
                                modifier = Modifier.size(12.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                title,
                                style = MaterialTheme.typography.bodySmall,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (detail.isNotEmpty()) {
                            Text(
                                detail,
                                style = Mono,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (ann.comment.isNotBlank()) {
                            Text(
                                ann.comment,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.88f),
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (hasShot && ann.thumbnail == null) {
                            Text(
                                "去掉截图",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.clickable { onRemoveScreenshot(ann.id) },
                            )
                        }
                    }
                    Icon(
                        Icons.Filled.Close,
                        contentDescription = "删除网页批注 #${idx + 1}",
                        modifier = Modifier
                            .size(20.dp)
                            .clickable { onRemove(ann.id) }
                            .padding(2.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

/** Quick picker sheet opened from the session screen to jump into a node dev server preview. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun PreviewPickerSheet(
    hub: Hub,
    nodeId: String,
    node: trizano.hub.v1.Node,
    online: Boolean,
    currentWorkspace: String,
    workspaces: Map<String, Workspace>,
    onDismiss: () -> Unit,
    onOpenPort: (port: Int, title: String) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val lifecycleOwner = LocalLifecycleOwner.current
    var ports by remember(nodeId) { mutableStateOf<List<ListeningPort>>(emptyList()) }
    var loading by remember(nodeId) { mutableStateOf(true) }
    var error by remember(nodeId) { mutableStateOf<String?>(null) }
    var manualPort by remember { mutableStateOf("") }

    LaunchedEffect(nodeId, online, lifecycleOwner) {
        if (!online) {
            ports = emptyList()
            loading = false
            error = "节点离线"
            return@LaunchedEffect
        }
        lifecycleOwner.repeatOnLifecycle(Lifecycle.State.STARTED) {
            loading = true
            error = null
            try {
                val stream = hub.node(nodeId).ports.watchPorts()
                stream.sendAndClose(watchPortsRequest {}).getOrThrow()
                stream.responseChannel().consumeEach { res ->
                    ports = res.portsList
                    loading = false
                    error = null
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                loading = false
                error = reason(e, node)
            }
        }
    }

    val sorted = remember(ports, currentWorkspace) { sortListeningPorts(ports, currentWorkspace) }
    val parsedPort = manualPort.trim().toIntOrNull()?.takeIf { it in 1..65535 }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .imePadding()
                .padding(horizontal = 18.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("网页预览", style = MaterialTheme.typography.titleMedium)

            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = manualPort,
                    onValueChange = { s -> manualPort = s.filter { it.isDigit() }.take(5) },
                    placeholder = { Text("输入端口号，如 5173") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    shape = ControlShape,
                    modifier = Modifier.weight(1f),
                )
                Button(
                    enabled = parsedPort != null,
                    shape = CircleShape,
                    onClick = { parsedPort?.let { onOpenPort(it, ":$it") } },
                ) { Text("打开") }
            }

            when {
                error != null -> Text(error!!, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
                loading -> Row(
                    Modifier.fillMaxWidth().padding(vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 1.6.dp)
                    Muted("正在扫描开发服务器…")
                }
                sorted.isEmpty() -> Muted("当前节点没有检测到正在监听的开发服务器，可直接输入端口号打开。", Modifier.padding(vertical = 8.dp))
                else -> SurfaceGroup {
                    sorted.forEachIndexed { idx, p ->
                        if (idx > 0) GroupDivider(12.dp)
                        val showPort = p.name != ":${p.port}"
                        val secondary = portSecondaryLabel(p, workspaces)
                        val note = listOfNotNull(
                            p.process.takeIf { it.isNotBlank() } ?: "PID ${p.pid}",
                            secondary.takeIf { it.isNotEmpty() },
                        ).joinToString(" · ")
                        GroupRow(
                            title = if (showPort) "${p.name} :${p.port}" else p.name,
                            note = note,
                            leading = { Icon(Icons.Outlined.Language, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary) },
                            chevron = true,
                            onClick = { onOpenPort(p.port, p.name) },
                        )
                    }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

/** A clean pill dropdown chip that picks one of an agent's models or modes. */
@Composable
fun OptionPicker(value: String, options: List<Pair<String, String>>, label: String, onChange: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val selectedTitle = options.firstOrNull { it.first == value }?.second ?: value.ifBlank { "默认$label" }
    Box {
        PillChip(
            label = selectedTitle,
            onClick = { open = true },
            leading = null,
            modifier = Modifier.widthIn(max = 180.dp),
        )
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            for ((id, title) in options) {
                DropdownMenuItem(
                    text = { Text(title) },
                    trailingIcon = { if (id == value) TickMark(true) },
                    onClick = {
                        open = false
                        if (id != value) onChange(id)
                    },
                )
            }
        }
    }
}
