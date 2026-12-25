package com.fernandocorreia.shield.core.model

import java.util.UUID
import kotlin.math.abs
import kotlin.random.Random
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class MarkerLayoutTest {
    private fun id(name: String) = UUID.nameUUIDFromBytes(name.toByteArray())

    private fun ids(vararg names: String) = names.map(::id).toSet()

    private fun hazard(
        name: String,
        latitude: Double = 38.7,
        longitude: Double = -9.1,
        severity: Severity = Severity.Minor,
    ) = MapPoint(id(name), Coordinate(latitude, longitude), severity, MapPoint.Group.Hazard)

    private fun point(longitude: Double) = hazard("at $longitude", 0.0, longitude)

    private fun List<MapPoint>.ids() = map { it.id }.toSet()

    private fun layoutMarkers(points: List<MapPoint>, zoom: Double, selected: String?) =
        layoutMarkers(points, emptyList(), zoom, selected?.let(::id))

    @Test
    fun `points far apart stay markers`() {
        val layout = layoutMarkers(listOf(hazard("lisbon"), hazard("tokyo", 35.7, 139.7)), 6.0, null)
        assertEquals(0, layout.clusters.size)
        assertEquals(ids("lisbon", "tokyo"), layout.markers.ids())
    }

    @Test
    fun `near hazards become one cluster`() {
        val layout = layoutMarkers(listOf(hazard("a"), hazard("b", 38.705), hazard("c", 38.7, -9.105)), 6.0, null)
        assertEquals(listOf(ids("a", "b", "c")), layout.clusters.map { it.members.ids() })
        assertEquals(emptyList<MapPoint>(), layout.markers)
    }

    @Test
    fun `hazards and conflicts cluster apart`() {
        val points =
            listOf(
                hazard("h1"),
                hazard("h2"),
                hazard("c1").copy(group = MapPoint.Group.Conflict),
                hazard("c2").copy(group = MapPoint.Group.Conflict),
            )
        val clusters = layoutMarkers(points, 6.0, null).clusters.associate { it.group to it.members.ids() }
        assertEquals(
            mapOf(MapPoint.Group.Hazard to ids("h1", "h2"), MapPoint.Group.Conflict to ids("c1", "c2")),
            clusters,
        )
    }

    @Test
    fun `ash and resolved never join`() {
        val points =
            listOf(
                hazard("a"),
                hazard("b"),
                hazard("ash").copy(group = MapPoint.Group.Ash),
                hazard("old").copy(resolved = true),
            )
        val layout = layoutMarkers(points, 6.0, null)
        assertEquals(listOf(ids("a", "b")), layout.clusters.map { it.members.ids() })
        assertEquals(ids("ash"), layout.markers.ids())
        assertEquals(ids("old"), layout.hidden.ids())
    }

    @Test
    fun `the selected twin stands alone`() {
        val layout = layoutMarkers(listOf(hazard("open"), hazard("twin", severity = Severity.Severe)), 6.0, "open")
        assertEquals(0, layout.clusters.size)
        assertEquals(ids("open"), layout.markers.ids())
        assertEquals(ids("twin"), layout.hidden.ids())
    }

    @Test
    fun `clusters form across the date line`() {
        val layout = layoutMarkers(listOf(hazard("w", -17.0, 179.999), hazard("e", -17.0, -179.999)), 6.0, null)
        assertEquals(1, layout.clusters.size)
        assertTrue(abs(layout.clusters.single().coordinate.longitude) > 179.9)
    }

    @Test
    fun `extreme is never hidden`() {
        val layout = layoutMarkers(listOf(hazard("extreme", severity = Severity.Extreme), hazard("open")), 6.0, "open")
        assertEquals(ids("extreme", "open"), layout.markers.ids())
    }

    @Test
    fun `a conflict gives way to a hazard`() {
        val conflict = hazard("war", severity = Severity.Severe).copy(group = MapPoint.Group.Conflict)
        val layout = layoutMarkers(listOf(conflict, hazard("quake")), 6.0, null)
        assertEquals(ids("quake"), layout.markers.ids())
        assertEquals(ids("war"), layout.hidden.ids())
    }

    @Test
    fun `ash hides nothing`() {
        val layout =
            layoutMarkers(
                listOf(hazard("ash", severity = Severity.Severe).copy(group = MapPoint.Group.Ash), hazard("quake")),
                6.0,
                null,
            )
        assertEquals(ids("ash", "quake"), layout.markers.ids())
    }

    @Test
    fun `below zoom 5 nothing clusters`() {
        val points = listOf(hazard("a"), hazard("b", 38.705), hazard("c", 38.7, -9.105))
        assertEquals(0, layoutMarkers(points, 4.9, null).clusters.size)
        assertEquals(1, layoutMarkers(points, 5.0, null).clusters.size)
    }

    @Test
    fun `every point is accounted for`() {
        val points = randomPoints(1_000)
        val layout = layoutMarkers(points, emptyList(), 6.0, points.first().id)
        val placed = layout.clusters.flatMap { it.members } + layout.markers + layout.hidden
        assertTrue(layout.clusters.isNotEmpty() && layout.markers.isNotEmpty() && layout.hidden.isNotEmpty())
        assertEquals(points.size, placed.size)
        assertEquals(points.ids(), placed.ids())
    }

    @Test
    fun `order of input does not matter`() {
        val points = randomPoints(1_000)
        fun layout(input: List<MapPoint>) =
            layoutMarkers(input, emptyList(), 6.0, points.first().id).let { l ->
                Triple(l.clusters.map { it.members.ids() }.toSet(), l.markers.ids(), l.hidden.ids())
            }
        assertEquals(layout(points), layout(points.shuffled(Random(7))))
    }

    @Test
    fun `a marker under a server cluster is hidden`() {
        // At zoom 3 one degree of longitude is 11.4 dp at the equator: 2 degrees are 22.8 dp, 5 are 56.9 dp.
        val near = point(longitude = 2.0)
        val far = point(longitude = 5.0)
        val cluster = MapObstacle(Coordinate(0.0, 0.0), clusterRadius(1_000)) // 28 dp, so markers keep 42 dp away
        val layout = layoutMarkers(listOf(near, far), listOf(cluster), zoom = 3.0, selectedId = null)
        assertEquals(listOf(near), layout.hidden)
        assertEquals(listOf(far), layout.markers)
    }

    @Test
    fun `a selected marker is never hidden by a server cluster`() {
        val selected = point(longitude = 2.0)
        val cluster = MapObstacle(Coordinate(0.0, 0.0), clusterRadius(1_000))
        assertEquals(listOf(selected), layoutMarkers(listOf(selected), listOf(cluster), 3.0, selected.id).markers)
    }

    @Test
    fun `a bigger cluster keeps markers further away`() {
        assertEquals(18.0, clusterRadius(2), 0.01)
        assertEquals(28.0, clusterRadius(1_000), 0.01)
        assertEquals(28.0, clusterRadius(50_000), 0.01)
    }

    @Test
    fun `an obstacle works across the date line`() {
        val cluster = MapObstacle(Coordinate(0.0, 179.0), clusterRadius(1_000))
        assertEquals(1, layoutMarkers(listOf(point(-179.0)), listOf(cluster), 3.0, null).hidden.size)
    }

    /** Spread over 20 by 20 degrees, so that some cluster, some collide and some stand alone. */
    private fun randomPoints(count: Int): List<MapPoint> {
        val random = Random(42)
        return List(count) {
            MapPoint(
                id = id("p$it"),
                coordinate = Coordinate(random.nextDouble(30.0, 50.0), random.nextDouble(-10.0, 10.0)),
                severity = Severity.entries.random(random),
                group = MapPoint.Group.entries.random(random),
                resolved = random.nextInt(5) == 0,
            )
        }
    }
}
