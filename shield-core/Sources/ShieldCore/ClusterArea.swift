import Foundation
import Observation

/// The events behind one circle on the map, listed in the sheet when the circle is tapped (owner,
/// 2026-12-19: a tap shows what is happening there instead of zooming in).
///
/// A server cluster (below zoom 6) carries only its counts and box, so its events are asked for
/// again: every event in the box, unclustered, then only those the server merged into this
/// circle (`EventCluster.contains`). A map cluster (MapKit's, from zoom 6) already has its events.
///
/// One instance per circle tapped, so an answer for a circle already left behind can never land
/// in the one on screen. The list is what the circle held when tapped; it does not follow the map.
@MainActor @Observable
public final class ClusterArea: Identifiable {
    public enum Phase: Equatable, Sendable {
        case loading
        case loaded
        case failed(LoadFailure)
    }

    /// What the circle said: its count, and the box to zoom to.
    public let count: Int
    public let box: GeoBox
    public private(set) var events: [HazardEvent] = []
    public private(set) var phase: Phase
    /// The server returned fewer events than the box holds, so some of the circle's may be missing.
    public private(set) var truncated = false

    @ObservationIgnored private let cluster: EventCluster?
    @ObservationIgnored let zoom: Int
    @ObservationIgnored let query: EventQuery
    @ObservationIgnored private let provider: (any HazardEventProvider)?

    /// A server cluster from a snapshot asked for at `zoom`, with the map's filters (`query`).
    public init(cluster: EventCluster, zoom: Int, query: EventQuery, provider: any HazardEventProvider) {
        self.cluster = cluster
        self.count = cluster.count
        self.box = cluster.box
        self.zoom = zoom
        self.query = query
        self.provider = provider
        self.phase = .loading
    }

    /// A cluster MapKit made of markers already on the map.
    public init(events: [HazardEvent]) {
        cluster = nil
        zoom = MapViewport.detailZoom
        query = EventQuery()
        provider = nil
        count = events.count
        let lats = events.map(\.centroid.latitude), lons = events.map(\.centroid.longitude)
        box = GeoBox(minLongitude: lons.min() ?? 0, minLatitude: lats.min() ?? 0,
                     maxLongitude: lons.max() ?? 0, maxLatitude: lats.max() ?? 0)
        self.events = events.sortedForDisplay()
        phase = .loaded
    }

    /// The countries the events are in, most events first (an event offshore counts for none).
    public var countryCodes: [String] {
        var counts: [String: Int] = [:]
        for event in events {
            for country in event.countries where country.relation == .within { counts[country.iso2, default: 0] += 1 }
        }
        return counts.sorted { ($0.value, $1.key) > ($1.value, $0.key) }.map(\.key)
    }

    public func load() async {
        guard let cluster, let provider else { return }
        phase = .loading
        do {
            // From zoom 6 the server clusters nothing: every event in the box comes back on its own.
            let all = try await provider.snapshot(matching: query, in: MapViewport(box: Self.requestBox(for: cluster),
                                                                                    zoom: MapViewport.detailZoom))
            events = all.events.filter { cluster.contains($0.centroid, atZoom: zoom) }.sortedForDisplay()
            truncated = all.truncated && events.count < cluster.count
            phase = .loaded
        } catch {
            if LoadFailure.isCancellation(error) { return }
            phase = .failed(LoadFailure(error))
        }
    }
}

extension ClusterArea {
    /// The box to ask for: the cluster's, a little larger. The cluster's box is the exact extent
    /// of its members' centroids, so the members on its edges sit on the line; the request
    /// rounds the box to 4 decimals, which can move an edge inward past them (a 2-event circle
    /// then listed nothing). 0.0002° is twice that rounding. The cell filter drops what the
    /// margin lets in.
    static func requestBox(for cluster: EventCluster) -> GeoBox {
        let margin = 0.0002
        let box = cluster.box
        return GeoBox(minLongitude: max(box.minLongitude - margin, -180), minLatitude: max(box.minLatitude - margin, -90),
                      maxLongitude: min(box.maxLongitude + margin, 180), maxLatitude: min(box.maxLatitude + margin, 90))
    }
}

extension EventCluster {
    /// Whether an event centred at `coordinate` is one of this cluster's. The server merges the
    /// events whose centroids share a 64-point cell of a 256-point Web Mercator tile pyramid at the
    /// zoom it was asked for (backend `features/events/cluster.go`, ADR 9). The cluster's centroid
    /// is the mean of its members, so it lies in that same cell.
    public func contains(_ coordinate: Coordinate, atZoom zoom: Int) -> Bool {
        ServerGrid.cell(coordinate, zoom: zoom) == ServerGrid.cell(centroid, zoom: zoom)
    }
}

/// The server's clustering grid (backend `features/events/cluster.go`). Change both together.
enum ServerGrid {
    static let cellPoints = 64.0
    static let maxLatitude = 85.05112878

    struct Cell: Hashable { let x: Int, y: Int }

    static func cell(_ c: Coordinate, zoom: Int) -> Cell {
        let lat = max(-maxLatitude, min(maxLatitude, c.latitude))
        let size = 256 * pow(2, Double(zoom))
        let x = (c.longitude + 180) / 360 * size
        let sinLat = sin(lat * .pi / 180)
        let y = (0.5 - log((1 + sinLat) / (1 - sinLat)) / (4 * .pi)) * size
        return Cell(x: Int((x / cellPoints).rounded(.down)), y: Int((y / cellPoints).rounded(.down)))
    }
}
