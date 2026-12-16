import XCTest

/// The split shell's toolbar (DESIGN.md §10; Mac and iPad): the inspector's toggle by click and by
/// ⌥⌘I, a new selection bringing it back, the layers menu and Share. Needs the local API (see
/// `MapMarkerAccessibilityTests`); skipped without it and on an iPhone, which has no toolbar.
@MainActor
final class InspectorToolbarTests: XCTestCase {
    override func setUp() async throws {
        continueAfterFailure = false
        #if os(iOS)
        try XCTSkipIf(UIDevice.current.userInterfaceIdiom != .pad, "The iPhone has no toolbar.")
        XCUIDevice.shared.orientation = .landscapeLeft // the sidebar shows beside the map
        #endif
        try XCTSkipUnless(MapMarkerAccessibilityTests.apiAnswers(), "No local API; see MapMarkerAccessibilityTests.")
    }

    /// Two events the local API lists over Europe.
    private nonisolated static func twoEvents() throws -> [(id: String, title: String)] {
        let url = URL(string: MapMarkerAccessibilityTests.api + "/v1/events?bbox=-10,35,30,60&zoom=9&limit=50")!
        let data = try Data(contentsOf: url)
        let list = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        let events = (list?["events"] as? [[String: Any]] ?? []).compactMap { e -> (String, String)? in
            guard let id = e["id"] as? String, let title = e["title"] as? String else { return nil }
            return (id, title)
        }
        guard events.count >= 2 else { throw XCTSkip("Fewer than two events over Europe.") }
        return Array(events.prefix(2))
    }

    private func button(_ app: XCUIApplication, _ label: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label == %@", label)).firstMatch
    }

    /// The toolbar's own, not the detail footer's button of the same name.
    private func toolbarButton(_ app: XCUIApplication, _ label: String) -> XCUIElement {
        app.navigationBars.buttons.matching(NSPredicate(format: "label == %@", label)).firstMatch
    }

    func testTheInspectorHidesAndComesBack() throws {
        let events = try Self.twoEvents()
        let app = XCUIApplication()
        app.launchEnvironment = ["SHIELD_RESET_FILTERS": "1", "SHIELD_REGION": "48,10,25,40",
                                 "SHIELD_SELECT": events[0].id]
        app.launch()

        let hide = button(app, "Hide Inspector")
        XCTAssertTrue(hide.waitForExistence(timeout: 30), "the event opens in the inspector")
        let official = button(app, "Open official source")
        XCTAssertTrue(official.waitForExistence(timeout: 10))
        XCTAssertTrue(toolbarButton(app, "Share").isEnabled)

        hide.tap()
        XCTAssertTrue(button(app, "Show Inspector").waitForExistence(timeout: 5))
        XCTAssertTrue(official.waitForNonExistence(timeout: 5))

        app.typeKey("i", modifierFlags: [.command, .option])
        XCTAssertTrue(hide.waitForExistence(timeout: 5), "⌥⌘I shows it again")
        XCTAssertTrue(official.waitForExistence(timeout: 5))

        // Hidden, then another event chosen: it shows, so the choice never seems to do nothing.
        app.typeKey("i", modifierFlags: [.command, .option])
        XCTAssertTrue(official.waitForNonExistence(timeout: 5))
        let search = app.textFields.firstMatch
        search.tap()
        search.typeText(events[1].title)
        let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", events[1].title)).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10))
        row.tap()
        XCTAssertTrue(official.waitForExistence(timeout: 10))
        XCTAssertTrue(hide.exists)

        // Hidden, then the same event chosen again: the selection doesn't change, yet it shows.
        app.typeKey("i", modifierFlags: [.command, .option])
        XCTAssertTrue(official.waitForNonExistence(timeout: 5))
        search.tap()
        search.typeText(events[1].title)
        XCTAssertTrue(row.waitForExistence(timeout: 10))
        row.tap()
        XCTAssertTrue(official.waitForExistence(timeout: 10), "the same event again shows it")
    }

    /// Needs Ask on the local API (the dev stub, `backend/cmd/ask-stub`); skipped without it.
    func testAskHiddenByTheToggle() throws {
        let events = try Self.twoEvents()
        let app = XCUIApplication()
        app.launchEnvironment = ["SHIELD_RESET_FILTERS": "1", "SHIELD_REGION": "48,10,25,40",
                                 "SHIELD_SELECT": events[0].id]
        app.launch()
        let official = button(app, "Open official source")
        XCTAssertTrue(official.waitForExistence(timeout: 30))
        let ask = toolbarButton(app, "Ask")
        try XCTSkipUnless(ask.waitForExistence(timeout: 10), "Ask is off on the local API.")

        ask.tap()
        let closeAsk = toolbarButton(app, "Close Ask")
        XCTAssertTrue(closeAsk.waitForExistence(timeout: 10))
        XCTAssertFalse(toolbarButton(app, "Share").isEnabled, "Ask is in front, not the event")

        // Hidden, ⌘K shows Ask again rather than closing it unseen.
        app.typeKey("i", modifierFlags: [.command, .option])
        XCTAssertTrue(toolbarButton(app, "Show Inspector").waitForExistence(timeout: 5))
        XCTAssertTrue(ask.waitForExistence(timeout: 5), "hidden, the button offers Ask")
        app.typeKey("k", modifierFlags: .command)
        XCTAssertTrue(closeAsk.waitForExistence(timeout: 5), "⌘K showed Ask")
        XCTAssertTrue(toolbarButton(app, "Hide Inspector").exists)

        // Hidden with Ask open, another event chosen: it shows over Ask.
        app.typeKey("i", modifierFlags: [.command, .option])
        XCTAssertTrue(toolbarButton(app, "Show Inspector").waitForExistence(timeout: 5))
        let search = app.textFields.firstMatch
        search.tap()
        search.typeText(events[1].title)
        let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", events[1].title)).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10))
        row.tap()
        XCTAssertTrue(official.waitForExistence(timeout: 10), "the event shows over Ask")
        XCTAssertTrue(toolbarButton(app, "Share").isEnabled)
    }

    func testTheLayersMenuSwitchesALayer() throws {
        let app = XCUIApplication()
        app.launchEnvironment = ["SHIELD_RESET_FILTERS": "1", "SHIELD_REGION": "48,10,25,40"]
        app.launch()
        let layers = button(app, "Layers")
        XCTAssertTrue(layers.waitForExistence(timeout: 30))
        XCTAssertTrue(toolbarButton(app, "Share").exists)
        XCTAssertFalse(toolbarButton(app, "Share").isEnabled, "nothing selected to share")
        XCTAssertFalse(button(app, "Show Inspector").isEnabled, "nothing to show")
        layers.tap()
        let conflicts = app.descendants(matching: .any).matching(NSPredicate(format: "label == 'Armed conflicts'"))
            .matching(NSPredicate(format: "elementType == %d OR elementType == %d OR elementType == %d",
                                  XCUIElement.ElementType.switch.rawValue, XCUIElement.ElementType.menuItem.rawValue,
                                  XCUIElement.ElementType.button.rawValue)).firstMatch
        XCTAssertTrue(conflicts.waitForExistence(timeout: 5))
        conflicts.tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Armed conflicts'")).firstMatch
            .waitForExistence(timeout: 20), "its key shows")
    }
}
