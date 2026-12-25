plugins {
    id("shield.core")
    id("shield.hilt")
    alias(libs.plugins.kotlin.serialization)
}

val fixtures = rootProject.layout.projectDirectory.dir("../fixtures/api")

dependencies {
    api(project(":core:api"))
    api(project(":core:model"))
    api(project(":core:network"))
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    testImplementation(libs.mockwebserver)
    testImplementation(libs.okhttp)
    testImplementation(libs.retrofit)
    testImplementation(libs.retrofit.kotlinx.serialization)
}

tasks.withType<Test>().configureEach {
    inputs.dir(fixtures)
    systemProperty("fixtures", fixtures.asFile.absolutePath)
}
