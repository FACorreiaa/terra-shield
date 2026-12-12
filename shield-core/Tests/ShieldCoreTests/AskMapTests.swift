import Foundation
import Testing
@testable import ShieldCore

private let at = Date(timeIntervalSince1970: 1_794_838_800) // 2026-11-16 14:20 UTC

private func event(type: HazardType = .earthquake) -> HazardEvent {
    HazardEvent(id: UUID(), source: "usgs", type: type, kind: .observed, severity: .moderate,
                sourceSeverity: nil, severityProvisional: false, title: "t",
                centroid: Coordinate(latitude: 19.4, longitude: -155.3), observedAt: at, updatedAt: at, fetchedAt: at)
}

/// Shows `shown` on the map and answers details by id; flights, bases and historic sites as asked.
private final class AskMapProvider: HazardEventProvider, @unchecked Sendable {
    private let lock = NSLock()
    private var _answers: [UUID: Result<EventDetail?, any Error>] = [:]
    private var _requests: [UUID: Int] = [:]
    let isSampleData = false
    let shown: [HazardEvent]
    let layers: Bool

    init(shown: [HazardEvent] = [], layers: Bool = true) {
        self.shown = shown
        self.layers = layers
    }

    var supportsAircraft: Bool { layers }
    var supportsBases: Bool { layers }
    var supportsHistoric: Bool { layers }

    func answer(_ id: UUID, with result: Result<EventDetail?, any Error>) { lock.withLock { _answers[id] = result } }
    func requests(for id: UUID) -> Int { lock.withLock { _requests[id] ?? 0 } }

    func events(matching query: EventQuery) async throws -> [HazardEvent] { [] }
    func event(id: UUID) async throws -> HazardEvent? { nil }
    func sources() async throws -> [Source] { [] }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        MapSnapshot(events: shown, clusters: [], truncated: false, generatedAt: at)
    }
    func detail(id: UUID) async throws -> EventDetail? {
        let answer = lock.withLock {
            _requests[id, default: 0] += 1
            return _answers[id]
        }
        guard let answer else { return nil }
        return try answer.get()
    }
}

@MainActor
private func loaded(_ p: AskMapProvider) async -> LiveMapModel {
    let m = LiveMapModel(provider: p, debounce: .zero)
    m.viewportDidChange(MapViewport(box: GeoBox(minLongitude: -160, minLatitude: 15, maxLongitude: -150, maxLatitude: 25), zoom: 6))
    await m.settle()
    return m
}

@MainActor @Suite struct AskMapTests {
    /// Filters change like the reader's own, and the old ones come back for Undo.
    @Test func filtersChangeAndCanBeUndone() async {
        let m = await loaded(AskMapProvider())
        let before = m.query
        let move = m.perform(.setFilters(AskFilterChange(types: [.volcano], minimumSeverity: .severe)))
        #expect(move == .filtersChanged(previous: before))
        #expect(m.query.types == [.volcano])
        #expect(m.query.minimumSeverity == .severe)
        #expect(m.perform(.setFilters(AskFilterChange(types: [.volcano]))) == nil, "nothing changed: nothing to undo")
        #expect(m.perform(.setFilters(AskFilterChange(types: [.conflict]))) == nil, "conflicts stay their own layer")
    }

    @Test func layersTurnOnAndOff() async {
        let m = await loaded(AskMapProvider())
        #expect(m.perform(.setLayer(.conflicts, on: true)) == nil)
        #expect(m.showsConflicts)
        _ = m.perform(.setLayer(.detections, on: true))
        _ = m.perform(.setLayer(.flights, on: true))
        #expect(m.showsDetections && m.showsFlights)
        _ = m.perform(.setLayer(.conflicts, on: false))
        #expect(!m.showsConflicts)
    }

    /// The server assumes every listed action was applied: a build without flights doesn't list them.
    @Test func capabilitiesAreWhatThisBuildCanDo() async {
        let all = await loaded(AskMapProvider())
        #expect(all.askCapabilities == AskCapability.allCases)
        let bare = await loaded(AskMapProvider(layers: false))
        #expect(!bare.askCapabilities.contains(.showFlights))
        #expect(!bare.askCapabilities.contains(.showBases))
        #expect(!bare.askCapabilities.contains(.showHistoric))
        #expect(bare.askCapabilities.contains(.showConflicts))
        _ = bare.perform(.setLayer(.flights, on: true))
        #expect(!bare.showsFlights)
    }

    @Test func cameraAndCountryAreLeftToTheView() async {
        let m = await loaded(AskMapProvider())
        let box = GeoBox(minLongitude: 170, minLatitude: -25, maxLongitude: -170, maxLatitude: -5)
        #expect(m.perform(.fit(box)) == .frame(box))
        let point = Coordinate(latitude: 19.42, longitude: -155.29)
        #expect(m.perform(.flyTo(point, zoom: nil)) == .fly(point, zoom: nil))
        #expect(m.perform(.openCountry(iso2: "pt")) == .openCountry(iso2: "PT"))
    }

    @Test func theHighlightIsTheModels() async {
        let m = await loaded(AskMapProvider())
        let ids = [UUID(), UUID()]
        #expect(m.perform(.highlight(ids)) == nil)
        #expect(m.highlightedEventIDs == Set(ids))
    }

    /// An event the map holds opens at once; another opens once its detail loads, or says why not.
    @Test func openingAnEventByItsID() async {
        let onMap = event(), elsewhere = event(type: .volcano), gone = UUID()
        let p = AskMapProvider(shown: [onMap])
        p.answer(elsewhere.id, with: .success(EventDetail(event: elsewhere, geometry: .point(elsewhere.centroid))))
        let m = await loaded(p)

        #expect(m.perform(.openEvent(onMap.id)) == .openEvent(onMap.id))
        #expect(m.selectedEvent == onMap)
        #expect(p.requests(for: onMap.id) <= 1, "no extra fetch to open it")

        m.open(eventID: elsewhere.id)
        #expect(m.relatedOpening == .loading(elsewhere.id))
        await m.settleRelated()
        #expect(m.selectedEvent?.id == elsewhere.id)

        m.open(eventID: gone)
        await m.settleRelated()
        #expect(m.relatedOpening == .gone(gone))
        #expect(m.selectedEventID == elsewhere.id, "the open one stays")
    }

    /// Citation rows: from the map when it has the event, else fetched once; gone and failed said.
    @Test func citationsResolveOnce() async {
        let onMap = event(), elsewhere = event(type: .volcano), gone = UUID(), failing = UUID()
        let p = AskMapProvider(shown: [onMap])
        p.answer(elsewhere.id, with: .success(EventDetail(event: elsewhere, geometry: .point(elsewhere.centroid))))
        p.answer(failing, with: .failure(URLError(.timedOut)))
        let m = await loaded(p)
        let c = AskCitations(provider: p)

        await c.resolve([onMap.id, elsewhere.id, gone, failing], known: m.event(id:))
        #expect(c.states[onMap.id] == .loaded(onMap))
        #expect(c.states[elsewhere.id] == .loaded(elsewhere))
        #expect(c.states[gone] == .gone)
        #expect(c.states[failing] == .failed)
        #expect(p.requests(for: onMap.id) == 0)

        await c.resolve([elsewhere.id, failing], known: m.event(id:))
        #expect(p.requests(for: elsewhere.id) == 1, "fetched once per conversation")
        #expect(p.requests(for: failing) == 2, "a failure is tried again")

        c.reset()
        #expect(c.states.isEmpty)
    }
}
