import Foundation
import Testing
@testable import ShieldCore

/// Volcanic ash (ADR 38, docs/attrs.md "Volcanic ash"): aviation advisories, a layer beside
/// hazards, never one of them. The words are the web's (VIEWS.md W11).
enum AshFixture {
    static let now = Date(timeIntervalSince1970: 1_796_263_200) // 2026-12-03 02:00 UTC

    /// The live Santa María advisory on 2026-12-03.
    static func santaMaria(_ changes: [String: JSONValue?] = [:]) -> HazardEvent {
        var attrs: [String: JSONValue] = [
            "vnum": .string("342030"), "volcano": .string("Santa Maria"),
            "topFL": .number(130), "baseFL": .number(0),
            "motionDeg": .number(225), "motionKt": .number(10),
            "identifiable": .bool(true), "advisoryNumber": .string("2026/732"),
            "nextAdvisoryAt": .string("2026-12-03T04:00:00Z"), "severityProvisional": .bool(true),
        ]
        for (key, value) in changes { attrs[key] = value }
        return HazardEvent(
            id: UUID(uuidString: "5B0B4C1E-7F0B-4E52-9D0C-342030342030")!, source: "vaac-washington",
            type: .volcanicAsh, kind: .warning, severity: .moderate,
            sourceSeverity: "SFC/FL130", severityProvisional: true,
            title: "Volcanic ash from Santa Maria, Guatemala",
            centroid: Coordinate(latitude: 14.72, longitude: -91.6),
            countries: [EventCountry(iso2: "GT", relation: .within)],
            observedAt: now.addingTimeInterval(-5_400), updatedAt: now.addingTimeInterval(-3_600),
            fetchedAt: now, url: nil, attrs: attrs)
    }

    /// The latest advisory saw no ash: no heights and no motion.
    static func clear() -> HazardEvent {
        var e = santaMaria(["identifiable": .bool(false), "topFL": nil, "baseFL": nil,
                            "motionDeg": nil, "motionKt": nil])
        e.sourceSeverity = "No ash identifiable"
        return e
    }
}

@Suite struct AshFactsTests {
    private func rows(_ e: HazardEvent) -> [String] { e.keyFigures.map { "\($0.label): \($0.value)" } }

    @Test func leadsWithHowHighTheAshReachesThenWhereItIsGoing() {
        #expect(rows(AshFixture.santaMaria()) == [
            "Ash top: 13,000 ft", "Ash base: Surface", "Moving: SW at 10 kt",
            "Volcano: Santa Maria", "Advisory: 2026/732",
        ])
        #expect(AshFixture.santaMaria().keyFigures.first?.isLead == true)
    }

    @Test func turnsNorthOnBothSidesOfZero() {
        for degrees in [350.0, 10, 0, 360] {
            #expect(rows(AshFixture.santaMaria(["motionDeg": .number(degrees)])).contains("Moving: N at 10 kt"))
        }
    }

    @Test func saysWhenNoAshCouldBeSeenAndInventsNoHeight() {
        #expect(rows(AshFixture.clear()) == [
            "Ash: None identifiable in the latest advisory", "Volcano: Santa Maria", "Advisory: 2026/732",
        ])
    }

    @Test func saysWhyItIsModerateNeverThatItIsShownAsMinor() {
        #expect(AshFixture.santaMaria().severityNote
            == "Advice for aviation about ash in the air. Advisories carry no severity; every one is shown as moderate.")
    }

    @Test func saysWhenTheNextAdvisoryIsDueUntilTheEventHasEnded() {
        #expect(AshFixture.santaMaria().detailTimes(now: AshFixture.now).last?.label == "Next advisory due")
        var ended = AshFixture.santaMaria()
        ended.endedAt = AshFixture.now.addingTimeInterval(-3_600)
        #expect(ended.detailTimes(now: AshFixture.now).last?.label == "Ended")
        let last = AshFixture.santaMaria(["nextAdvisoryAt": nil])
        #expect(last.detailTimes(now: AshFixture.now).last?.label == "Updated")
    }

    @Test func theKeyCountsAdvisoriesInWords() {
        #expect(AshLayer.headline(count: nil, failed: false) == "Volcanic ash · loading…")
        #expect(AshLayer.headline(count: 0, failed: false) == "Volcanic ash · none in this view")
        #expect(AshLayer.headline(count: 1, failed: false) == "Volcanic ash · 1 advisory in this view")
        #expect(AshLayer.headline(count: 2, failed: false) == "Volcanic ash · 2 advisories in this view")
        #expect(AshLayer.headline(count: 2, failed: true) == "Volcanic ash didn’t load")
        // The server has never read the VAAC: none would be a claim it can't make.
        #expect(AshLayer.headline(count: 0, failed: false, empty: .noDataYet) == "Volcanic ash · no data yet")
        #expect(AshLayer.headline(count: 1, failed: false, empty: .noDataYet) == "Volcanic ash · 1 advisory in this view")
        // The VAAC has gone stale: the advisories may have expired with nothing new read.
        #expect(AshLayer.headline(count: 0, failed: false, empty: .noCurrentData) == "Volcanic ash · no current data")
        #expect(AshLayer.headline(count: 1, failed: false, empty: .noCurrentData) == "Volcanic ash · 1 advisory in this view")
    }
}

/// The layer: off by default, its own request, never in the hazard counts, saved with the filters.
@MainActor @Suite struct AshLayerTests {
    private func model(_ p: ScriptedProvider, filters: FilterStore? = nil) -> LiveMapModel {
        let m = LiveMapModel(provider: p, filters: filters, debounce: .zero)
        m.viewportDidChange(MapViewport(
            box: GeoBox(minLongitude: -180, minLatitude: -60, maxLongitude: 180, maxLatitude: 80), zoom: 2))
        return m
    }

    @Test func offByDefaultAndAskedForUngroupedOnlyWhenShown() async {
        let p = ScriptedProvider()
        let m = model(p)
        await m.settle()
        #expect(p.ashRequests.isEmpty && m.ash == nil)

        m.showsAsh = true
        await m.settle()
        #expect(p.ashRequests.map(\.query) == [EventQuery.volcanicAsh])
        // Zoom 6 or closer whatever the map's zoom, so the server never groups them.
        #expect(p.ashRequests.map(\.viewport.zoom) == [MapViewport.detailZoom])
        #expect(p.ashRequests.first?.viewport.box == m.viewport.box)
        #expect(m.ash?.events.map(\.type) == [.volcanicAsh])
        #expect(p.conflictRequests.isEmpty)

        // Closer than 6, the map's own zoom.
        m.viewportDidChange(MapViewport(
            box: GeoBox(minLongitude: -92, minLatitude: 14, maxLongitude: -91, maxLatitude: 15), zoom: 9))
        await m.settle()
        #expect(p.ashRequests.last?.viewport.zoom == 9)

        m.showsAsh = false
        #expect(m.ash == nil)
    }

    @Test func theQueryIsWarningsAtAnyAge() {
        let q = EventQuery.volcanicAsh
        #expect(q.types == [.volcanicAsh] && q.kinds == [.warning] && q.window == nil && !q.includeResolved)
    }

    @Test func anAdvisoryCanBeFoundAndSelected() async {
        let m = model(ScriptedProvider())
        m.showsAsh = true
        await m.settle()
        let id = AshFixture.santaMaria().id
        #expect(m.event(id: id) != nil)
        m.selectedEventID = id
        #expect(m.selectedEvent?.type == .volcanicAsh)
    }

    @Test func itsFailureLeavesTheHazardsAlone() async {
        let p = ScriptedProvider()
        p.ashFailure = URLError(.badServerResponse)
        let m = model(p)
        m.showsAsh = true
        await m.settle()
        #expect(m.phase == .loaded && m.ashFailed)
        p.ashFailure = nil
        m.reload()
        await m.settle()
        #expect(!m.ashFailed && m.ash != nil)

        // A later failure keeps the last answer, and says so; switched off, it is forgotten.
        p.ashFailure = URLError(.badServerResponse)
        m.reload()
        await m.settle()
        #expect(m.ashFailed && m.ash != nil)
        m.showsAsh = false
        #expect(!m.ashFailed && m.ash == nil)
    }

    @Test func theToggleIsSavedAndAnOlderBlobStillReads() async throws {
        let store = FilterStore(suiteName: "ash-layer-tests", key: "f")
        store.clear()
        model(ScriptedProvider(), filters: store).showsAsh = true
        #expect(store.load().showsAsh)
        #expect(LiveMapModel(provider: ScriptedProvider(), filters: store, debounce: .zero).showsAsh)

        // A blob saved before the layer existed: the rest is kept, ash is off.
        let defaults = try #require(UserDefaults(suiteName: "ash-layer-tests"))
        store.save(SavedFilters(showsConflicts: true, showsAsh: true))
        var blob = try #require(JSONSerialization.jsonObject(with: defaults.data(forKey: "f")!) as? [String: Any])
        blob["showsAsh"] = nil
        defaults.set(try JSONSerialization.data(withJSONObject: blob), forKey: "f")
        #expect(store.load().showsConflicts && !store.load().showsAsh)
        store.clear()
    }
}
