package com.fernandocorreia.shield.core.map

import android.content.Context
import android.graphics.Bitmap
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Canvas
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.drawscope.CanvasDrawScope
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.font.createFontFamilyResolver
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import com.fernandocorreia.shield.core.designsystem.marker.drawCluster
import com.fernandocorreia.shield.core.designsystem.marker.drawMarker
import kotlin.math.ceil

/** Draws the markers as MapLibre needs them: as bitmaps. From any thread. */
internal class MarkerImages(context: Context) {
    private val density = Density(context)

    // Without its cache, which only one thread at a time may use.
    private val text =
        TextMeasurer(createFontFamilyResolver(context), LocaleList("en"), density, LayoutDirection.Ltr, cacheSize = 0)

    fun draw(picture: Picture): Bitmap {
        val side = ceil(with(density) { picture.size.toPx() }).toInt()
        val image = ImageBitmap(side, side)
        CanvasDrawScope().draw(density, LayoutDirection.Ltr, Canvas(image), Size(side.toFloat(), side.toFloat())) {
            when (picture) {
                is Picture.Marker -> drawMarker(picture.art)
                is Picture.Cluster -> drawCluster(picture.art, text)
            }
        }
        return image.asAndroidBitmap()
    }
}
