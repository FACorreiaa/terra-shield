package com.fernandocorreia.shield.core.model

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.CsvSource

class MapTypesTest {
    private fun viewport(zoom: Double) = MapViewport.of(Coordinate(0.0, 0.0), 10.0, 10.0, zoom)

    /** The API counts zoom in 256 px tiles, MapLibre in 512 px ones. */
    @ParameterizedTest
    @CsvSource("4.99, 5", "5.0, 6", "0.0, 1", "25.0, 22")
    fun `the API's zoom is one more than the map's`(map: Double, api: Int) = assertEquals(api, viewport(map).zoom)

    @Test
    fun `zoomed out past the world is the whole world`() {
        val box = MapViewport.of(Coordinate(0.0, 30.0), 200.0, 400.0, 1.0).box
        assertEquals(GeoBox.World, box)
    }

    @Test
    fun `a region over the Pacific crosses the antimeridian`() {
        val box = MapViewport.of(Coordinate(-17.0, 178.0), 10.0, 10.0, 5.0).box
        assertTrue(box.crossesAntimeridian)
        assertEquals(173.0, box.minLongitude)
        assertEquals(-177.0, box.maxLongitude)
        assertEquals(10.0, box.longitudeSpan)
        assertTrue(Coordinate(-18.0, 179.5) in box) // Fiji, east of 180
        assertTrue(Coordinate(-18.0, -178.5) in box) // and west of it
        assertFalse(Coordinate(-18.0, 0.0) in box)
    }

    @Test
    fun `the bbox parameter has four decimals`() =
        assertEquals("-9.5000,36.9500,-6.1890,42.1500", GeoBox(-9.5, 36.95, -6.18901234, 42.15).parameter)

    private fun cluster(severities: Map<Severity, Int>) =
        EventCluster(
            centroid = Coordinate(0.0, 0.0),
            count = 4,
            maxSeverity = Severity.Severe,
            types = mapOf(HazardType.Wildfire to 4),
            severities = severities,
            box = GeoBox(0.0, 0.0, 1.0, 1.0),
        )

    @Test
    fun `shares are most severe first and add up to one`() =
        assertEquals(
            listOf(SeverityShare(Severity.Severe, 0.25), SeverityShare(Severity.Minor, 0.75)),
            cluster(mapOf(Severity.Minor to 3, Severity.Severe to 1)).severityShares,
        )

    @Test
    fun `no split is invented when the server sent none`() =
        assertEquals(emptyList<SeverityShare>(), cluster(emptyMap()).severityShares)

    @Test
    fun `the total counts the events inside clusters`() =
        assertEquals(11, MapSnapshot(sampleEvents(), listOf(cluster(emptyMap())), false, NOW).totalCount)
}
