import XCTest

/// Replay (ADR 39) with real taps on an iPhone: in, a step, the range, the one-row bar, live beside a
/// country, and back. Needs the local API (see `MapMarkerAccessibilityTests`); skipped without it. What
/// the events were then is `ShieldCoreTests`' to check: this reads only the app's own words.
@MainActor
final class ReplayTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipIf(UIDevice.current.userInterfaceIdiom == .pad, "The iPhone's layout.")
        try XCTSkipUnless(MapMarkerAccessibilityTests.apiAnswers(), "No local API; see MapMarkerAccessibilityTests.")
    }

    private func launch(_ env: [String: String] = [:]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = env.merging(["SHIELD_RESET_FILTERS": "1", "SHIELD_REGION": "48,10,25,30"]) { a, _ in a }
        app.launch()
        return app
    }

    private func status(_ app: XCUIApplication) -> XCUIElement {
        app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Replay · '")).firstMatch
    }

    private func wait(for element: XCUIElement, toStopSaying words: String) {
        let changed = expectation(for: NSPredicate(format: "label != %@", words), evaluatedWith: element)
        wait(for: [changed], timeout: 15)
    }

    func testInAStepAndBackToLive() {
        let app = launch()
        let replay = app.switches["Replay"] // a toggle button
        XCTAssertTrue(replay.waitForExistence(timeout: 20))
        XCTAssertFalse(app.buttons["Back to live"].exists)
        replay.tap()

        let status = status(app)
        XCTAssertTrue(status.waitForExistence(timeout: 15))
        XCTAssertTrue(app.sliders["Replay time"].exists)
        XCTAssertFalse(app.buttons["1 hour later"].isEnabled, "the newest frame has nothing later")
        let newest = status.label
        app.buttons["1 hour earlier"].tap()
        wait(for: status, toStopSaying: newest)
        XCTAssertTrue(app.buttons["1 hour later"].isEnabled)

        app.buttons["Replay range, 24 h"].tap()
        XCTAssertTrue(app.buttons["10 minutes earlier"].waitForExistence(timeout: 5))

        // Only the places are left in the menu.
        app.buttons["Layers"].tap()
        XCTAssertTrue(app.buttons["Historic sites"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Armed conflicts"].exists || app.buttons["Live flights"].exists)
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.6)).tap()
        XCTAssertTrue(app.buttons["Historic sites"].waitForNonExistence(timeout: 5))

        app.buttons["Back to live"].tap()
        XCTAssertTrue(status.waitForNonExistence(timeout: 5))
        XCTAssertFalse(app.sliders["Replay time"].exists)
    }

    func testASlideMovesTheMapInTime() {
        let app = launch(["SHIELD_REPLAY": "quarter"])
        let status = status(app)
        XCTAssertTrue(status.waitForExistence(timeout: 20))
        let newest = status.label
        app.sliders["Replay time"].adjust(toNormalizedSliderPosition: 0.5)
        wait(for: status, toStopSaying: newest)
        XCTAssertTrue(app.buttons["6 hours later"].isEnabled)
    }

    func testOneRowWithTheSheetUpAndLiveBesideACountry() {
        let app = launch(["SHIELD_REPLAY": "week:30", "SHIELD_SHEET": "medium"])
        let status = status(app)
        XCTAssertTrue(status.waitForExistence(timeout: 20))
        XCTAssertTrue(app.buttons["1 hour earlier"].exists && app.buttons["Back to live"].exists)
        XCTAssertFalse(app.sliders["Replay time"].exists)
        let held = status.label

        let search = app.textFields.firstMatch
        search.tap()
        search.typeText("Portugal")
        let portugal = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Portugal'")).firstMatch
        XCTAssertTrue(portugal.waitForExistence(timeout: 10))
        portugal.tap()
        // A country's page says how things are now, and so does the map beside it.
        XCTAssertTrue(app.buttons["Back to live"].waitForNonExistence(timeout: 10))

        app.buttons["Close Portugal"].tap()
        XCTAssertTrue(status.waitForExistence(timeout: 15), "replay picks up where it was")
        XCTAssertEqual(status.label, held)
    }
}
