package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.rememberTextMeasurer

/** A cluster's circle. It says nothing to TalkBack: what it stands for is said where it is used. */
@Composable
public fun ClusterMarker(art: ClusterArt, modifier: Modifier = Modifier) {
    val text = rememberTextMeasurer()
    Canvas(modifier.size(art.size())) { drawCluster(art, text) }
}
