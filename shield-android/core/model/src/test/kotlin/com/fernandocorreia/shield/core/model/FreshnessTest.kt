package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.time.ZoneId
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.CsvSource

/** The local zones are half an hour off, so a test that ran in UTC can't pass by accident. */
class FreshnessTest {
    private val kolkata = TimeStyle.local(ZoneId.of("Asia/Kolkata")) // UTC+5:30
    private val stJohns = TimeStyle.local(ZoneId.of("America/St_Johns")) // UTC-3:30 in December

    @ParameterizedTest
    @CsvSource("5, now", "45, 45 s ago", "720, 12 min ago", "10800, 3 h ago", "172800, 2 d ago", "-600, in 10 min")
    fun `ages read in one unit`(seconds: Int, expected: String) =
        assertEquals(expected, Freshness.relative(NOW - seconds.seconds, NOW))

    @Test
    fun `stale after three poll intervals`() {
        assertFalse(Freshness.isStale(NOW - 179.seconds, 60.seconds, NOW))
        assertTrue(Freshness.isStale(NOW - 181.seconds, 60.seconds, NOW))
    }

    @Test
    fun `local times have no suffix and UTC keeps it`() {
        val at = Instant.parse("2026-12-01T09:32:00Z")
        assertEquals("08:00 UTC", Freshness.clock(NOW))
        assertEquals("15:02", Freshness.clock(at, kolkata))
        assertEquals("09:32 UTC", Freshness.clock(at, TimeStyle.Utc))
        assertEquals("12 min ago · 15:02", Freshness.label(at, at + 12.minutes, kolkata))
        assertEquals("12 min ago · 09:32 UTC", Freshness.label(at, at + 12.minutes, TimeStyle.Utc))
    }

    /** Near midnight the local day differs from UTC's: the day goes with the clock it sits beside. */
    @Test
    fun `the day is the clock's day`() {
        val late = Instant.parse("2026-12-01T20:00:00Z") // 01:30 on 2 Dec in Kolkata
        assertEquals("2 Dec, 01:30", Freshness.dayAndClock(late, kolkata))
        assertEquals("1 Dec, 20:00 UTC", Freshness.dayAndClock(late, TimeStyle.Utc))
        val early = Instant.parse("2026-12-02T01:00:00Z") // 21:30 on 1 Dec in St John's
        assertEquals("1 Dec, 21:30", Freshness.dayAndClock(early, stJohns))
        assertEquals("3 d ago · 1 Dec, 21:30", Freshness.stamp(early, early + 3.days, stJohns))
        assertEquals("12 min ago · 21:30", Freshness.stamp(early, early + 12.minutes, stJohns))
    }

    @Test
    fun `a date without a time stays in UTC`() {
        assertEquals("1 Dec", Freshness.utcDay(Instant.parse("2026-12-01T20:00:00Z")))
        assertEquals("10 Sep", Freshness.utcDay(Instant.parse("2026-09-10T00:00:00Z")))
    }

    @Test
    fun `the stored choice is local unless UTC`() {
        assertEquals(TimeStyle.Utc, ClockZone.fromStored("utc").style)
        assertFalse(ClockZone.fromStored(null).style.showsUtc)
        assertFalse(ClockZone.fromStored("mars").style.showsUtc)
        assertEquals(listOf("Local time", "UTC"), ClockZone.entries.map { it.label })
    }
}
