package com.fernandocorreia.shield.spike.stream

import java.io.IOException
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.channels.trySendBlocking
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response

/** The server refused the stream for now: 429 (rate limit) or 503 (full, or shutting down). */
class StreamUnavailable(val status: Int, val retryAfter: Duration?) : IOException("The stream answered $status")

/**
 * `GET /v1/stream` (ADR 16). The server sends a heartbeat every 20 s, so a connection silent for [readTimeout] is dead
 * and fails.
 */
class EventStream(client: OkHttpClient, baseUrl: HttpUrl, readTimeout: Duration = 45.seconds) {
    private val url = baseUrl.newBuilder().addPathSegments("v1/stream").build()
    private val client =
        client
            .newBuilder()
            .readTimeout(readTimeout.toJavaDuration())
            .callTimeout(Duration.ZERO.toJavaDuration())
            .cache(null)
            .build()

    /** Cold: one connection per collection. Completes when the server closes it. */
    fun open(cursor: String?): Flow<StreamOutput> = callbackFlow {
        val request =
            Request.Builder()
                .url(url)
                .header("Accept", "text/event-stream")
                .header("Cache-Control", "no-cache")
                .apply { if (cursor != null) header("Last-Event-ID", cursor) }
                .build()
        val call = client.newCall(request)
        call.enqueue(
            object : Callback {
                override fun onFailure(call: Call, e: IOException) {
                    close(e)
                }

                override fun onResponse(call: Call, response: Response) {
                    try {
                        response.use { it.read(cursor) { output -> trySendBlocking(output).isSuccess } }
                        close()
                    } catch (e: Exception) {
                        // Every kind: OkHttp reports nothing that goes wrong from here on, and the flow would never end.
                        close(e)
                    }
                }
            }
        )
        awaitClose { call.cancel() }
    }

    /** Until the server closes the stream, or [send] says that nobody listens any more. */
    private fun Response.read(cursor: String?, send: (StreamOutput) -> Boolean) {
        when (code) {
            200 -> Unit
            429,
            503 -> throw StreamUnavailable(code, header("Retry-After")?.toIntOrNull()?.seconds)
            else -> throw IOException("The stream answered $code")
        }
        val decoder = EventStreamDecoder(cursor)
        val source = body.source()
        while (!source.exhausted()) {
            val output = decoder.feed(source.readByte())
            if (output != null && !send(output)) return
        }
    }
}
