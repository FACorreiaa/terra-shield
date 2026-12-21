import Foundation
import Testing
@testable import ShieldCore

/// The web's fixture (`frontLine.fixture.ts`): three published days, four places. 703448 goes
/// U → C → R (one map moved on day 1, the second on day 2); 709717 is held by Russia all week;
/// 704508 goes R → U on day 2; 712451 stays contested.
enum FrontFixture {
    static let toRussiaPlace: Int64 = 703_448
    static let heldPlace: Int64 = 709_717
    static let toUkrainePlace: Int64 = 704_508

    static let attribution = FrontAttribution(
        notice: "Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
        licenseURL: URL(string: "https://opendatacommons.org/licenses/odbl/1-0/")!,
        citation: "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine. Washington, DC: Georgetown University.",
        sourceURL: URL(string: "https://github.com/zhukovyuri/VIINA")!,
        uses: "Built from DeepStateMap and UAControlMap",
        namesCredit: "Place names: GeoNames (CC BY 4.0)")

    static let days = [
        FrontDay(date: "2026-12-13", toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0),
        FrontDay(date: "2026-12-14", toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0),
        FrontDay(date: "2026-12-15", toRussia: [toRussiaPlace], toUkraine: [toUkrainePlace],
                 areaToRussia: 41.3, areaToUkraine: 12),
    ]

    static let holds = ["703448": "UCR", "709717": "RRR", "704508": "RRU", "712451": "CCC"]

    static func week(days: [FrontDay] = days, holds: [String: String] = holds,
                     shapes: String = "/v1/front-line/shapes/3f9ac1.geojson") -> FrontWeek? {
        FrontWeek(version: "20261216053606977543", days: days, rawHolds: holds, shapesPath: shapes,
                  attribution: attribution)
    }

    static let shapesJSON = """
    {"type":"FeatureCollection","features":[
      {"type":"Feature","id":709717,"properties":{"name":"Held"},
       "geometry":{"type":"Polygon","coordinates":[[[37,48],[37.1,48],[37.1,48.1],[37,48]]]}},
      {"type":"Feature","id":703448,"properties":{"name":"Moved"},
       "geometry":{"type":"MultiPolygon","coordinates":[[[[38,47],[38.2,47],[38.2,47.1],[38,47]]],
                                                        [[[38.5,47.5],[38.6,47.5],[38.6,47.6],[38.5,47.5]]]]}},
      {"type":"Feature","id":704508,"properties":{},
       "geometry":{"type":"Polygon","coordinates":[[[36,49],[36.1,49],[36.1,49.1],[36,49]]]}},
      {"type":"Feature","id":"not-a-number","properties":{"name":"Skipped"},
       "geometry":{"type":"Polygon","coordinates":[[[30,50],[30.1,50],[30.1,50.1],[30,50]]]}},
      {"type":"Feature","id":1,"properties":{"name":"A point"},
       "geometry":{"type":"Point","coordinates":[30,50]}}
    ]}
    """
}

@Suite struct FrontLineWordsTests {
    private func day(_ toRussia: Int, _ toUkraine: Int, _ date: String = "2026-12-15") -> FrontDay {
        FrontDay(date: date, toRussia: (0..<toRussia).map { Int64($0 + 1) },
                 toUkraine: (0..<toUkraine).map { Int64($0 + 100) }, areaToRussia: 0, areaToUkraine: 0)
    }

    @Test func readsThePublishedDateAsWritten() {
        // No time zone, no clock setting: "15 Dec" stays 15 Dec everywhere.
        #expect(FrontLineWords.dayLabel("2026-12-15") == "15 Dec")
        #expect(FrontLineWords.dayLabel("2027-01-01") == "1 Jan")
    }

    @Test func countsPlacesInBothDirections() {
        let words = FrontLineWords.headline(day(5, 2))
        #expect(words.title == "7 places changed hands")
        #expect(words.detail == "5 to Russia · 2 to Ukraine · as of 15 Dec, VIINA")
    }

    @Test func saysOnePlaceInTheSingularAndLeavesOutAZeroDirection() {
        let words = FrontLineWords.headline(day(1, 0))
        #expect(words.title == "1 place changed hands")
        #expect(words.detail == "1 to Russia · as of 15 Dec, VIINA")
    }

    @Test func saysNoPlacesChangedHandsNeverThatItWasQuiet() {
        let words = FrontLineWords.headline(day(0, 0))
        #expect(words.title == "No places changed hands · as of 15 Dec, VIINA")
        #expect(words.detail == nil)
    }

    @Test func roundsTheAreaToTenAndNeverShowsABareSmallNumber() {
        #expect(FrontLineWords.areaWords(0) == nil)
        #expect(FrontLineWords.areaWords(4.2) == "under 10 km²")
        #expect(FrontLineWords.areaWords(14.9) == "≈ 10 km²")
        #expect(FrontLineWords.areaWords(41.3) == "≈ 40 km²")
        #expect(FrontLineWords.areaWords(1234) == "≈ 1,230 km²")
    }

    @Test func listsAreaRowsOnlyForDirectionsWithArea() throws {
        let last = try #require(FrontFixture.days.last)
        #expect(FrontLineWords.areaRows(last) == ["To Russia ≈ 40 km²", "To Ukraine ≈ 10 km²"])
        #expect(FrontLineWords.areaRows(FrontFixture.days[0]).isEmpty)
    }

    @Test func namesTheDetailAndItsGroups() throws {
        let last = try #require(FrontFixture.days.last)
        #expect(FrontLineWords.detailTitle(last) == "Changed hands, 15 Dec")
        #expect(FrontLineWords.groupHeading(.toRussia, count: 5) == "To Russia · 5")
        #expect(FrontLineWords.groupHeading(.toUkraine, count: 2) == "To Ukraine · 2")
    }

    @Test func namesTheTwoMapsAndTheRule() {
        #expect(FrontLineWords.sourceLine == "Daily control by place, from the DeepStateMap and UAControlMap maps as coded by VIINA (Georgetown University). A place counts as changed only when both maps show it. About one day behind. Places, not exact front lines.")
        #expect(FrontLineWords.contestedLabel == "Contested, or the two maps differ")
    }

    @Test func titlesTheKeyByState() {
        func title(failed: Bool = false, notYet: Bool = false, loading: Bool = false, stale: Bool = false) -> String {
            FrontLineWords.keyTitle(failed: failed, notYet: notYet, loading: loading, stale: stale)
        }
        #expect(title() == "Front line changes (Ukraine)")
        #expect(title(failed: true, stale: true) == "Front line changes didn’t load")
        #expect(title(notYet: true) == "Front line changes · no data yet")
        #expect(title(loading: true) == "Front line changes · loading…")
        #expect(title(stale: true) == "Front line changes · no current data")
    }

    private func weekEnding(_ date: String) throws -> FrontWeek {
        try #require(FrontFixture.week(days: [day(0, 0, date)], holds: [:]))
    }

    private func utc(_ text: String) throws -> Date { try Date(text, strategy: .iso8601) }

    @Test func saysAboutADayBehindWhileTheServerDoesNotCallViinaStale() throws {
        #expect(FrontLineWords.ageLine(try weekEnding("2026-12-15"), now: try utc("2026-12-25T00:00:00Z"), stale: false)
            == FrontLineWords.fixedLine)
    }

    @Test func saysViinaHasNotPublishedOnceStaleAndOverThreeDaysOld() throws {
        let week = try weekEnding("2026-12-15")
        #expect(FrontLineWords.ageLine(week, now: try utc("2026-12-18T23:00:00Z"), stale: true) == FrontLineWords.fixedLine)
        #expect(FrontLineWords.ageLine(week, now: try utc("2026-12-19T00:00:00Z"), stale: true)
            == "Places, not exact front lines. VIINA has not published since 15 Dec.")
    }

    @Test func keepsTheFixedLineForAnEmptyWeek() throws {
        let empty = try #require(FrontFixture.week(days: [], holds: [:]))
        #expect(FrontLineWords.ageLine(empty, now: try utc("2026-12-19T00:00:00Z"), stale: true) == FrontLineWords.fixedLine)
        #expect(FrontLineWords.ageLine(nil, now: .now, stale: true) == FrontLineWords.fixedLine)
    }

    @Test func usesNoWordsThatTakeSidesOrOverclaim() {
        let all = [FrontLineWords.fixedLine, FrontLineWords.areaNote, FrontLineWords.sourceLine,
                   FrontLineWords.revisionNote, FrontLineWords.quietDay].joined(separator: " ").lowercased()
        for word in ["conquer", "captur", "liberat", "lost", "advance", "quiet"] {
            #expect(!all.contains(word), "\(word)")
        }
    }
}

@Suite struct FrontWeekTests {
    @Test func readsTheFixture() throws {
        let week = try #require(FrontFixture.week())
        #expect(week.days.map(\.date) == ["2026-12-13", "2026-12-14", "2026-12-15"])
        #expect(week.days[2].toRussia == [FrontFixture.toRussiaPlace])
        #expect(week.attribution.namesCredit == "Place names: GeoNames (CC BY 4.0)")
        #expect(week.namesPlaces)
    }

    @Test func dropsABadHoldsRowAndKeepsTheRest() throws {
        let week = try #require(FrontFixture.week(holds: ["1": "RRR", "2": "RR", "3": "RXR", "abc": "RRR", "-4": "RRR"]))
        #expect(Array(week.holds.keys) == [1])
    }

    @Test func rejectsAnAnswerWhoseEveryHoldsRowIsTheWrongLength() {
        #expect(FrontFixture.week(holds: ["1": "UUURRRR", "2": "RRRRRRR"]) == nil)
    }

    @Test func rejectsADayThatIsNotADate() {
        let odd = [FrontDay(date: "15 Dec", toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0)]
        #expect(FrontFixture.week(days: odd, holds: [:]) == nil)
        #expect(FrontWeek.isDate("2026-12-15") && !FrontWeek.isDate("2026-12-5") && !FrontWeek.isDate("2026-12-15T00"))
    }

    @Test func acceptsAnEmptyWeek() throws {
        let week = try #require(FrontFixture.week(days: [], holds: [:]))
        #expect(week.days.isEmpty)
        #expect(!week.namesPlaces)
        #expect(week.dayIndex(of: nil) == nil)
    }

    @Test func readsAnEmptyNamesCreditAsNone() {
        let attribution = FrontAttribution(notice: "n", licenseURL: URL(string: "https://example.org")!,
                                           citation: "c", sourceURL: URL(string: "https://example.org")!,
                                           uses: "u", namesCredit: "")
        #expect(attribution.namesCredit == nil)
    }

    @Test func readsWhoHeldAPlaceAndAPlaceNotListedIsHeldByUkraine() throws {
        let week = try #require(FrontFixture.week())
        #expect(week.hold(FrontFixture.toRussiaPlace, on: 0) == .ukraine)
        #expect(week.hold(FrontFixture.toRussiaPlace, on: 1) == .contested)
        #expect(week.hold(FrontFixture.toRussiaPlace, on: 2) == .russia)
        #expect(week.hold(999_999_999, on: 0) == .ukraine)
    }

    @Test func marksEachDaysChangeFromTheDaysLists() throws {
        let week = try #require(FrontFixture.week())
        // Day 1's C is a hold, not a change: only one map had moved (spec §6.0).
        #expect((0..<3).map { week.change(FrontFixture.toRussiaPlace, on: $0) } == [nil, nil, .toRussia])
        #expect(week.change(FrontFixture.toUkrainePlace, on: 2) == .toUkraine)
        #expect(week.change(FrontFixture.heldPlace, on: 2) == nil)
        #expect(week.change(FrontFixture.heldPlace, on: 9) == nil)
    }

    @Test func choosesADayByDateAndElseTheNewest() throws {
        let week = try #require(FrontFixture.week())
        #expect(week.dayIndex(of: nil) == 2)
        #expect(week.dayIndex(of: "2026-12-14") == 1)
        // A day that left the week falls back to the newest.
        #expect(week.dayIndex(of: "2026-12-01") == 2)
        #expect(week.contains(day: "2026-12-14"))
        #expect(!week.contains(day: "2026-12-01"))
    }
}

@Suite struct FrontPlacesTests {
    @Test func readsPolygonsAndMultiPolygonsAndSkipsWhatItCannotRead() throws {
        let places = try FrontPlaces.decode(Data(FrontFixture.shapesJSON.utf8))
        #expect(Set(places.byID.keys) == [FrontFixture.heldPlace, FrontFixture.toRussiaPlace, FrontFixture.toUkrainePlace])
        let held = try #require(places.byID[FrontFixture.heldPlace])
        #expect(held.name == "Held")
        #expect(held.polygons.count == 1)
        #expect(held.polygons[0][0].first == Coordinate(latitude: 48, longitude: 37))
        #expect(held.box == GeoBox(minLongitude: 37, minLatitude: 48, maxLongitude: 37.1, maxLatitude: 48.1))
        let moved = try #require(places.byID[FrontFixture.toRussiaPlace])
        #expect(moved.polygons.count == 2)
        #expect(moved.box.maxLongitude == 38.6)
    }

    @Test func namesAPlaceWithoutANameUnnamed() throws {
        let places = try FrontPlaces.decode(Data(FrontFixture.shapesJSON.utf8))
        #expect(places.byID[FrontFixture.toUkrainePlace]?.displayName == "Unnamed place")
    }

    @Test func refusesABodyThatIsNotAFeatureCollection() {
        #expect(throws: (any Error).self) { try FrontPlaces.decode(Data(#"{"type":"Feature","features":[]}"#.utf8)) }
        #expect(throws: (any Error).self) { try FrontPlaces.decode(Data("[]".utf8)) }
    }
}
