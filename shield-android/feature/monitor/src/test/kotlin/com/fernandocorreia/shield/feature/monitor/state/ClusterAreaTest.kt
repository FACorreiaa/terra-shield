@file:OptIn(ExperimentalCoroutinesApi::class)

package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventCluster
import com.fernandocorreia.shield.core.model.EventCountry
import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

private fun cluster(at: Coordinate, box: GeoBox) =
    EventCluster(at, count = 2, maxSeverity = Severity.Severe, types = mapOf(HazardType.Wind to 2), box = box)

/** At zoom 4 a cell is 5.625° of longitude wide: −11.25° to −5.625° holds western Iberia. */
private val iberia = cluster(Coordinate(40.0, -8.0), GeoBox(-9.0, 39.0, -6.0, 41.0))

/** From ClusterAreaTests.swift, without its replay half. */
class ClusterAreaTest {
    private val repository = FakeEventRepository()

    private fun event(n: Int, longitude: Double, latitude: Double, severity: Severity = Severity.Moderate) =
        event(n, severity, at = Coordinate(latitude, longitude))

    private fun HazardEvent.within(iso2: String, relation: EventCountry.Relation = EventCountry.Relation.Within) =
        copy(countries = listOf(EventCountry(iso2, relation)))

    private fun answer(vararg events: HazardEvent, truncated: Boolean = false) {
        repository.onSnapshot = { _, _ -> Outcome.Ok(snapshot(*events, truncated = truncated)) }
    }

    private fun TestScope.selection() = Selection(repository, backgroundScope)

    private fun TestScope.opened(query: EventQuery = EventQuery()) =
        selection().also {
            it.openCluster(iberia, zoom = 4, query = query)
            runCurrent()
        }

    private val Selection.area
        get() = (panel.value as Panel.Area).area

    @Test
    fun `a server cluster lists only its own events, most severe first`() = runTest {
        val portugal = event(1, -8.0, 40.0).within("PT")
        val spain = event(2, -6.0, 39.5, Severity.Severe).within("ES")
        val neighbour = event(3, -5.0, 39.5, Severity.Extreme).within("ES")
        repository.onSnapshot = { _, _ ->
            delay(100)
            Outcome.Ok(snapshot(portugal, spain, neighbour))
        }
        val query = EventQuery(minimumSeverity = Severity.Moderate)
        val selection = opened(query)
        val loading = selection.area
        assertTrue(loading.loading)
        assertEquals(2, loading.count)
        assertEquals(iberia.box, loading.box)
        advanceTimeBy(101)
        val area = selection.area
        assertEquals(listOf(spain, portugal), area.events)
        assertFalse(area.loading || area.truncated)
        // Asked for unclustered, with the filters the cluster was made with, in its own box and a margin.
        assertEquals(listOf(query to MapViewport(requestBox(iberia), MapViewport.DETAIL_ZOOM)), repository.asked)
        assertEquals(listOf("ES", "PT"), area.countryCodes)
    }

    @Test
    fun `a cut list says so only when some of its events are missing`() = runTest {
        answer(event(1, -8.0, 40.0), event(2, -7.0, 40.0), truncated = true)
        assertFalse(opened().area.truncated)
        answer(event(1, -8.0, 40.0), truncated = true)
        assertTrue(opened().area.truncated)
    }

    @Test
    fun `a failure can be tried again`() = runTest {
        repository.onSnapshot = { _, _ -> Outcome.Failed(LoadFailure.Offline) }
        val selection = opened()
        assertEquals(LoadFailure.Offline, selection.area.failure)
        assertFalse(selection.area.loading)
        answer(event(1, -8.0, 40.0))
        selection.retry()
        runCurrent()
        assertEquals(1, selection.area.events.size)
        assertEquals(null, selection.area.failure)
        selection.retry()
        runCurrent()
        assertEquals(2, repository.snapshotCalls)
    }

    /** The address has four decimals: an edge at x.00004 must not move inward past its event. */
    @Test
    fun `the request keeps the events on the box's edges`() {
        val box = requestBox(cluster(Coordinate(40.00002, -8.00002), GeoBox(-8.00004, 40.0, -8.0, 40.00004)))
        assertTrue(box.minLongitude <= -8.0001 && box.maxLatitude >= 40.0001)
        assertTrue(box.maxLongitude >= -7.9999 && box.minLatitude <= 39.9999)
        // And never past the world's edges, which the API refuses.
        val corner = requestBox(cluster(Coordinate(89.99, 179.99), GeoBox(179.98, 89.98, 180.0, 90.0)))
        assertEquals(180.0, corner.maxLongitude)
        assertEquals(90.0, corner.maxLatitude)
    }

    @Test
    fun `a cluster of the map's own has its events already`() = runTest {
        val selection = selection()
        selection.openCluster(listOf(event(1, 10.0, 50.0, Severity.Minor), event(2, 10.1, 50.1, Severity.Extreme)))
        val area = selection.area
        assertFalse(area.loading)
        assertEquals(2, area.count)
        assertEquals(Severity.Extreme, area.events.first().severity)
        assertEquals(GeoBox(10.0, 50.0, 10.1, 50.1), area.box)
        assertEquals(0, repository.snapshotCalls)
    }

    @Test
    fun `its box is small across the antimeridian too`() = runTest {
        val selection = selection()
        selection.openCluster(listOf(event(1, 179.0, -17.0), event(2, -179.0, -18.0)))
        assertEquals(GeoBox(179.0, -18.0, -179.0, -17.0), selection.area.box)
    }

    @Test
    fun `countries go by their events, and a nearby one doesn't count`() = runTest {
        val selection = selection()
        val events =
            listOf(
                event(1, 1.0, 1.0).within("FR"),
                event(2, 1.0, 1.0).within("ES"),
                event(3, 1.0, 1.0).within("ES"),
                event(4, 1.0, 1.0).within("AD"),
                event(5, 1.0, 1.0).within("PT", EventCountry.Relation.Nearby),
            )
        selection.openCluster(events)
        assertEquals(listOf("ES", "AD", "FR"), selection.area.countryCodes)
    }

    /** Back closes the event first, then the list under it. */
    @Test
    fun `an event opened from the list goes back to it`() = runTest {
        answer(event(1, -8.0, 40.0))
        val selection = opened()
        val list = selection.panel.value
        selection.select(selection.area.events.first())
        assertTrue(selection.panel.value is Panel.Detail)
        selection.close()
        assertEquals(list, selection.panel.value)
        selection.close()
        assertEquals(Panel.Events, selection.panel.value)
    }

    @Test
    fun `a cluster replaces the event and the list before it`() = runTest {
        repository.onSnapshot = { _, _ ->
            delay(100)
            Outcome.Ok(snapshot(event(1, -8.0, 40.0)))
        }
        val selection = opened()
        selection.select(event(9, 0.0, 0.0))
        selection.openCluster(listOf(event(2, 10.0, 50.0)))
        advanceTimeBy(1_000)
        assertEquals(listOf(event(2, 10.0, 50.0)), selection.area.events)
        selection.close()
        assertEquals(Panel.Events, selection.panel.value)
    }
}
