package com.fernandocorreia.shield.core.model

import java.time.DateTimeException
import java.time.Instant
import java.time.OffsetDateTime
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull

// How `attrs` is read. A quoted "6.1" is text, as in Swift: only JSON's own types count.

internal fun JsonObject.string(key: String): String? =
    (get(key) as? JsonPrimitive)?.takeIf { it.isString }?.contentOrNull

/** Null for an empty text too: there is then nothing to show. */
internal fun JsonObject.text(key: String): String? = string(key)?.ifEmpty { null }

internal fun JsonObject.number(key: String): Double? =
    (get(key) as? JsonPrimitive)?.takeUnless { it.isString }?.doubleOrNull

internal fun JsonObject.boolean(key: String): Boolean? =
    (get(key) as? JsonPrimitive)?.takeUnless { it.isString }?.booleanOrNull

internal fun JsonObject.strings(key: String): List<String> =
    (get(key) as? JsonArray).orEmpty().mapNotNull { (it as? JsonPrimitive)?.takeIf { text -> text.isString }?.content }

internal fun JsonObject.objects(key: String): List<JsonObject> =
    (get(key) as? JsonArray).orEmpty().filterIsInstance<JsonObject>()

/** Any RFC 3339 time. `Instant.parse` on Android 9 refuses an offset other than Z. */
internal fun JsonObject.instant(key: String): Instant? =
    string(key)?.let {
        try {
            OffsetDateTime.parse(it).toInstant()
        } catch (_: DateTimeException) {
            null
        }
    }
