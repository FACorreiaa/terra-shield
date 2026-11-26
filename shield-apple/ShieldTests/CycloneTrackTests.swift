import MapKit
import ShieldCore
import XCTest
@testable import Shield

/// The forecast track of an NHC storm on the map (ADR 32): a solid line through the forecast
/// points, over the dashed cone. Built from the event's attrs, so it draws before the detail
/// (and the cone) loads.
@MainActor
final class CycloneTrackTests: XCTestCase {
    private func storm(_ points: [(tau: Double, lat: Double, lon: Double)], stormId: String? = "ep052023") -> HazardEvent {
        var attrs: [String: JSONValue] = [
            "forecast": .array(points.map {
                .object(["tau": .number($0.tau), "lat": .number($0.lat), "lon": .number($0.lon),
                         "windKt": .number(100), "stormType": .string("MH")])
            }),
        ]
        if let stormId { attrs["stormId"] = .string(stormId) }
        return HazardEvent(id: UUID(), source: "nhc", type: .tropicalCyclone, kind: .forecast, severity: .severe,
                           sourceSeverity: "Cat 4 now", title: "Hurricane Dora",
                           centroid: Coordinate(latitude: 12.1, longitude: -169.8), countries: [],
                           observedAt: .now, updatedAt: .now, fetchedAt: .now, url: nil, attrs: attrs)
    }

    /// Dora 2023, advisory 40: the track crosses 180° between hours 36 and 48.
    private let dora: [(tau: Double, lat: Double, lon: Double)] = [
        (0, 12.1, -169.8), (12, 12.6, -172.4), (24, 13.7, -175.8), (36, 14.9, -178.8),
        (48, 16.1, 178.2), (60, 16.9, 175.5), (72, 17.4, 173.1), (96, 18.3, 168.3), (120, 20, 164),
    ]

    func testATrackIsALineThroughEveryForecastPoint() throws {
        let line = try XCTUnwrap(EventArea.track(for: storm(dora)))
        XCTAssertEqual(line.pointCount, 9)
    }

    /// One line across 180°, not a stroke the long way round the world.
    func testATrackAcross180StaysOneShortLine() throws {
        let line = try XCTUnwrap(EventArea.track(for: storm(dora)))
        let points = UnsafeBufferPointer(start: line.points(), count: line.pointCount)
        let half = MKMapSize.world.width / 2
        for (a, b) in zip(points, points.dropFirst()) {
            XCTAssertLessThan(abs(b.x - a.x), half / 10, "a step of \(abs(b.x - a.x)) map points")
        }
    }

    func testOnlyAStormWithATrackHasOne() {
        XCTAssertNil(EventArea.track(for: storm(dora, stormId: nil)), "GDACS's cyclones have no track")
        XCTAssertNil(EventArea.track(for: storm([(0, 12.1, -169.8)])), "one point is no line")
    }

    /// Solid, in the storm's severity colour, with the forecast points marked; the cone around
    /// it is the dashed one (DESIGN.md §5, forecast).
    func testTheTrackIsASolidLineWithItsPointsMarked() throws {
        let event = storm(dora)
        let line = try XCTUnwrap(EventArea.track(for: event))
        let renderer = try XCTUnwrap(EventArea.renderer(for: line, event: event, isStale: false) as? CycloneTrackRenderer)
        XCTAssertNil(renderer.lineDashPattern)
        XCTAssertEqual(renderer.strokeColor, UIColor(event.severity.color))
        XCTAssertGreaterThan(renderer.pointRadius, 0)
    }
}
