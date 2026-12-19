import Foundation

/// What a build carries for crash reports and app-open counts, read from its Info.plist.
///
/// The values arrive as build settings (`SENTRY_DSN`, `POSTHOG_PROJECT_TOKEN`, `POSTHOG_HOST`,
/// `TELEMETRY_ENVIRONMENT`) that only the release lanes pass, from CI secrets; nothing is in the
/// repository. A build without them (Debug, a fresh clone, a pull request's CI) has empty
/// strings here, and each service whose value is missing or malformed stays off.
public struct TelemetrySettings: Equatable, Sendable {
    /// Info.plist keys (`shield-apple/Config/Shield-Info.plist`).
    public enum Key {
        public static let sentryDSN = "ShieldSentryDSN"
        public static let postHogToken = "ShieldPostHogToken"
        public static let postHogHost = "ShieldPostHogHost"
        public static let environment = "ShieldTelemetryEnvironment"
    }

    /// PostHog's EU ingestion host: the project lives in the EU region.
    public static let defaultPostHogHost = URL(string: "https://eu.i.posthog.com")!

    /// Sentry's client key, or nil: crash reports off.
    public let sentryDSN: String?
    /// PostHog's project token (a public client key), or nil: app-open counts off.
    public let postHogToken: String?
    public let postHogHost: URL
    /// "beta" (TestFlight) or "production" (App Store), so beta crashes are told apart.
    public let environment: String

    public init(sentryDSN: String?, postHogToken: String?, postHogHost: URL = Self.defaultPostHogHost,
                environment: String = "production") {
        self.sentryDSN = sentryDSN
        self.postHogToken = postHogToken
        self.postHogHost = postHogHost
        self.environment = environment
    }

    /// Everything off.
    public static let off = TelemetrySettings(sentryDSN: nil, postHogToken: nil)

    /// Reads `info` (the bundle's Info.plist). Everything is off under XCTest, which `process`
    /// shows: unit tests run inside the app, and UI tests use Debug builds, which have no keys.
    public init(info: [String: Any], process: [String: String]) {
        guard process["XCTestConfigurationFilePath"] == nil else {
            self = .off
            return
        }
        func value(_ key: String) -> String? {
            let s = (info[key] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            // An unset build setting can survive as its own `$(NAME)`.
            return s.isEmpty || s.hasPrefix("$(") ? nil : s
        }
        self.init(
            sentryDSN: value(Key.sentryDSN).flatMap(Self.validDSN),
            postHogToken: value(Key.postHogToken).flatMap { $0.hasPrefix("phc_") ? $0 : nil },
            postHogHost: value(Key.postHogHost).flatMap(Self.validHost) ?? Self.defaultPostHogHost,
            environment: value(Key.environment) ?? "production"
        )
    }

    /// A DSN is `https://<key>@<host>/<project>`. Anything else is a broken value, such as one
    /// cut at `//` by an xcconfig file, which reads the rest of the line as a comment.
    static func validDSN(_ s: String) -> String? {
        guard let url = URL(string: s), url.scheme == "https", url.user?.isEmpty == false,
              url.host?.isEmpty == false, url.path.count > 1
        else { return nil }
        return s
    }

    /// An http(s) URL with a host. Plain http is for a stub on this Mac only.
    static func validHost(_ s: String) -> URL? {
        guard let url = URL(string: s), ["https", "http"].contains(url.scheme ?? ""),
              url.host?.isEmpty == false
        else { return nil }
        return url
    }
}
