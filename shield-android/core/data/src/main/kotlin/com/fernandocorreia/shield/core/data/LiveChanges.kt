package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.ApiJson
import com.fernandocorreia.shield.core.api.model.EventDto
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.StreamOutput
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.Serializable

@Serializable private class RemovedDto(val id: String)

/**
 * No change for a heartbeat, a name this build doesn't know, or data it can't read. The cursor moves all the same: the
 * map also polls, and picks up what was missed.
 */
internal fun StreamOutput.toUpdate(log: (String) -> Unit): LiveUpdate =
    when (this) {
        is StreamOutput.Cursor -> LiveUpdate(change = null, cursor = id)
        is StreamOutput.Message -> LiveUpdate(change = change(log), cursor = id)
    }

private fun StreamOutput.Message.change(log: (String) -> Unit): LiveChange? =
    when (event) {
        "event.created" -> event(log)?.let(LiveChange::Created)
        "event.updated",
        "event.resolved" -> event(log)?.let(LiveChange::Upsert)
        "event.removed" ->
            read(RemovedDto.serializer())?.let { uuid(it.id) }.orLeftOut(log) { place }?.let(LiveChange::Removed)
        "reset" -> LiveChange.Reset
        "ready" -> LiveChange.Ready
        else -> null
    }

private fun StreamOutput.Message.event(log: (String) -> Unit): HazardEvent? =
    read(EventDto.serializer()).orLeftOut(log) { place }?.toEvent(log)

/** Which message, for the log. */
private val StreamOutput.Message.place
    get() = "$event at $id"

private fun <T> StreamOutput.Message.read(type: DeserializationStrategy<T>): T? =
    try {
        ApiJson.tolerant.decodeFromString(type, data)
    } catch (_: IllegalArgumentException) {
        null // SerializationException is one of these.
    }
