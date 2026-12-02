package top.onemolchuan.code.ui

import molchuan.hub.v1.Node
import molchuan.hub.v1.NodeKind
import molchuan.hub.v1.NodeState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class NodeUpdateTest {
    private fun node(state: NodeState, kind: NodeKind, pending: String): Node =
        Node.newBuilder().setState(state).setKind(kind).setPendingBuild(pending).build()

    @Test
    fun localAndSshNodesUpdateOnceTheirTurnsEnd() {
        assertEquals(
            "节点程序有新版本 13a8e8e1ab69，进行中的对话结束后自动更新",
            pendingUpdate(node(NodeState.NODE_STATE_ONLINE, NodeKind.NODE_KIND_SSH, "13a8e8e1ab69")),
        )
    }

    @Test
    fun reverseNodesUpdateByHand() {
        assertEquals(
            "节点程序有新版本 13a8e8e1ab69，需要在这台机器上手动更新",
            pendingUpdate(node(NodeState.NODE_STATE_ONLINE, NodeKind.NODE_KIND_REVERSE, "13a8e8e1ab69")),
        )
    }

    @Test
    fun nothingForCurrentOrOfflineNodes() {
        assertNull(pendingUpdate(node(NodeState.NODE_STATE_ONLINE, NodeKind.NODE_KIND_SSH, "")))
        assertNull(pendingUpdate(node(NodeState.NODE_STATE_CONNECTING, NodeKind.NODE_KIND_SSH, "13a8e8e1ab69")))
    }
}
