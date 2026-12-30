package com.fernandocorreia.shield.feature.monitor

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import com.fernandocorreia.shield.core.designsystem.ShieldSpace
import com.fernandocorreia.shield.core.map.MapContent
import com.fernandocorreia.shield.core.map.MapInsets
import com.fernandocorreia.shield.core.map.MapSurface

/** The map, edge to edge, and what lies over it. */
@Composable
fun MonitorScreen(map: MapSurface, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize()) {
        map.Content(MapContent(), MapInsets(), {}, Modifier.fillMaxSize())
        MapCredit(
            Modifier.align(Alignment.BottomStart)
                .windowInsetsPadding(
                    WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom)
                )
                .padding(ShieldSpace.s1)
        )
    }
}
