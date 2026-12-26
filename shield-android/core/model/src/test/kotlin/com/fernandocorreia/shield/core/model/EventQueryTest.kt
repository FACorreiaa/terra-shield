package com.fernandocorreia.shield.core.model

import java.util.UUID
import kotlin.time.Duration
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class EventQueryTest {
    private fun EventQuery.on(events: List<HazardEvent>) = events.filter { matches(it, NOW) }.sortedForDisplay()

    @Test
    fun `the default shows every active event`() =
        assertEquals(sampleEvents().filterNot { it.isResolved }.sortedForDisplay(), EventQuery().on(sampleEvents()))

    @Test
    fun `including resolved shows the resolved one last`() {
        val events = EventQuery(includeResolved = true).on(sampleEvents())
        assertEquals(sampleEvents().size, events.size)
        assertTrue(events.last().isResolved)
    }

    @Test
    fun `filters by severity and country`() {
        val severe = EventQuery(minimumSeverity = Severity.Severe).on(sampleEvents())
        assertEquals(listOf(Severity.Extreme, Severity.Severe, Severity.Severe), severe.map { it.severity })
        assertEquals(
            listOf("Wildfire near Leiria", "Heavy rain forecast, Minho"),
            EventQuery(country = "PT").on(sampleEvents()).map { it.title },
        )
    }

    @Test
    fun `forecasts can be left out`() {
        val events = EventQuery(kinds = setOf(EventKind.Observed, EventKind.Warning)).on(sampleEvents())
        assertEquals(5, events.size)
        assertFalse(events.any { it.kind == EventKind.Forecast })
    }

    private fun event(updated: Duration, ended: Duration?) =
        HazardEvent(
            id = UUID.randomUUID(),
            source = "meteoalarm",
            type = HazardType.Wind,
            kind = EventKind.Warning,
            status = if (ended == null) EventStatus.Active else EventStatus.Resolved,
            severity = Severity.Moderate,
            sourceSeverity = null,
            title = "t",
            centroid = Coordinate(0.0, 0.0),
            observedAt = NOW - updated,
            updatedAt = NOW - updated,
            endedAt = ended?.let { NOW - it },
            fetchedAt = NOW,
        )

    @Test
    fun `a resolved event is windowed by its end`() {
        val query = EventQuery(includeResolved = true, window = 24.hours)
        assertTrue(query.matches(event(updated = 48.hours, ended = 1.hours), NOW))
        assertFalse(query.matches(event(updated = 1.hours, ended = 48.hours), NOW))
    }

    @Test
    fun `a resolved event without an end is windowed by its update`() {
        val query = EventQuery(includeResolved = true, window = 24.hours)
        val event = event(updated = 1.hours, ended = 1.hours).copy(endedAt = null)
        assertTrue(query.matches(event, NOW))
        assertFalse(query.matches(event.copy(updatedAt = NOW - 48.hours), NOW))
    }

    /** Fuego has erupted since 2002: the default 24 h, and the shortest window, both show it. */
    @Test
    fun `an active event matches any window`() {
        val eruption = event(updated = (24 * 365).days, ended = null)
        for (window in EventQuery.windows) {
            assertTrue(EventQuery(window = window).matches(eruption, NOW))
            assertTrue(EventQuery(includeResolved = true, window = window).matches(eruption, NOW))
        }
    }
}
