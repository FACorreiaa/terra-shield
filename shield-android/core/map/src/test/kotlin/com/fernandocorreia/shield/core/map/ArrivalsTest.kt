package com.fernandocorreia.shield.core.map

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class ArrivalsTest {
    private val arrivals = Arrivals()

    private fun update(vararg announced: String, animated: Boolean = true) =
        arrivals.update(announced.toSet(), placed = setOf("a", "b", "c"), animated)

    @Test
    fun `the map leaves a marker out until it has arrived, then both draw it for a moment`() {
        update("a")
        assertEquals(setOf("a") to setOf("a"), arrivals.shown to arrivals.hidden)
        arrivals.arrived("a")
        assertEquals(setOf("a") to emptySet<String>(), arrivals.shown to arrivals.hidden)
        arrivals.handedOver("a")
        assertEquals(emptySet<String>(), arrivals.shown)
    }

    @Test
    fun `a marker arrives once, however often the map is laid out meanwhile`() {
        update("a")
        update("a", "b")
        assertEquals(setOf("a", "b"), arrivals.hidden)
        arrivals.arrived("a")
        arrivals.handedOver("a")
        update("a", "b")
        assertEquals(setOf("b"), arrivals.shown)
    }

    @Test
    fun `a move shows it whole at once`() {
        update("a")
        arrivals.cutShort()
        assertEquals(emptySet<String>() to emptySet<String>(), arrivals.shown to arrivals.hidden)
        update("a")
        assertEquals(emptySet<String>(), arrivals.shown)
    }

    @Test
    fun `one that is in a cluster does not arrive`() {
        update("elsewhere")
        assertEquals(emptySet<String>(), arrivals.shown)
    }

    @Test
    fun `without animations it is simply there, and stays so when they come back`() {
        update("a", animated = false)
        assertEquals(emptySet<String>() to emptySet<String>(), arrivals.shown to arrivals.hidden)
        update("a")
        assertEquals(emptySet<String>(), arrivals.shown)
    }

    @Test
    fun `at most twenty arrive at once, the others are simply there`() {
        val many = (1..30).map { "$it" }.toSet()
        arrivals.update(many, many, animated = true)
        assertEquals(20, arrivals.shown.size)
        arrivals.shown.forEach(arrivals::arrived)
        arrivals.shown.forEach(arrivals::handedOver)
        arrivals.update(many, many, animated = true)
        assertEquals(emptySet<String>(), arrivals.shown)
    }
}
