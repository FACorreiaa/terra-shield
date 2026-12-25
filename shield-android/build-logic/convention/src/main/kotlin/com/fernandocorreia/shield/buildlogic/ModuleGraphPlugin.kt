package com.fernandocorreia.shield.buildlogic

import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.artifacts.ProjectDependency
import org.gradle.api.provider.ListProperty
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.TaskAction
import org.gradle.kotlin.dsl.register

/**
 * `assertModuleGraph`: every dependency between modules must match a line in `ModuleGraph.kt`, and only `:core:map` may
 * declare MapLibre. Test, detekt and Lint configurations are not checked for edges between modules.
 */
class ModuleGraphPlugin : Plugin<Project> {
    override fun apply(target: Project) {
        check(target == target.rootProject) { "shield.module-graph is applied to the root project only" }
        val edges = target.provider {
            target.subprojects
                .flatMap { from ->
                    from.configurations
                        .filterNot { TEST_CONFIGURATION.containsMatchIn(it.name) }
                        .flatMap { it.dependencies.withType(ProjectDependency::class.java) }
                        .map { "${from.path} -> ${it.path}" }
                }
                .filterNot { edge -> edge.split(" -> ").let { it[0] == it[1] } }
                .distinct()
                .sorted()
        }
        val mapLibre = target.provider {
            target.subprojects
                .filter { module ->
                    module.configurations.any { c -> c.dependencies.any { it.group == MAPLIBRE_GROUP } }
                }
                .map { it.path }
        }
        target.tasks.register<AssertModuleGraphTask>("assertModuleGraph") {
            group = "verification"
            description = "Checks the dependencies between modules, and who sees MapLibre."
            this.edges.set(edges)
            this.mapLibre.set(mapLibre)
        }
    }

    private companion object {
        val TEST_CONFIGURATION = Regex("(?i)test|detekt|lint")
    }
}

abstract class AssertModuleGraphTask : DefaultTask() {
    @get:Input abstract val edges: ListProperty<String>

    @get:Input abstract val mapLibre: ListProperty<String>

    @TaskAction
    fun assertGraph() {
        val violations = moduleGraphViolations(edges.get()) + mapLibreViolations(mapLibre.get())
        if (violations.isNotEmpty())
            throw GradleException("Module graph (build-logic, ModuleGraph.kt):\n" + violations.joinToString("\n"))
        logger.lifecycle("Module graph OK: ${edges.get().size} edges")
    }
}
