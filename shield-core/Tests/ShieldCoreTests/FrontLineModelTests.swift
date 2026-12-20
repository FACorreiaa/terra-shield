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
    var weekRequests: Int { lock.withLock { _weekRequests } }
    var shapesRequests: Int { lock.withLock { _shapesRequests } }

    var supportsFrontLine: Bool { true }

    func frontLine() async throws -> FrontWeek? {
        let (week, failure) = lock.withLock { () -> (FrontWeek?, (any Error)?) in
            _weekRequests += 1
            return (_week, _weekFailure)
        }
        if let failure { throw failure }
        return week
    }

    func frontLineShapes(at path: String) async throws -> FrontPlaces {
        lock.withLock { _shapesRequests += 1 }
        if let shapesDelay { try await Task.sleep(for: shapesDelay) }
        if let shapesFailure { throw shapesFailure }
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
}
