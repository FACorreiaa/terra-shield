package com.fernandocorreia.shield.core.designsystem

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.vector.PathParser
import java.util.concurrent.ConcurrentHashMap

/** The side of the box that Lucide draws its icons in. */
private const val GLYPH_BOX = 24f
private const val GLYPH_STROKE = 2f

/** There are as many as there are icons, and each is read once. */
private val PATHS = ConcurrentHashMap<Glyph, List<Path>>()

private fun Glyph.read(): List<Path> = PATHS.getOrPut(this) { paths.map { PathParser().parsePathString(it).toPath() } }

/** Draws [glyph] in [box], which is square. [stroke] counts in the icon's own 24 units, as Lucide's 2 does. */
public fun DrawScope.drawGlyph(glyph: Glyph, color: Color, box: Rect, stroke: Float = GLYPH_STROKE) {
    val style = Stroke(stroke, cap = StrokeCap.Round, join = StrokeJoin.Round)
    withTransform({
        translate(box.left, box.top)
        scale(box.width / GLYPH_BOX, box.height / GLYPH_BOX, Offset.Zero)
    }) {
        glyph.read().forEach { drawPath(it, color, style = style) }
    }
}
