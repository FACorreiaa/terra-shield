plugins {
    id("shield.core")
    id("shield.compose")
    id("shield.screenshot")
}

dependencies {
    api(project(":core:model"))
    testImplementation(project(":core:screenshot"))
    testImplementation(libs.kotlinx.serialization.json)
}

// TokensTest compares the generated Kotlin with its source.
val tokens = rootProject.file("../design/tokens.json")

tasks.withType<Test>().configureEach {
    inputs.file(tokens).withPathSensitivity(PathSensitivity.NONE)
    systemProperty("shield.tokens", tokens.relativeTo(projectDir).path)
}
