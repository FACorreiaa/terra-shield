package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.Severity
import kotlin.math.abs
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.maplibre.geojson.LineString
import org.maplibre.geojson.MultiPoint
import org.maplibre.geojson.Point
import org.maplibre.geojson.Polygon

class EventShapeTest {
    private fun shape(geometry: EventGeometry, track: List<Coordinate> = emptyList()) =
        EventShape(geometry, EventKind.Forecast, Severity.Extreme, muted = false, track)

    private fun EventShape.geometries() = features().features().orEmpty().map { it.geometry() }

    private fun square(west: Double, south: Double, size: Double) =
        listOf(west to south, west + size to south, west + size to south + size, west to south).map { (x, y) ->
            Coordinate(y, x)
        }

    private fun List<Point>.neverJumps() =
        map { it.longitude() }.zipWithNext().all { (a, b) -> abs(a - b) <= 180 }

    /** The server cuts her cone in two at the date line. */
    @Test
    fun `Dora's cone never jumps across the map, and her track runs through it`() {
        val geometries = shape(doraCone(), DORA_TRACK).geometries()
        val cones = geometries.filterIsInstance<Polygon>().map { it.coordinates().single() }
        assertEquals(2, cones.size)
        assertTrue(cones.all { it.neverJumps() })

        val track = geometries.filterIsInstance<LineString>().single().coordinates()
        assertTrue(track.neverJumps())
        val ranges = cones.map { cone -> cone.minOf { it.longitude() }..cone.maxOf { it.longitude() } }
        val covered = track.map { it.longitude() }.count { x -> ranges.any { x in it || x - 360 in it } }
        assertEquals(DORA_TRACK.size, covered)
        assertEquals(track, geometries.filterIsInstance<MultiPoint>().single().coordinates())
    }

    @Test
    fun `a point is only its marker`() =
        assertEquals(emptyList<Any>(), shape(EventGeometry.Point(Coordinate(1.0, 2.0))).geometries())

    @Test
    fun `a track shows before the cone has loaded, but not one of a single point`() {
        val point = EventGeometry.Point(DORA_TRACK.first())
        assertEquals(2, shape(point, DORA_TRACK).geometries().size)
        assertEquals(0, shape(point, DORA_TRACK.take(1)).geometries().size)
    }

    @Test
    fun `a polygon keeps its holes, on its own side of the date line`() {
        val rings = listOf(square(175.0, 0.0, 10.0), square(-179.0, 2.0, 1.0))
        val polygon = shape(EventGeometry.Polygons(listOf(rings))).geometries().single() as Polygon
        assertEquals(2, polygon.coordinates().size)
        assertEquals(181.0, polygon.coordinates()[1].first().longitude(), 0.0)
    }

    @Test
    fun `each line is one feature`() {
        val lines = EventGeometry.Lines(listOf(square(0.0, 0.0, 1.0), square(5.0, 0.0, 1.0)))
        assertEquals(2, shape(lines).geometries().filterIsInstance<LineString>().size)
    }
}
