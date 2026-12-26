package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.endpoint.AgentApi
import com.fernandocorreia.shield.core.api.endpoint.AircraftApi
import com.fernandocorreia.shield.core.api.endpoint.BasesApi
import com.fernandocorreia.shield.core.api.endpoint.CountriesApi
import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import com.fernandocorreia.shield.core.api.endpoint.FiresApi
import com.fernandocorreia.shield.core.api.endpoint.FrontlineApi
import com.fernandocorreia.shield.core.api.endpoint.HistoricApi
import com.fernandocorreia.shield.core.api.endpoint.SourcesApi
import java.io.File
import java.time.Instant
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import retrofit2.Response

/** One call of each generated interface: the path and the query the server gets, and an answer that reads back. */
class ApiInterfacesTest {
    private val server = MockWebServer()
    @TempDir lateinit var cache: File

    @BeforeEach fun start() = server.start()

    @AfterEach fun stop() = server.close()

    private inline fun <reified T : Any> request(
        fixture: String,
        crossinline call: suspend T.() -> Response<*>,
    ): RecordedRequest {
        server.enqueue(json(fixture(fixture)))
        val api = shieldRetrofit(server.url("/").toString(), defaultClient(cache)).create(T::class.java)
        assertNotNull(runBlocking { api.call() }.body())
        return server.takeRequest()
    }

    private val RecordedRequest.decoded
        get() = url.encodedPath + url.query?.let { "?$it" }.orEmpty()

    @Test
    fun `events are asked for as plain JSON, since a whole second`() {
        val request =
            request<EventsApi>("events.json") {
                listEvents(zoom = 6, since = Instant.parse("2026-11-15T14:20:00Z"))
            }
        assertEquals("/v1/events?zoom=6&since=2026-11-15T14:20:00Z", request.decoded)
        // The server answers GeoJSON, another shape, to whoever names it.
        assertFalse(request.headers["Accept"].orEmpty().contains("geo+json"))
    }

    @Test
    fun `the other interfaces reach their paths`() {
        val iberia = "-10.0000,36.0000,4.0000,44.0000"
        assertEquals("/v1/agent", request<AgentApi>("agent.json") { getAgent() }.decoded)
        assertEquals(
            "/v1/aircraft?bbox=$iberia",
            request<AircraftApi>("aircraft.json") { listAircraft(iberia) }.decoded,
        )
        assertEquals("/v1/bases", request<BasesApi>("bases.json") { listBases() }.decoded)
        assertEquals(
            "/v1/countries/PT/summary",
            request<CountriesApi>("country-summary.json") { getCountrySummary("PT") }.decoded,
        )
        assertEquals("/v1/fires?zoom=3", request<FiresApi>("fires-grid.json") { listFires(zoom = 3) }.decoded)
        assertEquals("/v1/front-line", request<FrontlineApi>("front-line.json") { getFrontLine() }.decoded)
        assertEquals(
            "/v1/historic?zoom=8",
            request<HistoricApi>("historic-points.json") { listHistoricSites(zoom = 8) }.decoded,
        )
        assertEquals("/v1/sources", request<SourcesApi>("sources.json") { listSources() }.decoded)
    }
}
