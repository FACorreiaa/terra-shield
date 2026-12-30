package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Path
import com.fernandocorreia.shield.core.designsystem.SeverityShape
import com.fernandocorreia.shield.core.designsystem.SeverityShape.Circle
import com.fernandocorreia.shield.core.designsystem.SeverityShape.Diamond
import com.fernandocorreia.shield.core.designsystem.SeverityShape.Octagon
import com.fernandocorreia.shield.core.designsystem.SeverityShape.Triangle
import kotlin.math.sqrt

/** Each shape stays this far inside its box, so its edge isn't cut. */
private const val EDGE = 0.5f

/** A circle looks bigger than the other shapes, and a triangle higher: both are drawn this much smaller. */
private const val OPTICAL = 0.06f

/**
 * The corners of the shape in a box of [side], clockwise from the top; none for a circle. After `MarkerShape.swift`.
 */
internal fun SeverityShape.corners(side: Float): List<Offset> {
    val far = side - EDGE
    val middle = side / 2
    val width = side - 2 * EDGE
    return when (this) {
        Circle -> emptyList()
        Diamond -> listOf(Offset(middle, EDGE), Offset(far, middle), Offset(middle, far), Offset(EDGE, middle))
        Triangle -> {
            val base = far - width * OPTICAL
            listOf(Offset(middle, EDGE), Offset(far, base), Offset(EDGE, base))
        }
        Octagon -> {
            val near = EDGE + width / (2 + sqrt(2f))
            val away = side - near
            listOf(
                Offset(near, EDGE),
                Offset(away, EDGE),
                Offset(far, near),
                Offset(far, away),
                Offset(away, far),
                Offset(near, far),
                Offset(EDGE, away),
                Offset(EDGE, near),
            )
        }
    }
}

internal fun circleRadius(side: Float): Float = (side - 2 * EDGE) * (1f / 2 - OPTICAL)

/** The outline of the shape in [box], which is square. */
internal fun SeverityShape.outline(box: Rect): Path =
    Path().apply {
        val corners = corners(box.width)
        if (corners.isEmpty()) {
            addOval(Rect(box.center, circleRadius(box.width)))
        } else {
            corners.forEachIndexed { index, corner ->
                val (x, y) = box.topLeft + corner
                if (index == 0) moveTo(x, y) else lineTo(x, y)
            }
            close()
        }
    }

/** How much of the box the glyph may use. */
internal val SeverityShape.glyphShare: Float
    get() =
        when (this) {
            Circle,
            Octagon -> 0.52f
            Diamond -> 0.42f
            Triangle -> 0.38f
        }

/** How far below the middle the glyph sits, as a share of the box: a triangle's room is lower. */
internal val SeverityShape.glyphDrop: Float
    get() = if (this == Triangle) 0.12f else 0f
