import MapKit
import ShieldCore
import XCTest
@testable import Shield

/// An ash advisory sits by its own volcano, so its marker must neither join the hazards' clusters
/// (it would add to their count) nor be hidden by, or hide, a hazard (ADR 38).
@MainActor
final class AshMarkerTests: XCTestCase {
    private func marker(_ type: HazardType, selected: Bool = false, localClustering: Bool = true) -> EventMarkerView {
        var event = SampleData.events()[0]
        event.type = type
        event.severity = .moderate
        event.endedAt = nil
        event.status = .active
        let view = EventMarkerView(annotation: nil, reuseIdentifier: EventMarkerView.reuseID)
        view.configure(event, isStale: false, isSelected: selected, localClustering: localClustering)
        return view
    }

    func testAshJoinsNoClusterAtAnyZoom() {
        XCTAssertNil(marker(.volcanicAsh, localClustering: true).clusteringIdentifier)
        XCTAssertNil(marker(.volcanicAsh, localClustering: false).clusteringIdentifier)
        XCTAssertEqual(marker(.volcano).clusteringIdentifier, EventMarkerView.clusteringID)
    }

    func testAshIsNeverHiddenAndSitsUnderTheHazards() {
        let ash = marker(.volcanicAsh), volcano = marker(.volcano)
        XCTAssertEqual(ash.collisionMode, .none)
        XCTAssertEqual(ash.displayPriority, .required)
        XCTAssertLessThan(ash.zPriority.rawValue, volcano.zPriority.rawValue)
        XCTAssertEqual(marker(.volcanicAsh, selected: true).zPriority, .max)
    }

    func testAReusedViewGoesBackToAHazards() {
        let view = marker(.volcanicAsh)
        var hazard = SampleData.events()[0]
        hazard.endedAt = nil
        hazard.status = .active
        view.configure(hazard, isStale: false, isSelected: false, localClustering: true)
        XCTAssertEqual(view.collisionMode, .circle)
        XCTAssertEqual(view.clusteringIdentifier, EventMarkerView.clusteringID)
    }
}
