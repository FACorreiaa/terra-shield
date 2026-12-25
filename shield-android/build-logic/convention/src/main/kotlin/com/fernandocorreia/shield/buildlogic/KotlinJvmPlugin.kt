package com.fernandocorreia.shield.buildlogic

import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.tasks.Exec
import org.gradle.api.tasks.SourceSetContainer
import org.gradle.api.tasks.testing.Test
import org.gradle.kotlin.dsl.dependencies
import org.gradle.kotlin.dsl.getByType
import org.gradle.kotlin.dsl.named
import org.gradle.kotlin.dsl.register
import org.gradle.kotlin.dsl.withType

/** Lint's NewApi for the modules Lint does not read: they compile against the JDK, which has more than minSdk. */
private fun Project.checkApiLevel() {
    val classes = extensions.getByType<SourceSetContainer>().named("main").map { it.output.classesDirs }
    val check =
        tasks.register<Exec>("checkApiLevel") {
            description = "Fails when the module calls a Java or Android API that minSdk does not have."
            group = "verification"
            workingDir = rootDir
            inputs.files(classes)
            val folders = files(classes)
            argumentProviders.add { folders.files.map { it.path } }
            commandLine("python3", "tools/check_api_level.py", MIN_SDK)
        }
    tasks.named("check") { dependsOn(check) }
}

class KotlinJvmPlugin : Plugin<Project> {
    override fun apply(target: Project) =
        with(target) {
            pluginManager.apply("org.jetbrains.kotlin.jvm")
            pluginManager.apply("shield.quality")
            configureKotlin()
            dependencies {
                add("testImplementation", platform(lib("junit-bom")))
                add("testImplementation", lib("junit-jupiter"))
                add("testRuntimeOnly", lib("junit-platform-launcher"))
            }
            tasks.withType<Test>().configureEach { useJUnitPlatform() }
            limitTestTime()
            checkApiLevel()
        }
}
