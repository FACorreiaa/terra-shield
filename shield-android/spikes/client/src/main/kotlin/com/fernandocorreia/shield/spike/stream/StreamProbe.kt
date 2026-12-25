package com.fernandocorreia.shield.spike.stream

import kotlin.time.Duration.Companion.minutes
import kotlin.time.TimeSource
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient

fun main(args: Array<String>) {
    val client = OkHttpClient()
    val start = TimeSource.Monotonic.markNow()
    runBlocking {
        withTimeoutOrNull(2.minutes) {
            EventStream(client, args.single().toHttpUrl()).open(cursor = null).collect { output ->
                val line =
                    when (output) {
                        is StreamOutput.Cursor -> "cursor ${output.id}"
                        is StreamOutput.Message -> "${output.event} ${output.id} (${output.data.length} characters)"
                    }
                println("%6.1f s  %s".format(start.elapsedNow().inWholeMilliseconds / 1000.0, line))
            }
        }
    }
    client.dispatcher.executorService.shutdown()
    client.connectionPool.evictAll()
}
