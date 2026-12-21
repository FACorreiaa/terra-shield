import XCTest

/// Front line changes (ADR 43) against a local stub of the API that lists VIINA: production keeps
/// the layer off, and without a server listing it the switch doesn't exist. Runs only when the
/// runner is told one is up (`TEST_RUNNER_FRONT_STUB=1 xcodebuild test …`), so CI skips it.
@MainActor
final class FrontLineTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipUnless(ProcessInfo.processInfo.environment["FRONT_STUB"] == "1",
                          "Needs a local API that lists viina on the Debug address.")
    }

    private func launch() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = ["SHIELD_RESET_FILTERS": "1", "SHIELD_FRONT_LINE": "1",
                                 "SHIELD_REGION": "48.3,37.2,4.5,6"]
        app.launch()
        return app
    }

    private func key(_ app: XCUIApplication) -> XCUIElement {
        app.staticTexts["Front line changes (Ukraine)"].firstMatch
    }

    func testTheSliderStepsADayAndTheSwitchTakesTheLayerAway() {
        let app = launch()
        XCTAssertTrue(key(app).waitForExistence(timeout: 30), "the layer's key")
        let earlier = app.buttons["A day earlier"], later = app.buttons["A day later"]
        XCTAssertTrue(earlier.waitForExistence(timeout: 20), "the day slider")
        // The newest day is chosen: a day later goes nowhere.
        XCTAssertFalse(later.isEnabled)
        earlier.tap()
        XCTAssertTrue(later.isEnabled)
        add(screenshot("front-line-a-day-earlier"))

        let layers = app.buttons["Layers"]
        layers.tap()
        let toggle = app.buttons["Front line changes (Ukraine)"]
        XCTAssertTrue(toggle.waitForExistence(timeout: 5), "the layer's switch")
        toggle.tap()
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).tap()
        XCTAssertTrue(earlier.waitForNonExistence(timeout: 5), "the slider left with the layer")
        XCTAssertTrue(key(app).waitForNonExistence(timeout: 5), "the key left with the layer")
    }

    private func screenshot(_ name: String) -> XCTAttachment {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        return shot
    }
}
