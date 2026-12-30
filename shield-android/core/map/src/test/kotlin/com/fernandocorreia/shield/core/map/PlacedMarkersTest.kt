package com.fernandocorreia.shield.core.map

import androidx.compose.ui.geometry.Offset
import com.fernandocorreia.shield.core.designsystem.marker.ClusterArt
import com.fernandocorreia.shield.core.designsystem.marker.MarkerState
import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

private const val WORLD_ZOOM = 2.0
private const val NEAR_ZOOM = 8.0

class PlacedMarkersTest {
    private fun taps(content: MapContent, zoom: Double) = place(content, zoom).map { it.tap }

    @Test
    fun `below zoom 6 a server cluster hides the markers under it, and none join`() {
        val cluster = serverCluster(40, 10.0, 10.0)
        val content =
            MapContent(
                events = listOf(marker(1, 10.5, 10.5), marker(2, 40.0, 40.0), marker(3, 40.1, 40.1)),
                clusters = listOf(cluster),
                clusterLabel = LABELS,
            )
        assertEquals(
            listOf(MapEvent.ServerClusterTapped(cluster), MapEvent.EventTapped(id(2))),
            taps(content, WORLD_ZOOM),
        )
    }

    @Test
    fun `clusters are at the bottom, then what is over and ash, then by severity, the selected on top`() {
        val content =
            MapContent(
                events =
                    listOf(
                        marker(1, 0.0, 10.0, Severity.Extreme),
                        marker(2, 0.0, 20.0, Severity.Minor),
                        marker(3, 0.0, 30.0, Severity.Minor),
                        marker(4, 0.0, 40.0, Severity.Extreme, resolved = true),
                        marker(5, 0.0, 50.0, Severity.Severe, HazardType.VolcanicAsh),
                    ),
                clusters = listOf(serverCluster(7, 50.0, 0.0)),
                selectedId = id(2),
                clusterLabel = LABELS,
            )
        val order = place(content, WORLD_ZOOM)
        assertEquals("7 events, Minor", order.first().label)
        assertEquals(listOf(5, 4, 3, 1, 2).map { "event $it" }, order.drop(1).map { it.label })
        assertEquals(listOf(false, false, false, false, true), order.drop(1).map { it.isSelected })
    }

    @Test
    fun `a cluster the map makes holds its events, their split and its words`() {
        val content =
            MapContent(
                events =
                    listOf(
                        marker(1, 10.0, 10.0, Severity.Minor),
                        marker(2, 10.0, 10.01, Severity.Severe),
                        marker(3, 10.01, 10.0, Severity.Minor),
                        marker(4, 12.0, 12.0),
                    ),
                clusterLabel = LABELS,
            )
        val (cluster, single) = place(content, NEAR_ZOOM)
        assertEquals(MapEvent.ClusterTapped(listOf(id(1), id(2), id(3))), cluster.tap)
        assertEquals("3 events, Severe", cluster.label)
        assertEquals(Severity.Severe, cluster.severity)
        val shares = listOf(SeverityShare(Severity.Severe, 1.0 / 3), SeverityShare(Severity.Minor, 2.0 / 3))
        assertEquals(Picture.Cluster(ClusterArt(3, Severity.Severe, shares)), cluster.picture)
        assertEquals(MapEvent.EventTapped(id(4)), single.tap)
    }

    @Test
    fun `a marker shows whether its event is stale or over`() {
        fun state(stale: Boolean, resolved: Boolean): MarkerState {
            val content = MapContent(listOf(marker(1, 0.0, 0.0, stale = stale, resolved = resolved)))
            return (place(content, WORLD_ZOOM).single().picture as Picture.Marker).art.state
        }
        assertEquals(MarkerState.Live, state(stale = false, resolved = false))
        assertEquals(MarkerState.Stale, state(stale = true, resolved = false))
        assertEquals(MarkerState.Resolved, state(stale = true, resolved = true))
    }

    /** A flat world of 1,000 px, one pixel per dp, where longitude is x and latitude is y. */
    private fun hit(at: Offset, vararg placed: Placed): MapEvent? =
        hit(placed.toList(), at, density = 1f, worldWidth = 1_000f) { (latitude, longitude) ->
                Offset(longitude.toFloat(), latitude.toFloat())
            }
            ?.tap

    private fun at(number: Int, x: Double, y: Double) =
        place(MapContent(listOf(marker(number, 0.0, 0.0))), WORLD_ZOOM).single().copy(coordinate = Coordinate(y, x))

    @Test
    fun `a tap opens the nearest within 24 dp`() {
        val left = at(1, 100.0, 50.0)
        val right = at(2, 128.0, 50.0)
        assertEquals(left.tap, hit(Offset(110f, 50f), left, right))
        assertEquals(right.tap, hit(Offset(118f, 50f), left, right))
        assertEquals(left.tap, hit(Offset(100f, 74f), left))
        assertNull(hit(Offset(100f, 75f), left))
    }

    @Test
    fun `all of a big cluster can be tapped`() {
        val content = MapContent(clusters = listOf(serverCluster(5_000, 0.0, 0.0)), clusterLabel = LABELS)
        val cluster = place(content, WORLD_ZOOM).single().copy(coordinate = Coordinate(50.0, 100.0))
        assertEquals(cluster.tap, hit(Offset(127f, 50f), cluster))
        assertNull(hit(Offset(129f, 50f), cluster))
    }

    /** On a wide screen the smallest zoom shows the world more than once. */
    @Test
    fun `a marker can be tapped in each copy of the world`() {
        val marker = at(1, 100.0, 50.0)
        assertEquals(marker.tap, hit(Offset(1_100f, 50f), marker))
        assertEquals(marker.tap, hit(Offset(-895f, 50f), marker))
    }
}
