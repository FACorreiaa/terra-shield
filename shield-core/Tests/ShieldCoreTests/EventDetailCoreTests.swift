import Foundation
import Testing
@testable import ShieldCore

private let at = Date(timeIntervalSince1970: 1_794_838_800) // 2026-11-16 14:20 UTC

private func changes(_ json: String) -> [Change] {
    let object = try! JSONDecoder().decode([String: JSONValue].self, from: Data(json.utf8))
    return Change.parse(object)
}

private func event(
    source: String = "gdacs", type: HazardType = .tropicalCyclone, kind: EventKind = .observed,
    severity: Severity = .severe, sourceSeverity: String? = nil, provisional: Bool = false,
    attrs: [String: JSONValue] = [:]
) -> HazardEvent {
    HazardEvent(id: UUID(), source: source, type: type, kind: kind, severity: severity,
                sourceSeverity: sourceSeverity, severityProvisional: provisional, title: "t",
                centroid: Coordinate(latitude: 0, longitude: 0), observedAt: at, updatedAt: at,
                fetchedAt: at, attrs: attrs)
}

// MARK: - Timeline

@Suite struct EventRevisionTests {
    @Test func aSeverityChangeNamesBothLevels() {
        let r = EventRevision(at: at, changes: changes(#"{"severity": {"from": "moderate", "to": "severe"}}"#))
        #expect(r.words == "Severity Moderate → Severe")
    }

    @Test func otherChangesFollowInReadingOrder() {
        let r = EventRevision(at: at, changes: changes(#"""
        {"geometry": {"changed": true}, "severity": {"from": "minor", "to": "severe"}}
        """#))
        #expect(r.words == "Severity Minor → Severe · area updated")
        let gdacs = EventRevision(at: at, changes: changes(#"""
        {"geometry": {"changed": true}, "sourceSeverity": {"from": "48470 ha", "to": "48484 ha"}}
        """#))
        #expect(gdacs.words == "Source now says “48484 ha” · area updated")
        let resolved = EventRevision(at: at, changes: changes(#"""
        {"status": {"from": "active", "to": "resolved"}, "endedAt": {"from": null, "to": "2026-11-19T10:09:07Z"}}
        """#))
        #expect(resolved.words == "Resolved")
    }

    @Test func aSeverityWithoutItsOldLevelSaysWhereItIsNow() {
        let r = EventRevision(at: at, changes: changes(#"{"severity": {"from": null, "to": "minor"}}"#))
        #expect(r.words == "Severity now Minor")
    }

    @Test func theTimelineLeavesOutRenamesAndEmptyRevisions() {
        let e = event()
        let detail = EventDetail(event: e, geometry: .point(e.centroid), revisions: [
            EventRevision(at: at, changes: changes(#"{"title": {"from": "a", "to": "b"}}"#)),
            EventRevision(at: at.addingTimeInterval(-60), changes: []),
            EventRevision(at: at.addingTimeInterval(-120), changes: changes(#"{"geometry": {"changed": true}}"#)),
        ])
        #expect(detail.timeline.map(\.words) == ["Area updated"])
    }
}

// MARK: - Severity labels (backend S1.x, owner 2026-11-19)

@Suite struct SeverityBasisTests {
    @Test func windSpeedNamesTheDecidingNumber() {
        let e = event(sourceSeverity: "Green alert, Hurricane/Typhoon > 74 mph (maximum wind speed of 194 km/h)",
                      attrs: ["severityBasis": "wind", "severityValue": 240.7392, "severityUnit": "km/h",
                              "alertLevel": "Green"])
        #expect(e.severityRating == "Rated by wind speed · 241 km/h")
        #expect(e.severityNote == "GDACS’s own alert is Green.")
    }

    @Test func burnedAreaNamesTheDecidingNumber() {
        let e = event(type: .wildfire, severity: .extreme,
                      attrs: ["severityBasis": "area", "severityValue": 48484, "severityUnit": "ha",
                              "alertLevel": "Green"])
        #expect(e.severityRating == "Rated by burned area · 48,484 ha")
        #expect(e.severityNote == "GDACS’s own alert is Green.")
    }

    @Test func theAlertDecidingNeedsNoLabel() {
        let e = event(attrs: ["severityBasis": "alert", "alertLevel": "Orange"])
        #expect(e.severityRating == nil)
        #expect(e.severityNote == nil)
    }

    @Test func aPrescribedBurnWinsOverTheProvisionalWords() {
        let e = event(source: "eonet", type: .wildfire, severity: .minor, sourceSeverity: "1,402 acres burned",
                      provisional: true,
                      attrs: ["prescribed": true, "magnitudeValue": 1401.8, "magnitudeUnit": "acres"])
        #expect(e.isPrescribed)
        #expect(e.severityRating == "Prescribed burn")
        #expect(e.severityNote == "A planned, controlled fire, shown as minor whatever its size.")
        #expect(!e.showsProvisional)
    }

    @Test func provisionalWordsFollowDesignFive() {
        let fire = event(source: "eonet", type: .wildfire, severity: .moderate, provisional: true,
                         attrs: ["magnitudeValue": 2378.77, "magnitudeUnit": "acres"])
        #expect(fire.severityRating == nil)
        #expect(fire.showsProvisional)
        #expect(fire.severityNote == "Estimated from burned area; the source publishes no severity.")
        let volcano = event(source: "eonet", type: .volcano, severity: .minor, provisional: true)
        #expect(volcano.severityNote == "The source publishes no scale; shown as minor until an official source rates it.")
    }
}

// MARK: - Key figures (DESIGN.md §10.3 item 4)

@Suite struct KeyFigureTests {
    @Test func earthquakeLeadsWithMagnitude() {
        let e = event(source: "usgs", type: .earthquake,
                      attrs: ["mag": 6.1, "magType": "mww", "depthKm": 10, "pagerAlert": "green",
                              "tsunami": true, "reviewStatus": "reviewed"])
        #expect(e.keyFigures.map(\.label) == ["Magnitude", "Depth", "PAGER", "Tsunami", "Review"])
        #expect(e.keyFigures.first?.value == "6.1 mww")
        #expect(e.keyFigures.first?.isLead == true)
        #expect(e.keyFigures[1].value == "10 km")
        #expect(e.keyFigures[2].value == "Green")
        #expect(e.keyFigures[3].value == "Possible (USGS flag)")
        #expect(e.keyFigures[4].value == "Reviewed")
    }

    @Test func cycloneShowsItsWindInTheSourcesUnit() {
        let e = event(attrs: ["severityValue": 83.3328, "severityUnit": "km/h", "vulnerability": "High",
                              "populationText": "28 million in Tropical Storm"])
        #expect(e.keyFigures.map(\.label) == ["Max wind", "Population", "Vulnerability"])
        #expect(e.keyFigures[0].value == "83 km/h")
        #expect(e.keyFigures[1].value == "28 million in Tropical Storm")
    }

    @Test func wildfiresShowTheirBurnedArea() {
        let eonet = event(source: "eonet", type: .wildfire,
                          attrs: ["magnitudeValue": 2378.77, "magnitudeUnit": "acres"])
        #expect(eonet.keyFigures.map(\.value) == ["2,379 acres"])
        let hectare = event(source: "eonet", type: .wildfire,
                            attrs: ["magnitudeValue": 5000, "magnitudeUnit": "hectare"])
        #expect(hectare.keyFigures.map(\.value) == ["5,000 ha"])
        let gdacs = event(type: .wildfire, attrs: ["severityValue": 48484, "severityUnit": "ha"])
        #expect(gdacs.keyFigures.first == KeyFigure(label: "Burned area", value: "48,484 ha", isLead: true))
    }

    @Test func aValueWithoutAKnownMeaningIsNotShown() {
        // GDACS floods send "Magnitude 0"; a flood's value has no label we can stand behind.
        let flood = event(type: .flood, attrs: ["severityValue": 0, "severityUnit": ""])
        #expect(flood.keyFigures.isEmpty)
        let noUnit = event(attrs: ["severityValue": 120])
        #expect(noUnit.keyFigures.isEmpty)
    }

    @Test func warningsShowTheCapAxesApart() {
        let e = event(source: "meteoalarm", type: .wind, kind: .warning,
                      attrs: ["urgency": "Immediate", "certainty": "Likely", "sender": "Deutscher Wetterdienst",
                              "areas": ["Kreis Harz", "Goslar"]])
        #expect(e.keyFigures.map(\.label) == ["Urgency", "Certainty", "Issued by", "Areas"])
        #expect(e.keyFigures.last?.value == "Kreis Harz, Goslar")
    }
}

// MARK: - Times

@Suite struct DetailTimesTests {
    @Test func olderThanADayCarriesTheDate() {
        let now = at
        #expect(Freshness.stamp(now.addingTimeInterval(-720), now: now) == "12 min ago · 14:08 UTC")
        #expect(Freshness.stamp(now.addingTimeInterval(-3 * 86_400), now: now) == "3 d ago · 13 Nov, 14:20 UTC")
        #expect(Freshness.stamp(now.addingTimeInterval(2 * 86_400), now: now) == "in 2 d · 18 Nov, 14:20 UTC")
    }

    @Test func warningsEndWhenTheyExpire() {
        var e = event(source: "meteoalarm", kind: .warning, attrs: ["expiresAt": "2026-11-16T18:00:00Z"])
        e.startedAt = at.addingTimeInterval(-3600)
        #expect(e.detailTimes(now: at).map(\.label) == ["Started", "Observed", "Updated", "Expires"])
        #expect(e.detailTimes(now: at).last?.date == Date(timeIntervalSince1970: 1_794_852_000))
        var ended = event()
        ended.endedAt = at
        #expect(ended.detailTimes(now: at).map(\.label) == ["Observed", "Updated", "Ended"])
    }

    @Test func aWarningThatHasNotBegunStarts() {
        // MeteoAlarm issues warnings ahead of their onset: "Starts in 7 h", never "Started in".
        var e = event(source: "meteoalarm", kind: .warning)
        e.startedAt = at.addingTimeInterval(7 * 3600)
        #expect(e.detailTimes(now: at).first?.label == "Starts")
        #expect(e.detailTimes(now: at.addingTimeInterval(8 * 3600)).first?.label == "Started")
    }
}

// MARK: - The model's detail

/// Answers detail requests from a table the test fills: an EventDetail, nil (404), or an error.
private final class DetailProvider: HazardEventProvider, @unchecked Sendable {
    private let lock = NSLock()
    private var _answers: [UUID: Result<EventDetail?, any Error>] = [:]
    let isSampleData = false
    let events: [HazardEvent]

    init(events: [HazardEvent]) { self.events = events }

    func answer(_ id: UUID, with result: Result<EventDetail?, any Error>) { lock.withLock { _answers[id] = result } }

    func events(matching query: EventQuery) async throws -> [HazardEvent] { [] }
    func event(id: UUID) async throws -> HazardEvent? { nil }
    func sources() async throws -> [Source] { [] }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        MapSnapshot(events: events, clusters: [], truncated: false, generatedAt: at)
    }
    // Held answers are read when asked for, as a server's are, and handed over on release.
    private var _held: Set<UUID> = []
    private var _requests: [UUID: Int] = [:]
    func hold(_ id: UUID) { _ = lock.withLock { _held.insert(id) } }
    func release(_ id: UUID) { _ = lock.withLock { _held.remove(id) } }
    func requests(for id: UUID) -> Int { lock.withLock { _requests[id] ?? 0 } }

    func detail(id: UUID) async throws -> EventDetail? {
        let answer = lock.withLock {
            _requests[id, default: 0] += 1
            return _answers[id]
        }
        while lock.withLock({ _held.contains(id) }) { await Task.yield() }
        guard let answer else { return nil }
        return try answer.get()
    }
}

@MainActor @Suite struct SelectedDetailTests {
    let e = event()

    @Test func aLoadedDetailCarriesItsTimelineAndArea() async throws {
        let p = DetailProvider(events: [e])
        let ring = [Coordinate(latitude: 0, longitude: 0), Coordinate(latitude: 1, longitude: 0),
                    Coordinate(latitude: 1, longitude: 1), Coordinate(latitude: 0, longitude: 0)]
        let d = EventDetail(event: e, geometry: .polygons([[ring]]),
                            revisions: [EventRevision(at: at, changes: changes(#"{"geometry": {"changed": true}}"#))])
        p.answer(e.id, with: .success(d))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        #expect(m.selectedDetail == .loading)
        await m.settleArea()
        #expect(m.selectedDetail == .loaded(d))
        #expect(m.selectedGeometry == d.geometry)
        m.selectedEventID = nil
        #expect(m.selectedDetail == nil)
    }

    @Test func anEventOutOfViewStillShowsFromItsDetail() async throws {
        // Selected by id (a deep link, or panned away): nothing in the snapshot holds it.
        let p = DetailProvider(events: [])
        p.answer(e.id, with: .success(EventDetail(event: e, geometry: .point(e.centroid))))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        #expect(m.selectedEvent?.id == e.id)
    }

    @Test func aMissingEventIsGone() async throws {
        let p = DetailProvider(events: [e])
        p.answer(e.id, with: .success(nil))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.viewportDidChange(MapViewport(box: .world, zoom: 9))
        await m.settle()
        m.selectedEventID = e.id
        await m.settleArea()
        #expect(m.selectedDetail == .gone(e))
    }

    @Test func anIdNeverSeenThatIsMissingClearsTheSelection() async throws {
        // Nothing to say what it was, so nothing stays selected with nothing on screen.
        let p = DetailProvider(events: [])
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = UUID()
        await m.settleArea()
        #expect(m.selectedEventID == nil)
        #expect(m.selectedDetail == nil)
    }

    @Test func anEventChosenElsewhereFollowsItsLiveUpdates() async throws {
        // Opened from a country's overview, outside the map's snapshot, then resolved (PR #23:
        // MeteoAlarm warnings a feed drops arrive as resolved).
        let p = DetailProvider(events: [])
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.select(e)
        var resolved = e
        resolved.status = .resolved
        resolved.endedAt = at
        m.apply(.upsert(resolved))
        #expect(m.selectedEvent?.status == .resolved)
    }

    @Test func aFailedRefreshKeepsTheLastDetail() async throws {
        let p = DetailProvider(events: [e])
        let d = EventDetail(event: e, geometry: .point(e.centroid))
        p.answer(e.id, with: .success(d))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        p.answer(e.id, with: .failure(URLError(.timedOut)))
        m.apply(.upsert(e))
        await m.settleArea()
        #expect(m.selectedDetail == .loaded(d))
    }

    // MARK: Also reported by (ADR 41)

    private func link(to other: HazardEvent) -> RelatedEvent {
        RelatedEvent(id: other.id, source: other.source, type: other.type, kind: other.kind,
                     status: other.status, title: other.title)
    }

    /// The other report replaces this one only once it has loaded: never an empty sheet between.
    @Test func aRelatedReportOpensInThisOnesPlace() async throws {
        let other = event()
        let p = DetailProvider(events: [e])
        let mine = EventDetail(event: e, geometry: .point(e.centroid), related: [link(to: other)])
        let theirs = EventDetail(event: other, geometry: .point(other.centroid), related: [link(to: e)])
        p.answer(e.id, with: .success(mine))
        p.answer(other.id, with: .success(theirs))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        m.open(link(to: other))
        #expect(m.relatedOpening == .loading(other.id))
        #expect(m.selectedDetail == .loaded(mine))
        await m.settleRelated()
        #expect(m.selectedEventID == other.id)
        #expect(m.selectedEvent?.id == other.id) // though the map doesn't hold it
        #expect(m.selectedDetail == .loaded(theirs))
        #expect(m.relatedOpening == nil)
    }

    @Test func aRelatedReportThatDoesntOpenSaysWhyAndKeepsThisOne() async throws {
        let other = event()
        let p = DetailProvider(events: [e])
        p.answer(e.id, with: .success(EventDetail(event: e, geometry: .point(e.centroid))))
        p.answer(other.id, with: .failure(URLError(.timedOut)))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        m.open(link(to: other))
        await m.settleRelated()
        #expect(m.relatedOpening == .failed(other.id))
        #expect(m.selectedEventID == e.id)
        p.answer(other.id, with: .success(nil))
        m.open(link(to: other))
        await m.settleRelated()
        #expect(m.relatedOpening == .gone(other.id))
        #expect(m.selectedEventID == e.id)
        m.selectedEventID = nil
        #expect(m.relatedOpening == nil)
    }

    /// Waits for the model to ask for `id`, with its answer still held.
    private func opening(_ m: LiveMapModel, _ other: HazardEvent, from p: DetailProvider) async {
        let asked = p.requests(for: other.id)
        m.open(link(to: other))
        while p.requests(for: other.id) == asked { await Task.yield() }
    }

    private func held(_ others: [HazardEvent]) async -> (DetailProvider, LiveMapModel) {
        let p = DetailProvider(events: [e])
        for x in [e] + others { p.answer(x.id, with: .success(EventDetail(event: x, geometry: .point(x.centroid)))) }
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        for x in others { p.hold(x.id) }
        return (p, m)
    }

    /// Closed, or moved on, with the answer still to come: it must not open by itself.
    @Test func aRelatedReportIsDroppedWhenTheSelectionMovesOn() async throws {
        let other = event(), third = event()
        for next in [nil, third.id] {
            let (p, m) = await held([other])
            p.answer(third.id, with: .success(EventDetail(event: third, geometry: .point(third.centroid))))
            await opening(m, other, from: p)
            let late = m.relatedRequest
            m.selectedEventID = next
            p.release(other.id)
            await late?.value
            #expect(m.selectedEventID == next)
            #expect(m.relatedOpening == nil)
        }
    }

    @Test func theLastRelatedReportTappedWins() async throws {
        let first = event(), second = event()
        let (p, m) = await held([first, second])
        await opening(m, first, from: p)
        let late = m.relatedRequest
        await opening(m, second, from: p)
        p.release(second.id)
        await m.settleRelated()
        p.release(first.id)
        await late?.value
        #expect(m.selectedEventID == second.id)
    }

    /// Withdrawn after the server answered but before the answer came: never opened as active.
    @Test func aRelatedReportWithdrawnWhileItLoadsIsGone() async throws {
        let other = event()
        let (p, m) = await held([other])
        await opening(m, other, from: p)
        let late = m.relatedRequest
        m.apply(.removed(other.id))
        p.release(other.id)
        await late?.value
        #expect(m.relatedOpening == .gone(other.id))
        #expect(m.selectedEventID == e.id)
    }

    @Test func aRelatedReportChangedWhileItLoadsOpensAsChanged() async throws {
        let other = event()
        let (p, m) = await held([other])
        await opening(m, other, from: p)
        var resolved = other
        resolved.status = .resolved
        p.answer(other.id, with: .success(EventDetail(event: resolved, geometry: .point(other.centroid))))
        m.apply(.upsert(resolved))
        #expect(m.relatedOpening == .loading(other.id))
        p.release(other.id)
        await m.settleRelated()
        #expect(m.selectedEventID == other.id)
        #expect(m.selectedEvent?.status == .resolved)
    }

    /// VoiceOver goes to the title of a report opened from a link, not of every marker tapped.
    @Test func onlyAReportOpenedFromALinkAsksForFocus() async throws {
        let other = event()
        let (p, m) = await held([other])
        #expect(!m.openedFromLink)
        await opening(m, other, from: p)
        p.release(other.id)
        await m.settleRelated()
        #expect(m.openedFromLink)
        m.selectedEventID = e.id
        #expect(!m.openedFromLink)
    }

    /// Once: the detail shown again later (after a search, or a live update) leaves VoiceOver where
    /// it was. A late call for the report before leaves the new one's request alone.
    @Test func theTitleOfAReportOpenedFromALinkIsFocusedOnce() async throws {
        let other = event()
        let (p, m) = await held([other])
        await opening(m, other, from: p)
        p.release(other.id)
        await m.settleRelated()
        #expect(m.openedFromLink)
        m.titleFocused(e.id)
        #expect(m.openedFromLink, "a late call for the last report cleared this one's")
        m.titleFocused(other.id)
        #expect(!m.openedFromLink)
        #expect(m.selectedEventID == other.id)
    }

    /// Gone, then a refetch fails: still Gone, with its links, not a bare failure.
    @Test func aFailedRefreshKeepsGone() async throws {
        let other = event()
        let p = DetailProvider(events: [e])
        p.answer(e.id, with: .success(EventDetail(event: e, geometry: .point(e.centroid), related: [link(to: other)])))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.viewportDidChange(MapViewport(box: .world, zoom: 9))
        await m.settle()
        m.selectedEventID = e.id
        await m.settleArea()
        m.apply(.removed(e.id))
        p.answer(e.id, with: .failure(URLError(.timedOut)))
        m.apply(.upsert(e))
        await m.settleArea()
        #expect(m.selectedDetail == .gone(e, related: [link(to: other)]))
    }

    /// Withdrawn by its source, a report keeps its links: the others may still be published, and
    /// are then the reader's way on.
    @Test func aWithdrawnReportKeepsItsRelatedReports() async throws {
        let other = event()
        for retracted in [true, false] {
            let p = DetailProvider(events: [e])
            let mine = EventDetail(event: e, geometry: .point(e.centroid), related: [link(to: other)])
            p.answer(e.id, with: .success(mine))
            let m = LiveMapModel(provider: p, debounce: .zero)
            m.viewportDidChange(MapViewport(box: .world, zoom: 9))
            await m.settle()
            m.selectedEventID = e.id
            await m.settleArea()
            if retracted {
                m.apply(.removed(e.id))
            } else {
                // A live update's refetch finds it no longer published (a 404).
                p.answer(e.id, with: .success(nil))
                m.apply(.upsert(e))
                await m.settleArea()
            }
            #expect(m.selectedDetail == .gone(e, related: [link(to: other)]), "retracted: \(retracted)")
            #expect(m.selectedDetail?.related.map(\.id) == [other.id])

            // Gone already, and a later refetch finds it gone again: the links stay.
            p.answer(e.id, with: .success(nil))
            m.apply(.upsert(e))
            await m.settleArea()
            #expect(m.selectedDetail == .gone(e, related: [link(to: other)]), "again, retracted: \(retracted)")
        }
    }

    @Test func aFirstFailureSaysSo() async throws {
        let p = DetailProvider(events: [e])
        p.answer(e.id, with: .failure(URLError(.timedOut)))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.selectedEventID = e.id
        await m.settleArea()
        #expect(m.selectedDetail == .failed)
    }

    @Test func anEventTheSourceRetractsStaysOpenAsGone() async throws {
        let p = DetailProvider(events: [e])
        p.answer(e.id, with: .success(EventDetail(event: e, geometry: .point(e.centroid))))
        let m = LiveMapModel(provider: p, debounce: .zero)
        m.viewportDidChange(MapViewport(box: .world, zoom: 9))
        await m.settle()
        m.selectedEventID = e.id
        await m.settleArea()
        m.apply(.removed(e.id))
        #expect(m.selectedEventID == e.id)
        #expect(m.selectedDetail == .gone(e))
        #expect(m.selectedEvent?.id == e.id)
        #expect(m.snapshot?.events.isEmpty == true)
    }
}

extension JSONValue: ExpressibleByStringLiteral, ExpressibleByFloatLiteral,
    ExpressibleByIntegerLiteral, ExpressibleByBooleanLiteral,
    ExpressibleByArrayLiteral {
    public init(stringLiteral value: String) { self = .string(value) }
    public init(floatLiteral value: Double) { self = .number(value) }
    public init(integerLiteral value: Int) { self = .number(Double(value)) }
    public init(booleanLiteral value: Bool) { self = .bool(value) }
    public init(arrayLiteral elements: JSONValue...) { self = .array(elements) }
}

// MARK: - Show on map

@Suite struct EventFrameTests {
    @Test func aPointGetsAFixedSpan() {
        let box = EventGeometry.point(Coordinate(latitude: 10, longitude: 20))
            .frame(around: Coordinate(latitude: 10, longitude: 20))
        #expect(box == GeoBox(minLongitude: 19, minLatitude: 9, maxLongitude: 21, maxLatitude: 11))
    }

    @Test func anAreaIsPaddedByAFifthEachSide() {
        let ring = [(0.0, 0.0), (10, 0), (10, 5), (0, 5), (0, 0)].map { Coordinate(latitude: $0.1, longitude: $0.0) }
        let box = EventGeometry.polygons([[ring]]).frame(around: Coordinate(latitude: 2.5, longitude: 5))
        #expect(box == GeoBox(minLongitude: -2, minLatitude: -1, maxLongitude: 12, maxLatitude: 6))
    }

    @Test func anAreaAcrossTheAntimeridianStaysOneBox() {
        let ring = [(170.0, 0.0), (-170, 0), (-170, 10), (170, 10), (170, 0)].map { Coordinate(latitude: $0.1, longitude: $0.0) }
        let box = EventGeometry.polygons([[ring]]).frame(around: Coordinate(latitude: 5, longitude: 180))
        #expect(box.crossesAntimeridian)
        #expect(box.minLongitude == 166 && box.maxLongitude == -166)
    }
}

// MARK: - Tsunami (S1.11, #25)

@Suite struct TsunamiDetailTests {
    private func forecast(band: String = "1–3 m", provisional: Bool = false) -> HazardEvent {
        event(source: "tsunami", type: .tsunami, kind: .forecast, severity: .severe, provisional: provisional, attrs: [
            "center": "PTWC", "product": "WEPA40", "bulletin": 3, "incident": "x",
            "epicenter": [160.0, 52.5], "geometry": "epicenter", "magnitude": 8.8, "magnitudeType": "Mww",
            "guidance": true,
            "forecast": .array([
                .object(["band": .string(band), "severity": "severe",
                         "places": ["Japan", "Russia"], "countries": ["JP", "RU"]]),
                .object(["band": "0.3–1 m", "severity": "moderate", "places": ["Hawaii"], "countries": ["US"]]),
            ]),
            "unmatchedPlaces": ["Wake Island"],
        ])
    }

    private var warning: HazardEvent {
        event(source: "tsunami", type: .tsunami, kind: .warning, severity: .extreme, attrs: [
            "center": "NTWC", "product": "WEAK51", "bulletin": 2, "incident": "y",
            "epicenter": [160.0, 52.5], "geometry": "zones", "magnitude": 8.8,
            "zones": ["AKZ185", "AKZ187"],
            "areas": ["Chignik Bay, Alaska to Samalga Pass, Alaska", "Samalga Pass, Alaska to Attu, Alaska"],
            "zonesUnresolved": ["PZZ530", "BCZ921"],
        ])
    }

    @Test func aForecastIsGuidanceNotAWarning() {
        #expect(forecast().severityNote == "Guidance for national authorities, not a warning.")
        #expect(warning.severityNote == nil)
    }

    @Test func hazardousWavesBeforeHeightsSayTheLevelIsProvisional() {
        let early = forecast(band: "hazardous waves possible", provisional: true)
        #expect(early.severityNote == "Guidance for national authorities, not a warning. Rated severe until wave heights are forecast.")
    }

    @Test func aForecastLeadsWithItsHighestBandThenEachBandsPlaces() {
        let f = forecast().keyFigures
        #expect(f.map(\.label) == ["Highest waves", "1–3 m", "0.3–1 m", "Also listed", "Earthquake", "Issued by", "Bulletin"])
        #expect(f[0] == KeyFigure(label: "Highest waves", value: "1–3 m", isLead: true))
        #expect(f[1].value == "Japan, Russia")
        #expect(f[3].value == "Wake Island")
        #expect(f[4].value == "M8.8 Mww")
        #expect(f[5].value == "Pacific Tsunami Warning Center")
        #expect(f[6].value == "No. 3")
    }

    @Test func aUSWarningListsItsCoastsAndWhatTheMapCannotDraw() {
        let f = warning.keyFigures
        #expect(f.map(\.label) == ["Coasts", "Not on the map", "Earthquake", "Issued by", "Bulletin"])
        // Segment descriptions hold commas of their own, so they are set apart by semicolons.
        #expect(f[0].value == "Chignik Bay, Alaska to Samalga Pass, Alaska; Samalga Pass, Alaska to Attu, Alaska")
        // Marine zones (PZZ…) are never drawn, so they aren't counted as missing.
        #expect(f[1].value == "1 zone without a shape (BCZ921)")
        #expect(f[2].value == "M8.8")
        #expect(f[3].value == "National Tsunami Warning Center")
    }

    @Test func onlyMarineZonesLeaveNothingToSay() {
        var w = warning
        w.attrs["zonesUnresolved"] = ["PZZ530", "AMZ650", "GMZ032"]
        #expect(!w.keyFigures.map(\.label).contains("Not on the map"))
    }

    @Test func aForecastsExpiryIsOurSafetyNetNotTheCentres() {
        // #25: a forecast's expiresAt is Shield's 12 h net; PTWC gives none.
        var f = forecast()
        f.attrs["expiresAt"] = "2026-11-16T18:00:00Z"
        #expect(f.detailTimes(now: at).last?.label == "Shown until")
        var w = warning
        w.attrs["expiresAt"] = "2026-11-16T18:00:00Z"
        #expect(w.detailTimes(now: at).last?.label == "Expires")
    }

    @Test func anEpicentreMarkerSaysWhereTheWavesAreNot() {
        #expect(forecast().locationNote == "Shown at the earthquake’s epicentre. The waves reach the places listed below.")
        #expect(warning.locationNote == nil)
    }
}
