import XCTest

/// Front line changes (ADR 43) against a local stub of the API that lists VIINA
/// (`python3 -I shield-apple/scripts/front-line-stub.py`): production keeps the layer off, and
/// without a server listing it the switch doesn't exist. Runs only when the runner is told one is
/// up (`TEST_RUNNER_FRONT_STUB=1 xcodebuild test …`), so CI skips it.
@MainActor
final class FrontLineTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipUnless(ProcessInfo.processInfo.environment["FRONT_STUB"] == "1",
                          "Needs a local API that lists viina on the Debug address.")
    }

    private func launch(_ env: [String: String] = [:]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = env.merging(["SHIELD_RESET_FILTERS": "1", "SHIELD_FRONT_LINE": "1",
                                             "SHIELD_REGION": "47.9,37.8,1.6,1.6"]) { a, _ in a }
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

    /// The headline opens the day; its rows and its close, with the sheet at half height.
    func testTheHeadlineOpensTheDay() {
        let app = launch(["SHIELD_SHEET": "medium"])
        let headline = headline(app, "4 places changed hands")
        XCTAssertTrue(headline.waitForExistence(timeout: 30), "the headline")
        XCTAssertGreaterThanOrEqual(headline.frame.height, 44)
        add(screenshot("front-line-headline"))
        headline.tap()

        XCTAssertTrue(title(app).waitForExistence(timeout: 5), "the day's detail")
        XCTAssertTrue(app.buttons["Stubivka"].waitForExistence(timeout: 20), "a named place is a button")
        add(screenshot("front-line-detail"))
        app.buttons["Stubivka"].tap()
        sleep(2) // the map moves
        XCTAssertTrue(title(app).exists, "showing a place keeps the day open")
        add(screenshot("front-line-place-centred"))

        // The slider moves the map, not the open day (owner, 2026-12-20).
        app.buttons["A day earlier"].tap()
        XCTAssertTrue(title(app).exists)
        app.buttons["Close"].tap()
        XCTAssertTrue(title(app).waitForNonExistence(timeout: 5))
        XCTAssertTrue(self.headline(app, "No places changed hands").waitForExistence(timeout: 5),
                      "the headline follows the slider")
    }

    /// From peek, a tap on a changed place lifts the sheet with its day; the event over it wins.
    func testATapOnAChangedPlaceOpensItsDayAndAMarkerOverItWins() {
        let app = launch()
        let marker = marker(app)
        XCTAssertFalse(headline(app, "4 places changed hands").exists, "at peek the strip keeps its one line")
        besideMarker(marker).tap()
        XCTAssertTrue(title(app).waitForExistence(timeout: 5), "a tap on a changed place")
        add(screenshot("front-line-tapped"))
        app.buttons["Close"].tap()
        XCTAssertTrue(title(app).waitForNonExistence(timeout: 5))

        marker.tap()
        XCTAssertTrue(app.staticTexts["Stub flood"].waitForExistence(timeout: 5), "the event opens")
        XCTAssertFalse(title(app).exists, "the marker wins over the place under it")
    }

    func testADoubleTapZoomsAndOpensNothing() {
        let app = launch()
        besideMarker(marker(app)).doubleTap()
        XCTAssertFalse(title(app).waitForExistence(timeout: 3), "a double tap opened the day")
    }

    /// The stub's event, in the middle of a large place that changed hands, once both are drawn.
    private func marker(_ app: XCUIApplication) -> XCUIElement {
        let marker = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS 'Stub flood'")).firstMatch
        XCTAssertTrue(marker.waitForExistence(timeout: 30), "the event's marker")
        XCTAssertTrue(app.buttons["A day earlier"].waitForExistence(timeout: 20), "the places are drawn")
        sleep(1)
        return marker
    }

    private func besideMarker(_ marker: XCUIElement) -> XCUICoordinate {
        marker.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).withOffset(CGVector(dx: -40, dy: 0))
    }

    private func headline(_ app: XCUIApplication, _ words: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", words)).firstMatch
    }

    private func title(_ app: XCUIApplication) -> XCUIElement {
        app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Changed hands, '")).firstMatch
    }

    private func screenshot(_ name: String) -> XCTAttachment {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        return shot
    }
}
