package com.fernandocorreia.shield.core.model

import java.io.ByteArrayOutputStream
import java.io.IOException

/** What the stream sent. */
public sealed interface StreamOutput {
    public data class Message(val id: String?, val event: String, val data: String) : StreamOutput

    /**
     * A block with an `id` and no data: the server's 20 s heartbeat. Reported even when the id repeats, because it is
     * also the proof that the stream is alive.
     */
    public data class Cursor(val id: String) : StreamOutput
}

/** Far more than an event ever needs. */
private const val BLOCK_LIMIT = 1024 * 1024

/**
 * The WHATWG event-stream parser, fed one byte at a time: a port of ServerSentEvents.swift. OkHttp's own reader says
 * nothing about a block without data, so it would miss the heartbeat and its cursor.
 */
public class EventStreamDecoder(lastEventId: String? = null) {
    /**
     * Reconnect with it. Moves when a block ends, not on its `id:` line: a stream cut between the two has not delivered
     * that change, and resuming after it would lose it.
     */
    public var lastEventId: String? = lastEventId
        private set

    private val line = ByteArrayOutputStream()
    private var afterCarriageReturn = false

    private var event = ""
    private val data = mutableListOf<String>()
    private var blockId = lastEventId
    private var blockHasId = false
    private var blockBytes = 0

    /** Throws an [IOException] when a block passes 1 MiB without an end: this isn't our stream. */
    public fun feed(byte: Byte): StreamOutput? {
        val endsCrLf = afterCarriageReturn && byte == LF
        afterCarriageReturn = byte == CR
        return when {
            endsCrLf -> null
            byte == LF || byte == CR -> endLine()
            else -> {
                if (++blockBytes > BLOCK_LIMIT) throw IOException("The stream sent a block without an end")
                line.write(byte.toInt())
                null
            }
        }
    }

    private fun endLine(): StreamOutput? {
        val text = String(line.toByteArray(), Charsets.UTF_8)
        line.reset()
        if (text.isEmpty()) return endBlock()
        field(name = text.substringBefore(':'), value = text.substringAfter(':', "").removePrefix(" "))
        return null
    }

    /** A comment is a line that starts with a colon, so its name is empty and it is skipped with the unknown fields. */
    private fun field(name: String, value: String) {
        when (name) {
            "event" -> event = value
            "data" -> data += value
            "id" -> {
                blockHasId = true
                if ('\u0000' !in value) blockId = value.ifEmpty { null }
            }
        }
    }

    private fun endBlock(): StreamOutput? {
        val id = blockId
        lastEventId = id
        val output =
            when {
                data.isNotEmpty() -> StreamOutput.Message(id, event.ifEmpty { "message" }, data.joinToString("\n"))
                blockHasId && id != null -> StreamOutput.Cursor(id)
                else -> null
            }
        event = ""
        data.clear()
        blockHasId = false
        blockBytes = 0
        return output
    }

    private companion object {
        const val LF = '\n'.code.toByte()
        const val CR = '\r'.code.toByte()
    }
}
