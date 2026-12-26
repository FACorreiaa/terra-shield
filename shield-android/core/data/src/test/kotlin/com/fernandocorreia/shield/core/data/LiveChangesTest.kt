package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockResponseBody
import mockwebserver3.MockWebServer
import mockwebserver3.SocketEffect
import okio.BufferedSink
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows

/** A real `event.updated` from the local API's stream, 2026-11-19. */
private const val WILDFIRE =
    """{"id":"504bcc3b-8763-4c81-978f-3a5eebb205f9","source":"gdacs","type":"wildfire","kind":"observed","status":"active","severity":"minor","sourceSeverity":"Green alert, Green impact for forestfire in 5968 ha","title":"Wildfire in Sudan","summary":"On 08/11/2026, a forest fire started in Sudan,  until 15/11/2026.","centroid":{"latitude":12.543688111955925,"longitude":34.93195338230705},"countries":[{"iso2":"SD","relation":"within"}],"startedAt":"2026-11-08T00:00:00Z","observedAt":"2026-11-17T00:00:00Z","updatedAt":"2026-11-18T16:50:16Z","fetchedAt":"2026-11-18T19:15:37.445921Z","url":"https://www.gdacs.org/report.aspx?eventtype=WF\u0026eventid=1033867","attrs":{"alertLevel":"Green","alertScore":1,"countries":["Sudan"],"point":[34.93195338230705,12.543688111955925],"severityValue":5968}}"""

private const val ID = "0b5f4a9e-2a0c-4c47-9a39-3b1f2b8a1c11"

class LiveChangesTest {
    private val server = MockWebServer()
    private val log = mutableListOf<String>()

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    /** Fails when nothing was asked, where MockWebServer's own `takeRequest()` waits for ever. */
    private fun request() = checkNotNull(server.takeRequest(5, TimeUnit.SECONDS)) { "no request" }

    private fun stream(body: String) =
        MockResponse.Builder().addHeader("Content-Type", "text/event-stream").body(body).build()

    /** A connection that breaks after [body]. */
    private fun cutStream(body: String) =
        MockResponse.Builder()
            .addHeader("Content-Type", "text/event-stream")
            .body(
                object : MockResponseBody {
                    override val contentLength = body.length + 100L

                    override fun writeTo(sink: BufferedSink) {
                        sink.writeUtf8(body)
                    }
                }
            )
            .onResponseEnd(SocketEffect.ShutdownConnection)
            .build()

    private fun updates(body: String, cursor: String? = null): List<LiveUpdate> {
        server.enqueue(stream(body))
        return runBlocking { repository(server, log = log::add).changes(cursor).toList() }
    }

    private fun change(event: String, data: String): LiveChange? =
        updates("id: 7\nevent: $event\ndata: $data\n\n").single().also { assertEquals("7", it.cursor) }.change

    private fun assertWildfire(event: HazardEvent) {
        assertEquals(UUID.fromString("504bcc3b-8763-4c81-978f-3a5eebb205f9"), event.id)
        assertEquals("Wildfire in Sudan", event.title)
        assertEquals("gdacs", event.source)
    }

    @Test
    fun `an updated or resolved event is put in place`() {
        assertWildfire((change("event.updated", WILDFIRE) as LiveChange.Upsert).event)
        assertWildfire((change("event.resolved", WILDFIRE) as LiveChange.Upsert).event)
    }

    /** Only this one is news; the map fades it in. */
    @Test
    fun `a new event is told apart`() = assertWildfire((change("event.created", WILDFIRE) as LiveChange.Created).event)

    @Test
    fun `the other names have their changes`() {
        assertEquals(LiveChange.Removed(UUID.fromString(ID)), change("event.removed", """{"id":"$ID"}"""))
        assertEquals(LiveChange.Reset, change("reset", "{}"))
        assertEquals(LiveChange.Ready, change("ready", "{}"))
    }

    /** The map's own polling picks up what the stream couldn't say. */
    @Test
    fun `what can't be read is skipped and the cursor still moves`() {
        assertNull(change("some.future.thing", "{}"))
        assertNull(change("event.updated", "{}"))
        assertNull(change("event.updated", "not JSON"))
        assertNull(change("event.updated", WILDFIRE.with("2026-11-17T00:00:00Z", "yesterday")))
        assertNull(change("event.updated", WILDFIRE.with("504bcc3b-8763-4c81-978f-3a5eebb205f9", "no id")))
        assertNull(change("event.removed", """{"id":"no id"}"""))
        assertNull(change("event.removed", "{}"))
        // Never what was in it, and nothing at all for a name that a later server may send.
        val message = "Left out: event.updated at 7"
        val withoutId = "Left out: event no id"
        val removed = "Left out: event.removed at 7"
        assertEquals(listOf(message, message, message, withoutId, removed, removed), log)
    }

    @Test
    fun `a heartbeat only moves the cursor`() =
        assertEquals(
            listOf(LiveUpdate(null, "108"), LiveUpdate(null, "108")),
            updates("retry: 5000\n\nid: 108\n\nid: 108\n\n", cursor = "100"),
        )

    @Test
    fun `the first connection sends no cursor`() {
        updates("id: 1\nevent: ready\ndata: {}\n\n")
        val request = request()
        assertEquals("/v1/stream", request.url.encodedPath)
        assertNull(request.headers["Last-Event-ID"])
    }

    @Test
    fun `a refusal says when to try again`() {
        for (status in listOf(429, 503)) {
            server.enqueue(MockResponse.Builder().code(status).addHeader("Retry-After", "3").build())
            val refused = assertThrows<StreamUnavailable> { runBlocking { repository(server).changes(null).toList() } }
            assertEquals(status, refused.status)
            assertEquals(3.seconds, refused.retryAfter)
        }
    }

    @Test
    fun `a change cut in the middle comes again on the next connection`() {
        val removed = "event: event.removed\ndata: {\"id\":\"$ID\"}\n\n"
        server.enqueue(cutStream("id: 42\n\nid: 43\nevent: event.removed\ndata: {\"id\":"))
        val received = mutableListOf<LiveUpdate>()
        assertThrows<IOException> { runBlocking { repository(server).changes("41").toList(received) } }
        assertEquals(listOf(LiveUpdate(null, "42")), received)

        val resumed = updates("id: 43\n$removed", cursor = received.last().cursor)
        assertEquals(listOf(LiveUpdate(LiveChange.Removed(UUID.fromString(ID)), "43")), resumed)
        assertEquals(listOf("41", "42"), List(2) { request().headers["Last-Event-ID"] })
    }
}
