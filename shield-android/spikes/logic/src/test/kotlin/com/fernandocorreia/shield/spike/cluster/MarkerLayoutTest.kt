package com.fernandocorreia.shield.spike.cluster

import kotlin.math.abs
import kotlin.random.Random
import kotlin.system.measureNanoTime
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class MarkerLayoutTest {
    private fun hazard(id: String, latitude: Double = 38.7, longitude: Double = -9.1, severity: Severity = Severity.Minor) =
        MapPoint(id, latitude, longitude, severity, Group.Hazard)

    private fun List<MapPoint>.ids() = map { it.id }.toSet()

    @Test
    fun `points far apart stay markers`() {
        val layout = layoutMarkers(listOf(hazard("lisbon"), hazard("tokyo", 35.7, 139.7)), 6.0, null)
        assertEquals(0, layout.clusters.size)
        assertEquals(setOf("lisbon", "tokyo"), layout.markers.ids())
    }

    @Test
    fun `near hazards become one cluster`() {
        val layout = layoutMarkers(listOf(hazard("a"), hazard("b", 38.705), hazard("c", 38.7, -9.105)), 6.0, null)
        assertEquals(listOf(setOf("a", "b", "c")), layout.clusters.map { it.members.ids() })
        assertEquals(emptyList<MapPoint>(), layout.markers)
    }

    @Test
    fun `hazards and conflicts cluster apart`() {
        val points = listOf(hazard("h1"), hazard("h2"), hazard("c1").copy(group = Group.Conflict), hazard("c2").copy(group = Group.Conflict))
        val clusters = layoutMarkers(points, 6.0, null).clusters.associate { it.group to it.members.ids() }
        assertEquals(mapOf(Group.Hazard to setOf("h1", "h2"), Group.Conflict to setOf("c1", "c2")), clusters)
    }

    @Test
    fun `ash and resolved never join`() {
        val points = listOf(hazard("a"), hazard("b"), hazard("ash").copy(group = Group.Ash), hazard("old").copy(resolved = true))
        val layout = layoutMarkers(points, 6.0, null)
        assertEquals(listOf(setOf("a", "b")), layout.clusters.map { it.members.ids() })
        assertEquals(setOf("ash"), layout.markers.ids())
        assertEquals(setOf("old"), layout.hidden.ids())
    }

    @Test
    fun `the selected twin stands alone`() {
        val layout = layoutMarkers(listOf(hazard("open"), hazard("twin", severity = Severity.Severe)), 6.0, "open")
        assertEquals(0, layout.clusters.size)
        assertEquals(setOf("open"), layout.markers.ids())
        assertEquals(setOf("twin"), layout.hidden.ids())
    }

    @Test
    fun `clusters form across the date line`() {
        val layout = layoutMarkers(listOf(hazard("w", -17.0, 179.999), hazard("e", -17.0, -179.999)), 6.0, null)
        assertEquals(1, layout.clusters.size)
        assertTrue(abs(layout.clusters.single().longitude) > 179.9)
    }

    @Test
    fun `extreme is never hidden`() {
        val layout = layoutMarkers(listOf(hazard("extreme", severity = Severity.Extreme), hazard("open")), 6.0, "open")
        assertEquals(setOf("extreme", "open"), layout.markers.ids())
    }

    @Test
    fun `a conflict gives way to a hazard`() {
        val conflict = hazard("war", severity = Severity.Severe).copy(group = Group.Conflict)
        val layout = layoutMarkers(listOf(conflict, hazard("quake")), 6.0, null)
        assertEquals(setOf("quake"), layout.markers.ids())
        assertEquals(setOf("war"), layout.hidden.ids())
    }

    @Test
    fun `ash hides nothing`() {
        val layout = layoutMarkers(listOf(hazard("ash", severity = Severity.Severe).copy(group = Group.Ash), hazard("quake")), 6.0, null)
        assertEquals(setOf("ash", "quake"), layout.markers.ids())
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
        val layout = layoutMarkers(points, 6.0, points.first().id)
        val placed = layout.clusters.flatMap { it.members } + layout.markers + layout.hidden
        assertTrue(layout.clusters.isNotEmpty() && layout.markers.isNotEmpty() && layout.hidden.isNotEmpty())
        assertEquals(points.size, placed.size)
        assertEquals(points.ids(), placed.ids())
    }

    @Test
    fun `order of input does not matter`() {
        val points = randomPoints(1_000)
        fun layout(input: List<MapPoint>) =
            layoutMarkers(input, 6.0, points.first().id).let { l ->
                Triple(l.clusters.map { it.members.ids() }.toSet(), l.markers.ids(), l.hidden.ids())
            }
        assertEquals(layout(points), layout(points.shuffled(Random(7))))
    }

    @Test
    fun `prints the time for 5000 points`() {
        val points = randomPoints(5_000)
        repeat(50) { layoutMarkers(points, 6.0, null) }
        val times = List(50) { measureNanoTime { layoutMarkers(points, 6.0, null) } / 1e6 }.sorted()
        println("layoutMarkers, 5000 points: median %.2f ms, worst %.2f ms".format(times[25], times.last()))
    }

    /** Spread over 20 by 20 degrees, so that some cluster, some collide and some stand alone. */
    private fun randomPoints(count: Int): List<MapPoint> {
        val random = Random(42)
        return List(count) {
            MapPoint(
                id = "p$it",
                latitude = random.nextDouble(30.0, 50.0),
                longitude = random.nextDouble(-10.0, 10.0),
                severity = Severity.entries.random(random),
                group = Group.entries.random(random),
                resolved = random.nextInt(5) == 0,
            )
        }
    }
}
