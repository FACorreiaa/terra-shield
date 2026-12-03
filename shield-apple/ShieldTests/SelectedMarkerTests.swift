import MapKit
import ShieldCore
import XCTest
@testable import Shield

/// The selected event never gives way to a local cluster (DESIGN.md §10.6): two sources often report one
/// volcano from the same spot, and MapKit would fold the open report's marker into a "2".
@MainActor
final class SelectedMarkerTests: XCTestCase {
    private var window: UIWindow?
    private let model = LiveMapModel(provider: SampleEventProvider(), debounce: .zero)
    private lazy var coordinator = HazardMapView.Coordinator(model: model)
    private let spot = Coordinate(latitude: 19.421, longitude: -155.287)

    override func tearDown() {
        window?.isHidden = true
        window = nil
        super.tearDown()
    }

    private func event(_ source: String) -> HazardEvent {
        HazardEvent(id: UUID(), source: source, type: .volcano, kind: .observed, severity: .moderate,
                    sourceSeverity: "", title: source, centroid: spot, observedAt: .now, updatedAt: .now, fetchedAt: .now)
    }

    private func shownMap() throws -> MKMapView {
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
        map.setRegion(MKCoordinateRegion(center: CLLocationCoordinate2D(latitude: spot.latitude, longitude: spot.longitude),
                                         span: MKCoordinateSpan(latitudeDelta: 0.5, longitudeDelta: 0.5)), animated: false)
        return map
    }

    private func wait(_ what: String, until done: () -> Bool) {
        for _ in 0..<200 where !done() { RunLoop.main.run(until: Date().addingTimeInterval(0.05)) }
        XCTAssertTrue(done(), what)
    }

    private func marker(_ event: HazardEvent, on map: MKMapView) -> EventMarkerView? {
        map.annotations.compactMap { $0 as? EventAnnotation }.first { $0.event.id == event.id }
            .flatMap { map.view(for: $0) as? EventMarkerView }
    }

    private func clustered(on map: MKMapView) -> Bool {
        map.annotations.contains { $0 is MKClusterAnnotation }
    }

    private func shows(_ event: HazardEvent, on map: MKMapView) -> Bool {
        guard let view = marker(event, on: map) else { return false }
        return view.cluster == nil && !view.isHidden
    }

    func testTheSelectedEventLeavesTheClusterAndReturnsToIt() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        let snapshot = MapSnapshot(events: [a, b], clusters: [], truncated: false, generatedAt: .now)
        let map = try shownMap()
        func select(_ event: HazardEvent?) {
            if let event { model.select(event) } else { model.selectedEventID = nil }
            coordinator.apply(snapshot: snapshot, selectedID: event?.id, localClustering: true, staleSources: [])
        }
        select(nil)
        wait("the two never clustered") { clustered(on: map) }

        select(a)
        wait("the selected event stayed in the cluster") { shows(a, on: map) }
        XCTAssertEqual(map.selectedAnnotations.compactMap { ($0 as? EventAnnotation)?.event.id }, [a.id])

        // The other report, opened from this one's "Also reported by".
        select(b)
        wait("the second event stayed hidden") { shows(b, on: map) }
        XCTAssertEqual(model.selectedEventID, b.id, "replacing a marker cleared the selection")

        select(nil)
        wait("they never clustered again") { clustered(on: map) }
    }

    /// Selected before the map has drawn it (a link, or a marker zoomed out of view).
    func testAnEventSelectedFromTheStartIsNeverHidden() throws {
        let a = event("usgs-volcano"), b = event("eonet")
        let map = try shownMap()
        model.select(a)
        coordinator.apply(snapshot: MapSnapshot(events: [a, b], clusters: [], truncated: false, generatedAt: .now),
                          selectedID: a.id, localClustering: true, staleSources: [])
        wait("the selected event never showed") { shows(a, on: map) }
        RunLoop.main.run(until: Date().addingTimeInterval(1))
        XCTAssertTrue(shows(a, on: map), "MapKit folded it into a cluster later")
        XCTAssertEqual(model.selectedEventID, a.id)
    }
}
