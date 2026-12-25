package com.fernandocorreia.shield.buildlogic

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.ValueSource

class ModuleGraphTest {
    @Test
    fun `allowed edges pass`() =
        assertEquals(
            emptyList<String>(),
            moduleGraphViolations(
                listOf(":app -> :core:network", ":feature:ask -> :core:data", ":core:map -> :core:model")
            ),
        )

    @ParameterizedTest
    @ValueSource(
        strings =
            [
                ":feature:monitor -> :core:api",
                ":feature:monitor -> :core:network",
                ":feature:monitor -> :feature:ask",
                ":core:model -> :core:designsystem",
                ":core:map -> :core:data",
            ]
    )
    fun `a forbidden edge is named`(edge: String) =
        assertEquals(listOf("not allowed: $edge"), moduleGraphViolations(listOf(edge)))

    @Test
    fun `only the map module declares MapLibre`() {
        assertEquals(emptyList<String>(), mapLibreViolations(listOf(":core:map")))
        assertEquals(listOf(":app declares org.maplibre.gl"), mapLibreViolations(listOf(":core:map", ":app")))
    }
}
