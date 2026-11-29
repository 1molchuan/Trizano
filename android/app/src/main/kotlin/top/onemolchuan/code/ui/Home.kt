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
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.KeyboardArrowDown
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
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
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
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.connectrpc.getOrThrow
import molchuan.hub.v1.NodeState
import molchuan.hub.v1.Pairing
import molchuan.hub.v1.decidePairingRequest
import molchuan.node.v1.Session
import molchuan.node.v1.SessionState
import top.onemolchuan.code.MolchuanApp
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
    data object Usage : Route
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

/** The signed-in app, on the store the ConnectionService keeps in step with the hub. */
@Composable
fun SignedInApp(app: MolchuanApp, standing: Standing.SignedIn, store: Store) {
    val account = app.account
    val state by store.state.collectAsStateWithLifecycle()
    val stack = remember { mutableStateListOf<Route>(Route.Home) }
    val nav = remember(stack) { Nav(stack) }
    val opening by app.opening.collectAsStateWithLifecycle()
    LaunchedEffect(opening) {
        opening?.let { (nodeId, session) ->
            if (nav.current != Route.Session(nodeId, session)) nav.push(Route.Session(nodeId, session))
            app.opening.value = null
        }
    }
    val snackbar = remember { SnackbarHostState() }
    BackHandler(nav.canGoBack) { nav.back() }

    CompositionLocalProvider(LocalSnackbar provides snackbar) {
        Box(Modifier.fillMaxSize()) {
            when (val route = nav.current) {
                Route.Home -> HomeScreen(state, standing, nav)
                is Route.Session -> key(route.nodeId, route.name) {
                    SessionScreen(store, standing.hub, state, route.nodeId, route.name, nav)
                }
                is Route.NewSession -> key(route.nodeId, route.workspace) {
                    NewSessionScreen(store, standing.hub, state, route, nav)
                }
                Route.Devices -> DevicesScreen(account, standing, nav)
                Route.Usage -> UsageScreen(standing.hub, nav)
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
                    TextButton(onClick = { nav.push(Route.Usage) }) { Text("用量") }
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
        val expanded = remember { mutableStateMapOf<String, Boolean>() }
        val tree = remember(state.nodes) { buildSessionTree(state.nodes) }
        LazyColumn(Modifier.fillMaxSize().padding(insets), contentPadding = PaddingValues(bottom = 96.dp)) {
            items(state.pairings, key = { it.pairing }) { PairingCard(standing, it) }
            for ((id, data) in state.nodes) {
                item(key = "node:$id") { NodeHeader(data) }
                val workspaces = data.workspaces.values.sortedBy { it.createTime.seconds }
                val roots = data.sessions.values
                    .filter { !it.hasArchiveTime() && "$id/${it.name}" !in tree.nested }
                    .sortedWith(compareByDescending<Session> { it.pinned }.thenByDescending { it.updateTime.seconds })
                    .groupBy { it.workspace }
                for (ws in workspaces) {
                    item(key = "ws:$id:${ws.name}") {
                        WorkspaceHeader(ws.title, ws.path) { nav.push(Route.NewSession(id, ws.name)) }
                    }
                    val rows = flattenWorkspaceTree(id, roots[ws.name].orEmpty(), tree, expanded)
                    items(rows, key = { "s:${it.nodeId}:${it.session.name}:d${it.depth}" }) { row ->
                        val nodeTitle = if (row.nodeId != id) state.nodes[row.nodeId]?.node?.title ?: row.nodeId else null
                        val isOpen = isParentExpanded(row.key, row.childStats, expanded)
                        SessionRow(
                            session = row.session,
                            depth = row.depth,
                            remoteNodeTitle = nodeTitle,
                            childStats = row.childStats,
                            expanded = isOpen,
                            onToggleExpand = if (row.childStats != null) {
                                { expanded[row.key] = !isOpen }
                            } else {
                                null
                            },
                        ) { nav.push(Route.Session(row.nodeId, row.session.name)) }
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

private data class SessionRef(val nodeId: String, val session: Session) {
    val key: String get() = "$nodeId/${session.name}"
}

private data class ChildStats(val total: Int, val running: Int, val waiting: Int)

private data class SessionTree(
    val childrenByParent: Map<String, List<SessionRef>>,
    val nested: Set<String>,
)

private data class TreeRow(
    val nodeId: String,
    val session: Session,
    val depth: Int,
    val childStats: ChildStats?,
) {
    val key: String get() = "$nodeId/${session.name}"
}

private fun buildSessionTree(nodes: Map<String, NodeData>): SessionTree {
    val all = HashMap<String, SessionRef>()
    for ((nid, data) in nodes) {
        for (s in data.sessions.values) {
            if (!s.hasArchiveTime()) all["$nid/${s.name}"] = SessionRef(nid, s)
        }
    }
    val children = HashMap<String, MutableList<SessionRef>>()
    val nested = HashSet<String>()
    for (ref in all.values) {
        val parent = if (ref.session.hasParent()) ref.session.parent else null
        if (parent == null || parent.session.isBlank()) continue
        val pKey = "${parent.nodeId.ifBlank { ref.nodeId }}/${parent.session}"
        if (pKey == ref.key || pKey !in all) continue
        if (ref.session.pinned) continue
        children.getOrPut(pKey) { mutableListOf() }.add(ref)
        nested.add(ref.key)
    }
    for (list in children.values) {
        list.sortByDescending { it.session.updateTime.seconds }
    }
    return SessionTree(children, nested)
}

private fun collectChildStats(parentKey: String, tree: SessionTree, visited: MutableSet<String> = HashSet()): ChildStats? {
    val kids = tree.childrenByParent[parentKey].orEmpty()
    if (kids.isEmpty()) return null
    var total = 0
    var running = 0
    var waiting = 0
    for (k in kids) {
        if (!visited.add(k.key)) continue
        total++
        if (k.session.attention) waiting++
        else if (k.session.state == SessionState.SESSION_STATE_RUNNING) running++
        collectChildStats(k.key, tree, visited)?.let { sub ->
            total += sub.total
            running += sub.running
            waiting += sub.waiting
        }
    }
    return ChildStats(total, running, waiting)
}

private fun isParentExpanded(key: String, stats: ChildStats?, expanded: Map<String, Boolean>): Boolean =
    expanded[key] ?: (stats != null && (stats.waiting > 0 || stats.running > 0))

private fun flattenWorkspaceTree(
    nodeId: String,
    roots: List<Session>,
    tree: SessionTree,
    expanded: Map<String, Boolean>,
): List<TreeRow> {
    val out = ArrayList<TreeRow>()
    fun walk(nid: String, s: Session, depth: Int) {
        val key = "$nid/${s.name}"
        val stats = if (depth < 3) collectChildStats(key, tree) else null
        out.add(TreeRow(nid, s, depth, stats))
        if (stats != null && isParentExpanded(key, stats, expanded) && depth < 3) {
            for (kid in tree.childrenByParent[key].orEmpty()) {
                walk(kid.nodeId, kid.session, depth + 1)
            }
        }
    }
    for (r in roots) walk(nodeId, r, 0)
    return out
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
private fun SessionRow(
    session: Session,
    depth: Int = 0,
    remoteNodeTitle: String? = null,
    childStats: ChildStats? = null,
    expanded: Boolean = false,
    onToggleExpand: (() -> Unit)? = null,
    onClick: () -> Unit,
) {
    val startPad = (20 + depth * 18).dp
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).padding(start = startPad, end = 16.dp, top = 9.dp, bottom = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (onToggleExpand != null) {
            Box(
                Modifier.size(24.dp).clickable(onClick = onToggleExpand),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    if (expanded) Icons.Filled.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = if (expanded) "折叠子会话" else "展开子会话",
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else if (depth > 0) {
            Text("└", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.outline)
        }
        AgentGlyph(session.agent)
        Column(Modifier.weight(1f)) {
            Text(session.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
            val meta = buildList {
                if (remoteNodeTitle != null) add(remoteNodeTitle)
                if (session.worktreeBranch.isNotBlank()) add("⎇ ${session.worktreeBranch}")
                if (childStats != null && !expanded) {
                    val detail = buildString {
                        append("${childStats.total} 子会话")
                        if (childStats.waiting > 0) append(" · ${childStats.waiting} 待处理")
                        if (childStats.running > 0) append(" · ${childStats.running} 运行中")
                    }
                    add(detail)
                }
            }
            if (meta.isNotEmpty()) {
                Text(
                    meta.joinToString(" · "),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.labelSmall,
                    color = if (childStats != null && childStats.waiting > 0) LocalExtra.current.warning else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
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
