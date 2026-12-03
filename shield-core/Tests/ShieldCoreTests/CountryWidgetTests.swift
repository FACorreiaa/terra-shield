import Foundation
import Testing
@testable import ShieldCore

/// The Watched-country widget (docs/widgets.md, W1): what one country's summary says at a
/// glance, and what the widget shows when it has no country, no API, or no answer.
struct CountryWidgetTests {
    static let generated = Date(timeIntervalSince1970: 1_795_800_000)
    /// Two days later: the summary hasn't changed, so the server answered 304.
    static let checked = generated.addingTimeInterval(2 * 86400)

    private func event(_ title: String, _ severity: Severity, kind: EventKind = .warning) -> HazardEvent {
        HazardEvent(id: UUID(), source: "meteoalarm", type: .wind, kind: kind, severity: severity,
                    sourceSeverity: nil, title: title, centroid: Coordinate(latitude: 39, longitude: -8),
                    countries: [EventCountry(iso2: "PT", relation: .within)],
                    observedAt: Self.generated, updatedAt: Self.generated, fetchedAt: Self.generated)
    }

    private func glance(_ summary: CountrySummary) -> CountryGlance {
        CountryGlance(summary, checkedAt: Self.checked)
    }

    private func summary(_ counts: [SeverityCount], events: [HazardEvent] = [],
                         official: Bool = true) -> CountrySummary {
        let active = counts.reduce(0) { $0 + $1.count }
        return CountrySummary(
            country: Country(iso2: "PT", iso3: "PRT", name: "Portugal", activeEvents: active,
                             maxSeverity: counts.map(\.severity).max(),
                             bbox: GeoBox(minLongitude: -9.5, minLatitude: 36.9, maxLongitude: -6.2, maxLatitude: 42.2)),
            counts: counts, coverage: Coverage(officialWarnings: official, sources: ["meteoalarm"]),
            events: events, recentChanges: [], generatedAt: Self.generated)
    }

    @Test func theHighestSeverityLeadsWithItsCount() {
        let glance = self.glance(summary([
            SeverityCount(type: .wind, severity: .severe, count: 2),
            SeverityCount(type: .wildfire, severity: .severe, count: 1),
            SeverityCount(type: .heavyRain, severity: .moderate, count: 8),
        ]))
        #expect(glance.name == "Portugal")
        #expect(glance.iso2 == "PT")
        #expect(glance.active == 11)
        #expect(glance.highest == .severe)
        #expect(glance.highestCount == 3)
        #expect(glance.headline == "3 severe · 11 active")
        #expect(glance.checkedAt == Self.checked) // not when the cached summary was made
    }

    @Test func nothingActiveSaysSoAndLeadsWithNoSeverity() {
        let glance = self.glance(summary([]))
        #expect(glance.highest == nil)
        #expect(glance.highestCount == 0)
        #expect(glance.headline == "Nothing active")
    }

    /// With nothing active the small widget says what that rests on: the absence of data is not
    /// safety (ADR 7).
    @Test func theSmallWidgetSaysWhatNothingActiveRestsOn() {
        #expect(glance(summary([])).detailLine == "From covered sources")
        #expect(glance(summary([], official: false)).detailLine == "Limited coverage")
        #expect(glance(summary([SeverityCount(type: .wind, severity: .minor, count: 1)], official: false)).detailLine == "1 active")
    }

    /// A forecast must not read like something observed.
    @Test func aRowSaysItsSeverityAndKind() throws {
        let g = glance(summary([SeverityCount(type: .wind, severity: .severe, count: 1)],
                               events: [event("Wildfire in Leiria", .severe, kind: .observed)]))
        #expect(try #require(g.top.first).spoken == "Severe, Wildfire in Leiria, Observed")
    }

    /// The two most severe of the listed events (the server lists them most severe first).
    @Test func theTwoMostSevereEventsAreListed() {
        let glance = self.glance(summary(
            [SeverityCount(type: .wind, severity: .severe, count: 1), SeverityCount(type: .wind, severity: .minor, count: 2)],
            events: [event("Orange warning for wind · Faro", .severe), event("Yellow warning for wind · Beja", .minor),
                     event("Yellow warning for wind · Évora", .minor)]))
        #expect(glance.top.map(\.title) == ["Orange warning for wind · Faro", "Yellow warning for wind · Beja"])
        #expect(glance.top.first?.severity == .severe)
        #expect(glance.top.first?.kind == .warning)
    }

    /// Limited coverage is said, because the absence of data is not safety (ADR 7).
    @Test func coverageSaysWhetherOfficialWarningsCoverTheCountry() {
        #expect(glance(summary([])).coverageLine == "Official warnings cover Portugal")
        #expect(glance(summary([], official: false)).coverageLine == "Limited coverage: no official warnings")
    }

    /// The last good answer is kept across reloads (the timeline provider keeps no state).
    @Test func aGlanceSurvivesStorage() throws {
        let glance = self.glance(summary([SeverityCount(type: .wind, severity: .extreme, count: 1)],
                                           events: [event("Red warning for wind · Faro", .extreme)]))
        let data = try JSONEncoder().encode(glance)
        #expect(try JSONDecoder().decode(CountryGlance.self, from: data) == glance)
    }

    // MARK: - What the widget shows

    @Test func withoutACountryItAsksForOne() {
        #expect(CountryWidgetContent.resolve(iso2: nil, apiConfigured: true, fetched: nil, lastGood: nil) == .chooseCountry)
    }

    /// Beta and Release have no API host yet (ADR 22): the widget says so and never shows sample data.
    @Test func withoutAnAPIItSaysSoAndShowsNothingElse() {
        let last = glance(summary([]))
        #expect(CountryWidgetContent.resolve(iso2: "PT", apiConfigured: false, fetched: nil, lastGood: last) == .noAPI)
    }

    @Test func anAnswerIsShown() {
        let glance = self.glance(summary([]))
        #expect(CountryWidgetContent.resolve(iso2: "PT", apiConfigured: true, fetched: .answered(glance), lastGood: nil)
                == .glance(glance, refreshFailed: false))
    }

    /// A failed fetch keeps the last answer and says it couldn't refresh; its age line keeps
    /// counting from the answer's own time. Never a blank widget.
    @Test func aFailedFetchKeepsTheLastAnswer() {
        let last = glance(summary([SeverityCount(type: .wind, severity: .moderate, count: 1)]))
        #expect(CountryWidgetContent.resolve(iso2: "PT", apiConfigured: true, fetched: .failed, lastGood: last)
                == .glance(last, refreshFailed: true))
        #expect(CountryWidgetContent.resolve(iso2: "PT", apiConfigured: true, fetched: .failed, lastGood: nil)
                == .unavailable)
    }

    /// The last answer of another country is never shown for this one.
    @Test func anotherCountrysLastAnswerIsNotUsed() {
        var spain = glance(summary([]))
        spain.iso2 = "ES"
        #expect(CountryWidgetContent.resolve(iso2: "PT", apiConfigured: true, fetched: .failed, lastGood: spain)
                == .unavailable)
    }

    @Test func aCountryTheAPIDoesNotKnowSaysSo() {
        #expect(CountryWidgetContent.resolve(iso2: "XK", apiConfigured: true, fetched: .unknownCountry, lastGood: nil)
                == .unknownCountry)
    }
}
