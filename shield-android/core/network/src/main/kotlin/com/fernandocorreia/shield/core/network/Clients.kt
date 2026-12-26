package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.ApiJson
import java.io.File
import java.time.Duration
import okhttp3.Cache
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

private const val CACHE_BYTES = 64L * 1024 * 1024

/** iPhone's limit, and as there it is on silence, not on the whole call. */
private val patience = Duration.ofSeconds(20)

/** The server sends a heartbeat every 20 s, so a stream silent for this long is dead. */
private val streamPatience = Duration.ofSeconds(45)

/** The server answers with an `ETag` (ADR 16): the cache asks again with it, and a 304 costs no body. */
internal fun defaultClient(cacheFolder: File): OkHttpClient =
    OkHttpClient.Builder().cache(Cache(cacheFolder, CACHE_BYTES)).connectTimeout(patience).readTimeout(patience).build()

/** Shares its connections with [client]. */
internal fun streamingClient(client: OkHttpClient): OkHttpClient =
    client.newBuilder().cache(null).readTimeout(streamPatience).callTimeout(Duration.ZERO).build()

internal fun shieldRetrofit(baseUrl: String, client: OkHttpClient): Retrofit =
    Retrofit.Builder()
        .baseUrl(baseUrl)
        .client(client)
        .addConverterFactory(ApiJson.tolerant.asConverterFactory("application/json".toMediaType()))
        .build()
