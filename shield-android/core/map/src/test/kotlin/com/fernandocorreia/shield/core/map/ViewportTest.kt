package com.fernandocorreia.shield.core.map

import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.MapViewport
import kotlin.math.log2
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class ViewportTest {
    private fun assertBox(expected: GeoBox, actual: GeoBox, tolerance: Double = 0.001) {
        assertEquals(expected.minLongitude, actual.minLongitude, tolerance)
        assertEquals(expected.minLatitude, actual.minLatitude, tolerance)
        assertEquals(expected.maxLongitude, actual.maxLongitude, tolerance)
        assertEquals(expected.maxLatitude, actual.maxLatitude, tolerance)
    }

    /** As MapLibre gave them on Android 9. */
    @Test
    fun `around Fiji the box crosses the date line`() {
        val viewport = VisibleEdges(north = 3.4, east = 189.0, south = -35.4, west = 169.0).viewport(4.0)
        assertBox(GeoBox(169.0, -35.4, -171.0, 3.4), viewport.box)
        assertEquals(5, viewport.zoom)
    }

    @Test
    fun `the smallest zoom of a phone is not the whole world`() {
        val viewport = VisibleEdges(85.1, 87.2, -85.1, -87.2).viewport(0.9)
        val limit = GeoBox.MERCATOR_LATITUDE_LIMIT
        assertBox(GeoBox(-87.2, -limit, 87.2, limit), viewport.box)
        assertEquals(1, viewport.zoom)
    }

    @Test
    fun `more than a turn is the whole world`() =
        assertEquals(MapViewport.World, VisibleEdges(85.1, 200.0, -85.1, -200.0).viewport(0.0))

    @Test
    fun `panels leave the upper part free`() {
        val whole = VisibleEdges(north = 40.0, east = 12.0, south = -40.0, west = 8.0)
        val free = whole.free(MapInsets(bottom = 1_200), width = 1_080, height = 2_400)
        assertEquals(40.0, free.north, 0.001)
        assertEquals(0.0, free.south, 0.001)
        assertEquals(8.0, free.west, 0.001)
        val side = whole.free(MapInsets(left = 270), width = 1_080, height = 2_400)
        assertEquals(9.0, side.west, 0.001)
        assertEquals(-40.0, side.south, 0.001)
    }

    @Test
    fun `a box holds what lies inside it, across the date line too`() {
        val fiji = GeoBox(169.0, -35.0, -171.0, 3.0)
        assertTrue(fiji.holds(fiji))
        assertTrue(fiji.holds(GeoBox(175.0, -20.0, -175.0, -10.0)))
        assertTrue(fiji.holds(GeoBox(-179.0, -20.0, -175.0, -10.0)))
        assertFalse(fiji.holds(GeoBox(160.0, -20.0, -175.0, -10.0)))
        assertFalse(fiji.holds(GeoBox(175.0, -20.0, -175.0, 4.0)))
        assertFalse(fiji.holds(GeoBox(0.0, -20.0, 10.0, -10.0)))
        assertTrue(GeoBox.World.holds(fiji))
        assertFalse(fiji.holds(GeoBox.World))
    }

    @Test
    fun `a frame is as near as shows the whole box`() {
        // A quarter of the world is 128 dp at zoom 0, so 256 dp of width are zoom 1.
        val wide = cameraFor(GeoBox(-45.0, -1.0, 45.0, 1.0), minimumSpan = 0.5, width = 256.0, height = 800.0)
        assertEquals(1.0, wide.zoom, 0.001)
        assertEquals(0.0, wide.center.latitude, 0.001)
        val high = cameraFor(GeoBox(-1.0, -45.0, 1.0, 45.0), minimumSpan = 0.5, width = 800.0, height = 256.0)
        assertTrue(high.zoom < 1.0, "${high.zoom}")
    }

    @Test
    fun `a frame across the date line has its middle there`() {
        val camera = cameraFor(GeoBox(170.0, -20.0, -170.0, 0.0), minimumSpan = 0.5, width = 400.0, height = 800.0)
        assertEquals(180.0, camera.center.longitude, 0.001)
    }

    @Test
    fun `a single place is not framed closer than the smallest span`() {
        val place = GeoBox(10.0, 45.0, 10.0, 45.0)
        val camera = cameraFor(place, minimumSpan = 0.5, width = 512.0, height = 4_000.0)
        assertEquals(log2(360 / 0.5), camera.zoom, 0.001)
        assertEquals(45.0, camera.center.latitude, 0.01)
    }

    /** A sheet at its highest leaves nothing free. */
    @Test
    fun `a covered map still gives a camera`() {
        val camera = cameraFor(GeoBox(0.0, 0.0, 10.0, 10.0), minimumSpan = 0.5, width = 400.0, height = -20.0)
        assertTrue(camera.zoom.isFinite())
    }
}
