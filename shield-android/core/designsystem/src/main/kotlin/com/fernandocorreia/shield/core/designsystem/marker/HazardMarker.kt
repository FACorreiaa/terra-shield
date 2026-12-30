package com.fernandocorreia.shield.core.designsystem.marker

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier

/** An event's marker, in a list or on a page. It says nothing to TalkBack: the words beside it do. */
@Composable
public fun HazardMarker(art: MarkerArt, modifier: Modifier = Modifier) {
    Canvas(modifier.size(art.size())) { drawMarker(art) }
}
