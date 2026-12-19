import Foundation
import Testing
@testable import ShieldCore

private let now = Date(timeIntervalSince1970: 1_800_000_000)

private func event(_ severity: Severity = .moderate, at lon: Double, _ lat: Double, in iso2: String? = nil) -> HazardEvent {
    var e = HazardEvent(id: UUID(), source: "test", type: .wind, kind: .warning, severity: severity, sourceSeverity: "",
                        title: "e", centroid: .init(latitude: lat, longitude: lon), observedAt: now, updatedAt: now,
                        fetchedAt: now)
    if let iso2 { e.countries = [EventCountry(iso2: iso2, relation: .within)] }
    return e
}

/// At zoom 4 a cell is 5.625° of longitude wide: -11.25° to -5.625° holds western Iberia.
private let iberia = EventCluster(
    centroid: .init(latitude: 40, longitude: -8), count: 2, maxSeverity: .severe, types: [.wind: 2],
    box: GeoBox(minLongitude: -9, minLatitude: 39, maxLongitude: -6, maxLatitude: 41))

/// Answers every box with `events`, as the server answers a bbox with every event that touches it.
/// With a `failure`, the first request fails and the next ones answer.
private final class BoxProvider: HazardEventProvider, @unchecked Sendable {
    // @unchecked: test-only; `lock` guards the fields.
    private let lock = NSLock()
    private var _viewports: [MapViewport] = []
    var viewports: [MapViewport] { lock.withLock { _viewports } }
    let events: [HazardEvent]
    let truncated: Bool
    private var failure: (any Error)?

    init(_ events: [HazardEvent], truncated: Bool = false, failure: (any Error)? = nil) {
        self.events = events
        self.truncated = truncated
        self.failure = failure
    }

    var isSampleData: Bool { false }
    func events(matching query: EventQuery) async throws -> [HazardEvent] { [] }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        let failure: (any Error)? = lock.withLock {
            _viewports.append(viewport)
            defer { self.failure = nil }
            return self.failure
        }
        if let failure { throw failure }
        return MapSnapshot(events: events, clusters: [], truncated: truncated, generatedAt: now)
    }
    func event(id: UUID) async throws -> HazardEvent? { nil }
    func detail(id: UUID) async throws -> EventDetail? { nil }
    func sources() async throws -> [Source] { [] }
    func countries() async throws -> [Country] { [] }
    func countrySummary(iso2: String) async throws -> CountrySummary? { nil }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    var supportsLiveChanges: Bool { false }
    func changes(after cursor: String?) -> AsyncThrowingStream<LiveUpdate, any Error> { AsyncThrowingStream { $0.finish() } }
}

@Suite struct ServerGridTests {
    /// The server's rule (backend `features/events/cluster.go`): same 64-point cell at the zoom asked for.
    @Test func aClusterHoldsTheEventsInItsCell() {
        #expect(iberia.contains(.init(latitude: 39.5, longitude: -6), atZoom: 4))
        // One cell east, though inside the cluster's box drawn wider.
        #expect(!iberia.contains(.init(latitude: 39.5, longitude: -5), atZoom: 4))
        // A zoom further in splits the same cell.
        #expect(!iberia.contains(.init(latitude: 39.5, longitude: -6), atZoom: 6))
        // Past Web Mercator's edge the latitude is clamped, never a crash.
        #expect(!iberia.contains(.init(latitude: 90, longitude: -8), atZoom: 4))
    }
}

@MainActor @Suite struct ClusterAreaTests {
    @Test func aServerClusterListsOnlyItsOwnEventsMostSevereFirst() async {
        let mine = [event(.moderate, at: -8, 40, in: "PT"), event(.severe, at: -6, 39.5, in: "ES")]
        let neighbour = event(.extreme, at: -5, 39.5, in: "ES")
        let p = BoxProvider(mine + [neighbour])
        let area = ClusterArea(cluster: iberia, zoom: 4, query: EventQuery(), provider: p)
        #expect(area.phase == .loading)
        await area.load()
        #expect(area.phase == .loaded)
        #expect(area.events.map(\.id) == [mine[1].id, mine[0].id])
        #expect(!area.truncated)
        // Asked unclustered, for the cluster's own box with a margin.
        #expect(p.viewports == [MapViewport(box: ClusterArea.requestBox(for: iberia), zoom: MapViewport.detailZoom)])
        #expect(area.countryCodes == ["ES", "PT"])
    }

    @Test func aCutListSaysSoOnlyWhenItsEventsAreMissing() async {
        let full = ClusterArea(cluster: iberia, zoom: 4, query: EventQuery(),
                               provider: BoxProvider([event(at: -8, 40), event(at: -7, 40)], truncated: true))
        await full.load()
        #expect(!full.truncated)
        let cut = ClusterArea(cluster: iberia, zoom: 4, query: EventQuery(),
                              provider: BoxProvider([event(at: -8, 40)], truncated: true))
        await cut.load()
        #expect(cut.truncated)
    }

    @Test func aFailureCanBeRetried() async {
        let area = ClusterArea(cluster: iberia, zoom: 4, query: EventQuery(),
                               provider: BoxProvider([event(at: -8, 40)], failure: URLError(.notConnectedToInternet)))
        await area.load()
        guard case .failed = area.phase else { Issue.record("expected a failure"); return }
        await area.load() // Retry
        #expect(area.phase == .loaded)
        #expect(area.events.count == 1)
    }

    @Test func theRequestKeepsTheEventsOnTheBoxsEdges() {
        // The request rounds to 4 decimals: an edge at x.00004 must not move inward past its event.
        let edge = EventCluster(centroid: .init(latitude: 40.00002, longitude: -8.00002), count: 2, maxSeverity: .severe,
                                types: [.wind: 2],
                                box: GeoBox(minLongitude: -8.00004, minLatitude: 40, maxLongitude: -8, maxLatitude: 40.00004))
        let box = ClusterArea.requestBox(for: edge)
        #expect(box.minLongitude <= -8.0001 && box.maxLatitude >= 40.0001)
        #expect(box.maxLongitude >= -7.9999 && box.minLatitude <= 39.9999)
        // And never past the world's edges, which the API refuses.
        let corner = EventCluster(centroid: .init(latitude: 89.99, longitude: 179.99), count: 2, maxSeverity: .severe,
                                  types: [.wind: 2],
                                  box: GeoBox(minLongitude: 179.98, minLatitude: 89.98, maxLongitude: 180, maxLatitude: 90))
        #expect(ClusterArea.requestBox(for: corner).maxLongitude == 180)
        #expect(ClusterArea.requestBox(for: corner).maxLatitude == 90)
    }

    @Test func aMapClusterHasItsEventsAlready() {
        let events = [event(.minor, at: 10, 50), event(.extreme, at: 10.1, 50.1)]
        let area = ClusterArea(events: events)
        #expect(area.phase == .loaded)
        #expect(area.count == 2)
        #expect(area.events.first?.severity == .extreme)
        #expect(area.box == GeoBox(minLongitude: 10, minLatitude: 50, maxLongitude: 10.1, maxLatitude: 50.1))
    }

    @Test func theModelListsACircleLiveButNotInReplay() async {
        let p = ScriptedProvider()
        let m = LiveMapModel(provider: p, debounce: .zero, now: { now })
        m.viewportDidChange(MapViewport(box: .world, zoom: 4))
        await m.settle()
        #expect(m.open(iberia))
        #expect(m.openArea?.count == 2)
        // The circles came from a zoom-4 request with the map's filters: the list asks with both.
        #expect(m.openArea?.zoom == 4)
        #expect(m.openArea?.query == m.query)
        // New filters change the circles: the old list closes.
        m.query.minimumSeverity = .severe
        #expect(m.openArea == nil)
        #expect(m.open(iberia))
        m.closeArea()
        #expect(m.openArea == nil)
        m.open(clustered: [event(at: 1, 1)])
        #expect(m.openArea?.count == 1)
        // Replay's circles are of then: no list of now for them, and an open one closes.
        m.startReplay()
        #expect(m.openArea == nil)
        #expect(!m.open(iberia))
        #expect(m.openArea == nil)
    }
}
