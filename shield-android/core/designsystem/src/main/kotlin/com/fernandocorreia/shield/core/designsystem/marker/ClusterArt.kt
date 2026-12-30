package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.ShieldElevation
import com.fernandocorreia.shield.core.designsystem.ShieldType
import com.fernandocorreia.shield.core.designsystem.color
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import com.fernandocorreia.shield.core.model.clusterRadius
import java.util.Locale
import kotlin.math.hypot
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Several events drawn as one (DESIGN.md §9): a disc, a ring in the colour of the highest severity inside, the split by
 * severity, and the count. Without a split the ring is all it says: none is guessed.
 */
public data class ClusterArt(
    val count: Int,
    val maxSeverity: Severity,
    /** Most severe first, together 1. Empty when the server sent none. */
    val shares: List<SeverityShare>,
)

/** A part of the ring, in degrees clockwise from three o'clock. */
internal data class RingArc(val severity: Severity, val start: Float, val sweep: Float)

private const val FULL_TURN = 360f
private const val TWELVE_O_CLOCK = -90f

/** One severity is the ring already. */
internal fun ClusterArt.arcs(): List<RingArc> {
    if (shares.size <= 1) return emptyList()
    var start = TWELVE_O_CLOCK
    return shares.map { (severity, share) ->
        val sweep = (share * FULL_TURN).toFloat()
        RingArc(severity, start, sweep).also { start += sweep }
    }
}

private const val THOUSAND = 1_000.0
private const val ONE_DECIMAL_UNDER = 9.95
private val UNITS = listOf("K", "M", "B")

/** "77", "1.2K", "12K": what iPhone's compact number says. */
internal fun shortCount(count: Int): String {
    var value = count.toDouble()
    var unit = ""
    // 999.5 would round to a thousand of the unit before.
    for (next in UNITS) {
        if (value.roundToInt() < THOUSAND) break
        value /= THOUSAND
        unit = next
    }
    if (unit.isEmpty() || value >= ONE_DECIMAL_UNDER) return "${value.roundToInt()}$unit"
    return String.format(Locale.ROOT, "%.1f", value).removeSuffix(".0") + unit
}

private val SHADOW_ROOM = 4.dp
private val RING = 2.dp
private val ARC = 4.dp
private val ARC_INSET = 5.dp
private val TEXT_INSET = 7.dp

/** Of a line's height. */
private const val DIGIT_HEIGHT = 0.7f

/** Across the disc. */
private val ClusterArt.diameter: Dp
    get() = (clusterRadius(count) * 2).dp

/** The side of the whole picture, with room for the shadow. The disc is in its middle. */
public fun ClusterArt.size(): Dp = diameter + SHADOW_ROOM * 2

/** Draws [art] in the middle. The count gets smaller when it wouldn't fit. */
public fun DrawScope.drawCluster(art: ClusterArt, text: TextMeasurer) {
    val radius = art.diameter.toPx() / 2
    drawShadowed(Path().apply { addOval(Rect(center, radius)) }, ShieldColors.panel, ShieldElevation.marker)
    drawCircle(art.maxSeverity.color, radius - RING.toPx() / 2, style = Stroke(RING.toPx()))
    val ring = Rect(center, radius - ARC_INSET.toPx())
    art.arcs().forEach { (severity, start, sweep) ->
        drawArc(severity.color, start, sweep, useCenter = false, ring.topLeft, ring.size, style = Stroke(ARC.toPx()))
    }
    val count =
        text.measure(
            shortCount(art.count),
            ShieldType.meta.copy(fontWeight = FontWeight.SemiBold, color = ShieldColors.ink),
            softWrap = false,
            maxLines = 1,
        )
    val room = Size(count.size.width.toFloat(), count.size.height.toFloat())
    val inside = 2 * (radius - TEXT_INSET.toPx())
    scale(min(1f, inside / hypot(room.width, room.height * DIGIT_HEIGHT))) {
        drawText(count, topLeft = center - Offset(room.width / 2, room.height / 2))
    }
}
