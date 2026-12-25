package com.fernandocorreia.shield.feature.monitor

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.map.MapInsets
import com.fernandocorreia.shield.core.map.MapSurface

/** A flat colour where the map goes. */
internal object FlatMap : MapSurface {
    @Composable
    override fun Content(insets: MapInsets, modifier: Modifier) = Box(modifier.background(ShieldColors.canvas))
}
