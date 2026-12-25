package com.fernandocorreia.shield.spike.map

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.AnchoredDraggableState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import com.fernandocorreia.shield.spike.cluster.Group
import com.fernandocorreia.shield.spike.cluster.MapPoint
import com.fernandocorreia.shield.spike.cluster.Severity
import kotlin.random.Random
import org.maplibre.android.geometry.LatLng

class SpikeActivity : ComponentActivity() {
    lateinit var host: MapHost
        private set

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        host = MapHost(this, samplePoints(intent.getIntExtra("points", 500)), LatLng(40.0, 0.0), zoom = 5.2)
        host.view.onCreate(savedInstanceState)
        lifecycle.addObserver(host)
        setContent { SpikeScreen(host) }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        host.view.onSaveInstanceState(outState)
    }
}

/** Points from a fixed seed, spread over 30 by 30 degrees. `am start --ei points 5000` asks for more. */
fun samplePoints(count: Int): List<MapPoint> {
    val random = Random(7)
    return List(count) {
        MapPoint(
            id = "event $it",
            latitude = random.nextDouble(25.0, 55.0),
            longitude = random.nextDouble(-15.0, 15.0),
            severity = Severity.entries[listOf(0, 0, 0, 0, 1, 1, 1, 2, 2, 3).random(random)],
            group = if (random.nextInt(5) == 0) Group.Conflict else Group.Hazard,
            resolved = random.nextInt(8) == 0,
        )
    }
}

@Composable
fun SpikeScreen(host: MapHost) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        // One place in the tree, above the choice of layout, so the view is never detached.
        AndroidView({ host.view }, Modifier.fillMaxSize().testTag("map"))
        if (maxWidth >= 840.dp && maxHeight >= 480.dp) SidePanel(host) else SheetLayout(host)
    }
}

@Composable
private fun SheetLayout(host: MapHost) {
    val sheet = remember { AnchoredDraggableState(SheetStop.Peek) }
    val density = LocalDensity.current
    val top = WindowInsets.statusBars.getTop(density)
    var covered by remember { mutableIntStateOf(0) }

    Box(Modifier.fillMaxSize()) {
        if (sheet.targetValue == SheetStop.Large) {
            Box(Modifier.fillMaxSize().pointerInput(Unit) { consumeAll() })
        } else {
            MarkerSemantics(host.onScreen, host.selectedId, host::select)
        }
        Credit(Modifier.align(Alignment.BottomStart).offset { IntOffset(0, -covered) })
        ThreeStopSheet(
            state = sheet,
            onRest = { stop, height ->
                // At large the map is covered: leave it where it is.
                if (stop != SheetStop.Large) {
                    covered = height
                    host.setInsets(MapInsets(top = top, bottom = height))
                }
            },
            peek = {
                Text(headline(host), Modifier.fillMaxWidth().padding(20.dp).testTag("peek"), Color.White, fontSize = 18.sp)
            },
        ) {
            EventList(host)
        }
    }
}

/** The map under a fully open sheet takes no touches. */
private suspend fun PointerInputScope.consumeAll() = awaitPointerEventScope {
    while (true) awaitPointerEvent().changes.forEach { it.consume() }
}

@Composable
private fun SidePanel(host: MapHost) {
    val width = with(LocalDensity.current) { PanelWidth.roundToPx() }
    LaunchedEffect(width) { host.setInsets(MapInsets(left = width)) }
    Box(Modifier.fillMaxSize()) {
        MarkerSemantics(host.onScreen, host.selectedId, host::select)
        Column(Modifier.width(PanelWidth).fillMaxHeight().background(PanelColor).statusBarsPadding().testTag("side panel")) {
            Text(headline(host), Modifier.padding(20.dp), Color.White, fontSize = 18.sp)
            EventList(host)
        }
        Credit(Modifier.align(Alignment.BottomStart).offset { IntOffset(width, 0) })
    }
}

private val PanelWidth = 360.dp

private fun headline(host: MapHost) =
    host.openCluster?.let { "Cluster of ${it.members.size}" }
        ?: host.selectedId?.let { "Selected: $it" }
        ?: "${host.layout.markers.size} markers, ${host.layout.clusters.size} clusters"

@Composable
private fun EventList(host: MapHost) {
    val events = host.openCluster?.members ?: host.layout.markers
    LazyColumn(Modifier.fillMaxSize().testTag("list")) {
        items(events, key = { it.id }) { Text(it.label(), Modifier.fillMaxWidth().padding(20.dp, 12.dp), Color.White) }
    }
}

@Composable
private fun Credit(modifier: Modifier) {
    Text(
        "OpenFreeMap © OpenMapTiles Data from OpenStreetMap",
        modifier.padding(6.dp).background(PanelColor.copy(alpha = 0.7f)).padding(4.dp, 1.dp).testTag("credit"),
        Color.White,
        fontSize = 10.sp,
    )
}
