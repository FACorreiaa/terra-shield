package com.fernandocorreia.shield.core.model

import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class ServerGridTest {
    /** At zoom 4 a cell is 5.625° of longitude wide: -11.25° to -5.625° holds western Iberia. */
    private val iberia =
        EventCluster(
            centroid = Coordinate(40.0, -8.0),
            count = 2,
            maxSeverity = Severity.Severe,
            types = mapOf(HazardType.Wind to 2),
            box = GeoBox(-9.0, 39.0, -6.0, 41.0),
        )

    /** The server's rule (backend `features/events/cluster.go`): same 64-point cell at the zoom asked for. */
    @Test
    fun `a cluster holds the events in its cell`() {
        assertTrue(iberia.contains(Coordinate(39.5, -6.0), zoom = 4))
        // One cell east, though inside the cluster's box drawn wider.
        assertFalse(iberia.contains(Coordinate(39.5, -5.0), zoom = 4))
        // A zoom further in splits the same cell.
        assertFalse(iberia.contains(Coordinate(39.5, -6.0), zoom = 6))
        // Past Web Mercator's edge the latitude is clamped, never a crash.
        assertFalse(iberia.contains(Coordinate(90.0, -8.0), zoom = 4))
    }
}
