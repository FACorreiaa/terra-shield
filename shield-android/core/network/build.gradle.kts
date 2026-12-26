plugins {
    id("shield.core")
    id("shield.hilt")
}

val fixtures = rootProject.layout.projectDirectory.dir("../fixtures/api")

dependencies {
    api(project(":core:api"))
    api(project(":core:model"))
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.retrofit)
    implementation(libs.retrofit.kotlinx.serialization)
    testImplementation(libs.mockwebserver)
    testImplementation(libs.okhttp.sse)
}

tasks.withType<Test>().configureEach {
    inputs.dir(fixtures)
    systemProperty("fixtures", fixtures.asFile.absolutePath)
}
