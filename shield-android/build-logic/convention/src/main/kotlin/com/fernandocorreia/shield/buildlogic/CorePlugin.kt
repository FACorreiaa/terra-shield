package com.fernandocorreia.shield.buildlogic

import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.kotlin.dsl.getByType
import org.jetbrains.kotlin.gradle.dsl.KotlinProjectExtension

/** An Android library under `core/` with explicit API mode. */
class CorePlugin : Plugin<Project> {
    override fun apply(target: Project) =
        with(target) {
            pluginManager.apply("shield.android.library")
            extensions.getByType<KotlinProjectExtension>().explicitApi()
        }
}

/** A pure-Kotlin module under `core/` with explicit API mode. */
class CoreJvmPlugin : Plugin<Project> {
    override fun apply(target: Project) =
        with(target) {
            pluginManager.apply("shield.kotlin.jvm")
            extensions.getByType<KotlinProjectExtension>().explicitApi()
        }
}
