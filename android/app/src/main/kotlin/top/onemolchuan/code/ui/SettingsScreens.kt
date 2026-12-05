package top.onemolchuan.code.ui

import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.google.protobuf.Timestamp
import trizano.hub.v1.NodeState
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.net.EntryRef
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.update.AppUpdater
import top.onemolchuan.code.update.GITHUB_RELEASES_URL
import top.onemolchuan.code.update.ReleaseInfo
import top.onemolchuan.code.update.UpdatePhase
import top.onemolchuan.code.update.apkAssetName
import java.util.Locale

/** Top-level Settings screen consolidating Devices & Login and About & Update. */
@Composable
fun SettingsScreen(
    account: Account,
    state: AppState,
    updater: AppUpdater,
    nav: Nav,
) {
    val extra = LocalExtra.current
    val currentEntry by account.currentEntry.collectAsStateWithLifecycle()
    val updateState by updater.state.collectAsStateWithLifecycle()
    val badgeVersion = updateState.badgeVersion
    val hubSummary = hubVersionSummary(state, currentEntry)

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            RoundIconBtn(
                icon = Icons.AutoMirrored.Filled.ArrowBack,
                contentDescription = "返回",
                onClick = nav::back,
                size = 40.dp,
            )
            Text("设置", style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
        }

        Column(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            SurfaceGroup {
                SettingsEntryRow(
                    icon = Icons.Filled.Lock,
                    iconBg = extra.chip,
                    iconTint = MaterialTheme.colorScheme.onSurface,
                    title = "设备与登录",
                    note = "入口管理、已授权设备与退出登录",
                    badge = null,
                    onClick = { nav.push(Route.Devices) },
                )
                GroupDivider(66.dp)
                SettingsEntryRow(
                    icon = Icons.Filled.Info,
                    iconBg = if (badgeVersion != null) MaterialTheme.colorScheme.primaryContainer else extra.chip,
                    iconTint = if (badgeVersion != null) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                    title = "关于与更新",
                    note = if (badgeVersion != null) {
                        "当前 ${updateState.currentVersion} · 发现新版本可安装"
                    } else {
                        "当前 ${updateState.currentVersion} · 检查更新与版本信息"
                    },
                    badge = badgeVersion,
                    onClick = { nav.push(Route.About) },
                )
            }

            Spacer(Modifier.weight(1f))

            SurfaceGroup {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Logo(28.dp)
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text("Trizano for Android", style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                        Muted(hubSummary)
                    }
                    Text(
                        updateState.currentVersion,
                        style = Mono,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Spacer(Modifier.height(4.dp))
        }
    }
}

@Composable
private fun SettingsEntryRow(
    icon: ImageVector,
    iconBg: Color,
    iconTint: Color,
    title: String,
    note: String,
    badge: String?,
    onClick: () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            Modifier
                .size(36.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(iconBg),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, modifier = Modifier.size(18.dp), tint = iconTint)
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    title,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (badge != null) {
                    StatusPill(
                        text = badge,
                        bg = MaterialTheme.colorScheme.primaryContainer,
                        fg = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                }
            }
            Text(
                note,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Icon(
            Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            modifier = Modifier.size(18.dp),
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** About & In-App Update screen: version info, GitHub Release check, download/verify, and PackageInstaller flow. */
@Composable
fun AboutUpdateScreen(
    account: Account,
    state: AppState,
    updater: AppUpdater,
    nav: Nav,
) {
    val extra = LocalExtra.current
    val context = LocalContext.current
    val uriHandler = LocalUriHandler.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val currentEntry by account.currentEntry.collectAsStateWithLifecycle()
    val updateState by updater.state.collectAsStateWithLifecycle()
    val phase = updateState.phase
    var showPermissionGuide by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        if (updater.state.value.phase is UpdatePhase.Idle) updater.checkNow()
    }

    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) updater.resumeInstallIfPermitted()
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    fun openUrl(url: String) {
        runCatching { uriHandler.openUri(url) }
    }

    fun requestInstall() {
        if (updater.canRequestPackageInstalls()) {
            updater.installReadyApk()
        } else {
            showPermissionGuide = true
        }
    }

    val busy = phase is UpdatePhase.Checking || phase is UpdatePhase.Downloading ||
        phase is UpdatePhase.Verifying || phase is UpdatePhase.Installing

    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            RoundIconBtn(
                icon = Icons.AutoMirrored.Filled.ArrowBack,
                contentDescription = "返回",
                onClick = nav::back,
                size = 40.dp,
            )
            Column(Modifier.weight(1f)) {
                Text("关于与更新", style = MaterialTheme.typography.titleMedium)
                Text(
                    "设置 → 关于与更新",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            RoundIconBtn(
                icon = Icons.Filled.Refresh,
                contentDescription = "检查更新",
                onClick = { updater.checkNow() },
                enabled = !busy,
                size = 38.dp,
                iconSize = 18.dp,
            )
        }

        LazyColumn(
            Modifier.weight(1f),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // App & Hub version card
            item(key = "app-info") {
                SurfaceGroup {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Logo(40.dp)
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text("Trizano", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
                            Text(
                                "当前版本 ${updateState.currentVersion} (${updateState.currentVersionCode})",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                hubVersionSummary(state, currentEntry),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        when {
                            phase is UpdatePhase.Checking -> CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                            updateState.badgeVersion != null -> StatusPill(
                                text = "有新版",
                                bg = extra.warning.copy(alpha = 0.16f),
                                fg = extra.warning,
                            )
                            phase is UpdatePhase.UpToDate -> StatusPill(
                                text = "已是最新",
                                bg = extra.success.copy(alpha = 0.16f),
                                fg = extra.success,
                            )
                        }
                    }
                }
            }

            // Dynamic phase card
            item(key = "update-phase") {
                when (phase) {
                    UpdatePhase.Idle, UpdatePhase.Checking -> CheckingCard()
                    is UpdatePhase.UpToDate -> UpToDateCard(
                        latestVersion = phase.latestVersion,
                        onCheckAgain = { updater.checkNow() },
                        onOpenBrowser = { openUrl(GITHUB_RELEASES_URL) },
                    )
                    is UpdatePhase.Available -> if (phase.skipped) {
                        SkippedReleaseCard(
                            release = phase.release,
                            onDownload = { updater.startDownload(phase.release) },
                            onOpenBrowser = { openUrl(phase.release.htmlUrl) },
                        )
                    } else {
                        AvailableReleaseCard(
                            currentVersion = updateState.currentVersion,
                            release = phase.release,
                            onDownload = { updater.startDownload(phase.release) },
                            onSkip = { updater.skipVersion(phase.release) },
                            onOpenBrowser = { openUrl(phase.release.htmlUrl) },
                        )
                    }
                    is UpdatePhase.Downloading -> DownloadingCard(
                        phase = phase,
                        onCancel = { updater.cancelDownload() },
                    )
                    is UpdatePhase.Verifying -> VerifyingCard(phase.release.version)
                    is UpdatePhase.ReadyToInstall -> ReadyToInstallCard(
                        phase = phase,
                        onDelete = { updater.deleteDownloadedApk() },
                        onInstall = ::requestInstall,
                    )
                    is UpdatePhase.Installing -> InstallingCard(
                        onBackToReady = { updater.resetInstallingToReady() },
                    )
                    is UpdatePhase.CheckFailed -> ErrorCard(
                        badge = "检查失败",
                        title = "无法获取最新版本信息",
                        detail = phase.message,
                        onRetry = { updater.checkNow() },
                        onOpenBrowser = { openUrl(GITHUB_RELEASES_URL) },
                    )
                    is UpdatePhase.DownloadFailed -> {
                        val progressNote = if (phase.downloadedBytes > 0L) {
                            val totalPart = if (phase.totalBytes > 0L) " / ${formatBytes(phase.totalBytes)}" else ""
                            "（已下载 ${formatBytes(phase.downloadedBytes)}$totalPart）"
                        } else {
                            ""
                        }
                        ErrorCard(
                            badge = "下载失败",
                            title = "${phase.release.version} 下载未完成",
                            detail = "${phase.message}$progressNote",
                            onRetry = { updater.startDownload(phase.release) },
                            onOpenBrowser = { openUrl(phase.release.htmlUrl) },
                        )
                    }
                    is UpdatePhase.VerifyFailed -> VerifyFailedCard(
                        phase = phase,
                        onRetry = { updater.startDownload(phase.release) },
                        onOpenBrowser = { openUrl(phase.release.htmlUrl) },
                    )
                    is UpdatePhase.InstallFailed -> ErrorCard(
                        badge = "安装失败",
                        title = phase.title,
                        detail = phase.detail,
                        onRetry = ::requestInstall,
                        onOpenBrowser = { openUrl(phase.release.htmlUrl) },
                    )
                }
            }

            // Update settings section
            item(key = "update-settings-hdr") {
                SectionHeading("更新设置", Modifier.padding(start = 0.dp))
            }
            item(key = "update-settings") {
                SurfaceGroup {
                    GroupRow(
                        title = "启动时检查更新",
                        note = "每天最多检查一次，仅拉取 Release 元数据，不自动下载 APK",
                        trailing = {
                            GroupSwitch(
                                checked = updateState.checkOnStartup,
                                onCheckedChange = updater::setCheckOnStartup,
                            )
                        },
                        onClick = { updater.setCheckOnStartup(!updateState.checkOnStartup) },
                    )
                    GroupDivider()
                    GroupRow(
                        title = "上次检查",
                        note = "${formatLastCheck(updateState.lastCheckMs)} · github.com/1molchuan/Trizano",
                        chevron = true,
                        onClick = { openUrl(GITHUB_RELEASES_URL) },
                    )
                }
            }
            item { Spacer(Modifier.height(8.dp)) }
        }
    }

    if (showPermissionGuide) {
        val targetVersion = when (phase) {
            is UpdatePhase.ReadyToInstall -> phase.release.version
            is UpdatePhase.InstallFailed -> phase.release.version
            else -> ""
        }
        AlertDialog(
            onDismissRequest = { showPermissionGuide = false },
            title = { Text("需要允许「安装未知应用」") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        "首次应用内更新需要在系统设置中授予 Trizano 安装权限。开启后按返回键即可继续安装${if (targetVersion.isNotEmpty()) " $targetVersion" else ""}。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        "系统设置 → 安装未知应用 → 开启「允许来自此来源的应用」",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(extra.chip)
                            .padding(horizontal = 12.dp, vertical = 9.dp),
                    )
                }
            },
            dismissButton = {
                TextButton(onClick = { showPermissionGuide = false }) { Text("暂不") }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showPermissionGuide = false
                        updater.markAwaitingInstallPermission()
                        val intent = Intent(
                            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                            Uri.parse("package:${context.packageName}"),
                        )
                        context.startActivity(intent)
                    },
                    shape = CircleShape,
                ) { Text("去系统设置开启") }
            },
        )
    }
}

@Composable
private fun CheckingCard() {
    SurfaceGroup {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
            Text("正在检查 GitHub 最新版本…", style = MaterialTheme.typography.bodyMedium)
        }
    }
}

@Composable
private fun UpToDateCard(
    latestVersion: String,
    onCheckAgain: () -> Unit,
    onOpenBrowser: () -> Unit,
) {
    SurfaceGroup {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("当前已是最新版本", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
            Muted("GitHub 最新 Release 为 v$latestVersion。")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = onCheckAgain, shape = CircleShape, modifier = Modifier.weight(1f)) {
                    Text("重新检查")
                }
                OutlinedButton(onClick = onOpenBrowser, shape = CircleShape, modifier = Modifier.weight(1f)) {
                    Text("在浏览器查看")
                }
            }
        }
    }
}

@Composable
private fun SkippedReleaseCard(
    release: ReleaseInfo,
    onDownload: () -> Unit,
    onOpenBrowser: () -> Unit,
) {
    SurfaceGroup {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("已跳过版本 ${release.version}", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
            Muted("首页不再提示此版本；你仍可随时下载安装或在浏览器查看。")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = onDownload, shape = CircleShape, modifier = Modifier.weight(1f)) {
                    Text("下载并安装")
                }
                OutlinedButton(onClick = onOpenBrowser, shape = CircleShape, modifier = Modifier.weight(1f)) {
                    Text("在浏览器查看")
                }
            }
        }
    }
}

@Composable
private fun AvailableReleaseCard(
    currentVersion: String,
    release: ReleaseInfo,
    onDownload: () -> Unit,
    onSkip: () -> Unit,
    onOpenBrowser: () -> Unit,
) {
    val extra = LocalExtra.current
    Column(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(extra.raised)
            .border(1.dp, MaterialTheme.colorScheme.primary, CardShape)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                StatusPill(
                    text = "发现新版本",
                    bg = MaterialTheme.colorScheme.primaryContainer,
                    fg = MaterialTheme.colorScheme.onPrimaryContainer,
                )
                Text(
                    "$currentVersion → ${release.version}",
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Bold,
                )
            }
            val size = release.apkAsset?.size ?: 0L
            if (size > 0L) {
                Text(
                    formatBytes(size),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Text(
            "${apkAssetName(release.version)} · SHA256SUMS",
            style = Mono,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Column(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(MaterialTheme.colorScheme.background)
                .border(1.dp, extra.rule, RoundedCornerShape(12.dp))
                .padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Text("更新说明", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold)
            if (release.body.isNotBlank()) {
                StreamingMd(text = release.body, streaming = false)
            } else {
                Muted("暂无更新说明")
            }
        }
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(
                onClick = onDownload,
                shape = CircleShape,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text("下载并安装 ${release.version}")
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(
                    onClick = onSkip,
                    shape = CircleShape,
                    modifier = Modifier.weight(1f),
                ) {
                    Text("跳过此版本", maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                OutlinedButton(
                    onClick = onOpenBrowser,
                    shape = CircleShape,
                    modifier = Modifier.weight(1f),
                ) {
                    Text("在浏览器查看", maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

@Composable
private fun DownloadingCard(
    phase: UpdatePhase.Downloading,
    onCancel: () -> Unit,
) {
    val fraction = if (phase.totalBytes > 0L) {
        (phase.downloadedBytes.toFloat() / phase.totalBytes.toFloat()).coerceIn(0f, 1f)
    } else {
        null
    }
    SurfaceGroup {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("正在下载 ${phase.release.version}…", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                if (fraction != null) {
                    Text(
                        "${(fraction * 100).toInt()}%",
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }
            if (fraction != null) {
                LinearProgressIndicator(
                    progress = { fraction },
                    modifier = Modifier.fillMaxWidth().height(6.dp),
                    strokeCap = StrokeCap.Round,
                )
            } else {
                LinearProgressIndicator(
                    modifier = Modifier.fillMaxWidth().height(6.dp),
                    strokeCap = StrokeCap.Round,
                )
            }
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    if (phase.totalBytes > 0L) {
                        "${formatBytes(phase.downloadedBytes)} / ${formatBytes(phase.totalBytes)}"
                    } else {
                        formatBytes(phase.downloadedBytes)
                    },
                    style = Mono,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                val speedEta = formatSpeedAndEta(phase.downloadedBytes, phase.totalBytes, phase.bytesPerSec)
                if (speedEta.isNotEmpty()) {
                    Text(speedEta, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            Muted("下载完成后自动比对 Release 中的 SHA256SUMS")
            OutlinedButton(onClick = onCancel, shape = CircleShape, modifier = Modifier.fillMaxWidth()) {
                Text("取消下载")
            }
        }
    }
}

@Composable
private fun VerifyingCard(version: String) {
    SurfaceGroup {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text("正在校验 SHA-256…", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
                Muted("比对 $version 的 SHA256SUMS")
            }
        }
    }
}

@Composable
private fun ReadyToInstallCard(
    phase: UpdatePhase.ReadyToInstall,
    onDelete: () -> Unit,
    onInstall: () -> Unit,
) {
    val extra = LocalExtra.current
    SurfaceGroup {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                StatusPill(
                    text = "✓ SHA-256 校验通过",
                    bg = extra.success.copy(alpha = 0.16f),
                    fg = extra.success,
                )
                Text("已就绪 · ${phase.release.version}", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
            }
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                    .padding(horizontal = 10.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text("文件：${phase.apkFile.name}", style = Mono)
                Text(
                    "sha256: ${shortHash(phase.sha256)} ✓",
                    style = Mono,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Muted("不会自动弹窗打断；点击下方「立即安装」后调起系统安装器。")
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = onDelete, shape = CircleShape) {
                    Text("删除安装包")
                }
                Button(onClick = onInstall, shape = CircleShape, modifier = Modifier.weight(1f)) {
                    Text("立即安装")
                }
            }
        }
    }
}

@Composable
private fun InstallingCard(onBackToReady: () -> Unit) {
    SurfaceGroup {
        Column(
            Modifier
                .fillMaxWidth()
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text("正在调起系统安装器…", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    Muted("请在系统弹出的安装框中确认更新。")
                }
            }
            OutlinedButton(onClick = onBackToReady, shape = CircleShape, modifier = Modifier.fillMaxWidth()) {
                Text("返回安装准备")
            }
        }
    }
}

@Composable
private fun VerifyFailedCard(
    phase: UpdatePhase.VerifyFailed,
    onRetry: () -> Unit,
    onOpenBrowser: () -> Unit,
) {
    val extra = LocalExtra.current
    Column(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(extra.raised)
            .border(1.dp, MaterialTheme.colorScheme.error, CardShape)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            StatusPill(
                text = "校验失败",
                bg = MaterialTheme.colorScheme.error.copy(alpha = 0.16f),
                fg = MaterialTheme.colorScheme.error,
            )
            Text("安装包完整性不匹配", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
        }
        Muted(phase.message)
        Column(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                .padding(horizontal = 10.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                "期望：${phase.expectedSha256?.let(::shortHash) ?: "未提供"}",
                style = Mono,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                "实际：${shortHash(phase.actualSha256)}",
                style = Mono,
                color = MaterialTheme.colorScheme.error,
            )
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = onRetry, shape = CircleShape, modifier = Modifier.weight(1f)) {
                Text("重试")
            }
            OutlinedButton(onClick = onOpenBrowser, shape = CircleShape, modifier = Modifier.weight(1f)) {
                Text("在浏览器查看")
            }
        }
    }
}

@Composable
private fun ErrorCard(
    badge: String,
    title: String,
    detail: String,
    onRetry: () -> Unit,
    onOpenBrowser: () -> Unit,
) {
    val extra = LocalExtra.current
    Column(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(extra.raised)
            .border(1.dp, MaterialTheme.colorScheme.error, CardShape)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            StatusPill(
                text = badge,
                bg = MaterialTheme.colorScheme.error.copy(alpha = 0.16f),
                fg = MaterialTheme.colorScheme.error,
            )
            Text(
                title,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Text(
            detail,
            style = Mono,
            color = MaterialTheme.colorScheme.error,
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .background(MaterialTheme.colorScheme.error.copy(alpha = 0.10f))
                .padding(horizontal = 10.dp, vertical = 8.dp),
        )
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = onRetry, shape = CircleShape, modifier = Modifier.weight(1f)) {
                Text("重试")
            }
            OutlinedButton(onClick = onOpenBrowser, shape = CircleShape, modifier = Modifier.weight(1f)) {
                Text("在浏览器查看")
            }
        }
    }
}

@Composable
private fun StatusPill(text: String, bg: Color, fg: Color) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelSmall,
        fontWeight = FontWeight.SemiBold,
        color = fg,
        modifier = Modifier
            .clip(CircleShape)
            .background(bg)
            .padding(horizontal = 8.dp, vertical = 2.dp),
    )
}

/**
 * Summarizes the connected Hub entry and, when an online entry-host node is
 * present, its version (the proto carries no dedicated hub version field).
 */
private fun hubVersionSummary(state: AppState, entry: EntryRef?): String {
    val hostVersion = state.nodes.values
        .firstOrNull { it.node.entryHost && it.node.state == NodeState.NODE_STATE_ONLINE }
        ?.node?.info?.version?.takeIf { it.isNotBlank() }
    val entryLabel = entry?.let { it.title.ifBlank { it.origin } }
    return when {
        hostVersion != null && entryLabel != null -> "已连接 Hub $hostVersion · $entryLabel"
        hostVersion != null -> "已连接 Hub $hostVersion"
        entryLabel != null -> "已连接 Hub · $entryLabel"
        else -> "已连接 Hub"
    }
}

private fun shortHash(hex: String): String =
    if (hex.length <= 16) hex else "${hex.take(8)}…${hex.takeLast(8)}"

private fun formatSpeedAndEta(downloaded: Long, total: Long, bytesPerSec: Long): String {
    if (bytesPerSec <= 0L) return ""
    val speed = "${formatBytes(bytesPerSec)}/s"
    if (total <= 0L || downloaded >= total) return speed
    val remainingSec = ((total - downloaded) / bytesPerSec).coerceAtLeast(1L)
    val eta = if (remainingSec < 60L) {
        "剩余 $remainingSec 秒"
    } else {
        String.format(Locale.US, "剩余 %d 分 %d 秒", remainingSec / 60L, remainingSec % 60L)
    }
    return "$speed · $eta"
}

private fun formatLastCheck(lastCheckMs: Long): String {
    if (lastCheckMs <= 0L) return "尚未检查"
    return ago(Timestamp.newBuilder().setSeconds(lastCheckMs / 1000L).build())
}
