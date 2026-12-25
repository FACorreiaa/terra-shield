plugins {
    id("shield.core")
    id("shield.compose")
}

dependencies { testImplementation(libs.kotlinx.serialization.json) }

// TokensTest compares the generated Kotlin with its source.
val tokens = rootProject.file("../design/tokens.json")

tasks.withType<Test>().configureEach {
    inputs.file(tokens).withPathSensitivity(PathSensitivity.NONE)
    systemProperty("shield.tokens", tokens.relativeTo(projectDir).path)
}
