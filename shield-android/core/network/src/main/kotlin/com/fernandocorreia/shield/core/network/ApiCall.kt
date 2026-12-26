package com.fernandocorreia.shield.core.network

import com.fernandocorreia.shield.core.api.ApiJson
import com.fernandocorreia.shield.core.api.model.ErrorDto
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.Outcome
import java.io.IOException
import java.io.InterruptedIOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.UnknownServiceException
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLPeerUnverifiedException
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.serialization.SerializationException
import okhttp3.Headers
import retrofit2.Response

private const val NOT_FOUND = 404
private const val TOO_MANY_REQUESTS = 429
private const val SERVER_ERROR = 500
private const val UNAVAILABLE = 503

/** For whatever we have no words for. An exception's own text never reaches the screen. */
private val wentWrong = LoadFailure.Unreachable("Something went wrong loading events.")
private val notResponding = LoadFailure.Unreachable("Evenwatch’s server isn’t responding.")

/**
 * Runs a generated call and maps its answer. Nothing is thrown but cancellation: an answer that can't be read, or that
 * [map] refuses with an [IllegalArgumentException], is a failure like any other.
 */
public suspend fun <T : Any, R> apiCall(map: (T) -> R, block: suspend () -> Response<T>): Outcome<R> =
    try {
        val response = block()
        val body = response.body()
        when {
            !response.isSuccessful -> Outcome.Failed(refusal(response))
            body == null -> Outcome.Failed(wentWrong)
            else -> Outcome.Ok(map(body))
        }
    } catch (e: IOException) {
        Outcome.Failed(networkFailure(e))
    } catch (_: IllegalArgumentException) {
        // SerializationException is one of these.
        Outcome.Failed(wentWrong)
    }

/** Like [apiCall], for one thing by its id: null when the server doesn't have it (404). */
public suspend fun <T : Any, R : Any> apiCallOrNull(map: (T) -> R, block: suspend () -> Response<T>): Outcome<R?> {
    var missing = false
    val outcome = apiCall(map) { block().also { missing = it.code() == NOT_FOUND } }
    return if (missing) Outcome.Ok(null) else outcome
}

private fun refusal(response: Response<*>): LoadFailure {
    val status = response.code()
    return when {
        status == TOO_MANY_REQUESTS -> LoadFailure.RateLimited(response.headers().retryAfter())
        status == UNAVAILABLE -> LoadFailure.Unreachable("Evenwatch’s server is busy. Try again shortly.")
        status >= SERVER_ERROR ->
            LoadFailure.Unreachable("Evenwatch’s server had a problem ($status). Try again shortly.")
        else -> {
            val reason = response.errorBody()?.use { reasonIn(it.string()) }
            LoadFailure.Unreachable(
                "Evenwatch couldn’t answer that request" + (reason?.let { ": $it" } ?: " ($status).")
            )
        }
    }
}

private fun reasonIn(body: String): String? =
    try {
        ApiJson.tolerant.decodeFromString(ErrorDto.serializer(), body).reason
    } catch (_: SerializationException) {
        null // Not our server's answer: a proxy's page.
    }

/** Android has no "offline" error: without a network the name isn't found, or the connection drops. */
private fun networkFailure(error: IOException): LoadFailure =
    when (error) {
        is ConnectException,
        is NoRouteToHostException,
        is InterruptedIOException -> notResponding // the last one is every timeout
        is SSLHandshakeException,
        is SSLPeerUnverifiedException,
        is UnknownServiceException -> wentWrong
        else -> LoadFailure.Offline
    }

internal fun Headers.retryAfter(): Duration? = get("Retry-After")?.toIntOrNull()?.seconds
