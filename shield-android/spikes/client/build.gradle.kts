import com.fasterxml.jackson.databind.JsonNode
import com.fasterxml.jackson.databind.node.ArrayNode
import com.fasterxml.jackson.databind.node.ObjectNode
import com.fasterxml.jackson.dataformat.yaml.YAMLMapper
import org.openapitools.generator.gradle.plugin.tasks.GenerateTask

plugins {
    `java-library`
    alias(libs.plugins.kotlin.jvm)
    alias(libs.plugins.kotlin.serialization)
    alias(libs.plugins.openapi.generator)
}

kotlin { jvmToolchain(21) }

val contract = rootProject.layout.projectDirectory.file("../../backend/api/openapi.yaml")
val fixtures = rootProject.layout.projectDirectory.dir("../../fixtures/api")
val normalizedSpec = layout.buildDirectory.file("normalized/openapi.yaml")
val generatedDir = layout.buildDirectory.dir("generated/openapi")

/** Rewrites what the generator can't read, and fails when the contract has something new to decide on. */
val normalizeSpec by tasks.registering {
    val input = contract
    val output = normalizedSpec
    // Event streams are read by hand; the rest are for operators.
    val excluded = setOf("streamEvents", "askAgent", "getMetrics", "getOpenAPI", "getLive", "getReady")
    val expectedOperations = 15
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
            item.fieldNames().asSequence().filter { it in methods }.toList().forEach { method ->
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
        if (kept.size != expectedOperations) {
            throw GradleException("normalizeSpec: ${kept.size} operations, expected $expectedOperations: $kept")
        }

        fun resolve(schema: JsonNode): JsonNode =
            schema.get("\$ref")?.let { schemas.path(it.asText().substringAfterLast('/')) } ?: schema

        fun union(node: ObjectNode) {
            val options = (node.get("anyOf") as ArrayNode).map(::resolve)
            val types = options.map { it.path("type").asText() }.toSet()
            node.remove("anyOf")
            when {
                types == setOf("string") && options.any { it.has("enum") } && options.any { !it.has("enum") } ->
                    node.put("type", "string")
                types == setOf("object") -> node.put("type", "object")
                else -> throw GradleException("normalizeSpec: unhandled anyOf: $options")
            }
        }

        fun walk(node: JsonNode) {
            if (node is ObjectNode) {
                if (node.get("anyOf") is ArrayNode) union(node)
                // The generator can't mix named and free fields (AgentAction), so such an object is free as a whole.
                if (node.path("type").asText() == "object" && node.path("additionalProperties").asBoolean(false)) {
                    node.remove(listOf("additionalProperties", "properties", "required"))
                }
                // It also writes a wrong default for a `number` parameter. The server has the defaults: send none.
                if (node.has("in") && node.has("schema")) (node.get("schema") as? ObjectNode)?.remove("default")
            }
            node.forEach(::walk)
        }
        walk(root)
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
        packageName.set("com.fernandocorreia.shield.spike.api")
        apiPackage.set("com.fernandocorreia.shield.spike.api.endpoint")
        modelPackage.set("com.fernandocorreia.shield.spike.api.model")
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

dependencies {
    api(project(":logic"))
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.retrofit)
    implementation(libs.retrofit.kotlinx.serialization)
    implementation(libs.okhttp)
    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testImplementation(libs.mockwebserver)
    testImplementation(libs.okhttp.sse)
    testRuntimeOnly(libs.junit.platform.launcher)
}

tasks.test {
    useJUnitPlatform()
    inputs.dir(fixtures)
    systemProperty("fixtures", fixtures.asFile.absolutePath)
}

tasks.register<JavaExec>("probeStream") {
    description = "Prints what a running API's stream sends for two minutes: -Pbase=http://localhost:8080"
    classpath = sourceSets.main.get().runtimeClasspath
    mainClass = "com.fernandocorreia.shield.spike.stream.StreamProbeKt"
    args(providers.gradleProperty("base").getOrElse("http://localhost:8080"))
}
