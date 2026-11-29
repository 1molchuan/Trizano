package top.onemolchuan.code.ui

import android.graphics.BitmapFactory
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.Face
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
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

/** The two waves of the app icon. */
@Composable
fun Logo(size: Dp = 22.dp) {
    Box(Modifier.size(size).clip(RoundedCornerShape(size * 0.22f)).background(Color(0xFF0E7C86))) {
        Canvas(Modifier.size(size)) {
            val unit = this.size.width / 64f
            fun wave(y: Float, alpha: Float) {
                val path = Path().apply {
                    moveTo(14 * unit, y * unit)
                    cubicTo(20 * unit, (y - 10) * unit, 26 * unit, (y - 10) * unit, 32 * unit, y * unit)
                    cubicTo(38 * unit, (y + 10) * unit, 44 * unit, (y + 10) * unit, 50 * unit, y * unit)
                }
                drawPath(path, Color.White.copy(alpha = alpha), style = Stroke(width = 5 * unit, cap = StrokeCap.Round))
            }
            wave(42f, 1f)
            wave(26f, 0.55f)
        }
    }
}

@Composable
fun Dot(color: Color, size: Dp = 7.dp) {
    Canvas(Modifier.size(size)) { drawCircle(color, radius = this.size.minDimension / 2, center = Offset(this.size.width / 2, this.size.height / 2)) }
}

/** The mark of each agent, colored like the web client's. */
@Composable
fun AgentGlyph(agent: String, size: Dp = 16.dp) {
    val (icon, tint) = when (agent) {
        "claude" -> Icons.Filled.Star to Color(0xFFD97757)
        "codex" -> Icons.Filled.Build to MaterialTheme.colorScheme.onSurface
        else -> Icons.Filled.Face to MaterialTheme.colorScheme.primary
    }
    Icon(icon, contentDescription = agent, tint = tint, modifier = Modifier.size(size))
}

/** Running, waiting for an answer, or failed. */
@Composable
fun SessionIndicator(session: Session) {
    when {
        session.attention -> Dot(LocalExtra.current.warning)
        session.state == SessionState.SESSION_STATE_RUNNING -> CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
        session.state == SessionState.SESSION_STATE_FAILED -> Dot(MaterialTheme.colorScheme.error)
        else -> {}
    }
}

/** "刚刚", "5 分钟前", "3 小时前", or the date. */
fun ago(time: Timestamp, now: Long = System.currentTimeMillis()): String {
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
