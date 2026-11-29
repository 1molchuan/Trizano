package top.onemolchuan.code.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import molchuan.hub.v1.Device
import molchuan.hub.v1.DeviceKind
import molchuan.hub.v1.NodeState
import molchuan.hub.v1.listDevicesRequest
import molchuan.hub.v1.revokeDeviceRequest
import molchuan.node.v1.NativeSession
import molchuan.node.v1.Skill
import molchuan.node.v1.createSessionRequest
import molchuan.node.v1.discoverNativeSessionsRequest
import molchuan.node.v1.importNativeSessionRequest
import molchuan.node.v1.listSkillsRequest
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.auth.Standing
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.Store

/** Picks a machine, a workspace and an agent, and starts a session with a first message (or imports a native CLI session). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NewSessionScreen(store: Store, hub: Hub, state: AppState, route: Route.NewSession, nav: Nav) {
    val online = state.nodes.filterValues { it.node.state == NodeState.NODE_STATE_ONLINE }
    var nodeId by rememberSaveable { mutableStateOf(route.nodeId ?: online.keys.firstOrNull()) }
    val node = nodeId?.let { state.nodes[it] }
    var workspace by rememberSaveable { mutableStateOf(route.workspace) }
    val workspaces = node?.workspaces?.values?.sortedBy { it.createTime.seconds }.orEmpty()
    val chosenWorkspace = workspace?.takeIf { w -> workspaces.any { it.name == w } } ?: workspaces.firstOrNull()?.name
    val chosenWorkspaceObj = workspaces.firstOrNull { it.name == chosenWorkspace }
    val agents = node?.agents.orEmpty()
    var agentId by rememberSaveable { mutableStateOf<String?>(null) }
    val agent = agents.firstOrNull { it.id == agentId } ?: agents.firstOrNull { it.unavailableReason.isEmpty() }
    var model by rememberSaveable { mutableStateOf("") }
    var mode by rememberSaveable { mutableStateOf("") }
    var showImport by remember { mutableStateOf(false) }
    var skills by remember(nodeId, chosenWorkspace) { mutableStateOf<List<Skill>>(emptyList()) }
    val snackbar = LocalSnackbar.current

    LaunchedEffect(nodeId, chosenWorkspace) {
        val nid = nodeId
        val ws = chosenWorkspace
        if (nid == null || ws == null) {
            skills = emptyList()
            return@LaunchedEffect
        }
        skills = runCatching {
            hub.node(nid).sessions.listSkills(listSkillsRequest { this.workspace = ws }).getOrThrow().skillsList
        }.getOrDefault(emptyList())
    }

    val slashMenuItems = remember(agent?.commandsList, skills) {
        mergeSlashMenuItems(emptyList(), agent?.commandsList.orEmpty(), skills)
    }

    Scaffold(
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = nav::back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") } },
                title = { Text("新会话") },
                actions = {
                    if (nodeId != null && chosenWorkspace != null) {
                        TextButton(onClick = { showImport = true }) {
                            Text("导入本机会话")
                        }
                    }
                },
            )
        },
    ) { insets ->
        Column(Modifier.fillMaxSize().padding(insets).imePadding()) {
            LazyColumn(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                item { Label("机器") }
                item {
                    FlowRow(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for ((id, data) in online) FilterChip(selected = id == nodeId, onClick = { nodeId = id; workspace = null; agentId = null }, label = { Text(data.node.title) })
                    }
                }
                item { Label("工作区") }
                items(workspaces, key = { it.name }) { ws ->
                    Row(
                        Modifier.fillMaxWidth().clickable { workspace = ws.name }.padding(horizontal = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        RadioButton(selected = ws.name == chosenWorkspace, onClick = { workspace = ws.name })
                        Column {
                            Text(ws.title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
                            Muted(ws.path)
                        }
                    }
                }
                if (node != null && workspaces.isEmpty()) item { Muted("这台机器还没有工作区，在网页面板里添加一个目录。", Modifier.padding(horizontal = 16.dp)) }
                item { Label("智能体") }
                item {
                    FlowRow(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (a in agents) {
                            FilterChip(
                                selected = a.id == agent?.id,
                                onClick = { agentId = a.id; model = ""; mode = "" },
                                enabled = a.unavailableReason.isEmpty(),
                                leadingIcon = { AgentGlyph(a.id) },
                                label = { Text(a.title) },
                            )
                        }
                    }
                }
            }
            Composer(
                placeholder = "要做什么？（输入 / 调用命令或 Skill）",
                running = false,
                commands = slashMenuItems,
                enabled = agent != null && chosenWorkspace != null,
                hub = hub,
                nodeId = nodeId,
                onSend = { text, attachments ->
                    try {
                        val targetNode = nodeId!!
                        val created = hub.node(targetNode).sessions.createSession(createSessionRequest {
                            this.workspace = chosenWorkspace!!
                            this.agent = agent!!.id
                            this.model = model
                            this.mode = mode
                            this.text = text
                            this.attachments += attachments
                        }).getOrThrow().session
                        store.putSession(targetNode, created)
                        nav.replace(Route.Session(targetNode, created.name))
                        true
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        snackbar.showSnackbar("无法开始会话：${reason(e)}")
                        false
                    }
                },
                onStop = {},
            ) {
                if (agent != null) {
                    if (agent.modelsCount > 0) OptionPicker(model.ifBlank { agent.defaultModel }, agent.modelsList.map { it.id to it.title }, "模型") { model = it }
                    if (agent.modesCount > 0) OptionPicker(mode.ifBlank { agent.defaultMode }, agent.modesList.map { it.id to it.title }, "模式") { mode = it }
                }
            }
        }
    }

    if (showImport && nodeId != null && chosenWorkspace != null) {
        ImportNativeBottomSheet(
            store = store,
            hub = hub,
            nodeId = nodeId!!,
            workspaceName = chosenWorkspace,
            workspaceTitle = chosenWorkspaceObj?.title ?: chosenWorkspace,
            onDismiss = { showImport = false },
            onImported = { sessionName ->
                showImport = false
                nav.replace(Route.Session(nodeId!!, sessionName))
            },
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ImportNativeBottomSheet(
    store: Store,
    hub: Hub,
    nodeId: String,
    workspaceName: String,
    workspaceTitle: String,
    onDismiss: () -> Unit,
    onImported: (sessionName: String) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val attempt = rememberAttempt()
    var list by remember { mutableStateOf<List<NativeSession>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var busyKey by remember { mutableStateOf<String?>(null) }

    fun scan() {
        loading = true
        attempt("扫描本机 CLI 会话失败") {
            try {
                list = hub.node(nodeId).sessions.discoverNativeSessions(
                    discoverNativeSessionsRequest { workspace = workspaceName },
                ).getOrThrow().sessionsList
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(nodeId, workspaceName) { scan() }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween, modifier = Modifier.fillMaxWidth()) {
                Column(Modifier.weight(1f)) {
                    Text("发现并导入本机 CLI 会话", style = MaterialTheme.typography.titleMedium)
                    Muted("只读扫描工作区「$workspaceTitle」的 Claude / Codex 会话记录")
                }
                IconButton(onClick = ::scan, enabled = !loading) {
                    Icon(Icons.Filled.Refresh, contentDescription = "重新扫描")
                }
            }

            if (loading && list.isEmpty()) {
                Box(Modifier.fillMaxWidth().height(120.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(24.dp))
                }
            } else if (list.isEmpty()) {
                Muted("未在该工作区发现 Claude Code 或 Codex 的原生 CLI 会话记录。", Modifier.padding(vertical = 24.dp))
            } else {
                LazyColumn(
                    Modifier.fillMaxWidth().height(360.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(list, key = { "${it.agent}:${it.nativeId}" }) { ns ->
                        val key = "${ns.agent}:${ns.nativeId}"
                        val busy = busyKey == key
                        val shape = RoundedCornerShape(12.dp)
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(shape)
                                .border(1.dp, MaterialTheme.colorScheme.outlineVariant, shape)
                                .background(MaterialTheme.colorScheme.surfaceContainer)
                                .padding(12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            AgentGlyph(ns.agent)
                            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(
                                    ns.title.ifBlank { ns.nativeId },
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    style = MaterialTheme.typography.bodyMedium,
                                    fontWeight = FontWeight.Medium,
                                )
                                val meta = buildList {
                                    add(if (ns.agent == "claude") "Claude Code" else "Codex")
                                    add("${ns.turnCount} 轮")
                                    if (ns.sizeBytes > 0) add(formatBytes(ns.sizeBytes))
                                    if (ns.activeWrite) add("正在写入")
                                    if (ns.alreadyImported) add("已导入")
                                }.joinToString(" · ")
                                Muted(meta)
                            }
                            Button(
                                enabled = !busy,
                                onClick = {
                                    busyKey = key
                                    attempt(if (ns.alreadyImported) "同步失败" else "导入失败") {
                                        try {
                                            val res = hub.node(nodeId).sessions.importNativeSession(
                                                importNativeSessionRequest {
                                                    workspace = workspaceName
                                                    agent = ns.agent
                                                    nativeId = ns.nativeId
                                                    refresh = ns.alreadyImported
                                                },
                                            ).getOrThrow()
                                            store.putSession(nodeId, res.session)
                                            onImported(res.session.name)
                                        } finally {
                                            busyKey = null
                                        }
                                    }
                                },
                            ) {
                                Text(if (busy) "…" else if (ns.alreadyImported) "同步打开" else "导入")
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun Label(text: String) {
    Text(text, Modifier.padding(start = 16.dp, top = 16.dp, bottom = 4.dp), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

/** The devices that may sign in, and this one's sign-out. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DevicesScreen(account: Account, standing: Standing.SignedIn, nav: Nav) {
    val devices = remember { mutableStateListOf<Device>() }
    val attempt = rememberAttempt()
    val scope = rememberCoroutineScope()
    fun load() = attempt("无法读取设备") {
        val list = standing.hub.devices.listDevices(listDevicesRequest {}).getOrThrow().devicesList
        devices.clear()
        devices.addAll(list)
    }
    LaunchedEffect(Unit) { load() }

    Scaffold(
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = nav::back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") } },
                title = { Text("设备与登录") },
            )
        },
    ) { insets ->
        LazyColumn(Modifier.fillMaxSize().padding(insets)) {
            item { Muted("这些设备可以登录这个 hub。新设备配对时，会在已登录的设备上出现批准请求。", Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) }
            items(devices, key = { it.name }) { d ->
                Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(d.title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            if (d.name == standing.device) Text("这台设备", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary)
                        }
                        Muted("${if (d.kind == DeviceKind.DEVICE_KIND_PASSKEY) "passkey" else "设备密钥"} · 最近使用 ${ago(d.lastSeenTime)}")
                    }
                    TextButton(onClick = {
                        attempt("无法移除设备") {
                            standing.hub.devices.revokeDevice(revokeDeviceRequest { name = d.name }).getOrThrow()
                            if (d.name == standing.device) account.forget() else load()
                        }
                    }) { Text("移除", color = MaterialTheme.colorScheme.error) }
                }
                SectionDivider()
            }
            item {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(onClick = { scope.launch { account.logout() } }, modifier = Modifier.fillMaxWidth()) { Text("退出登录") }
                    Muted("退出后，用指纹就能再次登录；要换一个 hub，先在这里移除这台设备。")
                }
            }
        }
    }
}
