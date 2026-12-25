package com.fernandocorreia.shield.buildlogic

/** What each module may depend on. An edge that matches no line fails `assertModuleGraph`. */
private val ALLOWED =
    listOf(
            ":app -> :(core|feature):.+",
            ":feature:[a-z]+ -> :core:(model|data|map|designsystem|ui|telemetry)",
            ":core:network -> :core:(model|api)",
            ":core:data -> :core:(model|api|network)",
            ":core:(map|ui) -> :core:(model|designsystem)",
            ":core:(designsystem|telemetry|testing) -> :core:model",
            ":core:screenshot -> :core:designsystem",
        )
        .map(::Regex)

private const val MAP_MODULE = ":core:map"

/** The [edges], written `":a -> :b"`, that no rule allows. */
internal fun moduleGraphViolations(edges: List<String>): List<String> =
    edges.filterNot { edge -> ALLOWED.any { it.matches(edge) } }.map { "not allowed: $it" }

/** The modules [declaring] MapLibre that should not see it. */
internal fun mapLibreViolations(declaring: List<String>): List<String> =
    declaring.filterNot { it == MAP_MODULE }.map { "$it declares $MAPLIBRE_GROUP" }

internal const val MAPLIBRE_GROUP = "org.maplibre.gl"
