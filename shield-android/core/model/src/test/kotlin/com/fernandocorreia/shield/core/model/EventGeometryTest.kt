package com.fernandocorreia.shield.core.model

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class EventGeometryTest {
    private fun area(vararg corners: Pair<Double, Double>) =
        EventGeometry.Polygons(listOf(listOf(corners.map { (longitude, latitude) -> Coordinate(latitude, longitude) })))

    @Test
    fun `a point has nothing to draw beside its marker`() {
        assertFalse(EventGeometry.Point(Coordinate(0.0, 0.0)).hasShape)
        assertTrue(EventGeometry.Lines(emptyList()).hasShape)
    }

    @Test
    fun `a point gets a fixed span`() {
        val at = Coordinate(10.0, 20.0)
        assertEquals(GeoBox(19.0, 9.0, 21.0, 11.0), EventGeometry.Point(at).frame(at))
    }

    @Test
    fun `an area is padded by a fifth each side`() {
        val box = area(0.0 to 0.0, 10.0 to 0.0, 10.0 to 5.0, 0.0 to 5.0, 0.0 to 0.0).frame(Coordinate(2.5, 5.0))
        assertEquals(GeoBox(-2.0, -1.0, 12.0, 6.0), box)
    }

    @Test
    fun `an area across the antimeridian stays one box`() {
        val area = area(170.0 to 0.0, -170.0 to 0.0, -170.0 to 10.0, 170.0 to 10.0, 170.0 to 0.0)
        val box = area.frame(Coordinate(5.0, 180.0))
        assertTrue(box.crossesAntimeridian)
        assertEquals(166.0, box.minLongitude)
        assertEquals(-166.0, box.maxLongitude)
    }

    @Test
    fun `a ring without points is framed as its event's point`() =
        assertEquals(GeoBox(19.0, 9.0, 21.0, 11.0), EventGeometry.Polygons(emptyList()).frame(Coordinate(10.0, 20.0)))

    @Test
    fun `unwrapped longitudes never jump, and start near their anchor`() {
        val ring = listOf(170.0, -170.0, 175.0).map { Coordinate(0.0, it) }
        assertEquals(listOf(170.0, 190.0, 175.0), EventGeometry.unwrapped(ring).map { it.longitude })
        assertEquals(listOf(-190.0, -170.0, -185.0), EventGeometry.unwrapped(ring, near = -170.0).map { it.longitude })
        assertEquals(emptyList<Coordinate>(), EventGeometry.unwrapped(emptyList(), near = 0.0))
    }
}
