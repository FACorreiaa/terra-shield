package com.fernandocorreia.shield.core.model

import java.time.Instant
import java.util.UUID
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject

/** 2026-11-16 14:20 UTC, the time the detail's ported tests run at. */
internal val DETAIL_NOW: Instant = Instant.ofEpochSecond(1_794_838_800)

internal fun json(text: String): JsonObject = Json.decodeFromString(text)

internal fun detailEvent(
    source: String = "gdacs",
    type: HazardType = HazardType.TropicalCyclone,
    kind: EventKind = EventKind.Observed,
    severity: Severity = Severity.Severe,
    provisional: Boolean = false,
    attrs: String = "{}",
) =
    HazardEvent(
        id = UUID.randomUUID(),
        source = source,
        type = type,
        kind = kind,
        severity = severity,
        sourceSeverity = null,
        severityProvisional = provisional,
        title = "t",
        centroid = Coordinate(0.0, 0.0),
        observedAt = DETAIL_NOW,
        updatedAt = DETAIL_NOW,
        fetchedAt = DETAIL_NOW,
        attrs = json(attrs),
    )

internal fun HazardEvent.with(vararg attrs: Pair<String, JsonElement>) = copy(attrs = JsonObject(this.attrs + attrs))

private fun attrsOf(resource: String): String {
    val file = checkNotNull(HazardEvent::class.java.getResource("/$resource.json")) { "no $resource.json" }
    return json(file.readText()).getValue("attrs").toString()
}

/** NHC's advisory 6 for Franklin (2023), as `/v1/events` sends it. */
internal fun franklin() = detailEvent(source = "nhc", kind = EventKind.Forecast, attrs = attrsOf("franklin"))

/** JMA's report 55 for Talim (2017). Hour 1 is an estimate. */
internal fun talim() = detailEvent(source = "jma", kind = EventKind.Forecast, attrs = attrsOf("talim"))
