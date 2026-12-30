plugins {
    id("shield.core")
    id("shield.compose")
    id("shield.device-test")
}

// Sample events for the tests on the JVM and those on a device.
android.sourceSets { listOf("test", "androidTest").forEach { getByName(it).kotlin.directories.add("src/test/shared") } }

dependencies {
    api(project(":core:model"))
    implementation(project(":core:designsystem"))
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.maplibre)
}
