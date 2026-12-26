package com.fernandocorreia.shield.core.model

import com.fernandocorreia.shield.core.model.CycloneForecast.Agency
import java.time.Instant
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class CycloneForecastTest {
    private fun track(points: String) = "forecast" to Json.decodeFromString<JsonArray>(points)

    private fun HazardEvent.points() = checkNotNull(cycloneForecast).points

    @Test
    fun `Franklin's track is its nine points in order`() {
        val forecast = checkNotNull(franklin().cycloneForecast)
        assertEquals(Agency.Nhc, forecast.agency)
        assertEquals("006", forecast.report)
        assertEquals(Instant.parse("2023-08-22T03:00:00Z"), forecast.issuedAt)
        assertEquals(listOf(0, 12, 24, 36, 48, 60, 72, 96, 120), forecast.points.map { it.hoursAhead })
        val start = Instant.parse("2023-08-22T00:00:00Z")
        assertEquals(
            CycloneForecast.Point(Agency.Nhc, 0, start, Coordinate(14.5, -70.2), 45.0, 55.0, "TS"),
            forecast.points.first(),
        )
        val last = forecast.points.last()
        assertEquals(Instant.parse("2023-08-27T00:00:00Z"), last.at)
        assertEquals(70.0, last.windKt)
        assertEquals("HU", last.stormType)
    }

    /** PTWC's tsunami forecasts also send `attrs.forecast`, and GDACS's cyclones have no track. */
    @Test
    fun `only an NHC or JMA storm has a track`() {
        assertNull(franklin().copy(type = HazardType.Tsunami).cycloneForecast)
        assertNull(franklin().let { it.copy(attrs = JsonObject(it.attrs - "stormId")) }.cycloneForecast)
        assertNull(franklin().with(track("[]")).cycloneForecast)
        assertNull(talim().copy(source = "gdacs").cycloneForecast)
        assertNull(talim().copy(type = HazardType.Wind).cycloneForecast)
    }

    @Test
    fun `one point is no track`() {
        val first = talim().attrs.getValue("forecast").jsonArray.first()
        assertNull(talim().with("forecast" to JsonArray(listOf(first))).cycloneForecast)
    }

    @Test
    fun `a point without a position is left out`() {
        val points =
            franklin()
                .with(
                    track(
                        """[{"tau": 24, "lon": -70.7, "lat": 16.3}, {"tau": 12, "windKt": 50},
                            {"tau": 0, "lon": -70.2, "lat": 14.5, "windKt": 45}]"""
                    )
                )
                .points()
        assertEquals(listOf(0, 24), points.map { it.hoursAhead })
        assertEquals(CycloneForecast.Point(Agency.Nhc, 24, null, Coordinate(16.3, -70.7), null, null, null), points[1])
    }

    @Test
    fun `an absurd hour is left out`() {
        val points =
            """[{"tau": 1e300, "lon": -70.7, "lat": 16.3}, {"tau": 0, "lon": -70.2, "lat": 14.5},
                {"tau": 1.5, "lon": 1, "lat": 1}, {"tau": 12, "lon": -70.5, "lat": 15.4}]"""
        assertEquals(listOf(0, 12), franklin().with(track(points)).points().map { it.hoursAhead })
    }

    @Test
    fun `a fractional time is kept`() {
        val points =
            """[{"tau": 0, "lon": -70.2, "lat": 14.5, "at": "2023-08-22T00:00:00.250Z"},
                {"tau": 12, "lon": -70.5, "lat": 15.4, "at": "soon"}]"""
        val read = franklin().with(track(points)).points()
        assertEquals(Instant.parse("2023-08-22T00:00:00.250Z"), read[0].at)
        assertNull(read[1].at)
    }

    /** `STS` is subtropical for NHC and severe tropical for JMA. */
    @Test
    fun `storm types read as their agency names them`() {
        val nhc =
            mapOf(
                "TD" to "tropical depression",
                "TS" to "tropical storm",
                "HU" to "hurricane",
                "MH" to "major hurricane",
                "STS" to "subtropical storm",
                "LO" to "remnant low",
                "PTC" to "post-tropical cyclone",
                "PC" to "potential tropical cyclone",
                "XX" to "XX",
            )
        val jma =
            mapOf(
                "TY" to "typhoon",
                "STS" to "severe tropical storm",
                "TS" to "tropical storm",
                "TD" to "tropical depression",
                "LOW" to "extratropical low",
                "Hurricane" to "hurricane",
                "HU" to "HU",
                "熱帯低気圧" to "tropical cyclone",
            )
        assertEquals(nhc, nhc.mapValues { Agency.Nhc.stormType(it.key) })
        assertEquals(jma, jma.mapValues { Agency.Jma.stormType(it.key) })
    }

    @Test
    fun `a typhoon's track is read`() {
        val forecast = checkNotNull(talim().cycloneForecast)
        assertEquals(Agency.Jma, forecast.agency)
        assertEquals(Instant.parse("2017-09-13T12:45:00Z"), forecast.issuedAt)
        val points = forecast.points
        assertEquals(listOf(0, 1, 3, 6, 9, 12, 15, 18, 21, 24, 48, 72, 96, 120), points.map { it.hoursAhead })
        assertEquals(listOf(1), points.filter { it.isEstimate }.map { it.hoursAhead })
        assertEquals("85 kt, typhoon, analysed position", points[0].summary)
        assertEquals("85 kt, typhoon, estimated position", points[1].summary)
        assertEquals("60 kt, severe tropical storm", points[12].summary)
        assertEquals("55 kt, extratropical low", points[13].summary)
    }

    @Test
    fun `the forecast says which report it is and how wind is measured`() {
        val typhoon = checkNotNull(talim().cycloneForecast)
        assertEquals("Report 55, issued 13 Sep, 12:45 UTC. Winds are 10-minute averages.", typhoon.caption())
        val storm = checkNotNull(franklin().cycloneForecast)
        assertEquals("Advisory 006, issued 22 Aug, 03:00 UTC", storm.caption())
        assertEquals("Issued 22 Aug, 03:00 UTC", storm.copy(report = null).caption())
        assertNull(storm.copy(report = null, issuedAt = null).caption())
    }

    @Test
    fun `an hour sent twice is listed once`() {
        val points =
            """[{"tau": 0, "lon": 125, "lat": 25}, {"tau": 0, "lon": 126, "lat": 26}, {"tau": 3, "lon": 127, "lat": 27}]"""
        assertEquals(listOf(125.0, 127.0), talim().with(track(points)).points().map { it.coordinate.longitude })
    }

    @Test
    fun `a point says its wind and type`() {
        val points = franklin().points()
        assertEquals("45 kt, tropical storm", points[0].summary)
        assertEquals("70 kt, hurricane", points[8].summary)
        assertEquals("45 kt, XX", points[0].copy(stormType = "XX").summary)
        assertNull(points[0].copy(windKt = null, stormType = null).summary)
    }
}
