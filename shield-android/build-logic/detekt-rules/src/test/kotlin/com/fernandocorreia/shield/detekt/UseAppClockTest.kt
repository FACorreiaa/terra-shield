package com.fernandocorreia.shield.detekt

import dev.detekt.api.Config
import dev.detekt.test.lint
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class UseAppClockTest {
    private val rule = UseAppClock(Config.empty)

    private fun findings(code: String) = rule.lint(code).size

    @Test
    fun `reports the device zone`() {
        assertEquals(1, findings("fun f() = java.time.ZoneId.systemDefault()"))
        assertEquals(1, findings("import java.time.ZoneId\nfun f() = ZoneId.systemDefault()"))
        assertEquals(1, findings("fun f() = java.util.TimeZone.getDefault()"))
        assertEquals(1, findings("fun f() = kotlinx.datetime.TimeZone.currentSystemDefault()"))
    }

    @Test
    fun `reports the system clock`() {
        assertEquals(1, findings("fun f() = java.time.LocalDate.now(java.time.Clock.systemDefaultZone())"))
        assertEquals(1, findings("fun f() = java.time.Clock.systemUTC()"))
        assertEquals(1, findings("fun f() = System.currentTimeMillis()"))
        assertEquals(1, findings("fun f() = kotlin.time.Clock.System.now()"))
        assertEquals(1, findings("fun f() = java.util.Calendar.getInstance()"))
        assertEquals(1, findings("import java.util.Date\nfun f() = Date()"))
    }

    @Test
    fun `reports now without a clock, or with a zone in its place`() {
        assertEquals(1, findings("import java.time.LocalDate\nfun f() = LocalDate.now()"))
        assertEquals(1, findings("import java.time.Instant\nfun f() = Instant.now()"))
        assertEquals(1, findings("import java.time.*\nfun f() = LocalDate.now(ZoneOffset.UTC)"))
        assertEquals(1, findings("import java.time.*\nfun f(clock: Clock) = ZonedDateTime.now(clock.zone)"))
        assertEquals(1, findings("import java.time.MonthDay\nfun f() = MonthDay.now()"))
    }

    @Test
    fun `reports member imports and references that hide a device read`() {
        assertEquals(1, findings("import java.time.ZoneId.systemDefault\nfun f() = 1"))
        assertEquals(1, findings("import java.time.LocalDate\nval today = LocalDate::now"))
    }

    @Test
    fun `reports the device language`() {
        assertEquals(1, findings("import java.util.Locale\nfun f() = Locale.getDefault()"))
        assertEquals(1, findings("fun f() = android.os.LocaleList.getDefault()"))
        assertEquals(1, findings("import androidx.compose.ui.text.intl.Locale\nfun f() = Locale.current"))
        assertEquals(
            1,
            findings("import java.time.format.DateTimeFormatter\nfun f() = DateTimeFormatter.ofPattern(\"EEE\")"),
        )
        assertEquals(1, findings("import java.text.SimpleDateFormat\nfun f() = SimpleDateFormat(\"HH:mm\")"))
        assertEquals(1, findings("import java.text.NumberFormat\nfun f() = NumberFormat.getNumberInstance()"))
    }

    @Test
    fun `accepts the injected clock and its zone`() {
        val code =
            """
            import java.time.Clock
            import java.time.LocalDate
            import java.time.Instant
            fun f(clock: Clock) = LocalDate.now(clock) to Instant.now(clock) to clock.zone
            """
                .trimIndent()
        assertEquals(0, findings(code))
    }

    @Test
    fun `accepts a fixed zone and an explicit locale`() {
        val code =
            """
            import java.time.format.DateTimeFormatter
            import java.time.format.FormatStyle
            import java.text.NumberFormat
            import java.util.Locale
            fun f(locale: Locale) = listOf(
                java.time.ZoneId.of("Europe/Lisbon"),
                Locale.UK,
                DateTimeFormatter.ofPattern("EEE", locale),
                DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale),
                NumberFormat.getIntegerInstance(locale),
            )
            """
                .trimIndent()
        assertEquals(0, findings(code))
    }
}
