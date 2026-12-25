package com.fernandocorreia.shield.detekt

import dev.detekt.api.Config
import dev.detekt.api.Entity
import dev.detekt.api.Finding
import dev.detekt.api.Rule
import org.jetbrains.kotlin.psi.KtCallExpression
import org.jetbrains.kotlin.psi.KtCallableReferenceExpression
import org.jetbrains.kotlin.psi.KtDotQualifiedExpression
import org.jetbrains.kotlin.psi.KtImportDirective

/**
 * Feature code reads the time, zone and language through the app: the injected `Clock` (or its `zone`) and the locale a
 * composable passes down (`appLocale()`). The device defaults make a screen differ between a phone, a test and CI, and
 * ignore the clock tests move. Reported:
 * - the device zone: `ZoneId.systemDefault()`, `TimeZone.getDefault()`, `TimeZone.currentSystemDefault()`;
 * - the system clock: `Clock.systemDefaultZone()`, `Clock.systemUTC()`, `Clock.system(...)`, `Clock.System.now()`,
 *   `System.currentTimeMillis()`, `Calendar.getInstance()`, `Date()`, and `now()` on the java.time types with no
 *   argument or with a zone in place of the clock;
 * - the device language: `Locale.getDefault()`, `LocaleList.getDefault()`, `Locale.current`, and formatters that fall
 *   back to it (`DateTimeFormatter.ofPattern(pattern)`, `ofLocalizedTime`/`Date`/`DateTime`, `SimpleDateFormat(...)`
 *   and `NumberFormat.get*Instance()` without a locale);
 * - member imports and callable references of any of these (`import java.time.ZoneId.systemDefault`, `LocalDate::now`).
 *
 * Matched by name: the `detekt` task runs without type resolution.
 */
class UseAppClock(config: Config) :
    Rule(config, "Use the injected Clock and the app's locale, never the device's zone, time or language.") {
    override fun visitDotQualifiedExpression(expression: KtDotQualifiedExpression) {
        super.visitDotQualifiedExpression(expression)
        val receiver = expression.receiverExpression.text.substringAfterLast('.')
        val message =
            when (val selector = expression.selectorExpression) {
                is KtCallExpression -> qualifiedCall(receiver, selector)
                else -> if (receiver == "Locale" && selector?.text == "current") LANGUAGE else null
            } ?: return
        if (message == LANGUAGE && localisedAfter(expression)) return
        report(Finding(Entity.from(expression), "`${expression.text}` reads the device: $message"))
    }

    /** `DateTimeFormatter.ofPattern(p).withLocale(locale)`: the default locale is replaced at once. */
    private fun localisedAfter(expression: KtDotQualifiedExpression): Boolean {
        val parent = expression.parent as? KtDotQualifiedExpression ?: return false
        return parent.receiverExpression == expression &&
            (parent.selectorExpression as? KtCallExpression)?.calleeExpression?.text == "withLocale"
    }

    override fun visitCallExpression(expression: KtCallExpression) {
        super.visitCallExpression(expression)
        if (expression.parent is KtDotQualifiedExpression) return
        val name = expression.calleeExpression?.text
        val args = expression.valueArguments.size
        val message =
            when {
                name == "Date" && args == 0 -> CLOCK
                name == "SimpleDateFormat" && args < 2 -> LANGUAGE
                else -> return
            }
        report(Finding(Entity.from(expression), "`${expression.text}` reads the device: $message"))
    }

    override fun visitImportDirective(importDirective: KtImportDirective) {
        super.visitImportDirective(importDirective)
        val path = importDirective.importPath?.pathStr ?: return
        val owner = path.substringBeforeLast('.').substringAfterLast('.')
        val member = path.substringAfterLast('.')
        if (WATCHED_MEMBERS[owner]?.contains(member) == true) {
            report(Finding(Entity.from(importDirective), "`$path` hides a device read; call it qualified."))
        }
    }

    override fun visitCallableReferenceExpression(expression: KtCallableReferenceExpression) {
        super.visitCallableReferenceExpression(expression)
        val owner = expression.receiverExpression?.text?.substringAfterLast('.') ?: return
        val member = expression.callableReference.text
        if (WATCHED_MEMBERS[owner]?.contains(member) == true) {
            report(Finding(Entity.from(expression), "`${expression.text}` reads the device: $CLOCK"))
        }
    }

    private fun qualifiedCall(receiver: String, call: KtCallExpression): String? {
        val name = call.calleeExpression?.text
        val args = call.valueArguments.map { it.text }
        return when {
            receiver == "ZoneId" && name == "systemDefault" -> ZONE
            receiver == "TimeZone" && name in setOf("getDefault", "currentSystemDefault") -> ZONE
            receiver == "Clock" && name in setOf("systemDefaultZone", "systemUTC", "system") -> CLOCK
            receiver == "System" && name in setOf("currentTimeMillis", "now") -> CLOCK
            receiver == "Calendar" && name == "getInstance" -> CLOCK
            receiver in CLOCKED && name == "now" && (args.isEmpty() || args.single().let(::isZone)) -> CLOCK
            else -> languageCall(receiver, name, args)
        }
    }

    private fun languageCall(receiver: String, name: String?, args: List<String>): String? =
        when {
            receiver in setOf("Locale", "LocaleList") && name == "getDefault" -> LANGUAGE
            receiver == "DateTimeFormatter" && name == "ofPattern" && args.size == 1 -> LANGUAGE
            receiver == "DateTimeFormatter" && name?.startsWith("ofLocalized") == true -> LANGUAGE
            receiver == "NumberFormat" && name?.endsWith("Instance") == true && args.isEmpty() -> LANGUAGE
            else -> null
        }

    /** A zone where the clock belongs: `ZoneOffset.UTC`, `ZoneId.of(...)`, `clock.zone`. */
    private fun isZone(argument: String): Boolean =
        argument.startsWith("ZoneId.") ||
            argument.startsWith("ZoneOffset.") ||
            argument.endsWith(".zone") ||
            argument.startsWith("java.time.ZoneId.") ||
            argument.startsWith("java.time.ZoneOffset.")

    private companion object {
        const val ZONE = "use the injected Clock's zone."
        const val CLOCK = "pass the injected Clock."
        const val LANGUAGE = "take the locale as a parameter, from the composable's appLocale()."

        val CLOCKED =
            setOf(
                "Instant",
                "LocalDate",
                "LocalDateTime",
                "LocalTime",
                "ZonedDateTime",
                "OffsetDateTime",
                "OffsetTime",
                "YearMonth",
                "Year",
                "MonthDay",
            )

        val WATCHED_MEMBERS: Map<String, Set<String>> =
            CLOCKED.associateWith { setOf("now") } +
                mapOf(
                    "ZoneId" to setOf("systemDefault"),
                    "TimeZone" to setOf("getDefault", "currentSystemDefault"),
                    "Clock" to setOf("systemDefaultZone", "systemUTC", "system"),
                    "System" to setOf("currentTimeMillis", "now"),
                    "Calendar" to setOf("getInstance"),
                    "Locale" to setOf("getDefault"),
                    "LocaleList" to setOf("getDefault"),
                )
    }
}
