package com.fernandocorreia.shield.core.data

import java.net.URI
import java.net.URISyntaxException
import java.util.Locale
import java.util.UUID

/** Tells [log] of a record that can't be read: its kind and id, never what was in it. */
internal fun <T : Any> T?.orLeftOut(log: (String) -> Unit, what: () -> String): T? {
    if (this == null) log("Left out: ${what()}")
    return this
}

private val webSchemes = setOf("http", "https")

internal fun uuid(text: String): UUID? =
    try {
        UUID.fromString(text)
    } catch (_: IllegalArgumentException) {
        null
    }

/** Only a web address: the app opens these, and `intent:` could start any app on the phone. */
internal fun address(text: String): URI? =
    try {
        URI(text).takeIf { it.scheme?.lowercase(Locale.ROOT) in webSchemes && it.host != null }
    } catch (_: URISyntaxException) {
        null
    }
