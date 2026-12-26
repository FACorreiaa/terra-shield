package com.fernandocorreia.shield.core.model

import kotlin.math.max
import kotlin.math.min

private const val HALF_TURN = 180.0
private const val FULL_TURN = 360.0

/** A frame is 1.4 times as wide as what it shows: a fifth more on each side. */
private const val FRAME_SCALE = 1.4

/** What an event covers, from its detail. */
public sealed interface EventGeometry {
    /** Whether there is an area or a track to draw: a point is already the marker. */
    public val hasShape: Boolean
        get() = this !is Point

    public data class Point(val coordinate: Coordinate) : EventGeometry

    public data class Lines(val lines: List<List<Coordinate>>) : EventGeometry

    /** Each polygon is its rings: the outer one first, then its holes. */
    public data class Polygons(val polygons: List<List<List<Coordinate>>>) : EventGeometry

    /**
     * The box that shows this shape on the map: a fifth wider on each side, at least [minimumSpan] degrees across, and
     * one box even across ±180°.
     */
    public fun frame(around: Coordinate, minimumSpan: Double = 2.0): GeoBox {
        val points = rings().flatMap { unwrapped(it, near = around.longitude) }.ifEmpty { listOf(around) }
        val (west, east) = padded(points.map { it.longitude }, minimumSpan)
        val (south, north) = padded(points.map { it.latitude }, minimumSpan)
        val limit = GeoBox.MERCATOR_LATITUDE_LIMIT
        return GeoBox(wrapped(west), max(south, -limit), wrapped(east), min(north, limit))
    }

    private fun rings(): List<List<Coordinate>> =
        when (this) {
            is Point -> listOf(listOf(coordinate))
            is Lines -> lines
            is Polygons -> polygons.flatten()
        }

    public companion object {
        /**
         * [ring] with longitudes that never step more than 180°, so a shape across ±180° stays one shape: 170, −170
         * becomes 170, 190. The first point is within 180° of [near], which lines a polygon's holes up with its outer
         * ring.
         */
        public fun unwrapped(ring: List<Coordinate>, near: Double? = null): List<Coordinate> {
            var previous = near ?: ring.firstOrNull()?.longitude ?: return ring
            return ring.map { point ->
                previous = nearest(point.longitude, previous)
                point.copy(longitude = previous)
            }
        }
    }
}

/** [longitude], a whole number of turns away, within 180° of [to]. */
private fun nearest(longitude: Double, to: Double): Double {
    var near = longitude
    while (near - to > HALF_TURN) near -= FULL_TURN
    while (to - near > HALF_TURN) near += FULL_TURN
    return near
}

private fun wrapped(longitude: Double) = nearest(longitude, to = 0.0)

private fun padded(values: List<Double>, minimumSpan: Double): Pair<Double, Double> {
    val low = values.min()
    val high = values.max()
    val half = max(high - low, minimumSpan / FRAME_SCALE) * FRAME_SCALE / 2
    val middle = (low + high) / 2
    return middle - half to middle + half
}
