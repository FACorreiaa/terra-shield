package com.fernandocorreia.shield.core.map

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier

/** The map, without MapLibre in sight. Screenshot tests put a flat colour here: Roborazzi can't draw a GL surface. */
public interface MapSurface {
    @Composable public fun Content(insets: MapInsets, modifier: Modifier)
}
