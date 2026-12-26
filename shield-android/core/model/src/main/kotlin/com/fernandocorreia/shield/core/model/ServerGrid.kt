package com.fernandocorreia.shield.core.model

import kotlin.math.PI
import kotlin.math.floor
import kotlin.math.ln
import kotlin.math.pow
import kotlin.math.sin

/** The server's clustering grid (backend `features/events/cluster.go`). Change both together. */
internal object ServerGrid {
    private const val TILE_SIZE = 256.0
    private const val CELL_SIZE = 64.0

    data class Cell(val x: Int, val y: Int)

    fun cell(coordinate: Coordinate, zoom: Int): Cell {
        val cells = TILE_SIZE * 2.0.pow(zoom) / CELL_SIZE
        return Cell(
            x = floor(mercatorX(coordinate.longitude) * cells).toInt(),
            y = floor(mercatorY(coordinate.latitude) * cells).toInt(),
        )
    }
}

private const val FULL_TURN = 360

/** Web Mercator: 0 at 180° west, 1 at 180° east. Not wrapped. */
internal fun mercatorX(longitude: Double): Double = longitude / FULL_TURN + 1.0 / 2

/** Web Mercator: 0 at the northern edge, 1 at the southern one. */
internal fun mercatorY(latitude: Double): Double {
    val limit = GeoBox.MERCATOR_LATITUDE_LIMIT
    val sine = sin(Math.toRadians(latitude.coerceIn(-limit, limit)))
    return 1.0 / 2 - ln((1 + sine) / (1 - sine)) / (2 * 2 * PI)
}
