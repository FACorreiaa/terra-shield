import Foundation
import Observation

/// Front line changes (Ukraine), ADR 43: the week, its places' cells, the chosen day and the open
/// day's detail. `LiveMapModel` owns it and says when it is shown: only while `/v1/sources` lists
/// `viina`, the layer is on, and the map is not replaying (spec §5, §6.8).
///
/// The week is asked for when the layer shows and then hourly; its cells once per shapes file.
/// Moving the day changes only which codes are drawn, never what is loaded.
@MainActor @Observable
public final class FrontLineModel {
    /// The week, oldest day first; nil before an answer, or since the server said it has none.
    public private(set) var week: FrontWeek?
    /// The cells of the week's shapes file, or the last file's while a new one loads.
    public private(set) var places: FrontPlaces?
    /// The server hasn't loaded VIINA, or the week has no published day: "no data yet".
    public private(set) var notYet = false
    /// Shown, and the week, or the cells it names, failed with nothing to show; or the cells match
    /// none of the week's places, which is wrong rather than empty.
    public var failed: Bool {
        (weekFailed && week == nil && !notYet) || (shapesFailed && places == nil) || unmatched
    }
    /// The week is here and its cells are on their way: nothing on the map yet.
    public var loading: Bool {
        guard let week, !week.days.isEmpty else { return false }
        return places == nil && !failed
    }
    /// The server marks `viina` stale: the key says "no current data" (set by `LiveMapModel`).
    public internal(set) var stale = false
    /// Whether the layer is on the map (set by `LiveMapModel`).
    public private(set) var isShown = false

    /// The chosen day's date; nil is the newest, so the next published day takes over.
    public private(set) var chosenDate: String?
    /// The open detail's day. It stays on its day while the slider moves (owner, 2026-12-20), and
    /// closes when the day leaves the week, the layer goes, or another selection opens.
    public private(set) var openDate: String?

    private var weekFailed = false
    private var shapesFailed = false
    /// The path `places` was read from.
    private var placesPath: String?
    private var weekTask: Task<Void, Never>?
    private var shapesTask: Task<Void, Never>?
    private var pollTask: Task<Void, Never>?
    private var askedAt: Date?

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

    /// One direction's places on `day`, as the detail lists them: by name, the unnamed last.
    /// Nil while the cells load: "Loading place names…", not a column of "Unnamed place".
    public func detailPlaces(_ direction: FrontDirection, on day: FrontDay) -> [FrontDetailPlace]? {
        guard let places else { return nil }
        let found = day.places(direction).map { id in
            FrontDetailPlace(id: id, name: places.byID[id]?.name ?? "", box: places.byID[id]?.box)
        }
        return found.sorted { a, b in
            if a.name.isEmpty != b.name.isEmpty { return !a.name.isEmpty }
            return a.name.localizedStandardCompare(b.name) == .orderedAscending
        }
    }

    // MARK: What the map draws

    /// The cells the week draws: held by Russia, contested, or changed on some day.
    public var drawn: [FrontPlace] {
        guard let week, let places else { return [] }
        let changed = Set(week.days.flatMap { $0.toRussia + $0.toUkraine })
        return places.byID.values.filter { week.holds[$0.id] != nil || changed.contains($0.id) }
    }

    /// A week naming places whose cells match none of them.
    private var unmatched: Bool {
        guard let week, places != nil, week.namesPlaces else { return false }
        return drawn.isEmpty
    }

    // MARK: Loading

    /// Shows or hides the layer. Hiding keeps what was loaded for a quick return, stops asking,
    /// and closes the detail.
    func setShown(_ shown: Bool) {
        guard shown != isShown else { return }
        isShown = shown
        if shown {
            if askedAt.map({ now().timeIntervalSince($0) >= Self.interval }) ?? true { refresh() }
            pollTask = Task { [weak self] in
                while !Task.isCancelled {
                    do { try await Task.sleep(for: .seconds(Self.interval)) } catch { return }
                    self?.refresh()
                }
            }
        } else {
            pollTask?.cancel()
            pollTask = nil
            weekTask?.cancel()
            weekTask = nil
            shapesTask?.cancel()
            shapesTask = nil
            openDate = nil
        }
    }

    /// Asks for the week again, and the cells again if they failed.
    public func retry() {
        refresh()
        if shapesFailed, let week { loadShapes(for: week) }
    }

    /// Asks for the week now.
    func refresh() {
        guard isShown else { return }
        askedAt = now()
        weekTask?.cancel()
        weekTask = Task { [weak self, provider] in
            let result: Result<FrontWeek?, any Error>
            do { result = .success(try await provider.frontLine()) } catch { result = .failure(error) }
            guard !Task.isCancelled, let self else { return }
            self.take(result)
        }
    }

    private func take(_ result: Result<FrontWeek?, any Error>) {
        switch result {
        case .success(let answer):
            weekFailed = false
            // The same release with the same file is the same week: nothing to redraw.
            if let answer, let week, answer.version == week.version, answer.shapesPath == week.shapesPath { return }
            week = answer
            notYet = answer.map { $0.days.isEmpty } ?? true
            if let openDate, answer?.contains(day: openDate) != true { self.openDate = nil }
            if let answer, !answer.days.isEmpty, answer.shapesPath != placesPath || places == nil {
                loadShapes(for: answer)
            }
        case .failure(let error):
            if LoadFailure.isCancellation(error) { return }
            // A failed refetch keeps the last week: only a week with nothing to show has failed.
            weekFailed = true
        }
    }

    private func loadShapes(for week: FrontWeek) {
        let path = week.shapesPath
        shapesTask?.cancel()
        shapesTask = Task { [weak self, provider] in
            let result: Result<FrontPlaces, any Error>
            do { result = .success(try await provider.frontLineShapes(at: path)) } catch { result = .failure(error) }
            guard !Task.isCancelled, let self else { return }
            switch result {
            case .success(let cells):
                self.places = cells
                self.placesPath = path
                self.shapesFailed = false
            case .failure(let error):
                if LoadFailure.isCancellation(error) { return }
                self.shapesFailed = true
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
}
