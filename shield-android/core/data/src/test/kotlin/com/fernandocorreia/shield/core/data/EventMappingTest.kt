package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.ApiJson
import com.fernandocorreia.shield.core.api.model.EventListDto
import com.fernandocorreia.shield.core.api.model.ListSources200ResponseDto
import com.fernandocorreia.shield.core.model.EventCountry
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.GeoBox
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.Severity
import com.fernandocorreia.shield.core.model.SeverityShare
import com.fernandocorreia.shield.core.model.Source
import java.net.URI
import java.time.Instant
import java.util.UUID
import kotlin.time.Duration.Companion.seconds
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class EventMappingTest {
    private val events = fixture("events.json")
    private val clusters = fixture("events-clusters.json")
    private val sources = fixture("sources.json")

    private val log = mutableListOf<String>()

    private fun snapshot(json: String): MapSnapshot =
        ApiJson.tolerant.decodeFromString(EventListDto.serializer(), json).toSnapshot(log::add)

    private fun sources(json: String): List<Source> =
        ApiJson.tolerant.decodeFromString(ListSources200ResponseDto.serializer(), json).toSources(log::add)

    @Test
    fun `an event keeps what the source said`() {
        val quake = snapshot(events).events.first()
        assertEquals(UUID.fromString("6f1c2a7e-0000-4000-8000-000000000001"), quake.id)
        assertEquals("usgs", quake.source)
        assertEquals(HazardType.Earthquake, quake.type)
        assertEquals(EventKind.Observed, quake.kind)
        assertEquals(EventStatus.Active, quake.status)
        assertEquals(Severity.Severe, quake.severity)
        assertEquals("M 6.1 mww, PAGER yellow", quake.sourceSeverity)
        assertFalse(quake.severityProvisional)
        assertEquals("M 6.1 - 38 km W of Coquimbo, Chile", quake.title)
        assertEquals(-30.2, quake.centroid.latitude)
        assertEquals(-71.6, quake.centroid.longitude)
        assertEquals(listOf(EventCountry("CL", EventCountry.Relation.Nearby, 38.4)), quake.countries)
        assertEquals(Instant.parse("2026-11-16T13:26:00Z"), quake.observedAt)
        assertEquals(Instant.parse("2026-11-16T13:34:00.123456789Z"), quake.updatedAt)
        assertEquals(Instant.parse("2026-11-16T13:35:01.500Z"), quake.fetchedAt)
        assertEquals(URI("https://earthquake.usgs.gov/earthquakes/eventpage/us7000abcd"), quake.url)
        assertEquals(6.1, quake.earthquake?.magnitude)
        assertEquals(412, quake.earthquake?.feltReports)
        val nested = JsonArray(listOf(JsonPrimitive(1), JsonPrimitive("b"), JsonNull))
        assertEquals(JsonObject(mapOf("a" to nested)), quake.attrs["nested"])
    }

    @Test
    fun `an event keeps what is missing or provisional`() {
        val volcano = snapshot(events).events[1]
        assertTrue(volcano.severityProvisional)
        assertEquals("", volcano.sourceSeverity)
        assertEquals(listOf(EventCountry("IS", EventCountry.Relation.Within)), volcano.countries)
        assertNull(volcano.url)
        assertNull(volcano.startedAt)
        assertNull(volcano.endedAt)
        assertNull(volcano.summary)
    }

    @Test
    fun `an unknown type is another hazard`() {
        val list = snapshot(events.with("\"type\": \"volcano\"", "\"type\": \"landslide\""))
        assertEquals(listOf(HazardType.Earthquake, HazardType.Other), list.events.map { it.type })
    }

    @Test
    fun `an unknown kind, status or severity doesn't lose the event`() {
        val changed =
            clusters
                .with("\"kind\": \"observed\"", "\"kind\": \"rumour\"")
                .with("\"status\": \"active\"", "\"status\": \"paused\"")
                .with("\"severity\": \"severe\"", "\"severity\": \"apocalyptic\"")
        val event = snapshot(changed).events.single()
        assertEquals(EventKind.Observed, event.kind)
        assertEquals(EventStatus.Active, event.status)
        assertEquals(Severity.Minor, event.severity)
    }

    @Test
    fun `an event with a bad id is left out and the rest load`() {
        val list = snapshot(events.with("6F1C2A7E-0000-4000-8000-000000000001", "not an id"))
        assertEquals(listOf("Reykjanes"), list.events.map { it.title })
        assertEquals(listOf("Left out: event not an id"), log)
    }

    @Test
    fun `an unreadable link only loses the link`() {
        val list = snapshot(events.with("https://earthquake.usgs.gov/earthquakes", "https://[earthquake"))
        assertEquals(2, list.events.size)
        assertNull(list.events.first().url)
        assertEquals(emptyList<String>(), log)
    }

    /** The app opens these, and `intent:` could start any app on the phone. */
    @Test
    fun `only a web address is a link`() {
        for (address in listOf("javascript:alert(1)", "intent://x#Intent;end", "file:///sdcard/x", "/page", "https:")) {
            val list = snapshot(events.with("https://earthquake.usgs.gov/earthquakes/eventpage/us7000abcd", address))
            assertNull(list.events.first().url, address)
        }
        val list = snapshot(events.with("https://earthquake.usgs.gov/earth", "HTTP://earthquake.usgs.gov/earth"))
        assertEquals("earthquake.usgs.gov", list.events.first().url?.host)
    }

    /** "In" would be a guess, and the country's own list is built on it. */
    @Test
    fun `a country related in a way we don't know is left out`() {
        val list = snapshot(events.with("\"relation\": \"within\"", "\"relation\": \"upwind\""))
        assertEquals(listOf(listOf("CL"), emptyList()), list.events.map { event -> event.countries.map { it.iso2 } })
        assertEquals(listOf("Left out: country IS"), log)
    }

    @Test
    fun `a cluster keeps its counts`() {
        val list = snapshot(clusters)
        val cluster = list.clusters.single()
        assertEquals(77, cluster.count)
        assertEquals(Severity.Minor, cluster.maxSeverity)
        // An unknown type counts as another hazard.
        assertEquals(mapOf(HazardType.Wildfire to 76, HazardType.Other to 1), cluster.types)
        assertEquals(mapOf(Severity.Minor to 75, Severity.Moderate to 2), cluster.severities)
        assertEquals(
            listOf(SeverityShare(Severity.Moderate, 2.0 / 77), SeverityShare(Severity.Minor, 75.0 / 77)),
            cluster.severityShares,
        )
        assertEquals(GeoBox(113.4, -43.1, 153.6, -10.9), cluster.box)
        assertEquals(78, list.totalCount)
        assertFalse(list.truncated)
        assertEquals(Instant.parse("2026-11-16T14:19:58.500Z"), list.generatedAt)
    }

    @Test
    fun `two unknown types in a cluster are counted together`() {
        val list = snapshot(clusters.with("\"landslide\": 1", "\"landslide\": 1, \"sinkhole\": 2, \"other\": 3"))
        assertEquals(6, list.clusters.single().types[HazardType.Other])
    }

    /** It can't be drawn in a colour of its own, and any other colour would be a guess. */
    @Test
    fun `an unknown severity is left out of a cluster's split`() {
        val list = snapshot(clusters.with("\"severities\": {\"minor\": 75", "\"severities\": {\"apocalyptic\": 75"))
        assertEquals(mapOf(Severity.Moderate to 2), list.clusters.single().severities)
    }

    @Test
    fun `a cluster without four numbers for its box is dropped`() {
        val list = snapshot(clusters.with("[113.4, -43.1, 153.6, -10.9]", "[113.4, -43.1]"))
        assertEquals(emptyList<Any>(), list.clusters)
        assertEquals(1, list.events.size)
        assertEquals(listOf("Left out: cluster of 77"), log)
    }

    @Test
    fun `a source keeps its terms, its rhythm and its last check`() {
        val (usgs, ucdp, flights) = sources(sources)
        assertEquals("usgs", usgs.id)
        assertEquals("USGS Earthquake Hazards Program", usgs.name)
        assertEquals("Public domain", usgs.license)
        assertEquals("U.S. Geological Survey", usgs.attribution)
        assertEquals(60.seconds, usgs.pollInterval)
        assertEquals(Instant.parse("2026-11-16T13:35:00.987654321Z"), usgs.lastSuccessAt)
        assertEquals(false, usgs.stale)
        assertTrue(usgs.enabled)
        assertEquals("Earthquakes worldwide", usgs.coverage)
        assertNull(usgs.termsUrl)
        assertEquals(URI("https://ucdp.uu.se/downloads/"), ucdp.termsUrl)
        assertEquals("monthly release", ucdp.cadence)
        assertEquals(listOf(false, false, true), listOf(usgs, ucdp, flights).map { it.onDemand })
    }

    @Test
    fun `a source with a bad address is left out, one with a bad terms link stays`() {
        val list =
            sources(
                sources
                    .with("\"url\": \"https://earthquake.usgs.gov/\"", "\"url\": \"https://[usgs\"")
                    .with("https://ucdp.uu.se/downloads/", "https://[ucdp")
            )
        assertEquals(listOf("ucdp", "adsblol"), list.map { it.id })
        assertNull(list.first().termsUrl)
        assertEquals(listOf("Left out: source usgs"), log)
    }
}
