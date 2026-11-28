package top.onemolchuan.code.net

import com.connectrpc.ProtocolClientConfig
import com.connectrpc.extensions.GoogleJavaLiteProtobufStrategy
import com.connectrpc.impl.ProtocolClient
import com.connectrpc.okhttp.ConnectOkHttpClient
import com.connectrpc.protocols.NetworkProtocol
import molchuan.hub.v1.AuthServiceClient
import molchuan.hub.v1.DeviceServiceClient
import molchuan.hub.v1.EventServiceClient
import molchuan.hub.v1.NodeServiceClient
import molchuan.node.v1.AgentServiceClient
import molchuan.node.v1.SessionServiceClient
import molchuan.node.v1.WorkspaceServiceClient
import okhttp3.OkHttpClient
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/**
 * The hub's API at baseUrl, and every node's under /nodes/{node}/, in the
 * protobuf encoding. Calls carry the token token() returns, if any.
 */
class Hub(val baseUrl: String, token: () -> String?) {
    private val unary = OkHttpClient.Builder()
        .addInterceptor { chain ->
            val request = chain.request()
            chain.proceed(token()?.let { request.newBuilder().header("Authorization", "Bearer $it").build() } ?: request)
        }
        // AwaitPairing holds a call for up to 25 seconds.
        .readTimeout(40, TimeUnit.SECONDS)
        .build()
    // The hub sends a heartbeat every 15 seconds, so a silent stream is dead.
    private val streaming = unary.newBuilder().readTimeout(45, TimeUnit.SECONDS).build()
    private val http = ConnectOkHttpClient(unary, streaming)

    private fun client(base: String) = ProtocolClient(
        http,
        ProtocolClientConfig(
            host = base,
            serializationStrategy = GoogleJavaLiteProtobufStrategy(),
            networkProtocol = NetworkProtocol.CONNECT,
            // No deadline per call: the event stream lasts as long as the app
            // is open, and the read timeouts above catch a dead connection.
            timeoutOracle = { null },
        ),
    )

    private val hub = client(baseUrl)
    val auth = AuthServiceClient(hub)
    val devices = DeviceServiceClient(hub)
    val nodes = NodeServiceClient(hub)
    val events = EventServiceClient(hub)

    private val nodeClients = ConcurrentHashMap<String, NodeApi>()

    /** The API of the node with the id, the last segment of its name. */
    fun node(id: String): NodeApi = nodeClients.getOrPut(id) {
        val node = client("$baseUrl/nodes/$id")
        NodeApi(AgentServiceClient(node), WorkspaceServiceClient(node), SessionServiceClient(node))
    }
}

class NodeApi(
    val agents: AgentServiceClient,
    val workspaces: WorkspaceServiceClient,
    val sessions: SessionServiceClient,
)
