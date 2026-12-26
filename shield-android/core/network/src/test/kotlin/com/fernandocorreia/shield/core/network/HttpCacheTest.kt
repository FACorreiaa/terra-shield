package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.endpoint.EventsApi
import java.io.File
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import retrofit2.create

class HttpCacheTest {
    @TempDir lateinit var folder: File

    @Test
    fun `an answer that has not changed is not sent again`() {
        MockWebServer().use { server ->
            server.start()
            server.enqueue(
                json(fixture("events.json"))
                    .newBuilder()
                    .addHeader("ETag", "\"v1\"")
                    .addHeader("Cache-Control", "public, max-age=0")
                    .build()
            )
            server.enqueue(MockResponse.Builder().code(304).build())
            val api = shieldRetrofit(server.url("/").toString(), defaultClient(folder)).create<EventsApi>()
            val (first, second) = runBlocking { api.listEvents() to api.listEvents() }

            assertNull(server.takeRequest().headers["If-None-Match"])
            assertEquals("\"v1\"", server.takeRequest().headers["If-None-Match"])
            assertEquals(200, second.code())
            assertEquals(first.body(), second.body())
        }
    }

    @Test
    fun `calls give up after 20 seconds of silence`() {
        val client = defaultClient(folder)
        assertEquals(64L * 1024 * 1024, client.cache?.maxSize())
        assertEquals(20_000, client.connectTimeoutMillis)
        assertEquals(20_000, client.readTimeoutMillis)
        assertEquals(0, client.callTimeoutMillis)
    }

    /** The server sends a heartbeat every 20 s. */
    @Test
    fun `the stream gives up after 45 seconds of silence and is never cached`() {
        val client = streamingClient(defaultClient(folder))
        assertNull(client.cache)
        assertEquals(45_000, client.readTimeoutMillis)
        assertEquals(0, client.callTimeoutMillis)
    }
}
