package top.onemolchuan.code.ui

import android.graphics.BitmapFactory
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.connectrpc.ConnectException
import com.google.protobuf.Timestamp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import molchuan.node.v1.Session
import molchuan.node.v1.SessionState

val LocalSnackbar = compositionLocalOf<SnackbarHostState> { error("no snackbar host") }

/**
 * Runs a user action and reports its failure in the snackbar, so every
 * button shows why it did not work.
 */
@Composable
fun rememberAttempt(): (title: String, action: suspend () -> Unit) -> Unit {
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    return { title, action ->
        scope.launch {
            try {
                action()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                snackbar.showSnackbar("$title：${reason(e)}")
            }
        }
    }
}

/** What went wrong, in the words the hub or the phone gave. */
fun reason(e: Exception): String = when (e) {
    is ConnectException -> e.message ?: e.code.codeName
    else -> e.message ?: e.javaClass.simpleName
}

/** The two waves of the 1molchuan app emblem. */
@Composable
fun Logo(size: Dp = 24.dp) {
    val shape = RoundedCornerShape(size * 0.28f)
    Box(
        Modifier
            .size(size)
            .clip(shape)
            .background(
                Brush.linearGradient(
                    colors = listOf(Color(0xFF1D4ED8), Color(0xFF3B82F6)),
                    start = Offset(0f, 0f),
                    end = Offset(100f, 100f),
                ),
            ),
    ) {
        Canvas(Modifier.size(size)) {
            val unit = this.size.width / 64f
            fun wave(y: Float, alpha: Float) {
                val path = Path().apply {
                    moveTo(14 * unit, y * unit)
                    cubicTo(20 * unit, (y - 10) * unit, 26 * unit, (y - 10) * unit, 32 * unit, y * unit)
                    cubicTo(38 * unit, (y + 10) * unit, 44 * unit, (y + 10) * unit, 50 * unit, y * unit)
                }
                drawPath(path, Color.White.copy(alpha = alpha), style = Stroke(width = 5.2f * unit, cap = StrokeCap.Round))
            }
            wave(41f, 1f)
            wave(25f, 0.58f)
        }
    }
}

@Composable
fun Dot(color: Color, size: Dp = 7.dp) {
    Canvas(Modifier.size(size)) {
        drawCircle(color, radius = this.size.minDimension / 2, center = Offset(this.size.width / 2, this.size.height / 2))
    }
}

/** Authentic brand mark for any AI agent (Claude starburst, Antigravity emblem, Codex knot, Gemini star, etc.). */
@Composable
fun AgentGlyph(agent: String, size: Dp = 18.dp, modifier: Modifier = Modifier) {
    AgentBrandIcon(agent = agent, size = size, modifier = modifier)
}

/** Running, waiting for an answer, or failed indicator. */
@Composable
fun SessionIndicator(session: Session) {
    val extra = LocalExtra.current
    when {
        session.attention -> WorkingMark(size = 15.dp, color = extra.warning, blocked = true)
        session.state == SessionState.SESSION_STATE_RUNNING -> WorkingMark(
            size = 15.dp,
            color = if (isClaudeAgent(session.agent)) extra.clay else MaterialTheme.colorScheme.primary,
        )
        session.state == SessionState.SESSION_STATE_FAILED -> Dot(MaterialTheme.colorScheme.error, 7.dp)
        else -> {}
    }
}

/** "刚刚", "5 分钟前", "3 小时前", or the date. */
fun ago(time: Timestamp, now: Long = System.currentTimeMillis()): String {
    if (time.seconds <= 0L) return ""
    val seconds = (now / 1000 - time.seconds).coerceAtLeast(0)
    return when {
        seconds < 60 -> "刚刚"
        seconds < 3600 -> "${seconds / 60} 分钟前"
        seconds < 86400 -> "${seconds / 3600} 小时前"
        seconds < 7 * 86400 -> "${seconds / 86400} 天前"
        else -> java.text.SimpleDateFormat("M月d日", java.util.Locale.CHINA).format(java.util.Date(time.seconds * 1000))
    }
}

fun formatBytes(bytes: Long): String = when {
    bytes < 1024 -> "$bytes B"
    bytes < 1024 * 1024 -> String.format(java.util.Locale.US, "%.1f KB", bytes / 1024.0)
    else -> String.format(java.util.Locale.US, "%.1f MB", bytes / (1024.0 * 1024.0))
}

fun decodeSampledBitmap(bytes: ByteArray, maxDim: Int): ImageBitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
    var sample = 1
    while (bounds.outWidth / sample > maxDim || bounds.outHeight / sample > maxDim) sample *= 2
    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
    return BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.asImageBitmap()
}
