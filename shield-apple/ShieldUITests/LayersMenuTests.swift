import XCTest

/// The iPhone's one Layers button (owner, 2026-12-13): every layer by name, switched without the
/// menu closing in between, and the column clear of the sheet at medium. Needs no server: a layer
/// that can't load still shows its key.
@MainActor
final class LayersMenuTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipIf(UIDevice.current.userInterfaceIdiom == .pad, "The iPad keeps a switch per layer.")
    }

    private func launch(_ env: [String: String] = [:]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = env.merging(["SHIELD_RESET_FILTERS": "1"]) { a, _ in a }
        app.launch()
        return app
    }

    func testSeveralLayersSwitchOnInOneVisit() {
        let app = launch()
        let layers = app.buttons["Layers"]
        XCTAssertTrue(layers.waitForExistence(timeout: 20))
        XCTAssertEqual(layers.value as? String, "None shown")
        layers.tap()

        let ash = app.buttons["Volcanic ash"], conflicts = app.buttons["Armed conflicts"]
        XCTAssertTrue(ash.waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Satellite heat detections"].exists)
        ash.tap()
        XCTAssertTrue(conflicts.waitForExistence(timeout: 2), "the menu closed after one layer")
        conflicts.tap()
        add(screenshot("layers-menu"))

        // A tap away from the menu closes it.
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).tap()
        XCTAssertTrue(conflicts.waitForNonExistence(timeout: 5), "the menu stayed open")
        // Its headline, not the menu's "Volcanic ash": "· 3 advisories…" or "didn’t load".
        let key = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label BEGINSWITH 'Volcanic ash ·' OR label BEGINSWITH 'Volcanic ash didn'")).firstMatch
        XCTAssertTrue(key.waitForExistence(timeout: 5), "the ash layer's key")
        XCTAssertEqual(layers.value as? String, "Armed conflicts and Volcanic ash shown")
        add(screenshot("layers-on"))
    }

    func testTheColumnIsClearOfTheSheetAtMedium() {
        let app = launch(["SHIELD_SHEET": "medium"])
        let refresh = app.buttons["Refresh"], search = app.textFields.firstMatch
        XCTAssertTrue(refresh.waitForExistence(timeout: 20) && search.waitForExistence(timeout: 10))
        sleep(1) // the sheet settles
        XCTAssertLessThan(refresh.frame.maxY, search.frame.minY - 20)
    }

    private func screenshot(_ name: String) -> XCTAttachment {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        return shot
    }
}
