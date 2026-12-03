package top.onemolchuan.code.auth

import com.connectrpc.Code
import com.connectrpc.ConnectException
import com.connectrpc.getOrThrow
import com.google.protobuf.ByteString
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import molchuan.hub.v1.Entry
import molchuan.hub.v1.PairingState
import molchuan.hub.v1.SignIn
import molchuan.hub.v1.awaitPairingRequest
import molchuan.hub.v1.finishLoginRequest
import molchuan.hub.v1.finishPairingRequest
import molchuan.hub.v1.logoutRequest
import molchuan.hub.v1.startLoginRequest
import molchuan.hub.v1.startPairingRequest
import org.json.JSONArray
import org.json.JSONObject
import top.onemolchuan.code.net.Entries
import top.onemolchuan.code.net.EntryRef
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.net.authAt
import top.onemolchuan.code.net.hello
import java.util.Base64

/** Where this phone stands with its hub. */
sealed interface Standing {
    /** Not paired with any hub. */
    data object Unpaired : Standing

    /** Paired, but the token is gone: signing in again takes the device key. */
    data class Locked(val hubUrl: String) : Standing

    data class SignedIn(val hub: Hub, val device: String) : Standing
}

/**
 * This phone's place with its hub: the roster's entries it can reach, each
 * with its address and identity key, the one in use, the device's name and
 * its ticket, kept in store.
 */
class Account(private val store: Settings, private val key: Signer) : Entries {
    init {
        // Before there were several entries the phone knew one hub, by its address and key.
        store[HUB_URL]?.let { url ->
            val hubKey = store[HUB_KEY]!!
            store[ENTRIES] = json(listOf(EntryRef("", "", url, ByteString.copyFrom(Base64.getDecoder().decode(hubKey)))))
            store[ENTRY_CURRENT] = hubKey
            store[HUB_URL] = null
            store[HUB_KEY] = null
        }
    }

    @Volatile
    override var list: List<EntryRef> = store[ENTRIES]?.let(::entries) ?: emptyList()
        private set

    @Volatile
    private var currentKey: ByteString? = store[ENTRY_CURRENT]?.let { ByteString.copyFrom(Base64.getDecoder().decode(it)) }

    override val current: EntryRef get() = list.first { it.key == currentKey }

    override val token: String? get() = store[TOKEN]

    private val _standing = MutableStateFlow(initialStanding())
    val standing: StateFlow<Standing> = _standing.asStateFlow()

    private fun initialStanding(): Standing {
        val device = store[DEVICE] ?: return Standing.Unpaired
        return if (store[TOKEN] == null) Standing.Locked(current.origin) else Standing.SignedIn(Hub(this), device)
    }

    override fun use(entry: EntryRef) {
        store[ENTRY_CURRENT] = Base64.getEncoder().encodeToString(entry.key.toByteArray())
        currentKey = entry.key
    }

    /**
     * Takes the entries an entry listed in their order. An entry the phone
     * already knows keeps the address the phone reaches it at, and the one in
     * use stays, first, when not listed: an entry without an origin is not.
     */
    override fun listed(entries: List<Entry>) {
        val known = list.associateBy { it.key }
        val fresh = entries.map { EntryRef(it.name.removePrefix("entries/"), it.title, known[it.publicKey]?.origin ?: it.origin, it.publicKey) }
        save(if (fresh.any { it.key == currentKey }) fresh else listOf(current) + fresh)
    }

    override fun renewed(sent: String, token: String) {
        synchronized(this) {
            // A ticket dropped meanwhile stays dropped, and of tickets renewed at once the first wins.
            if (store[TOKEN] == sent) store[TOKEN] = token
        }
    }

    private fun save(entries: List<EntryRef>) {
        store[ENTRIES] = json(entries)
        list = entries
    }

    /**
     * Pairs with the hub at url: shows the pairing code through onCode, signs
     * the hub's challenge once the person unlocks the device key, and waits
     * for the owner to approve.
     */
    suspend fun pair(url: String, title: String, onCode: (String) -> Unit, onProven: () -> Unit) {
        val auth = authAt(url)
        val hello = hello(auth, key = null)
        val start = auth.startPairing(startPairingRequest {
            this.title = title
            deviceKey = ByteString.copyFrom(key.publicKey())
        }).getOrThrow()
        onCode(start.code)
        val signature = key.sign(message("molchuan-pair-v1", start.pairing, start.challenge), "确认与 hub 配对")
        auth.finishPairing(finishPairingRequest {
            pairing = start.pairing
            this.signature = ByteString.copyFrom(signature)
        }).getOrThrow()
        onProven()
        while (true) {
            val res = auth.awaitPairing(awaitPairingRequest { pairing = start.pairing }).getOrThrow()
            when (res.state) {
                PairingState.PAIRING_STATE_APPROVED -> return signedIn(EntryRef("", "", url, hello.publicKey), res.signIn)
                PairingState.PAIRING_STATE_DENIED -> throw IllegalStateException("这次配对被拒绝了")
                PairingState.PAIRING_STATE_EXPIRED -> throw IllegalStateException("配对已过期，请重新开始")
                else -> continue
            }
        }
    }

    /** Signs in again with the device key at the entry in use, after checking it is the one the phone knows. */
    suspend fun login() {
        val entry = current
        val auth = authAt(entry.origin)
        hello(auth, entry.key)
        val start = auth.startLogin(startLoginRequest { device = store[DEVICE]!! }).getOrThrow()
        val signature = key.sign(message("molchuan-login-v1", start.login, start.challenge), "登录 hub")
        val signIn = auth.finishLogin(finishLoginRequest {
            login = start.login
            this.signature = ByteString.copyFrom(signature)
        }).getOrThrow().signIn
        store[TOKEN] = signIn.token
        _standing.value = Standing.SignedIn(Hub(this), signIn.device.name)
    }

    /** Ends the sign-in; the device stays paired. */
    suspend fun logout() {
        (standing.value as? Standing.SignedIn)?.hub?.auth?.logout(logoutRequest {})
        dropToken()
    }

    /** The hub refused the token: it expired or the device was revoked. */
    fun refused(e: ConnectException) {
        if (e.code == Code.UNAUTHENTICATED) dropToken()
    }

    private fun dropToken() {
        store[TOKEN] = null
        _standing.value = Standing.Locked(current.origin)
    }

    /** Forgets the hub and the device key, to pair anew. */
    fun forget() {
        listOf(ENTRIES, ENTRY_CURRENT, DEVICE, TOKEN).forEach { store[it] = null }
        list = emptyList()
        key.delete()
        _standing.value = Standing.Unpaired
    }

    private fun signedIn(entry: EntryRef, signIn: SignIn) {
        save(listOf(entry))
        use(entry)
        store[DEVICE] = signIn.device.name
        store[TOKEN] = signIn.token
        _standing.value = Standing.SignedIn(Hub(this), signIn.device.name)
    }

    private companion object {
        const val HUB_URL = "hub_url"
        const val HUB_KEY = "hub_key"
        const val ENTRIES = "entries"
        const val ENTRY_CURRENT = "entry_current"
        const val DEVICE = "device"
        const val TOKEN = "token"

        fun message(kind: String, id: String, challenge: ByteString) =
            "$kind\n$id\n${b64url(challenge.toByteArray())}".toByteArray()

        fun b64url(bytes: ByteArray): String = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)

        fun json(entries: List<EntryRef>): String = JSONArray(
            entries.map {
                JSONObject().put("id", it.id).put("title", it.title).put("origin", it.origin)
                    .put("key", Base64.getEncoder().encodeToString(it.key.toByteArray()))
            },
        ).toString()

        fun entries(json: String): List<EntryRef> = JSONArray(json).let { a ->
            List(a.length()) { i ->
                a.getJSONObject(i).run {
                    EntryRef(getString("id"), getString("title"), getString("origin"), ByteString.copyFrom(Base64.getDecoder().decode(getString("key"))))
                }
            }
        }
    }
}
