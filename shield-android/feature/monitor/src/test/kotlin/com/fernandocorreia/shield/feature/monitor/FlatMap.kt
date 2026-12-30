package com.fernandocorreia.shield.feature.monitor

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.map.MapContent
import com.fernandocorreia.shield.core.map.MapEvent
import com.fernandocorreia.shield.core.map.MapInsets
import com.fernandocorreia.shield.core.map.MapSurface
import com.fernandocorreia.shield.core.model.GeoBox

/** A flat colour where the map goes. */
internal object FlatMap : MapSurface {
    @Composable
    override fun Content(content: MapContent, insets: MapInsets, onEvent: (MapEvent) -> Unit, modifier: Modifier) =
        Box(modifier.background(ShieldColors.canvas))

    override fun frame(box: GeoBox, minimumSpan: Double) = Unit
}
