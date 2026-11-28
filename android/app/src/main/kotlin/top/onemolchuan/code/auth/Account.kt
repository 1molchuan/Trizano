package top.onemolchuan.code.auth

import com.connectrpc.Code
import com.connectrpc.ConnectException
import com.connectrpc.getOrThrow
import com.google.protobuf.ByteString
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import molchuan.hub.v1.HelloResponse
import molchuan.hub.v1.PairingState
import molchuan.hub.v1.SignIn
import molchuan.hub.v1.awaitPairingRequest
import molchuan.hub.v1.finishLoginRequest
import molchuan.hub.v1.finishPairingRequest
import molchuan.hub.v1.helloRequest
import molchuan.hub.v1.logoutRequest
import molchuan.hub.v1.startLoginRequest
import molchuan.hub.v1.startPairingRequest
import top.onemolchuan.code.net.Hub
import java.security.KeyFactory
import java.security.SecureRandom
import java.security.Signature
import java.security.spec.X509EncodedKeySpec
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
 * This phone's place with its hub: the hub's address and pinned identity
 * key, the device's name and its token, kept in store.
 */
class Account(private val store: Settings, private val key: Signer) {
    private val _standing = MutableStateFlow(initialStanding())
    val standing: StateFlow<Standing> = _standing.asStateFlow()

    private fun initialStanding(): Standing {
        val url = store[HUB_URL] ?: return Standing.Unpaired
        val device = store[DEVICE] ?: return Standing.Unpaired
        return if (store[TOKEN] == null) Standing.Locked(url) else Standing.SignedIn(hub(url), device)
    }

    private fun hub(url: String) = Hub(url) { store[TOKEN] }

    /**
     * Pairs with the hub at url: shows the pairing code through onCode, signs
     * the hub's challenge once the person unlocks the device key, and waits
     * for the owner to approve.
     */
    suspend fun pair(url: String, title: String, onCode: (String) -> Unit, onProven: () -> Unit) {
        val hub = Hub(url) { null }
        val hello = hello(hub, pinned = null)
        val start = hub.auth.startPairing(startPairingRequest {
            this.title = title
            deviceKey = ByteString.copyFrom(key.publicKey())
        }).getOrThrow()
        onCode(start.code)
        val signature = key.sign(message("molchuan-pair-v1", start.pairing, start.challenge), "确认与 hub 配对")
        hub.auth.finishPairing(finishPairingRequest {
            pairing = start.pairing
            this.signature = ByteString.copyFrom(signature)
        }).getOrThrow()
        onProven()
        while (true) {
            val res = hub.auth.awaitPairing(awaitPairingRequest { pairing = start.pairing }).getOrThrow()
            when (res.state) {
                PairingState.PAIRING_STATE_APPROVED -> return signedIn(url, hello.publicKey, res.signIn)
                PairingState.PAIRING_STATE_DENIED -> throw IllegalStateException("这次配对被拒绝了")
                PairingState.PAIRING_STATE_EXPIRED -> throw IllegalStateException("配对已过期，请重新开始")
                else -> continue
            }
        }
    }

    /** Signs in again with the device key, after checking the hub is the one paired with. */
    suspend fun login() {
        val url = store[HUB_URL]!!
        val hub = Hub(url) { null }
        hello(hub, pinned = Base64.getDecoder().decode(store[HUB_KEY]!!))
        val start = hub.auth.startLogin(startLoginRequest { device = store[DEVICE]!! }).getOrThrow()
        val signature = key.sign(message("molchuan-login-v1", start.login, start.challenge), "登录 hub")
        val signIn = hub.auth.finishLogin(finishLoginRequest {
            login = start.login
            this.signature = ByteString.copyFrom(signature)
        }).getOrThrow().signIn
        store[TOKEN] = signIn.token
        _standing.value = Standing.SignedIn(hub(url), signIn.device.name)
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
        store[HUB_URL]?.let { _standing.value = Standing.Locked(it) }
    }

    /** Forgets the hub and the device key, to pair anew. */
    fun forget() {
        listOf(HUB_URL, HUB_KEY, DEVICE, TOKEN).forEach { store[it] = null }
        key.delete()
        _standing.value = Standing.Unpaired
    }

    private fun signedIn(url: String, hubKey: ByteString, signIn: SignIn) {
        store[HUB_URL] = url
        store[HUB_KEY] = Base64.getEncoder().encodeToString(hubKey.toByteArray())
        store[DEVICE] = signIn.device.name
        store[TOKEN] = signIn.token
        _standing.value = Standing.SignedIn(hub(url), signIn.device.name)
    }

    /**
     * Has the hub sign a fresh nonce, and checks the signature and, once
     * paired, that the key is the pinned one: the address may change, the
     * hub may not.
     */
    private suspend fun hello(hub: Hub, pinned: ByteArray?): HelloResponse {
        val nonce = ByteArray(32).also { SecureRandom().nextBytes(it) }
        val res = hub.auth.hello(helloRequest { this.nonce = ByteString.copyFrom(nonce) }).getOrThrow()
        val publicKey = res.publicKey.toByteArray()
        val verifier = Signature.getInstance("SHA256withECDSA").apply {
            initVerify(KeyFactory.getInstance("EC").generatePublic(X509EncodedKeySpec(publicKey)))
            update("molchuan-hello-v1\n${b64url(nonce)}\n${res.timestamp}".toByteArray())
        }
        check(verifier.verify(res.signature.toByteArray())) { "hub 的身份签名不对" }
        if (pinned != null) check(pinned.contentEquals(publicKey)) { "这个地址上的 hub 不是配对时的那一台" }
        return res
    }

    private companion object {
        const val HUB_URL = "hub_url"
        const val HUB_KEY = "hub_key"
        const val DEVICE = "device"
        const val TOKEN = "token"

        fun message(kind: String, id: String, challenge: ByteString) =
            "$kind\n$id\n${b64url(challenge.toByteArray())}".toByteArray()

        fun b64url(bytes: ByteArray): String = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
    }
}
