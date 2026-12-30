package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.mercatorLatitude
import com.fernandocorreia.shield.core.model.mercatorY
import kotlin.math.log2
import kotlin.math.max
import kotlin.math.min

private const val FULL_TURN = 360.0

/** MapLibre's tiles, in dp. */
private const val TILE_SIZE = 512.0

/** A camera for a map that is all covered: as if this much were free. */
private const val SMALLEST_SIDE = 48.0

/** About a metre: an edge that went through MapLibre and back isn't quite the same. */
private const val ROUNDING = 1e-5

/** The view's edges in degrees, as MapLibre gives them: not wrapped, so [east] may be 189. */
internal data class VisibleEdges(val north: Double, val east: Double, val south: Double, val west: Double) {
    fun viewport(mapLibreZoom: Double): MapViewport =
        MapViewport.of(Coordinate((north + south) / 2, (west + east) / 2), north - south, east - west, mapLibreZoom)

    /** The edges of what the panels leave free of a view of [width] by [height] pixels. */
    fun free(insets: MapInsets, width: Int, height: Int): VisibleEdges {
        val top = mercatorY(north)
        val perPixel = (mercatorY(south) - top) / height
        val degrees = (east - west) / width
        return VisibleEdges(
            north = mercatorLatitude(top + insets.top * perPixel),
            east = east - insets.right * degrees,
            south = mercatorLatitude(top + (height - insets.bottom) * perPixel),
            west = west + insets.left * degrees,
        )
    }
}

/** Whether all of [other] is inside. */
internal fun GeoBox.holds(other: GeoBox): Boolean {
    val start = (other.minLongitude - minLongitude + ROUNDING).mod(FULL_TURN)
    return other.minLatitude >= minLatitude - ROUNDING &&
        other.maxLatitude <= maxLatitude + ROUNDING &&
        (longitudeSpan >= FULL_TURN || start + other.longitudeSpan <= longitudeSpan + 2 * ROUNDING)
}

internal data class Camera(val center: Coordinate, val zoom: Double)

/** The nearest camera that shows [box] and at least [minimumSpan] degrees each way in [width] by [height] dp. */
internal fun cameraFor(box: GeoBox, minimumSpan: Double, width: Double, height: Double): Camera {
    val middle = (box.minLatitude + box.maxLatitude) / 2
    val halfHeight = max(box.maxLatitude - box.minLatitude, minimumSpan) / 2
    val top = mercatorY(middle + halfHeight)
    val bottom = mercatorY(middle - halfHeight)
    val across = max(box.longitudeSpan, minimumSpan) / FULL_TURN
    val zoom =
        min(
            log2(width.coerceAtLeast(SMALLEST_SIDE) / (TILE_SIZE * across)),
            log2(height.coerceAtLeast(SMALLEST_SIDE) / (TILE_SIZE * (bottom - top))),
        )
    val center = Coordinate(mercatorLatitude((top + bottom) / 2), box.minLongitude + box.longitudeSpan / 2)
    return Camera(center, zoom.coerceAtLeast(0.0))
}
