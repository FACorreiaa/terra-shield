package com.fernandocorreia.shield.core.designsystem

import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.vector.PathParser
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.fernandocorreia.shield.core.model.HazardType
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.GraphicsMode

@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class GlyphsTest {
    private fun Glyph.bounds(): List<Rect> = paths.map { PathParser().parsePathString(it).toPath().getBounds() }

    private fun assertReadable(name: String, glyph: Glyph) {
        assertTrue("$name has no path", glyph.paths.isNotEmpty())
        glyph.bounds().forEach { box ->
            assertTrue("$name: $box", box.left >= 0 && box.top >= 0 && box.right <= 24 && box.bottom <= 24)
            assertTrue("$name: $box is empty", box.width > 0 || box.height > 0)
        }
    }

    @Test fun everyTypeHasAGlyphThatCanBeDrawn() = HazardType.entries.forEach { assertReadable(it.wire, it.glyph) }

    @Test
    fun everyOtherGlyphCanBeDrawn() {
        val getters = Glyphs::class.java.methods.filter { it.returnType == Glyph::class.java }
        assertTrue("${getters.size} glyphs", getters.size > HazardType.entries.size)
        getters.forEach { assertReadable(it.name, it.invoke(Glyphs) as Glyph) }
    }

    /** Lucide's circles and lines become paths here: `cx=12 cy=12 r=10`, and a line from 22 to 18. */
    @Test
    fun aCircleAndALineKeepTheirPlace() {
        val (circle, line) = Glyphs.crosshair.bounds()
        assertEquals(2f, circle.left, 0.01f)
        assertEquals(22f, circle.bottom, 0.01f)
        assertEquals(Rect(18f, 12f, 22f, 12f), line)
    }
}
