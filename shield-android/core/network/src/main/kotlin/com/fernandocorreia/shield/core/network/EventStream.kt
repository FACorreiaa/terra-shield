package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.model.CursorRefused
import com.fernandocorreia.shield.core.model.EventStreamDecoder
import com.fernandocorreia.shield.core.model.StreamOutput
import com.fernandocorreia.shield.core.model.StreamUnavailable
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.channels.trySendBlocking
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response

private const val OK = 200
private const val BAD_REQUEST = 400
private const val TOO_MANY_REQUESTS = 429
private const val UNAVAILABLE = 503

/** `GET /v1/stream` (ADR 16), unfiltered: the map moves all the time, so the app picks what is in view. */
public class EventStream
@Inject
constructor(@param:StreamingClient private val client: OkHttpClient, @ApiBaseUrl baseUrl: String) {
    private val url = baseUrl.toHttpUrl().newBuilder().addPathSegments("v1/stream").build()

    /**
     * One connection for each collection, resumed after [cursor]. Ends when the server closes it; fails with
     * [StreamUnavailable] when the server refuses it for now, with [CursorRefused] when it refuses [cursor], and with
     * another [IOException] when it breaks.
     */
    public fun open(cursor: String?): Flow<StreamOutput> = callbackFlow {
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
                    // Every kind of failure: OkHttp reports nothing from here on, and the flow would never end.
                    val failure = runCatching { response.use { it.read(cursor, ::sent) } }.exceptionOrNull()
                    close(failure?.let { it as? IOException ?: IOException(it) })
                }

                private fun sent(output: StreamOutput) = trySendBlocking(output).isSuccess
            }
        )
        awaitClose { call.cancel() }
    }

    /** Until the server closes the stream, or [send] says that nobody listens any more. */
    private fun Response.read(cursor: String?, send: (StreamOutput) -> Boolean) {
        refusal(cursor)?.let { throw it }
        val decoder = EventStreamDecoder(cursor)
        val source = body.source()
        while (!source.exhausted()) {
            val output = decoder.feed(source.readByte())
            if (output != null && !send(output)) return
        }
    }
}

/** Null for a stream. */
private fun Response.refusal(cursor: String?): IOException? {
    val type = body.contentType()
    return when {
        code == TOO_MANY_REQUESTS || code == UNAVAILABLE -> StreamUnavailable(code, headers.retryAfter())
        // The cursor is all that a request of ours can have wrong.
        code == BAD_REQUEST && cursor != null -> CursorRefused()
        code != OK -> IOException("The stream answered $code")
        // A hotel's login page also answers 200.
        type?.type != "text" || type.subtype != "event-stream" -> IOException("The stream answered with $type")
        else -> null
    }
}
