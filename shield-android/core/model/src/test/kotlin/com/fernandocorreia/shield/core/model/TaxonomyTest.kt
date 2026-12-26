package com.fernandocorreia.shield.core.model

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class TaxonomyTest {
    @Test
    fun `severity runs from minor to extreme`() {
        assertEquals(
            listOf(Severity.Minor, Severity.Moderate, Severity.Severe, Severity.Extreme),
            Severity.entries.sorted(),
        )
        assertTrue(Severity.Extreme > Severity.Severe)
    }

    @Test
    fun `an unknown type is other`() {
        assertEquals(HazardType.TropicalCyclone, HazardType.fromWire("tropical_cyclone"))
        assertEquals(HazardType.Other, HazardType.fromWire("meteor"))
    }

    @Test
    fun `every type is read back from its wire value`() =
        assertEquals(HazardType.entries, HazardType.entries.map { HazardType.fromWire(it.wire) })

    @Test
    fun `conflicts and ash are not hazards`() =
        assertEquals(
            setOf(HazardType.Conflict, HazardType.VolcanicAsh),
            HazardType.entries.toSet() - HazardType.hazards,
        )
}
