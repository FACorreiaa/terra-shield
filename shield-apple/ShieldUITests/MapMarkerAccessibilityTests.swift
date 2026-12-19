import XCTest

/// What VoiceOver gets from every kind of map marker on iOS, read through the accessibility tree:
/// one button per marker with a spoken label, a frame of at least 44 pt, and the selected state
/// after a selection. The 44 pt frame is VoiceOver's only: which marker a finger tap selects is
/// MapKit's own choice (it pads taps itself: taps 14 and 24 pt below a 22 pt chip's centre selected
/// it), and this suite doesn't test MapKit.
///
/// Not covered here (an XCUITest tap is a touch, not VoiceOver): the double-tap activation, which
/// `ShieldTests/MarkerActivationTests` calls directly, and VoiceOver's touch exploration, which
/// only VoiceOver on an iPhone shows.
///
/// Needs the local API the app is built for: Debug's http://localhost:8080 (`cd backend && make
/// run`). For an app built with another `API_BASE_URL=...`, give the tests the same URL with
/// `TEST_RUNNER_SHIELD_UITEST_API=...`. Skipped when it doesn't answer. The aircraft test also needs the API on the flights replay
/// (`AIRCRAFT_FEED_URL`, ADR 28) and runs only with `TEST_RUNNER_SHIELD_UITEST_FLIGHTS=1`, so it
/// never spends the live feed's quota by accident.
@MainActor
final class MapMarkerAccessibilityTests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        try XCTSkipUnless(Self.apiAnswers(), "No local API at \(Self.api); see the class comment.")
    }

    func testHistoricSitesAreButtonsThatSelect() throws {
        let app = launch(["SHIELD_HISTORIC": "1", "SHIELD_REGION": "43.7234,10.3948,0.012,0.012"])
        let chip = try isolated(app, prefix: "Historic site,")
        try assertSelectsOnTap(app, chip)
    }

    func testAWorldHeritageSiteSaysSo() throws {
        let app = launch(["SHIELD_HISTORIC": "1", "SHIELD_REGION": "43.7234,10.3948,0.012,0.012"])
        let duomo = app.buttons["Historic site, Piazza del Duomo, Pisa, World Heritage Site"]
        XCTAssertTrue(duomo.waitForExistence(timeout: 30))
    }

    func testBasesAreButtonsThatSelect() throws {
        let app = launch(["SHIELD_BASES": "1", "SHIELD_REGION": "49.44,7.6,1.5,2.5"])
        let base = try isolated(app, prefix: "Military base,")
        try assertSelectsOnTap(app, base)
    }

    func testEventsAndClustersAreButtons() throws {
        let app = launch(["SHIELD_REGION": "50,10,30,40"])
        let cluster = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Cluster,'")).firstMatch
        XCTAssertTrue(cluster.waitForExistence(timeout: 30), "no cluster over Europe")
        assertTarget(cluster)
        let window = app.windows.firstMatch.frame
        // Whatever single events show at this zoom (live data: some days none do; the tap test
        // below zooms in until one does, and fails without one). Hidden ones have no frame.
        for event in singleEvents(app).allElementsBoundByIndex
        where event.frame.width > 0 && window.contains(event.frame) && event.isHittable {
            assertTarget(event)
        }
    }

    func testAnEventSelectsOnTap() throws {
        let app = launch(["SHIELD_REGION": "50,10,30,40"])
        // Clear of the status capsule, the controls on the right and the sheet at the bottom. Markers
        // under the sheet still say they are hittable, and the drag below starts 70 pt under the
        // marker: on the sheet, it would pull the sheet up over the map instead of moving the map.
        let screen = app.windows.firstMatch.frame
        let onScreen = CGRect(x: 30, y: 120, width: screen.width - 100, height: screen.height * 0.8 - 70 - 120)
        func visible(_ q: XCUIElementQuery) -> XCUIElement? {
            q.allElementsBoundByIndex.first {
                $0.isHittable && $0.frame.width > 0 && onScreen.contains(CGPoint(x: $0.frame.midX, y: $0.frame.midY))
            }
        }
        let clusters = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Cluster,'"))
        XCTAssertTrue(clusters.firstMatch.waitForExistence(timeout: 30))
        // Zoomed in through clusters until a single event shows (one MapKit hides under a cluster
        // stays in the tree with no frame, and isn't hittable). A tap lists a circle's events;
        // the list's own button zooms in.
        var found = visible(singleEvents(app))
        for _ in 0..<5 where found == nil {
            guard let cluster = visible(clusters) else { break }
            cluster.tap()
            let zoomIn = app.buttons["Zoom in here"]
            XCTAssertTrue(zoomIn.waitForExistence(timeout: 10), "a tapped circle listed nothing")
            zoomIn.tap()
            sleep(3)
            found = visible(singleEvents(app))
        }
        guard let found else {
            XCTFail("no single event on screen after zooming into clusters")
            return
        }
        // Dragged to the upper map: the layer legend floats mid-map and the sheet holds the
        // bottom, and a tap there lands on them (`isHittable` can't tell: they don't hide the
        // marker from the accessibility tree).
        let label = found.label
        // The drag starts on map beside the marker (a press on the marker selects it), and moves
        // the map by the vector that takes the marker to a quarter down the screen.
        let window = app.windows.firstMatch.frame
        let from = CGVector(dx: found.frame.midX, dy: found.frame.midY + 70)
        let to = CGVector(dx: window.midX, dy: window.height * 0.25 + 70)
        let origin = app.coordinate(withNormalizedOffset: .zero)
        origin.withOffset(from).press(forDuration: 0.05, thenDragTo: origin.withOffset(to))
        sleep(2)
        let event = app.buttons[label]
        XCTAssertTrue(event.exists, "the event left the view")
        assertTarget(event)
        // Events crowd each other; which one a tap picks is MapKit's choice. What matters here is
        // that the one it picks says it is selected and opens its detail.
        event.tap()
        XCTAssertTrue(app.buttons["Close"].waitForExistence(timeout: 10), "no event detail")
        let selected = app.buttons.matching(NSPredicate(format: "label CONTAINS ', updated ' AND selected == true")).firstMatch
        XCTAssertTrue(selected.waitForExistence(timeout: 10), "no event selected after a tap")
        XCTAssertGreaterThanOrEqual(selected.frame.width, Self.minimumTarget)
    }

    /// A tapped circle lists its events in the sheet instead of zooming in (owner, 2026-12-19), and
    /// a row opens its event.
    func testACircleListsItsEvents() throws {
        let app = launch(["SHIELD_REGION": "50,10,30,40"])
        let clusters = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Cluster,'"))
        XCTAssertTrue(clusters.firstMatch.waitForExistence(timeout: 30), "no cluster over Europe")
        let screen = app.windows.firstMatch.frame
        let upper = CGRect(x: 30, y: 120, width: screen.width - 100, height: screen.height * 0.45 - 120)
        guard let cluster = clusters.allElementsBoundByIndex.first(where: {
            $0.isHittable && upper.contains(CGPoint(x: $0.frame.midX, y: $0.frame.midY))
        }) else { throw XCTSkip("no circle in the upper map") }
        cluster.tap()
        let title = app.staticTexts.matching(NSPredicate(format: "label ENDSWITH ' here'")).firstMatch
        XCTAssertTrue(title.waitForExistence(timeout: 10), "no list for the circle")
        let rows = app.scrollViews["clusterList"].buttons.matching(NSPredicate(format: "label CONTAINS ', source '"))
        XCTAssertTrue(rows.firstMatch.waitForExistence(timeout: 15), "the circle's list is empty")
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = "circle list"
        shot.lifetime = .keepAlways
        add(shot)
        rows.firstMatch.tap()
        XCTAssertTrue(app.buttons["Close"].waitForExistence(timeout: 10), "a row opened no event")
    }

    /// Beside the Filters button there is only map: a touch there reaches it. The chips' scroll view
    /// used to cover that strip, so a marker in it couldn't be tapped.
    func testTheMapTakesTouchesBesideTheFiltersButton() throws {
        let app = launch(["SHIELD_REGION": "50,10,30,40"])
        let clusters = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Cluster,'"))
        XCTAssertTrue(clusters.firstMatch.waitForExistence(timeout: 30))
        sleep(2) // the rest of the answer's markers
        func places() -> [CGRect] { clusters.allElementsBoundByIndex.map(\.frame.integral) }
        let before = places()
        XCTAssertEqual(places(), before, "the map is still moving")
        let filters = app.buttons["Filters"].frame
        let origin = app.coordinate(withNormalizedOffset: .zero)
        let from = CGVector(dx: filters.maxX + 40, dy: filters.midY)
        origin.withOffset(from).press(forDuration: 0.05, thenDragTo: origin.withOffset(CGVector(dx: from.dx, dy: from.dy + 200)))
        sleep(2)
        XCTAssertNotEqual(places(), before, "a drag from beside the Filters button didn't move the map")
    }

    func testAircraftAreButtonsThatSelect() throws {
        try XCTSkipUnless(ProcessInfo.processInfo.environment["SHIELD_UITEST_FLIGHTS"] == "1",
                          "Flights only on the replay: set TEST_RUNNER_SHIELD_UITEST_FLIGHTS=1 (see the class comment).")
        // The replay places aircraft per 5° cell; hex 490031 lands near Lingen.
        let app = launch(["SHIELD_FLIGHTS": "1", "SHIELD_REGION": "52.42,7.31,0.8,0.5"])
        let aircraft = try isolated(app, prefix: "Aircraft ")
        try assertSelectsOnTap(app, aircraft)
    }

    // MARK: - Helpers

    nonisolated static var api: String {
        ProcessInfo.processInfo.environment["SHIELD_UITEST_API"] ?? "http://localhost:8080"
    }

    nonisolated static func apiAnswers() -> Bool {
        guard let url = URL(string: api + "/v1/sources") else { return false }
        var request = URLRequest(url: url)
        request.timeoutInterval = 3
        let done = DispatchSemaphore(value: 0)
        nonisolated(unsafe) var answered = false
        URLSession.shared.dataTask(with: request) { _, response, _ in
            answered = (response as? HTTPURLResponse).map { (200..<300).contains($0.statusCode) } ?? false
            done.signal()
        }.resume()
        _ = done.wait(timeout: .now() + 5)
        return answered
    }

    private func launch(_ env: [String: String]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchEnvironment = env.merging(["SHIELD_RESET_FILTERS": "1"]) { a, _ in a }
        app.launch()
        return app
    }

    private func singleEvents(_ app: XCUIApplication) -> XCUIElementQuery {
        app.buttons.matching(NSPredicate(format: "label CONTAINS ', updated ' AND NOT label BEGINSWITH 'Cluster,'"))
    }

    private struct NoMarker: Error {}

    private func isolated(_ app: XCUIApplication, prefix: String) throws -> XCUIElement {
        try isolated(app, query: app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", prefix)))
    }

    /// A marker on screen with no other marker within 50 pt, so a tap can only mean it.
    private func isolated(_ app: XCUIElement, query: XCUIElementQuery) throws -> XCUIElement {
        XCTAssertTrue(query.firstMatch.waitForExistence(timeout: 30), "no marker found")
        sleep(2) // the rest of the answer's markers
        // The upper map only, clear of the controls on the right: the layer legend floats mid-map
        // and the sheet holds the bottom, and a tap there lands on them (they don't hide markers
        // from the accessibility tree, so `isHittable` can't tell).
        let window = (app as? XCUIApplication)?.windows.firstMatch.frame ?? .zero
        let upper = CGRect(x: 40, y: 140, width: window.width - 110, height: window.height * 0.45 - 140)
        let markers = app.buttons.allElementsBoundByIndex.filter { $0.frame.width <= 64 && $0.frame.height <= 64 }
        let centres = markers.map { CGPoint(x: $0.frame.midX, y: $0.frame.midY) }
        for candidate in query.allElementsBoundByIndex where candidate.isHittable {
            let c = CGPoint(x: candidate.frame.midX, y: candidate.frame.midY)
            guard upper.contains(c) else { continue }
            let neighbours = centres.filter { hypot($0.x - c.x, $0.y - c.y) < 50 }
            if neighbours.count == 1 { return candidate }
        }
        let found = query.allElementsBoundByIndex.prefix(6).map { "\($0.label.prefix(30)) \($0.frame.integral)" }
        XCTFail("no marker stands alone on the upper map among \(found)")
        throw NoMarker()
    }

    /// 44 pt, less a hair: XCUITest reads the frame back through its own conversion and a marker
    /// at a fractional position comes back 43.99999999999997 wide (2026-11-26, a base and a quake;
    /// the app's frame is 44).
    private static let minimumTarget: CGFloat = 44 - 0.01

    private func assertTarget(_ marker: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(marker.elementType, .button, file: file, line: line)
        XCTAssertGreaterThanOrEqual(marker.frame.width, Self.minimumTarget, marker.label, file: file, line: line)
        XCTAssertGreaterThanOrEqual(marker.frame.height, Self.minimumTarget, marker.label, file: file, line: line)
        XCTAssertFalse(marker.isSelected, marker.label, file: file, line: line)
    }

    private func assertSelectsOnTap(_ app: XCUIApplication, _ marker: XCUIElement,
                                    file: StaticString = #filePath, line: UInt = #line) throws {
        assertTarget(marker, file: file, line: line)
        let label = marker.label
        marker.tap()
        let selected = app.buttons.matching(NSPredicate(format: "label == %@ AND selected == true", label)).firstMatch
        XCTAssertTrue(selected.waitForExistence(timeout: 10), "\(label) not selected after a tap", file: file, line: line)
        XCTAssertTrue(app.buttons["Close"].waitForExistence(timeout: 10), "no detail sheet for \(label)", file: file, line: line)
    }
}
