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

/** Trizano 3D regular tetrahedron CT4 emblem (central C + 4 surrounding Tritium T nodes). */
@Composable
fun Logo(size: Dp = 24.dp) {
    val shape = RoundedCornerShape(size * 0.24f)
    Box(
        Modifier
            .size(size)
            .clip(shape)
            .background(
                Brush.linearGradient(
                    colors = listOf(Color(0xFF0E606E), Color(0xFF0A3042), Color(0xFF081421)),
                    start = Offset(0f, 0f),
                    end = Offset(100f, 100f),
                ),
            ),
    ) {
        Canvas(Modifier.size(size)) {
            val u = this.size.width / 64f
            val c = Offset(31.0f * u, 34.2f * u)
            val t0 = Offset(31.5f * u, 10.2f * u)
            val t1 = Offset(11.2f * u, 43.2f * u)
            val t2 = Offset(44.2f * u, 53.2f * u)
            val t3 = Offset(53.2f * u, 29.0f * u)

            // Subtle 3D tetrahedral wireframe edges
            val edgeColor = Color(0xFF7DD3FC)
            drawLine(edgeColor.copy(alpha = 0.28f), t1, t3, strokeWidth = 1.1f * u, cap = StrokeCap.Round)
            for ((a, b) in listOf(t0 to t1, t0 to t2, t0 to t3, t1 to t2, t2 to t3)) {
                drawLine(edgeColor.copy(alpha = 0.50f), a, b, strokeWidth = 1.3f * u, cap = StrokeCap.Round)
            }

            // 4 covalent bonds radiating from center C to 4 Tritium T vertices
            drawLine(Color(0xFF5EEAD4).copy(alpha = 0.72f), c, t3, strokeWidth = 2.0f * u, cap = StrokeCap.Round)
            for (v in listOf(t0, t1, t2)) {
                drawLine(Color(0xFFCCFBF1).copy(alpha = 0.92f), c, v, strokeWidth = 2.5f * u, cap = StrokeCap.Round)
            }

            // Central Carbon (C) core
            drawCircle(Color(0xFF14B8A6), radius = 8.8f * u, center = c)
            drawCircle(Color.White, radius = 8.8f * u, center = c, style = Stroke(width = 1.8f * u))
            drawArc(
                color = Color.White,
                startAngle = 45f,
                sweepAngle = 270f,
                useCenter = false,
                topLeft = Offset((31.2f - 3.9f) * u, (34.2f - 3.9f) * u),
                size = androidx.compose.ui.geometry.Size(7.8f * u, 7.8f * u),
                style = Stroke(width = 2.3f * u, cap = StrokeCap.Round),
            )

            // 4 surrounding Tritium (T) vertex nodes
            fun drawTNode(center: Offset, radius: Float, ringAlpha: Float, letterScale: Float) {
                drawCircle(Color(0xFF0A1F2D), radius = radius * u, center = center)
                drawCircle(
                    Color(0xFF5EEAD4).copy(alpha = ringAlpha),
                    radius = radius * u,
                    center = center,
                    style = Stroke(width = 1.55f * u),
                )
                val hw = 2.3f * letterScale * u
                val topY = center.y - 2.5f * letterScale * u
                val botY = center.y + 2.7f * letterScale * u
                drawLine(Color.White, Offset(center.x - hw, topY), Offset(center.x + hw, topY), strokeWidth = 1.6f * u, cap = StrokeCap.Round)
                drawLine(Color.White, Offset(center.x, topY), Offset(center.x, botY), strokeWidth = 1.6f * u, cap = StrokeCap.Round)
            }

            drawTNode(t3, 5.6f, 0.78f, 0.90f)
            drawTNode(t0, 6.0f, 0.96f, 1.00f)
            drawTNode(t1, 6.1f, 1.00f, 1.00f)
            drawTNode(t2, 6.2f, 1.00f, 1.00f)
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
