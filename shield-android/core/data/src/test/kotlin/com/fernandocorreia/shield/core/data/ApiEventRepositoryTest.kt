package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.EventQuery
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.MapSnapshot
import com.fernandocorreia.shield.core.model.MapViewport
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.Severity
import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

class ApiEventRepositoryTest {
    private val server = MockWebServer()

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    private fun load(query: EventQuery, body: String = fixture("events.json")): MapSnapshot {
        server.enqueue(json(body))
        val outcome = runBlocking { repository(server).snapshot(query, MapViewport.World) }
        return (outcome as Outcome.Ok).value
    }

    /** Everything the server was asked for, but the viewport, which is the same in every test. */
    private fun asked(query: EventQuery): Map<String, String?> {
        load(query)
        val url = server.takeRequest().url
        assertEquals("/v1/events", url.encodedPath)
        val all = url.queryParameterNames.associateWith { url.queryParameter(it) }
        assertEquals("-180.0000,-85.0511,180.0000,85.0511", all["bbox"])
        assertEquals("1", all["zoom"])
        return all - setOf("bbox", "zoom")
    }

    @Test
    fun `the query is sent as filters`() =
        assertEquals(
            mapOf(
                "severity" to "extreme,severe",
                "kind" to "forecast,observed,warning",
                "country" to "PT",
            ),
            asked(EventQuery(minimumSeverity = Severity.Severe, country = "PT")),
        )

    /**
     * Conflicts and ash come only when they are named (ADR 27, 38), no severity means every one, and an active event
     * matches any window (ADR 36). A time that moves every second would make every poll an address no cache can answer.
     */
    @Test
    fun `what the server does by itself is not sent`() =
        assertEquals(mapOf("kind" to "forecast,observed,warning"), asked(EventQuery()))

    @Test
    fun `resolved events are asked for beside the active ones, in the window`() {
        val asked = asked(EventQuery(includeResolved = true))
        assertEquals("active,resolved", asked["status"])
        assertEquals("2026-11-15T14:20:00Z", asked["since"])
    }

    @Test
    fun `a layer names its type and takes any age`() {
        assertEquals(mapOf("type" to "conflict", "kind" to "observed"), asked(EventQuery.Conflicts))
        assertEquals(mapOf("type" to "volcanic_ash", "kind" to "warning"), asked(EventQuery.VolcanicAsh))
    }

    @Test
    fun `events are matched again on the phone`() {
        assertEquals(2, load(EventQuery()).events.size)
        assertEquals(1, load(EventQuery(minimumSeverity = Severity.Severe)).events.size)
    }

    @Test
    fun `sources load`() = runBlocking {
        server.enqueue(json(fixture("sources.json")))
        val sources = (repository(server).sources() as Outcome.Ok).value
        assertEquals(listOf("usgs", "ucdp", "adsblol"), sources.map { it.id })
        assertEquals("/v1/sources", server.takeRequest().url.encodedPath)
    }

    /** The server can send thousands of changes at once, and the map draws on the thread that asks for them. */
    @Test
    fun `answers are read away from the thread that asks`() = runBlocking {
        var given = 0
        val work =
            object : CoroutineDispatcher() {
                override fun dispatch(context: CoroutineContext, block: Runnable) {
                    given++
                    Dispatchers.Default.dispatch(context, block)
                }
            }
        val repository = repository(server, work)

        suspend fun assertGivesWorkAway(answer: MockResponse, ask: suspend () -> Unit) {
            val before = given
            server.enqueue(answer)
            ask()
            assertTrue(given > before)
        }
        assertGivesWorkAway(json(fixture("events.json"))) { repository.snapshot(EventQuery(), MapViewport.World) }
        assertGivesWorkAway(json(fixture("sources.json"))) { repository.sources() }
        val stream = json("id: 1\n\n").newBuilder().setHeader("Content-Type", "text/event-stream").build()
        assertGivesWorkAway(stream) { repository.changes(null).collect() }
    }

    @Test
    fun `a failure is told, not thrown`() = runBlocking {
        val busy = Outcome.Failed(LoadFailure.Unreachable("Evenwatch’s server is busy. Try again shortly."))
        repeat(2) { server.enqueue(MockResponse.Builder().code(503).build()) }
        assertEquals(busy, repository(server).snapshot(EventQuery(), MapViewport.World))
        assertEquals(busy, repository(server).sources())
    }
}
