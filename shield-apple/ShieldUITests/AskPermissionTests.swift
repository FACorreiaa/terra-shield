import XCTest

/// Ask's one-time permission before a question goes to another company's AI model (App Store
/// guideline 5.1.2(i)). Needs the local API with Ask on through `cmd/ask-stub`; skipped without.
@MainActor
final class AskPermissionTests: XCTestCase {
    private let question = "What’s erupting right now?"

    override func setUp() async throws {
        continueAfterFailure = false
        try XCTSkipUnless(MapMarkerAccessibilityTests.apiAnswers(), "No local API; see MapMarkerAccessibilityTests.")
    }

    func testTheFirstQuestionWaitsForAYes() throws {
        let app = XCUIApplication()
        app.launchEnvironment = ["SHIELD_ASK": "1", "SHIELD_ASK_PERMISSION": "reset", "SHIELD_RESET_FILTERS": "1"]
        app.launch()
        let example = app.buttons[question]
        try XCTSkipUnless(example.waitForExistence(timeout: 30), "Ask is off on the local API; run cmd/ask-stub.")
        let asked = app.staticTexts["You asked: \(question)"]
        let notice = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Ask sends your question'")).firstMatch

        example.tap()
        XCTAssertTrue(notice.waitForExistence(timeout: 5))
        XCTAssertTrue(notice.label.contains("to our server and to Anthropic"), notice.label)
        XCTAssertFalse(asked.exists, "nothing is sent before a yes")
        add(screenshot(app, "notice"))

        app.buttons["Not now"].tap()
        XCTAssertTrue(example.waitForExistence(timeout: 5), "back to the examples")
        XCTAssertFalse(notice.exists)
        XCTAssertFalse(asked.exists)

        example.tap()
        app.buttons["Continue"].tap()
        XCTAssertTrue(asked.waitForExistence(timeout: 10), "the waiting question goes out")
        XCTAssertFalse(notice.exists)

        // A new conversation does not ask again.
        let again = app.buttons["New conversation"]
        XCTAssertTrue(again.waitForExistence(timeout: 5))
        again.tap()
        XCTAssertTrue(example.waitForExistence(timeout: 20))
        example.tap()
        XCTAssertTrue(asked.waitForExistence(timeout: 10))
        XCTAssertFalse(notice.exists)
    }

    private func screenshot(_ app: XCUIApplication, _ name: String) -> XCTAttachment {
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        return shot
    }
}
