import Foundation
import Observation

/// Front line changes (Ukraine), ADR 43: the week, its places' cells, the chosen day and the open
/// day's detail. `LiveMapModel` owns it and says when it is shown: only while `/v1/sources` lists
/// `viina`, the layer is on, and the map is not replaying (spec §5, §6.8).
///
/// The week is asked for when the layer shows and then hourly; its cells once per shapes file,
/// which is named by its content. Moving the day changes only which codes are drawn.
@MainActor @Observable
public final class FrontLineModel {
    /// The week, oldest day first; nil before an answer, or since the server said it has none.
    public private(set) var week: FrontWeek? {
        didSet { join() }
    }
    /// The cells of the file at `placesPath`: the week's, or the last week's while the week's
    /// own file loads (the last cells stay drawn meanwhile).
    public private(set) var places: FrontPlaces? {
        didSet { join() }
    }
    /// The shapes path `places` was read from.
    public private(set) var placesPath: String?
    /// The server hasn't loaded VIINA, or the week has no published day: "no data yet".
    public private(set) var notYet = false
    /// The cells drawn: held by Russia or contested on some day, or changed hands. Joined once
    /// per week and file, not per read.
    public private(set) var drawn: [FrontPlace] = []
    /// The server marks `viina` stale: the key says "no current data" (set by `LiveMapModel`).
    public internal(set) var stale = false
    /// Whether the layer is on the map (set by `LiveMapModel`).
    public private(set) var isShown = false

    /// The chosen day's date; nil is the newest, so the next published day takes over.
    public private(set) var chosenDate: String?
    /// The open detail's day. It stays on its day while the slider moves (owner, 2026-12-20), and
    /// closes when the day leaves the week, the layer goes, or another selection opens.
    public private(set) var openDate: String?

    /// The last week request failed (a failed refetch keeps the week it had).
    private var weekFailed = false
    /// The shapes path whose last request failed.
    private var shapesFailedPath: String?
    /// The shapes path being read.
    private var shapesLoadingPath: String?
    /// The week's cells match none of its places: wrong rather than empty.
    private var unmatched = false
    /// When the last week answer came: within the hour, showing the layer again asks nothing.
    private var answeredAt: Date?
    private var weekTask: Task<Void, Never>?
    private var shapesTask: Task<Void, Never>?
    private var pollTask: Task<Void, Never>?

    private let provider: any HazardEventProvider
    private let now: @Sendable () -> Date
    /// Called when a day opens, so the map's other selections close.
    @ObservationIgnored var didOpen: () -> Void = {}

    /// VIINA publishes about once a day; once an hour finds a new day soon enough.
    static let interval: TimeInterval = 3600

    init(provider: any HazardEventProvider, now: @escaping @Sendable () -> Date) {
        self.provider = provider
        self.now = now
    }

    // MARK: State

    /// The week's own cells are drawn.
    private var hasWeeksCells: Bool {
        guard let week else { return false }
        return placesPath == week.shapesPath
    }

    /// Shown, and the week failed with nothing to show, the week's own cells failed, or they
    /// match none of its places.
    public var failed: Bool {
        if weekFailed, week == nil, !notYet { return true }
        guard let week, !week.days.isEmpty else { return false }
        return shapesFailedPath == week.shapesPath || unmatched
    }

    /// The week is here and its own cells are on their way.
    public var loading: Bool {
        guard let week, !week.days.isEmpty else { return false }
        return !hasWeeksCells && !failed
    }

    // MARK: Days

    /// The chosen day's index in `week.days`; nil in an empty week.
    public var dayIndex: Int? { week?.dayIndex(of: chosenDate) }

    public var chosenDay: FrontDay? {
        guard let week, let dayIndex else { return nil }
        return week.days[dayIndex]
    }

    /// The open detail's day, while the week holds it.
    public var openDay: FrontDay? {
        guard let openDate else { return nil }
        return week?.days.first { $0.date == openDate }
    }

    /// Chooses day `index`. The newest is no choice: it stays "newest", so a new day takes over.
    public func chooseDay(_ index: Int) {
        guard let week, week.days.indices.contains(index) else { return }
        chosenDate = index == week.days.count - 1 ? nil : week.days[index].date
    }

    /// The slider is there: the layer is on, its places are drawn, and the week has two days or
    /// more to step over.
    public var slides: Bool {
        isShown && places != nil && !failed && dayIndex != nil && (week?.days.count ?? 0) >= 2
    }

    // MARK: The detail

    /// Opens day `date`'s detail, from the headline or a tap on a changed place.
    public func open(_ date: String) {
        guard isShown, week?.contains(day: date) == true else { return }
        openDate = date
        didOpen()
    }

    public func close() {
        openDate = nil
    }

    /// The ids of the places that changed hands on the chosen day: what a tap on the map can open.
    public var tappable: Set<Int64> {
        guard let day = chosenDay else { return [] }
        return Set(day.toRussia + day.toUkraine)
    }

    /// One direction's places on `day`, as the detail lists them: by name, the unnamed last. Nil
    /// while the week's own cells are on their way ("Loading place names…"). If they failed, the
    /// places are listed without names, as on the web.
    public func detailPlaces(_ direction: FrontDirection, on day: FrontDay) -> [FrontDetailPlace]? {
        guard !loading else { return nil }
        let known = hasWeeksCells ? places?.byID ?? [:] : [:]
        let found = day.places(direction).map { id in
            FrontDetailPlace(id: id, name: known[id]?.name ?? "", box: known[id]?.box)
        }
        return found.sorted { a, b in
            if a.name.isEmpty != b.name.isEmpty { return !a.name.isEmpty }
            return a.name.localizedStandardCompare(b.name) == .orderedAscending
        }
    }

    private func join() {
        guard let week, let places else {
            drawn = []
            unmatched = false
            return
        }
        let changed = Set(week.days.flatMap { $0.toRussia + $0.toUkraine })
        // A row of all "U" draws nothing: the web's rule.
        drawn = places.byID.values.filter { place in
            changed.contains(place.id) || week.holds[place.id].map { $0.contains { $0 != "U" } } == true
        }
        unmatched = placesPath == week.shapesPath && drawn.isEmpty && week.namesPlaces
    }

    // MARK: Loading

    /// Shows or hides the layer. Hiding only stops the hourly asking and closes the detail: what
    /// is loading finishes, so showing it again finds it.
    func setShown(_ shown: Bool) {
        guard shown != isShown else { return }
        isShown = shown
        if shown {
            if answeredAt.map({ now().timeIntervalSince($0) >= Self.interval }) ?? true, weekTask == nil {
                refresh()
            } else {
                loadShapesIfNeeded()
            }
            pollTask = Task { [weak self] in
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(Self.interval)) } catch { return }
                    guard let self else { return }
                    self.refresh(retryingShapes: true)
                }
            }
        } else {
            pollTask?.cancel()
            pollTask = nil
            openDate = nil
        }
    }

    /// Asks for the week again, and for its cells if they failed.
    public func retry() {
        refresh(retryingShapes: true)
    }

    /// Asks for the week now. `retryingShapes`: a failed file is asked for again too.
    func refresh(retryingShapes: Bool = false) {
        guard isShown else { return }
        weekTask?.cancel()
        weekTask = Task { [weak self, provider] in
            let result: Result<FrontWeek?, any Error>
            do { result = .success(try await provider.frontLine()) } catch { result = .failure(error) }
            guard !Task.isCancelled, let self else { return }
            self.weekTask = nil
            self.take(result, retryingShapes: retryingShapes)
        }
    }

    private func take(_ result: Result<FrontWeek?, any Error>, retryingShapes: Bool) {
        switch result {
        case .success(let answer):
            weekFailed = false
            answeredAt = now()
            // The same release with the same file is the same week: nothing to redraw.
            if answer?.version != week?.version || answer?.shapesPath != week?.shapesPath || (answer == nil) != (week == nil) {
                week = answer
            }
            notYet = answer.map { $0.days.isEmpty } ?? true
            if let openDate, answer?.contains(day: openDate) != true { self.openDate = nil }
            if retryingShapes, shapesFailedPath == answer?.shapesPath { shapesFailedPath = nil }
            loadShapesIfNeeded()
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            // A failed refetch keeps the last week: only a week with nothing to show has failed.
            weekFailed = true
            if retryingShapes, shapesFailedPath == week?.shapesPath { shapesFailedPath = nil }
            loadShapesIfNeeded()
        }
    }

    /// Reads the week's cells unless they are here, on their way, or failed (until a retry).
    /// A week with no day needs none: any read for another file stops.
    private func loadShapesIfNeeded() {
        guard let week, !week.days.isEmpty else {
            shapesTask?.cancel()
            shapesTask = nil
            shapesLoadingPath = nil
            shapesFailedPath = nil
            return
        }
        let path = week.shapesPath
        guard placesPath != path, shapesLoadingPath != path, shapesFailedPath != path else { return }
        shapesTask?.cancel()
        shapesLoadingPath = path
        shapesTask = Task { [weak self, provider] in
            let result: Result<FrontPlaces, any Error>
            do { result = .success(try await provider.frontLineShapes(at: path)) } catch { result = .failure(error) }
            guard !Task.isCancelled, let self, self.shapesLoadingPath == path else { return }
            self.shapesLoadingPath = nil
            self.shapesTask = nil
            // A newer week may name another file by now: this one is no longer wanted.
            guard self.week?.shapesPath == path else {
                self.loadShapesIfNeeded()
                return
            }
            switch result {
            case .success(let cells):
                self.placesPath = path
                self.places = cells
                self.shapesFailedPath = nil
            case .failure(let error):
                if LoadFailure.isCancellation(error) { return }
                self.shapesFailedPath = path
            }
        }
    }

    /// Waits for the requests in flight (tests).
    func settle() async {
        await weekTask?.value
        await shapesTask?.value
    }
}

/// A row of the detail: a place that changed hands.
public struct FrontDetailPlace: Sendable, Hashable, Identifiable {
    public var id: Int64
    /// Empty when the cells name none.
    public var name: String
    /// Where to frame it; nil when its cell didn't come with the file, so the row is no button.
    public var box: GeoBox?

    public var displayName: String { name.isEmpty ? FrontLineWords.unnamedPlace : name }

    /// What the map shows when the row is pressed: the cell and a margin, at least 0.1° across
    /// (about 10 km: a village and its fields), as on the web.
    public var frame: GeoBox? {
        guard let box else { return nil }
        let corner = Coordinate(latitude: box.minLatitude, longitude: box.minLongitude)
        let opposite = Coordinate(latitude: box.maxLatitude, longitude: box.maxLongitude)
        return EventGeometry.lines([[corner, opposite]]).frame(around: corner, minimumSpan: 0.1)
    }
}
