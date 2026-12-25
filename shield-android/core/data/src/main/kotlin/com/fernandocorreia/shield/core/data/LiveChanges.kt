package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.ApiJson
import com.fernandocorreia.shield.core.api.model.EventDto
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LiveChange
import com.fernandocorreia.shield.core.model.LiveUpdate
import com.fernandocorreia.shield.core.model.StreamOutput
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException

@Serializable private class RemovedDto(val id: String)

/**
 * No change for a heartbeat, a name this build doesn't know, or data it can't read. The cursor moves all the same: the
 * map also polls, and picks up what was missed.
 */
internal fun StreamOutput.toUpdate(): LiveUpdate =
    when (this) {
        is StreamOutput.Cursor -> LiveUpdate(change = null, cursor = id)
        is StreamOutput.Message -> LiveUpdate(change = change(), cursor = id)
    }

private fun StreamOutput.Message.change(): LiveChange? =
    when (event) {
        "event.created" -> event()?.let(LiveChange::Created)
        "event.updated",
        "event.resolved" -> event()?.let(LiveChange::Upsert)
        "event.removed" -> read(RemovedDto.serializer())?.let { uuid(it.id) }?.let(LiveChange::Removed)
        "reset" -> LiveChange.Reset
        "ready" -> LiveChange.Ready
        else -> null
    }

private fun StreamOutput.Message.event(): HazardEvent? = read(EventDto.serializer())?.toEvent()

private fun <T> StreamOutput.Message.read(type: DeserializationStrategy<T>): T? =
    try {
        ApiJson.tolerant.decodeFromString(type, data)
    } catch (_: SerializationException) {
        null
    }
