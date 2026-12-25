import com.fasterxml.jackson.databind.JsonNode
import com.fasterxml.jackson.databind.node.ArrayNode
import com.fasterxml.jackson.databind.node.ObjectNode
import com.fasterxml.jackson.dataformat.yaml.YAMLMapper
import dev.detekt.gradle.Detekt
import org.openapitools.generator.gradle.plugin.tasks.GenerateTask

plugins {
    // Not shield.core.jvm: generated classes fail explicit API mode.
    id("shield.kotlin.jvm")
    alias(libs.plugins.kotlin.serialization)
    alias(libs.plugins.openapi.generator)
}

val contract = rootProject.layout.projectDirectory.file("../backend/api/openapi.yaml")
val fixtures = rootProject.layout.projectDirectory.dir("../fixtures/api")
val normalizedSpec = layout.buildDirectory.file("normalized/openapi.yaml")
val generatedDir = layout.buildDirectory.dir("generated/openapi")

/**
 * What today's contract holds. Another number means it changed: look at what is new, then correct the number here.
 * `open enums` are strings that may hold a value we don't know, `unions` are objects of several shapes, and `free
 * objects` have fields the contract doesn't name.
 */
val expectedSites = mapOf("operations" to 15, "open enums" to 4, "unions" to 2, "free objects" to 4)

/** Rewrites what the generator can't read, and fails when the contract has something new to decide on. */
val normalizeSpec by tasks.registering {
    val input = contract
    val output = normalizedSpec
    // Event streams are read by hand; the rest are for operators.
    val excluded = setOf("streamEvents", "askAgent", "getMetrics", "getOpenAPI", "getLive", "getReady")
    val expected = expectedSites
    inputs.file(input)
    outputs.file(output)
    doLast {
        val raw = input.asFile.readText()
        Regex("""(?mi)^\s+(on|off|yes|no|y|n):""").find(raw)?.let {
            throw GradleException("normalizeSpec: YAML 1.1 reads key '${it.groupValues[1]}' as a boolean; quote it")
        }
        val mapper = YAMLMapper()
        val root = mapper.readTree(raw) as ObjectNode
        val schemas = root.path("components").path("schemas")

        val methods = setOf("get", "put", "post", "patch", "delete", "head", "options")
        val kept = mutableListOf<String>()
        val removed = mutableSetOf<String>()
        val paths = root.get("paths") as ObjectNode
        paths.fieldNames().asSequence().toList().forEach { path ->
            val item = paths.get(path) as ObjectNode
            item
                .fieldNames()
                .asSequence()
                .filter { it in methods }
                .toList()
                .forEach { method ->
                    val id = item.get(method).path("operationId").asText()
                    if (id in excluded) {
                        item.remove(method)
                        removed += id
                    } else {
                        kept += id
                    }
                }
            if (item.fieldNames().asSequence().none { it in methods }) paths.remove(path)
        }
        if (removed != excluded) throw GradleException("normalizeSpec: not in the contract: ${excluded - removed}")
        val sites = mutableMapOf("operations" to kept.size)
        fun count(what: String) = sites.merge(what, 1, Int::plus)

        fun resolve(schema: JsonNode): JsonNode =
            schema.get("\$ref")?.let { schemas.path(it.asText().substringAfterLast('/')) } ?: schema

        fun union(node: ObjectNode) {
            val options = (node.get("anyOf") as ArrayNode).map(::resolve)
            val types = options.map { it.path("type").asText() }.toSet()
            node.remove("anyOf")
            when {
                types == setOf("string") && options.any { it.has("enum") } && options.any { !it.has("enum") } -> {
                    node.put("type", "string")
                    count("open enums")
                }
                types == setOf("object") -> {
                    node.put("type", "object")
                    count("unions")
                }
                else -> throw GradleException("normalizeSpec: unhandled anyOf: $options")
            }
        }

        fun walk(node: JsonNode) {
            if (node is ObjectNode) {
                if (node.get("anyOf") is ArrayNode) union(node)
                // The generator can't mix named and free fields (AgentAction), so such an object is free as a whole.
                if (node.path("type").asText() == "object" && node.path("additionalProperties").asBoolean(false)) {
                    node.remove(listOf("additionalProperties", "properties", "required"))
                    count("free objects")
                }
                // It also writes a wrong default for a `number` parameter. The server has the defaults: send none.
                if (node.has("in") && node.has("schema")) (node.get("schema") as? ObjectNode)?.remove("default")
            }
            node.forEach(::walk)
        }
        walk(root)
        expected.forEach { (what, number) ->
            if (sites[what] != number) {
                throw GradleException("normalizeSpec: ${sites[what] ?: 0} $what, expected $number")
            }
        }
        output.get().asFile.apply { parentFile.mkdirs() }.writeText(mapper.writeValueAsString(root))
    }
}

val generateClient by
    tasks.registering(GenerateTask::class) {
        dependsOn(normalizeSpec)
        generatorName.set("kotlin")
        library.set("jvm-retrofit2")
        inputSpec.set(normalizedSpec)
        outputDir.set(generatedDir)
        cleanupOutput.set(true) // or a schema that is gone leaves its class behind
        packageName.set("com.fernandocorreia.shield.core.api")
        apiPackage.set("com.fernandocorreia.shield.core.api.endpoint")
        modelPackage.set("com.fernandocorreia.shield.core.api.model")
        modelNameSuffix.set("Dto")
        generateApiTests.set(false)
        generateModelTests.set(false)
        generateApiDocumentation.set(false)
        generateModelDocumentation.set(false)
        ignoreFileOverride.set(layout.projectDirectory.file("openapi-generator-ignore").asFile.absolutePath)
        enumNameMappings.set(mapOf("" to "EMPTY", "unknown_default_open_api" to "UNKNOWN"))
        typeMappings.set(
            mapOf(
                "DateTime" to "java.time.Instant",
                "UUID" to "kotlin.String",
                "AnyType" to "JsonElement",
                "object" to "JsonObject",
                "number" to "kotlin.Double",
                "URI" to "kotlin.String",
            )
        )
        importMappings.set(
            mapOf(
                "JsonElement" to "kotlinx.serialization.json.JsonElement",
                "JsonObject" to "kotlinx.serialization.json.JsonObject",
            )
        )
        configOptions.set(
            mapOf(
                "serializationLibrary" to "kotlinx_serialization",
                "useCoroutines" to "true",
                "enumUnknownDefaultCase" to "true",
                "enumPropertyNaming" to "UPPERCASE",
                "dateLibrary" to "java8",
                "sourceFolder" to "src/main/kotlin",
                "omitGradleWrapper" to "true",
                "omitGradlePluginVersions" to "true",
            )
        )
    }

sourceSets.main { kotlin.srcDir(files(generatedDir.map { it.dir("src/main/kotlin") }).builtBy(generateClient)) }

tasks.withType<Detekt>().configureEach { exclude { it.file.absolutePath.contains("/build/") } }

dependencies {
    api(libs.kotlinx.serialization.json)
    api(libs.retrofit)
    implementation(libs.okhttp)
}

tasks.test {
    val models = generatedDir.map { it.dir("src/main/kotlin/com/fernandocorreia/shield/core/api") }
    inputs.dir(fixtures)
    inputs.files(files(models).builtBy(generateClient))
    systemProperty("fixtures", fixtures.asFile.absolutePath)
    systemProperty("generated", models.get().asFile.absolutePath)
}
