package com.fernandocorreia.shield.core.model

import java.math.BigDecimal
import java.math.RoundingMode
import java.text.DecimalFormat
import java.text.DecimalFormatSymbols
import java.util.Locale

internal object Figures {
    /** Whole numbers with grouping, in the app's one language: 48484 is "48,484". */
    fun number(value: Double): String =
        DecimalFormat("#,##0", DecimalFormatSymbols(Locale.US))
            .apply { roundingMode = RoundingMode.HALF_EVEN }
            .format(value)

    /** "6.1", rounded as Swift's "%.1f" does. */
    fun magnitude(value: Double): String = BigDecimal(value).setScale(1, RoundingMode.HALF_EVEN).toPlainString()

    /** "reviewed" is "Reviewed". */
    fun capitalized(text: String): String =
        text.split(' ').joinToString(" ") { it.lowercase(Locale.ROOT).replaceFirstChar(Char::uppercaseChar) }
}
