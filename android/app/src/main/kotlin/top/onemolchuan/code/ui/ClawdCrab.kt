package top.onemolchuan.code.ui

import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.roundToInt

/** How long nothing has to be typed or said before Clawd nods off above the composer. */
const val CLAWD_NAP_AFTER_MS = 20_000L

/** How long Clawd's stretch warm-up lasts when focus enters the composer. */
const val CLAWD_WARM_UP_MS = 3_600L

/** Pixel-size presets matching ccd-android's three canonical scales. */
object ClawdSize {
    /** Compact icon mark in session rows and menu rows. */
    val Mark = 1.6.dp
    /** Animated companion sitting right above the composer or in pull-to-refresh. */
    val Inline = 3.0.dp
    /** Large hero crab on empty states or splash cards. */
    val Hero = 5.0.dp
}

/** Poses for Clawd, the animated Claude Code pixel crab. */
enum class ClawdPose {
    /** Standing alert and glancing around with occasional blinks. */
    STAND,
    /** Scuttling sideways in place (waiting for approval/question, pull-to-refresh, active row). */
    WALK,
    /** Sitting behind a mini pixel laptop typing eagerly while Claude works. */
    LAPTOP,
    /** Stretching claws overhead happily when the user starts typing or on empty state. */
    STRETCH,
    /** Napping with closed eyes and animated rising pixel Zzzs when idle or offline. */
    SNOOZE,
}

/**
 * Chooses Clawd's pose above the composer, mirroring ccd-android's `clawdPose`:
 * - Offline -> SNOOZE
 * - Waiting for user decision -> WALK (pacing eagerly)
 * - Actively generating / running tools -> LAPTOP (typing away)
 * - User just focused composer / started typing -> STRETCH
 * - Idle for >= [CLAWD_NAP_AFTER_MS] -> SNOOZE
 * - Otherwise -> STAND
 */
fun clawdPose(
    online: Boolean,
    working: Boolean,
    waiting: Boolean,
    warming: Boolean,
    idleMs: Long,
): ClawdPose = when {
    !online -> ClawdPose.SNOOZE
    waiting -> ClawdPose.WALK
    working -> ClawdPose.LAPTOP
    warming -> ClawdPose.STRETCH
    idleMs >= CLAWD_NAP_AFTER_MS -> ClawdPose.SNOOZE
    else -> ClawdPose.STAND
}

private const val GRID_W = 18
private const val GRID_H = 12

private val CrabBody = Color(0xFFD97757)
private val CrabShade = Color(0xFFC25E3B)
private val CrabEye = Color(0xFF161614)
private val LaptopScreenDark = Color(0xFF0F172A)
private val LaptopCodeGlow = Color(0xFF38BDF8)
private val LaptopCodePulse = Color(0xFFBAE6FD)

/**
 * Self-contained pixel-art Clawd crab rendered with whole-pixel snapped Canvas rectangles
 * so every square pixel stays razor-sharp on any DPI without needing external sprite downloads.
 */
@Composable
fun ClawdCrab(
    pose: ClawdPose,
    unit: Dp = ClawdSize.Inline,
    modifier: Modifier = Modifier,
    playing: Boolean = true,
) {
    val isDark = LocalExtra.current.isDark
    val frameMs = when (pose) {
        ClawdPose.LAPTOP -> 115L
        ClawdPose.WALK -> 110L
        ClawdPose.STRETCH -> 130L
        ClawdPose.SNOOZE -> 240L
        ClawdPose.STAND -> 220L
    }
    val frameCount = when (pose) {
        ClawdPose.LAPTOP -> 8
        ClawdPose.WALK -> 8
        ClawdPose.STRETCH -> 10
        ClawdPose.SNOOZE -> 12
        ClawdPose.STAND -> 24
    }
    var frame by remember(pose) { mutableIntStateOf(0) }
    LaunchedEffect(pose, playing) {
        if (!playing) {
            frame = 0
            return@LaunchedEffect
        }
        while (true) {
            delay(frameMs)
            frame = (frame + 1) % frameCount
        }
    }

    val density = LocalDensity.current
    val pxPerUnit = with(density) { unit.toPx() }.roundToInt().coerceAtLeast(2).toFloat()
    val widthDp = with(density) { (GRID_W * pxPerUnit).toDp() }
    val heightDp = with(density) { (GRID_H * pxPerUnit).toDp() }

    val laptopFrame = if (isDark) Color(0xFFD8D5CE) else Color(0xFF475569)
    val laptopBase = if (isDark) Color(0xFFA8A59E) else Color(0xFF334155)
    val zColor = if (isDark) Color(0xFFE7A994) else Color(0xFFB85D3F)

    Canvas(
        modifier
            .size(widthDp, heightDp)
            .clearAndSetSemantics { },
    ) {
        val u = pxPerUnit
        fun px(x: Int, y: Int, w: Int = 1, h: Int = 1, color: Color = CrabBody) {
            if (w <= 0 || h <= 0) return
            drawRect(
                color = color,
                topLeft = Offset(x * u, y * u),
                size = Size(w * u, h * u),
            )
        }

        when (pose) {
            ClawdPose.STAND -> drawStand(frame, ::px)
            ClawdPose.WALK -> drawWalk(frame, ::px)
            ClawdPose.LAPTOP -> drawLaptop(frame, laptopFrame, laptopBase, ::px)
            ClawdPose.STRETCH -> drawStretch(frame, ::px)
            ClawdPose.SNOOZE -> drawSnooze(frame, zColor, ::px)
        }
    }
}

private typealias PxDrawer = (x: Int, y: Int, w: Int, h: Int, color: Color) -> Unit

private fun drawStand(frame: Int, px: PxDrawer) {
    // Occasional gentle glance left/right and quick blink.
    val eyeDx = when (frame) {
        in 6..9 -> -1
        in 15..18 -> 1
        else -> 0
    }
    val blink = frame == 12 || frame == 23
    val bob = if (frame == 12) 1 else 0

    // Main blocky torso (10 x 6)
    px(4, 4 + bob, 10, 6, CrabBody)
    // Subtle lower edge shade
    px(4, 9 + bob, 10, 1, CrabShade)
    // Cute side claws
    px(2, 6 + bob, 2, 2, CrabBody)
    px(14, 6 + bob, 2, 2, CrabBody)
    // Eyes
    if (blink) {
        px(6 + eyeDx, 7 + bob, 1, 1, CrabEye)
        px(11 + eyeDx, 7 + bob, 1, 1, CrabEye)
    } else {
        px(6 + eyeDx, 6 + bob, 1, 2, CrabEye)
        px(11 + eyeDx, 6 + bob, 1, 2, CrabEye)
    }
    // Four stubby legs
    px(5, 10, 1, 2, CrabBody)
    px(7, 10, 1, 2, CrabBody)
    px(10, 10, 1, 2, CrabBody)
    px(12, 10, 1, 2, CrabBody)
}

private fun drawWalk(frame: Int, px: PxDrawer) {
    // 8-frame sideways crab scuttle with bouncy body and alternating legs/claws
    val step = frame % 4
    val dx = when (frame) {
        0, 1 -> 0
        2, 3 -> 1
        4, 5 -> 0
        else -> -1
    }
    val dy = if (step == 1 || step == 3) 1 else 0
    val leftArmY = if (step == 0 || step == 1) 5 else 6
    val rightArmY = if (step == 0 || step == 1) 6 else 5
    val lookDx = if (frame < 4) 1 else 0

    // Torso
    px(4 + dx, 4 + dy, 10, 6, CrabBody)
    px(4 + dx, 9 + dy, 10, 1, CrabShade)
    // Animated wiggling side claws
    px(2 + dx, leftArmY + dy, 2, 2, CrabBody)
    px(14 + dx, rightArmY + dy, 2, 2, CrabBody)
    // Eyes looking in direction of scuttle
    px(6 + dx + lookDx - 1, 6 + dy, 1, 2, CrabEye)
    px(11 + dx + lookDx - 1, 6 + dy, 1, 2, CrabEye)
    // Alternating leg gait
    val outerDown = step == 0 || step == 2
    px(5 + dx, 10, 1, if (outerDown) 2 else 1, CrabBody)
    px(7 + dx, 10, 1, if (outerDown) 1 else 2, CrabBody)
    px(10 + dx, 10, 1, if (outerDown) 1 else 2, CrabBody)
    px(12 + dx, 10, 1, if (outerDown) 2 else 1, CrabBody)
}

private fun drawLaptop(frame: Int, laptopFrame: Color, laptopBase: Color, px: PxDrawer) {
    // Clawd sits on the left typing enthusiastically on a glowing pixel laptop!
    val bob = if (frame % 4 == 2) 1 else 0
    val rightTap = frame % 2 == 0
    val leftTap = (frame + 1) % 2 == 0

    // Torso shifted left to make room for laptop
    px(1, 4 + bob, 9, 6, CrabBody)
    px(1, 9 + bob, 9, 1, CrabShade)
    // Left arm resting back
    px(0, 6 + bob, 1, 2, CrabBody)
    // Eyes focused intently right toward laptop screen
    px(4, 6 + bob, 1, 2, CrabEye)
    px(8, 6 + bob, 1, 2, CrabEye)
    // Legs tucked neatly while sitting
    px(2, 10, 1, 2, CrabBody)
    px(4, 10, 1, 2, CrabBody)
    px(7, 10, 1, 2, CrabBody)
    px(9, 10, 1, 2, CrabBody)

    // Typing claws hammering keyboard
    px(10, if (leftTap) 8 else 9, 2, 1, CrabBody)
    px(10, if (rightTap) 7 else 8, 1, 1, CrabShade)

    // Pixel laptop base (keyboard deck)
    px(11, 10, 6, 1, laptopBase)
    px(10, 11, 7, 1, laptopFrame)

    // Angled laptop lid + glowing screen
    px(15, 5, 2, 5, laptopFrame)
    px(14, 6, 1, 4, laptopFrame)
    // Screen reflection / streaming code pixels on front edge of lid
    px(13, 6, 1, 3, LaptopScreenDark)
    val glowRow = 6 + (frame % 3)
    px(13, glowRow, 1, 1, if (frame % 2 == 0) LaptopCodeGlow else LaptopCodePulse)
    // Tiny code spark above screen every few frames
    if (frame == 1 || frame == 5) {
        px(12, 4, 1, 1, LaptopCodeGlow)
    } else if (frame == 2 || frame == 6) {
        px(13, 3, 1, 1, LaptopCodePulse)
    }
}

private fun drawStretch(frame: Int, px: PxDrawer) {
    // 10-frame happy overhead claw stretch & bounce!
    val phase = when (frame) {
        0, 9 -> 0
        1, 8 -> 1
        2, 7 -> 2
        else -> 3 // full overhead stretch
    }
    val topY = if (phase >= 2) 3 else 4
    val bodyH = if (phase >= 2) 7 else 6

    // Stretched torso
    px(4, topY, 10, bodyH, CrabBody)
    px(4, 9, 10, 1, CrabShade)

    // Claws lifting upward through the phases
    when (phase) {
        0 -> {
            px(2, 6, 2, 2, CrabBody)
            px(14, 6, 2, 2, CrabBody)
        }
        1 -> {
            px(2, 5, 2, 2, CrabBody)
            px(14, 5, 2, 2, CrabBody)
        }
        2 -> {
            px(2, 3, 2, 3, CrabBody)
            px(14, 3, 2, 3, CrabBody)
        }
        else -> {
            // Full joyful stretch overhead!
            px(2, 1, 2, 4, CrabBody)
            px(14, 1, 2, 4, CrabBody)
            px(3, 1, 1, 1, CrabShade)
            px(14, 1, 1, 1, CrabShade)
        }
    }

    // Happy squinting eyes during peak stretch
    if (phase >= 2) {
        px(6, topY + 2, 2, 1, CrabEye)
        px(10, topY + 2, 2, 1, CrabEye)
    } else {
        px(6, topY + 2, 1, 2, CrabEye)
        px(11, topY + 2, 1, 2, CrabEye)
    }

    // Legs planted firmly
    px(5, 10, 1, 2, CrabBody)
    px(7, 10, 1, 2, CrabBody)
    px(10, 10, 1, 2, CrabBody)
    px(12, 10, 1, 2, CrabBody)
}

private fun drawSnooze(frame: Int, zColor: Color, px: PxDrawer) {
    // Slow breathing bob (4 frames down, 8 frames normal)
    val inhale = frame in 4..8
    val bob = if (inhale) 1 else 0

    // Relaxed sleeping body
    px(4, 5 + bob, 10, 5 - bob, CrabBody)
    px(4, 9, 10, 1, CrabShade)
    // Drooping sleepy arms
    px(2, 7 + bob, 2, 2, CrabBody)
    px(14, 7 + bob, 2, 2, CrabBody)
    // Closed peaceful sleeping eyes (horizontal slits)
    px(5, 7 + bob, 2, 1, CrabEye)
    px(11, 7 + bob, 2, 1, CrabEye)
    // Stubby legs tucked
    px(5, 10, 1, 2, CrabBody)
    px(7, 10, 1, 2, CrabBody)
    px(10, 10, 1, 2, CrabBody)
    px(12, 10, 1, 2, CrabBody)

    // Animated rising pixel 'z' -> 'Z'
    val zStep = frame % 6
    if (zStep in 0..3) {
        // Small 'z' near head
        val zx = 13 + (zStep / 2)
        val zy = 3 - (zStep / 2)
        px(zx, zy, 2, 1, zColor)
        px(zx, zy + 1, 1, 1, zColor)
        px(zx, zy + 2, 2, 1, zColor)
    }
    if (zStep in 2..5) {
        // Larger 'Z' drifting higher up-right
        val bx = 15
        val by = (3 - (zStep - 2)).coerceAtLeast(0)
        px(bx, by, 3, 1, zColor.copy(alpha = if (zStep == 5) 0.45f else 0.9f))
        px(bx + 1, by + 1, 1, 1, zColor.copy(alpha = if (zStep == 5) 0.45f else 0.9f))
        px(bx, by + 2, 3, 1, zColor.copy(alpha = if (zStep == 5) 0.45f else 0.9f))
    }
}

private val ShimmerEase = CubicBezierEasing(0.714f, 0.121f, 0.211f, 0.888f)

/**
 * 3-second diagonal spotlight shimmer adapted from ccd-android's `Working.kt`.
 * Repaints opaque text with [ink] and sweeps a [peak] glint across it without recomposing.
 */
@Composable
fun Modifier.shimmer(ink: Color, peak: Color, on: Boolean = true): Modifier {
    if (!on) {
        return graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }.drawWithContent {
            drawContent()
            drawRect(ink, blendMode = BlendMode.SrcIn)
        }
    }
    val t = rememberInfiniteTransition(label = "shimmer").animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(3000, easing = LinearEasing)),
        label = "shimmerT",
    )
    return graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }.drawWithContent {
        drawContent()
        val w = size.width
        val x = -0.5f * w + 2f * w * ShimmerEase.transform(((t.value - 0.15f) / 0.7f).coerceIn(0f, 1f))
        val lean = size.height * 0.29f
        drawRect(
            Brush.linearGradient(
                0f to ink,
                0.5f to peak,
                1f to ink,
                start = Offset(x - 0.5f * w, lean),
                end = Offset(x + 0.5f * w, -lean),
            ),
            blendMode = BlendMode.SrcIn,
        )
    }
}

/**
 * Animated three-dot breathing indicator (or attention ring when [blocked] is true),
 * ported from ccd-android's `WorkingMark` for non-Claude agents and compact rows.
 */
@Composable
fun WorkingMark(
    size: Dp = 18.dp,
    color: Color = ClaudeClay,
    blocked: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val ms = remember { mutableFloatStateOf(0f) }
    LaunchedEffect(blocked) {
        val start = withFrameNanos { it }
        var shown = -1
        while (true) withFrameNanos { now ->
            val t = (now - start) / 1_000_000f
            val frame = (t / 33.333f).toInt()
            if (frame != shown) {
                shown = frame
                ms.floatValue = t
            }
        }
    }
    Canvas(modifier.size(size).clearAndSetSemantics { }) {
        val t = ms.floatValue
        if (blocked) {
            val u = this.size.minDimension / 20f
            val pulse = 0.88f + 0.12f * ((1f + cos(2f * PI.toFloat() * t / 1400f)) / 2f)
            drawCircle(color, 7.2f * u * pulse, style = Stroke(1.4f * u))
            drawCircle(color, 2.8f * u)
        } else {
            drawBreathingDots(t, color)
        }
    }
}

private fun DrawScope.drawBreathingDots(ms: Float, color: Color) {
    val u = size.minDimension / 20f
    val cx = 10f * u
    val cy = 10f * u
    val open = 533f
    if (ms < 267f) {
        drawCircle(color, (3.1f + 1.5f * (ms / 267f)) / 2f * u, Offset(cx, cy))
        return
    }
    val p = if (ms < open) 1f else (1f - cos(2f * PI.toFloat() * (ms - open) / 1333f)) / 2f
    val spread = if (ms < open) (ms - 267f) / 266f else 1f
    val off = (6.8f - 2.1f * (if (ms < open) 0f else p)) * spread * u
    val side = (3.5f - 1.1f * (if (ms < open) 0f else p)) * u
    val mid = (2.4f + 1.0f * (if (ms < open) 1f - spread else p)) * u
    drawCircle(color, side / 2f, Offset(cx - off, cy))
    drawCircle(color, mid / 2f, Offset(cx, cy))
    drawCircle(color, side / 2f, Offset(cx + off, cy))
}
