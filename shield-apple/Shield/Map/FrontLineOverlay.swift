import MapKit
import ShieldCore

#if os(iOS)
import UIKit
private typealias PlatformColor = UIColor
#else
import AppKit
private typealias PlatformColor = NSColor
#endif

/// Front line changes (Ukraine) on the map (DESIGN.md §10.10, spec §6.2): each place keeps its own
/// cell and its own thin border, so nothing merges into a line. Held by Russia is a faint fill,
/// contested is hatched, a change on the chosen day is a bright fill with a 2 pt outline, and
/// places held by Ukraine are not drawn.
///
/// The cells are turned into paths once per shapes file (`FrontLineShapes`); a new day makes a
/// new overlay over the same paths, so moving the slider only restyles.
final class FrontLineShapes: @unchecked Sendable {
    // @unchecked: every stored property is a `let` built in init; CGPath is immutable.

    struct Cell {
        let id: Int64
        /// The cell in map points.
        let path: CGPath
        let rect: MKMapRect
    }

    let cells: [Cell]
    /// Every cell together: the overlay's extent.
    let rect: MKMapRect
    /// What the paths were built from, so the same file isn't built twice.
    let token: String

    /// Builds paths for `places`. A few hundred thousand points: call it off the main actor.
    init(_ places: [FrontPlace], token: String) {
        var rect = MKMapRect.null
        cells = places.map { place in
            let path = CGMutablePath()
            for polygon in place.polygons {
                for ring in polygon {
                    let points = ring.map { MKMapPoint(CLLocationCoordinate2D(latitude: $0.latitude, longitude: $0.longitude)) }
                    guard let first = points.first else { continue }
                    path.move(to: CGPoint(x: first.x, y: first.y))
                    for point in points.dropFirst() { path.addLine(to: CGPoint(x: point.x, y: point.y)) }
                    path.closeSubpath()
                }
            }
            let box = path.boundingBoxOfPath
            let cellRect = MKMapRect(x: box.minX, y: box.minY, width: box.width, height: box.height)
            rect = rect.union(cellRect)
            return Cell(id: place.id, path: path, rect: cellRect)
        }
        self.rect = rect
        self.token = token
    }

    /// The cell `point` lands in, among `ids`. Holes count as inside the cell (even-odd would
    /// miss a tap on an island's lake); the cells VIINA draws have none.
    func cell(at point: MKMapPoint, among ids: Set<Int64>) -> Int64? {
        let p = CGPoint(x: point.x, y: point.y)
        return cells.first { ids.contains($0.id) && $0.rect.contains(point) && $0.path.contains(p) }?.id
    }

    func rect(of id: Int64) -> MKMapRect? {
        cells.first { $0.id == id }?.rect
    }
}

/// How a cell is drawn on the chosen day.
enum FrontStyle: Sendable {
    case held, contested, toRussia, toUkraine
}

/// The layer on one day: the shared paths and each drawn cell's style. Immutable, so MapKit's tile
/// threads never race a change; a new day is a new overlay.
final class FrontLineOverlay: NSObject, MKOverlay, @unchecked Sendable {
    // @unchecked: every stored property is a `let`.
    let shapes: FrontLineShapes
    /// Styles by index into `shapes.cells`; a cell held by Ukraine that day is left out.
    let styles: [Int: FrontStyle]
    /// The week's version and the day: what this overlay draws.
    let key: String
    let boundingMapRect: MKMapRect
    var coordinate: CLLocationCoordinate2D { boundingMapRect.origin.coordinate }

    init(shapes: FrontLineShapes, week: FrontWeek, day: Int) {
        self.shapes = shapes
        var styles: [Int: FrontStyle] = [:]
        for (index, cell) in shapes.cells.enumerated() {
            switch week.change(cell.id, on: day) {
            case .toRussia?: styles[index] = .toRussia
            case .toUkraine?: styles[index] = .toUkraine
            case nil:
                switch week.hold(cell.id, on: day) {
                case .russia: styles[index] = .held
                case .contested: styles[index] = .contested
                case .ukraine: break
                }
            }
        }
        self.styles = styles
        key = Self.key(week: week, day: day, shapes: shapes)
        // Nothing drawn still needs a real rect for MapKit.
        boundingMapRect = shapes.rect.isNull ? MKMapRect(x: 0, y: 0, width: 1, height: 1) : shapes.rect
    }

    static func key(week: FrontWeek, day: Int, shapes: FrontLineShapes) -> String {
        "\(week.version)/\(week.days[day].date)/\(shapes.token)"
    }
}

/// Draws a `FrontLineOverlay`, bottom to top: held, contested, the day's changes, every border,
/// then the changes' outlines (the web's layer order). Line widths and the hatch are in screen
/// points at every zoom.
final class FrontLineRenderer: MKOverlayRenderer, @unchecked Sendable {
    // @unchecked: all stored state is `let` and immutable after init.
    private let shapes: FrontLineShapes
    private let byStyle: [FrontStyle: [Int]]
    private let held: CGColor
    private let contested: CGColor
    private let toRussia: CGColor
    private let toUkraine: CGColor
    private let toRussiaLine: CGColor
    private let toUkraineLine: CGColor
    private let border: CGColor

    /// The hatch's period and stripe, in screen points (the web's 8 and 2 px).
    private static let hatchSize = 8.0
    private static let stripeWidth = 2.0
    private static let borderWidth = 0.5
    private static let outlineWidth = 2.0

    init(_ overlay: FrontLineOverlay) {
        shapes = overlay.shapes
        byStyle = Dictionary(grouping: overlay.styles.keys.sorted(), by: { overlay.styles[$0]! })
        func color(_ name: String, _ alpha: Double = 1) -> CGColor {
            (PlatformColor(named: name) ?? .gray).withAlphaComponent(alpha).cgColor
        }
        held = color("FrontHeld", ShieldAlpha.frontHeld)
        contested = color("FrontContested", ShieldAlpha.frontContested)
        toRussia = color("FrontToRussia", ShieldAlpha.frontChanged)
        toUkraine = color("FrontToUkraine", ShieldAlpha.frontChanged)
        toRussiaLine = color("FrontToRussia")
        toUkraineLine = color("FrontToUkraine")
        border = color("FrontBorder")
        super.init(overlay: overlay)
    }

    override func draw(_ mapRect: MKMapRect, zoomScale: MKZoomScale, in context: CGContext) {
        // Screen points to map points at this zoom.
        let perPoint = 1 / Double(zoomScale)
        // A cell's outline may reach past its rect by half a line.
        let reach = Self.outlineWidth * perPoint
        let tile = mapRect.insetBy(dx: -reach, dy: -reach)
        func cells(_ style: FrontStyle) -> [FrontLineShapes.Cell] {
            (byStyle[style] ?? []).lazy.map { self.shapes.cells[$0] }.filter { $0.rect.intersects(tile) }
        }
        let heldCells = cells(.held), contestedCells = cells(.contested)
        let russiaCells = cells(.toRussia), ukraineCells = cells(.toUkraine)
        guard !(heldCells.isEmpty && contestedCells.isEmpty && russiaCells.isEmpty && ukraineCells.isEmpty) else { return }

        // The paths are in map points; the renderer draws from the overlay's origin.
        let origin = overlay.boundingMapRect.origin
        context.saveGState()
        defer { context.restoreGState() }
        context.translateBy(x: -origin.x, y: -origin.y)
        fill(heldCells, held, in: context)
        hatch(contestedCells, tile: tile, perPoint: perPoint, in: context)
        fill(russiaCells, toRussia, in: context)
        fill(ukraineCells, toUkraine, in: context)
        stroke(heldCells + contestedCells + russiaCells + ukraineCells, border, width: Self.borderWidth * perPoint, in: context)
        stroke(russiaCells, toRussiaLine, width: Self.outlineWidth * perPoint, in: context)
        stroke(ukraineCells, toUkraineLine, width: Self.outlineWidth * perPoint, in: context)
    }

    private func fill(_ cells: [FrontLineShapes.Cell], _ color: CGColor, in context: CGContext) {
        guard !cells.isEmpty else { return }
        for cell in cells { context.addPath(cell.path) }
        context.setFillColor(color)
        context.fillPath()
    }

    private func stroke(_ cells: [FrontLineShapes.Cell], _ color: CGColor, width: Double, in context: CGContext) {
        guard !cells.isEmpty else { return }
        for cell in cells { context.addPath(cell.path) }
        context.setStrokeColor(color)
        context.setLineWidth(width)
        context.setLineJoin(.round)
        context.strokePath()
    }

    /// Diagonal stripes clipped to the cells: drawn once per tile over the cells' joint extent.
    private func hatch(_ cells: [FrontLineShapes.Cell], tile: MKMapRect, perPoint: Double, in context: CGContext) {
        guard !cells.isEmpty else { return }
        let extent = cells.reduce(MKMapRect.null) { $0.union($1.rect) }.intersection(tile)
        guard !extent.isNull else { return }
        context.saveGState()
        for cell in cells { context.addPath(cell.path) }
        context.clip()
        let period = Self.hatchSize * perPoint
        // Stripes in a fixed screen grid, so neighbouring tiles line up.
        let start = (extent.minX - extent.maxY) / period
        var k = start.rounded(.down)
        let path = CGMutablePath()
        while k * period <= extent.maxX - extent.minY {
            // The line x - y = k·period, across the extent.
            let c = k * period
            path.move(to: CGPoint(x: extent.minY + c, y: extent.minY))
            path.addLine(to: CGPoint(x: extent.maxY + c, y: extent.maxY))
            k += 1
        }
        context.addPath(path)
        context.setStrokeColor(contested)
        context.setLineWidth(Self.stripeWidth * perPoint)
        context.strokePath()
        context.restoreGState()
    }
}

/// The front line on one `MKMapView`: builds the paths off the main actor once per week and
/// shapes file, and swaps the overlay when the day changes. Kept by the map's coordinator.
@MainActor
final class FrontLineMapLayer {
    /// The paths drawn now, for taps.
    private(set) var shapes: FrontLineShapes?
    private var overlay: FrontLineOverlay?
    /// The token whose paths are being built.
    private var building: String?
    /// Called once new paths are ready, to apply the model again.
    var rebuilt: () -> Void = {}

    func apply(_ front: FrontLineModel, to map: MKMapView) {
        guard front.isShown, !front.failed, let week = front.week, let path = front.placesPath,
              front.places != nil, let day = front.dayIndex else {
            remove(from: map)
            return
        }
        let token = "\(week.version)|\(path)"
        guard let shapes, shapes.token == token else {
            // The last week stays drawn until the new paths are ready.
            guard building != token else { return }
            building = token
            let drawn = front.drawn
            Task { [weak self] in
                let built = await Self.build(drawn, token: token)
                guard let self, self.building == token else { return }
                self.building = nil
                self.shapes = built
                self.rebuilt()
            }
            return
        }
        // Styling every cell costs a few ms: only for a new day, week or file.
        guard overlay?.key != FrontLineOverlay.key(week: week, day: day, shapes: shapes) else { return }
        let next = FrontLineOverlay(shapes: shapes, week: week, day: day)
        if let overlay { map.removeOverlay(overlay) }
        // Under everything else on the map: footprints, detections and every marker.
        map.insertOverlay(next, at: 0, level: .aboveRoads)
        overlay = next
    }

    func remove(from map: MKMapView) {
        if let overlay { map.removeOverlay(overlay) }
        overlay = nil
    }

    @concurrent
    private static func build(_ places: [FrontPlace], token: String) async -> FrontLineShapes {
        FrontLineShapes(places, token: token)
    }
}
