package com.fernandocorreia.shield.core.data

import com.fernandocorreia.shield.core.api.model.ListSources200ResponseDto
import com.fernandocorreia.shield.core.api.model.SourceDto
import com.fernandocorreia.shield.core.model.Source

internal fun ListSources200ResponseDto.toSources(log: (String) -> Unit): List<Source> = sources.mapNotNull {
    it.toSource(log)
}

internal fun SourceDto.toSource(log: (String) -> Unit): Source? {
    return Source(
        id = id,
        name = name,
        url = address(url).orLeftOut(log) { "source $id" } ?: return null,
        license = license,
        attribution = attribution,
        pollIntervalSeconds = pollIntervalSeconds,
        enabled = enabled,
        lastSuccessAt = lastSuccessAt,
        lastErrorAt = lastErrorAt,
        stale = stale,
        coverage = coverage,
        termsUrl = termsUrl?.let(::address),
        cadence = cadence,
        onDemand = onDemand ?: false,
    )
}
