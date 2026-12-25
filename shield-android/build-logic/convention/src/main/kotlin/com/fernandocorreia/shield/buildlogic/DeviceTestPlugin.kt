package com.fernandocorreia.shield.buildlogic

import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.kotlin.dsl.dependencies

/** Tests in `src/androidTest`, for what only a real device or emulator can show. CI does not run them. */
class DeviceTestPlugin : Plugin<Project> {
    override fun apply(target: Project) =
        with(target) {
            androidCommon().defaultConfig.testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
            dependencies {
                add("androidTestImplementation", platform(lib("compose-bom")))
                add("androidTestImplementation", lib("compose-ui-test-junit4"))
                add("androidTestImplementation", lib("androidx-test-ext-junit"))
            }
        }
}
