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

    /// The region puts the stub's event below the map's key, which would take the taps over it, and
    /// leaves part of its place to the right of the key, above a sheet at half height.
    private func launch(_ env: [String: String] = [:]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = env.merging(["SHIELD_RESET_FILTERS": "1", "SHIELD_FRONT_LINE": "1",
                                             "SHIELD_REGION": "48.05,37.6,0.8,0.8"]) { a, _ in a }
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
        // The system draws a floating sheet a little smaller, so 44 pt measures less there: compare
        // with a control known to be 44 pt.
        XCTAssertGreaterThanOrEqual(headline.frame.height, app.buttons["Settings"].frame.height - 0.5)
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

    /// From peek, a tap on a changed place lifts the sheet with its day.
    func testATapOnAChangedPlaceOpensItsDay() {
        let app = launch()
        let marker = marker(app)
        XCTAssertFalse(headline(app, "4 places changed hands").exists, "at peek the strip keeps its one line")
        besideMarker(marker).tap()
        XCTAssertTrue(title(app).waitForExistence(timeout: 5), "a tap on a changed place")
        sleep(1) // the sheet rises
        XCTAssertLessThan(title(app).frame.maxY, app.frame.height * 0.7, "the sheet stayed at peek")
        add(screenshot("front-line-tapped"))
        app.buttons["Close"].tap()
        XCTAssertTrue(title(app).waitForNonExistence(timeout: 5))
    }

    /// The event over a changed place takes the tap; a tap beside it then goes from one to the other.
    func testAMarkerWinsOverThePlaceUnderItAndThePlaceIsStillThereBesideIt() {
        let app = launch()
        let marker = marker(app)
        marker.tap()
        XCTAssertTrue(app.buttons["Close"].waitForExistence(timeout: 5), "the event opens")
        // Longer than a single tap waits for a second.
        XCTAssertFalse(title(app).waitForExistence(timeout: 2), "the day opened over the marker's event")
        XCTAssertTrue(app.buttons["Close"].exists, "the event stays open")
        add(screenshot("front-line-marker-won"))

        // Still in the place: up and to the right of the marker, clear of the key and the sheet.
        centre(marker).withOffset(CGVector(dx: 84, dy: -115)).tap()
        XCTAssertTrue(title(app).waitForExistence(timeout: 5), "the day takes over from the open event")
        XCTAssertFalse(title(app).waitForNonExistence(timeout: 2), "the day stays open")
    }

    func testADoubleTapZoomsAndOpensNothing() {
        let app = launch()
        let marker = marker(app)
        let before = marker.frame.midX
        besideMarker(marker).doubleTap()
        XCTAssertFalse(title(app).waitForExistence(timeout: 3), "a double tap opened the day")
        XCTAssertGreaterThan(marker.frame.midX, before + 10, "the map zoomed in around the tap")
        // The same place takes a single tap, so the double one had something to open.
        besideMarker(marker).tap()
        XCTAssertTrue(title(app).waitForExistence(timeout: 5), "a single tap opens it")
    }

    /// The stub's event, in the middle of a large place that changed hands, once both are drawn.
    private func marker(_ app: XCUIApplication) -> XCUIElement {
        // The list's row says the title first; the map's marker, what it is.
        let marker = app.buttons
            .matching(NSPredicate(format: "label BEGINSWITH 'Moderate flood, observed, Stub flood'")).firstMatch
        XCTAssertTrue(marker.waitForExistence(timeout: 30), "the event's marker")
        XCTAssertTrue(app.buttons["A day earlier"].waitForExistence(timeout: 20), "the places are drawn")
        sleep(1)
        let credit = app.buttons.matching(NSPredicate(format: "label CONTAINS 'VIINA'")).firstMatch
        XCTAssertGreaterThan(marker.frame.minY, credit.frame.maxY, "the map's key covers the marker")
        return marker
    }

    private func besideMarker(_ marker: XCUIElement) -> XCUICoordinate {
        centre(marker).withOffset(CGVector(dx: -40, dy: 0))
    }

    private func centre(_ marker: XCUIElement) -> XCUICoordinate {
        marker.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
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
