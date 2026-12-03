package top.onemolchuan.code.ui

import molchuan.hub.v1.Node
import molchuan.hub.v1.NodeState

/**
 * What an online node running another build than the hub's waits for, or
 * null: the entry only sets pending_build when it will update the node once
 * its running turns end.
 */
internal fun pendingUpdate(node: Node): String? {
    if (node.state != NodeState.NODE_STATE_ONLINE || node.pendingBuild.isBlank()) return null
    return "节点有新版本（${node.pendingBuild}），当前对话结束后自动更新"
}
