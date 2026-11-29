package top.onemolchuan.code.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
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
import molchuan.node.v1.createSessionRequest
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.auth.Standing
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.Store

/** Picks a machine, a workspace and an agent, and starts a session with a first message. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NewSessionScreen(store: Store, hub: Hub, state: AppState, route: Route.NewSession, nav: Nav) {
    val online = state.nodes.filterValues { it.node.state == NodeState.NODE_STATE_ONLINE }
    var nodeId by rememberSaveable { mutableStateOf(route.nodeId ?: online.keys.firstOrNull()) }
    val node = nodeId?.let { state.nodes[it] }
    var workspace by rememberSaveable { mutableStateOf(route.workspace) }
    val workspaces = node?.workspaces?.values?.sortedBy { it.createTime.seconds }.orEmpty()
    val chosenWorkspace = workspace?.takeIf { w -> workspaces.any { it.name == w } } ?: workspaces.firstOrNull()?.name
    val agents = node?.agents.orEmpty()
    var agentId by rememberSaveable { mutableStateOf<String?>(null) }
    val agent = agents.firstOrNull { it.id == agentId } ?: agents.firstOrNull { it.unavailableReason.isEmpty() }
    var model by rememberSaveable { mutableStateOf("") }
    var mode by rememberSaveable { mutableStateOf("") }
    val snackbar = LocalSnackbar.current

    Scaffold(
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = nav::back) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") } },
                title = { Text("新会话") },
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
                placeholder = "要做什么？",
                running = false,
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
