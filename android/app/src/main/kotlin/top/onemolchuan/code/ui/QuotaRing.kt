package top.onemolchuan.code.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import trizano.node.v1.RateLimitStatus

private val RingBackground = Color(0xFF1C1C1E)
private val RingMuted = Color(0xFF9CA3AF)

private data class RingLayout(val radii: List<Float>, val strokeWidth: Float)

private fun ringLayout(count: Int): RingLayout = when (count) {
    1 -> RingLayout(listOf(10.5f), 3.2f)
    2 -> RingLayout(listOf(11.2f, 7.2f), 2.8f)
    else -> RingLayout(listOf(12.0f, 8.4f, 4.8f), 2.6f)
}

private fun ringColor(agent: String): Color = when (canonicalAgentId(agent)) {
    "claude" -> ClaudeClay
    "antigravity" -> Color(0xFF4F8BFF)
    "pi" -> Color(0xFF4D9ABF)
    "omp" -> Color(0xFFF97316)
    else -> RingMuted
}

/** Concentric quota ring button matching the web QuotaRing visual grammar. */
@Composable
internal fun QuotaRingButton(
    accounts: List<RateLimitAccount>,
    onClick: () -> Unit,
    ringSize: Dp = 32.dp,
    touchSize: Dp = 38.dp,
) {
    val quotas = remember(accounts) { accounts.associate { it.key to ringQuota(it.limits.windowsList)!! } }
    val rings = remember(accounts) { selectRingAccounts(accounts, 3) }
    val extraCount = accounts.size - rings.size
    val hasAlert = remember(accounts, quotas) {
        accounts.any { acc ->
            acc.limits.status == RateLimitStatus.RATE_LIMIT_STATUS_ERROR ||
                quotas.getValue(acc.key).allExhausted
        }
    }
    val hasWarning = remember(accounts, quotas) {
        accounts.any { acc -> quotas.getValue(acc.key).partialExhausted }
    }
    val extra = LocalExtra.current
    val src = remember { MutableInteractionSource() }

    Box(
        Modifier
            .size(touchSize)
            .pressFeel(src, HapticFeedbackType.TextHandleMove, 0.92f)
            .clickable(interactionSource = src, indication = null, onClick = onClick)
            .semantics {
                contentDescription = "用量与额度"
                role = Role.Button
            },
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.size(ringSize), contentAlignment = Alignment.Center) {
            Canvas(Modifier.size(ringSize)) {
                val u = size.minDimension / 32f
                val center = Offset(size.width / 2f, size.height / 2f)
                drawCircle(color = RingBackground, radius = 16f * u, center = center)

                val layout = ringLayout(rings.size)
                val strokePx = layout.strokeWidth * u
                rings.forEachIndexed { i, acc ->
                    val r = layout.radii[i] * u
                    val color = ringColor(acc.limits.agent)
                    val pct = quotas.getValue(acc.key).usedPercent.coerceIn(0.0, 100.0).toFloat()

                    drawCircle(
                        color = color.copy(alpha = 0.24f),
                        radius = r,
                        center = center,
                        style = Stroke(width = strokePx),
                    )
                    if (pct > 0f) {
                        val topLeft = Offset(center.x - r, center.y - r)
                        val arcSize = Size(r * 2f, r * 2f)
                        drawArc(
                            color = color,
                            startAngle = -90f,
                            sweepAngle = 360f * (pct / 100f),
                            useCenter = false,
                            topLeft = topLeft,
                            size = arcSize,
                            style = Stroke(width = strokePx, cap = StrokeCap.Round),
                        )
                    }
                }
            }
            if (hasAlert || hasWarning) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(if (hasAlert) MaterialTheme.colorScheme.error else extra.warning)
                        .border(1.5.dp, MaterialTheme.colorScheme.background, CircleShape)
                        .semantics {
                            contentDescription = if (hasAlert) "额度告警" else "部分模型额度用尽"
                        },
                )
            }
            if (extraCount > 0) {
                Box(
                    Modifier
                        .align(Alignment.BottomEnd)
                        .clip(CircleShape)
                        .background(extra.raised)
                        .border(0.75.dp, extra.ring, CircleShape)
                        .padding(horizontal = 3.dp, vertical = 0.5.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        "+$extraCount",
                        fontSize = 8.sp,
                        lineHeight = 9.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                }
            }
        }
    }
}
