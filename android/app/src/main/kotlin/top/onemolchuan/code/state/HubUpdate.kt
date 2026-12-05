package top.onemolchuan.code.state

import com.connectrpc.Code
import com.connectrpc.ConnectException
import trizano.hub.v1.HubUpdate
import trizano.hub.v1.Node
import top.onemolchuan.code.BuildConfig
import top.onemolchuan.code.update.isNewerVersion

const val HUB_MANUAL_UPGRADE_CMD =
    "curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh"

/** True when the connected hub reports a release version older than this Android app. */
fun isHubOlderThanApp(
    hubUpdate: HubUpdate?,
    appVersion: String = BuildConfig.VERSION_NAME,
): Boolean {
    return hubUpdate != null && isNewerVersion(hubUpdate.currentVersion, appVersion)
}

/**
 * True when the hub needs an upgrade for any of the three reasons:
 * 1. The hub found a newer GitHub release (`availableVersion` non-empty);
 * 2. The hub is older than this Android app;
 * 3. The hub is too old to implement `HubService` (`hubTooOld`).
 */
fun hubNeedsUpgrade(
    hubUpdate: HubUpdate?,
    hubTooOld: Boolean,
    appVersion: String = BuildConfig.VERSION_NAME,
): Boolean =
    hubTooOld ||
        hubUpdate?.availableVersion?.isNotBlank() == true ||
        isHubOlderThanApp(hubUpdate, appVersion)

/** True when the hub is older than this app or lacks `HubService`, so new features may fail. */
fun hubUpgradeUrgent(
    hubUpdate: HubUpdate?,
    hubTooOld: Boolean,
    appVersion: String = BuildConfig.VERSION_NAME,
): Boolean = hubTooOld || isHubOlderThanApp(hubUpdate, appVersion)

fun AppState.hubNeedsUpgrade(appVersion: String = BuildConfig.VERSION_NAME): Boolean =
    hubNeedsUpgrade(hubUpdate, hubTooOld, appVersion)

fun AppState.hubUpgradeUrgent(appVersion: String = BuildConfig.VERSION_NAME): Boolean =
    hubUpgradeUrgent(hubUpdate, hubTooOld, appVersion)

fun AppState.isHubRestarting(): Boolean =
    stream != Stream.LIVE && (hubUpdate?.upgrading == true || upgradingTo != null)

/** True while the hub downloads and installs an upgrade, before it restarts. */
fun AppState.isHubUpgrading(): Boolean =
    !isHubRestarting() && (hubUpdate?.upgrading == true || (upgradingTo != null && hubUpdate?.upgradeError.isNullOrEmpty()))

/** Formats an exception for display, turning Connect `Unimplemented` into an upgrade hint. */
fun formatConnectError(e: Exception, node: Node? = null): String = when (e) {
    is ConnectException -> if (e.code == Code.UNIMPLEMENTED) {
        if (node != null) {
            val label = node.title.ifBlank { nodeIdOf(node.name) }
            val ver = node.info.version.takeIf { it.isNotBlank() }?.let { "（$it）" }.orEmpty()
            "$label 上的节点版本过旧$ver，还不支持这个功能"
        } else {
            "Hub 版本过旧，还不支持这个功能"
        }
    } else {
        e.message ?: e.code.codeName
    }
    else -> e.message ?: e.javaClass.simpleName
}
