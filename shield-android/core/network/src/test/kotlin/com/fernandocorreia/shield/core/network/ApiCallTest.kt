package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.Outcome
import java.io.File
import java.io.IOException
import java.net.ConnectException
import java.net.UnknownHostException
import javax.net.ssl.SSLHandshakeException
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.SocketEffect
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import org.junit.jupiter.api.io.TempDir
import retrofit2.create

class ApiCallTest {
    private val server = MockWebServer()
    @TempDir lateinit var cache: File

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    private fun load(): Outcome<Int> {
        val client = defaultClient(cache).newBuilder().readTimeout(300.milliseconds.toJavaDuration()).build()
        val api = shieldRetrofit(server.url("/").toString(), client).create<EventsApi>()
        return runBlocking { apiCall({ it.events.size }) { api.listEvents() } }
    }

    private fun answer(response: MockResponse): Outcome<Int> {
        server.enqueue(response)
        return load()
    }

    private fun error(status: Int, reason: String) =
        json("""{"error": true, "code": "some_code", "reason": "$reason"}""", status)

    private fun failing(error: Exception): Outcome<Int> = runBlocking {
        apiCall<Int, Int>({ it }) { throw error }
    }

    private fun unreachable(message: String) = Outcome.Failed(LoadFailure.Unreachable(message))

    private val offline = Outcome.Failed(LoadFailure.Offline)
    private val wentWrong = unreachable("Something went wrong loading events.")
    private val notResponding = unreachable("Evenwatch’s server isn’t responding.")

    @Test fun `an answer is mapped`() = assertEquals(Outcome.Ok(2), answer(json(fixture("events.json"))))

    @Test
    fun `an answer that is not ours is not explained`() {
        assertEquals(wentWrong, answer(json("<html>Welcome to the hotel</html>")))
        assertEquals(wentWrong, answer(json("""{"events": 7}""")))
        assertEquals(wentWrong, answer(json("")))
    }

    @Test
    fun `an answer the mapper refuses is not explained`() = runBlocking {
        val api = shieldRetrofit(server.url("/").toString(), defaultClient(cache)).create<EventsApi>()
        server.enqueue(json(fixture("events.json")))
        assertEquals(wentWrong, apiCall<_, Int>({ throw IllegalArgumentException("a bad id") }) { api.listEvents() })
    }

    @Test
    fun `a refusal gives the server's reason`() {
        assertEquals(unreachable("Evenwatch couldn’t answer that request: bad bbox"), answer(error(400, "bad bbox")))
        assertEquals(unreachable("Evenwatch couldn’t answer that request (404)."), answer(json("Not found", 404)))
    }

    @Test
    fun `too many requests say when to try again`() {
        val limited = error(429, "slow down").newBuilder()
        assertEquals(
            Outcome.Failed(LoadFailure.RateLimited(7.seconds)),
            answer(limited.addHeader("Retry-After", "7").build()),
        )
        assertEquals(Outcome.Failed(LoadFailure.RateLimited(null)), answer(error(429, "slow down")))
    }

    @Test
    fun `the server's own trouble is said to be the server's`() {
        assertEquals(
            unreachable("Evenwatch’s server had a problem (500). Try again shortly."),
            answer(error(500, "a stack trace")),
        )
        assertEquals(
            unreachable("Evenwatch’s server is busy. Try again shortly."),
            answer(error(503, "unavailable")),
        )
    }

    @Test fun `no network is offline`() = assertEquals(offline, failing(UnknownHostException("shield-api")))

    @Test
    fun `a connection dropped in the middle is offline`() {
        val events = json(fixture("events.json")).newBuilder()
        // With a length, and without one.
        assertEquals(offline, answer(events.onResponseBody(SocketEffect.CloseSocket()).build()))
        assertEquals(
            offline,
            answer(
                MockResponse.Builder()
                    .chunkedBody(fixture("events.json"), 100)
                    .onResponseBody(SocketEffect.CloseSocket())
                    .build()
            ),
        )
    }

    @Test
    fun `a server that refuses or says nothing isn't responding`() {
        assertEquals(notResponding, failing(ConnectException("refused")))
        assertEquals(
            notResponding,
            answer(json("{}").newBuilder().headersDelay(2, java.util.concurrent.TimeUnit.SECONDS).build()),
        )
    }

    /** A hotel's login page answers for our server with its own certificate. */
    @Test
    fun `a wrong certificate is not explained`() = assertEquals(wentWrong, failing(SSLHandshakeException("chain")))

    @Test
    fun `cancelling is not a failure`() {
        assertThrows<CancellationException> { failing(CancellationException("left the screen")) }
    }

    @Test fun `any other network trouble is offline`() = assertEquals(offline, failing(IOException("reset")))

    @Test
    fun `a call that may find nothing says so`() {
        fun load(response: MockResponse): Outcome<Int?> {
            server.enqueue(response)
            val api = shieldRetrofit(server.url("/").toString(), defaultClient(cache)).create<EventsApi>()
            return runBlocking { apiCallOrNull({ it.revisions.size }) { api.getEvent("7") } }
        }
        assertEquals(Outcome.Ok(null), load(error(404, "no such event")))
        assertEquals(Outcome.Ok(3), load(json(fixture("event-detail-revisions.json"))))
        assertEquals(
            unreachable("Evenwatch’s server had a problem (500). Try again shortly."),
            load(error(500, "a stack trace")),
        )
    }
}
