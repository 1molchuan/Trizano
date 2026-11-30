package top.onemolchuan.code

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.onemolchuan.code.ui.CLAWD_NAP_AFTER_MS
import top.onemolchuan.code.ui.ClawdPose
import top.onemolchuan.code.ui.agentProductName
import top.onemolchuan.code.ui.agentShortName
import top.onemolchuan.code.ui.canonicalAgentId
import top.onemolchuan.code.ui.clawdPose
import top.onemolchuan.code.ui.compactModelLabel
import top.onemolchuan.code.ui.isClaudeAgent

class AgentBrandTest {
    @Test
    fun canonicalAndProductNamesMapRealBrands() {
        assertEquals("antigravity", canonicalAgentId("agy"))
        assertEquals("Antigravity", agentProductName("agy"))
        assertEquals("Antigravity", agentProductName("antigravity"))
        assertEquals("Claude Code", agentProductName("claude"))
        assertEquals("Claude", agentShortName("claude"))
        assertEquals("Codex", agentProductName("codex"))
        assertEquals("Gemini", agentProductName("gemini"))
        assertEquals("OpenCode", agentProductName("opencode"))
        assertEquals("Copilot", agentProductName("copilot"))
        assertEquals("Cursor Agent", agentProductName("cursor", "Cursor Agent"))
        assertEquals("Aider", agentProductName("aider"))
        assertTrue(isClaudeAgent("claude"))
        assertFalse(isClaudeAgent("agy"))
        assertFalse(isClaudeAgent("codex"))
    }

    @Test
    fun clawdPoseFollowsSessionLifecycle() {
        assertEquals(ClawdPose.SNOOZE, clawdPose(online = false, working = true, waiting = true, warming = true, idleMs = 0))
        assertEquals(ClawdPose.WALK, clawdPose(online = true, working = true, waiting = true, warming = false, idleMs = 0))
        assertEquals(ClawdPose.LAPTOP, clawdPose(online = true, working = true, waiting = false, warming = true, idleMs = 0))
        assertEquals(ClawdPose.STRETCH, clawdPose(online = true, working = false, waiting = false, warming = true, idleMs = 0))
        assertEquals(ClawdPose.SNOOZE, clawdPose(online = true, working = false, waiting = false, warming = false, idleMs = CLAWD_NAP_AFTER_MS))
        assertEquals(ClawdPose.STAND, clawdPose(online = true, working = false, waiting = false, warming = false, idleMs = 5_000L))
    }

    @Test
    fun compactModelLabelStripsVendorAndDateSuffixes() {
        assertEquals("sonnet-4-5", compactModelLabel("claude-sonnet-4-5-20250929"))
        assertEquals("gpt-5", compactModelLabel("openai/gpt-5"))
        assertEquals("", compactModelLabel("default"))
    }
}
