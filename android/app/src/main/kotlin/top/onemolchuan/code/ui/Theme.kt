package top.onemolchuan.code.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

/** Clean Codex-inspired light palette with subtle cool-neutral mist ground and crisp elevated white cards. */
private val light = lightColorScheme(
    primary = Color(0xFF2563EB),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFEAF1FF),
    onPrimaryContainer = Color(0xFF1D4ED8),
    secondaryContainer = Color(0xFFEAF1FF),
    onSecondaryContainer = Color(0xFF1D4ED8),
    background = Color(0xFFF5F6F8),
    onBackground = Color(0xFF141518),
    surface = Color(0xFFF5F6F8),
    onSurface = Color(0xFF141518),
    surfaceVariant = Color(0xFFEBEEF3),
    onSurfaceVariant = Color(0xFF646C79),
    surfaceContainer = Color(0xFFFFFFFF),
    surfaceContainerHigh = Color(0xFFE6EAF2),
    outline = Color(0xFFD9DFE9),
    outlineVariant = Color(0xFFE6EAF2),
    error = Color(0xFFDC2626),
)

/** Deep Codex obsidian dark palette with tactile elevated cards and calm contrast. */
private val dark = darkColorScheme(
    primary = Color(0xFF5B8EF4),
    onPrimary = Color(0xFF0A1629),
    primaryContainer = Color(0xFF1B2B4B),
    onPrimaryContainer = Color(0xFFD6E4FF),
    secondaryContainer = Color(0xFF1B2B4B),
    onSecondaryContainer = Color(0xFFD6E4FF),
    background = Color(0xFF111215),
    onBackground = Color(0xFFF1F3F7),
    surface = Color(0xFF111215),
    onSurface = Color(0xFFF1F3F7),
    surfaceVariant = Color(0xFF21242C),
    onSurfaceVariant = Color(0xFF939AA8),
    surfaceContainer = Color(0xFF191B21),
    surfaceContainerHigh = Color(0xFF252933),
    outline = Color(0xFF2E3340),
    outlineVariant = Color(0xFF222630),
    error = Color(0xFFF87171),
)

/** Extended tactile surface, brand, and status tokens beyond Material3's base slots. */
@Immutable
data class Extra(
    val isDark: Boolean,
    val success: Color,
    val warning: Color,
    val diffAdd: Color,
    val diffRemove: Color,
    val raised: Color,
    val sheet: Color,
    val chip: Color,
    val bubble: Color,
    val bubbleText: Color,
    val ring: Color,
    val rule: Color,
    val clay: Color,
    val clayEmphasized: Color,
    val shimmerInk: Color,
    val shimmerPeak: Color,
)

private val lightExtra = Extra(
    isDark = false,
    success = Color(0xFF10B981),
    warning = Color(0xFFD97706),
    diffAdd = Color(0xFFE6F4EA),
    diffRemove = Color(0xFFFCE8E8),
    raised = Color(0xFFFFFFFF),
    sheet = Color(0xFFF5F6F8),
    chip = Color(0xFFECEFF4),
    bubble = Color(0xFFEAF1FF),
    bubbleText = Color(0xFF141518),
    ring = Color(0x18141518),
    rule = Color(0x12141518),
    clay = ClaudeClay,
    clayEmphasized = ClaudeClayDeep,
    shimmerInk = Color(0xFF606875),
    shimmerPeak = Color(0xFF141518),
)

private val darkExtra = Extra(
    isDark = true,
    success = Color(0xFF34D399),
    warning = Color(0xFFFBBF24),
    diffAdd = Color(0xFF183629),
    diffRemove = Color(0xFF3F2026),
    raised = Color(0xFF1A1C22),
    sheet = Color(0xFF14161B),
    chip = Color(0xFF222630),
    bubble = Color(0xFF1F2F4C),
    bubbleText = Color(0xFFF3F6FC),
    ring = Color(0x1EFFFFFF),
    rule = Color(0x14FFFFFF),
    clay = ClaudeClay,
    clayEmphasized = Color(0xFFC96846),
    shimmerInk = Color(0xFF939AA8),
    shimmerPeak = Color(0xFFF7F9FC),
)

val LocalExtra = staticCompositionLocalOf { lightExtra }

private val typography = Typography().run {
    copy(
        titleLarge = titleLarge.copy(fontSize = 21.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.2).sp),
        titleMedium = titleMedium.copy(fontSize = 16.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.1).sp),
        titleSmall = titleSmall.copy(fontSize = 14.sp, fontWeight = FontWeight.SemiBold),
        bodyLarge = bodyLarge.copy(fontSize = 15.sp, lineHeight = 22.5.sp),
        bodyMedium = bodyMedium.copy(fontSize = 14.sp, lineHeight = 20.sp),
        bodySmall = bodySmall.copy(fontSize = 12.5.sp, lineHeight = 17.sp),
        labelLarge = labelLarge.copy(fontSize = 13.sp, fontWeight = FontWeight.Medium),
        labelMedium = labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
        labelSmall = labelSmall.copy(fontSize = 11.sp),
    )
}

val Mono = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.5.sp, lineHeight = 18.sp)

@Composable
fun MolchuanTheme(content: @Composable () -> Unit) {
    val isDark = isSystemInDarkTheme()
    val extra = if (isDark) darkExtra else lightExtra
    CompositionLocalProvider(LocalExtra provides extra) {
        MaterialTheme(
            colorScheme = if (isDark) dark else light,
            typography = typography,
            content = content,
        )
    }
}
