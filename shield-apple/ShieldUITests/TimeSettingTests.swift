import XCTest

/// Times on the device's clock by default, UTC from Settings (owner, 2026-12-16). Runs in a
/// half-hour zone: in UTC, both choices would read the same. Needs the local API (see
/// `MapMarkerAccessibilityTests`); skipped without it.
@MainActor
final class TimeSettingTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipUnless(MapMarkerAccessibilityTests.apiAnswers(), "No local API; see MapMarkerAccessibilityTests.")
    }

    func testSettingsSwitchesTheClockToUTC() throws {
        let app = XCUIApplication()
        app.launchEnvironment = ["TZ": "Asia/Kolkata", "SHIELD_RESET_FILTERS": "1", "SHIELD_REPLAY": "day:3"]
        app.launch()
        let replaying = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS 'Replay · '")).firstMatch
        XCTAssertTrue(replaying.waitForExistence(timeout: 30))
        XCTAssertFalse(replaying.label.contains("UTC"), "local by default: \(replaying.label)")

        // The sheet header's gear on iPhone, the sidebar's row on iPad: both are "Settings".
        let gear = app.buttons["Settings"].firstMatch
        XCTAssertTrue(gear.waitForExistence(timeout: 10))
        gear.tap()
        let utc = app.buttons["UTC"]
        XCTAssertTrue(utc.waitForExistence(timeout: 10))
        utc.tap()
        app.buttons["Done"].tap()

        let utcLine = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS 'Replay · ' AND label CONTAINS 'UTC'")).firstMatch
        XCTAssertTrue(utcLine.waitForExistence(timeout: 10), "UTC once chosen")

        // Back to local, so the next run starts from the default.
        gear.tap()
        XCTAssertTrue(app.buttons["Local time"].waitForExistence(timeout: 10))
        app.buttons["Local time"].tap()
        app.buttons["Done"].tap()
    }
}
