import Foundation
import Observation
import Testing
@testable import ShieldCore

private let now = Date(timeIntervalSince1970: 1_796_308_640) // 2026-12-03T14:37:20Z

private func utc(_ text: String) -> Date { try! Date(text, strategy: .iso8601) }

enum ReplayFixture {
    /// The first sample event (the one the live map has at any zoom), as it was: milder, with its old title.
    static func then() -> HazardEvent {
        var event = SampleData.events(now: .init(timeIntervalSince1970: 0))[0]
        event.severity = .minor
        event.sourceSeverity = "Then"
        event.title = "Title then"
        return event
    }
}

/// The frame grid, the web's cases (`replay.test.ts`).
@Suite struct ReplayGridTests {
    let start = ReplayPosition.start(now: now)

    @Test func opensOnSevenDaysAtTheNewestWholeHour() {
        #expect(start.range.label == "7 d")
        #expect(start.at == utc("2026-12-03T14:00:00Z"))
        #expect(start.moved(to: 0).at == utc("2026-11-26T14:00:00Z"))
        #expect(start.isNewest && start.moved(to: 0).isOldest)
    }

    @Test func keepsItsTimeAcrossRanges() {
        let yesterday = start.moved(to: 168 - 20)
        #expect(yesterday.at == utc("2026-12-02T18:00:00Z"))
        let day = yesterday.with(.day, now: now)
        #expect(day.at == yesterday.at)
        #expect(day.with(.quarter, now: now).at == yesterday.at)
        // Further back than a shorter range goes: its oldest frame.
        #expect(start.moved(to: 0).with(.day, now: now).position == 0)
    }

    @Test func neverAsksPastNinetyDaysEvenOpenForHours() {
        let oldest = start.with(.quarter, now: now).moved(to: 0).at
        #expect(now.addingTimeInterval(6 * 3600).timeIntervalSince(oldest) < 90 * 86_400)
    }

    @Test func positionsStayInTheRange() {
        let day = start.with(.day, now: now)
        #expect([-1, 145, 3].map { day.moved(to: $0).position } == [0, 144, 3])
    }

    @Test func theGridMovesToEndNowKeepingTheTime() {
        let held = start.moved(to: 160)
        #expect(held.current(now: now) == held)
        let later = held.current(now: now.addingTimeInterval(5 * 3600))
        #expect(later.at == held.at && later.position == 155)
        #expect(later.moved(to: 168).at == utc("2026-12-03T19:00:00Z"))
    }
}

@Suite struct ReplayWordsTests {
    let asOf = utc("2026-12-01T14:00:00Z")

    @Test func theStatusIsDatedByTheMapAndNeverLive() {
        #expect(ReplayWords.status(asOf: asOf, phase: .loading) == "Replay · 1 Dec, 14:00 UTC")
        #expect(ReplayWords.status(asOf: nil, phase: .loading) == "Loading replay…")
        #expect(ReplayWords.status(asOf: nil, phase: .failed(.unreachable("x"))) == "Replay · no data yet")
        #expect(ReplayWords.status(asOf: nil, phase: .failed(.offline)) == "Offline")
        #expect(ReplayWords.status(asOf: asOf, phase: .failed(.offline)) == "Offline · 1 Dec, 14:00 UTC")
        #expect(ReplayWords.empty(at: asOf) == "No active events in this view from covered sources at 1 Dec, 14:00 UTC.")
    }

    @Test func onlyTypeSeverityAndKindCount() {
        var live = EventQuery(minimumSeverity: .severe, includeResolved: true, window: 3600, country: "CL")
        #expect(live.activeFilters == [.severity, .window, .status])
        #expect(live.inReplay.activeFilters == [.severity] && live.inReplay.country == "CL")
        live.kinds = [.warning]
        let reset = live.resetInReplay
        #expect(reset.activeFilters == [.window, .status] && reset.window == 3600 && reset.country == "CL")
    }
}

@MainActor @Suite struct ReplayModelTests {
    private func model(_ p: ScriptedProvider, filters: FilterStore? = nil, zoom: Int = 7) async -> LiveMapModel {
        let m = LiveMapModel(provider: p, filters: filters, debounce: .zero, now: { now })
        m.viewportDidChange(MapViewport(box: .world, zoom: zoom))
        await m.settle()
        return m
    }

    @Test func showsTheFrameAndComesBackToLive() async {
        let p = ScriptedProvider()
        let m = await model(p)
        let live = m.snapshot
        #expect(!m.isReplaying && live?.events.count == 7)

        m.startReplay()
        // Nothing live on a map that says replay, and the status never reads live meanwhile.
        #expect(m.isReplaying && m.snapshot == nil && m.phase == .loading && m.replayStatus == "Loading replay…")
        await m.settle()
        #expect(p.replayRequests.map(\.at) == [utc("2026-12-03T14:00:00Z")])
        #expect(m.snapshot?.events.map(\.title) == ["Title then"])
        #expect(m.replayStatus == "Replay · 3 Dec, 14:00 UTC" && !m.replayIsCatchingUp)

        let liveLoads = p.requests.count
        m.endReplay()
        #expect(!m.isReplaying && m.snapshot == live && m.replayFrame == nil)
        await m.settle()
        #expect(p.requests.count == liveLoads + 1)
    }

    @Test func theLiveStreamNeverTouchesAFrame() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.apply(.ready)
        await m.settle()
        m.startReplay()
        await m.settle()
        let frame = m.snapshot, asked = p.replayRequests.count

        var arrival = SampleData.events(now: now)[0]
        arrival.id = UUID()
        arrival.severity = .extreme
        arrival.updatedAt = now
        m.apply(.created(arrival))
        m.apply(.removed(ReplayFixture.then().id))
        m.apply(.ready)
        m.apply(.reset)
        await m.settle()
        #expect(m.snapshot == frame && m.toast == nil && m.arrivals.isEmpty)
        #expect(p.replayRequests.count == asked)
    }

    @Test func aFrameArrivingAfterLeavingIsDropped() async {
        let p = ScriptedProvider()
        p.replayDelays[utc("2026-12-03T14:00:00Z")] = .milliseconds(80)
        let m = await model(p)
        m.startReplay()
        try? await Task.sleep(for: .milliseconds(20)) // in flight
        m.endReplay()
        await m.settle()
        try? await Task.sleep(for: .milliseconds(120))
        #expect(m.replayFrame == nil && m.snapshot?.events.count == 7)
    }

    @Test func aScrubMovesTheBarAtOnceAndAsksOnlyForWhereItRests() async {
        let p = ScriptedProvider()
        let m = LiveMapModel(provider: p, debounce: .milliseconds(50), now: { now })
        m.viewportDidChange(MapViewport(box: .world, zoom: 7))
        await m.settle()
        m.startReplay()
        await m.settle()
        for position in [160, 150, 140] { m.moveReplay(to: position) }
        #expect(m.replay?.position == 140 && m.replayIsCatchingUp)
        // Dated by the map, not the bar.
        #expect(m.replayStatus == "Replay · 3 Dec, 14:00 UTC")
        await m.settle()
        #expect(p.replayRequests.map(\.at) == [utc("2026-12-03T14:00:00Z"), utc("2026-12-02T10:00:00Z")])
        #expect(m.replayStatus == "Replay · 2 Dec, 10:00 UTC" && !m.replayIsCatchingUp)
    }

    @Test func aFailedFrameLeavesTheLastOneUpWithItsTime() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.startReplay()
        await m.settle()
        p.replayFailure = ReplayRefusal.tooOld
        m.moveReplay(to: 0)
        await m.settle()
        #expect(m.phase == .failed(.unreachable("Replay goes back 90 days.")))
        #expect(m.snapshot?.events.count == 1 && m.replayStatus == "Replay · 3 Dec, 14:00 UTC")
        // The live map's own state was never the one that failed.
        m.endReplay()
        #expect(m.phase == .loaded)
    }

    @Test func layersHideComeBackAndAreNeverSavedAsOff() async {
        let store = FilterStore(suiteName: "replay-tests", key: "f")
        store.clear()
        defer { store.clear() }
        let p = ScriptedProvider()
        let m = await model(p, filters: store)
        m.showsConflicts = true
        m.showsAsh = true
        m.showsDetections = true
        m.showsFlights = true
        m.showsBases = true
        await m.settle()

        m.startReplay()
        #expect(!m.showsConflicts && !m.showsAsh && !m.showsDetections && !m.showsFlights)
        #expect(m.conflicts == nil && m.ash == nil && m.flights == nil && m.showsBases)
        // A filter changed in replay saves; the layers are saved as the live map has them.
        m.query.minimumSeverity = .severe
        await m.settle()
        let saved = store.load()
        #expect(saved.showsConflicts && saved.showsAsh && saved.showsDetections && saved.query.minimumSeverity == .severe)

        m.endReplay()
        await m.settle()
        #expect(m.showsConflicts && m.showsAsh && m.showsDetections && m.showsFlights)
        #expect(m.conflicts != nil && m.ash != nil)
    }

    @Test func theSelectedEventsPageIsTodays() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.startReplay()
        await m.settle()
        let then = ReplayFixture.then()
        m.select(then)
        await m.settleArea()
        #expect(m.selectedEvent?.title != "Title then")
        #expect(m.replayedSelection == ReplayedEvent(asOf: utc("2026-12-03T14:00:00Z"), event: then, pageIsThen: false))

        // Not in the frame: the page is today's, and the note says only that.
        p.replayEvents = []
        m.reload()
        await m.settle()
        #expect(m.replayedSelection?.event == nil && m.selectedEvent != nil)
        m.endReplay()
        #expect(m.replayedSelection == nil)
    }

    @Test func thePageSaysSoWhenOnlyTheFramesCopyIsLeft() async {
        let p = ScriptedProvider()
        p.areaFailure = URLError(.timedOut)
        let m = await model(p, zoom: 0) // the live map lists nothing
        m.startReplay()
        await m.settle()
        m.select(ReplayFixture.then())
        await m.settleArea()
        #expect(m.selectedEvent?.title == "Title then" && m.replayedSelection?.pageIsThen == true)
    }

    @Test func pausedItShowsLiveAndPicksUpTheSameTime() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.startReplay()
        m.moveReplay(to: 100)
        await m.settle()
        let at = m.replay?.at

        m.pauseReplay()
        #expect(!m.isReplaying)
        await m.settle()
        #expect(m.snapshot?.events.count == 7)
        m.resumeReplay()
        await m.settle()
        #expect(m.isReplaying && m.replay?.at == at && m.replayFrame?.asOf == at)

        // Ended while paused, it doesn't come back.
        m.pauseReplay()
        m.endReplay()
        m.resumeReplay()
        #expect(!m.isReplaying)
    }

    /// The clock button closes an open country and starts; the view then says the country closed. In
    /// either order it is one replay, at the time it had.
    @Test(arguments: [true, false]) func startedWhilePausedItIsOneReplay(startsFirst: Bool) async {
        let m = await model(ScriptedProvider())
        m.startReplay()
        m.moveReplay(to: 100)
        await m.settle()
        let at = m.replay?.at
        m.pauseReplay()
        await m.settle()
        if startsFirst { m.startReplay(); m.resumeReplay() } else { m.resumeReplay(); m.startReplay() }
        await m.settle()
        #expect(m.isReplaying && m.replay?.at == at && m.replayFrame?.asOf == at)
        m.endReplay()
        m.resumeReplay()
        await m.settle()
        #expect(!m.isReplaying && m.snapshot?.events.count == 7)
    }

    /// Ask, opened from a country's page, ends a paused replay and closes the country. In either
    /// order the map is live.
    @Test(arguments: [true, false]) func endedWhilePausedItStaysLive(endsFirst: Bool) async {
        let m = await model(ScriptedProvider())
        m.startReplay()
        await m.settle()
        m.pauseReplay()
        if endsFirst { m.endReplay(); m.resumeReplay() } else { m.resumeReplay(); m.endReplay() }
        await m.settle()
        #expect(!m.isReplaying && m.replayFrame == nil && m.snapshot?.events.count == 7)
        // The next one starts afresh.
        m.startReplay()
        #expect(m.replay?.isNewest == true)
    }

    @Test func layersSurviveEveryWayInAndOut() async {
        let store = FilterStore(suiteName: "replay-sequences", key: "f")
        store.clear()
        defer { store.clear() }
        let m = await model(ScriptedProvider(), filters: store)
        m.showsConflicts = true
        m.showsFlights = true
        m.startReplay()
        m.startReplay() // again, with the layers already hidden
        m.pauseReplay()
        #expect(m.showsConflicts && m.showsFlights)
        // Switched beside the country: that is how they are now.
        m.showsConflicts = false
        m.showsAsh = true
        m.resumeReplay()
        #expect(!m.showsAsh && !m.showsFlights)
        m.query.minimumSeverity = .severe // saves
        m.pauseReplay()
        m.endReplay()
        m.resumeReplay()
        await m.settle()
        #expect(!m.showsConflicts && m.showsAsh && m.showsFlights && !m.showsDetections)
        let saved = store.load()
        #expect(!saved.showsConflicts && saved.showsAsh && !saved.showsDetections)
    }

    /// Refresh, by its button or ⌘R.
    @Test func refreshAsksForTheSameMinute() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.startReplay()
        m.moveReplay(to: 100)
        await m.settle()
        let frame = m.snapshot, asked = p.replayRequests.count
        m.reload()
        await m.settle()
        #expect(p.replayRequests.count == asked + 1 && p.replayRequests.last?.at == m.replay?.at)
        #expect(m.snapshot == frame && m.isReplaying)
    }

    @Test func aFastClockFollowsTheServersOnce() async {
        let p = ScriptedProvider()
        // The device says 14:37, the server 12:10.
        let server = utc("2026-12-03T12:10:00Z")
        p.liveGeneratedAt = server
        p.replayServerNow = server
        let m = await model(p)
        m.startReplay()
        await m.settle()
        await m.settle()
        #expect(p.replayRequests.map(\.at) == [utc("2026-12-03T14:00:00Z"), utc("2026-12-03T12:00:00Z")])
        #expect(m.replayStatus == "Replay · 3 Dec, 12:00 UTC" && m.replayNow == server)
        #expect(m.replay?.isNewest == true)

        // Refused again with nothing new to learn: it says so instead of asking forever.
        p.replayFailure = ReplayRefusal.future
        m.reload()
        await m.settle()
        #expect(m.phase == .failed(.unreachable("Something went wrong loading this time.")))
        #expect(p.replayRequests.count == 3)
    }

    @Test func aSlowClockMeasuresFromTheServers() async {
        let p = ScriptedProvider()
        let server = utc("2026-12-03T16:40:00Z") // the device says 14:37
        p.liveGeneratedAt = server
        let m = await model(p)
        m.startReplay()
        #expect(m.replayNow == server && m.replay?.at == utc("2026-12-03T16:00:00Z"))
        // An older answer (a cached one) says nothing about the clock.
        m.endReplay()
        p.liveGeneratedAt = utc("2026-12-03T13:00:00Z")
        m.reload()
        await m.settle()
        m.startReplay()
        #expect(m.replayNow == server)
    }

    @Test func aFastClockWithNoLiveAnswerYetAsksForTheTime() async {
        let p = ScriptedProvider()
        p.failure = URLError(.badServerResponse)
        let server = utc("2026-12-03T12:10:00Z")
        p.liveGeneratedAt = server
        p.replayServerNow = server
        let m = await model(p)
        m.startReplay()
        await m.settle()
        // Still no answer to tell the time by: it says so.
        #expect(m.phase == .failed(.unreachable("Something went wrong loading this time.")))
        p.failure = nil
        await m.keepReplayCurrent()
        await m.settle()
        await m.settle()
        #expect(m.replayStatus == "Replay · 3 Dec, 12:00 UTC" && m.replayNow == server)
    }

    /// A device a few seconds fast asks for a minute that hasn't come, and gets the server's own.
    @Test func theServersOwnMinuteIsAnAnswer() async {
        let p = ScriptedProvider()
        p.replayAnswersAsOf = utc("2026-12-03T13:59:00Z")
        let m = await model(p)
        m.startReplay()
        #expect(m.replayIsCatchingUp)
        await m.settle()
        #expect(!m.replayIsCatchingUp && m.replayStatus == "Replay · 3 Dec, 13:59 UTC")
    }

    /// The map and the lists read these; a step alone must not draw them again.
    @Test func aStepOfTheBarLeavesTheMapAloneUntilItsFrame() async {
        let m = await model(ScriptedProvider())
        m.startReplay()
        await m.settle()
        nonisolated(unsafe) var fired = 0
        withObservationTracking {
            _ = (m.isReplaying, m.snapshot, m.phase, m.shownQuery, m.staleSources)
        } onChange: { fired += 1 }
        m.moveReplay(to: 100)
        #expect(fired == 0)
        await m.settle()
        #expect(fired == 1)
    }

    /// The stream stayed up, but what it said went by: the map is as old as its last load.
    @Test func backWithAFailedReloadItDoesNotClaimToBeCurrent() async {
        let p = ScriptedProvider()
        let m = await model(p)
        m.apply(.ready)
        await m.settle()
        #expect(m.isLive)
        m.startReplay()
        await m.settle()
        p.failure = URLError(.badServerResponse)
        m.endReplay()
        await m.settle()
        #expect(!m.isLive && m.lastUpdate == m.lastSuccess)
        p.failure = nil
        m.reload()
        await m.settle()
        #expect(m.isLive)
    }

    @Test func aFramesCopyNeverPassesForTodays() async {
        let p = ScriptedProvider()
        p.areaFailure = URLError(.timedOut)
        let m = await model(p, zoom: 0) // the live map lists nothing
        m.startReplay()
        await m.settle()
        m.select(ReplayFixture.then())
        await m.settleArea()
        m.endReplay()
        await m.settle()
        #expect(m.selectedEvent == nil)
    }

    @Test func sourcesKeepUpWhileReplaying() async {
        let p = ScriptedProvider()
        p.sourcesFailure = URLError(.timedOut)
        let m = await model(p)
        m.startReplay()
        await m.settle()
        #expect(m.sources.isEmpty)
        p.sourcesFailure = nil
        await m.keepReplayCurrent()
        #expect(!m.sources.isEmpty)
    }

    /// Production has a record only from 13 Dec: an empty frame before it means nothing.
    @Test func beforeTheRecordItClaimsNothing() async {
        let p = ScriptedProvider()
        let since = utc("2026-12-03T10:25:00Z")
        p.replayRecordedSince = since
        p.replayEvents = []
        let m = await model(p)
        m.startReplay()
        await m.settle()
        #expect(!m.replayIsBeforeRecord && !m.replayBarIsBeforeRecord && m.countedSnapshot != nil)

        m.moveReplay(to: 100) // 2 Dec
        #expect(m.replayBarIsBeforeRecord) // the bar says so before the frame comes
        await m.settle()
        #expect(m.replayIsBeforeRecord && m.countedSnapshot == nil && m.recordedSince == since)
        #expect(ReplayWords.noRecord(at: m.replay!.at, since: since)
                == "Aegis Terra has no record of 30 Nov, 18:00 UTC. It began recording on 3 Dec, 10:25 UTC.")
        #expect(ReplayWords.noRecordBefore(since) == "No record before 3 Dec, 10:25 UTC.")

        // Once the record covers the 90 days the server leaves the field out.
        p.replayRecordedSince = nil
        m.reload()
        await m.settle()
        #expect(!m.replayIsBeforeRecord && !m.replayBarIsBeforeRecord && m.recordedSince == nil)
        m.endReplay()
        #expect(!m.replayIsBeforeRecord && m.countedSnapshot != nil)
    }

    /// The server rounds `recordedSince` up and the frame's minute down, so the first recorded
    /// minute is a frame of the record, and only an earlier one is before it.
    @Test func theFirstRecordedMinuteIsInTheRecord() {
        let since = utc("2026-12-03T10:25:00Z")
        let empty = MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: since)
        #expect(!ReplayFrame(snapshot: empty, asOf: since, recordedSince: since).isBeforeRecord)
        #expect(ReplayFrame(snapshot: empty, asOf: since.addingTimeInterval(-60), recordedSince: since).isBeforeRecord)
        #expect(!ReplayFrame(snapshot: empty, asOf: since.addingTimeInterval(-60), recordedSince: nil).isBeforeRecord)
    }

    @Test func anEmptyLayerSaysWhetherItsSourceIsNeverReadStaleOrCurrent() async {
        let p = ScriptedProvider()
        let base = SampleData.sources(now: now)[0]
        func source(_ id: String, lastSuccess: Date?, stale: Bool?) -> Source {
            var s = base
            s.id = id
            s.lastSuccessAt = lastSuccess
            s.stale = stale
            return s
        }
        let longAgo = now.addingTimeInterval(-base.pollInterval * 4)
        p.extraSources = [
            // Never read wins over the server's stale.
            source(LayerSource.conflicts, lastSuccess: nil, stale: true),
            source(LayerSource.ash, lastSuccess: now, stale: false),
            source(LayerSource.historic, lastSuccess: now, stale: true),
            // No verdict from the server: three poll intervals without a success.
            source(LayerSource.bases, lastSuccess: longAgo, stale: nil),
        ]
        let m = await model(p)
        await m.refreshSources()
        #expect(m.emptiness(LayerSource.conflicts, now: now) == .noDataYet)
        #expect(m.emptiness(LayerSource.ash, now: now) == .noneInView)
        #expect(m.emptiness(LayerSource.historic, now: now) == .noCurrentData)
        #expect(m.emptiness(LayerSource.bases, now: now) == .noCurrentData)
        // Unknown until the sources say: no claim either way.
        #expect(m.emptiness("not-a-source", now: now) == .noneInView)
    }

    /// The words agreed with the web (VIEWS.md), in its case and order.
    @Test func theConflictKeySaysWhyItIsEmpty() {
        #expect(ConflictLayer.headline(count: 0, truncated: false, failed: false, empty: .noDataYet)
                == "Armed conflicts · no data yet")
        #expect(ConflictLayer.headline(count: 0, truncated: false, failed: false, empty: .noCurrentData)
                == "Armed conflicts · no current data")
        #expect(ConflictLayer.headline(count: 0, truncated: false, failed: false)
                == "Armed conflicts, past 90 days · none in this view")
        #expect(ConflictLayer.headline(count: 3, truncated: true, failed: false, empty: .noCurrentData)
                == "Armed conflicts, past 90 days · 3 in this view · zoom in for all")
        #expect(LayerEmptiness.noCurrentData.sentence == "No current data")
        #expect(LayerEmptiness.noDataYet.sentence == "No data yet")
        #expect(LayerEmptiness.noneInView.sentence == "None in this view")
    }

    @Test func nothingFadesForASourceThatIsQuietToday() async {
        let p = ScriptedProvider()
        let m = await model(p)
        await m.refreshSources()
        var event = ReplayFixture.then()
        event.source = "eonet" // stale in the sample sources
        #expect(m.isStale(event) && !m.staleSources.isEmpty)
        m.startReplay()
        #expect(!m.isStale(event) && m.staleSources.isEmpty && m.isStaleToday(event))
    }

    @Test func resetPutsBackOnlyWhatReplayApplies() async {
        let m = await model(ScriptedProvider())
        m.query.includeResolved = true
        m.query.minimumSeverity = .severe
        m.startReplay()
        #expect(m.shownQuery.activeFilters == [.severity])
        m.resetFilters()
        #expect(m.query.activeFilters == [.status])
        m.endReplay()
        m.resetFilters()
        #expect(m.query.isDefault)
    }

    @Test func notOfferedWithoutAServerThatHasIt() async {
        let p = ScriptedProvider()
        p.offersReplay = false
        let m = await model(p)
        m.startReplay()
        #expect(!m.isReplaying)
    }
}
