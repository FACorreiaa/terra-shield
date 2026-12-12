import MapKit
import Observation
import ShieldCore
import XCTest
@testable import Shield

/// The selected event never gives way to a local cluster (DESIGN.md §10.6): two sources often report one
/// volcano from the same spot, and MapKit would fold the open report's marker into a "2".
///
/// The map is driven from the model as `HazardMapView.update` drives it: every change of the selection,
/// the test's own or the map delegate's, is applied again on the next turn of the run loop.
@MainActor
final class SelectedMarkerTests: XCTestCase {
    private var window: UIWindow?
    private let provider = CountingProvider()
    private lazy var model = LiveMapModel(provider: provider, debounce: .zero)
    private lazy var coordinator: HazardMapView.Coordinator = {
        let coordinator = HazardMapView.Coordinator(model: model)
        coordinator.clusterAdded = { [unowned self] in addedClusters.append($0) }
        return coordinator
    }()
    /// The events of each local cluster MapKit drew, in order.
    private var addedClusters: [Set<UUID>] = []
    private let spot = Coordinate(latitude: 19.421, longitude: -155.287)
    private var snapshot = MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: .now)
    /// At or past zoom 6, where MapKit clusters markers locally.
    private var zoomedIn = true

    override func tearDown() async throws {
        window?.isHidden = true
        window = nil
        try await super.tearDown()
    }

    private func event(_ source: String) -> HazardEvent {
        HazardEvent(id: UUID(), source: source, type: .volcano, kind: .observed, severity: .moderate,
                    sourceSeverity: "", title: source, centroid: spot, observedAt: .now, updatedAt: .now, fetchedAt: .now)
    }

    private func shownMap(_ events: [HazardEvent]) throws -> MKMapView {
        provider.events = events
        snapshot = MapSnapshot(events: events, clusters: [], truncated: false, generatedAt: .now)
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 390, height: 844)
        let host = UIViewController()
        let map = HazardMapView(model: model).makeMap(coordinator)
        map.frame = window.bounds
        host.view = map
        window.rootViewController = host
        window.makeKeyAndVisible()
        self.window = window
        map.setRegion(region(span: 0.5), animated: false)
        render()
        follow()
        return map
    }

    private func region(span: Double) -> MKCoordinateRegion {
        MKCoordinateRegion(center: CLLocationCoordinate2D(latitude: spot.latitude, longitude: spot.longitude),
                           span: MKCoordinateSpan(latitudeDelta: span, longitudeDelta: span))
    }

    private func render() {
        coordinator.apply(snapshot: snapshot, selectedID: model.selectedEventID, localClustering: zoomedIn, staleSources: [])
    }

    private func follow() {
        // Observation calls back off the main actor; the test is only touched on it.
        struct Test: @unchecked Sendable { weak var test: SelectedMarkerTests? }
        let this = Test(test: self)
        withObservationTracking { _ = model.selectedEventID } onChange: {
            Task { @MainActor in
                guard let test = this.test, test.window != nil else { return }
                test.render()
                test.follow()
            }
        }
    }

    /// Opened from another report's "Also reported by", or a list: not a tap on its marker.
    private func open(_ event: HazardEvent?) {
        if let event { model.select(event) } else { model.selectedEventID = nil }
    }

    private func tap(_ event: HazardEvent, on map: MKMapView) throws {
        map.selectAnnotation(try XCTUnwrap(annotation(event, on: map)), animated: false)
    }

    private func wait(_ what: String, until done: () -> Bool) {
        for _ in 0..<200 where !done() { RunLoop.main.run(until: Date().addingTimeInterval(0.05)) }
        XCTAssertTrue(done(), what)
    }

    /// Checks `holds` on every turn of the run loop for a second: a state MapKit passes through counts.
    private func always(_ what: String, _ holds: () -> Bool) {
        let end = Date().addingTimeInterval(1)
        while Date() < end {
            guard holds() else { return XCTFail(what) }
            RunLoop.main.run(until: Date().addingTimeInterval(0.01))
        }
    }

    private func annotation(_ event: HazardEvent, on map: MKMapView) -> EventAnnotation? {
        map.annotations.compactMap { $0 as? EventAnnotation }.first { $0.event.id == event.id }
    }

    private func clustered(on map: MKMapView) -> Bool {
        map.annotations.contains { $0 is MKClusterAnnotation }
    }

    private func inCluster(_ event: HazardEvent, on map: MKMapView) -> Bool {
        guard let annotation = annotation(event, on: map) else { return false }
        return map.annotations.contains { ($0 as? MKClusterAnnotation)?.memberAnnotations.contains { $0 === annotation } == true }
    }

    private func shows(_ event: HazardEvent, on map: MKMapView) -> Bool {
        guard let view = annotation(event, on: map).flatMap({ map.view(for: $0) }) else { return false }
        return view.cluster == nil && !view.isHidden
    }

    /// Local clusters MapKit drew after the first `since`, by their events: a state between two
    /// polls counts too.
    private func clusters(since: Int) -> ArraySlice<Set<UUID>> {
        addedClusters.dropFirst(since)
    }

    private func selected(on map: MKMapView) -> [UUID] {
        map.selectedAnnotations.compactMap { ($0 as? EventAnnotation)?.event.id }
    }

    /// Each selection loads its detail once: a selection cleared in between, even for a moment,
    /// would load it again.
    private func assertSelectedOnce(_ events: HazardEvent..., line: UInt = #line) {
        for event in events {
            XCTAssertEqual(provider.requests(for: event.id), 1, "\(event.title) was deselected on the way", line: line)
        }
    }

    func testTheSelectedEventLeavesTheClusterAndReturnsToIt() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        let map = try shownMap([a, b])
        wait("the two never clustered") { clustered(on: map) }

        open(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) && !clustered(on: map) }
        XCTAssertEqual(selected(on: map), [a.id])

        // The other report at the same spot, from this one's "Also reported by": it takes the
        // freed place in one pass, never folded with the first into a "2" on the way.
        let drawn = addedClusters.count
        open(b)
        always("the two reports flashed a cluster") { !clustered(on: map) }
        XCTAssertEqual(clusters(since: drawn), [], "MapKit drew a cluster between two polls")
        wait("the other report never showed") { shows(b, on: map) }
        XCTAssertEqual(selected(on: map), [b.id])
        XCTAssertEqual(model.selectedEventID, b.id)
        assertSelectedOnce(a, b)

        open(nil)
        wait("they never clustered again") { clustered(on: map) }
    }

    /// A marker tapped beside the freed one keeps its view (and VoiceOver its place). Only a marker
    /// standing apart can be tapped: at the same spot, the open one hides it. So this guards against
    /// replacing the new selection on every change, not against a cluster.
    func testATappedMarkerKeepsItsView() throws {
        let a = event("usgs-volcano")
        var b = event("eonet")
        b.centroid = Coordinate(latitude: spot.latitude, longitude: spot.longitude + 0.02)
        let map = try shownMap([a, b])
        map.setRegion(region(span: 5), animated: false)
        wait("the two never clustered") { clustered(on: map) }
        open(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) }
        map.setRegion(region(span: 0.05), animated: false)
        wait("the other report never stood apart") { shows(b, on: map) }

        let tapped = try XCTUnwrap(annotation(b, on: map))
        try tap(b, on: map)
        always("the tapped marker was hidden or replaced") { shows(b, on: map) && annotation(b, on: map) === tapped }
        XCTAssertEqual(model.selectedEventID, b.id)
        assertSelectedOnce(a, b)

        // Zoomed out again, the two collide: the open one stays on the map.
        map.setRegion(region(span: 5), animated: false)
        wait("the open report was hidden") { shows(b, on: map) && !shows(a, on: map) }
        XCTAssertEqual(model.selectedEventID, b.id)
    }

    /// Three reports at one spot: the open one stands alone, the other two stay a "2".
    func testInAClusterOfThreeTheOthersStayClustered() throws {
        let a = event("usgs-volcano"), b = event("eonet"), c = event("gdacs")
        let map = try shownMap([a, b, c])
        wait("the three never clustered") { clustered(on: map) }

        open(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) && clustered(on: map) }
        let drawn = addedClusters.count
        open(b)
        render()
        always("the open report was folded into a cluster") { !inCluster(b, on: map) }
        wait("the open report never showed") { shows(b, on: map) }
        XCTAssertFalse(clusters(since: drawn).contains { $0.contains(b.id) }, "MapKit folded it in between two polls")
        wait("the other two never clustered") { clustered(on: map) && !shows(a, on: map) && !shows(c, on: map) }
        XCTAssertEqual(model.selectedEventID, b.id)
        assertSelectedOnce(a, b)
    }

    /// A live update replaces the open event's annotation: the new one stays out of clusters too.
    func testAnUpdateKeepsTheFreedMarkerOut() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        let map = try shownMap([a, b])
        wait("the two never clustered") { clustered(on: map) }
        open(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) && !clustered(on: map) }

        var updated = a
        updated.title = "usgs-volcano, updated"
        snapshot = MapSnapshot(events: [updated, b], clusters: [], truncated: false, generatedAt: .now)
        let drawn = addedClusters.count
        render()
        wait("the updated marker never showed") { shows(updated, on: map) }
        always("the updated marker was folded into a cluster") { shows(updated, on: map) && !clustered(on: map) }
        XCTAssertEqual(clusters(since: drawn), [], "MapKit folded it in between two polls")
        XCTAssertEqual(annotation(updated, on: map)?.event.title, updated.title)
        XCTAssertEqual(model.selectedEventID, a.id)
        assertSelectedOnce(a)
    }

    /// Crossing zoom 6 replaces every marker (their clustering can't change in place): the open one
    /// comes out of the clusters that appear.
    func testCrossingZoomSixKeepsTheSelectedEventOut() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        zoomedIn = false
        let map = try shownMap([a, b])
        open(a)
        wait("the selected event never showed") { shows(a, on: map) }
        XCTAssertFalse(clustered(on: map), "clustered below zoom 6")

        for round in 0..<2 {
            let drawn = addedClusters.count
            zoomedIn = true
            render()
            // The first time, MapKit folds it in and it is taken out; after that it stays out.
            if round == 0 {
                wait("MapKit never clustered them") { clusters(since: drawn).contains { $0.contains(a.id) } }
            }
            wait("the selected event stayed in the cluster") { shows(a, on: map) && selected(on: map) == [a.id] }
            if round == 1 {
                always("the selected event was folded in again") { shows(a, on: map) && selected(on: map) == [a.id] }
                XCTAssertEqual(clusters(since: drawn), [], "MapKit folded it in again between two polls")
            }
            zoomedIn = false
            render()
            // Below zoom 6 nothing clusters; the open one hides its twin at the same spot.
            wait("the selected event went") { shows(a, on: map) && !clustered(on: map) }
        }
        XCTAssertEqual(model.selectedEventID, a.id)
        assertSelectedOnce(a)
    }

    /// Selected before the map has drawn it (a link, or a marker zoomed out of view): MapKit folds it
    /// into the first clusters, and it is taken out for good.
    func testAnEventSelectedFromTheStartIsTakenOutOfItsCluster() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        model.select(a)
        let map = try shownMap([a, b])
        wait("MapKit never clustered them") { addedClusters.contains { $0.contains(a.id) } }
        wait("the selected event never showed") { shows(a, on: map) }
        always("MapKit folded it into a cluster later") { shows(a, on: map) }
        XCTAssertEqual(model.selectedEventID, a.id)
        assertSelectedOnce(a)
    }

    /// A tap on empty map lands while a cluster MapKit just drew is still to be looked at: the
    /// look that follows must not select the cleared event again.
    func testATapOnTheMapWinsOverAPendingClusterCheck() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        let map = try shownMap([a, b])
        wait("the two never clustered") { clustered(on: map) }
        open(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) && selected(on: map) == [a.id] }

        // Queues the check, as MapKit does when a cluster's view arrives.
        let other = try XCTUnwrap(annotation(b, on: map))
        let cluster = MKAnnotationView(annotation: MKClusterAnnotation(memberAnnotations: [other]), reuseIdentifier: nil)
        coordinator.mapView(map, didAdd: [cluster])
        map.deselectAnnotation(try XCTUnwrap(annotation(a, on: map)), animated: false)

        always("the cleared event was selected again") { model.selectedEventID == nil && selected(on: map).isEmpty }
        assertSelectedOnce(a)
    }
}

/// Serves each event's detail and counts the requests for it.
private final class CountingProvider: HazardEventProvider, @unchecked Sendable {
    private let lock = NSLock()
    private var _events: [HazardEvent] = []
    private var _requests: [UUID: Int] = [:]

    var events: [HazardEvent] {
        get { lock.withLock { _events } }
        set { lock.withLock { _events = newValue } }
    }

    func requests(for id: UUID) -> Int { lock.withLock { _requests[id] ?? 0 } }

    var isSampleData: Bool { false }

    func events(matching query: EventQuery) async throws -> [HazardEvent] { events }
    func event(id: UUID) async throws -> HazardEvent? { events.first { $0.id == id } }
    func sources() async throws -> [Source] { [] }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        MapSnapshot(events: events, clusters: [], truncated: false, generatedAt: .now)
    }

    func detail(id: UUID) async throws -> EventDetail? {
        lock.withLock { _requests[id, default: 0] += 1 }
        return events.first { $0.id == id }.map { EventDetail(event: $0, geometry: .point($0.centroid)) }
    }
}
