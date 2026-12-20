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
/// The cells are turned into paths once per shapes file (`FrontLineShapes`); a new day only
/// restyles the same overlay.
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

    /// The cell `point` lands in, among `ids`, by the non-zero winding rule; the cells VIINA draws
    /// have no holes.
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

/// Each drawn cell's style on one day, as indexes into `shapes.cells` by style; a cell held by
/// Ukraine that day is left out.
struct FrontStyling: Sendable {
    let byStyle: [FrontStyle: [Int]]
    /// The week's version, the day and the shapes: what this styling draws.
    let key: String

    init(shapes: FrontLineShapes, week: FrontWeek, day: Int) {
        var byStyle: [FrontStyle: [Int]] = [:]
        for (index, cell) in shapes.cells.enumerated() {
            let style: FrontStyle?
            switch week.change(cell.id, on: day) {
            case .toRussia?: style = .toRussia
            case .toUkraine?: style = .toUkraine
            case nil:
                switch week.hold(cell.id, on: day) {
                case .russia: style = .held
                case .contested: style = .contested
                case .ukraine: style = nil
                }
            }
            if let style { byStyle[style, default: []].append(index) }
        }
        self.byStyle = byStyle
        key = Self.key(week: week, day: day, shapes: shapes)
    }

    static func key(week: FrontWeek, day: Int, shapes: FrontLineShapes) -> String {
        "\(week.version)/\(week.days[day].date)/\(shapes.token)"
    }

    /// Each style's cell indexes.
    func cells(_ style: FrontStyle) -> [Int] { byStyle[style] ?? [] }
}

/// The layer for one shapes file. A new day only swaps the styling and redraws the same renderer,
/// so the old tiles stay up until the new ones are drawn: scrubbing never blanks the map.
final class FrontLineOverlay: NSObject, MKOverlay, @unchecked Sendable {
    // @unchecked: `shapes` is immutable; `styling` is read by MapKit's tile threads and written
    // on the main actor, always under the lock.
    let shapes: FrontLineShapes
    private let lock = NSLock()
    private var _styling: FrontStyling
    let boundingMapRect: MKMapRect
    var coordinate: CLLocationCoordinate2D { boundingMapRect.origin.coordinate }

    init(shapes: FrontLineShapes, styling: FrontStyling) {
        self.shapes = shapes
        _styling = styling
        // Nothing drawn still needs a real rect for MapKit.
        boundingMapRect = shapes.rect.isNull ? MKMapRect(x: 0, y: 0, width: 1, height: 1) : shapes.rect
    }

    var styling: FrontStyling {
        get { lock.withLock { _styling } }
        set { lock.withLock { _styling = newValue } }
    }
}

/// Draws a `FrontLineOverlay`, bottom to top: held, contested, the day's changes, every border,
/// then the changes' outlines (the web's layer order). Line widths and the hatch are in screen
/// points at every zoom.
final class FrontLineRenderer: MKOverlayRenderer, @unchecked Sendable {
    // @unchecked: all stored state is `let` and immutable after init; the styling is read once
    // per tile from the overlay, under its lock.
    private let front: FrontLineOverlay
    private let held: CGColor
    private let contested: CGColor
    private let toRussia: CGColor
    private let toUkraine: CGColor
    private let toRussiaLine: CGColor
    private let toUkraineLine: CGColor
    private let border: CGColor

    /// The hatch's period and stripe, in screen points: the web's 8 px, and its 2 px measured
    /// along a row, which is 2/√2 across the stripe.
    private static let hatchSize = 8.0
    private static let stripeWidth = 2.0 / 2.0.squareRoot()
    private static let borderWidth = 0.5
    private static let outlineWidth = 2.0

    init(_ overlay: FrontLineOverlay) {
        front = overlay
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
        let shapes = front.shapes, styling = front.styling
        func cells(_ style: FrontStyle) -> [FrontLineShapes.Cell] {
            styling.cells(style).lazy.map { shapes.cells[$0] }.filter { $0.rect.intersects(tile) }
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
        // Stripes "/" as on the web, in a grid fixed in map points, so neighbouring tiles line up.
        var k = ((extent.minX + extent.minY) / period).rounded(.down)
        let path = CGMutablePath()
        while k * period <= extent.maxX + extent.maxY {
            // The line x + y = k·period, across the extent.
            let c = k * period
            path.move(to: CGPoint(x: c - extent.minY, y: extent.minY))
            path.addLine(to: CGPoint(x: c - extent.maxY, y: extent.maxY))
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
/// shapes file, and restyles the overlay when the day changes. Kept by the map's coordinator.
@MainActor
final class FrontLineMapLayer {
    /// The paths drawn now, for taps.
    var shapes: FrontLineShapes? { overlay?.shapes }
    /// On the map, under every other overlay: the others go in above it.
    private(set) var overlay: FrontLineOverlay?
    /// The paths built and waiting for the map, or nil.
    private var built: FrontLineShapes?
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
        if overlay?.shapes.token != token {
            if let built, built.token == token {
                // New paths: in under the old overlay's place, then the old one out.
                let next = FrontLineOverlay(shapes: built, styling: FrontStyling(shapes: built, week: week, day: day))
                self.built = nil
                map.insertOverlay(next, at: 0, level: .aboveRoads)
                if let overlay { map.removeOverlay(overlay) }
                overlay = next
                return
            }
            if building != token {
                building = token
                let drawn = front.drawn
                Task { [weak self] in
                    let paths = await Self.build(drawn, token: token)
                    guard let self, self.building == token else { return }
                    self.building = nil
                    self.built = paths
                    self.rebuilt()
                }
            }
            // Until then the old paths stay drawn, on this week's chosen day (a place's id is
            // the same in both files).
        }
        guard let overlay else { return }
        // Styling every cell costs a few ms: only for a new day, week or file.
        guard overlay.styling.key != FrontStyling.key(week: week, day: day, shapes: overlay.shapes) else { return }
        overlay.styling = FrontStyling(shapes: overlay.shapes, week: week, day: day)
        map.renderer(for: overlay)?.setNeedsDisplay()
    }

    func remove(from map: MKMapView) {
        if let overlay { map.removeOverlay(overlay) }
        overlay = nil
        built = nil
        building = nil
    }

    @concurrent
    private static func build(_ places: [FrontPlace], token: String) async -> FrontLineShapes {
        FrontLineShapes(places, token: token)
    }
}
