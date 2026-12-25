package com.fernandocorreia.shield.core.model

import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class FiltersTest {
    @Test
    fun `the default has no active filters`() {
        assertTrue(EventQuery().isDefault)
        assertTrue(EventQuery(country = "PT").isDefault) // a place, not a filter
    }

    @Test
    fun `labels read as chips`() {
        val query =
            EventQuery(
                types = setOf(HazardType.Earthquake),
                minimumSeverity = Severity.Severe,
                kinds = setOf(EventKind.Warning),
                window = 7.days,
                includeResolved = true,
            )
        assertEquals(ActiveFilter.entries, query.activeFilters)
        assertEquals(
            listOf("Earthquake", "Severe+", "Warnings only", "7 d", "With resolved"),
            query.activeFilters.map(query::label),
        )

        fun types(vararg types: HazardType) = EventQuery(types = types.toSet()).label(ActiveFilter.Types)
        assertEquals("Flood, Storm", types(HazardType.Storm, HazardType.Flood))
        assertEquals("3 types", types(HazardType.Storm, HazardType.Flood, HazardType.Wildfire))
        val kinds = setOf(EventKind.Forecast, EventKind.Observed)
        assertEquals("Observed + forecasts", EventQuery(kinds = kinds).label(ActiveFilter.Kinds))
        assertEquals("1 h", EventQuery(window = 1.hours).label(ActiveFilter.Window))
        assertEquals("Any time", EventQuery(window = null).label(ActiveFilter.Window))
    }

    /** The window only holds resolved events, so without them it is no chip, but it is kept. */
    @Test
    fun `the window is a filter only with resolved included`() {
        val query = EventQuery(window = 1.hours)
        assertFalse(query.windowApplies)
        assertTrue(query.activeFilters.isEmpty() && query.isDefault)
        assertTrue(query.canReset)
        assertFalse(EventQuery(country = "PT").canReset)
        val withResolved = query.copy(includeResolved = true)
        assertTrue(withResolved.windowApplies)
        assertEquals(listOf(ActiveFilter.Window, ActiveFilter.Status), withResolved.activeFilters)
        assertEquals(1.hours, withResolved.removing(ActiveFilter.Status).window)
    }

    @Test
    fun `removing resets one dimension`() {
        val query = EventQuery(minimumSeverity = Severity.Extreme, window = 1.hours, includeResolved = true)
        val removed = query.removing(ActiveFilter.Severity)
        assertEquals(Severity.Minor, removed.minimumSeverity)
        assertEquals(1.hours, removed.window)
        assertEquals(listOf(ActiveFilter.Status), removed.removing(ActiveFilter.Window).activeFilters)
        assertTrue(EventQuery(includeResolved = true).removing(ActiveFilter.Status).isDefault)
    }

    @Test
    fun `a cell's tap filters and a second tap undoes it`() {
        val high = EventQuery().toggling(QuickFilter.HighSeverity)
        assertTrue(high.minimumSeverity == Severity.Severe && high.isOn(QuickFilter.HighSeverity))
        assertTrue(high.toggling(QuickFilter.HighSeverity).isDefault)
        val warnings = EventQuery().toggling(QuickFilter.Warnings)
        assertTrue(warnings.kinds == setOf(EventKind.Warning) && warnings.isOn(QuickFilter.Warnings))
        assertTrue(warnings.toggling(QuickFilter.Warnings).isDefault)
        assertEquals(Severity.Severe, high.toggling(QuickFilter.Warnings).minimumSeverity)
    }
}
