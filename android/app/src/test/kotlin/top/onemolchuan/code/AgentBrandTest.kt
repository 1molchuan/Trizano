package top.onemolchuan.code

import androidx.compose.ui.graphics.Color
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.onemolchuan.code.ui.AppearanceConfig
import top.onemolchuan.code.ui.CLAWD_NAP_AFTER_MS
import top.onemolchuan.code.ui.SurfacePreset
import top.onemolchuan.code.ui.ThemeMode
import top.onemolchuan.code.ui.agentBadgeColor
import top.onemolchuan.code.ui.agentProductName
import top.onemolchuan.code.ui.agentShortName
import top.onemolchuan.code.ui.canonicalAgentId
import top.onemolchuan.code.ui.clawdPose
import top.onemolchuan.code.ui.compactModelLabel
import top.onemolchuan.code.ui.contrastForeground
import top.onemolchuan.code.ui.isClaudeAgent
import top.onemolchuan.code.ui.isDarkSurface
import top.onemolchuan.code.ui.normalizeHexColor
import top.onemolchuan.code.ui.parseAllBrandPathNodes
import top.onemolchuan.code.ui.resolveTheme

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
    fun issue10AgentsMapCanonicalNamesAndShortNames() {
        assertEquals("kimi", canonicalAgentId("kimi"))
        assertEquals("Kimi Code", agentProductName("kimi"))
        assertEquals("Kimi", agentShortName("kimi"))

        assertEquals("grok", canonicalAgentId("grok"))
        assertEquals("Grok Build", agentProductName("grok"))
        assertEquals("Grok", agentShortName("grok"))

        assertEquals("pi", canonicalAgentId("pi"))
        assertEquals("Pi", agentProductName("pi"))
        assertEquals("Pi", agentShortName("pi"))

        assertEquals("omp", canonicalAgentId("omp"))
        assertEquals("oh-my-pi", agentProductName("omp"))
        assertEquals("omp", agentShortName("omp"))

        assertEquals("hermes", canonicalAgentId("hermes"))
        assertEquals("Hermes Agent", agentProductName("hermes"))
        assertEquals("Hermes", agentShortName("hermes"))

        assertEquals("zcode", canonicalAgentId("zcode"))
        assertEquals("ZCode", agentProductName("zcode"))
        assertEquals("ZCode", agentShortName("zcode"))
    }

    @Test
    fun unknownAgentFallbackColorMatchesWeb() {
        // Exact FNV-1a 32-bit palette parity with web/src/components/AgentIcon.tsx.
        assertEquals(Color(0xFF4F46E5), agentBadgeColor("cursor"))
        assertEquals(Color(0xFF0F766E), agentBadgeColor("aider"))
        assertEquals(Color(0xFFDB2777), agentBadgeColor("my-acp-bot"))
        assertEquals(Color(0xFF2563EB), agentBadgeColor("custom_agent"))

        // Every bundled brand SVG path parses cleanly via Compose PathParser.
        val parsed = parseAllBrandPathNodes()
        for ((name, count) in parsed) {
            assertTrue("Expected non-empty path nodes for $name", count > 0)
        }
    }

    @Test
    fun clawdPoseFollowsSessionLifecycle() {
        assertEquals("snooze", clawdPose(online = false, working = true, waiting = true, warming = true, idleMs = 0))
        assertEquals("walk", clawdPose(online = true, working = true, waiting = true, warming = false, idleMs = 0))
        assertEquals("laptop", clawdPose(online = true, working = true, waiting = false, warming = true, idleMs = 0))
        assertEquals("stretch", clawdPose(online = true, working = false, waiting = false, warming = true, idleMs = 0))
        assertEquals("snooze", clawdPose(online = true, working = false, waiting = false, warming = false, idleMs = CLAWD_NAP_AFTER_MS))
        assertEquals("stand", clawdPose(online = true, working = false, waiting = false, warming = false, idleMs = 5_000L))
    }

    @Test
    fun compactModelLabelStripsVendorAndDateSuffixes() {
        assertEquals("sonnet-4-5", compactModelLabel("claude-sonnet-4-5-20250929"))
        assertEquals("gpt-5", compactModelLabel("openai/gpt-5"))
        assertEquals("", compactModelLabel("default"))
    }

    @Test
    fun darkAndBlackBackgroundsAlwaysUsePureWhiteForeground() {
        assertEquals("#000000", normalizeHexColor("#000"))
        assertEquals("#2563EB", normalizeHexColor("2563eb"))
        assertNull(normalizeHexColor("xyz"))

        assertTrue(isDarkSurface(Color.Black))
        assertFalse(isDarkSurface(Color.White))
        assertEquals(Color.White, contrastForeground(Color.Black))
        assertEquals(Color(0xFF111318), contrastForeground(Color.White))

        val oled = resolveTheme(
            AppearanceConfig(mode = ThemeMode.DARK, preset = SurfacePreset.OLED),
            systemDark = false,
        )
        assertTrue(oled.isDark)
        assertEquals(Color.Black, oled.colorScheme.background)
        assertEquals(Color.White, oled.colorScheme.onBackground)
        assertEquals(Color.White, oled.colorScheme.onSurface)
        assertEquals(Color.White, oled.extra.bubbleText)

        // Even when system/mode is Light, choosing a custom black background forces pure white text.
        val customBlack = resolveTheme(
            AppearanceConfig(mode = ThemeMode.LIGHT, customBackgroundHex = "#000000", customAccentHex = "#D97757"),
            systemDark = false,
        )
        assertTrue(customBlack.isDark)
        assertEquals(Color.White, customBlack.colorScheme.onBackground)
        assertEquals(Color.White, customBlack.colorScheme.onSurface)
        assertEquals(Color.White, customBlack.colorScheme.onPrimary)

        val customLight = resolveTheme(
            AppearanceConfig(mode = ThemeMode.DARK, customBackgroundHex = "#FFFFFF", customAccentHex = "#FACC15"),
            systemDark = true,
        )
        assertFalse(customLight.isDark)
        assertEquals(Color(0xFF111318), customLight.colorScheme.onBackground)
        assertEquals(Color(0xFF111318), customLight.colorScheme.onPrimary)
    }
}
