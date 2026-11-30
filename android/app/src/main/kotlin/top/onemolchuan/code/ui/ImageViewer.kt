package top.onemolchuan.code.ui

import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import top.onemolchuan.code.net.Hub

private val IMAGE_EXTENSIONS = setOf("png", "jpg", "jpeg", "webp", "gif", "bmp", "ico", "heic", "heif")

/** True when a file path or MIME type represents a bitmap image Android can render natively. */
fun isImagePathOrMime(path: String, mimeType: String = ""): Boolean {
    if (mimeType.lowercase().startsWith("image/") && !mimeType.lowercase().contains("svg")) return true
    val ext = path.substringAfterLast('.', "").lowercase()
    return ext in IMAGE_EXTENSIONS
}

/**
 * Fullscreen black-backdrop image lightbox with smooth pinch-to-zoom (1x–5x), drag-to-pan,
 * and double-tap zoom toggle.
 */
@Composable
fun FullscreenImageDialog(
    title: String,
    bitmap: ImageBitmap,
    onDismiss: () -> Unit,
) {
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black),
        ) {
            Box(
                Modifier
                    .fillMaxSize()
                    .pointerInput(Unit) {
                        detectTransformGestures { _, pan, zoom, _ ->
                            val nextScale = (scale * zoom).coerceIn(1f, 5f)
                            scale = nextScale
                            offset = if (nextScale <= 1.02f) {
                                Offset.Zero
                            } else {
                                Offset(offset.x + pan.x, offset.y + pan.y)
                            }
                        }
                    }
                    .pointerInput(Unit) {
                        detectTapGestures(
                            onDoubleTap = {
                                if (scale > 1.2f) {
                                    scale = 1f
                                    offset = Offset.Zero
                                } else {
                                    scale = 2.5f
                                }
                            },
                        )
                    },
                contentAlignment = Alignment.Center,
            ) {
                Image(
                    bitmap = bitmap,
                    contentDescription = title,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer {
                            scaleX = scale
                            scaleY = scale
                            translationX = offset.x
                            translationY = offset.y
                        },
                )
            }

            // Floating translucent top bar
            Row(
                Modifier
                    .align(Alignment.TopCenter)
                    .fillMaxWidth()
                    .background(Color.Black.copy(alpha = 0.65f))
                    .statusBarsPadding()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                RoundIconBtn(
                    icon = Icons.Filled.Close,
                    contentDescription = "关闭预览",
                    onClick = onDismiss,
                    size = 38.dp,
                    tint = Color.White,
                    containerColor = Color.White.copy(alpha = 0.14f),
                )
                Column(Modifier.weight(1f)) {
                    Text(
                        text = title.ifBlank { "图片预览" },
                        color = Color.White,
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = "${bitmap.width}×${bitmap.height} · %.1fx（双击或双指缩放）".format(scale),
                        color = Color.White.copy(alpha = 0.72f),
                        style = MaterialTheme.typography.labelSmall,
                    )
                }
                if (scale > 1.05f) {
                    RoundIconBtn(
                        icon = Icons.Filled.Refresh,
                        contentDescription = "重置缩放",
                        onClick = {
                            scale = 1f
                            offset = Offset.Zero
                        },
                        size = 36.dp,
                        tint = Color.White,
                        containerColor = Color.White.copy(alpha = 0.14f),
                    )
                }
            }

            Box(Modifier.align(Alignment.BottomCenter).navigationBarsPadding())
        }
    }
}

/**
 * Loads and renders an image from any Markdown/workspace source:
 * - `data:image/...;base64,...`
 * - `http://` or `https://` URLs
 * - Hub-relative `/nodes/...` URLs
 * - Workspace file paths resolved via `GET /nodes/{nodeId}/raw?workspace=...&path=...`
 */
@Composable
fun MarkdownImageCard(
    src: String,
    alt: String,
    hub: Hub?,
    nodeId: String?,
    workspace: String?,
    modifier: Modifier = Modifier,
) {
    var bitmap by remember(src, nodeId, workspace) { mutableStateOf<ImageBitmap?>(null) }
    var errorText by remember(src, nodeId, workspace) { mutableStateOf<String?>(null) }
    var loading by remember(src, nodeId, workspace) { mutableStateOf(true) }
    var fullscreen by remember { mutableStateOf(false) }

    LaunchedEffect(src, nodeId, workspace) {
        loading = true
        errorText = null
        bitmap = null
        try {
            val bytes: ByteArray? = when {
                src.startsWith("data:image/", ignoreCase = true) && src.contains(",") -> {
                    val b64 = src.substringAfter(",")
                    withContext(Dispatchers.Default) { Base64.decode(b64, Base64.DEFAULT) }
                }
                src.startsWith("http://", ignoreCase = true) ||
                    src.startsWith("https://", ignoreCase = true) ||
                    src.startsWith("/nodes/") -> {
                    hub?.fetchUrlBytes(src)
                }
                hub != null && !nodeId.isNullOrBlank() && !workspace.isNullOrBlank() -> {
                    val cleanPath = src.removePrefix("file://").removePrefix("./")
                    hub.fetchRawFileBytes(nodeId, workspace, cleanPath)
                }
                else -> null
            }
            if (bytes != null && bytes.isNotEmpty()) {
                val decoded = withContext(Dispatchers.Default) { decodeSampledBitmap(bytes, 2048) }
                if (decoded != null) bitmap = decoded else errorText = "无法解码图片"
            } else {
                errorText = "无法加载图片"
            }
        } catch (e: Exception) {
            errorText = reason(e)
        } finally {
            loading = false
        }
    }

    val shape = RoundedCornerShape(14.dp)
    val extra = LocalExtra.current
    Column(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .border(1.dp, extra.ring, shape)
            .background(MaterialTheme.colorScheme.surfaceContainer),
    ) {
        when {
            loading -> {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .heightIn(min = 120.dp)
                        .padding(16.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 1.6.dp)
                        Muted("正在加载图片…")
                    }
                }
            }
            bitmap != null -> {
                Image(
                    bitmap = bitmap!!,
                    contentDescription = alt.ifBlank { src },
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 80.dp, max = 360.dp)
                        .background(Color.Black.copy(alpha = if (extra.isDark) 0.35f else 0.04f))
                        .clickable { fullscreen = true },
                )
            }
            else -> {
                Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        alt.ifBlank { src.substringAfterLast('/') },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Muted(errorText ?: src)
                }
            }
        }
        if (alt.isNotBlank() && bitmap != null) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    alt,
                    Modifier.weight(1f),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    "点击放大",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier
                        .clip(CircleShape)
                        .clickable { fullscreen = true }
                        .padding(horizontal = 4.dp),
                )
            }
        }
    }

    if (fullscreen && bitmap != null) {
        FullscreenImageDialog(
            title = alt.ifBlank { src.substringAfterLast('/') },
            bitmap = bitmap!!,
            onDismiss = { fullscreen = false },
        )
    }
}
