package com.fernandocorreia.shield.core.model

import kotlin.time.Duration.Companion.hours
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class HazardEventTest {
    @Test
    fun `display order is severity, then recency`() {
        val sorted = sampleEvents().sortedForDisplay()
        assertEquals(Severity.Extreme, sorted.first().severity)
        assertEquals(
            listOf("M6.1 earthquake off Coquimbo", "Flood warning, Emilia-Romagna"),
            sorted.filter { it.severity == Severity.Severe }.map { it.title },
        )
        assertTrue(sorted.last().isResolved)
    }

    @Test
    fun `a resolved event follows every active one, whatever its severity`() {
        val resolvedExtreme = sampleEvents()[0].copy(status = EventStatus.Resolved)
        val minor = sampleEvents()[5]
        assertEquals(listOf(minor, resolvedExtreme), listOf(resolvedExtreme, minor).sortedForDisplay())
    }

    @Test
    fun `resolved words prefer an end that has passed`() {
        val resolved = sampleEvents().last()
        assertEquals("Resolved · ended 50 min ago", resolved.resolvedWords(NOW))
        assertEquals("Resolved · updated 50 min ago", resolved.copy(endedAt = null).resolvedWords(NOW))
        assertEquals("Resolved · updated 50 min ago", resolved.copy(endedAt = NOW + 1.hours).resolvedWords(NOW))
        assertNull(sampleEvents()[0].resolvedWords(NOW))
    }

    @Test
    fun `an earthquake has its own attributes`() {
        val quake = sampleEvents()[1]
        assertEquals(EarthquakeAttributes(6.1, "mww", 33.0, "yellow", false, 412, "reviewed"), quake.earthquake)
        assertNull(sampleEvents()[0].earthquake)
    }

    @Test
    fun `a country the event is in is only named`() =
        assertEquals("Portugal", EventCountry("PT", EventCountry.Relation.Within).phrase("Portugal"))

    @Test
    fun `a country nearby is never said to be hit`() {
        val nearby = EventCountry("CL", EventCountry.Relation.Nearby, 37.6)
        assertEquals("Off the coast of Chile, 38 km", nearby.phrase("Chile"))
        assertEquals("Off the coast of Chile", nearby.copy(distanceKm = null).phrase("Chile"))
    }
}
