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
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.google.protobuf.Timestamp
import kotlinx.coroutines.launch
import trizano.hub.v1.NodeState
import top.onemolchuan.code.BuildConfig
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.net.EntryRef
import top.onemolchuan.code.state.AppState
import top.onemolchuan.code.state.HUB_MANUAL_UPGRADE_CMD
import top.onemolchuan.code.state.Store
import top.onemolchuan.code.state.hubNeedsUpgrade
import top.onemolchuan.code.state.hubUpgradeUrgent
import top.onemolchuan.code.state.isHubOlderThanApp
import top.onemolchuan.code.state.isHubRestarting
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
    val hubNeeds = state.hubNeedsUpgrade()
    val hubUrgent = state.hubUpgradeUrgent()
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
                val aboutBadge = when {
                    badgeVersion != null -> badgeVersion
                    hubUrgent -> "需升级"
                    hubNeeds -> state.hubUpdate?.availableVersion?.takeIf { it.isNotBlank() } ?: "Hub 更新"
                    else -> null
                }
                val aboutWarn = badgeVersion == null && hubUrgent
                val aboutHighlight = badgeVersion != null || hubNeeds
                SettingsEntryRow(
                    icon = Icons.Filled.Info,
                    iconBg = when {
                        aboutWarn -> extra.warning.copy(alpha = 0.16f)
                        aboutHighlight -> MaterialTheme.colorScheme.primaryContainer
                        else -> extra.chip
                    },
                    iconTint = when {
                        aboutWarn -> extra.warning
                        aboutHighlight -> MaterialTheme.colorScheme.primary
                        else -> MaterialTheme.colorScheme.onSurface
                    },
                    title = "关于与更新",
                    note = when {
                        badgeVersion != null && hubNeeds -> "App 与 Hub 均有可用更新"
                        badgeVersion != null -> "当前 ${updateState.currentVersion} · 发现新版本可安装"
                        hubUrgent -> "Hub 版本过旧，需要升级"
                        hubNeeds -> "Hub 可升级到 ${state.hubUpdate?.availableVersion.orEmpty()}"
                        else -> "当前 ${updateState.currentVersion} · 检查更新与版本信息"
                    },
                    badge = aboutBadge,
                    badgeBg = if (aboutWarn) extra.warning.copy(alpha = 0.16f) else MaterialTheme.colorScheme.primaryContainer,
                    badgeFg = if (aboutWarn) extra.warning else MaterialTheme.colorScheme.onPrimaryContainer,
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
    badgeBg: Color = MaterialTheme.colorScheme.primaryContainer,
    badgeFg: Color = MaterialTheme.colorScheme.onPrimaryContainer,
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
                        bg = badgeBg,
                        fg = badgeFg,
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
    store: Store,
    state: AppState,
    updater: AppUpdater,
    nav: Nav,
) {
    val extra = LocalExtra.current
    val context = LocalContext.current
    val uriHandler = LocalUriHandler.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val attempt = rememberAttempt()
    val currentEntry by account.currentEntry.collectAsStateWithLifecycle()
    val updateState by updater.state.collectAsStateWithLifecycle()
    val phase = updateState.phase
    var showPermissionGuide by remember { mutableStateOf(false) }
    var checkingHub by remember { mutableStateOf(false) }
    var confirmHubVersion by remember { mutableStateOf<String?>(null) }

    fun checkHub() {
        if (checkingHub) return
        checkingHub = true
        attempt("无法检查 Hub 更新") {
            try {
                store.checkHubUpdate()
            } finally {
                checkingHub = false
            }
        }
    }

    fun startHubUpgrade(version: String) {
        attempt("无法升级 Hub") { store.upgradeHub(version) }
    }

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

    fun openUrl(url: String) = uriHandler.openUri(url)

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
            item(key = "app-hdr") {
                SectionHeading("App", Modifier.padding(start = 0.dp))
            }
            // App version card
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

            // Hub section
            item(key = "hub-hdr") {
                SectionHeading("Hub", Modifier.padding(start = 0.dp))
            }
            item(key = "hub-update") {
                HubUpdateSection(
                    state = state,
                    entry = currentEntry,
                    checking = checkingHub,
                    onCheck = ::checkHub,
                    onRequestUpgrade = { confirmHubVersion = it },
                    onRetryUpgrade = ::startHubUpgrade,
                    onOpenBrowser = ::openUrl,
                )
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

    confirmHubVersion?.let { targetVersion ->
        AlertDialog(
            onDismissRequest = { confirmHubVersion = null },
            title = { Text("把 Hub 升级到 $targetVersion？") },
            text = {
                Text(
                    "Hub 会下载新版、校验后自动重启，所有设备会断开几秒再自动重连。正在运行的智能体任务不受影响；各机器的节点会在任务结束后自动换成新版。",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            },
            dismissButton = {
                TextButton(onClick = { confirmHubVersion = null }) { Text("取消") }
            },
            confirmButton = {
                Button(
                    onClick = {
                        confirmHubVersion = null
                        startHubUpgrade(targetVersion)
                    },
                    shape = CircleShape,
                ) { Text("升级") }
            },
        )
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

/** Hub version and in-place upgrade card matching Web Settings -> About -> Hub. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HubUpdateSection(
    state: AppState,
    entry: EntryRef?,
    checking: Boolean,
    onCheck: () -> Unit,
    onRequestUpgrade: (String) -> Unit,
    onRetryUpgrade: (String) -> Unit,
    onOpenBrowser: (String) -> Unit,
) {
    val extra = LocalExtra.current
    val update = state.hubUpdate
    val entryLabel = entry?.let { it.title.ifBlank { it.origin } }
    val restarting = state.isHubRestarting()
    val upgrading = !restarting && (update?.upgrading == true || (state.upgradingTo != null && update?.upgradeError.isNullOrEmpty()))
    val hubOlder = isHubOlderThanApp(update)

    when {
        restarting -> {
            val target = state.upgradingTo ?: update?.availableVersion.orEmpty()
            SurfaceGroup {
                Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(9.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("Hub 正在重启", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                        StatusPill("重新连接中…", extra.warning.copy(alpha = 0.16f), extra.warning)
                    }
                    LinearProgressIndicator(Modifier.fillMaxWidth().height(6.dp), strokeCap = StrokeCap.Round)
                    Muted(
                        if (target.isNotEmpty()) {
                            "新版已装好，连上后这里会显示「Hub 已升级到 $target」。各机器的节点会在当前任务结束后自动升级。"
                        } else {
                            "新版已装好，正在重新连接。各机器的节点会在当前任务结束后自动升级。"
                        },
                    )
                }
            }
        }

        upgrading -> {
            val target = state.upgradingTo ?: update?.availableVersion.orEmpty()
            val downloaded = update?.downloadedBytes ?: 0L
            val total = update?.totalBytes ?: 0L
            val fraction = if (total > 0L) (downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f) else null
            SurfaceGroup {
                Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(9.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                if (target.isNotEmpty()) "正在升级到 $target" else "正在升级 Hub",
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.SemiBold,
                            )
                            StatusPill("下载中", MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                        }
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
                        LinearProgressIndicator(progress = { fraction }, modifier = Modifier.fillMaxWidth().height(6.dp), strokeCap = StrokeCap.Round)
                    } else {
                        LinearProgressIndicator(modifier = Modifier.fillMaxWidth().height(6.dp), strokeCap = StrokeCap.Round)
                    }
                    if (total > 0L || downloaded > 0L) {
                        Text(
                            if (total > 0L) "${formatBytes(downloaded)} / ${formatBytes(total)}" else "已下载 ${formatBytes(downloaded)}",
                            style = Mono,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Muted("下载完会校验 SHA256SUMS，然后 Hub 自动重启，各设备断开几秒后自动重连。正在运行的智能体任务不受影响。")
                }
            }
        }

        state.hubTooOld -> {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(CardShape)
                    .background(extra.raised)
                    .border(1.dp, extra.warning, CardShape)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("Hub 更新", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    StatusPill("Hub 版本过旧", extra.warning.copy(alpha = 0.16f), extra.warning)
                }
                Muted(hubVersionSummary(state, entry))
                Muted("这台 Hub 还不支持在线升级，项目知识等新功能也用不了。请在 Hub 所在的机器上运行一次（之后就能在这里一键升级）：")
                HubManualCommandBox()
            }
        }

        update == null -> {
            SurfaceGroup {
                Row(
                    Modifier.fillMaxWidth().padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    Text("正在获取 Hub 版本信息…", style = MaterialTheme.typography.bodyMedium)
                }
            }
        }

        update.upgradeError.isNotEmpty() -> {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(CardShape)
                    .background(extra.raised)
                    .border(1.dp, MaterialTheme.colorScheme.error, CardShape)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("Hub 更新", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    StatusPill("升级失败", MaterialTheme.colorScheme.error.copy(alpha = 0.16f), MaterialTheme.colorScheme.error)
                }
                HubErrorBox(update.upgradeError)
                Muted("Hub 还在运行 ${update.currentVersion}，没有被改动。")
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (update.availableVersion.isNotEmpty() && update.unsupportedReason.isEmpty()) {
                        Button(
                            onClick = { onRetryUpgrade(update.availableVersion) },
                            shape = CircleShape,
                            modifier = Modifier.weight(1f),
                        ) { Text("重试") }
                    }
                    OutlinedButton(
                        onClick = onCheck,
                        enabled = !checking,
                        shape = CircleShape,
                        modifier = Modifier.weight(1f),
                    ) { Text(if (checking) "检查中…" else "检查更新") }
                }
            }
        }

        update.unsupportedReason.isNotEmpty() -> {
            val highlight = hubOlder || update.availableVersion.isNotEmpty()
            val containerModifier = if (highlight) {
                Modifier.fillMaxWidth().clip(CardShape).background(extra.raised).border(1.dp, extra.warning, CardShape).padding(14.dp)
            } else {
                Modifier.fillMaxWidth().padding(14.dp)
            }
            val body: @Composable () -> Unit = {
                Column(containerModifier, verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        itemVerticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            if (update.currentVersion.isNotBlank()) "Hub ${update.currentVersion}" else "Hub 更新",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        if (update.availableVersion.isNotEmpty()) {
                            StatusPill("有新版本 ${update.availableVersion}", MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                        }
                        if (hubOlder) {
                            StatusPill("比 App 旧", extra.warning.copy(alpha = 0.16f), extra.warning)
                        }
                        StatusPill("需要手动升级", extra.warning.copy(alpha = 0.16f), extra.warning)
                    }
                    val meta = listOfNotNull(
                        entryLabel,
                        if (update.checkedAt > 0L) "上次检查：${formatLastCheck(update.checkedAt)}" else null,
                    ).joinToString(" · ")
                    if (meta.isNotEmpty()) Muted(meta)
                    Muted("${update.unsupportedReason.trimEnd('。')}。请在 Hub 所在的机器上运行：")
                    HubManualCommandBox()
                    if (update.releaseUrl.isNotBlank()) {
                        OutlinedButton(
                            onClick = { onOpenBrowser(update.releaseUrl) },
                            shape = CircleShape,
                            modifier = Modifier.fillMaxWidth(),
                        ) { Text("在 GitHub 查看") }
                    }
                }
            }
            if (highlight) body() else SurfaceGroup { body() }
        }

        update.availableVersion.isNotEmpty() -> {
            var notesExpanded by remember(update.availableVersion) { mutableStateOf(true) }
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(CardShape)
                    .background(extra.raised)
                    .border(1.dp, if (hubOlder) extra.warning else MaterialTheme.colorScheme.primary, CardShape)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        "${update.currentVersion} → ${update.availableVersion}",
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.Bold,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (hubOlder) {
                            StatusPill("比 App 旧", extra.warning.copy(alpha = 0.16f), extra.warning)
                        }
                        StatusPill("有新版本", MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                    }
                }
                Muted(listOfNotNull(entryLabel, "上次检查：${formatLastCheck(update.checkedAt)}").joinToString(" · "))
                if (update.checkError.isNotEmpty()) HubErrorBox(update.checkError)
                if (update.notes.isNotBlank()) {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(MaterialTheme.colorScheme.background)
                            .border(1.dp, extra.rule, RoundedCornerShape(12.dp))
                            .padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clickable { notesExpanded = !notesExpanded },
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text("更新说明", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold)
                            Icon(
                                if (notesExpanded) Icons.Filled.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = if (notesExpanded) "收起更新说明" else "展开更新说明",
                                modifier = Modifier.size(18.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        if (notesExpanded) {
                            StreamingMd(text = update.notes, streaming = false)
                        }
                    }
                }
                Button(
                    onClick = { onRequestUpgrade(update.availableVersion) },
                    shape = CircleShape,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text("升级 Hub") }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = onCheck,
                        enabled = !checking,
                        shape = CircleShape,
                        modifier = Modifier.weight(1f),
                    ) { Text(if (checking) "检查中…" else "检查更新", maxLines = 1, overflow = TextOverflow.Ellipsis) }
                    if (update.releaseUrl.isNotBlank()) {
                        OutlinedButton(
                            onClick = { onOpenBrowser(update.releaseUrl) },
                            shape = CircleShape,
                            modifier = Modifier.weight(1f),
                        ) { Text("在 GitHub 查看", maxLines = 1, overflow = TextOverflow.Ellipsis) }
                    }
                }
            }
        }

        hubOlder -> {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(CardShape)
                    .background(extra.raised)
                    .border(1.dp, extra.warning, CardShape)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("Hub 更新", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                    StatusPill("比 App 旧", extra.warning.copy(alpha = 0.16f), extra.warning)
                }
                Muted(listOfNotNull("当前版本 ${update.currentVersion}", entryLabel).joinToString(" · "))
                Muted("App 是 ${BuildConfig.VERSION_NAME}，Hub 还是 ${update.currentVersion}，部分新功能要升级 Hub 后才能用。Hub 还没查到新版本时，点「检查更新」。")
                if (update.checkError.isNotEmpty()) HubErrorBox(update.checkError)
                OutlinedButton(
                    onClick = onCheck,
                    enabled = !checking,
                    shape = CircleShape,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(if (checking) "检查中…" else "检查更新") }
            }
        }

        else -> {
            SurfaceGroup {
                Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(
                            if (update.currentVersion.isNotBlank()) "Hub ${update.currentVersion}" else "Hub 更新",
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        StatusPill("已是最新", extra.success.copy(alpha = 0.16f), extra.success)
                    }
                    Muted(
                        listOfNotNull(
                            entryLabel,
                            "每 6 小时检查一次",
                            "上次检查：${formatLastCheck(update.checkedAt)}",
                        ).joinToString(" · "),
                    )
                    if (update.checkError.isNotEmpty()) HubErrorBox(update.checkError)
                    OutlinedButton(
                        onClick = onCheck,
                        enabled = !checking,
                        shape = CircleShape,
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(if (checking) "检查中…" else "检查更新") }
                }
            }
        }
    }
}

@Composable
private fun HubErrorBox(message: String) {
    Text(
        message,
        style = Mono,
        color = MaterialTheme.colorScheme.error,
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(MaterialTheme.colorScheme.error.copy(alpha = 0.10f))
            .padding(horizontal = 10.dp, vertical = 8.dp),
    )
}

@Composable
private fun HubManualCommandBox() {
    val extra = LocalExtra.current
    @Suppress("DEPRECATION")
    val clipboard = LocalClipboardManager.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(MaterialTheme.colorScheme.background)
            .border(1.dp, extra.rule, RoundedCornerShape(10.dp))
            .padding(10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = HUB_MANUAL_UPGRADE_CMD,
            style = Mono,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
            OutlinedButton(
                onClick = {
                    clipboard.setText(AnnotatedString(HUB_MANUAL_UPGRADE_CMD))
                    scope.launch { snackbar.showSnackbar("已复制升级命令", duration = SnackbarDuration.Short) }
                },
                shape = CircleShape,
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                modifier = Modifier.height(32.dp),
            ) { Text("复制", style = MaterialTheme.typography.labelMedium) }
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
 * Summarizes the connected Hub entry and its version (from HubUpdate when
 * available, falling back to the online entry-host node for hubs older than
 * HubService).
 */
private fun hubVersionSummary(state: AppState, entry: EntryRef?): String {
    val hubVersion = state.hubUpdate?.currentVersion?.takeIf { it.isNotBlank() }
        ?: state.nodes.values
            .firstOrNull { it.node.entryHost && it.node.state == NodeState.NODE_STATE_ONLINE }
            ?.node?.info?.version?.takeIf { it.isNotBlank() }
    val entryLabel = entry?.let { it.title.ifBlank { it.origin } }
    return when {
        hubVersion != null && entryLabel != null -> "已连接 Hub $hubVersion · $entryLabel"
        hubVersion != null -> "已连接 Hub $hubVersion"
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
