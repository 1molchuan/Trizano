package top.onemolchuan.code.state

import com.connectrpc.Code
import com.connectrpc.ConnectException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import trizano.hub.v1.hubUpdate
import trizano.hub.v1.node
import trizano.node.v1.nodeInfo

class HubUpdateTest {
    @Test
    fun hubNeedsUpgradeCoversAllThreeCases() {
        // 1. Hub found a newer GitHub release.
        val available = hubUpdate {
            currentVersion = "0.12.0"
            availableVersion = "0.12.1"
        }
        assertTrue(hubNeedsUpgrade(available, hubTooOld = false, appVersion = "0.12.0"))
        assertFalse(hubUpgradeUrgent(available, hubTooOld = false, appVersion = "0.12.0"))

        // 2. Hub is older than the Android app, even before checking GitHub.
        val olderThanApp = hubUpdate { currentVersion = "0.11.0" }
        assertTrue(hubNeedsUpgrade(olderThanApp, hubTooOld = false, appVersion = "0.12.0"))
        assertTrue(hubUpgradeUrgent(olderThanApp, hubTooOld = false, appVersion = "0.12.0"))

        // 3. Hub is too old to implement HubService (GetHubUpdate returned Unimplemented).
        assertTrue(hubNeedsUpgrade(hubUpdate = null, hubTooOld = true, appVersion = "0.12.0"))
        assertTrue(hubUpgradeUrgent(hubUpdate = null, hubTooOld = true, appVersion = "0.12.0"))
    }

    @Test
    fun hubNeedsUpgradeIsFalseWhenUpToDateNewerDevOrUnloaded() {
        val same = hubUpdate { currentVersion = "0.12.0" }
        assertFalse(hubNeedsUpgrade(same, hubTooOld = false, appVersion = "0.12.0"))

        val hubNewer = hubUpdate { currentVersion = "0.12.1" }
        assertFalse(hubNeedsUpgrade(hubNewer, hubTooOld = false, appVersion = "0.12.0"))

        val devHub = hubUpdate { currentVersion = "dev" }
        assertFalse(hubNeedsUpgrade(devHub, hubTooOld = false, appVersion = "0.12.0"))

        assertFalse(hubNeedsUpgrade(hubUpdate = null, hubTooOld = false, appVersion = "0.12.0"))
    }

    @Test
    fun formatConnectErrorExplainsUnimplementedForHubAndNode() {
        val err = ConnectException(Code.UNIMPLEMENTED, message = "HTTP 404")

        assertEquals("Hub 版本过旧，还不支持这个功能", formatConnectError(err))

        val oldNode = node {
            name = "nodes/worker-1"
            title = "worker-1"
            info = nodeInfo { version = "0.10.0" }
        }
        assertEquals("worker-1 上的节点版本过旧（0.10.0），还不支持这个功能", formatConnectError(err, oldNode))

        val nodeWithoutVersion = node {
            name = "nodes/worker-1"
            title = "worker-1"
        }
        assertEquals("worker-1 上的节点版本过旧，还不支持这个功能", formatConnectError(err, nodeWithoutVersion))

        val other = ConnectException(Code.PERMISSION_DENIED, message = "denied")
        assertEquals("denied", formatConnectError(other, oldNode))
    }
}
