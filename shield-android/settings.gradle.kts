pluginManagement {
    includeBuild("build-logic")
    repositories {
        google()
        gradlePluginPortal()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "shield"

include(":app")

include(
    ":core:model",
    ":core:api",
    ":core:network",
    ":core:data",
    ":core:designsystem",
    ":core:map",
    ":core:screenshot",
)

include(":feature:monitor")

include(":detekt-rules")

project(":detekt-rules").projectDir = file("build-logic/detekt-rules")
