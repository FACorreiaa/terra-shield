package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.nativePaint
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.fernandocorreia.shield.core.designsystem.Glyph
import com.fernandocorreia.shield.core.designsystem.Glyphs
import com.fernandocorreia.shield.core.designsystem.Shadow
import com.fernandocorreia.shield.core.designsystem.ShieldAlpha
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.ShieldElevation
import com.fernandocorreia.shield.core.designsystem.color
import com.fernandocorreia.shield.core.designsystem.drawGlyph
import com.fernandocorreia.shield.core.designsystem.glyph
import com.fernandocorreia.shield.core.designsystem.markerScale
import com.fernandocorreia.shield.core.designsystem.shape
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Severity

/** Whether what a marker says is current. One that isn't is grey and faded, with a badge that says why. */
public enum class MarkerState {
    Live,
    /** Its source has gone quiet: a clock. */
    Stale,
    /** It is over: a check. */
    Resolved,
}

/**
 * How one event looks on the map (DESIGN.md §4 and §5). Severity sets shape, colour and size, [kind] sets the form.
 * Equal ones look the same, so a picture of one serves all.
 */
public data class MarkerArt(
    val type: HazardType,
    val severity: Severity,
    val kind: EventKind,
    val state: MarkerState = MarkerState.Live,
    val selected: Boolean = false,
    /** With animations off, two still rings stand in for an extreme event's pulse. */
    val stillPulse: Boolean = false,
)

private val BASE = 28.dp
private const val SELECTED_SCALE = 1.15f

/** Around the shape, for the ring of a selected marker, the badge and the shadow. */
private val ROOM = 8.dp

private val RING = 2.dp
private val WARNING_INSET = 3.dp
private val SELECTION_OUTSET = 3.dp
private const val FORECAST_FILL = 0.85f
private const val GLYPH_STROKE = 2.5f

private val STILL_ROOM = 12.dp

/** The two still rings: how far out, and how strong. */
private val STILL_RINGS = listOf(6.dp to 0.6f, 10.dp to 0.3f)

private val DETECTION = 6.dp

private val BADGE_RADIUS = 6.5.dp
private val BADGE_GLYPH = 9.dp
private val BADGE_INSET = 1.5.dp
private const val BADGE_STROKE = 3.5f

private val GREY = ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(0f) })

/** The side of the shape's box. */
public val Severity.side: Dp
    get() = BASE * markerScale

private val MarkerArt.hasStillPulse: Boolean
    get() = stillPulse && severity == Severity.Extreme && state == MarkerState.Live

/** The side of the whole picture. The shape is in its middle. */
public fun MarkerArt.size(): Dp =
    severity.side * (if (selected) SELECTED_SCALE else 1f) + (if (hasStillPulse) STILL_ROOM else ROOM) * 2

/** Draws [art] in the middle. */
public fun DrawScope.drawMarker(art: MarkerArt) {
    val box = Rect(center, art.severity.side.toPx() / 2)
    scale(if (art.selected) SELECTED_SCALE else 1f) {
        if (art.state == MarkerState.Live) {
            drawForm(art, box)
        } else {
            faded { drawForm(art, box) }
            if (art.kind != EventKind.Detection) {
                drawBadge(if (art.state == MarkerState.Resolved) Glyphs.check else Glyphs.clock, box)
            }
        }
    }
}

private fun DrawScope.drawForm(art: MarkerArt, box: Rect) {
    val color = art.severity.color
    val shape = art.severity.shape
    val outline = shape.outline(box)
    val ring = Stroke(RING.toPx())
    if (art.hasStillPulse) {
        STILL_RINGS.forEach { (outset, alpha) ->
            drawPath(shape.outline(box.inflate(outset.toPx())), color, alpha, ring)
        }
    }
    when (art.kind) {
        EventKind.Detection -> return drawCircle(ShieldColors.kindDetection, DETECTION.toPx() / 2)
        EventKind.Forecast -> {
            drawShadowed(outline, ShieldColors.canvas.copy(alpha = FORECAST_FILL), ShieldElevation.marker)
            drawPath(outline, color, style = ring)
        }
        EventKind.Warning -> {
            drawShadowed(outline, color, ShieldElevation.marker)
            drawPath(shape.outline(box.deflate(WARNING_INSET.toPx())), ShieldColors.canvas, style = ring)
        }
        EventKind.Observed -> drawShadowed(outline, color, ShieldElevation.marker)
    }
    if (art.selected) {
        drawPath(shape.outline(box.inflate(SELECTION_OUTSET.toPx())), ShieldColors.ink, style = ring)
    }
    val glyph = Rect(box.center + Offset(0f, box.height * shape.glyphDrop), box.width * shape.glyphShare / 2)
    drawGlyph(art.type.glyph, if (art.kind == EventKind.Forecast) color else ShieldColors.canvas, glyph, GLYPH_STROKE)
}

/** `muted`, never `ok`: green stays off the map (DESIGN.md §3). */
private fun DrawScope.drawBadge(glyph: Glyph, box: Rect) {
    val middle = box.topRight + Offset(-BADGE_INSET.toPx(), BADGE_INSET.toPx())
    drawCircle(ShieldColors.muted, BADGE_RADIUS.toPx(), middle)
    drawGlyph(glyph, ShieldColors.canvas, Rect(middle, BADGE_GLYPH.toPx() / 2), BADGE_STROKE)
}

private fun DrawScope.faded(draw: DrawScope.() -> Unit) {
    val paint =
        Paint().apply {
            alpha = ShieldAlpha.stale
            colorFilter = GREY
        }
    drawIntoCanvas { it.saveLayer(Rect(Offset.Zero, size), paint) }
    draw()
    drawIntoCanvas { it.restore() }
}

/** [path] filled with [color], over its shadow. */
internal fun DrawScope.drawShadowed(path: Path, color: Color, shadow: Shadow) {
    val paint =
        Paint().apply {
            this.color = color
            nativePaint.setShadowLayer(shadow.blur.toPx(), 0f, shadow.y.toPx(), shadow.color.toArgb())
        }
    drawIntoCanvas { it.drawPath(path, paint) }
}
