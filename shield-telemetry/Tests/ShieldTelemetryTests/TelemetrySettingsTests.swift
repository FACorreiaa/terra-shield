import Foundation
@testable import ShieldTelemetry
import Testing

@Suite struct TelemetrySettingsTests {
    // Shaped like real values; neither is a key of any project.
    let dsn = "https://0123456789abcdef@o1.ingest.de.sentry.io/42"
    let token = "phc_example0000000000000000000000000000000000"

    func settings(_ info: [String: Any], process: [String: String] = [:]) -> TelemetrySettings {
        TelemetrySettings(info: info, process: process)
    }

    @Test func aBuildWithKeysTurnsBothOn() {
        let s = settings([TelemetrySettings.Key.sentryDSN: dsn, TelemetrySettings.Key.postHogToken: token,
                          TelemetrySettings.Key.environment: "beta"])
        #expect(s.sentryDSN == dsn)
        #expect(s.postHogToken == token)
        #expect(s.postHogHost == TelemetrySettings.defaultPostHogHost)
        #expect(s.environment == "beta")
    }

    @Test func aBuildWithoutKeysIsOff() {
        // Debug and pull-request builds: the build settings are unset, so the plist has "".
        let s = settings([TelemetrySettings.Key.sentryDSN: "", TelemetrySettings.Key.postHogToken: "",
                          TelemetrySettings.Key.postHogHost: "", TelemetrySettings.Key.environment: ""])
        #expect(s == TelemetrySettings(sentryDSN: nil, postHogToken: nil))
        #expect(settings([:]) == .off)
    }

    @Test func anUnexpandedSettingIsOff() {
        let s = settings([TelemetrySettings.Key.sentryDSN: "$(SENTRY_DSN)",
                          TelemetrySettings.Key.postHogToken: "$(POSTHOG_PROJECT_TOKEN)"])
        #expect(s == .off)
    }

    @Test func testsTurnEverythingOff() {
        let s = settings([TelemetrySettings.Key.sentryDSN: dsn, TelemetrySettings.Key.postHogToken: token],
                         process: ["XCTestConfigurationFilePath": "/tmp/x.xctestconfiguration"])
        #expect(s == .off)
    }

    @Test(arguments: ["https:", "https://o1.ingest.de.sentry.io/42", "http://key@o1.ingest.sentry.io/42",
                      "https://key@o1.ingest.sentry.io", "not a url"])
    func aBrokenDSNIsOff(_ broken: String) {
        // "https:" is what an xcconfig makes of a DSN: it reads `//...` as a comment.
        #expect(settings([TelemetrySettings.Key.sentryDSN: broken]).sentryDSN == nil)
    }

    @Test func aTokenThatIsNotAProjectTokenIsOff() {
        // A personal API key (phx_) must never ship in an app.
        #expect(settings([TelemetrySettings.Key.postHogToken: "phx_secret"]).postHogToken == nil)
    }

    @Test func theHostCanPointAtALocalStub() {
        let s = settings([TelemetrySettings.Key.postHogHost: "http://127.0.0.1:8765"])
        #expect(s.postHogHost == URL(string: "http://127.0.0.1:8765"))
        #expect(settings([TelemetrySettings.Key.postHogHost: "https:"]).postHogHost
            == TelemetrySettings.defaultPostHogHost)
    }
}
