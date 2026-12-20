import MapKit
import ShieldCore
import XCTest
@testable import Shield

/// Front line changes on the map (ADR 43): each place's cell as a path, styled by the chosen day.
@MainActor
final class FrontLineOverlayTests: XCTestCase {
    /// A square cell, `size` degrees across, from (`lat`, `lon`).
    private func cell(_ id: Int64, lat: Double, lon: Double, size: Double = 0.1) -> FrontPlace {
        let ring = [Coordinate(latitude: lat, longitude: lon), Coordinate(latitude: lat, longitude: lon + size),
                    Coordinate(latitude: lat + size, longitude: lon + size), Coordinate(latitude: lat + size, longitude: lon),
                    Coordinate(latitude: lat, longitude: lon)]
        return FrontPlace(id: id, name: "Place \(id)", polygons: [[ring]])
    }

    private let attribution = FrontAttribution(
        notice: "n", licenseURL: URL(string: "https://example.org")!, citation: "c",
        sourceURL: URL(string: "https://example.org")!, uses: "u", namesCredit: nil)

    /// 1 held all week; 2 contested; 3 goes to Russia on the last day; 4 to Ukraine on the last day.
    private func week() throws -> FrontWeek {
        try XCTUnwrap(FrontWeek(
            version: "1",
            days: [FrontDay(date: "2026-12-14", toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0),
                   FrontDay(date: "2026-12-15", toRussia: [3], toUkraine: [4], areaToRussia: 20, areaToUkraine: 10)],
            rawHolds: ["1": "RR", "2": "CC", "3": "UR", "4": "RU"],
            shapesPath: "/v1/front-line/shapes/x.geojson", attribution: attribution))
    }

    private var shapes: FrontLineShapes {
        FrontLineShapes([cell(1, lat: 48, lon: 37), cell(2, lat: 48, lon: 37.2),
                         cell(3, lat: 48.2, lon: 37), cell(4, lat: 48.2, lon: 37.2)], token: "t")
    }

    private func point(_ lat: Double, _ lon: Double) -> MKMapPoint {
        MKMapPoint(CLLocationCoordinate2D(latitude: lat, longitude: lon))
    }

    func testEachCellIsStyledByTheChosenDay() throws {
        let shapes = shapes, week = try week()
        func styles(_ day: Int) -> [Int64: FrontStyle] {
            let overlay = FrontLineOverlay(shapes: shapes, week: week, day: day)
            return Dictionary(uniqueKeysWithValues: overlay.styles.map { (shapes.cells[$0.key].id, $0.value) })
        }
        // Day 0: 3 was held by Ukraine (not drawn), 4 by Russia.
        XCTAssertEqual(styles(0), [1: .held, 2: .contested, 4: .held])
        // Day 1: the changes, not the holds they ended in.
        XCTAssertEqual(styles(1), [1: .held, 2: .contested, 3: .toRussia, 4: .toUkraine])
    }

    func testAnOverlayIsKeyedByWeekDayAndFile() throws {
        let shapes = shapes, week = try week()
        let a = FrontLineOverlay(shapes: shapes, week: week, day: 0)
        XCTAssertEqual(a.key, FrontLineOverlay.key(week: week, day: 0, shapes: shapes))
        XCTAssertNotEqual(a.key, FrontLineOverlay(shapes: shapes, week: week, day: 1).key)
        XCTAssertTrue(a.boundingMapRect.contains(point(48.05, 37.05)))
    }

    func testATapFindsOnlyAChangedCellUnderIt() {
        let shapes = shapes
        XCTAssertEqual(shapes.cell(at: point(48.25, 37.05), among: [3, 4]), 3)
        XCTAssertEqual(shapes.cell(at: point(48.25, 37.25), among: [3, 4]), 4)
        // Held, not changed: a tap there opens nothing.
        XCTAssertNil(shapes.cell(at: point(48.05, 37.05), among: [3, 4]))
        // Between cells.
        XCTAssertNil(shapes.cell(at: point(48.25, 37.15), among: [3, 4]))
        XCTAssertNotNil(shapes.rect(of: 3))
    }
}
