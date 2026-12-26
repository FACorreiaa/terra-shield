package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.ApiJson
import com.fernandocorreia.shield.core.network.EventStream
import java.io.File
import java.time.Clock
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import org.junit.jupiter.api.Assertions.assertEquals
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.create

/** Just after the fixtures were made, so the default 24 h window keeps everything in them. */
internal val now: Instant = Instant.parse("2026-11-16T14:20:00Z")

internal fun fixture(name: String): String = File(System.getProperty("fixtures"), name).readText()

/**
 * Like [String.replace], but [old] must be there: a fixture that changes can't turn a test into one that proves
 * nothing.
 */
internal fun String.with(old: String, new: String): String {
    assertEquals(2, split(old).size, "“$old” is in the fixture once")
    return replace(old, new)
}

internal fun json(body: String): MockResponse =
    MockResponse.Builder().addHeader("Content-Type", "application/json").body(body).build()

/** The real repository, asking [server]. Its clock stands a little past a whole second, as a real one does. */
internal fun repository(
    server: MockWebServer,
    work: CoroutineDispatcher = Dispatchers.Default,
    log: (String) -> Unit = {},
): EventRepository {
    val address = server.url("/").toString()
    val client = OkHttpClient()
    val api =
        Retrofit.Builder()
            .baseUrl(address)
            .client(client)
            .addConverterFactory(ApiJson.tolerant.asConverterFactory("application/json".toMediaType()))
            .build()
    val clock = Clock.fixed(now.plusMillis(340), ZoneOffset.UTC)
    return ApiEventRepository(api.create(), api.create(), EventStream(client, address), clock, work, log)
}
