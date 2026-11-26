import MapKit
import ShieldCore
import SwiftUI

/// One event on the map. Immutable: a changed event gets a new annotation, so MapKit redraws it.
final class EventAnnotation: NSObject, MKAnnotation {
    let event: HazardEvent
    let coordinate: CLLocationCoordinate2D

    init(_ event: HazardEvent) {
        self.event = event
        coordinate = CLLocationCoordinate2D(latitude: event.centroid.latitude, longitude: event.centroid.longitude)
    }

    var title: String? { event.title }
}

/// A cluster the server made below zoom 6 (ADR 9), of hazards or of conflicts.
final class ServerClusterAnnotation: NSObject, MKAnnotation {
    let cluster: EventCluster
    let isConflict: Bool
    let coordinate: CLLocationCoordinate2D

    init(_ cluster: EventCluster, isConflict: Bool = false) {
        self.cluster = cluster
        self.isConflict = isConflict
        coordinate = CLLocationCoordinate2D(latitude: cluster.centroid.latitude, longitude: cluster.centroid.longitude)
    }

    var title: String? { "\(cluster.count) events" }
}

/// Every map marker, for VoiceOver and the Mac's accessibility (DESIGN.md §14): one spoken
/// element with the button role and its selected state, pressed like a tap (it selects the
/// annotation through the map, so the sheet or inspector opens). On iOS VoiceOver's frame is at
/// least 44 pt; touch keeps the drawn size, so crowded chips never take each other's taps.
class MarkerView: MKAnnotationView {
    /// One spoken label for the whole marker, and whether it is the one selected.
    func speak(_ label: String, isSelected: Bool = false) {
        #if os(iOS)
        isAccessibilityElement = true
        accessibilityLabel = label
        accessibilityTraits = isSelected ? [.button, .selected] : .button
        #else
        setAccessibilityElement(true)
        setAccessibilityRole(.button)
        setAccessibilityLabel(label)
        setAccessibilitySelected(isSelected)
        #endif
    }

    #if os(iOS)
    /// A marker MapKit hides (a member of a cluster it draws, or one beaten in a collision) keeps
    /// its view in the map's container, which still hands it to accessibility: without this,
    /// VoiceOver finds a "Moderate wind…" button where the map shows only the cluster.
    override var isAccessibilityElement: Bool {
        get { !isHidden && super.isAccessibilityElement }
        set { super.isAccessibilityElement = newValue }
    }

    override var accessibilityElementsHidden: Bool {
        get { isHidden || super.accessibilityElementsHidden }
        set { super.accessibilityElementsHidden = newValue }
    }

    override var accessibilityFrame: CGRect {
        get {
            if isHidden { return .zero }
            return Self.voiceOverFrame(around: UIAccessibility.convertToScreenCoordinates(bounds, in: self))
        }
        set { super.accessibilityFrame = newValue }
    }

    /// The drawn marker, in screen points, grown to at least 44 × 44 around its centre. Grown
    /// after the conversion, so the conversion's rounding can't leave it a hair under 44.
    static func voiceOverFrame(around drawn: CGRect) -> CGRect {
        let size = CGSize(width: max(44, drawn.width), height: max(44, drawn.height))
        return CGRect(x: drawn.midX - size.width / 2, y: drawn.midY - size.height / 2,
                      width: size.width, height: size.height)
    }

    override func accessibilityActivate() -> Bool { selectOnMap() }
    #else
    override func accessibilityPerformPress() -> Bool { selectOnMap() }
    #endif

    private func selectOnMap() -> Bool {
        guard let annotation,
              let map = sequence(first: superview, next: { $0?.superview }).lazy.compactMap({ $0 as? MKMapView }).first
        else { return false }
        map.selectAnnotation(annotation, animated: true)
        return true
    }
}

/// An annotation view that draws a SwiftUI view, so the map uses the same `HazardMarker` and
/// `ClusterMarker` as the rest of the app (pulse, selection and stale styling included).
class SwiftUIAnnotationView: MarkerView {
    #if os(iOS)
    private var host: UIHostingController<AnyView>?
    #else
    private var host: PassthroughHostingView?
    #endif

    func render(_ content: some View, size: CGSize) {
        let root = AnyView(content.frame(width: size.width, height: size.height))
        frame.size = size
        #if os(iOS)
        if let host {
            host.rootView = root
        } else {
            let h = UIHostingController(rootView: root)
            h.view.backgroundColor = .clear
            h.sizingOptions = []
            // The marker has nothing to tap inside it; MapKit does the selecting.
            h.view.isUserInteractionEnabled = false
            addSubview(h.view)
            host = h
        }
        host?.view.frame = bounds
        #else
        if let host {
            host.rootView = root
        } else {
            let h = PassthroughHostingView(rootView: root)
            addSubview(h)
            host = h
        }
        host?.frame = bounds
        #endif
    }
}

#if os(macOS)
/// A hosting view that never takes the click, so MapKit selects the annotation under it.
final class PassthroughHostingView: NSHostingView<AnyView> {
    override func hitTest(_ point: NSPoint) -> NSView? { nil }
}
#endif

final class EventMarkerView: SwiftUIAnnotationView {
    static let reuseID = "event"
    /// Members cluster locally from zoom 6, where the server stops clustering (ADR 9).
    static let clusteringID = "events"
    /// Conflicts cluster among themselves, never with hazards (ADR 27).
    static let conflictClusteringID = "conflicts"

    /// `localClustering` only from zoom 6; below it the server already clustered.
    func configure(_ event: HazardEvent, isStale: Bool, isSelected: Bool, localClustering: Bool) {
        let side = 28 * event.severity.markerScale
        // Room for the extreme pulse (1.9×) and the selection ring; others stay tight to the
        // marker so neighbouring hit areas don't overlap.
        let frameSide = event.severity.pulses && !isStale && !event.isResolved ? side * 2 : side + 10
        let isConflict = event.type == .conflict
        let approximate = event.isApproximateLocation
        let ringSide = approximate ? side * 1.6 + 4 : 0
        render(
            HazardMarker(type: event.type, severity: event.severity, kind: event.kind,
                         isStale: isStale, isResolved: event.isResolved, isSelected: isSelected,
                         isApproximate: approximate),
            size: CGSize(width: max(frameSide, ringSide), height: max(frameSide, ringSide))
        )
        // Resolved events never join a local cluster: its count and ring would mix them with
        // what is happening. They give way to every active marker, and sit under them.
        // Conflicts cluster apart, so a cluster is all hazards or all conflicts.
        clusteringIdentifier = localClustering && !event.isResolved
            ? (isConflict ? Self.conflictClusteringID : Self.clusteringID) : nil
        collisionMode = .circle
        // Hazards first (ADR 27): a conflict gives way to any active hazard it collides with.
        // The selected event never gives way: hidden, it would leave the map (and VoiceOver)
        // while its detail is open.
        displayPriority = isSelected ? .required
            : event.isResolved ? MKFeatureDisplayPriority(rawValue: 100)
            : isConflict ? MKFeatureDisplayPriority(rawValue: 150 + Float(event.severity.rank) * 20)
            : event.severity.displayPriority
        zPriority = isSelected ? .max
            : MKAnnotationViewZPriority(rawValue: Float(event.severity.rank) * 10 + (event.isResolved || isConflict ? 0 : 100))
        speak(Self.spoken(event, isStale: isStale), isSelected: isSelected)
    }

    /// "Severe earthquake, observed, M 6.1 - 38 km W of Coquimbo, updated 12 min ago" (DESIGN.md §14).
    static func spoken(_ e: HazardEvent, isStale: Bool) -> String {
        if e.type == .conflict {
            // Dates, not updates: a monthly research estimate (docs/attrs.md, UCDP).
            var parts = ["\(e.severity.label) armed conflict", e.title, e.sourceSeverity ?? "", e.conflictDateLine]
            if e.isApproximateLocation { parts.append("approximate location") }
            return parts.filter { !$0.isEmpty }.joined(separator: ", ")
        }
        var parts = ["\(e.severity.label) \(e.type.label.lowercased())", e.kind.label.lowercased(), e.title,
                     e.resolvedWords()?.lowercased() ?? "updated \(Freshness.relative(e.updatedAt))"]
        if isStale, !e.isResolved { parts.append("stale") }
        return parts.joined(separator: ", ")
    }
}

final class ServerClusterView: SwiftUIAnnotationView {
    static let reuseID = "server-cluster"

    func configure(_ cluster: EventCluster, isConflict: Bool = false) {
        render(ClusterMarker(count: cluster.count, maxSeverity: cluster.maxSeverity, shares: cluster.severityShares,
                             isConflict: isConflict),
               size: CGSize(width: 60, height: 60))
        collisionMode = .circle
        // Never hidden (the legend counts it), but drawn under hazards where they overlap
        // (ADR 27: hazards first).
        displayPriority = .required
        zPriority = isConflict ? .min : .defaultUnselected
        let what = isConflict ? "armed-conflict events" : "events"
        speak("Cluster, \(cluster.count) \(what), highest severity \(cluster.maxSeverity.label.lowercased())")
    }
}

/// MapKit's own cluster of overlapping markers from zoom 6 up; same look as a server cluster.
final class LocalClusterView: SwiftUIAnnotationView {
    static let reuseID = "local-cluster"

    func configure(_ cluster: MKClusterAnnotation) {
        let members = cluster.memberAnnotations.compactMap { ($0 as? EventAnnotation)?.event }
        let severities = members.map(\.severity)
        let isConflict = !members.isEmpty && members.allSatisfy { $0.type == .conflict }
        var counts: [Severity: Int] = [:]
        for s in severities { counts[s, default: 0] += 1 }
        let summary = EventCluster(
            centroid: Coordinate(latitude: cluster.coordinate.latitude, longitude: cluster.coordinate.longitude),
            count: severities.count, maxSeverity: severities.max() ?? .minor, types: [:], severities: counts,
            box: .world
        )
        render(ClusterMarker(count: summary.count, maxSeverity: summary.maxSeverity, shares: summary.severityShares,
                             isConflict: isConflict),
               size: CGSize(width: 60, height: 60))
        collisionMode = .circle
        displayPriority = .required
        zPriority = isConflict ? .min : .defaultUnselected
        let what = isConflict ? "armed-conflict events" : "events"
        speak("Cluster, \(summary.count) \(what), highest severity \(summary.maxSeverity.label.lowercased())")
    }
}

extension Severity {
    /// Which marker MapKit hides first when they collide: minor first, extreme never.
    var displayPriority: MKFeatureDisplayPriority {
        switch self {
        case .extreme: .required
        case .severe: .defaultHigh
        case .moderate: MKFeatureDisplayPriority(rawValue: 500)
        case .minor: .defaultLow
        }
    }
}
