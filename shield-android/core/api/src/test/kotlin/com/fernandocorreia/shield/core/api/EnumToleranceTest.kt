package com.fernandocorreia.shield.core.api

import java.io.File
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.serializer
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

/** A newer server may answer with a value this build doesn't know. It must never fail a whole answer. */
class EnumToleranceTest {
    /** Only sent, never read. */
    private val queryOnly = setOf("HistoricApi\$KindListHistoricSites")

    private val enums: List<Class<*>> =
        File(System.getProperty("generated"))
            .walk()
            .filter { it.extension == "kt" && (it.parentFile.name == "model" || it.parentFile.name == "endpoint") }
            .map {
                Class.forName("com.fernandocorreia.shield.core.api.${it.parentFile.name}.${it.nameWithoutExtension}")
            }
            .flatMap { listOf(it) + it.declaredClasses }
            .filter { it.isEnum }
            .toList()

    private fun Class<*>.shortName() = name.substringAfterLast('.')

    @Test
    fun `an unknown value reads as UNKNOWN in every enum`() {
        assertTrue(enums.size >= 15, "found only ${enums.map { it.shortName() }}")
        val failing =
            enums
                .filter { enum ->
                    @Suppress("UNCHECKED_CAST") val serializer = serializer(enum) as KSerializer<Any>
                    val read = runCatching {
                        ApiJson.tolerant.decodeFromJsonElement(serializer, JsonPrimitive("something_new"))
                    }
                    (read.getOrNull() as? Enum<*>)?.name != "UNKNOWN"
                }
                .map { it.shortName() }
        assertEquals(queryOnly, failing.toSet())
    }
}
