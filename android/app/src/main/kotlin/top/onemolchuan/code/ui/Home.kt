package top.onemolchuan.code.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.connectrpc.getOrThrow
import molchuan.hub.v1.NodeState
import molchuan.hub.v1.Pairing
import molchuan.hub.v1.decidePairingRequest
import molchuan.node.v1.Session
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.auth.Standing
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.NodeData
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.Stream

sealed interface Route {
    data object Home : Route
    data class Session(val nodeId: String, val name: String) : Route
    data class NewSession(val nodeId: String?, val workspace: String?) : Route
    data object Devices : Route
}

/** Moves between screens; back returns to the previous one. */
class Nav(private val stack: MutableList<Route>) {
    val current get() = stack.last()
    val canGoBack get() = stack.size > 1
    fun push(route: Route) = stack.add(route)
    fun back() = stack.removeAt(stack.lastIndex)
    fun replace(route: Route) {
        stack[stack.lastIndex] = route
    }
}

/** The signed-in app, kept in step with the hub while it is on screen. */
@Composable
fun SignedInApp(account: Account, standing: Standing.SignedIn) {
    val store = remember(standing.hub) { Store(standing.hub) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(store) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { store.sync(account::refused) }
    }
    val state by store.state.collectAsStateWithLifecycle()
    val stack = remember { mutableStateListOf<Route>(Route.Home) }
    val nav = remember(stack) { Nav(stack) }
    val snackbar = remember { SnackbarHostState() }
    BackHandler(nav.canGoBack) { nav.back() }

    CompositionLocalProvider(LocalSnackbar provides snackbar) {
        Box(Modifier.fillMaxSize()) {
            when (val route = nav.current) {
                Route.Home -> HomeScreen(state, standing, nav)
                is Route.Session -> SessionScreen(store, standing.hub, state, route.nodeId, route.name, nav)
                is Route.NewSession -> NewSessionScreen(standing.hub, state, route, nav)
                Route.Devices -> DevicesScreen(account, standing, nav)
            }
            SnackbarHost(snackbar, Modifier.align(Alignment.BottomCenter).navigationBarsPadding().imePadding())
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HomeScreen(state: AppState, standing: Standing.SignedIn, nav: Nav) {
    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Logo()
                        Text("1molchuan", fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
                        Text("code", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 17.sp)
                        StreamDot(state.stream)
                    }
                },
                actions = {
                    IconButton(onClick = { nav.push(Route.Devices) }) { Icon(Icons.Filled.Lock, contentDescription = "设备与登录") }
                },
            )
        },
        floatingActionButton = {
            ExtendedFloatingActionButton(
                onClick = { nav.push(Route.NewSession(null, null)) },
                icon = { Icon(Icons.Filled.Add, contentDescription = null) },
                text = { Text("新会话") },
            )
        },
    ) { insets ->
        LazyColumn(Modifier.fillMaxSize().padding(insets), contentPadding = PaddingValues(bottom = 96.dp)) {
            items(state.pairings, key = { it.pairing }) { PairingCard(standing, it) }
            for ((id, data) in state.nodes) {
                item(key = "node:$id") { NodeHeader(data) }
                val workspaces = data.workspaces.values.sortedBy { it.createTime.seconds }
                val sessions = data.sessions.values.sortedByDescending { it.updateTime.seconds }.groupBy { it.workspace }
                for (ws in workspaces) {
                    item(key = "ws:$id:${ws.name}") {
                        WorkspaceHeader(ws.title, ws.path) { nav.push(Route.NewSession(id, ws.name)) }
                    }
                    items(sessions[ws.name].orEmpty(), key = { "s:$id:${it.name}" }) { s ->
                        SessionRow(s) { nav.push(Route.Session(id, s.name)) }
                    }
                }
                if (data.node.state == NodeState.NODE_STATE_ONLINE && workspaces.isEmpty()) {
                    item(key = "empty:$id") { Muted("还没有工作区，在网页面板里添加一个目录。", Modifier.padding(horizontal = 20.dp, vertical = 6.dp)) }
                }
            }
            if (state.stream == Stream.CONNECTING) {
                item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator(Modifier.size(24.dp)) } }
            }
        }
    }
}

@Composable
private fun StreamDot(stream: Stream) {
    val extra = LocalExtra.current
    val (color, label) = when (stream) {
        Stream.LIVE -> extra.success to "已连接"
        Stream.CONNECTING -> MaterialTheme.colorScheme.onSurfaceVariant to "正在连接"
        Stream.RECONNECTING -> extra.warning to "重新连接中"
    }
    Box(Modifier.semantics { contentDescription = label }) { Dot(color) }
}

@Composable
private fun NodeHeader(data: NodeData) {
    val node = data.node
    val extra = LocalExtra.current
    Column(Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 18.dp, bottom = 4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(node.title, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
            when (node.state) {
                NodeState.NODE_STATE_ONLINE -> Dot(extra.success, 6.dp)
                NodeState.NODE_STATE_CONNECTING -> CircularProgressIndicator(Modifier.size(10.dp), strokeWidth = 1.5.dp)
                else -> Dot(MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f), 6.dp)
            }
        }
        when (node.state) {
            NodeState.NODE_STATE_CONNECTING -> Muted("${node.phase}…")
            NodeState.NODE_STATE_OFFLINE -> Text(node.error.ifBlank { "离线" }, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            else -> {}
        }
    }
}

@Composable
private fun WorkspaceHeader(title: String, path: String, onNew: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
            Text(path, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        IconButton(onClick = onNew) { Icon(Icons.Filled.Add, contentDescription = "在 $title 新建会话", modifier = Modifier.size(20.dp)) }
    }
}

@Composable
private fun SessionRow(session: Session, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).padding(start = 28.dp, end = 20.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        AgentGlyph(session.agent)
        Text(session.title, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
        SessionIndicator(session)
        Text(ago(session.updateTime), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/** A device asking to be let in, for the owner to approve after comparing codes. */
@Composable
private fun PairingCard(standing: Standing.SignedIn, p: Pairing) {
    val attempt = rememberAttempt()
    fun decide(approve: Boolean) = attempt(if (approve) "无法批准" else "无法拒绝") {
        standing.hub.devices.decidePairing(decidePairingRequest {
            pairing = p.pairing
            this.approve = approve
        }).getOrThrow()
    }
    Surface(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.primaryContainer,
    ) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("「${p.title}」请求登录", style = MaterialTheme.typography.titleSmall)
            Muted("来自 ${p.remoteAddr}，确认对方屏幕上的验证码一致")
            Text(p.code, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold, fontSize = 22.sp, letterSpacing = 4.sp)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                OutlinedButton(onClick = { decide(false) }) { Text("拒绝") }
                Spacer(Modifier.width(8.dp))
                Button(onClick = { decide(true) }, enabled = p.proven) { Text(if (p.proven) "批准" else "等待对方验证…") }
            }
        }
    }
}

@Composable
fun Muted(text: String, modifier: Modifier = Modifier) {
    Text(text, modifier, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
fun SectionDivider() = HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
