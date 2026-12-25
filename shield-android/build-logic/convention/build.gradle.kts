plugins { `kotlin-dsl` }

group = "com.fernandocorreia.shield.buildlogic"

kotlin { jvmToolchain(21) }

dependencies {
    compileOnly(libs.android.gradle.plugin)
    compileOnly(libs.kotlin.gradle.plugin)
    compileOnly(libs.compose.compiler.gradle.plugin)
    compileOnly(libs.ksp.gradle.plugin)
    compileOnly(libs.hilt.gradle.plugin)
    compileOnly(libs.roborazzi.gradle.plugin)
    compileOnly(libs.spotless.gradle.plugin)
    compileOnly(libs.detekt.gradle.plugin)
    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testRuntimeOnly(libs.junit.platform.launcher)
}

tasks.test { useJUnitPlatform() }

gradlePlugin {
    plugins {
        fun add(id: String, impl: String) =
            register(id) {
                this.id = id
                implementationClass = "com.fernandocorreia.shield.buildlogic.$impl"
            }
        add("shield.android.application", "AndroidApplicationPlugin")
        add("shield.android.library", "AndroidLibraryPlugin")
        add("shield.kotlin.jvm", "KotlinJvmPlugin")
        add("shield.compose", "ComposePlugin")
        add("shield.hilt", "HiltPlugin")
        add("shield.screenshot", "ScreenshotPlugin")
        add("shield.device-test", "DeviceTestPlugin")
        add("shield.core", "CorePlugin")
        add("shield.core.jvm", "CoreJvmPlugin")
        add("shield.quality", "QualityPlugin")
        add("shield.module-graph", "ModuleGraphPlugin")
    }
}
