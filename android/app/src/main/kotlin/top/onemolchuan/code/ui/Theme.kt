package top.onemolchuan.code.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

/** The web client's palette: neutral surfaces and the brand teal. */
private val light = lightColorScheme(
    primary = Color(0xFF0E7C86),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFE0F2F3),
    onPrimaryContainer = Color(0xFF0B5C63),
    // Selected chips: the brand's light tint, as the web client's.
    secondaryContainer = Color(0xFFE0F2F3),
    onSecondaryContainer = Color(0xFF0B5C63),
    background = Color.White,
    onBackground = Color(0xFF18181B),
    surface = Color.White,
    onSurface = Color(0xFF18181B),
    surfaceVariant = Color(0xFFF4F4F5),
    onSurfaceVariant = Color(0xFF71717A),
    surfaceContainer = Color(0xFFFAFAFA),
    surfaceContainerHigh = Color(0xFFF4F4F5),
    outline = Color(0xFFE4E4E7),
    outlineVariant = Color(0xFFEDEDEF),
    error = Color(0xFFDC2626),
)

private val dark = darkColorScheme(
    primary = Color(0xFF3DB5BF),
    onPrimary = Color(0xFF00282C),
    primaryContainer = Color(0xFF0B3F44),
    onPrimaryContainer = Color(0xFFB9E9ED),
    secondaryContainer = Color(0xFF0B3F44),
    onSecondaryContainer = Color(0xFFB9E9ED),
    background = Color(0xFF16181C),
    onBackground = Color(0xFFE6E6E9),
    surface = Color(0xFF16181C),
    onSurface = Color(0xFFE6E6E9),
    surfaceVariant = Color(0xFF1F2227),
    onSurfaceVariant = Color(0xFFA1A1AA),
    surfaceContainer = Color(0xFF1B1D22),
    surfaceContainerHigh = Color(0xFF22252B),
    outline = Color(0xFF2E3238),
    outlineVariant = Color(0xFF262A30),
    error = Color(0xFFF87171),
)

/** Colors the Material scheme has no slot for. */
@Immutable
data class Extra(val success: Color, val warning: Color, val diffAdd: Color, val diffRemove: Color)

val LocalExtra = staticCompositionLocalOf { Extra(Color.Green, Color.Yellow, Color.Green, Color.Red) }

private val typography = Typography().run {
    copy(
        titleLarge = titleLarge.copy(fontSize = 20.sp, fontWeight = FontWeight.SemiBold),
        titleMedium = titleMedium.copy(fontSize = 16.sp, fontWeight = FontWeight.SemiBold),
        bodyLarge = bodyLarge.copy(fontSize = 15.sp, lineHeight = 22.sp),
        bodyMedium = bodyMedium.copy(fontSize = 14.sp, lineHeight = 20.sp),
        labelMedium = labelMedium.copy(fontSize = 12.sp),
    )
}

val Mono = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.5.sp, lineHeight = 18.sp)

@Composable
fun MolchuanTheme(content: @Composable () -> Unit) {
    val isDark = isSystemInDarkTheme()
    val extra = if (isDark) {
        Extra(Color(0xFF34D399), Color(0xFFFBBF24), Color(0xFF1F3B2C), Color(0xFF45252A))
    } else {
        Extra(Color(0xFF10B981), Color(0xFFD97706), Color(0xFFE6F4EA), Color(0xFFFCE8E8))
    }
    androidx.compose.runtime.CompositionLocalProvider(LocalExtra provides extra) {
        MaterialTheme(colorScheme = if (isDark) dark else light, typography = typography, content = content)
    }
}
