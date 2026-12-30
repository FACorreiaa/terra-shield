package com.fernandocorreia.shield.core.map

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.fernandocorreia.shield.core.model.GeoBox

/** The map, without MapLibre in sight. Screenshot tests put a flat colour here: Roborazzi can't draw a GL surface. */
public interface MapSurface {
    @Composable
    public fun Content(content: MapContent, insets: MapInsets, onEvent: (MapEvent) -> Unit, modifier: Modifier)

    /**
     * Moves the camera so that [box] fits what the panels leave free, at least [minimumSpan] degrees high and wide.
     * [GeoBox.World] is the view that the map opens with.
     */
    public fun frame(box: GeoBox, minimumSpan: Double = 0.5)
}
