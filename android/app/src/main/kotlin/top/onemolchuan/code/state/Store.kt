package top.onemolchuan.code.state

import com.connectrpc.Code
import com.connectrpc.ConnectException
import com.connectrpc.getOrThrow
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.consumeEach
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import molchuan.hub.v1.Event as HubEvent
import molchuan.hub.v1.Node
import molchuan.hub.v1.NodeEnrollment
import molchuan.hub.v1.NodeState
import molchuan.hub.v1.Pairing
import molchuan.hub.v1.listNodeEnrollmentsRequest
import molchuan.hub.v1.listNodesRequest
import molchuan.hub.v1.listPairingsRequest
import molchuan.hub.v1.watchRequest
import molchuan.node.v1.Agent
import molchuan.node.v1.Event as NodeEvent
import molchuan.node.v1.Session
import molchuan.node.v1.Task
import molchuan.node.v1.Workspace
import molchuan.node.v1.getSessionViewRequest
import molchuan.node.v1.listAgentsRequest
import molchuan.node.v1.listSessionsRequest
import molchuan.node.v1.listTasksRequest
import molchuan.node.v1.listWorkspacesRequest
import top.onemolchuan.code.net.Hub

/** What the app knows about one node, all derived from the hub's API and event stream. */
data class NodeData(
    val node: Node,
    val agents: List<Agent> = emptyList(),
    val workspaces: Map<String, Workspace> = emptyMap(),
    val sessions: Map<String, Session> = emptyMap(),
    /** Tasks of every session, by Task.name. */
    val tasks: Map<String, Task> = emptyMap(),
)

enum class Stream { CONNECTING, LIVE, RECONNECTING }

data class AppState(
    val stream: Stream = Stream.CONNECTING,
    /** By node id, the last segment of the node's name, in the hub's order. */
    val nodes: Map<String, NodeData> = emptyMap(),
    /** Timelines of opened sessions, by timelineKey. */
    val timelines: Map<String, Timeline> = emptyMap(),
    /** Devices waiting for the owner to let them in. */
    val pairings: List<Pairing> = emptyList(),
    /** Reverse nodes waiting for the owner to approve enrollment. */
    val nodeEnrollments: List<NodeEnrollment> = emptyList(),
)

fun nodeIdOf(nodeName: String) = nodeName.removePrefix("nodes/")

fun timelineKey(nodeId: String, sessionName: String) = "$nodeId/$sessionName"

/**
 * Keeps an AppState in step with the hub: one Watch stream for every node,
 * resumed from the last seq after a reconnect, reloading whatever the hub or
 * a node says it could not replay.
 */
class Store(private val hub: Hub) {
    private val _state = MutableStateFlow(AppState())
    val state: StateFlow<AppState> = _state.asStateFlow()

    /** Syncs until cancelled; returns when the hub refuses the token. */
    suspend fun sync(refused: (ConnectException) -> Unit) {
        var since = 0L
        var backoff = MIN_BACKOFF_MS
        while (true) {
            try {
                val stream = hub.events.watch()
                stream.sendAndClose(watchRequest { this.since = since }).getOrThrow()
                // consumeEach cancels the channel however this ends, which closes the
                // call: one left open keeps its place among OkHttp's five per host.
                stream.responseChannel().consumeEach { res ->
                    apply(res.event)
                    since = res.event.seq
                    backoff = MIN_BACKOFF_MS
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: ConnectException) {
                if (e.code == Code.UNAUTHENTICATED) return refused(e)
            } catch (e: Exception) {
                // A dropped connection: reconnect below.
            }
            _state.update { it.copy(stream = Stream.RECONNECTING) }
            delay(backoff)
            backoff = minOf(backoff * 2, MAX_BACKOFF_MS)
        }
    }

    private suspend fun apply(ev: HubEvent) {
        when (ev.kindCase) {
            HubEvent.KindCase.HELLO -> {
                if (!ev.hello.resumed) reloadAll()
                _state.update { it.copy(stream = Stream.LIVE) }
            }
            HubEvent.KindCase.NODE -> nodeChanged(ev.node.node)
            HubEvent.KindCase.NODE_EVENT -> applyNodeEvent(nodeIdOf(ev.nodeEvent.node), ev.nodeEvent.event)
            HubEvent.KindCase.NODE_REMOVED -> nodeRemoved(nodeIdOf(ev.nodeRemoved.name))
            HubEvent.KindCase.PAIRINGS -> _state.update { it.copy(pairings = ev.pairings.pairingsList) }
            HubEvent.KindCase.NODE_ENROLLMENTS -> _state.update { it.copy(nodeEnrollments = ev.nodeEnrollments.enrollmentsList) }
            else -> {}
        }
    }

    /** Reloads all nodes, pairings, and online node data on demand (e.g. pull-to-refresh). */
    suspend fun refresh() {
        reloadAll()
    }

    private suspend fun reloadAll() = coroutineScope {
        val nodes = hub.nodes.listNodes(listNodesRequest {}).getOrThrow().nodesList
        val pairings = hub.devices.listPairings(listPairingsRequest {}).getOrThrow().pairingsList
        val enrollments = hub.nodes.listNodeEnrollments(listNodeEnrollmentsRequest {}).getOrThrow().enrollmentsList
        _state.update { s ->
            s.copy(
                pairings = pairings,
                nodeEnrollments = enrollments,
                nodes = nodes.associate { n ->
                    val id = nodeIdOf(n.name)
                    id to (s.nodes[id]?.copy(node = n) ?: NodeData(n))
                },
            )
        }
        // What a node that is away has changed is found out when it is back.
        behind.update { it + nodes.map { n -> nodeIdOf(n.name) } }
        nodes.filter { it.state == NodeState.NODE_STATE_ONLINE }.forEach { launch { catchUp(nodeIdOf(it.name)) } }
    }

    /**
     * Nodes the state does not reflect: all was reloaded while they were away, or
     * reloading them failed. A node says hello whenever the hub reaches it again,
     * which is when it is reloaded, whatever it could replay.
     */
    private val behind = MutableStateFlow(emptySet<String>())

    /** Reloads a node. One that cannot be reached stays behind, and the stream goes on for the others. */
    private suspend fun catchUp(nodeId: String) {
        behind.update { it + nodeId }
        try {
            reloadNode(nodeId)
            behind.update { it - nodeId }
        } catch (e: ConnectException) {
            if (e.code == Code.UNAUTHENTICATED) throw e
        }
    }

    private fun nodeChanged(node: Node) {
        val id = nodeIdOf(node.name)
        _state.update { s -> s.copy(nodes = s.nodes + (id to (s.nodes[id]?.copy(node = node) ?: NodeData(node)))) }
    }

    private fun nodeRemoved(id: String) {
        behind.update { it - id }
        _state.update { s ->
            s.copy(nodes = s.nodes - id, timelines = s.timelines.filterKeys { !it.startsWith("$id/") })
        }
    }

    /** Replaces everything known about a node and its opened timelines. */
    private suspend fun reloadNode(nodeId: String) = coroutineScope {
        val api = hub.node(nodeId)
        val agentsDef = async { api.agents.listAgents(listAgentsRequest {}).getOrThrow().agentsList }
        val workspacesDef = async { api.workspaces.listWorkspaces(listWorkspacesRequest {}).getOrThrow().workspacesList }
        val sessionsDef = async { api.sessions.listSessions(listSessionsRequest {}).getOrThrow().sessionsList }
        val tasksDef = async { api.sessions.listTasks(listTasksRequest {}).getOrThrow().tasksList }
        val agents = agentsDef.await()
        val workspaces = workspacesDef.await()
        val sessions = sessionsDef.await()
        val tasks = tasksDef.await()
        updateNode(nodeId) {
            it.copy(
                agents = agents,
                workspaces = workspaces.associateBy { w -> w.name },
                sessions = sessions.associateBy { x -> x.name },
                tasks = tasks.associateBy { t -> t.name },
            )
        }
        val prefix = "$nodeId/"
        _state.value.timelines.keys.filter { it.startsWith(prefix) }.forEach { loadTimeline(nodeId, it.removePrefix(prefix)) }
    }

    /**
     * Fetches a session's timeline, which the event stream then keeps current: all of it, or only
     * the last turns. Unless told, it fetches what the state holds, all when that is all, and the
     * last turns when it holds none: a long session's whole timeline is megabytes.
     */
    suspend fun loadTimeline(
        nodeId: String,
        sessionName: String,
        all: Boolean = _state.value.timelines[timelineKey(nodeId, sessionName)]?.earlier == 0,
    ) {
        val view = hub.node(nodeId).sessions.getSessionView(getSessionViewRequest {
            name = sessionName
            lastTurns = if (all) 0 else TAIL_TURNS
        }).getOrThrow()
        _state.update { s ->
            s.copy(
                timelines = s.timelines + (timelineKey(nodeId, sessionName) to Timeline(view.session.rev, view.itemsList, view.commandsList, view.earlierTurns)),
                nodes = s.nodes.withSession(nodeId, view.session),
            )
        }
    }

    /** Seeds a newly created or handed-off session into the store before the event stream echoes it. */
    fun putSession(nodeId: String, session: Session) {
        _state.update { s -> s.copy(nodes = s.nodes.withSession(nodeId, session)) }
    }

    /** Stops keeping a timeline current. */
    fun closeTimeline(nodeId: String, sessionName: String) {
        _state.update { s -> s.copy(timelines = s.timelines - timelineKey(nodeId, sessionName)) }
    }

    private suspend fun applyNodeEvent(nodeId: String, ev: NodeEvent) {
        when (ev.kindCase) {
            NodeEvent.KindCase.HELLO -> if (!ev.hello.resumed || nodeId in behind.value) catchUp(nodeId)
            NodeEvent.KindCase.WORKSPACE -> updateNode(nodeId) { it.copy(workspaces = it.workspaces + (ev.workspace.workspace.name to ev.workspace.workspace)) }
            NodeEvent.KindCase.WORKSPACE_REMOVED -> updateNode(nodeId) { it.copy(workspaces = it.workspaces - ev.workspaceRemoved.name) }
            NodeEvent.KindCase.SESSION -> _state.update { s -> s.copy(nodes = s.nodes.withSession(nodeId, ev.session.session)) }
            NodeEvent.KindCase.SESSION_REMOVED -> _state.update { s ->
                val held = s.nodes[nodeId]
                val taskPrefix = "${ev.sessionRemoved.name}/tasks/"
                s.copy(
                    timelines = s.timelines - timelineKey(nodeId, ev.sessionRemoved.name),
                    nodes = if (held == null) s.nodes else s.nodes + (
                        nodeId to held.copy(
                            sessions = held.sessions - ev.sessionRemoved.name,
                            tasks = held.tasks.filterKeys { !it.startsWith(taskPrefix) },
                        )
                        ),
                )
            }
            NodeEvent.KindCase.AGENTS -> updateNode(nodeId) { it.copy(agents = ev.agents.agentsList) }
            NodeEvent.KindCase.ITEMS -> stepTimeline(nodeId, ev.items.session) { it.apply(ev.items) }
            NodeEvent.KindCase.DELTA -> stepTimeline(nodeId, ev.delta.session) { it.apply(ev.delta) }
            NodeEvent.KindCase.TASK -> updateNode(nodeId) { it.copy(tasks = it.tasks + (ev.task.task.name to ev.task.task)) }
            NodeEvent.KindCase.COMMANDS -> _state.update { s ->
                val key = timelineKey(nodeId, ev.commands.session)
                val tl = s.timelines[key] ?: return@update s
                s.copy(timelines = s.timelines + (key to tl.copy(commands = ev.commands.commandsList)))
            }
            else -> {}
        }
    }

    private fun updateNode(nodeId: String, f: (NodeData) -> NodeData) {
        _state.update { s -> s.nodes[nodeId]?.let { s.copy(nodes = s.nodes + (nodeId to f(it))) } ?: s }
    }

    /** Applies a timeline event to an opened timeline; unopened sessions have none to update. */
    private suspend fun stepTimeline(nodeId: String, sessionName: String, step: (Timeline) -> Step) {
        val key = timelineKey(nodeId, sessionName)
        val timeline = _state.value.timelines[key] ?: return
        when (val next = step(timeline)) {
            Step.Stale -> {}
            Step.Gap -> loadTimeline(nodeId, sessionName)
            is Step.Next -> _state.update { it.copy(timelines = it.timelines + (key to next.timeline)) }
        }
    }

    private fun Map<String, NodeData>.withSession(nodeId: String, session: Session): Map<String, NodeData> {
        val held = this[nodeId] ?: return this
        if (!newer(held.sessions[session.name], session)) return this
        return this + (nodeId to held.copy(sessions = held.sessions + (session.name to session)))
    }

    private companion object {
        /** How many of a session's last turns a screen loads first; it loads the earlier ones when asked. */
        const val TAIL_TURNS = 2
        const val MIN_BACKOFF_MS = 1_000L
        const val MAX_BACKOFF_MS = 10_000L
    }
}
