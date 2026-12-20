import Foundation

/// What the UI asks for. Mirrors the planned `GET /v1/events` filters (ARCHITECTURE §4).
public struct EventQuery: Sendable, Hashable {
    public var types: Set<HazardType>
    public var minimumSeverity: Severity
    public var kinds: Set<EventKind>
    public var includeResolved: Bool
    public var window: TimeInterval?
    public var country: String?

    /// The default view (DESIGN.md §10.6): every type, minor and up, detections off, active only.
    public init(
        types: Set<HazardType> = Set(HazardType.hazards),
        minimumSeverity: Severity = .minor,
        kinds: Set<EventKind> = [.observed, .warning, .forecast],
        includeResolved: Bool = false,
        window: TimeInterval? = 24 * 3600,
        country: String? = nil
    ) {
        self.types = types
        self.minimumSeverity = minimumSeverity
        self.kinds = kinds
        self.includeResolved = includeResolved
        self.window = window
        self.country = country
    }

    /// The conflicts layer (ADR 27): every conflict the server still shows. No time window: the
    /// server keeps each one 90 days after its end date, and the dates are months old.
    public static let conflicts = EventQuery(types: [.conflict], kinds: [.observed], window: nil)

    /// The ash layer (ADR 38): every volcanic ash advisory in force.
    public static let volcanicAsh = EventQuery(types: [.volcanicAsh], kinds: [.warning], window: nil)

    public func matches(_ e: HazardEvent, now: Date = .now) -> Bool {
        guard types.contains(e.type), e.severity >= minimumSeverity, kinds.contains(e.kind) else { return false }
        if !includeResolved, e.status == .resolved { return false }
        // An active event is still going on, so it matches any window (an eruption since 2002); a
        // resolved one matches by when it ended, else its last update. The server's rule (ADR 36),
        // so a live patch agrees with the next load.
        if e.isResolved, let window, now.timeIntervalSince(e.endedAt ?? e.updatedAt) > window { return false }
        if let country, !e.countries.contains(where: { $0.iso2 == country }) { return false }
        return true
    }
}

/// The seam between UI and data. Today `SampleEventProvider`; after BACKLOG S2.1 an
/// implementation over the generated `shield-api` client. Swapping is a one-line change.
public protocol HazardEventProvider: Sendable {
    /// True when everything this provider returns is sample data. The UI must then show
    /// `SampleDataBadge` (DESIGN.md §15).
    var isSampleData: Bool { get }
    func events(matching query: EventQuery) async throws -> [HazardEvent]
    /// The map's view: single events plus server clusters below zoom 6 (ADR 9). Sorted for
    /// display (most severe, then most recently updated).
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot
    func event(id: UUID) async throws -> HazardEvent?
    /// The event with its full geometry, for drawing its area when selected.
    func detail(id: UUID) async throws -> EventDetail?
    func sources() async throws -> [Source]
    /// Every country with its count of active events, by name (S3.4).
    func countries() async throws -> [Country]
    /// One country's overview; nil when the server has no boundary for `iso2` (404).
    func countrySummary(iso2: String) async throws -> CountrySummary?
    /// Satellite thermal detections in view: grid cells below zoom 6, points from zoom 6.
    func detections(in viewport: MapViewport) async throws -> DetectionLayer
    /// Live aircraft in `box` (ADR 28); the box must touch at most 4 cells of 5°
    /// (`AircraftArea.fits`). Defaults to none.
    func aircraft(in box: GeoBox) async throws -> AircraftLayer
    /// Whether `aircraft(in:)` has anything behind it; the map offers the layer only then.
    var supportsAircraft: Bool { get }
    /// Every military base listed on Wikidata (ADR 29), worldwide.
    func bases() async throws -> BaseLayer
    /// Whether `bases()` has anything behind it; the map offers the layer only then.
    var supportsBases: Bool { get }
    /// Historic sites listed on Wikidata (ADR 30): cells below zoom 8, points from zoom 8.
    func historic(_ request: HistoricRequest) async throws -> HistoricLayer
    /// Whether `historic(_:)` has anything behind it; the map offers the layer only then.
    var supportsHistoric: Bool { get }
    /// The last seven published days of front line changes (ADR 43), or nil while the server
    /// has not loaded VIINA yet: "no data yet", not a failure.
    func frontLine() async throws -> FrontWeek?
    /// The places' cells at `path`, the week's `shapesPath`: content-addressed, so a path read
    /// once never changes.
    func frontLineShapes(at path: String) async throws -> FrontPlaces
    /// Whether `frontLine()` has anything behind it. The map still offers the layer only while
    /// `/v1/sources` lists `viina` (`LayerSource.frontLine`), so production switches it on and off.
    var supportsFrontLine: Bool { get }
    /// The map at a past minute (ADR 39), with the filters replay applies (`EventQuery.inReplay`).
    /// Throws `ReplayRefusal` for a minute the server won't show.
    func replay(matching query: EventQuery, in viewport: MapViewport, at: Date) async throws -> ReplayFrame
    /// Whether `replay(matching:in:at:)` has anything behind it; the map offers it only then.
    var supportsReplay: Bool { get }
    /// Whether `changes(after:)` streams anything (S3.6). Defaults to false.
    var supportsLiveChanges: Bool { get }
    /// Live updates after `cursor`. Ends or throws when the connection drops; the caller
    /// reconnects with the last cursor it saw. Throws `StreamUnavailable` on 429/503.
    func changes(after cursor: String?) -> AsyncThrowingStream<LiveUpdate, any Error>
}

extension HazardEventProvider {
    public func aircraft(in box: GeoBox) async throws -> AircraftLayer { .empty }
    public var supportsAircraft: Bool { false }
    public func bases() async throws -> BaseLayer {
        BaseLayer(bases: [], updatedAt: nil, attribution: "Wikidata", license: "CC0 1.0", note: "")
    }
    public var supportsBases: Bool { false }
    public func historic(_ request: HistoricRequest) async throws -> HistoricLayer {
        HistoricLayer(content: .points([], truncated: false), updatedAt: nil, attribution: "Wikidata",
                      license: "CC0 1.0", note: "")
    }
    public var supportsHistoric: Bool { false }
    public func frontLine() async throws -> FrontWeek? { nil }
    public func frontLineShapes(at path: String) async throws -> FrontPlaces { FrontPlaces([]) }
    public var supportsFrontLine: Bool { false }
    public func replay(matching query: EventQuery, in viewport: MapViewport, at: Date) async throws -> ReplayFrame {
        ReplayFrame(snapshot: MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: at), asOf: at)
    }
    public var supportsReplay: Bool { false }
}
