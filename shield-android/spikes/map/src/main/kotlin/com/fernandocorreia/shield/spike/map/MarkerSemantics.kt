package com.fernandocorreia.shield.spike.map

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.fernandocorreia.shield.spike.cluster.MapPoint
import kotlin.math.roundToInt

private const val MOST_NODES = 50
private val NodeSize = 48.dp

/** What TalkBack finds in place of the map view: a node over each visible marker, which takes no touches itself. */
@Composable
fun MarkerSemantics(markers: List<PlacedMarker>, selectedId: String?, onSelect: (String) -> Unit) {
    val half = with(LocalDensity.current) { NodeSize.toPx() / 2 }
    markers.take(MOST_NODES).forEach { marker ->
        key(marker.point.id) {
            Box(
                Modifier.offset { IntOffset((marker.x - half).roundToInt(), (marker.y - half).roundToInt()) }
                    .size(NodeSize)
                    .semantics {
                        contentDescription = marker.point.label()
                        role = Role.Button
                        selected = marker.point.id == selectedId
                        onClick(label = "Show details") {
                            onSelect(marker.point.id)
                            true
                        }
                    }
            )
        }
    }
}

fun MapPoint.label() = "$severity ${group.name.lowercase()}, $id"
