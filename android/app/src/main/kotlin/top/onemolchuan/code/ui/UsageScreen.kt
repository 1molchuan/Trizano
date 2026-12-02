package top.onemolchuan.code.ui

import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.connectrpc.getOrThrow
import com.google.protobuf.Timestamp
import kotlinx.coroutines.CancellationException
import molchuan.hub.v1.DailyUsage
import molchuan.hub.v1.GetUsageSummaryResponse
import molchuan.hub.v1.UsageBucket
import molchuan.hub.v1.getUsageSummaryRequest
import top.onemolchuan.code.net.Hub
import top.onemolchuan.code.state.AppState
import kotlin.math.roundToInt

private enum class UsageRange(val label: String, val durationMs: Long?) {
    DAY("24小时", 24L * 3600_000L),
    WEEK("7天", 7L * 24L * 3600_000L),
    MONTH("30天", 30L * 24L * 3600_000L),
    ALL("全部", null),
}

@Composable
fun UsageScreen(hub: Hub, state: AppState, route: Route.Usage, nav: Nav) {
    var tab by rememberSaveable(route.tab) { mutableStateOf(route.tab) }
    var range by remember { mutableStateOf(UsageRange.WEEK) }
    var summary by remember { mutableStateOf<GetUsageSummaryResponse?>(null) }
    var loading by remember { mutableStateOf(true) }
    var reloadNonce by remember { mutableStateOf(0) }
    val snackbar = LocalSnackbar.current

    LaunchedEffect(tab, range, reloadNonce) {
        if (tab != UsageTab.USAGE) return@LaunchedEffect
        loading = true
        try {
            val sinceTs = range.durationMs?.let { dur ->
                val ms = System.currentTimeMillis() - dur
                Timestamp.newBuilder().setSeconds(ms / 1000L).setNanos(((ms % 1000L) * 1_000_000L).toInt()).build()
            }
            summary = hub.usage.getUsageSummary(getUsageSummaryRequest {
                if (sinceTs != null) since = sinceTs
            }).getOrThrow()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            snackbar.showSnackbar("无法加载用量统计：${reason(e)}")
        } finally {
            loading = false
        }
    }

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
            Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
                SegmentedPill(
                    options = listOf(UsageTab.USAGE to "用量", UsageTab.SERVERS to "服务器"),
                    selected = tab,
                    onSelect = { tab = it },
                    modifier = Modifier.width(184.dp),
                    height = 38.dp,
                )
            }
            if (tab == UsageTab.USAGE) {
                RoundIconBtn(
                    icon = Icons.Filled.Refresh,
                    contentDescription = "刷新",
                    onClick = { reloadNonce++ },
                    size = 40.dp,
                )
            } else {
                Spacer(Modifier.size(40.dp))
            }
        }

        if (tab == UsageTab.SERVERS) {
            ServerTelemetryPane(
                hub = hub,
                state = state,
                initialNodeId = route.initialNodeId,
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
            return@Column
        }

        LazyColumn(
            Modifier.weight(1f),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "ranges") {
                SegmentedPill(
                    options = UsageRange.entries.map { it to it.label },
                    selected = range,
                    onSelect = { range = it },
                    modifier = Modifier.fillMaxWidth(),
                    height = 38.dp,
                )
            }

            val data = summary
            if (loading && data == null) {
                item(key = "loading") {
                    Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Clawd("laptop", unit = ClawdSize.Inline)
                            Muted("正在汇总多机用量…")
                        }
                    }
                }
                return@LazyColumn
            }

            if (data != null && data.unavailableNodesCount > 0) {
                item(key = "offline") {
                    SurfaceGroup(color = MaterialTheme.colorScheme.primaryContainer) {
                        Text(
                            "离线节点暂未计入：${data.unavailableNodesList.joinToString("、")}",
                            Modifier.fillMaxWidth().padding(14.dp),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                }
            }

            if (data != null) {
                item(key = "kpi") {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            UsageKpiCard("总花费", formatUsageUsd(data.totalCostUsd), "共 ${data.totalTurns} 轮", Modifier.weight(1f))
                            UsageKpiCard(
                                "总 Token",
                                formatUsageTokens(data.totalInputTokens + data.totalOutputTokens),
                                "入 ${formatUsageTokens(data.totalInputTokens)} · 出 ${formatUsageTokens(data.totalOutputTokens)}",
                                Modifier.weight(1f),
                            )
                        }
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            UsageKpiCard(
                                "缓存命中",
                                "${(data.cacheHitRate * 100.0).roundToInt()}%",
                                "命中 ${formatUsageTokens(data.totalCacheReadTokens)}",
                                Modifier.weight(1f),
                            )
                            UsageKpiCard(
                                "平均速度",
                                if (data.avgTokensPerSec > 0) "%.1f tok/s".format(data.avgTokensPerSec) else "—",
                                "纯输出阶段吞吐",
                                Modifier.weight(1f),
                            )
                        }
                    }
                }

                if (data.byDayList.isNotEmpty()) {
                    item(key = "days") {
                        UsageDailyCard(data.byDayList, data.totalCostUsd > 0)
                    }
                }

                item(key = "agents") {
                    UsageSectionCard("各智能体占比") {
                        if (data.byAgentList.isEmpty()) {
                            Muted("所选范围内暂无用量记录")
                        } else {
                            val maxVal = data.byAgentList.maxOf {
                                if (data.totalCostUsd > 0) it.costUsd else (it.inputTokens + it.outputTokens).toDouble()
                            }.coerceAtLeast(0.0001)
                            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                                for (b in data.byAgentList) {
                                    val basis = if (data.totalCostUsd > 0) b.costUsd else (b.inputTokens + b.outputTokens).toDouble()
                                    val frac = (basis / maxVal).toFloat().coerceIn(0.04f, 1f)
                                    val tint = agentBrandTint(b.key)
                                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                            AgentBrandIcon(b.key, size = 19.dp)
                                            Text(
                                                agentProductName(b.key, b.label),
                                                Modifier.weight(1f),
                                                style = MaterialTheme.typography.bodyMedium,
                                                fontWeight = FontWeight.Medium,
                                            )
                                            Muted("${b.turns} 轮 · ${formatUsageTokens(b.inputTokens + b.outputTokens)}")
                                            Text(formatUsageUsd(b.costUsd), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                                        }
                                        LinearProgressIndicator(
                                            progress = { frac },
                                            color = tint,
                                            trackColor = LocalExtra.current.chip,
                                            modifier = Modifier.fillMaxWidth().height(6.dp).clip(CircleShape),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                if (data.byModelList.isNotEmpty()) {
                    item(key = "models") {
                        UsageBucketCard("按模型明细", data.byModelList)
                    }
                }

                if (data.byNodeList.isNotEmpty()) {
                    item(key = "nodes") {
                        UsageBucketCard("按机器节点明细", data.byNodeList)
                    }
                }
            }
        }
    }
}

@Composable
private fun UsageKpiCard(title: String, value: String, subtitle: String, modifier: Modifier = Modifier) {
    Column(
        modifier
            .raisedSurface(CardShape, lift = 3.dp)
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        Muted(title)
        Text(value, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
        Text(
            subtitle,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun UsageSectionCard(title: String, content: @Composable () -> Unit) {
    SurfaceGroup {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
            content()
        }
    }
}

@Composable
private fun UsageDailyCard(days: List<DailyUsage>, byCost: Boolean) {
    UsageSectionCard("每日趋势") {
        val recent = days.takeLast(14)
        val maxVal = recent.maxOf {
            if (byCost) it.costUsd else (it.inputTokens + it.outputTokens).toDouble()
        }.coerceAtLeast(0.0001)
        Column(verticalArrangement = Arrangement.spacedBy(9.dp)) {
            for (d in recent.asReversed()) {
                val basis = if (byCost) d.costUsd else (d.inputTokens + d.outputTokens).toDouble()
                val frac = (basis / maxVal).toFloat().coerceIn(0.04f, 1f)
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(d.date.removePrefix(d.date.substringBefore('-') + "-"), style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Medium)
                        Muted("${d.turns} 轮 · ${formatUsageTokens(d.inputTokens + d.outputTokens)}", Modifier.weight(1f))
                        Text(formatUsageUsd(d.costUsd), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium)
                    }
                    LinearProgressIndicator(
                        progress = { frac },
                        trackColor = LocalExtra.current.chip,
                        modifier = Modifier.fillMaxWidth().height(5.dp).clip(RoundedCornerShape(3.dp)),
                    )
                }
            }
        }
    }
}

@Composable
private fun UsageBucketCard(title: String, buckets: List<UsageBucket>) {
    UsageSectionCard(title) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            for (b in buckets) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(b.label, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall)
                    Muted("${b.turns} 轮 · ${formatUsageTokens(b.inputTokens + b.outputTokens)}")
                    Text(formatUsageUsd(b.costUsd), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                }
            }
        }
    }
}

private fun formatUsageTokens(n: Long): String = when {
    n >= 1_000_000L -> "%.2fM".format(n / 1_000_000.0)
    n >= 1_000L -> "%.1fk".format(n / 1_000.0)
    else -> n.toString()
}

private fun formatUsageUsd(v: Double): String = when {
    v <= 0.0 -> "$0.00"
    v < 0.01 -> "$%.4f".format(v)
    else -> "$%.2f".format(v)
}
