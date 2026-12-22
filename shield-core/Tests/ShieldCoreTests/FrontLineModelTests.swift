import Foundation
import Testing
@testable import ShieldCore

/// Answers the front line with the web's fixture week and cells; the rest of the map is empty.
private final class FrontProvider: HazardEventProvider, @unchecked Sendable {
    // @unchecked: test-only; `lock` guards the fields.
    private let lock = NSLock()
    private var _week: FrontWeek?
    private var _weekFailure: (any Error)?
    private var _shapesFailure: (any Error)?
    private var _shapesDelay: Duration?
    private var _shapes: FrontPlaces
    private var _weekRequests = 0
    private var _shapesRequests = 0
    private var _listsViina = true
    private var _weekDelay: Duration?
    private var _failingPath: String?
    private var _delayedPath: String?
    private var _viinaStale = false

    init() {
        _week = FrontFixture.week()
        _shapes = (try? FrontPlaces.decode(Data(FrontFixture.shapesJSON.utf8))) ?? FrontPlaces([])
    }

    var week: FrontWeek? {
        get { lock.withLock { _week } }
        set { lock.withLock { _week = newValue } }
    }
    var weekFailure: (any Error)? {
        get { lock.withLock { _weekFailure } }
        set { lock.withLock { _weekFailure = newValue } }
    }
    var shapesFailure: (any Error)? {
        get { lock.withLock { _shapesFailure } }
        set { lock.withLock { _shapesFailure = newValue } }
    }
    var shapesDelay: Duration? {
        get { lock.withLock { _shapesDelay } }
        set { lock.withLock { _shapesDelay = newValue } }
    }
    var shapes: FrontPlaces {
        get { lock.withLock { _shapes } }
        set { lock.withLock { _shapes = newValue } }
    }
    var listsViina: Bool {
        get { lock.withLock { _listsViina } }
        set { lock.withLock { _listsViina = newValue } }
    }
    var viinaStale: Bool {
        get { lock.withLock { _viinaStale } }
        set { lock.withLock { _viinaStale = newValue } }
    }
    var weekDelay: Duration? {
        get { lock.withLock { _weekDelay } }
        set { lock.withLock { _weekDelay = newValue } }
    }
    /// Cells at this path fail.
    var failingPath: String? {
        get { lock.withLock { _failingPath } }
        set { lock.withLock { _failingPath = newValue } }
    }
    /// Cells at this path take `shapesDelay`; without it, every path does.
    var delayedPath: String? {
        get { lock.withLock { _delayedPath } }
        set { lock.withLock { _delayedPath = newValue } }
    }
    var weekRequests: Int { lock.withLock { _weekRequests } }
    var shapesRequests: Int { lock.withLock { _shapesRequests } }

    var supportsFrontLine: Bool { true }

    func frontLine() async throws -> FrontWeek? {
        let (week, failure) = lock.withLock { () -> (FrontWeek?, (any Error)?) in
            _weekRequests += 1
            return (_week, _weekFailure)
        }
        if let weekDelay { try await Task.sleep(for: weekDelay) }
        if let failure { throw failure }
        return week
    }

    func frontLineShapes(at path: String) async throws -> FrontPlaces {
        lock.withLock { _shapesRequests += 1 }
        if let shapesDelay, delayedPath == nil || delayedPath == path { try await Task.sleep(for: shapesDelay) }
        if let shapesFailure { throw shapesFailure }
        if failingPath == path { throw Offline() }
        return shapes
    }

    var isSampleData: Bool { false }
    func events(matching query: EventQuery) async throws -> [HazardEvent] { [] }
    func snapshot(matching query: EventQuery, in viewport: MapViewport) async throws -> MapSnapshot {
        MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: Date(timeIntervalSince1970: 0))
    }
    func event(id: UUID) async throws -> HazardEvent? { nil }
    func detail(id: UUID) async throws -> EventDetail? { nil }
    func sources() async throws -> [Source] {
        guard listsViina else { return [] }
        return [Source(id: "viina", name: "VIINA", url: URL(string: "https://github.com/zhukovyuri/VIINA")!,
                       license: "ODbL 1.0", attribution: "VIINA", pollIntervalSeconds: 21_600,
                       lastSuccessAt: Date(timeIntervalSince1970: 0), stale: viinaStale)]
    }
    func countries() async throws -> [Country] { [] }
    func countrySummary(iso2: String) async throws -> CountrySummary? { nil }
    func detections(in viewport: MapViewport) async throws -> DetectionLayer { .empty }
    var supportsReplay: Bool { true }
    func replay(matching query: EventQuery, in viewport: MapViewport, at: Date) async throws -> ReplayFrame {
        ReplayFrame(snapshot: MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: at), asOf: at)
    }
    var supportsLiveChanges: Bool { false }
    func changes(after cursor: String?) -> AsyncThrowingStream<LiveUpdate, any Error> { AsyncThrowingStream { $0.finish() } }
}

private struct Offline: Error {}

@MainActor @Suite struct FrontLineModelTests {
    private func model(_ provider: FrontProvider, filters: FilterStore? = nil) -> LiveMapModel {
        LiveMapModel(provider: provider, filters: filters, debounce: .zero,
                     now: { Date(timeIntervalSince1970: 1_797_000_000) })
    }

    /// Loads the map (and with it the sources), then the front line's week and cells.
    private func load(_ model: LiveMapModel) async {
        model.reload()
        await model.settle()
        await model.frontLine.settle()
    }

    @Test func showsOnlyOnceTheServerListsViina() async {
        let provider = FrontProvider()
        provider.listsViina = false
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(!model.frontLineIsAvailable)
        #expect(!model.frontLine.isShown)
        #expect(provider.weekRequests == 0)

        provider.listsViina = true
        await load(model)
        #expect(model.frontLineIsAvailable)
        #expect(model.frontLine.isShown)
        #expect(model.frontLine.week?.days.count == 3)
        #expect(model.frontLine.places?.byID.count == 3)
        #expect(!model.frontLine.loading && !model.frontLine.failed && !model.frontLine.notYet)
        #expect(model.frontLine.slides)
    }

    @Test func theWishIsSavedEvenBeforeTheSourcesLoad() {
        let store = FilterStore(suiteName: "front-line-\(UUID().uuidString)", key: "filters")
        let first = model(FrontProvider(), filters: store)
        first.showsFrontLine = true
        // Restored as wanted before any source is known: sources load later.
        let second = model(FrontProvider(), filters: store)
        #expect(second.showsFrontLine)
        #expect(!second.frontLine.isShown)
        store.clear()
    }

    @Test func notLoadedYetSaysNoDataYet() async {
        let provider = FrontProvider()
        provider.week = nil
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.notYet && !model.frontLine.failed)
        #expect(provider.shapesRequests == 0)
    }

    @Test func anEmptyWeekSaysNoDataYetAndAsksForNoCells() async throws {
        let provider = FrontProvider()
        provider.week = try #require(FrontFixture.week(days: [], holds: [:]))
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.notYet && !model.frontLine.failed && !model.frontLine.loading)
        #expect(provider.shapesRequests == 0)
        #expect(!model.frontLine.slides)
    }

    @Test func aFailureWithNothingToShowFailsAndAFailedRefetchKeepsTheWeek() async {
        let provider = FrontProvider()
        provider.weekFailure = Offline()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.failed)

        provider.weekFailure = nil
        model.frontLine.retry()
        await model.frontLine.settle()
        #expect(!model.frontLine.failed && model.frontLine.week != nil)

        provider.weekFailure = Offline()
        model.frontLine.refresh()
        await model.frontLine.settle()
        #expect(!model.frontLine.failed)
        #expect(model.frontLine.week?.days.count == 3)
    }

    @Test func cellsThatMatchNoPlaceAreAFailureNotAnEmptyMap() async {
        let provider = FrontProvider()
        provider.shapes = FrontPlaces([FrontPlace(id: 1, name: "Elsewhere",
                                                  polygons: [[[Coordinate(latitude: 0, longitude: 0),
                                                               Coordinate(latitude: 0, longitude: 1),
                                                               Coordinate(latitude: 1, longitude: 0)]]])])
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.failed)
        #expect(!model.frontLine.slides)
    }

    @Test func failedCellsRetryWithTheWeek() async {
        let provider = FrontProvider()
        provider.shapesFailure = Offline()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.failed)
        provider.shapesFailure = nil
        model.frontLine.retry()
        await model.frontLine.settle()
        await model.frontLine.settle()
        #expect(!model.frontLine.failed && model.frontLine.places != nil)
    }

    @Test func drawsOnlyPlacesHeldContestedOrChanged() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(Set(model.frontLine.drawn.map(\.id)) == [FrontFixture.heldPlace, FrontFixture.toRussiaPlace,
                                                         FrontFixture.toUkrainePlace])
        #expect(model.frontLine.tappable == [FrontFixture.toRussiaPlace, FrontFixture.toUkrainePlace])
    }

    @Test func theNewestDayStaysNewestAndAnOlderOneIsKeptByDate() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.dayIndex == 2)
        model.frontLine.chooseDay(1)
        #expect(model.frontLine.chosenDate == "2026-12-14")
        #expect(model.frontLine.tappable.isEmpty)
        model.frontLine.chooseDay(2)
        #expect(model.frontLine.chosenDate == nil)
    }

    @Test func aDayOpensClosingTheEventAndStaysOnItsDayWhileTheSliderMoves() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        model.selectedBaseID = "Q1"
        model.frontLine.open("2026-12-15")
        #expect(model.selectedBaseID == nil)
        #expect(model.frontLine.openDay?.date == "2026-12-15")
        model.frontLine.chooseDay(0)
        #expect(model.frontLine.openDate == "2026-12-15")

        // Another selection closes it.
        model.selectedBaseID = "Q1"
        #expect(model.frontLine.openDate == nil)
    }

    @Test func aDayNotInTheWeekNeverOpens() async {
        let model = model(FrontProvider())
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-11-01")
        #expect(model.frontLine.openDate == nil)
    }

    @Test func theDetailClosesWhenItsDayLeavesTheWeek() async throws {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-13")
        let later = Array(FrontFixture.days.dropFirst())
            + [FrontDay(date: "2026-12-16", toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0)]
        var next = try #require(FrontFixture.week(days: later, holds: ["709717": "RRR"]))
        next.version = "20261217000000000000"
        provider.week = next
        model.frontLine.refresh()
        await model.frontLine.settle()
        #expect(model.frontLine.openDate == nil)
    }

    @Test func aNotLoadedAnswerClosesTheDetail() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-15")
        provider.week = nil
        model.frontLine.refresh()
        await model.frontLine.settle()
        #expect(model.frontLine.openDate == nil)
        #expect(model.frontLine.notYet)
    }

    @Test func switchingTheLayerOffClosesTheDetail() async {
        let model = model(FrontProvider())
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-15")
        model.showsFrontLine = false
        #expect(!model.frontLine.isShown)
        #expect(model.frontLine.openDate == nil)
    }

    @Test func replayHidesTheLayerAndClosesTheDetailAndLiveBringsItBack() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-15")
        model.startReplay()
        #expect(!model.frontLine.isShown)
        #expect(model.frontLine.openDate == nil)
        #expect(model.showsFrontLine)
        model.endReplay()
        #expect(model.frontLine.isShown)
        // Back within the hour: what was loaded is drawn again without asking.
        #expect(provider.weekRequests == 1)
    }

    @Test func viinaLeavingTheSourcesHidesTheLayer() async {
        let provider = FrontProvider()
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-15")
        provider.listsViina = false
        await load(model)
        #expect(!model.frontLine.isShown)
        #expect(model.frontLine.openDate == nil)
    }

    @Test func listingACircleClosesTheDetail() async {
        let model = model(FrontProvider())
        model.showsFrontLine = true
        await load(model)
        model.frontLine.open("2026-12-15")
        model.open(clustered: [])
        #expect(model.frontLine.openDate == nil)
    }

    @Test func openingADayClosesTheCircleList() async {
        let model = model(FrontProvider())
        model.showsFrontLine = true
        await load(model)
        model.open(clustered: [])
        model.frontLine.open("2026-12-15")
        #expect(model.openArea == nil)
    }

    @Test func theSourceSaysWhetherItIsStale() async {
        let provider = FrontProvider()
        provider.viinaStale = true
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        #expect(model.frontLine.stale)
    }

    @Test func theDetailListsPlacesByNameWithTheUnnamedLastAndWaitsForTheCells() async throws {
        let provider = FrontProvider()
        provider.shapesDelay = .milliseconds(300)
        let model = model(provider)
        model.showsFrontLine = true
        model.reload()
        await model.settle()
        // The week is here; the cells are not.
        for _ in 0..<50 where model.frontLine.week == nil { await Task.yield() }
        let day = try #require(model.frontLine.week?.days.last)
        #expect(model.frontLine.loading)
        #expect(model.frontLine.detailPlaces(.toRussia, on: day) == nil)

        await model.frontLine.settle()
        let both = FrontDay(date: day.date, toRussia: [FrontFixture.toUkrainePlace, FrontFixture.toRussiaPlace, 42],
                            toUkraine: [], areaToRussia: 0, areaToUkraine: 0)
        let rows = try #require(model.frontLine.detailPlaces(.toRussia, on: both))
        #expect(rows.map(\.displayName) == ["Moved", "Unnamed place", "Unnamed place"])
        // A place with a cell is framed; one without has nothing to frame.
        #expect(rows[1].box != nil && rows[2].box == nil)
    }

    // MARK: Hiding and showing mid-load, and the cells' own failures (Fable review, 2026-12-20)

    private func shown(_ provider: FrontProvider) async -> LiveMapModel {
        let model = model(provider)
        model.showsFrontLine = true
        await load(model)
        return model
    }

    private func week(version: String, shapes: String) throws -> FrontWeek {
        var week = try #require(FrontFixture.week(shapes: shapes))
        week.version = version
        return week
    }

    @Test func hidingWhileTheWeekLoadsAndShowingAgainFinishesTheLoad() async {
        let provider = FrontProvider()
        provider.weekDelay = .milliseconds(200)
        let model = model(provider)
        model.showsFrontLine = true
        model.reload()
        await model.settle()
        model.showsFrontLine = false
        model.showsFrontLine = true
        await model.frontLine.settle()
        await model.frontLine.settle()
        #expect(provider.weekRequests == 1)
        #expect(model.frontLine.week != nil && model.frontLine.places != nil)
        #expect(!model.frontLine.loading && !model.frontLine.failed)
    }

    @Test func hidingWhileTheCellsLoadAndShowingAgainDrawsThem() async {
        let provider = FrontProvider()
        provider.shapesDelay = .milliseconds(200)
        let model = model(provider)
        model.showsFrontLine = true
        model.reload()
        await model.settle()
        for _ in 0..<100 where model.frontLine.week == nil { await Task.yield() }
        model.showsFrontLine = false
        model.showsFrontLine = true
        await model.frontLine.settle()
        #expect(provider.shapesRequests == 1)
        #expect(model.frontLine.places != nil && !model.frontLine.loading)
    }

    @Test func showingAgainAfterAFailureAsksAgain() async {
        let provider = FrontProvider()
        provider.weekFailure = Offline()
        let model = await shown(provider)
        #expect(model.frontLine.failed)
        model.showsFrontLine = false
        provider.weekFailure = nil
        model.showsFrontLine = true
        await model.frontLine.settle()
        await model.frontLine.settle()
        #expect(provider.weekRequests == 2)
        #expect(!model.frontLine.failed && model.frontLine.places != nil)
    }

    @Test func theHourlyAskRetriesFailedCellsAndAPlainOneDoesNot() async {
        let provider = FrontProvider()
        provider.shapesFailure = Offline()
        let model = await shown(provider)
        #expect(model.frontLine.failed)
        provider.shapesFailure = nil
        model.frontLine.refresh()
        await model.frontLine.settle()
        #expect(provider.shapesRequests == 1)
        model.frontLine.refresh(retryingShapes: true)
        await model.frontLine.settle()
        await model.frontLine.settle()
        #expect(!model.frontLine.failed && model.frontLine.places != nil)
    }

    @Test func aNewFileThatFailsSaysSoEvenWithTheOldCellsKept() async throws {
        let provider = FrontProvider()
        let model = await shown(provider)
        let old = model.frontLine.placesPath
        let next = "/v1/front-line/shapes/new.geojson"
        provider.week = try week(version: "2", shapes: next)
        provider.failingPath = next
        model.frontLine.refresh()
        await model.frontLine.settle()
        await model.frontLine.settle()
        #expect(model.frontLine.failed)
        #expect(model.frontLine.placesPath == old)
        // The day's places without names, as on the web; never the old file's names.
        let day = try #require(model.frontLine.week?.days.first { !$0.toRussia.isEmpty })
        let rows = try #require(model.frontLine.detailPlaces(.toRussia, on: day))
        #expect(rows.map(\.id).sorted() == day.toRussia.sorted())
        #expect(rows.allSatisfy { $0.displayName == FrontLineWords.unnamedPlace && $0.frame == nil })
    }

    @Test func aRowFramesItsCellAtAVillagesScaleAtLeast() throws {
        let village = FrontDetailPlace(id: 1, name: "Village", box: GeoBox(
            minLongitude: 37, minLatitude: 48, maxLongitude: 37.02, maxLatitude: 48.02))
        let frame = try #require(village.frame)
        #expect(abs(frame.longitudeSpan - 0.1) < 0.0001)
        #expect(abs((frame.minLongitude + frame.maxLongitude) / 2 - 37.01) < 0.0001)
        #expect(abs((frame.minLatitude + frame.maxLatitude) / 2 - 48.01) < 0.0001)
        // A wide cell keeps its own size and a margin.
        let wide = FrontDetailPlace(id: 2, name: "Wide", box: GeoBox(
            minLongitude: 37, minLatitude: 48, maxLongitude: 38, maxLatitude: 49))
        #expect(abs(try #require(wide.frame).longitudeSpan - 1.4) < 0.0001)
        #expect(FrontDetailPlace(id: 3, name: "", box: nil).frame == nil)
    }

    @Test func clearingTheSelectionClosesTheDay() async throws {
        let model = await shown(FrontProvider())
        #expect(!model.hasSelection)
        let day = try #require(model.frontLine.week?.days.last)
        model.frontLine.open(day.date)
        #expect(model.hasSelection)
        model.clearSelection()
        #expect(!model.hasSelection && model.frontLine.openDate == nil)
        model.selectedEventID = UUID()
        #expect(model.hasSelection)
        model.clearSelection()
        #expect(!model.hasSelection)
    }

    @Test func whileANewFileLoadsTheDetailListsNoNames() async throws {
        let provider = FrontProvider()
        let model = await shown(provider)
        let next = "/v1/front-line/shapes/new.geojson"
        provider.week = try week(version: "2", shapes: next)
        provider.shapesDelay = .milliseconds(200)
        model.frontLine.refresh()
        // The week only: settling would wait for the cells too.
        for _ in 0..<200 where model.frontLine.week?.version != "2" { await Task.yield() }
        #expect(model.frontLine.loading)
        let day = try #require(model.frontLine.week?.days.last)
        #expect(model.frontLine.detailPlaces(.toRussia, on: day) == nil)
        // The last cells stay drawn meanwhile.
        #expect(!model.frontLine.drawn.isEmpty)
        await model.frontLine.settle()
        #expect(model.frontLine.placesPath == next && !model.frontLine.loading)
    }

    @Test func failedCellsThenNoWeekSayNoDataYet() async {
        let provider = FrontProvider()
        provider.shapesFailure = Offline()
        let model = await shown(provider)
        #expect(model.frontLine.failed)
        provider.week = nil
        model.frontLine.refresh()
        await model.frontLine.settle()
        #expect(model.frontLine.notYet && !model.frontLine.failed)
    }

    @Test func cellsForAFileTheWeekNoLongerNamesAreDropped() async throws {
        let provider = FrontProvider()
        let model = await shown(provider)
        let first = try #require(model.frontLine.placesPath)
        let next = "/v1/front-line/shapes/next.geojson"
        provider.week = try week(version: "2", shapes: next)
        provider.shapesDelay = .milliseconds(200)
        provider.delayedPath = next
        model.frontLine.refresh()
        await model.frontLine.settle()
        // A third release names the first file again before the second file arrives.
        provider.week = try week(version: "3", shapes: first)
        model.frontLine.refresh()
        await model.frontLine.settle()
        try await Task.sleep(for: .milliseconds(300))
        #expect(model.frontLine.placesPath == first)
        #expect(!model.frontLine.loading && !model.frontLine.failed)
    }

    @Test func aRestoredWishShowsOnceTheSourcesListViina() async {
        let store = FilterStore(suiteName: "front-line-\(UUID().uuidString)", key: "filters")
        defer { store.clear() }
        model(FrontProvider(), filters: store).showsFrontLine = true
        let restored = model(FrontProvider(), filters: store)
        await load(restored)
        #expect(restored.frontLine.isShown && restored.frontLine.places != nil)
    }

    @Test func anEventAnAircraftOrASiteClosesTheDetail() async {
        let model = await shown(FrontProvider())
        model.frontLine.open("2026-12-15")
        model.selectedEventID = UUID()
        #expect(model.frontLine.openDate == nil)
        model.frontLine.open("2026-12-15")
        model.selectedAircraftHex = "abc123"
        #expect(model.frontLine.openDate == nil)
        model.frontLine.open("2026-12-15")
        model.selectedHistoricID = "Q1"
        #expect(model.frontLine.openDate == nil)
    }

    @Test func aRowHeldByUkraineAllWeekDrawsNothing() async throws {
        let provider = FrontProvider()
        let quiet = FrontFixture.days.map {
            FrontDay(date: $0.date, toRussia: [], toUkraine: [], areaToRussia: 0, areaToUkraine: 0)
        }
        provider.week = try #require(FrontFixture.week(days: quiet, holds: ["709717": "RRR", "704508": "UUU"]))
        let model = await shown(provider)
        #expect(model.frontLine.drawn.map(\.id) == [FrontFixture.heldPlace])
    }
}
