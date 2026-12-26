package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.model.CursorRefused
import com.fernandocorreia.shield.core.model.StreamOutput
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import mockwebserver3.MockResponse
import mockwebserver3.MockResponseBody
import mockwebserver3.MockWebServer
import mockwebserver3.SocketEffect
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.asResponseBody
import okhttp3.sse.EventSource
import okhttp3.sse.EventSourceListener
import okhttp3.sse.EventSources
import okio.Buffer
import okio.BufferedSink
import okio.ForwardingSource
import okio.buffer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNotSame
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertSame
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows

class EventStreamTest {
    private val server = MockWebServer()
    private val client = OkHttpClient()

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    private fun stream(readTimeout: Duration = 5.seconds, client: OkHttpClient = this.client) =
        EventStream(
            client.newBuilder().readTimeout(readTimeout.toJavaDuration()).build(),
            server.url("/").toString(),
        )

    private fun answer(body: String) =
        MockResponse.Builder().addHeader("Content-Type", "text/event-stream").body(body).build()

    /** A body with no length, written as the test says; the connection closes when [write] returns. */
    private fun answer(write: (BufferedSink) -> Unit) =
        MockResponse.Builder()
            .addHeader("Content-Type", "text/event-stream")
            .body(
                object : MockResponseBody {
                    override val contentLength = -1L

                    override fun writeTo(sink: BufferedSink) = write(sink)
                }
            )
            .onResponseEnd(SocketEffect.ShutdownConnection)
            .build()

    @Test
    fun `the cursor is sent`() = runBlocking {
        server.enqueue(answer("id: 100\n\n"))
        assertEquals(listOf(StreamOutput.Cursor("100")), stream().open("99").toList())
        val request = server.takeRequest()
        assertEquals("/v1/stream", request.url.encodedPath)
        assertEquals("99", request.headers["Last-Event-ID"])
        assertEquals("text/event-stream", request.headers["Accept"])
        assertEquals("no-cache", request.headers["Cache-Control"])
    }

    @Test
    fun `no cursor, no header`() = runBlocking {
        server.enqueue(answer("id: 100\n\n"))
        stream().open(null).toList()
        assertNull(server.takeRequest().headers["Last-Event-ID"])
    }

    @Test
    fun `429 carries Retry-After`() {
        server.enqueue(MockResponse.Builder().code(429).addHeader("Retry-After", "7").build())
        val refused = assertThrows<StreamUnavailable> { runBlocking { stream().open(null).toList() } }
        assertEquals(429, refused.status)
        assertEquals(7.seconds, refused.retryAfter)
    }

    @Test
    fun `any other status fails`() {
        server.enqueue(MockResponse.Builder().code(500).build())
        val failure = assertThrows<IOException> { runBlocking { stream().open(null).toList() } }
        assertTrue(failure !is StreamUnavailable)
    }

    @Test
    fun `an unexpected error ends the stream like any other break`() {
        server.enqueue(answer("id: 1\n\n"))
        val broken =
            client
                .newBuilder()
                .addInterceptor { chain ->
                    val response = chain.proceed(chain.request())
                    val source =
                        object : ForwardingSource(response.body.source()) {
                            override fun read(sink: Buffer, byteCount: Long): Long = error("broken")
                        }
                    response.newBuilder().body(source.buffer().asResponseBody(response.body.contentType())).build()
                }
                .build()
        val stream = stream(client = broken)
        val failure =
            assertThrows<IOException> {
                runBlocking { withTimeout(3.seconds) { stream.open(null).toList() } }
            }
        assertEquals("broken", generateSequence<Throwable>(failure) { it.cause }.last().message)
    }

    @Test
    fun `silence ends the stream`() {
        val done = CountDownLatch(1)
        server.enqueue(
            answer { sink ->
                sink.writeUtf8("id: 1\n\n").flush()
                done.await(5, TimeUnit.SECONDS)
            }
        )
        val received = mutableListOf<StreamOutput>()
        assertThrows<IOException> {
            runBlocking { withTimeout(3.seconds) { stream(200.milliseconds).open(null).toList(received) } }
        }
        assertEquals(listOf(StreamOutput.Cursor("1")), received)
        done.countDown()
    }

    @Test
    fun `heartbeats keep it open`() = runBlocking {
        server.enqueue(
            answer { sink ->
                repeat(10) {
                    Thread.sleep(100)
                    sink.writeUtf8("id: 1\n\n").flush()
                }
            }
        )
        assertEquals(List(10) { StreamOutput.Cursor("1") }, stream(200.milliseconds).open(null).toList())
    }

    @Test
    fun `cancelling closes the connection`() = runBlocking {
        val done = CountDownLatch(1)
        server.enqueue(
            answer { sink ->
                sink.writeUtf8("id: 1\n\n").flush()
                done.await(5, TimeUnit.SECONDS)
            }
        )
        val connected = CompletableDeferred<Unit>()
        val collector = launch(Dispatchers.Default) { stream().open(null).collect { connected.complete(Unit) } }
        connected.await()
        assertEquals(1, client.dispatcher.runningCallsCount())
        withTimeout(1.seconds) {
            collector.cancelAndJoin()
            while (client.dispatcher.runningCallsCount() > 0) delay(10)
        }
        done.countDown()
    }

    /** Why [EventStreamDecoder] exists. If this fails, OkHttp may have learned to report the heartbeat. */
    @Test
    fun `okhttp sse misses the heartbeat`() {
        server.enqueue(answer("id: 42\n\n"))
        val calls = mutableListOf<String>()
        val closed = CountDownLatch(1)
        val listener =
            object : EventSourceListener() {
                override fun onEvent(eventSource: EventSource, id: String?, type: String?, data: String) {
                    calls += "event $id"
                }

                override fun onClosed(eventSource: EventSource) = closed.countDown()

                override fun onFailure(eventSource: EventSource, t: Throwable?, response: Response?) {
                    calls += "failure $t"
                    closed.countDown()
                }
            }
        EventSources.createFactory(client).newEventSource(Request.Builder().url(server.url("/")).build(), listener)
        assertTrue(closed.await(5, TimeUnit.SECONDS))
        assertEquals(emptyList<String>(), calls)
    }

    @Test
    fun `a cursor the server doesn't know is told apart`() {
        server.enqueue(MockResponse.Builder().code(400).build())
        assertThrows<CursorRefused> { runBlocking { stream().open("old").toList() } }
    }

    /** Without a cursor there is none to drop, and connecting again at once would never end. */
    @Test
    fun `a refusal without a cursor is a break like any other`() {
        server.enqueue(MockResponse.Builder().code(400).build())
        val failure = assertThrows<IOException> { runBlocking { stream().open(null).toList() } }
        assertTrue(failure !is CursorRefused)
    }

    /** A hotel's login page answers 200 for our server. Reading it as a stream would say that we are live. */
    @Test
    fun `a page is not a stream`() {
        val received = mutableListOf<StreamOutput>()
        server.enqueue(answer("id: 1\n\n").newBuilder().setHeader("Content-Type", "text/html").build())
        assertThrows<IOException> { runBlocking { stream().open(null).toList(received) } }
        assertEquals(emptyList<StreamOutput>(), received)
    }

    @Test
    fun `a stream may name its characters`() = runBlocking {
        val body = answer("id: 1\n\n").newBuilder().setHeader("Content-Type", "text/event-stream; charset=utf-8")
        server.enqueue(body.build())
        assertEquals(listOf<StreamOutput>(StreamOutput.Cursor("1")), stream().open(null).toList())
    }

    @Test
    fun `a line that never ends breaks the stream`() {
        server.enqueue(answer("data: " + "x".repeat(1024 * 1024) + "\n\n"))
        assertThrows<IOException> { runBlocking { stream().open(null).toList() } }
    }

    /** OkHttp allows five calls to one server at a time, and a stream would hold one of them for ever. */
    @Test
    fun `the stream doesn't take a place from the other calls`() {
        val streaming = streamingClient(client)
        assertNotSame(client.dispatcher, streaming.dispatcher)
        assertSame(client.connectionPool, streaming.connectionPool)
    }
}
