import Foundation
import Observation

/// State behind the live map (DESIGN.md §10.1): what the viewport shows, when it was last
/// loaded, and what went wrong. Owns no UI, so the rules here are unit-tested.
///
/// Rules:
/// - Viewport changes are debounced; a newer request cancels an older one, so a slow response
///   never overwrites a newer view.
/// - A failure keeps the last good data on screen and says how old it is. It never blanks the
///   map and never shows sample data in place of live data (DESIGN.md §15).
/// - Detections load beside events, and their failure does not fail the events.
@Observable @MainActor
public final class LiveMapModel {
    public enum Phase: Equatable, Sendable {
        /// Nothing loaded yet.
        case loading
        case loaded
        /// The last load failed; `snapshot` still holds the previous good data, if any.
        case failed(LoadFailure)
    }

    public let provider: any HazardEventProvider
    /// What the map and the list show: the live events, or in replay (ADR 39) the frame's.
    public var snapshot: MapSnapshot? { isReplaying ? replayFrame?.snapshot : liveSnapshot }
    private var liveSnapshot: MapSnapshot?
    /// The zoom and filters `liveSnapshot` was asked with, which decide what its clusters hold
    /// (ADR 9). A circle's list asks again with both.
    private var liveSnapshotZoom = MapViewport.world.zoom
    private var liveSnapshotQuery = EventQuery()
    /// The circle whose events the sheet lists, once tapped (`open(_:)`); nil for the map's list.
    public private(set) var openArea: ClusterArea?
    @ObservationIgnored private var clusterTask: Task<Void, Never>?
    public private(set) var detections: DetectionLayer = .empty
    /// Detections were asked for and could not be loaded.
    public private(set) var detectionsFailed = false
    /// The last load of what `snapshot` shows.
    public var phase: Phase { isReplaying ? framePhase : livePhase }
    private var livePhase: Phase = .loading
    /// When the live events were received.
    public private(set) var lastSuccess: Date?
    public private(set) var viewport: MapViewport = .world
    /// From `/v1/sources`, for per-source staleness (DESIGN.md §5). Kept from the last success.
    public private(set) var sources: [String: Source] = [:]
    /// The same sources in the API's order, for the Sources screen (DESIGN.md §10.7).
    public private(set) var sourceList: [Source] = []
    /// The Sources screen's last refresh failed; the list above is the last one that loaded.
    public private(set) var sourcesRefreshFailed = false

    /// Connected to `/v1/stream` and caught up (S3.6), and the stream has spoken recently.
    /// While live the data is current without a reload: the stream pushes every change and a
    /// heartbeat every 20 s. A half-open socket (sleep, network change) goes quiet, so silence
    /// past `liveSilence` ends it, without waiting for the connection to fail.
    public var isLive: Bool {
        guard streamReady, !liveIsBehind, let lastStreamActivity else { return false }
        return now().timeIntervalSince(lastStreamActivity) < Self.liveSilence.seconds
    }

    /// Two missed heartbeats, plus slack.
    public static let liveSilence: Duration = .seconds(45)

    /// When the stream last delivered anything, a heartbeat included: the data was confirmed
    /// current then.
    public private(set) var lastStreamActivity: Date?
    private var streamReady = false

    /// When the map's data was last known current: a load, or a live stream's latest word.
    public var lastUpdate: Date? {
        guard isLive, let lastStreamActivity else { return lastSuccess }
        return max(lastSuccess ?? lastStreamActivity, lastStreamActivity)
    }
    /// The last stream cursor seen, sent back as `Last-Event-ID` on reconnect.
    public private(set) var streamCursor: String?

    /// How often the map reloads while visible. 60 s is the shortest source poll interval.
    public static let refreshInterval: Duration = .seconds(60)

    /// The filters (DESIGN.md §10.6), saved across launches when the model has a store.
    /// A query that shows nothing (no type or no kind) is refused: the API reads an empty list as
    /// "all", and the sheet never offers one. Heat detections stay out of `kinds`; they are
    /// `showsDetections`.
    public var query = EventQuery() {
        didSet {
            var q = query
            q.kinds.remove(.detection)
            if q.types.isEmpty || q.kinds.isEmpty { q = oldValue }
            if q != query { query = q } // no observer re-entry: didSet doesn't fire for this
            guard query != oldValue, !restoring else { return }
            // An open circle's list is of the old filters; the circles are about to change.
            closeArea()
            save()
            reload()
        }
    }

    /// Armed conflicts in view (ADR 27): their own snapshot, so they never join the hazard
    /// counts, clusters or list. Nil while the layer is off.
    public private(set) var conflicts: MapSnapshot?
    /// The conflicts layer's last load failed; the hazards are unaffected.
    public private(set) var conflictsFailed = false

    /// The conflicts layer; off by default. Saved with the filters.
    public var showsConflicts = false {
        didSet {
            guard showsConflicts != oldValue else { return }
            if !showsConflicts { conflicts = nil; conflictsFailed = false }
            guard !restoring else { return }
            save()
            reload()
        }
    }

    /// Volcanic ash advisories in view (ADR 38): their own snapshot, like the conflicts', so they
    /// never join the hazard counts, clusters or list. Nil while the layer is off.
    public private(set) var ash: MapSnapshot?
    /// The ash layer's last load failed; the hazards are unaffected.
    public private(set) var ashFailed = false

    /// The ash layer; off by default. Saved with the filters.
    public var showsAsh = false {
        didSet {
            guard showsAsh != oldValue else { return }
            if !showsAsh { ash = nil; ashFailed = false }
            guard !restoring else { return }
            save()
            reload()
        }
    }

    /// Every military base listed on Wikidata (ADR 29), loaded worldwide once: a static layer, so
    /// a pan never asks again. Nil while off or before the first answer.
    public private(set) var bases: BaseLayer?
    /// The bases layer's last load failed; retried by a map load a minute or more later.
    public private(set) var basesFailed = false
    private var basesTask: Task<Void, Never>?
    private var basesGeneration = 0
    private var basesFailedAt: Date?

    /// The bases layer; off by default. Saved with the filters (no quota behind it).
    public var showsBases = false {
        didSet {
            guard showsBases != oldValue, !restoring else { return }
            save()
            // Hazards are not reloaded: the layer is independent of them.
            if showsBases {
                startBases()
            } else {
                basesTask?.cancel()
                basesTask = nil
                basesGeneration += 1
                bases = nil
                basesFailed = false
                basesFailedAt = nil
                selectedBaseID = nil
            }
        }
    }

    /// The base shown in the sheet or inspector, by Wikidata ID.
    public var selectedBaseID: String? {
        didSet {
            guard selectedBaseID != oldValue, selectedBaseID != nil else { return }
            clearSelections(except: .base)
        }
    }

    public var selectedBase: MilitaryBase? {
        guard let selectedBaseID else { return nil }
        return bases?.bases.first { $0.id == selectedBaseID }
    }

    /// Historic sites in view (ADR 30): cells below zoom 8, points from zoom 8. Nil while off or
    /// before the first answer; a failed request keeps the last answer on screen.
    public private(set) var historic: HistoricLayer? {
        didSet { updateHistoricChips() }
    }
    /// The sites drawn as chips in the view: every site, or past `HistoricLayer.chipLimit` the
    /// best known in the view (the rest are dots). Follows the view under one answer.
    public private(set) var historicChips: [HistoricSite] = []
    /// The last historic request failed; retried by a map load a minute or more after it was asked.
    public private(set) var historicFailed = false
    private var historicTask: Task<Void, Never>?
    private var historicGeneration = 0
    /// The server's answer, before `historic` keeps only the groups shown.
    @ObservationIgnored private var historicAnswer: HistoricLayer?
    /// What `historicAnswer` answers, so a view inside it is not asked again (the layer changes weekly).
    private var historicAnswered: HistoricRequest?
    /// The request in flight, if any.
    private var historicAsking: HistoricRequest?
    private var historicFailedAt: Date?
    /// The request that failed: only asking it again waits out the minute.
    private var historicFailedRequest: HistoricRequest?
    /// The failure was a rate limit: every request waits out the hold-back.
    private var historicRateLimited = false
    /// How long a failure holds back: a minute, or the server's Retry-After when longer.
    private var historicHoldBack: TimeInterval = 60

    /// The historic layer; off by default. Saved with the filters (no quota behind it).
    public var showsHistoric = false {
        didSet {
            guard showsHistoric != oldValue, !restoring else { return }
            save()
            // Hazards are not reloaded: the layer is independent of them.
            if showsHistoric {
                startHistoric()
            } else {
                resetHistoric()
                selectedHistoricID = nil
            }
        }
    }

    /// The groups shown, never none: the API reads an empty `kind` as every kind, so turning the
    /// last one off is refused. Saved with the filters.
    public var historicKinds: Set<HistoricKind> = Set(HistoricKind.allCases) {
        didSet {
            if historicKinds.isEmpty { historicKinds = oldValue } // no observer re-entry
            guard historicKinds != oldValue, !restoring else { return }
            if let site = selectedHistoricSite,
               historicKinds.count < HistoricKind.allCases.count,
               !(site.kind.map(historicKinds.contains) ?? false) { selectedHistoricID = nil }
            save()
            guard showsHistoric else { return }
            // Fewer groups are filtered from the answer at once; more are asked for.
            showHistoricAnswer()
            // A deliberate change: asked at once, even within a minute of a failure (not past a
            // rate limit: the server asked for quiet).
            if !historicRateLimited { historicFailedAt = nil }
            startHistoric()
        }
    }

    /// Only UNESCO World Heritage Sites (owner, 2026-11-26, as on the web): `worldHeritage=true`,
    /// with the groups shown. Saved with the filters.
    public var historicWorldHeritageOnly = false {
        didSet {
            guard historicWorldHeritageOnly != oldValue, !restoring else { return }
            if historicWorldHeritageOnly, let site = selectedHistoricSite, !site.worldHeritage { selectedHistoricID = nil }
            save()
            guard showsHistoric else { return }
            showHistoricAnswer()
            if !historicRateLimited { historicFailedAt = nil }
            startHistoric()
        }
    }

    /// The site shown in the sheet or inspector, by Wikidata ID.
    public var selectedHistoricID: String? {
        didSet {
            guard selectedHistoricID != oldValue else { return }
            if selectedHistoricID != nil { clearSelections(except: .historic) }
            chosenSite = selectedHistoricID.flatMap { id in historic?.sites.first { $0.id == id } }
        }
    }

    /// The selected site, kept as last seen while the answer no longer holds it: a pan replaces the
    /// answer, zooming out turns it into a grid, and the iPhone sheet shrinks the view over it.
    public var selectedHistoricSite: HistoricSite? {
        guard let selectedHistoricID else { return nil }
        if let chosenSite, chosenSite.id == selectedHistoricID { return chosenSite }
        return historic?.sites.first { $0.id == selectedHistoricID }
    }

    private var chosenSite: HistoricSite?

    /// Front line changes (Ukraine), ADR 43: its own model, shown while `showsFrontLine`, the
    /// server lists `viina`, and the map is live.
    public let frontLine: FrontLineModel

    /// The front line layer is wanted; off by default. Saved with the filters. Kept as asked
    /// while the server doesn't list `viina` or the map replays: the sources load after the
    /// saved filters, so the wish is never cut down to what is there at launch.
    public var showsFrontLine = false {
        didSet {
            guard showsFrontLine != oldValue, !restoring else { return }
            save()
            updateFrontLine()
        }
    }

    /// The server lists `viina`: production switches the layer on and off without a release.
    public var frontLineIsAvailable: Bool {
        provider.supportsFrontLine && sources[LayerSource.frontLine]?.enabled == true
    }

    /// Tells the front line whether it is on the map, and whether its source is stale.
    private func updateFrontLine() {
        // The server's word only: the age line must not rest on this device's clock.
        frontLine.stale = sources[LayerSource.frontLine]?.stale == true
        frontLine.setShown(showsFrontLine && frontLineIsAvailable && !isReplaying)
    }

    /// The map has reported a view; until then `viewport` is only the default.
    private var hasViewport = false

    private enum SelectionKind { case event, aircraft, base, historic, frontDay }

    /// One thing selected at a time: an event, an aircraft, a base, a historic site or a front
    /// line day.
    private func clearSelections(except kept: SelectionKind? = nil) {
        if kept != .frontDay { frontLine.close() }
        if kept != .event, selectedEventID != nil { selectedEventID = nil }
        if kept != .aircraft, selectedAircraftHex != nil { selectedAircraftHex = nil }
        if kept != .base, selectedBaseID != nil { selectedBaseID = nil }
        if kept != .historic, selectedHistoricID != nil { selectedHistoricID = nil }
    }

    /// Something is selected, by id alone: its copy may not have arrived.
    public var hasSelection: Bool {
        selectedEventID != nil || selectedAircraftHex != nil || selectedBaseID != nil
            || selectedHistoricID != nil || frontLine.openDate != nil
    }

    /// Puts away whatever is selected.
    public func clearSelection() { clearSelections() }

    /// Live flights in view (ADR 28); nil while off, before the first answer, or while the view
    /// is too large.
    public private(set) var flights: AircraftLayer?
    /// The last flights request failed; the positions shown, if any, are the previous answer's.
    public private(set) var flightsFailed = false
    /// The view touches more than 4 cells of 5°: the layer asks to zoom in instead of asking.
    public private(set) var flightsNeedZoom = false
    /// The box last asked for, answered or not (a failure, a refusal): a reload of the same view
    /// doesn't ask again; only the minute timer does (`keepFlightsFresh`), so hazard polls,
    /// Refresh and stream bursts never spend the feed's shared quota.
    private var flightsBox: GeoBox?
    /// The box `flights` answers for.
    private var flightsShownBox: GeoBox?
    /// When the last flights request started: the timer waits a full minute from it.
    private var flightsAskedAt: Date?
    /// The selected aircraft as last seen, kept while it is out of the answer (the iPhone sheet
    /// shrinks the view over it) until it is closed or the layer goes off.
    private var chosenAircraft: Aircraft?
    private var flightsTask: Task<Void, Never>?
    private var flightsGeneration = 0
    /// No faster than once a minute for the same view (ADR 28; the server refreshes each cell at
    /// most once a minute anyway).
    public static let flightsInterval: Duration = .seconds(60)

    /// The flights layer; off by default and at every launch: never saved, so a run can't start
    /// spending the feed's daily quota on its own.
    public var showsFlights = false {
        didSet {
            guard showsFlights != oldValue else { return }
            // Hazards are not reloaded: the layer is independent of them.
            if showsFlights {
                startFlights(for: viewport, force: false)
            } else {
                flightsTask?.cancel()
                flightsGeneration += 1
                flights = nil
                flightsFailed = false
                flightsNeedZoom = false
                flightsBox = nil
                flightsShownBox = nil
                flightsAskedAt = nil
                selectedAircraftHex = nil
            }
        }
    }

    /// The aircraft shown in the sheet or inspector, by address. Selecting one clears the event,
    /// and the other way round.
    public var selectedAircraftHex: String? {
        didSet {
            if selectedAircraftHex != nil { clearSelections(except: .aircraft) }
            chosenAircraft = selectedAircraftHex.flatMap { hex in flights?.aircraft.first { $0.hex == hex } }
        }
    }

    public var selectedAircraft: Aircraft? {
        guard let selectedAircraftHex else { return nil }
        return flights?.aircraft.first { $0.hex == selectedAircraftHex }
            ?? chosenAircraft.flatMap { $0.hex == selectedAircraftHex ? $0 : nil }
    }

    /// The FIRMS layer; off by default (DESIGN.md §5). Saved with the filters.
    public var showsDetections = false {
        didSet {
            guard showsDetections != oldValue else { return }
            if !showsDetections { detections = .empty; detectionsFailed = false }
            guard !restoring else { return }
            save()
            reload()
        }
    }

    public var selectedEventID: UUID? {
        didSet {
            guard selectedEventID != oldValue else { return }
            if selectedEventID != nil { clearSelections(except: .event) }
            relatedRequest?.cancel()
            relatedOpening = nil
            openedFromLink = openedDetail != nil && openedDetail?.event.id == selectedEventID
            loadSelectedArea()
        }
    }

    /// What the event detail (DESIGN.md §10.3) shows for the selection; nil with nothing selected.
    public enum DetailState: Sendable, Hashable {
        case loading
        case loaded(EventDetail)
        /// The source no longer publishes it: a 404, or retracted on the stream. Carries the
        /// event as last seen, if it was, so the detail can still say what it was, and the other
        /// sources' reports it listed (ADR 41): they may well still be published.
        case gone(HazardEvent?, related: [RelatedEvent] = [])
        /// The first load failed. A failed refresh keeps the last detail instead.
        case failed

        /// The other sources' reports of the same event, loaded or last seen (ADR 41).
        public var related: [RelatedEvent] {
            switch self {
            case .loaded(let detail): detail.related
            case .gone(_, let related): related
            case .loading, .failed: []
            }
        }
    }

    public private(set) var selectedDetail: DetailState?

    /// The selected event's footprint, drawn under the markers (DESIGN.md §5). `nil` while
    /// loading, for a plain point, or if the detail could not be loaded: the marker and card
    /// still show, so a failure here is not worth a banner.
    public var selectedGeometry: EventGeometry? {
        guard case .loaded(let detail) = selectedDetail, detail.geometry.hasShape else { return nil }
        return detail.geometry
    }

    /// The event's source has missed three polls (DECISIONS #8): fade it, don't hide it. Never in
    /// replay: that its source is quiet today says nothing about then.
    public func isStale(_ event: HazardEvent) -> Bool {
        !isReplaying && isStaleToday(event)
    }

    /// For the event's own page, which is today's in replay too.
    public func isStaleToday(_ event: HazardEvent) -> Bool {
        sources[event.source]?.isStale(now: now()) ?? false
    }

    /// The sources whose events the map fades.
    public var staleSources: Set<String> {
        isReplaying ? [] : Set(sources.values.filter { $0.isStale(now: now()) }.map(\.id))
    }

    /// The map itself has not refreshed for three refresh intervals, e.g. after failures.
    public var dataIsStale: Bool {
        if isLive { return false }
        guard let lastSuccess else { return false }
        return now().timeIntervalSince(lastSuccess) > 3 * Self.refreshInterval.seconds
    }

    public var selectedEvent: HazardEvent? {
        guard let selectedEventID else { return nil }
        // In replay the page is today's: the detail's copy, or until it loads the live map's. The
        // frame's own has the severity of then, so it comes last.
        if isReplaying {
            switch selectedDetail {
            case .loaded(let detail) where detail.event.id == selectedEventID: return detail.event
            case .gone(let last?, _): return last
            default: break
            }
            if let live = liveSnapshot?.events.first(where: { $0.id == selectedEventID }) { return live }
        }
        if let shown = snapshot?.events.first(where: { $0.id == selectedEventID }) { return shown }
        if let conflict = conflicts?.events.first(where: { $0.id == selectedEventID }) { return conflict }
        if let advisory = ash?.events.first(where: { $0.id == selectedEventID }) { return advisory }
        if chosenEvent?.id == selectedEventID { return chosenEvent }
        // Out of the snapshot (panned away, joined a cluster, opened by id, or gone): the detail's
        // copy keeps it on screen.
        switch selectedDetail {
        case .loaded(let detail): return detail.event
        case .gone(let last?, _): return last
        default: return nil
        }
    }

    /// The selected event whose area and forecast track the map draws: none once it is gone. Its
    /// detail stays open and says so, but the map must not show a withdrawn forecast as current.
    public var drawnEvent: HazardEvent? {
        if case .gone = selectedDetail { return nil }
        return selectedEvent
    }

    /// An event chosen outside the map's own list (a country's overview), kept so it can be shown
    /// when a cluster or the map's filters leave it out of the snapshot. The map's copy wins
    /// whenever there is one, since it is the fresher.
    private var chosenEvent: HazardEvent?

    /// Why a layer fed by `sourceID` would show nothing (VIEWS.md, "no data yet" and "no current
    /// data"): the server never read the source, it has gone stale (the server's `stale`, else three
    /// poll intervals without a success), or it is current. An unknown source, as before the sources
    /// load, claims nothing more than "none in this view".
    public func emptiness(_ sourceID: String, now: Date = .now) -> LayerEmptiness {
        guard let source = sources[sourceID] else { return .noneInView }
        if source.lastSuccessAt == nil { return .noDataYet }
        return source.isStale(now: now) ? .noCurrentData : .noneInView
    }

    /// Selects `event` even if the map doesn't show it.
    public func select(_ event: HazardEvent) {
        // A frame's copy has the severity of then: kept, it would pass for today's back on the live map.
        let isOfThen = isReplaying && replayFrame?.snapshot.events.contains(event) == true
        chosenEvent = isOfThen ? nil : event
        selectedEventID = event.id
    }

    /// Another source's report being opened from the detail (ADR 41), or why it didn't open.
    public enum RelatedOpening: Sendable, Hashable {
        case loading(UUID)
        case failed(UUID)
        /// Its source no longer publishes it.
        case gone(UUID)
    }

    public private(set) var relatedOpening: RelatedOpening?
    /// The selected event was opened from another report's link: VoiceOver goes to its title, since
    /// the row it was on is gone. Once: `titleFocused()` clears it, so the detail shown again later
    /// (after a search, say) leaves VoiceOver where the reader put it.
    public private(set) var openedFromLink = false

    /// The detail moved VoiceOver to the title of `id`, a report opened from a link. A late call for
    /// a report no longer shown leaves the next one's request alone.
    public func titleFocused(_ id: UUID) {
        guard id == selectedEventID else { return }
        openedFromLink = false
    }
    /// Internal for tests.
    private(set) var relatedRequest: Task<Void, Never>?
    /// The detail `open` fetched, for the selection it then makes.
    private var openedDetail: EventDetail?

    /// Opens another source's report in this one's place. Its detail loads first, since the link
    /// has no severity or position to show meanwhile; until then this report stays on screen.
    public func open(_ related: RelatedEvent) {
        guard related.id != selectedEventID else { return }
        openRelated(related.id)
    }

    /// Opens an event known only by its id (Ask's citations and `event.open`): at once when the map
    /// already has it, else once its detail has loaded, with `relatedOpening` saying how that went.
    public func open(eventID id: UUID) {
        guard id != selectedEventID else { return }
        if let known = event(id: id) {
            select(known)
        } else {
            openRelated(id)
        }
    }

    /// An event the map has now: hazard, conflict or ash advisory.
    public func event(id: UUID) -> HazardEvent? {
        snapshot?.events.first { $0.id == id } ?? conflicts?.events.first { $0.id == id }
            ?? ash?.events.first { $0.id == id }
    }

    private func openRelated(_ id: UUID) {
        relatedRequest?.cancel()
        relatedOpening = .loading(id)
        let provider = provider
        relatedRequest = Task { [weak self] in
            let result = await Self.capture { try await provider.detail(id: id) }
            guard let self, !Task.isCancelled else { return }
            switch result {
            case .success(let detail?):
                self.openedDetail = detail
                self.select(detail.event)
            case .success(nil):
                self.relatedOpening = .gone(id)
            case .failure:
                self.relatedOpening = .failed(id)
            }
        }
    }

    /// Waits for a related report being opened (tests).
    func settleRelated() async {
        await relatedRequest?.value
    }

    private let debounce: Duration
    private let now: @Sendable () -> Date
    private var loadTask: Task<Void, Never>?
    private var areaTask: Task<Void, Never>?
    private var generation = 0

    /// `filters`: where the person's filters are kept; `nil` keeps them for this run only.
    public init(
        provider: any HazardEventProvider,
        filters: FilterStore? = nil,
        debounce: Duration = .milliseconds(350),
        now: @escaping @Sendable () -> Date = { .now }
    ) {
        self.provider = provider
        self.filterStore = filters
        self.debounce = debounce
        self.now = now
        frontLine = FrontLineModel(provider: provider, now: now)
        // @Observable runs observers even in init, so `restoring` keeps this from saving back
        // or loading before the map has reported a viewport.
        if let saved = filters?.load() {
            restoring = true
            query = saved.query
            showsDetections = saved.showsDetections
            showsConflicts = saved.showsConflicts
            showsAsh = saved.showsAsh
            // Not where the provider has none (sample data): its toggle is hidden there, so the
            // legend could never be closed.
            showsBases = saved.showsBases && provider.supportsBases
            showsHistoric = saved.showsHistoric && provider.supportsHistoric
            historicKinds = saved.historicKinds
            historicWorldHeritageOnly = saved.historicWorldHeritageOnly
            showsFrontLine = saved.showsFrontLine
            restoring = false
        }
        frontLine.didOpen = { [weak self] in
            self?.clearSelections(except: .frontDay)
            self?.closeArea()
        }
    }

    private let filterStore: FilterStore?
    @ObservationIgnored private var restoring = false

    private func save() {
        // Replay hides these three; what is saved is how the live map has them.
        let layers = heldLayers ?? HeldLayers(self)
        filterStore?.save(SavedFilters(query: query, showsDetections: layers.detections,
                                       showsConflicts: layers.conflicts, showsAsh: layers.ash, showsBases: showsBases, showsHistoric: showsHistoric,
                                       historicKinds: historicKinds,
                                       historicWorldHeritageOnly: historicWorldHeritageOnly,
                                       showsFrontLine: showsFrontLine))
    }

    /// The map settled on a new region. Loads after `debounce` unless another change follows.
    public func viewportDidChange(_ viewport: MapViewport) {
        guard viewport != self.viewport || snapshot == nil else { return }
        self.viewport = viewport
        hasViewport = true
        if historic != nil { updateHistoricChips() }
        schedule(after: debounce)
    }

    /// Loads now, replacing any pending or running load.
    public func reload() {
        schedule(after: .zero)
    }

    /// Keeps the map current until the calling task is cancelled (attach to the view's
    /// lifetime): follows the live stream when the provider has one, and reloads every
    /// `interval` regardless, so a silently dead stream can never freeze the map. 60 s matches
    /// the shortest source poll interval; the server caches 15 s.
    public func keepFresh(every interval: Duration = LiveMapModel.refreshInterval) async {
        // The stream task ends with this one: cancelling the view's task ends the poll loop,
        // and the defer cancels the stream.
        let stream: Task<Void, Never>? = provider.supportsLiveChanges ? Task { await self.followChanges() } : nil
        defer { stream?.cancel() }
        while !Task.isCancelled {
            try? await Task.sleep(for: interval)
            if Task.isCancelled { return }
            if isReplaying { await keepReplayCurrent() } else { reload() }
        }
    }

    /// Follows `/v1/stream`, reconnecting with the last cursor until cancelled.
    ///
    /// Backoff after a failure: the server's `Retry-After` when it gave one (429, 503), else
    /// its `retry:` hint (5 s) doubling per consecutive failure up to 60 s. Never a banner:
    /// polling carries the map meanwhile.
    func followChanges(
        sleep: @escaping @Sendable (Duration) async -> Void = { try? await Task.sleep(for: $0) },
        jitter: @escaping @Sendable () -> Double = { .random(in: 0.8...1.2) }
    ) async {
        var failures = 0
        while !Task.isCancelled {
            var retryAfter: Duration?
            do {
                for try await update in provider.changes(after: streamCursor) {
                    if let cursor = update.cursor { streamCursor = cursor }
                    lastStreamActivity = now()
                    failures = 0
                    if let change = update.change { apply(change) }
                }
            } catch is CancellationError {
                break
            } catch let unavailable as StreamUnavailable {
                retryAfter = unavailable.retryAfter
            } catch {
                if Task.isCancelled { break }
            }
            streamReady = false
            if Task.isCancelled { break }
            failures += 1
            // ±20 % so clients dropped together (a pod shutting down) don't return together.
            // The server's Retry-After is taken as given.
            await sleep(retryAfter ?? Self.streamBackoff(failures: failures) * jitter())
        }
        streamReady = false
    }

    /// 5 s, 10 s, 20 s, 40 s, then 60 s.
    nonisolated static func streamBackoff(failures: Int) -> Duration {
        let seconds = 5 * pow(2, Double(max(failures, 1) - 1))
        return .seconds(min(seconds, 60))
    }

    /// Applies one change. Patched in place only when the snapshot is the complete, unclustered
    /// set of events in view: zoom 6 or more, and not truncated. Otherwise a change in view
    /// reloads (debounced, so a burst is one request), because only the server knows:
    /// - below zoom 6, whether the event joins a cluster (even where none exists yet);
    /// - when truncated, whether the event makes the cut.
    func apply(_ change: LiveChange) {
        switch change {
        case .ready:
            streamReady = true
            lastStreamActivity = now()
            // The stream is open before this load, so no change can fall between the two.
            if !isReplaying { reload() }
        case .reset:
            if !isReplaying { reload() }
        case .created(let event):
            if streamReady, !isReplaying { noteArrival(event) }
            apply(.upsert(event))
        case .upsert(let event):
            // An event chosen outside the map's list keeps up too: it may never be in the snapshot.
            if chosenEvent?.id == event.id { chosenEvent = event }
            if event.id == selectedEventID { loadSelectedArea(keepingCurrent: true) }
            // The answer on its way may predate this change: ask again.
            if relatedOpening == .loading(event.id) { openRelated(event.id) }
            // A past frame never takes a live change; leaving replay loads the live map.
            guard !isReplaying, let snapshot = liveSnapshot else { return }
            let shown = snapshot.events.contains { $0.id == event.id }
            let inView = viewport.box.contains(event.centroid)
            guard shown || inView else { return }
            guard canPatch(snapshot), !inBurst() else {
                schedule(after: debounce)
                return
            }
            var events = snapshot.events.filter { $0.id != event.id }
            if inView, query.matches(event, now: now()) { events.append(event) }
            liveSnapshot = snapshot.replacing(events: events.sortedForDisplay())
        case .removed(let id):
            // An open detail stays open and says so (DESIGN.md §10.3 "Gone"); closing it under
            // the reader would hide why the marker went.
            if id == selectedEventID {
                areaTask?.cancel()
                selectedDetail = .gone(selectedEvent, related: selectedDetail?.related ?? [])
            }
            if relatedOpening == .loading(id) {
                relatedRequest?.cancel()
                relatedOpening = .gone(id)
            }
            guard !isReplaying, let snapshot = liveSnapshot else { return }
            let shown = snapshot.events.contains { $0.id == id }
            if canPatch(snapshot), !(shown && inBurst()) {
                if shown { liveSnapshot = snapshot.replacing(events: snapshot.events.filter { $0.id != id }) }
            } else if shown || !snapshot.clusters.isEmpty || snapshot.truncated {
                // It may be a cluster member, or its removal lets a cut event in.
                schedule(after: debounce)
            }
        }
    }

    // MARK: Arrivals (DESIGN.md §10.1 "New event", §13 `arrive`)

    /// Live arrivals in view the map hasn't animated yet; it calls `arrived(_:)` once it has.
    public private(set) var arrivals: Set<UUID> = []
    /// The newest severe or extreme arrival in view, until the view dismisses it.
    public private(set) var toast: EventToast?
    @ObservationIgnored private var arrivalTimes: [UUID: Date] = [:]

    public func arrived(_ id: UUID) {
        arrivals.remove(id)
        arrivalTimes[id] = nil
    }

    public func dismissToast() { toast = nil }

    #if DEBUG
    /// Screenshot automation: a change as if the stream sent it.
    public func simulate(_ change: LiveChange) { apply(change) }
    #endif

    /// "Created" means first stored, not just happened: a new source's first poll brings eruptions
    /// its source last updated weeks ago. Those show, but only an event this fresh is news.
    static let newsAge: TimeInterval = 24 * 3600

    private func noteArrival(_ event: HazardEvent) {
        let t = now()
        guard viewport.box.contains(event.centroid), query.matches(event, now: t),
              t.timeIntervalSince(event.updatedAt) <= Self.newsAge else { return }
        // An arrival the map never drew (a reload left it in a cluster) is forgotten after a few
        // seconds, so the set can't grow.
        for (id, at) in arrivalTimes where t.timeIntervalSince(at) > 5 { arrived(id) }
        arrivals.insert(event.id)
        arrivalTimes[event.id] = t
        if event.severity >= .severe { toast = EventToast(event: event) }
    }

    private func canPatch(_ snapshot: MapSnapshot) -> Bool {
        viewport.zoom >= MapViewport.detailZoom && !snapshot.truncated
    }

    /// More patches than this within a second is a burst: a source's first load (Meteoalarm's
    /// sends ~3,900 at once) or a backlog after a reconnect. Each patch re-sorts the snapshot
    /// and makes the map diff its annotations, so a burst would hold the main actor for
    /// seconds; past the limit the changes fold into one debounced reload instead, which the
    /// server answers with the same state in a single response.
    static let burstLimit = 50

    @ObservationIgnored private var burstStart = Date.distantPast
    @ObservationIgnored private var burstCount = 0

    /// Counts a patch about to happen; true once this second has seen more than `burstLimit`.
    private func inBurst() -> Bool {
        let t = now()
        if t.timeIntervalSince(burstStart) > 1 {
            burstStart = t
            burstCount = 0
        }
        burstCount += 1
        return burstCount > Self.burstLimit
    }

    /// The Sources screen asks on open and on pull-to-refresh, outside the map's load.
    public func refreshSources() async {
        do {
            setSources(try await provider.sources())
            sourcesRefreshFailed = false
        } catch {
            if LoadFailure.isCancellation(error) { return }
            sourcesRefreshFailed = true
        }
    }

    private func setSources(_ list: [Source]) {
        sourceList = list
        sources = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        updateFrontLine()
    }

    /// Waits for the current load, if any (tests, pull-to-refresh).
    public func settle() async {
        await loadTask?.value
        await flightsTask?.value
        await basesTask?.value
        await historicTask?.value
    }

    /// Waits for the map's load only, not the flights (tests).
    func settleMap() async {
        await loadTask?.value
    }

    private func schedule(after delay: Duration) {
        loadTask?.cancel()
        generation += 1
        let generation = generation
        loadTask = Task { [weak self] in
            if delay > .zero { try? await Task.sleep(for: delay) }
            // Replaced before it started (a later reload in the same turn): skip the request.
            if Task.isCancelled { return }
            await self?.load(generation: generation)
        }
    }

    private func load(generation: Int) async {
        if let replay { return await loadFrame(at: replay.at, generation: generation) }
        let viewport = viewport, query = query, wantsDetections = showsDetections, provider = provider
        let wantsConflicts = showsConflicts, wantsAsh = showsAsh
        // Flights run on their own: the server waits on the feed, and hazards must not.
        startFlights(for: viewport, force: false)
        // A layer restored as on loads with the first map load; a failure waits a minute.
        if showsBases, bases == nil, basesTask == nil { startBases() }
        // Asks only when the view has left what the last answer covers.
        startHistoric()
        async let events = Self.capture { try await provider.snapshot(matching: query, in: viewport) }
        async let fires = Self.detections(from: provider, in: viewport, if: wantsDetections)
        async let conflictList = Self.conflicts(from: provider, in: viewport, if: wantsConflicts)
        async let ashList = Self.ash(from: provider, in: viewport, if: wantsAsh)
        async let sourceList = Self.capture { try await provider.sources() }
        let (eventResult, fireResult, conflictResult, ashResult, sourceResult)
            = await (events, fires, conflictList, ashList, sourceList)
        // A newer load started meanwhile: its answer is the one to show.
        guard generation == self.generation, !Task.isCancelled else { return }

        switch eventResult {
        case .success(let snapshot):
            liveSnapshot = snapshot
            liveSnapshotZoom = viewport.zoom
            liveSnapshotQuery = query
            liveIsBehind = false
            lastSuccess = now()
            serverClock = (snapshot.generatedAt, now())
            livePhase = .loaded
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            livePhase = .failed(LoadFailure(error))
        }
        if case .success(let list) = sourceResult { setSources(list) }
        switch conflictResult {
        case .success(let layer)?:
            // Off again while it loaded: drop it.
            if showsConflicts { conflicts = layer }
            conflictsFailed = false
        case .failure(let error)?:
            if !LoadFailure.isCancellation(error) { conflictsFailed = true }
        case nil:
            break
        }
        switch ashResult {
        case .success(let layer)?:
            // Off again while it loaded: drop it.
            if showsAsh { ash = layer }
            ashFailed = false
        case .failure(let error)?:
            if !LoadFailure.isCancellation(error) { ashFailed = showsAsh }
        case nil:
            break
        }
        switch fireResult {
        case .success(let layer)?:
            detections = layer
            detectionsFailed = false
        case .failure(let error)?:
            if !LoadFailure.isCancellation(error) { detectionsFailed = true }
        case nil:
            break
        }
    }

    // MARK: Replay (ADR 39)

    /// Where the time bar stands; nil while the map is live, or paused beside a page that says how
    /// things are now.
    public var replay: ReplayPosition? { isReplaying ? heldReplay : nil }
    /// Stored, not read from the position: the map and the lists ask it, and a step of the bar must
    /// not draw them all again.
    public private(set) var isReplaying = false
    /// Kept while paused. In memory only: the app always opens live.
    private var heldReplay: ReplayPosition?

    /// The stream's changes went by while the map replayed, so the live events are as old as their
    /// last load until the next one, however fresh the stream is.
    private var liveIsBehind = false

    /// The frame on the map: through a load or a failure the last one, with its own time. Nil until
    /// the first one of this replay arrives.
    public private(set) var replayFrame: ReplayFrame?
    private var framePhase: Phase = .loading
    /// The minute `replayFrame` answered. Its `asOf` is the server's own minute when this device's
    /// clock is a few seconds ahead.
    private var frameAskedFor: Date?

    /// The bar has moved on from the frame on the map.
    public var replayIsCatchingUp: Bool {
        guard let replay else { return false }
        if case .failed = framePhase { return false }
        return replayFrame == nil || replay.at != frameAskedFor
    }

    /// The first minute Shield has a record of, from the last frame; nil once the record covers the
    /// 90 days, or before any frame.
    public private(set) var recordedSince: Date?

    /// The frame on the map is from before the record: an empty map that means nothing.
    public var replayIsBeforeRecord: Bool { isReplaying && replayFrame?.isBeforeRecord == true }

    /// What the counts are taken from: nothing before the record, where 0 would be a claim too.
    public var countedSnapshot: MapSnapshot? { replayIsBeforeRecord ? nil : snapshot }

    /// The bar stands before the record, as far as the last frame says; it changes under a finger.
    public var replayBarIsBeforeRecord: Bool {
        guard let replay, let recordedSince else { return false }
        return replay.at < recordedSince
    }

    /// "Replay · 1 Dec, 14:00 UTC".
    public var replayStatus: String { replayStatus(style: .utc) }

    /// `replayStatus`, with the minute on the chosen clock.
    public func replayStatus(style: TimeStyle) -> String {
        ReplayWords.status(asOf: replayFrame?.asOf, phase: framePhase, style: style)
    }

    /// The layers replay hides, as the live map has them.
    private struct HeldLayers {
        let flights: Bool, detections: Bool, conflicts: Bool, ash: Bool

        @MainActor init(_ model: LiveMapModel) {
            flights = model.showsFlights
            detections = model.showsDetections
            conflicts = model.showsConflicts
            ash = model.showsAsh
        }
    }

    @ObservationIgnored private var heldLayers: HeldLayers?

    /// The server's time in the last live answer, and this device's when it came.
    @ObservationIgnored private var serverClock: (server: Date, device: Date)?
    /// Server time less device time, as far as it is known. An answer can be older than it looks (a
    /// cached one), never newer: so a live answer only moves this forward, for a device that runs
    /// slow, and only the server refusing a minute that hasn't come moves it back.
    @ObservationIgnored private var clockOffset: TimeInterval = 0

    /// The present the bar measures from: the server's, when this device's clock is known to be wrong.
    public var replayNow: Date { now().addingTimeInterval(clockOffset) }

    /// The server's present, as the last live answer measured it; this device's before one comes.
    /// For ages that must not rest on this device's clock (the front line's age line).
    public var serverNow: Date { now().addingTimeInterval(measuredOffset ?? 0) }

    /// Lists a server cluster's events in the sheet. False in replay, where the circle is of then
    /// and the list would be of now: the map zooms in to it instead.
    @discardableResult
    public func open(_ cluster: EventCluster) -> Bool {
        guard !isReplaying else { return false }
        show(ClusterArea(cluster: cluster, zoom: liveSnapshotZoom, query: liveSnapshotQuery, provider: provider))
        return true
    }

    /// Lists the events of a cluster the map made of its own markers (from zoom 6).
    public func open(clustered events: [HazardEvent]) {
        show(ClusterArea(events: events))
    }

    public func closeArea() {
        clusterTask?.cancel()
        clusterTask = nil
        openArea = nil
    }

    private func show(_ area: ClusterArea) {
        clusterTask?.cancel()
        selectedEventID = nil
        frontLine.close()
        openArea = area
        clusterTask = Task { await area.load() }
    }

    /// Shows the past: the last 7 days at the newest frame, or where a paused replay stood.
    public func startReplay() {
        guard !isReplaying, provider.supportsReplay else { return }
        if let measuredOffset { clockOffset = max(clockOffset, measuredOffset) }
        heldReplay = heldReplay?.current(now: replayNow) ?? .start(now: replayNow)
        enterReplay()
    }

    /// Back to live.
    public func endReplay() {
        heldReplay = nil
        if isReplaying { leaveReplay() }
    }

    /// While a page that says how things are now (a country's) is open, the map beside it is live.
    public func pauseReplay() {
        if isReplaying { leaveReplay() }
    }

    /// Picks a paused replay up at the same time.
    public func resumeReplay() {
        if heldReplay != nil { startReplay() }
    }

    /// Moves the bar at once, and the map once the bar has rested: a scrub doesn't load every frame
    /// it passes.
    public func moveReplay(to position: Int) {
        guard let replay else { return }
        // On the grid it was drawn with, so a step is a step.
        let moved = replay.moved(to: position)
        guard moved != replay else { return }
        heldReplay = moved
        schedule(after: min(debounce, Self.scrubPause))
    }

    static let scrubPause: Duration = .milliseconds(250)

    public func setReplayRange(_ range: ReplayRange) {
        guard let replay, replay.range != range else { return }
        let before = replay.at
        heldReplay = replay.with(range, now: replayNow)
        if heldReplay?.at != before { reload() }
    }

    /// The filters that count in what is shown.
    public var shownQuery: EventQuery { isReplaying ? query.inReplay : query }

    /// "Reset filters": every filter but the country, or in replay only those replay applies.
    public func resetFilters() {
        query = isReplaying ? query.resetInReplay : EventQuery(country: query.country)
    }

    /// The selected event as the frame has it; nil while live or before the first frame.
    public var replayedSelection: ReplayedEvent? {
        guard isReplaying, let replayFrame, let selectedEventID else { return nil }
        let then = replayFrame.snapshot.events.first { $0.id == selectedEventID }
        return ReplayedEvent(asOf: replayFrame.asOf, event: then,
                             pageIsThen: selectedDetail == .failed && then != nil && selectedEvent == then)
    }

    private func enterReplay() {
        // The list is of now; the frames are of then.
        closeArea()
        heldLayers = HeldLayers(self)
        isReplaying = true
        updateFrontLine()
        liveIsBehind = true
        showLayers(flights: false, detections: false, conflicts: false, ash: false)
        toast = nil
        arrivals = []
        arrivalTimes = [:]
        replayFrame = nil
        framePhase = .loading
        reload()
    }

    private func leaveReplay() {
        isReplaying = false
        updateFrontLine()
        replayFrame = nil
        if let held = heldLayers {
            heldLayers = nil
            showLayers(flights: held.flights, detections: held.detections, conflicts: held.conflicts, ash: held.ash)
        }
        reload()
    }

    /// Switches the layers without saving: the person didn't.
    private func showLayers(flights: Bool, detections: Bool, conflicts: Bool, ash: Bool) {
        restoring = true
        defer { restoring = false }
        showsFlights = flights
        showsDetections = detections
        showsConflicts = conflicts
        showsAsh = ash
    }

    /// Each minute in replay: the bar's end follows the present. A past minute doesn't change, so it
    /// is loaded again only while it is still settling, or after a failure. An event's page is
    /// today's, so how fresh its source is keeps up too.
    func keepReplayCurrent() async {
        guard let replay else { return }
        heldReplay = replay.current(now: replayNow)
        let settling = replayNow.timeIntervalSince(replay.at) < 120
        if settling || framePhase != .loaded || heldReplay?.at != replay.at { reload() }
        let provider = provider
        if case .success(let list) = await Self.capture({ try await provider.sources() }) { setSources(list) }
    }

    private func loadFrame(at: Date, generation: Int) async {
        let viewport = viewport, query = query, provider = provider
        // Places, not events: these two stay in replay.
        if showsBases, bases == nil, basesTask == nil { startBases() }
        startHistoric()
        let result = await Self.capture { try await provider.replay(matching: query, in: viewport, at: at) }
        // A newer load, or the live map, started meanwhile.
        guard generation == self.generation, !Task.isCancelled, isReplaying else { return }
        switch result {
        case .success(let frame):
            replayFrame = frame
            frameAskedFor = at
            recordedSince = frame.recordedSince
            framePhase = .loaded
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            if error as? ReplayRefusal == .future {
                // No live answer yet to tell the time by: ask for one.
                if serverClock == nil,
                   case .success(let live) = await Self.capture({ try await provider.snapshot(matching: query, in: viewport) }) {
                    guard generation == self.generation, !Task.isCancelled, isReplaying else { return }
                    serverClock = (live.generatedAt, now())
                }
                if followServerClock() { return }
            }
            framePhase = .failed(LoadFailure(error))
        }
    }

    private var measuredOffset: TimeInterval? {
        serverClock.map { $0.server.timeIntervalSince($0.device) }
    }

    /// The device's clock runs ahead: measures from the server's instead and asks again. False when
    /// that changes nothing, so a refusal can't loop.
    private func followServerClock() -> Bool {
        guard let offset = measuredOffset, let replay, offset < clockOffset - 30 else { return false }
        clockOffset = offset
        heldReplay = replay.current(now: replayNow)
        guard heldReplay?.at != replay.at else { return false }
        reload()
        return true
    }

    private nonisolated static func capture<T: Sendable>(
        _ body: @Sendable () async throws -> T
    ) async -> Result<T, any Error> {
        do { return .success(try await body()) } catch { return .failure(error) }
    }

    /// Fetches the selected event's detail. A newer selection cancels the older fetch, and a
    /// late answer for an event no longer selected is dropped.
    private func loadSelectedArea(keepingCurrent: Bool = false) {
        areaTask?.cancel()
        defer { openedDetail = nil }
        guard let id = selectedEventID else {
            selectedDetail = nil
            return
        }
        if let openedDetail, openedDetail.event.id == id {
            selectedDetail = .loaded(openedDetail)
            return
        }
        // A refetch for the same event (a live update) keeps what is shown until the new answer
        // arrives, so nothing flickers; a new selection starts from loading.
        if !keepingCurrent || selectedDetail == nil { selectedDetail = .loading }
        let provider = provider
        areaTask = Task { [weak self] in
            let result = await Self.capture { try await provider.detail(id: id) }
            guard let self, !Task.isCancelled, self.selectedEventID == id else { return }
            switch result {
            case .success(let detail?):
                if self.chosenEvent?.id == id { self.chosenEvent = detail.event }
                self.selectedDetail = .loaded(detail)
            case .success(nil):
                // Gone needs the event as last seen to say what it was; an id never seen (a
                // stale link) has nothing to show, so the selection goes.
                if let last = self.selectedEvent {
                    self.selectedDetail = .gone(last, related: self.selectedDetail?.related ?? [])
                } else {
                    self.selectedEventID = nil
                }
            case .failure:
                // A failed refresh keeps what is shown: the last detail, or Gone with its links.
                switch self.selectedDetail {
                case .loaded, .gone: return
                default: self.selectedDetail = .failed
                }
            }
        }
    }

    /// Waits for an in-flight area fetch (tests).
    func settleArea() async {
        await areaTask?.value
    }

    private func resetHistoric() {
        historicTask?.cancel()
        historicTask = nil
        historicGeneration += 1
        historic = nil
        historicAnswer = nil
        historicFailed = false
        historicFailedAt = nil
        historicFailedRequest = nil
        historicRateLimited = false
        historicAnswered = nil
        historicAsking = nil
    }

    /// The answer with the filters shown, or nothing (the legend says loading) when it can't show
    /// them: never the old sites under the new filters' title.
    private func showHistoricAnswer() {
        guard let historicAnswer, let historicAnswered,
              historicAnswered.canShow(kinds: historicKinds, worldHeritageOnly: historicWorldHeritageOnly)
        else {
            historic = nil
            return
        }
        historic = historicAnswer.filtered(to: historicKinds, worldHeritageOnly: historicWorldHeritageOnly)
    }

    private func updateHistoricChips() {
        let chips = historic?.chipSites(in: viewport.box) ?? []
        if chips != historicChips { historicChips = chips }
    }

    /// Drops the request in flight, if any: its answer would replace one that serves the view.
    private func dropHistoricRequest() {
        guard historicTask != nil else { return }
        historicTask?.cancel()
        historicTask = nil
        historicAsking = nil
        historicGeneration += 1
    }

    /// Asks for the current view's sites unless the last answer, or the request in flight, already
    /// serves it. A failure waits a minute from when it was asked, as the bases layer does, but
    /// only before asking the same again: a different view is asked at once.
    private func startHistoric() {
        guard showsHistoric, provider.supportsHistoric else { return }
        // Not before the map has reported a view: the default is the whole world at zoom 1.
        guard hasViewport else { return }
        if let historicAnswered, let historicAnswer,
           historicAnswered.serves(viewport, kinds: historicKinds, worldHeritageOnly: historicWorldHeritageOnly,
                                   truncated: historicAnswer.isTruncated) {
            dropHistoricRequest()
            // Back inside the answer: whatever failed elsewhere no longer concerns this view.
            historicFailed = false
            if !historicRateLimited {
                historicFailedAt = nil
                historicFailedRequest = nil
            }
            return
        }
        if historicTask != nil, let historicAsking,
           historicAsking.serves(viewport, kinds: historicKinds, worldHeritageOnly: historicWorldHeritageOnly,
                                 truncated: false) { return }
        let wanted = HistoricRequest(viewport, kinds: historicKinds, worldHeritageOnly: historicWorldHeritageOnly)
        if let historicFailedAt, now().timeIntervalSince(historicFailedAt) < historicHoldBack,
           historicRateLimited || wanted == historicFailedRequest {
            // Not asked: the legend says the view didn't load, not "loading" or the old count.
            historicFailed = true
            return
        }
        historicTask?.cancel()
        historicGeneration += 1
        let generation = historicGeneration, provider = provider, askedAt = now()
        historicAsking = wanted
        historicTask = Task { [weak self] in
            let result = await Self.capture { try await provider.historic(wanted) }
            guard let self, generation == self.historicGeneration, !Task.isCancelled, self.showsHistoric else { return }
            self.historicTask = nil
            self.historicAsking = nil
            switch result {
            case .success(let layer):
                self.historicAnswer = layer
                self.historic = layer.filtered(to: self.historicKinds, worldHeritageOnly: self.historicWorldHeritageOnly)
                self.historicAnswered = wanted
                self.historicFailed = false
                self.historicFailedAt = nil
                self.historicFailedRequest = nil
                // A view that moved while this was asked waited on it; if the answer doesn't
                // serve it after all (too dense for chips, cut short), ask for it now.
                self.startHistoric()
            case .failure(let error):
                if LoadFailure.isCancellation(error) { return }
                self.historicFailed = true
                self.historicFailedAt = askedAt
                self.historicFailedRequest = wanted
                let limit = error as? any UserFacingError
                self.historicRateLimited = limit?.isRateLimit ?? false
                self.historicHoldBack = self.historicRateLimited ? max(60, limit?.retryAfter ?? 60) : 60
                // A view that waited on this request is asked for now (the same view waits).
                self.startHistoric()
            }
        }
    }

    private func startBases() {
        guard provider.supportsBases else { return }
        if let basesFailedAt, now().timeIntervalSince(basesFailedAt) < 60 { return }
        basesTask?.cancel()
        basesGeneration += 1
        // A failure is dated from the request, so the map's minute poll is the one that retries.
        let generation = basesGeneration, provider = provider, askedAt = now()
        basesTask = Task { [weak self] in
            let result = await Self.capture { try await provider.bases() }
            guard let self, generation == self.basesGeneration, !Task.isCancelled, self.showsBases else { return }
            self.basesTask = nil
            switch result {
            case .success(let layer):
                self.bases = layer
                self.basesFailed = false
                self.basesFailedAt = nil
            case .failure(let error):
                if LoadFailure.isCancellation(error) { return }
                self.basesFailed = true
                self.basesFailedAt = askedAt
            }
        }
    }

    /// Asks for the flights in view now, the same view included (the minute timer, tests).
    public func refreshFlights() async {
        startFlights(for: viewport, force: true)
        await flightsTask?.value
    }

    /// Keeps the flights current while the layer is on: one request a minute for the view on
    /// screen (ADR 28). Attach to the view with the layer's state as its id.
    public func keepFlightsFresh(
        sleep: @escaping @Sendable (Duration) async -> Void = { try? await Task.sleep(for: $0) }
    ) async {
        let interval = TimeInterval(Self.flightsInterval.components.seconds)
        func elapsed() -> TimeInterval {
            flightsAskedAt.map { now().timeIntervalSince($0) } ?? interval
        }
        while showsFlights, !Task.isCancelled {
            // A view change asks at once and restarts the minute, so wait from the last request;
            // with nothing asked yet (a view too large), a whole minute.
            let wait = flightsAskedAt == nil ? interval : min(interval, max(1, (interval - elapsed()).rounded(.up)))
            await sleep(.seconds(wait))
            guard showsFlights, !Task.isCancelled else { return }
            if elapsed() >= interval { await refreshFlights() }
        }
    }

    /// Starts a flights request unless the layer is off, the view is too large (which clears the
    /// layer), or — without `force` — this box was already asked for.
    private func startFlights(for viewport: MapViewport, force: Bool) {
        guard showsFlights else { return }
        let box = viewport.box.asSent
        guard AircraftArea.fits(box) else {
            needZoomForFlights()
            return
        }
        // Same view: keep its state, "zoom in" from the server included, until the timer asks.
        if !force, box == flightsBox { return }
        flightsNeedZoom = false
        flightsTask?.cancel()
        flightsGeneration += 1
        let generation = flightsGeneration, provider = provider
        flightsBox = box
        flightsAskedAt = now()
        flightsTask = Task { [weak self] in
            let result = await Self.capture { try await provider.aircraft(in: box) }
            guard let self, generation == self.flightsGeneration, !Task.isCancelled, self.showsFlights else { return }
            switch result {
            case .success(let layer):
                self.flights = layer
                self.flightsShownBox = box
                self.flightsFailed = false
                if let hex = self.selectedAircraftHex, let seen = layer.aircraft.first(where: { $0.hex == hex }) {
                    self.chosenAircraft = seen
                }
            case .failure(let error) where error is AircraftArea.TooLarge:
                self.needZoomForFlights()
                // Refused: not asked again for this view until the timer.
                self.flightsBox = box
            case .failure(let error):
                if LoadFailure.isCancellation(error) { return }
                self.flightsFailed = true
                // Another view's positions would be counted as this one's.
                if self.flightsShownBox != box {
                    self.flights = nil
                    self.flightsShownBox = nil
                }
            }
        }
    }

    private func needZoomForFlights() {
        flightsTask?.cancel()
        flightsGeneration += 1
        flightsNeedZoom = true
        flights = nil
        flightsShownBox = nil
        flightsFailed = false
        flightsBox = nil
        selectedAircraftHex = nil
    }

    private nonisolated static func conflicts(
        from provider: any HazardEventProvider, in viewport: MapViewport, if wanted: Bool
    ) async -> Result<MapSnapshot, any Error>? {
        guard wanted else { return nil }
        return await capture { try await provider.snapshot(matching: .conflicts, in: viewport) }
    }

    /// Asked at zoom 6 or closer whatever the map's zoom, so the server never groups the few
    /// advisories there are (VIEWS.md W11).
    private nonisolated static func ash(
        from provider: any HazardEventProvider, in viewport: MapViewport, if wanted: Bool
    ) async -> Result<MapSnapshot, any Error>? {
        guard wanted else { return nil }
        let ungrouped = MapViewport(box: viewport.box, zoom: max(viewport.zoom, MapViewport.detailZoom))
        return await capture { try await provider.snapshot(matching: .volcanicAsh, in: ungrouped) }
    }

    private nonisolated static func detections(
        from provider: any HazardEventProvider, in viewport: MapViewport, if wanted: Bool
    ) async -> Result<DetectionLayer, any Error>? {
        guard wanted else { return nil }
        return await capture { try await provider.detections(in: viewport) }
    }
}

/// An error whose message was written for the person using the app.
public protocol UserFacingError: Error {
    var userMessage: String { get }
    /// The server asked for fewer requests (429): every request waits, not only the one refused.
    var isRateLimit: Bool { get }
    /// The server's Retry-After, in seconds, when it sent one.
    var retryAfter: TimeInterval? { get }
}

extension UserFacingError {
    public var isRateLimit: Bool { false }
    public var retryAfter: TimeInterval? { nil }
}

/// Why a load failed, in words for the user.
public enum LoadFailure: Equatable, Sendable {
    /// The device has no network.
    case offline
    /// The network works but Shield's API could not be reached or answered with an error.
    case unreachable(String)

    public init(_ error: any Error) {
        if let url = error as? URLError {
            switch url.code {
            case .notConnectedToInternet, .networkConnectionLost, .dataNotAllowed,
                 .internationalRoamingOff, .callIsActive:
                self = .offline
                return
            case .cannotConnectToHost, .cannotFindHost, .timedOut, .dnsLookupFailed:
                self = .unreachable("Evenwatch’s server isn’t responding.")
                return
            default:
                break
            }
        }
        // Only words written for people. Library errors (decoding, generated client) describe
        // themselves with debug dumps, which must never reach the banner.
        if let described = (error as? any UserFacingError)?.userMessage {
            self = .unreachable(described)
        } else {
            self = .unreachable("Something went wrong loading events.")
        }
    }

    public var message: String {
        switch self {
        case .offline: "You’re offline."
        case .unreachable(let reason): reason
        }
    }

    static func isCancellation(_ error: any Error) -> Bool {
        error is CancellationError || (error as? URLError)?.code == .cancelled
    }
}

extension Duration {
    var seconds: TimeInterval {
        let (s, atto) = components
        return TimeInterval(s) + TimeInterval(atto) / 1e18
    }
}
