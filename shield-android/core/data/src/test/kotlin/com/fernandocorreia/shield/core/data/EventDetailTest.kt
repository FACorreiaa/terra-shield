package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.Coordinate
import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.EventGeometry
import com.fernandocorreia.shield.core.model.EventKind
import com.fernandocorreia.shield.core.model.EventStatus
import com.fernandocorreia.shield.core.model.HazardType
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.RelatedEvent
import com.fernandocorreia.shield.core.model.cycloneForecast
import com.fernandocorreia.shield.core.model.severityRating
import java.time.Instant
import java.util.UUID
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/** From EventDetailTests.swift. */
class EventDetailTest {
    private val server = MockWebServer()
    private val log = mutableListOf<String>()
    private val cyclone = fixture("event-detail-cyclone.json")
    private val xavier = fixture("event-detail-revisions.json")

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    private fun ask(response: MockResponse, id: UUID = UUID.randomUUID()): Outcome<EventDetail?> {
        server.enqueue(response)
        return runBlocking { repository(server, log = log::add).detail(id) }
    }

    private fun detail(body: String): EventDetail = checkNotNull((ask(json(body)) as Outcome.Ok).value)

    private fun String.changed(vararg fields: Pair<String, JsonElement>): String =
        JsonObject(Json.parseToJsonElement(this).jsonObject + fields).toString()

    private fun geometry(json: String): EventGeometry =
        detail(cyclone.changed("geometry" to Json.parseToJsonElement(json))).geometry

    private fun at(longitude: Double, latitude: Double) = Coordinate(latitude, longitude)

    @Test
    fun `the event is asked for by its id`() {
        val id = UUID.fromString("A230E8B1-0BD8-44B5-94D1-A55A9450EFE1")
        ask(json(cyclone), id)
        assertEquals("/v1/events/a230e8b1-0bd8-44b5-94d1-a55a9450efe1", server.takeRequest().url.encodedPath)
    }

    @Test
    fun `a polygon is read`() {
        val detail = detail(cyclone)
        assertEquals("Tropical cyclone AKVAN-26", detail.event.title)
        val ring = (detail.geometry as EventGeometry.Polygons).polygons.single().single()
        assertEquals(7, ring.size)
        assertEquals(ring.first(), ring.last())
        assertTrue(detail.geometry.hasShape)
        assertEquals(emptyList<String>(), log)
    }

    @Test
    fun `polygons with holes and lines are read`() {
        val multi =
            geometry(
                """{"type":"MultiPolygon","coordinates":[[[[0,0],[4,0],[4,4],[0,0]],[[1,1],[2,1],[2,2],[1,1]]],
                    [[[10,10],[11,10],[11,11],[10,10]]]]}"""
            )
        val polygons = (multi as EventGeometry.Polygons).polygons
        assertEquals(listOf(2, 1), polygons.map { it.size })
        assertEquals(at(1.0, 1.0), polygons[0][1][0])
        assertEquals(
            EventGeometry.Lines(listOf(listOf(at(120.5, 14.1), at(121.0, 15.25)))),
            geometry("""{"type":"LineString","coordinates":[[120.5,14.1],[121,15.25]]}"""),
        )
        assertEquals(
            EventGeometry.Lines(listOf(listOf(at(1.0, 2.0), at(3.0, 4.0)))),
            geometry("""{"type":"MultiLineString","coordinates":[[[1,2],[3,4,500]]]}"""),
        )
    }

    /** Never a half-drawn shape. */
    @Test
    fun `a shape that can't be read is a point at the centre`() {
        val point = EventGeometry.Point(detail(cyclone).event.centroid)
        assertFalse(point.hasShape)
        val shapes =
            listOf(
                """{"type":"Polygon","coordinates":[[[1,2],["x",3],[1,2]]]}""",
                """{"type":"Polygon","coordinates":[[["1","2"],["2","3"],["1","2"]]]}""",
                """{"type":"Polygon","coordinates":[]}""",
                """{"type":"LineString","coordinates":[[1,2]]}""",
                """{"type":"LineString","coordinates":[[1],[2]]}""",
                """{"type":"Point","coordinates":null}""",
                """{"type":"MultiPoint","coordinates":[[1,2],[3,4]]}""",
                """{"type":"Sphere","coordinates":[1,2]}""",
            )
        for (shape in shapes) assertEquals(point, geometry(shape), shape)
    }

    @Test
    fun `a storm across the antimeridian has both parts of its cone`() {
        val detail = detail(fixture("event-detail-dora.json"))
        val rings = (detail.geometry as EventGeometry.Polygons).polygons.map { it.single() }
        assertEquals(listOf(180.0, -180.0), listOf(rings[0].maxOf { it.longitude }, rings[1].minOf { it.longitude }))
        assertTrue(detail.geometry.frame(detail.event.centroid).crossesAntimeridian)
        assertEquals("nhc", detail.source?.id)
        assertEquals("040", detail.event.cycloneForecast?.report)
    }

    @Test
    fun `an event the server doesn't have is null`() {
        val body = """{"error":true,"code":"not_found","reason":"no such event"}"""
        assertEquals(Outcome.Ok(null), ask(json(body).newBuilder().code(404).build()))
    }

    @Test
    fun `trouble at the server is a failure`() =
        assertTrue(ask(MockResponse.Builder().code(500).build()) is Outcome.Failed)

    @Test
    fun `the source and the revisions are read, newest first as sent`() {
        val detail = detail(xavier)
        assertEquals("gdacs", detail.source?.id)
        assertEquals("CC BY 4.0 (European Union)", detail.source?.license)
        assertEquals(3, detail.revisions.size)
        val (newest, second) = detail.timeline
        assertEquals("Severity Minor → Severe", newest.words)
        assertEquals(Instant.parse("2026-11-19T12:04:16.832124Z"), newest.at)
        assertTrue(second.words.endsWith("· area updated"))
        assertEquals("Rated by wind speed · 241 km/h", detail.event.severityRating)
    }

    /** Other sources' reports (ADR 41). */
    @Test
    fun `the related reports are read, but for one without an id`() {
        val related = Json.parseToJsonElement(xavier).jsonObject.getValue("related").jsonArray
        val broken = JsonObject(related.first().jsonObject + ("id" to Json.parseToJsonElement("\"not-an-id\"")))
        val detail = detail(xavier.changed("related" to JsonArray(listOf(broken) + related)))
        val xavierByNhc =
            RelatedEvent(
                id = UUID.fromString("7a2d1f5e-8a54-4a0e-9b5e-2f0c3c7c1a12"),
                source = "nhc",
                type = HazardType.TropicalCyclone,
                kind = EventKind.Forecast,
                status = EventStatus.Active,
                title = "Xavier",
            )
        assertEquals(listOf(xavierByNhc), detail.related)
        assertEquals("Forecast · Active", detail.related.single().words)
        assertEquals(listOf("Left out: related event not-an-id"), log)
    }

    @Test
    fun `an unreadable source or revision doesn't cost the detail`() {
        val source = Json.parseToJsonElement(xavier).jsonObject.getValue("sourceInfo").jsonObject
        val revisions = """[{"at": "2026-11-19T12:04:16Z", "changes": {"population": {"from": 1, "to": 2}}}]"""
        val detail =
            detail(
                xavier.changed(
                    "sourceInfo" to JsonObject(source + ("url" to Json.parseToJsonElement("\"\""))),
                    "revisions" to Json.parseToJsonElement(revisions),
                )
            )
        assertNull(detail.source)
        assertEquals(emptyList<Any>(), detail.revisions)
        assertEquals(listOf("Left out: source gdacs", "Left out: revision 2026-11-19T12:04:16Z"), log)
    }
}
