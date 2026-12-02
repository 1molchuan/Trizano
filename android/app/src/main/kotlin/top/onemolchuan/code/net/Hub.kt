package top.onemolchuan.code.net

import com.connectrpc.ProtocolClientConfig
import com.connectrpc.extensions.GoogleJavaLiteProtobufStrategy
import com.connectrpc.impl.ProtocolClient
import com.connectrpc.okhttp.ConnectOkHttpClient
import com.connectrpc.protocols.NetworkProtocol
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import molchuan.hub.v1.AuthServiceClient
import molchuan.hub.v1.DeviceServiceClient
import molchuan.hub.v1.EventServiceClient
import molchuan.hub.v1.NodeServiceClient
import molchuan.hub.v1.OrchestrationServiceClient
import molchuan.hub.v1.UsageServiceClient
import molchuan.node.v1.AgentServiceClient
import molchuan.node.v1.FileServiceClient
import molchuan.node.v1.GitServiceClient
import molchuan.node.v1.SessionServiceClient
import molchuan.node.v1.SystemServiceClient
import molchuan.node.v1.WorkspaceServiceClient
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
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
    private val transfers = unary.newBuilder().writeTimeout(120, TimeUnit.SECONDS).readTimeout(120, TimeUnit.SECONDS).build()
    private val publicHttp = OkHttpClient.Builder().readTimeout(30, TimeUnit.SECONDS).build()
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
    val orchestration = OrchestrationServiceClient(hub)
    val usage = UsageServiceClient(hub)

    private val nodeClients = ConcurrentHashMap<String, NodeApi>()

    /** The API of the node with the id, the last segment of its name. */
    fun node(id: String): NodeApi = nodeClients.getOrPut(id) {
        val node = client("$baseUrl/nodes/$id")
        NodeApi(
            agents = AgentServiceClient(node),
            workspaces = WorkspaceServiceClient(node),
            sessions = SessionServiceClient(node),
            files = FileServiceClient(node),
            git = GitServiceClient(node),
            system = SystemServiceClient(node),
        )
    }

    /** Uploads a chat attachment to the node and returns its stored metadata. */
    suspend fun uploadAttachment(nodeId: String, name: String, mimeType: String?, bytes: ByteArray): UploadedAttachment =
        withContext(Dispatchers.IO) {
            val url = baseUrl.toHttpUrl().newBuilder()
                .addPathSegment("nodes")
                .addPathSegment(nodeId)
                .addPathSegment("attachments")
                .addQueryParameter("name", name)
                .build()
            val body = bytes.toRequestBody((mimeType ?: "application/octet-stream").toMediaTypeOrNull())
            val req = Request.Builder().url(url).post(body).build()
            transfers.newCall(req).execute().use { res ->
                val text = res.body?.string().orEmpty()
                if (!res.isSuccessful) throw IOException(text.trim().ifEmpty { "HTTP ${res.code}" })
                parseUploadedAttachment(text)
            }
        }

    /** Downloads a stored chat attachment's bytes from the node. */
    suspend fun fetchAttachmentBytes(nodeId: String, id: String): ByteArray =
        withContext(Dispatchers.IO) {
            val url = baseUrl.toHttpUrl().newBuilder()
                .addPathSegment("nodes")
                .addPathSegment(nodeId)
                .addPathSegment("attachments")
                .addPathSegment(id)
                .build()
            val req = Request.Builder().url(url).get().build()
            transfers.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}")
                res.body?.bytes() ?: ByteArray(0)
            }
        }

    /** Downloads raw bytes of a workspace file (images, media, downloads) from GET /nodes/{node}/raw. */
    suspend fun fetchRawFileBytes(nodeId: String, workspace: String, path: String): ByteArray =
        withContext(Dispatchers.IO) {
            val url = baseUrl.toHttpUrl().newBuilder()
                .addPathSegment("nodes")
                .addPathSegment(nodeId)
                .addPathSegment("raw")
                .addQueryParameter("workspace", workspace)
                .addQueryParameter("path", path)
                .build()
            val req = Request.Builder().url(url).get().build()
            transfers.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}")
                res.body?.bytes() ?: ByteArray(0)
            }
        }

    /** Downloads raw bytes of an outside-workspace media file from GET /nodes/{node}/media. */
    suspend fun fetchMediaFileBytes(nodeId: String, absPath: String): ByteArray =
        withContext(Dispatchers.IO) {
            val url = baseUrl.toHttpUrl().newBuilder()
                .addPathSegment("nodes")
                .addPathSegment(nodeId)
                .addPathSegment("media")
                .addQueryParameter("path", absPath)
                .build()
            val req = Request.Builder().url(url).get().build()
            transfers.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}")
                res.body?.bytes() ?: ByteArray(0)
            }
        }

    /**
     * Fetches image/media bytes by URL or hub-relative path. Sends the Hub Bearer token ONLY for
     * same-origin hub URLs so credentials never leak to external hosts.
     */
    suspend fun fetchUrlBytes(urlOrPath: String): ByteArray =
        withContext(Dispatchers.IO) {
            val trimmed = urlOrPath.trim()
            val isRelative = trimmed.startsWith("/")
            val resolved = if (isRelative) "${baseUrl.trimEnd('/')}$trimmed" else trimmed
            val sameOrigin = isRelative || resolved.startsWith(baseUrl.trimEnd('/') + "/")
            val client = if (sameOrigin) transfers else publicHttp
            val req = Request.Builder().url(resolved).get().build()
            client.newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw IOException("HTTP ${res.code}")
                res.body?.bytes() ?: ByteArray(0)
            }
        }
}

data class UploadedAttachment(
    val id: String,
    val name: String,
    val mimeType: String,
    val size: Long,
)

class NodeApi(
    val agents: AgentServiceClient,
    val workspaces: WorkspaceServiceClient,
    val sessions: SessionServiceClient,
    val files: FileServiceClient,
    val git: GitServiceClient,
    val system: SystemServiceClient,
)

private fun parseUploadedAttachment(json: String): UploadedAttachment {
    val fields = parseFlatJsonObject(json)
    return UploadedAttachment(
        id = fields["id"] ?: throw IOException("服务器返回的附件信息缺少 id"),
        name = fields["name"] ?: "file",
        mimeType = fields["mimeType"] ?: "application/octet-stream",
        size = fields["size"]?.toLongOrNull() ?: 0L,
    )
}

/** Parses a flat JSON object into stringified key/value pairs without Android stub dependencies. */
private fun parseFlatJsonObject(s: String): Map<String, String> {
    var i = 0
    fun skipWs() {
        while (i < s.length && s[i].isWhitespace()) i++
    }
    fun readString(): String {
        if (i >= s.length || s[i] != '"') throw IOException("无效的 JSON 字符串")
        i++
        val sb = StringBuilder()
        while (i < s.length) {
            val c = s[i++]
            if (c == '"') return sb.toString()
            if (c != '\\') {
                sb.append(c)
                continue
            }
            if (i >= s.length) throw IOException("未结束的 JSON 转义")
            when (val esc = s[i++]) {
                '"', '\\', '/' -> sb.append(esc)
                'b' -> sb.append('\b')
                'f' -> sb.append('\u000C')
                'n' -> sb.append('\n')
                'r' -> sb.append('\r')
                't' -> sb.append('\t')
                'u' -> {
                    if (i + 4 > s.length) throw IOException("无效的 Unicode 转义")
                    sb.append(s.substring(i, i + 4).toInt(16).toChar())
                    i += 4
                }
                else -> sb.append(esc)
            }
        }
        throw IOException("未结束的 JSON 字符串")
    }

    val out = LinkedHashMap<String, String>()
    skipWs()
    if (i >= s.length || s[i++] != '{') throw IOException("无效的 JSON 对象")
    while (i < s.length) {
        skipWs()
        if (i < s.length && s[i] == '}') break
        val key = readString()
        skipWs()
        if (i >= s.length || s[i++] != ':') throw IOException("无效的 JSON 键值")
        skipWs()
        val value = if (i < s.length && s[i] == '"') {
            readString()
        } else {
            val start = i
            while (i < s.length && s[i] != ',' && s[i] != '}') i++
            s.substring(start, i).trim()
        }
        out[key] = value
        skipWs()
        if (i < s.length && s[i] == ',') i++
    }
    return out
}
