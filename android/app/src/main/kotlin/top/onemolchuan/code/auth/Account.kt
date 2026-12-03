package top.onemolchuan.code.auth

import com.connectrpc.getOrThrow
import com.google.protobuf.ByteString
import kotlinx.coroutines.CancellationException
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

    private val _entries = MutableStateFlow(store[ENTRIES]?.let(::entries) ?: emptyList())
    val entries: StateFlow<List<EntryRef>> = _entries.asStateFlow()

    override val list: List<EntryRef> get() = _entries.value

    private val _currentEntry = MutableStateFlow(
        store[ENTRY_CURRENT]?.let { k ->
            val key = ByteString.copyFrom(Base64.getDecoder().decode(k))
            _entries.value.first { it.key == key }
        },
    )
    val currentEntry: StateFlow<EntryRef?> = _currentEntry.asStateFlow()

    override val current: EntryRef get() = _currentEntry.value!!

    override val token: String? get() = store[TOKEN]

    private val _standing = MutableStateFlow(initialStanding())
    val standing: StateFlow<Standing> = _standing.asStateFlow()

    private fun initialStanding(): Standing {
        val device = store[DEVICE] ?: return Standing.Unpaired
        return if (store[TOKEN] == null) Standing.Locked(current.origin) else Standing.SignedIn(Hub(this), device)
    }

    override fun use(entry: EntryRef) {
        store[ENTRY_CURRENT] = Base64.getEncoder().encodeToString(entry.key.toByteArray())
        _currentEntry.value = entry
    }

    /**
     * Takes the entries an entry listed in their order. An entry the phone
     * already knows keeps the address the phone reaches it at, and the one in
     * use stays, first, when not listed: an entry without an origin is not.
     */
    override fun listed(entries: List<Entry>) {
        val cur = current
        val known = list.associateBy { it.key }
        val fresh = entries.map { EntryRef(it.name.removePrefix("entries/"), it.title, known[it.publicKey]?.origin ?: it.origin, it.publicKey) }
        val next = if (fresh.any { it.key == cur.key }) fresh else listOf(cur) + fresh
        save(next)
        _currentEntry.value = next.first { it.key == cur.key }
    }

    override fun renewed(sent: String, token: String) {
        synchronized(this) {
            // A ticket dropped meanwhile stays dropped, and of tickets renewed at once the first wins.
            if (store[TOKEN] == sent) store[TOKEN] = token
        }
    }

    private fun save(entries: List<EntryRef>) {
        store[ENTRIES] = json(entries)
        _entries.value = entries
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

    /** Signs in again with the device key, trying entries in order from the one in use. */
    suspend fun login() {
        val all = list
        val from = all.indexOfFirst { it.key == current.key }
        val order = List(all.size) { all[(from + it) % all.size] }
        var lastError: Exception? = null
        for (entry in order) {
            val auth = authAt(entry.origin)
            val start = try {
                hello(auth, entry.key)
                auth.startLogin(startLoginRequest { device = store[DEVICE]!! }).getOrThrow()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e
                continue
            }
            val signature = key.sign(message("molchuan-login-v1", start.login, start.challenge), "登录 hub")
            val signIn = try {
                auth.finishLogin(finishLoginRequest {
                    login = start.login
                    this.signature = ByteString.copyFrom(signature)
                }).getOrThrow().signIn
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e
                continue
            }
            if (entry != current) use(entry)
            store[TOKEN] = signIn.token
            _standing.value = Standing.SignedIn(Hub(this), signIn.device.name)
            return
        }
        throw lastError!!
    }

    /** Ends the sign-in; the device stays paired. */
    suspend fun logout() {
        (standing.value as? Standing.SignedIn)?.hub?.auth?.logout(logoutRequest {})
        dropToken()
    }

    /** Every entry the phone reached refused the ticket: it expired or the device was removed. */
    fun refused() = dropToken()

    private fun dropToken() {
        store[TOKEN] = null
        _standing.value = Standing.Locked(current.origin)
    }

    /** Forgets the hub and the device key, to pair anew. */
    fun forget() {
        listOf(ENTRIES, ENTRY_CURRENT, DEVICE, TOKEN).forEach { store[it] = null }
        _entries.value = emptyList()
        _currentEntry.value = null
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
