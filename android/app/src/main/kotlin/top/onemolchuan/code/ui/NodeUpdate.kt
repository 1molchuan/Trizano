package top.onemolchuan.code.ui

import molchuan.hub.v1.Node
import molchuan.hub.v1.NodeKind
import molchuan.hub.v1.NodeState

/**
 * What an online node running another build than the hub's waits for, or
 * null: the hub replaces the daemon of a local or ssh node as soon as no turn
 * runs there; a reverse node is updated by hand.
 */
internal fun pendingUpdate(node: Node): String? {
    if (node.state != NodeState.NODE_STATE_ONLINE || node.pendingBuild.isBlank()) return null
    return if (node.kind == NodeKind.NODE_KIND_REVERSE) {
        "节点程序有新版本 ${node.pendingBuild}，需要在这台机器上手动更新"
    } else {
        "节点程序有新版本 ${node.pendingBuild}，进行中的对话结束后自动更新"
    }
}
