package top.onemolchuan.code.ui

import android.annotation.SuppressLint
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.Uri
import android.view.ViewGroup
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.outlined.HideImage
import androidx.compose.material.icons.outlined.MyLocation
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import org.json.JSONObject
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.net.PreviewForwarder
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.WebAnnotation
import top.onemolchuan.code.state.WebAnnotationElement
import top.onemolchuan.code.state.WebAnnotationRect
import top.onemolchuan.code.state.timelineKey
import java.io.ByteArrayOutputStream
import java.util.UUID
import kotlin.coroutines.resume
import kotlin.math.roundToInt

private const val MAX_SCREENSHOT_SIDE = 1024

private data class PendingPreviewCapture(
    val url: String,
    val viewportWidth: Int,
    val viewportHeight: Int,
    val dpr: Double,
    val bounds: WebAnnotationRect,
    val highlightPx: Rect,
    val element: WebAnnotationElement? = null,
    val ancestorSelector: String = "",
    val items: List<WebAnnotationElement> = emptyList(),
    val screenshotPng: ByteArray? = null,
    val thumbnail: ImageBitmap? = null,
)

/**
 * Fullscreen local-rendered web preview backed by a same-port 127.0.0.1:<port>
 * PreviewService.Dial tunnel, with tap-element and long-press-region annotation.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PreviewScreen(
    store: Store,
    hub: Hub,
    state: AppState,
    route: Route.Preview,
    nav: Nav,
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val haptic = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    val extra = LocalExtra.current

    val initialUrl = "http://127.0.0.1:${route.port}/"
    val pendingCount = state.webAnnotations[timelineKey(route.nodeId, route.sessionName)]?.size ?: 0

    var lease by remember(route.nodeId, route.port) { mutableStateOf<PreviewForwarder.Lease?>(null) }
    var forwardError by remember(route.nodeId, route.port) { mutableStateOf<String?>(null) }

    LaunchedEffect(route.nodeId, route.port) {
        var acquired: PreviewForwarder.Lease? = null
        try {
            withContext(Dispatchers.IO) {
                acquired = hub.previewForwarder.acquire(route.nodeId, route.port)
            }
            lease = acquired
            awaitCancellation()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            forwardError = reason(e)
        } finally {
            lease = null
            acquired?.close()
        }
    }

    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var currentUrl by remember(route.nodeId, route.port) { mutableStateOf(initialUrl) }
    var pageTitle by remember(route.nodeId, route.port) { mutableStateOf(route.title) }
    var canGoBack by remember { mutableStateOf(false) }
    var canGoForward by remember { mutableStateOf(false) }
    var loading by remember { mutableStateOf(true) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var webViewScale by remember { mutableFloatStateOf(density.density) }

    var annotating by remember { mutableStateOf(false) }
    var dragOrigin by remember { mutableStateOf<Offset?>(null) }
    var dragEnd by remember { mutableStateOf<Offset?>(null) }
    var pendingCapture by remember { mutableStateOf<PendingPreviewCapture?>(null) }
    var capturing by remember { mutableStateOf(false) }

    BackHandler(enabled = annotating || canGoBack) {
        when {
            pendingCapture != null -> pendingCapture = null
            annotating -> annotating = false
            canGoBack -> webViewRef?.goBack()
        }
    }

    suspend fun runAnnotationCapture(
        view: WebView,
        js: String,
        isRegion: Boolean,
    ) {
        if (capturing) return
        capturing = true
        try {
            val raw = evalJs(view, js)
            if (raw.isNullOrBlank() || raw == "null") {
                snackbar.showSnackbar("未命中可批注内容或当前页面未注入批注脚本")
                return
            }
            val parsed = parseJsCapture(
                rawJson = raw,
                isRegion = isRegion,
                fallbackUrl = view.url ?: currentUrl,
                viewW = view.width.toFloat(),
                viewH = view.height.toFloat(),
                fallbackScale = webViewScale,
                fallbackDpr = density.density.toDouble(),
            )
            if (parsed == null) {
                snackbar.showSnackbar("未命中页面元素")
                return
            }
            val croppedBmp = captureWebViewBitmap(view, parsed.highlightPx, density.density)
            val encoded = croppedBmp?.let { bmp ->
                withContext(Dispatchers.Default) {
                    try {
                        val out = ByteArrayOutputStream()
                        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
                        val bytes = out.toByteArray()
                        bytes to decodeSampledBitmap(bytes, 256)
                    } finally {
                        bmp.recycle()
                    }
                }
            }
            pendingCapture = parsed.copy(
                screenshotPng = encoded?.first,
                thumbnail = encoded?.second,
            )
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            snackbar.showSnackbar("采集批注失败：${reason(e)}")
        } finally {
            capturing = false
        }
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        // Top bar: Back, Title/URL, Open external, Annotate toggle
        Row(
            Modifier
                .fillMaxWidth()
                .padding(start = 10.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Box {
                RoundIconBtn(
                    icon = Icons.AutoMirrored.Filled.ArrowBack,
                    contentDescription = "返回会话",
                    onClick = nav::back,
                    size = 38.dp,
                    iconSize = 19.dp,
                )
                if (pendingCount > 0) {
                    Box(
                        Modifier
                            .align(Alignment.TopEnd)
                            .clip(CircleShape)
                            .background(MaterialTheme.colorScheme.primary)
                            .padding(horizontal = 5.dp, vertical = 1.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            if (pendingCount > 9) "9+" else pendingCount.toString(),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                    }
                }
            }

            Column(Modifier.weight(1f)) {
                Text(
                    pageTitle.ifBlank { route.title.ifBlank { ":${route.port}" } },
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    currentUrl,
                    style = Mono,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }

            RoundIconBtn(
                icon = Icons.AutoMirrored.Outlined.OpenInNew,
                contentDescription = "在系统浏览器打开",
                onClick = {
                    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(currentUrl))
                    runCatching { context.startActivity(intent) }.onFailure {
                        scope.launch { snackbar.showSnackbar("无法打开系统浏览器：${it.message ?: ""}") }
                    }
                },
                size = 36.dp,
                iconSize = 18.dp,
                enabled = lease != null,
            )

            PillChip(
                label = if (annotating) "退出批注" else "批注",
                onClick = {
                    if (annotating) {
                        annotating = false
                        pendingCapture = null
                        dragOrigin = null
                        dragEnd = null
                    } else {
                        annotating = true
                    }
                },
                leading = {
                    Icon(
                        Icons.Outlined.MyLocation,
                        contentDescription = null,
                        modifier = Modifier.size(14.dp),
                        tint = if (annotating) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface,
                    )
                },
                textColor = if (annotating) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface,
                containerColor = if (annotating) MaterialTheme.colorScheme.primary else extra.raised,
                borderColor = if (annotating) MaterialTheme.colorScheme.primary else extra.ring,
            )
        }

        // Secondary navigation bar: back, forward, reload
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 8.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            IconButton(
                onClick = { webViewRef?.goBack() },
                enabled = canGoBack,
                modifier = Modifier.size(34.dp),
            ) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "后退", modifier = Modifier.size(18.dp))
            }
            IconButton(
                onClick = { webViewRef?.goForward() },
                enabled = canGoForward,
                modifier = Modifier.size(34.dp),
            ) {
                Icon(Icons.AutoMirrored.Filled.ArrowForward, contentDescription = "前进", modifier = Modifier.size(18.dp))
            }
            IconButton(
                onClick = {
                    loadError = null
                    webViewRef?.reload()
                },
                enabled = lease != null,
                modifier = Modifier.size(34.dp),
            ) {
                Icon(Icons.Filled.Refresh, contentDescription = "刷新", modifier = Modifier.size(18.dp))
            }
            Spacer(Modifier.width(4.dp))
            Text(
                if (annotating) "批注模式：单击选元素，长按拖动框选" else "127.0.0.1:${route.port}",
                style = MaterialTheme.typography.labelSmall,
                color = if (annotating) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }

        if (loading && lease != null) {
            LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp))
        } else {
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        }

        // Main preview area
        Box(Modifier.weight(1f).fillMaxWidth()) {
            when {
                forwardError != null -> {
                    Column(
                        Modifier.fillMaxSize().padding(24.dp),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(
                            forwardError!!,
                            style = MaterialTheme.typography.bodyLarge,
                            color = MaterialTheme.colorScheme.error,
                        )
                        Spacer(Modifier.height(14.dp))
                        OutlinedButton(onClick = nav::back, shape = CircleShape) {
                            Text("返回")
                        }
                    }
                }
                lease == null -> {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            CircularProgressIndicator(Modifier.size(24.dp))
                            Muted("正在建立本地转发 127.0.0.1:${route.port}…")
                        }
                    }
                }
                else -> {
                    PreviewWebView(
                        url = initialUrl,
                        onWebViewReady = { webViewRef = it },
                        onUrlChanged = { url, back, fwd ->
                            currentUrl = url
                            canGoBack = back
                            canGoForward = fwd
                        },
                        onTitleChanged = { title ->
                            if (title.isNotBlank()) pageTitle = title
                        },
                        onLoadingChanged = { isLoading ->
                            loading = isLoading
                        },
                        onScaleChanged = { newScale ->
                            if (newScale > 0f) webViewScale = newScale
                        },
                        onMainFrameError = { msg ->
                            loadError = msg
                        },
                    )

                    if (loadError != null) {
                        Row(
                            Modifier
                                .align(Alignment.TopCenter)
                                .fillMaxWidth()
                                .background(MaterialTheme.colorScheme.errorContainer)
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Text(
                                loadError!!,
                                Modifier.weight(1f),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onErrorContainer,
                            )
                            TextButton(
                                onClick = {
                                    loadError = null
                                    webViewRef?.reload()
                                },
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                            ) {
                                Text("重试")
                            }
                        }
                    }

                    // Annotation gesture & highlight overlay
                    if (annotating) {
                        val primaryColor = MaterialTheme.colorScheme.primary
                        Box(
                            Modifier
                                .fillMaxSize()
                                .pointerInput(webViewRef, webViewScale) {
                                    awaitEachGesture {
                                        val down = awaitFirstDown(requireUnconsumed = false)
                                        val downPos = down.position
                                        var movedPastSlop = false
                                        var lifted = false
                                        val slop = viewConfiguration.touchSlop
                                        val timedOut = withTimeoutOrNull(viewConfiguration.longPressTimeoutMillis) {
                                            while (true) {
                                                val event = awaitPointerEvent()
                                                val change = event.changes.firstOrNull { it.id == down.id }
                                                    ?: return@withTimeoutOrNull Unit
                                                if (!change.pressed) {
                                                    change.consume()
                                                    lifted = true
                                                    return@withTimeoutOrNull Unit
                                                }
                                                if ((change.position - downPos).getDistance() > slop) {
                                                    movedPastSlop = true
                                                    return@withTimeoutOrNull Unit
                                                }
                                            }
                                        } == null

                                        if (timedOut && !lifted && !movedPastSlop) {
                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            pendingCapture = null
                                            dragOrigin = downPos
                                            dragEnd = downPos
                                            var lastPos = downPos
                                            val completed = drag(down.id) { change ->
                                                change.consume()
                                                lastPos = change.position
                                                dragEnd = lastPos
                                            }
                                            dragOrigin = null
                                            dragEnd = null
                                            val view = webViewRef
                                            if (completed && view != null) {
                                                val left = minOf(downPos.x, lastPos.x).coerceIn(0f, size.width.toFloat())
                                                val top = minOf(downPos.y, lastPos.y).coerceIn(0f, size.height.toFloat())
                                                val right = maxOf(downPos.x, lastPos.x).coerceIn(0f, size.width.toFloat())
                                                val bottom = maxOf(downPos.y, lastPos.y).coerceIn(0f, size.height.toFloat())
                                                val w = right - left
                                                val h = bottom - top
                                                if (w >= 6f && h >= 6f) {
                                                    val js = buildRegionJs(left, top, w, h, view.width, view.height, webViewScale)
                                                    scope.launch { runAnnotationCapture(view, js, isRegion = true) }
                                                } else {
                                                    val js = buildHitJs(lastPos.x, lastPos.y, view.width, view.height, webViewScale)
                                                    scope.launch { runAnnotationCapture(view, js, isRegion = false) }
                                                }
                                            }
                                        } else if (lifted && !movedPastSlop) {
                                            val view = webViewRef
                                            if (view != null) {
                                                val js = buildHitJs(downPos.x, downPos.y, view.width, view.height, webViewScale)
                                                scope.launch { runAnnotationCapture(view, js, isRegion = false) }
                                            }
                                        }
                                    }
                                },
                        ) {
                            // Highlight box for dragged selection or active capture
                            Canvas(Modifier.fillMaxSize()) {
                                val start = dragOrigin
                                val end = dragEnd
                                if (start != null && end != null) {
                                    val left = minOf(start.x, end.x)
                                    val top = minOf(start.y, end.y)
                                    val rectSize = Size(kotlin.math.abs(end.x - start.x), kotlin.math.abs(end.y - start.y))
                                    drawRect(
                                        color = primaryColor.copy(alpha = 0.16f),
                                        topLeft = Offset(left, top),
                                        size = rectSize,
                                    )
                                    drawRect(
                                        color = primaryColor,
                                        topLeft = Offset(left, top),
                                        size = rectSize,
                                        style = Stroke(
                                            width = 2.dp.toPx(),
                                            pathEffect = PathEffect.dashPathEffect(floatArrayOf(12f, 8f), 0f),
                                        ),
                                    )
                                }
                                pendingCapture?.highlightPx?.let { r ->
                                    drawRect(
                                        color = primaryColor.copy(alpha = 0.16f),
                                        topLeft = Offset(r.left, r.top),
                                        size = Size(r.width, r.height),
                                    )
                                    drawRect(
                                        color = primaryColor,
                                        topLeft = Offset(r.left, r.top),
                                        size = Size(r.width, r.height),
                                        style = Stroke(width = 2.dp.toPx()),
                                    )
                                }
                            }

                            if (capturing) {
                                Row(
                                    Modifier
                                        .align(Alignment.TopCenter)
                                        .padding(top = 10.dp)
                                        .raisedSurface(CircleShape, lift = 6.dp)
                                        .padding(horizontal = 12.dp, vertical = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 1.6.dp)
                                    Text("正在截取批注…", style = MaterialTheme.typography.labelMedium)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    pendingCapture?.let { cap ->
        AnnotationCommentSheet(
            capture = cap,
            onDismiss = { pendingCapture = null },
            onSubmit = { comment, includeShot ->
                try {
                    val uploaded = if (includeShot && cap.screenshotPng != null) {
                        hub.uploadAttachment(route.nodeId, "annotation.png", "image/png", cap.screenshotPng)
                    } else {
                        null
                    }
                    store.addWebAnnotation(
                        nodeId = route.nodeId,
                        sessionName = route.sessionName,
                        annotation = WebAnnotation(
                            id = UUID.randomUUID().toString(),
                            url = cap.url,
                            viewportWidth = cap.viewportWidth,
                            viewportHeight = cap.viewportHeight,
                            dpr = cap.dpr,
                            bounds = cap.bounds,
                            element = cap.element,
                            ancestorSelector = cap.ancestorSelector,
                            items = cap.items,
                            comment = comment.trim(),
                            attachment = uploaded,
                            includeScreenshot = uploaded != null,
                            thumbnail = if (uploaded != null) cap.thumbnail else null,
                        ),
                    )
                    pendingCapture = null
                    val count = store.state.value.webAnnotations[timelineKey(route.nodeId, route.sessionName)]?.size ?: 1
                    snackbar.showSnackbar("已添加批注 #$count")
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    snackbar.showSnackbar("上传批注截图失败：${reason(e)}")
                }
            },
        )
    }
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun PreviewWebView(
    url: String,
    onWebViewReady: (WebView?) -> Unit,
    onUrlChanged: (url: String, canGoBack: Boolean, canGoForward: Boolean) -> Unit,
    onTitleChanged: (String) -> Unit,
    onLoadingChanged: (Boolean) -> Unit,
    onScaleChanged: (Float) -> Unit,
    onMainFrameError: (String?) -> Unit,
) {
    var holder by remember { mutableStateOf<WebView?>(null) }

    DisposableEffect(Unit) {
        onDispose {
            onWebViewReady(null)
            holder?.apply {
                stopLoading()
                destroy()
            }
            holder = null
        }
    }

    AndroidView(
        modifier = Modifier.fillMaxSize(),
        factory = { ctx ->
            WebView(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT,
                )
                settings.javaScriptEnabled = true
                settings.domStorageEnabled = true
                settings.builtInZoomControls = true
                settings.displayZoomControls = false
                settings.useWideViewPort = true
                settings.loadWithOverviewMode = true
                settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean = false

                    override fun onPageStarted(view: WebView, pageUrl: String?, favicon: Bitmap?) {
                        onMainFrameError(null)
                        onLoadingChanged(true)
                        onUrlChanged(pageUrl ?: url, view.canGoBack(), view.canGoForward())
                    }

                    override fun onPageFinished(view: WebView, pageUrl: String?) {
                        onLoadingChanged(false)
                        onUrlChanged(pageUrl ?: url, view.canGoBack(), view.canGoForward())
                        view.title?.let(onTitleChanged)
                    }

                    override fun doUpdateVisitedHistory(view: WebView, pageUrl: String?, isReload: Boolean) {
                        if (pageUrl != null) {
                            onUrlChanged(pageUrl, view.canGoBack(), view.canGoForward())
                        }
                    }

                    override fun onScaleChanged(view: WebView, oldScale: Float, newScale: Float) {
                        onScaleChanged(newScale)
                    }

                    override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                        if (request.isForMainFrame) {
                            onLoadingChanged(false)
                            onMainFrameError("页面加载失败：${error.description}")
                        }
                    }
                }
                webChromeClient = object : WebChromeClient() {
                    override fun onReceivedTitle(view: WebView?, title: String?) {
                        if (title != null) onTitleChanged(title)
                    }

                    override fun onProgressChanged(view: WebView?, newProgress: Int) {
                        onLoadingChanged(newProgress < 100)
                    }
                }
                loadUrl(url)
                holder = this
                onWebViewReady(this)
            }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AnnotationCommentSheet(
    capture: PendingPreviewCapture,
    onDismiss: () -> Unit,
    onSubmit: suspend (comment: String, includeScreenshot: Boolean) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var comment by remember(capture) { mutableStateOf("") }
    var includeShot by remember(capture) { mutableStateOf(capture.screenshotPng != null) }
    var submitting by remember(capture) { mutableStateOf(false) }

    val title = capture.element?.let { el ->
        "<${el.tag}>${if (el.text.isNotEmpty()) " \"${el.text}\"" else ""}"
    } ?: "框选区域 ${capture.bounds.width.roundToInt()}×${capture.bounds.height.roundToInt()}"

    val detail = capture.element?.let { el ->
        el.source.ifEmpty { el.selector }
    } ?: if (capture.ancestorSelector.isNotEmpty() &&
        !capture.ancestorSelector.equals("body", ignoreCase = true) &&
        !capture.ancestorSelector.equals("html", ignoreCase = true)
    ) {
        capture.ancestorSelector
    } else {
        "${capture.items.size} 个命中元素"
    }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .imePadding()
                .padding(horizontal = 18.dp, vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (includeShot && capture.thumbnail != null) {
                    Box(
                        Modifier
                            .size(56.dp)
                            .clip(ControlShape)
                            .border(1.dp, LocalExtra.current.rule, ControlShape),
                    ) {
                        Image(
                            bitmap = capture.thumbnail,
                            contentDescription = "批注截图预览",
                            contentScale = ContentScale.Crop,
                            modifier = Modifier.fillMaxSize(),
                        )
                        Box(
                            Modifier
                                .align(Alignment.TopEnd)
                                .padding(2.dp)
                                .size(18.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.surface.copy(alpha = 0.9f))
                                .clickable { includeShot = false },
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                Icons.Outlined.HideImage,
                                contentDescription = "不附截图",
                                modifier = Modifier.size(11.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        title,
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (detail.isNotBlank()) {
                        Text(
                            detail,
                            style = Mono,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                IconButton(onClick = onDismiss, modifier = Modifier.size(28.dp)) {
                    Icon(Icons.Filled.Close, contentDescription = "取消", modifier = Modifier.size(16.dp))
                }
            }

            OutlinedTextField(
                value = comment,
                onValueChange = { comment = it },
                placeholder = { Text("写下修改意见…") },
                minLines = 2,
                maxLines = 4,
                shape = ControlShape,
                modifier = Modifier.fillMaxWidth(),
            )

            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.End),
            ) {
                OutlinedButton(
                    onClick = onDismiss,
                    enabled = !submitting,
                    shape = CircleShape,
                ) { Text("取消") }
                Button(
                    onClick = {
                        submitting = true
                        scope.launch {
                            try {
                                onSubmit(comment, includeShot)
                            } finally {
                                submitting = false
                            }
                        }
                    },
                    enabled = !submitting,
                    shape = CircleShape,
                ) {
                    if (submitting) {
                        CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 1.6.dp)
                        Spacer(Modifier.width(6.dp))
                    }
                    Text("添加批注")
                }
            }
            Spacer(Modifier.height(6.dp))
        }
    }
}

private suspend fun evalJs(webView: WebView, script: String): String? =
    suspendCancellableCoroutine { cont ->
        webView.evaluateJavascript(script) { result ->
            if (cont.isActive) cont.resume(result)
        }
    }

/**
 * Converts WebView physical pixel coordinates to CSS layout-viewport pixels using
 * the WebView's visualViewport (falling back to WebView scale) and invokes
 * window.__molchuanAnnotate.hit(x, y).
 */
private fun buildHitJs(pxX: Float, pxY: Float, viewW: Int, viewH: Int, scale: Float): String = """
(() => {
  const api = window.__molchuanAnnotate;
  if (!api) return null;
  const vv = window.visualViewport;
  const vw = vv && vv.width > 0 ? vv.width : (window.innerWidth || ($viewW / $scale));
  const vh = vv && vv.height > 0 ? vv.height : (window.innerHeight || ($viewH / $scale));
  const ox = vv ? vv.offsetLeft : 0;
  const oy = vv ? vv.offsetTop : 0;
  const sx = $viewW > 0 && vw > 0 ? $viewW / vw : $scale;
  const sy = $viewH > 0 && vh > 0 ? $viewH / vh : $scale;
  const x = ox + ($pxX / sx);
  const y = oy + ($pxY / sy);
  const res = api.hit(x, y);
  if (!res) return null;
  return {
    hit: res,
    url: location.href,
    viewportWidth: Math.round(window.innerWidth || vw),
    viewportHeight: Math.round(window.innerHeight || vh),
    dpr: window.devicePixelRatio || 1,
    scaleX: sx,
    scaleY: sy,
    offsetLeft: ox,
    offsetTop: oy
  };
})()
""".trimIndent()

/**
 * Converts a dragged WebView physical pixel rectangle to CSS layout-viewport
 * pixels and invokes window.__molchuanAnnotate.region(rect).
 */
private fun buildRegionJs(
    leftPx: Float,
    topPx: Float,
    widthPx: Float,
    heightPx: Float,
    viewW: Int,
    viewH: Int,
    scale: Float,
): String = """
(() => {
  const api = window.__molchuanAnnotate;
  if (!api) return null;
  const vv = window.visualViewport;
  const vw = vv && vv.width > 0 ? vv.width : (window.innerWidth || ($viewW / $scale));
  const vh = vv && vv.height > 0 ? vv.height : (window.innerHeight || ($viewH / $scale));
  const ox = vv ? vv.offsetLeft : 0;
  const oy = vv ? vv.offsetTop : 0;
  const sx = $viewW > 0 && vw > 0 ? $viewW / vw : $scale;
  const sy = $viewH > 0 && vh > 0 ? $viewH / vh : $scale;
  const rect = {
    x: ox + ($leftPx / sx),
    y: oy + ($topPx / sy),
    width: $widthPx / sx,
    height: $heightPx / sy
  };
  const res = api.region(rect);
  if (!res) return null;
  return {
    region: res,
    url: location.href,
    viewportWidth: Math.round(window.innerWidth || vw),
    viewportHeight: Math.round(window.innerHeight || vh),
    dpr: window.devicePixelRatio || 1,
    scaleX: sx,
    scaleY: sy,
    offsetLeft: ox,
    offsetTop: oy
  };
})()
""".trimIndent()

private fun parseJsCapture(
    rawJson: String,
    isRegion: Boolean,
    fallbackUrl: String,
    viewW: Float,
    viewH: Float,
    fallbackScale: Float,
    fallbackDpr: Double,
): PendingPreviewCapture? {
    val root = JSONObject(rawJson)
    val url = root.optString("url").ifEmpty { fallbackUrl }
    val vw = root.optInt("viewportWidth", (viewW / fallbackScale).roundToInt())
    val vh = root.optInt("viewportHeight", (viewH / fallbackScale).roundToInt())
    val dpr = root.optDouble("dpr", fallbackDpr)
    val sx = root.optDouble("scaleX", fallbackScale.toDouble()).toFloat()
    val sy = root.optDouble("scaleY", fallbackScale.toDouble()).toFloat()
    val ox = root.optDouble("offsetLeft", 0.0)
    val oy = root.optDouble("offsetTop", 0.0)

    fun toHighlightPx(r: WebAnnotationRect): Rect {
        val l = ((r.x - ox) * sx).toFloat().coerceIn(0f, viewW)
        val t = ((r.y - oy) * sy).toFloat().coerceIn(0f, viewH)
        val right = ((r.x + r.width - ox) * sx).toFloat().coerceIn(l, viewW)
        val bottom = ((r.y + r.height - oy) * sy).toFloat().coerceIn(t, viewH)
        return Rect(l, t, right, bottom)
    }

    if (!isRegion) {
        val hit = root.optJSONObject("hit") ?: return null
        val rObj = hit.optJSONObject("rect") ?: return null
        val tag = hit.optString("tag")
        if (tag.isEmpty()) return null
        val bounds = WebAnnotationRect(
            x = rObj.optDouble("x"),
            y = rObj.optDouble("y"),
            width = rObj.optDouble("width"),
            height = rObj.optDouble("height"),
        )
        return PendingPreviewCapture(
            url = url,
            viewportWidth = vw,
            viewportHeight = vh,
            dpr = dpr,
            bounds = bounds,
            highlightPx = toHighlightPx(bounds),
            element = WebAnnotationElement(
                tag = tag,
                text = hit.optString("text"),
                selector = hit.optString("selector"),
                component = hit.optString("component"),
                source = hit.optString("source"),
            ),
        )
    }

    val reg = root.optJSONObject("region") ?: return null
    val rObj = reg.optJSONObject("rect") ?: return null
    val bounds = WebAnnotationRect(
        x = rObj.optDouble("x"),
        y = rObj.optDouble("y"),
        width = rObj.optDouble("width"),
        height = rObj.optDouble("height"),
    )
    val itemsArr = reg.optJSONArray("items")
    val items = ArrayList<WebAnnotationElement>()
    if (itemsArr != null) {
        for (i in 0 until itemsArr.length()) {
            val item = itemsArr.optJSONObject(i) ?: continue
            val tag = item.optString("tag")
            if (tag.isEmpty()) continue
            items += WebAnnotationElement(
                tag = tag,
                text = item.optString("text"),
                selector = item.optString("selector"),
                component = item.optString("component"),
                source = item.optString("source"),
            )
        }
    }
    return PendingPreviewCapture(
        url = url,
        viewportWidth = vw,
        viewportHeight = vh,
        dpr = dpr,
        bounds = bounds,
        highlightPx = toHighlightPx(bounds),
        ancestorSelector = reg.optString("ancestorSelector"),
        items = items,
    )
}

/**
 * Draws the visible WebView viewport to a Bitmap, crops around [highlightPx],
 * and scales down so the long edge never exceeds [MAX_SCREENSHOT_SIDE].
 */
private fun captureWebViewBitmap(
    webView: WebView,
    highlightPx: Rect,
    density: Float,
): Bitmap? {
    val vw = webView.width
    val vh = webView.height
    if (vw <= 0 || vh <= 0) return null
    val full = Bitmap.createBitmap(vw, vh, Bitmap.Config.ARGB_8888)
    val canvas = Canvas(full)
    canvas.translate(-webView.scrollX.toFloat(), -webView.scrollY.toFloat())
    webView.draw(canvas)

    val pad = (12f * density).roundToInt()
    val left = (highlightPx.left.roundToInt() - pad).coerceIn(0, vw - 1)
    val top = (highlightPx.top.roundToInt() - pad).coerceIn(0, vh - 1)
    val right = (highlightPx.right.roundToInt() + pad).coerceIn(left + 1, vw)
    val bottom = (highlightPx.bottom.roundToInt() + pad).coerceIn(top + 1, vh)
    val cropW = right - left
    val cropH = bottom - top

    val cropped = Bitmap.createBitmap(full, left, top, cropW, cropH)
    full.recycle()

    val maxSide = maxOf(cropW, cropH)
    if (maxSide <= MAX_SCREENSHOT_SIDE) return cropped
    val ratio = MAX_SCREENSHOT_SIDE.toFloat() / maxSide.toFloat()
    val sw = (cropW * ratio).roundToInt().coerceAtLeast(1)
    val sh = (cropH * ratio).roundToInt().coerceAtLeast(1)
    return Bitmap.createScaledBitmap(cropped, sw, sh, true).also {
        if (it !== cropped) cropped.recycle()
    }
}
