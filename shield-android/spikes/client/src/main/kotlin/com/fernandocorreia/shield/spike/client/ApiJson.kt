package com.fernandocorreia.shield.spike.client

import java.time.DateTimeException
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.modules.SerializersModule

object ApiJson {
    /** A newer server may add fields, so keys the app does not know are ignored. */
    val tolerant = Json {
        serializersModule = SerializersModule {
            contextual(Instant::class, InstantSerializer)
            contextual(LocalDate::class, LocalDateSerializer)
        }
        ignoreUnknownKeys = true
        explicitNulls = false
    }
}

/** RFC 3339 with any offset, and as many digits of a second as the server sends. */
object InstantSerializer : KSerializer<Instant> {
    override val descriptor = PrimitiveSerialDescriptor("Rfc3339", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): Instant = parse(decoder) { OffsetDateTime.parse(it).toInstant() }

    override fun serialize(encoder: Encoder, value: Instant) = encoder.encodeString(value.toString())
}

object LocalDateSerializer : KSerializer<LocalDate> {
    override val descriptor = PrimitiveSerialDescriptor("LocalDate", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): LocalDate = parse(decoder) { LocalDate.parse(it) }

    override fun serialize(encoder: Encoder, value: LocalDate) = encoder.encodeString(value.toString())
}

private fun <T> parse(decoder: Decoder, read: (String) -> T): T {
    val text = decoder.decodeString()
    return try {
        read(text)
    } catch (e: DateTimeException) {
        throw SerializationException("Not a date: $text", e)
    }
}
