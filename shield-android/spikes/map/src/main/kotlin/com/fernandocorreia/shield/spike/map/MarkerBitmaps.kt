package com.fernandocorreia.shield.spike.map

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import com.fernandocorreia.shield.spike.cluster.Group
import com.fernandocorreia.shield.spike.cluster.MapPoint
import com.fernandocorreia.shield.spike.cluster.MarkerCluster
import com.fernandocorreia.shield.spike.cluster.Severity
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.log10
import kotlin.math.min
import kotlin.math.sin

/**
 * Marker and cluster pictures, after markerArt.ts and clusterArt.ts on the web, simplified: no glyphs, badges or rings.
 * Each distinct look is drawn once.
 */
class MarkerBitmaps(private val density: Float) {
    private val cache = HashMap<String, Bitmap>()

    fun marker(point: MapPoint, selected: Boolean): Pair<String, Bitmap> {
        val name = "marker-${point.group}-${point.severity}-${point.resolved}-$selected"
        return name to cache.getOrPut(name) { drawMarker(point, selected) }
    }

    fun cluster(cluster: MarkerCluster): Pair<String, Bitmap> {
        val shares = Severity.entries.reversed().map { severity -> cluster.members.count { it.severity == severity } }
        val name = "cluster-${cluster.group}-${shares.joinToString("-")}"
        return name to cache.getOrPut(name) { drawCluster(shares) }
    }

    private fun drawMarker(point: MapPoint, selected: Boolean): Bitmap {
        val scale = if (selected) 1.3f else 1f
        val side = 28 * markerScale(point.severity) * scale
        return bitmap(side + 8) { center ->
            val outline = outline(point.severity, center, side / 2)
            drawPath(outline, fill(if (point.group == Group.Conflict) CONFLICT else color(point.severity), point.resolved))
            drawPath(outline, stroke(if (selected) Color.WHITE else PANEL, if (selected) 3f else 1.5f))
        }
    }

    private fun drawCluster(shares: List<Int>): Bitmap {
        val count = shares.sum()
        val side = 36 + 20 * min(1f, log10(count / 2f) / log10(500f))
        val highest = Severity.entries.reversed()[shares.indexOfFirst { it > 0 }]
        return bitmap(side + 2) { center ->
            drawCircle(center, center, side / 2, fill(PANEL, faded = false))
            drawCircle(center, center, side / 2 - 1, stroke(color(highest), 2f))
            if (shares.count { it > 0 } > 1) {
                val inset = side / 2 - 7
                val box = RectF(center - inset, center - inset, center + inset, center + inset)
                var start = -90f
                Severity.entries.reversed().zip(shares).forEach { (severity, share) ->
                    val sweep = 360f * share / count
                    drawArc(box, start, sweep, false, stroke(color(severity), 4f))
                    start += sweep
                }
            }
            val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
                color = Color.WHITE
                textSize = 12f
                textAlign = Paint.Align.CENTER
            }
            drawText(count.toString(), center, center - (text.ascent() + text.descent()) / 2, text)
        }
    }

    /** Draws in dp on a square of [side] dp. */
    private fun bitmap(side: Float, draw: Canvas.(center: Float) -> Unit): Bitmap {
        val pixels = (side * density).toInt()
        val bitmap = Bitmap.createBitmap(pixels, pixels, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        canvas.scale(density, density)
        canvas.draw(side / 2)
        return bitmap
    }

    private fun outline(severity: Severity, center: Float, radius: Float): Path =
        when (severity) {
            Severity.Minor -> Path().apply { addCircle(center, center, radius, Path.Direction.CW) }
            Severity.Moderate -> polygon(center, radius, corners = 4, turn = 0.0)
            Severity.Severe -> polygon(center, radius, corners = 3, turn = 0.0)
            Severity.Extreme -> polygon(center, radius, corners = 8, turn = PI / 8)
        }

    private fun polygon(center: Float, radius: Float, corners: Int, turn: Double) = Path().apply {
        repeat(corners) {
            val angle = turn - PI / 2 + 2 * PI * it / corners
            val x = center + radius * cos(angle).toFloat()
            val y = center + radius * sin(angle).toFloat()
            if (it == 0) moveTo(x, y) else lineTo(x, y)
        }
        close()
    }

    private fun fill(color: Int, faded: Boolean) = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color
        if (faded) alpha = 110
    }

    private fun stroke(color: Int, width: Float) = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color
        style = Paint.Style.STROKE
        strokeWidth = width
    }
}

private val PANEL = Color.rgb(18, 24, 33)
private val CONFLICT = Color.rgb(178, 146, 255)

private fun color(severity: Severity): Int =
    when (severity) {
        Severity.Minor -> 0xFF8DA2BE
        Severity.Moderate -> 0xFFFFB54A
        Severity.Severe -> 0xFFFF8540
        Severity.Extreme -> 0xFFF35D62
    }.toInt()

private fun markerScale(severity: Severity): Float =
    when (severity) {
        Severity.Minor -> 0.8f
        Severity.Moderate -> 1f
        Severity.Severe -> 1.15f
        Severity.Extreme -> 1.3f
    }
