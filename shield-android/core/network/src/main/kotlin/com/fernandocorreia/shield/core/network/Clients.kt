package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.ApiJson
import java.io.File
import java.time.Duration
import okhttp3.Cache
import okhttp3.Dispatcher
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Response
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

private const val CACHE_BYTES = 64L * 1024 * 1024

/** iPhone's limit, and as there it is on silence, not on the whole call. */
private val patience = Duration.ofSeconds(20)

/** The server sends a heartbeat every 20 s, so a stream silent for this long is dead. */
private val streamPatience = Duration.ofSeconds(45)

/** The server answers with an `ETag` (ADR 16): the cache asks again with it, and a 304 costs no body. */
internal fun defaultClient(cacheFolder: File): OkHttpClient =
    OkHttpClient.Builder()
        .cache(Cache(cacheFolder, CACHE_BYTES))
        .connectTimeout(patience)
        .readTimeout(patience)
        .addInterceptor(::checkEvents)
        .build()

/**
 * Events are always checked with the server, which also lets an answer be used for 15 s without asking. A live change
 * is followed by a reload sooner than that, and the cache would answer it with the copy from before the change.
 */
private fun checkEvents(chain: Interceptor.Chain): Response {
    val request = chain.request()
    if (request.url.pathSegments.getOrNull(1) != "events") return chain.proceed(request)
    // Not `no-cache`: OkHttp then leaves out the ETag, and every answer comes whole.
    return chain.proceed(request.newBuilder().header("Cache-Control", "max-age=0").build())
}

/**
 * Shares its connections with [client], but not its queue: OkHttp allows five calls to one server at a time, and a
 * stream would hold one of them for as long as the app is open.
 */
internal fun streamingClient(client: OkHttpClient): OkHttpClient =
    client
        .newBuilder()
        .dispatcher(Dispatcher())
        .cache(null)
        .readTimeout(streamPatience)
        .callTimeout(Duration.ZERO)
        .build()

internal fun shieldRetrofit(baseUrl: String, client: OkHttpClient): Retrofit =
    Retrofit.Builder()
        .baseUrl(baseUrl)
        .client(client)
        .addConverterFactory(ApiJson.tolerant.asConverterFactory("application/json".toMediaType()))
        .build()
