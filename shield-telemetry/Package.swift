// swift-tools-version:6.2

import PackageDescription

/// Crash reports (Sentry) and anonymous app-open counts (PostHog) for the Apple app (S3.10,
/// ADR 24). Both are off unless a release build carries their keys; see `Telemetry`.
///
/// PostHog is built without its default traits: no session replay, no crash reporter of its
/// own (Sentry is the one, and two would fight over the signal handlers), no surveys. A trait
/// left out is code that is not in the app, not a switch someone can turn on later.
let package = Package(
    name: "shield-telemetry",
    platforms: [.macOS(.v15), .iOS(.v18)],
    products: [
        .library(name: "ShieldTelemetry", targets: ["ShieldTelemetry"]),
    ],
    dependencies: [
        .package(url: "https://github.com/getsentry/sentry-cocoa", from: "9.37.1"),
        .package(url: "https://github.com/PostHog/posthog-ios", from: "4.6.1", traits: []),
    ],
    targets: [
        .target(
            name: "ShieldTelemetry",
            dependencies: [
                .product(name: "Sentry", package: "sentry-cocoa"),
                .product(name: "PostHog", package: "posthog-ios"),
            ]
        ),
        .testTarget(name: "ShieldTelemetryTests", dependencies: ["ShieldTelemetry"]),
    ]
)
