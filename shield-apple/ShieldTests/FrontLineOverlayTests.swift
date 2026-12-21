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
            let styling = FrontStyling(shapes: shapes, week: week, day: day)
            return Dictionary(uniqueKeysWithValues: styling.byStyle.flatMap { style, indexes in
                indexes.map { (shapes.cells[$0].id, style) }
            })
        }
        // Day 0: 3 was held by Ukraine (not drawn), 4 by Russia.
        XCTAssertEqual(styles(0), [1: .held, 2: .contested, 4: .held])
        // Day 1: the changes, not the holds they ended in.
        XCTAssertEqual(styles(1), [1: .held, 2: .contested, 3: .toRussia, 4: .toUkraine])
    }

    func testAStylingIsKeyedByWeekDayAndFile() throws {
        let shapes = shapes, week = try week()
        let a = FrontStyling(shapes: shapes, week: week, day: 0)
        XCTAssertEqual(a.key, FrontStyling.key(week: week, day: 0, shapes: shapes))
        XCTAssertNotEqual(a.key, FrontStyling(shapes: shapes, week: week, day: 1).key)
        let overlay = FrontLineOverlay(shapes: shapes, styling: a)
        XCTAssertTrue(overlay.boundingMapRect.contains(point(48.05, 37.05)))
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

    // MARK: On the map

    /// The map as `HazardMapView` drives it, with the layer on and its week and cells loaded.
    private func shownLayer() async throws -> (LiveMapModel, HazardMapView.Coordinator, MKMapView) {
        let provider = FrontMapProvider(week: try week(), places: FrontPlaces([
            cell(1, lat: 48, lon: 37), cell(2, lat: 48, lon: 37.2), cell(3, lat: 48.2, lon: 37), cell(4, lat: 48.2, lon: 37.2),
        ]))
        let model = LiveMapModel(provider: provider, debounce: .zero)
        let map = MKMapView(frame: CGRect(x: 0, y: 0, width: 400, height: 400))
        let coordinator = HazardMapView.Coordinator(model: model)
        coordinator.map = map
        map.delegate = coordinator
        model.showsFrontLine = true
        await model.refreshSources()
        try await until("the week and its cells") { model.frontLine.places != nil }
        coordinator.applyFrontLine()
        try await until("the paths built and drawn") {
            coordinator.applyFrontLine()
            return map.overlays.contains { $0 is FrontLineOverlay }
        }
        return (model, coordinator, map)
    }

    private func until(_ what: String, _ done: () -> Bool) async throws {
        for _ in 0..<200 where !done() { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertTrue(done(), what)
    }

    /// DESIGN.md §9: the front line under every other overlay, whichever went in last.
    func testAnEventAreaGoesInAboveTheFrontLine() async throws {
        let (_, coordinator, map) = try await shownLayer()
        let event = HazardEvent(id: UUID(), source: "gdacs", type: .flood, kind: .observed, severity: .moderate,
                                sourceSeverity: "", title: "Flood", centroid: Coordinate(latitude: 48.1, longitude: 37.1),
                                observedAt: .now, updatedAt: .now, fetchedAt: .now)
        let ring = [Coordinate(latitude: 48, longitude: 37), Coordinate(latitude: 48, longitude: 37.3),
                    Coordinate(latitude: 48.3, longitude: 37.3), Coordinate(latitude: 48, longitude: 37)]
        coordinator.apply(area: .polygons([[ring]]), of: event)
        let order = map.overlays(in: .aboveRoads)
        XCTAssertEqual(order.count, 2)
        XCTAssertTrue(order.first is FrontLineOverlay, "the event's area went under the front line")
    }

    /// A day step restyles the overlay that is drawn, rather than swapping it for a new one.
    func testADayStepRestylesTheSameOverlay() async throws {
        let (model, coordinator, map) = try await shownLayer()
        let overlay = try XCTUnwrap(map.overlays.first { $0 is FrontLineOverlay } as? FrontLineOverlay)
        XCTAssertEqual(overlay.styling.cells(.toRussia).count, 1)
        model.frontLine.chooseDay(0)
        coordinator.applyFrontLine()
        XCTAssertTrue(map.overlays.first { $0 is FrontLineOverlay } === overlay)
        XCTAssertTrue(overlay.styling.cells(.toRussia).isEmpty)
    }

    func testSwitchingTheLayerOffTakesItOffTheMap() async throws {
        let (model, coordinator, map) = try await shownLayer()
        model.showsFrontLine = false
        coordinator.applyFrontLine()
        XCTAssertFalse(map.overlays.contains { $0 is FrontLineOverlay })
    }
}

/// Lists viina and serves one week and its cells.
private final class FrontMapProvider: HazardEventProvider, @unchecked Sendable {
    // @unchecked: both stored properties are `let`.
    let week: FrontWeek
    let places: FrontPlaces

    init(week: FrontWeek, places: FrontPlaces) {
        self.week = week
        self.places = places
    }

    var isSampleData: Bool { false }
    var supportsFrontLine: Bool { true }
    func frontLine() async throws -> FrontWeek? { week }
    func frontLineShapes(at path: String) async throws -> FrontPlaces { places }
    func events(matching query: EventQuery) async throws -> [HazardEvent] { [] }
    func event(id: UUID) async throws -> HazardEvent? { nil }
    func sources() async throws -> [Source] {
        [Source(id: LayerSource.frontLine, name: "VIINA", url: URL(string: "https://example.org")!,
                license: "ODbL", attribution: "VIINA", pollIntervalSeconds: 3600)]
    }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: .now)
    }
    func detail(id: UUID) async throws -> EventDetail? { nil }
}
