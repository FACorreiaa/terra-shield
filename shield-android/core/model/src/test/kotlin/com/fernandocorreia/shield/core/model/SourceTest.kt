package com.fernandocorreia.shield.core.model

import java.net.URI
import java.time.Instant
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class SourceTest {
    private val now = Instant.ofEpochSecond(1_795_110_000) // 2026-11-19 17:40 UTC

    private fun source(
        success: Duration?,
        error: Duration? = null,
        poll: Int = 600,
        stale: Boolean? = false,
        cadence: String? = null,
    ) =
        Source(
            id = "eonet",
            name = "NASA EONET",
            url = URI("https://eonet.gsfc.nasa.gov/"),
            license = "Public domain (NASA)",
            attribution = "NASA EONET",
            pollIntervalSeconds = poll,
            lastSuccessAt = success?.let { now - it },
            lastErrorAt = error?.let { now - it },
            stale = stale,
            cadence = cadence,
        )

    /** meteoalarm.org/en/live/page/terms-and-conditions, section 5, read 2026-12-23. */
    @Test
    fun `MeteoAlarm's disclaimer is word for word`() {
        assertNull(source(success = 2.minutes).requiredNotice)
        assertEquals(
            "Time delays between this website and the www.meteoalarm.org website are possible. For the most " +
                "up-to-date awareness information as published by the participating National Meteorological and " +
                "Hydrological Services, please refer to www.meteoalarm.org.",
            source(success = 2.minutes).copy(id = "meteoalarm").requiredNotice,
        )
    }

    @Test
    fun `an older error does not matter`() {
        val source = source(success = 2.minutes, error = 40.minutes)
        assertEquals(SourceHealth.Ok, source.health(now))
        assertEquals("Checked 2 min ago · 17:38 UTC", source.statusLine(now))
    }

    @Test
    fun `a failed last check is a warning`() {
        val source = source(success = 1.hours, error = 3.minutes)
        assertEquals(SourceHealth.Failing, source.health(now))
        assertEquals("Last check failed 3 min ago · last good check 1 h ago", source.statusLine(now))
    }

    @Test
    fun `a source that never answered says so`() {
        val source = source(success = null, error = 3.minutes, stale = null)
        assertEquals(SourceHealth.Stale, source.health(now))
        assertEquals("Last check failed 3 min ago · no good check yet", source.statusLine(now))
        assertEquals("No good check yet", source(success = null, stale = null).statusLine(now))
    }

    @Test
    fun `the server's verdict wins`() {
        val source = source(success = 19.hours, stale = true)
        assertEquals(SourceHealth.Stale, source.health(now))
        assertEquals("Stale · last good check 19 h ago · 22:40 UTC", source.statusLine(now))
        assertTrue(source(success = Duration.ZERO, stale = true).isStale(now))
    }

    @Test
    fun `without a verdict three missed polls are stale`() {
        assertFalse(source(success = 29.minutes, stale = null).isStale(now))
        assertTrue(source(success = 31.minutes, stale = null).isStale(now))
    }

    @Test
    fun `the interval is our poll, not the data's age`() {
        fun interval(poll: Int, cadence: String? = null) =
            source(success = Duration.ZERO, poll = poll, cadence = cadence).interval
        assertEquals("Checked every 1 min", interval(60))
        assertEquals("Checked every 5 min", interval(300))
        assertEquals("Checked every 6 h", interval(21_600))
        assertEquals("Checked every 30 s", interval(30))
        assertEquals("Monthly release · checked every 6 h", interval(21_600, "monthly release"))
    }

    /** adsb.lol: no schedule, never stale; 60 s is its fastest refresh. */
    @Test
    fun `an on-demand source is fetched while someone watches`() {
        val source =
            source(success = null, poll = 60, stale = null, cadence = "positions every few seconds")
                .copy(onDemand = true)
        assertEquals(
            "Fetched only while the flights layer is shown, at most once a minute",
            source.interval,
        )
        assertEquals("Not fetched yet", source.statusLine(now))
        assertEquals(SourceHealth.Ok, source.health(now))
        assertEquals(
            "Fetched 5 min ago · 17:35 UTC",
            source.copy(lastSuccessAt = now - 5.minutes).statusLine(now),
        )
    }

    @Test
    fun `only active sources are listed`() {
        val on = source(success = Duration.ZERO)
        assertEquals(listOf(on), Source.listed(listOf(on, on.copy(enabled = false))))
    }
}
