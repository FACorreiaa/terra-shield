import Foundation
import Testing
@testable import ShieldCore

/// Plays one scripted stream per turn, in order, and records what the model asked for.
private final class ScriptedAsk: AskService, @unchecked Sendable {
    enum Step: Sendable {
        case event(AskEvent)
        /// Waits until the turn is cancelled.
        case hang
        case fail(any Error)
    }

    // @unchecked: test-only; `lock` guards everything below it.
    private let lock = NSLock()
    private var scripts: [[Step]]
    private var _requests: [AskRequest] = []
    private var _log: [String] = []
    /// The turns whose whole script went out, by their place in `_requests`.
    private var delivered: Set<Int> = []
    var availabilityResult: AskAvailability = .on(info)
    /// Yields a script's events as the stream is made, so they are all buffered before the model reads.
    var buffered = false

    init(_ scripts: [[Step]] = []) {
        self.scripts = scripts
    }

    var requests: [AskRequest] { lock.withLock { _requests } }
    var log: [String] { lock.withLock { _log } }

    func play(_ script: [Step]) {
        lock.withLock { scripts.append(script) }
    }

    func availability() async throws -> AskAvailability { availabilityResult }

    func ask(_ request: AskRequest) -> AsyncThrowingStream<AskEvent, any Error> {
        let (turn, script) = lock.withLock {
            _requests.append(request)
            _log.append("ask")
            return (_requests.count, scripts.isEmpty ? [] : scripts.removeFirst())
        }
        if buffered {
            return AsyncThrowingStream { c in
                for case .event(let e) in script { c.yield(e) }
                c.finish()
            }
        }
        return AsyncThrowingStream { c in
            let task = Task {
                for (index, step) in script.enumerated() {
                    switch step {
                    case .event(let e):
                        // Before the last event goes out: the model may stop reading on it, ahead of
                        // `finish()`, and that is a turn that ended, not one that was cancelled.
                        if index == script.count - 1 { self.lock.withLock { _ = self.delivered.insert(turn) } }
                        c.yield(e)
                    case .fail(let error):
                        c.finish(throwing: error)
                        return
                    case .hang:
                        try? await Task.sleep(for: .seconds(3600))
                        c.finish()
                        return
                    }
                }
                c.finish()
            }
            c.onTermination = { termination in
                // Called as the model stops reading, before its turn ends.
                if case .cancelled = termination {
                    self.lock.withLock { if !self.delivered.contains(turn) { self._log.append("cancelled") } }
                }
                task.cancel()
            }
        }
    }

    /// Thrown by `clear`: a 409 while the server winds the turn down, a 404 once it expired, offline.
    var clearError: (any Error)?
    /// `clear` waits until cancelled, like a server that doesn't answer.
    var clearHangs = false

    func clear(conversation id: String) async throws {
        lock.withLock { _log.append("clear \(id)") }
        if clearHangs { try? await Task.sleep(for: .seconds(3600)) }
        if let clearError { throw clearError }
    }
}

private let info = AskInfo(
    providers: [AskProvider(id: "anthropic", model: "m", label: "Claude"), AskProvider(id: "gemini", model: "g", label: "Gemini")],
    defaultProvider: "anthropic", messageLimit: 20, disclaimer: "Ask explains official sources."
)

private let context = AskContext(
    bbox: [-10, 38, -8, 40], zoom: 7,
    filters: .init(types: ["earthquake"], minimumSeverity: "minor", kinds: ["observed"], window: "24h", includeResolved: false),
    layers: .init(detections: false, conflicts: false, flights: false, bases: false, historic: false),
    selection: .init(eventId: nil, aircraftHex: nil), page: .init(country: nil, region: nil)
)

@MainActor
private func ready(_ service: ScriptedAsk, performed: @escaping @MainActor (AskAction) -> Void = { _ in }) async -> AskModel {
    let m = AskModel(service: service, capabilities: AskCapability.allCases, permission: freshPermission(), perform: performed)
    await m.refresh()
    m.agree(to: info.providers)
    return m
}

/// A permission nobody has given yet, in its own defaults.
private func freshPermission() -> AskPermission {
    AskPermission(suiteName: "ask-tests-\(UUID().uuidString)")
}

/// Lets the turn's task run until the model has nothing running.
@MainActor
private func settle(_ m: AskModel) async {
    let deadline = ContinuousClock.now + .seconds(5)
    while m.isRunning, ContinuousClock.now < deadline { try? await Task.sleep(for: .milliseconds(1)) }
}

private func conversation(_ id: String, _ provider: String = "anthropic") -> ScriptedAsk.Step {
    .event(.conversation(id: id, provider: provider, model: "m"))
}

private let lisbon = GeoBox(minLongitude: -9.6, minLatitude: 38.6, maxLongitude: -9, maxLatitude: 39)

/// The permission asked before a question goes to another company's AI model (guideline 5.1.2(i)).
@MainActor @Suite struct AskPermissionTests {
    private static let claude = AskProvider(id: "anthropic", model: "m", label: "Claude")
    private static let gemini = AskProvider(id: "gemini", model: "g", label: "Gemini")

    private static func on(_ providers: [AskProvider]) -> AskAvailability {
        .on(AskInfo(providers: providers, defaultProvider: "anthropic", messageLimit: 20, disclaimer: ""))
    }

    private func model(_ s: ScriptedAsk, _ permission: AskPermission) async -> AskModel {
        let m = AskModel(service: s, capabilities: [], permission: permission) { _ in }
        await m.refresh()
        return m
    }

    @Test func nothingIsSentUntilTheReaderAgrees() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.done(citations: [], provider: "anthropic"))]])
        s.availabilityResult = Self.on([Self.claude])
        let m = await model(s, freshPermission())
        #expect(m.needsPermission)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(s.requests.isEmpty)
        #expect(m.turns.isEmpty)

        m.agree(to: [Self.claude])
        #expect(!m.needsPermission)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(s.requests.map(\.message) == ["volcanoes?"])
    }

    @Test func theYesIsKeptForTheNextLaunch() async {
        let s = ScriptedAsk()
        s.availabilityResult = Self.on([Self.claude])
        let permission = freshPermission()
        await model(s, permission).agree(to: [Self.claude])
        #expect(await !model(s, permission).needsPermission)
    }

    /// Any provider that is on can answer after a failover, so a new one is asked about, and an
    /// earlier yes never covers it.
    @Test func aProviderSwitchedOnLaterIsAskedAbout() async {
        let s = ScriptedAsk()
        s.availabilityResult = Self.on([Self.claude])
        let m = await model(s, freshPermission())
        m.agree(to: [Self.claude])
        s.availabilityResult = Self.on([Self.claude, Self.gemini])
        await m.refresh()
        #expect(m.needsPermission)
        m.send("volcanoes?", context: context)
        #expect(s.requests.isEmpty)
        m.agree(to: [Self.claude, Self.gemini])
        #expect(!m.needsPermission)
        // One switched off again changes nothing.
        s.availabilityResult = Self.on([Self.claude])
        await m.refresh()
        #expect(!m.needsPermission)
    }

    @Test func theNoticeNamesEveryCompany() {
        let openai = AskProvider(id: "openai", model: "o", label: "GPT")
        let later = AskProvider(id: "later", model: "l", label: "Later AI")
        #expect(AskPermission.notice(for: [Self.claude])
            == "Ask sends your question and what the map shows to our server and to Anthropic, whose AI model writes the answer. Don’t include personal details.")
        #expect(AskPermission.notice(for: [Self.claude, Self.gemini, openai]).contains("to Anthropic, Google or OpenAI, whose"))
        #expect(AskPermission.notice(for: [Self.claude, later]).contains("to Anthropic or Later AI, whose"))
    }
}

@MainActor @Suite struct AskModelTests {
    /// The server asks the model again after an empty reply and withdraws the text so far, with no
    /// failover notice (#117): the turn shows only what follows.
    @Test func aResetWithoutANoticeStartsTheTextAgain() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.text("Let me ")), .event(.text("check.")), .event(.reset),
                              .event(.text("Kilauea is ")), .event(.text("erupting.")), .event(.done(citations: [], provider: "anthropic"))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.answer == "Kilauea is erupting.")
        #expect(m.turns.last?.answeredBy == nil)
        #expect(m.turns.last?.outcome == .answered)
    }

    /// A failover mid-answer: the new provider's answer replaces the partial one, and says who wrote it.
    @Test func aFailoverReplacesThePartialAnswerAndTheConversation() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.text("Half an")), .event(.reset), .event(.failover(provider: "gemini")),
                              conversation("c2", "gemini"), .event(.text("Whole answer.")),
                              .event(.done(citations: [], provider: "gemini"))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.answer == "Whole answer.")
        #expect(m.turns.last?.answeredBy == "gemini")
        #expect(m.conversationID == "c2")
        #expect(m.conversationProvider == "gemini")
    }

    /// "Zoom to Lisbon" comes back as an action and `done`: answered, with nothing to read.
    @Test func aTurnThatOnlyMovesTheMapIsAnswered() async {
        final class Performed { var actions: [AskAction] = [] }
        let performed = Performed()
        let s = ScriptedAsk([[conversation("c1"), .event(.tool(name: "map_fit", running: true)), .event(.action(.fit(lisbon))),
                              .event(.tool(name: "map_fit", running: false)), .event(.done(citations: [], provider: "anthropic"))]])
        let m = await ready(s) { performed.actions.append($0) }
        m.send("zoom to Lisbon", context: context)
        await settle(m)
        #expect(performed.actions == [.fit(lisbon)])
        #expect(m.turns.last?.outcome == .answered)
        #expect(m.turns.last?.answer == "")
        #expect(m.turns.last?.actions == [.fit(lisbon)])
        #expect(m.turns.last?.lookingUp == nil)
    }

    @Test func aStreamThatClosesEarlyIsInterruptedNotAnswered() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.text("Half"))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.outcome == .interrupted)
        #expect(m.turns.last?.answer == "Half")
    }

    @Test func stopIsNotAFailure() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.text("Half")), .hang]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        for _ in 0..<1000 where m.turns.last?.answer != "Half" { await Task.yield() }
        #expect(m.isRunning)
        m.stop()
        await settle(m)
        #expect(m.turns.last?.outcome == .stopped)
        #expect(m.turns.last?.answer == "Half")
    }

    @Test func theServersErrorEndsTheTurnWithItsWords() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.failed(code: "unavailable", message: "Ask is unavailable right now."))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.outcome == .failed("Ask is unavailable right now."))
    }

    /// Refused before it started: the turn says why, and a server that turned Ask off hides it.
    @Test func aRefusalIsToldAndOffHidesAsk() async {
        let limit = AskRefusal(reason: .turnLimit, retryAfter: 600)
        let s = ScriptedAsk([[.fail(limit)], [.fail(AskRefusal(reason: .off))]])
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        #expect(m.turns.last?.outcome == .refused(limit))
        #expect(m.info != nil)
        m.send("two", context: context)
        await settle(m)
        #expect(m.status == .off)
        #expect(!m.canSend("three"))
    }

    @Test func anUnreachableServerIsNotAStop() async {
        let s = ScriptedAsk([[.fail(URLError(.notConnectedToInternet))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.outcome == .unreachable(.offline))
    }

    /// The first turn names the chosen provider; later turns name the conversation instead.
    @Test func aConversationKeepsItsProvider() async {
        let done = ScriptedAsk.Step.event(.done(citations: [], provider: "gemini"))
        let s = ScriptedAsk([[conversation("c1", "gemini"), done], [conversation("c1", "gemini"), done]])
        let m = await ready(s)
        await m.choose(provider: "gemini")
        m.send("one", context: context)
        await settle(m)
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.map(\.provider) == ["gemini", nil])
        #expect(s.requests.map(\.conversationID) == [nil, "c1"])
        #expect(m.providerInUse == "gemini")
    }

    /// The server saves a turn only when it completes. A stopped first turn saved nothing, so the
    /// next question starts the conversation again, with the chosen provider.
    @Test func aStoppedFirstTurnLeavesNoConversation() async {
        let s = ScriptedAsk([[conversation("c1", "gemini"), .event(.text("Half")), .hang],
                             [conversation("c2", "gemini"), .event(.done(citations: [], provider: "gemini"))]])
        let m = await ready(s)
        await m.choose(provider: "gemini")
        m.send("one", context: context)
        for _ in 0..<1000 where m.turns.last?.answer != "Half" { await Task.yield() }
        m.stop()
        await settle(m)
        #expect(m.conversationID == nil)
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.last?.conversationID == nil)
        #expect(s.requests.last?.provider == "gemini")
        #expect(m.conversationID == "c2")
    }

    /// A failover announces a new conversation, saved only if the turn completes. When it fails, the
    /// next question continues the last saved one.
    @Test func aFailedFailoverKeepsTheSavedConversation() async {
        let done = ScriptedAsk.Step.event(.done(citations: [], provider: "anthropic"))
        let s = ScriptedAsk([[conversation("c1"), done],
                             [conversation("c1"), .event(.reset), .event(.failover(provider: "gemini")), conversation("c2", "gemini"),
                              .event(.failed(code: "unavailable", message: "Try again."))],
                             [conversation("c1"), done]])
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        m.send("two", context: context)
        await settle(m)
        #expect(m.conversationID == "c1")
        #expect(m.conversationProvider == "anthropic")
        m.send("three", context: context)
        await settle(m)
        #expect(s.requests.map(\.conversationID) == [nil, "c1", "c1"])
    }

    /// Choosing another provider while the first turn is still running, before it announced its
    /// conversation, stops it and starts over: the next question goes to the new provider.
    @Test func choosingDuringTheFirstTurnStartsOver() async {
        let s = ScriptedAsk([[.hang], [conversation("c2", "gemini"), .event(.done(citations: [], provider: "gemini"))]])
        let m = await ready(s)
        m.send("one", context: context)
        await m.choose(provider: "gemini")
        #expect(m.turns.isEmpty)
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.last?.provider == "gemini")
    }

    /// Once Ask has answered something, a dropped connection cut the turn short: not "offline".
    @Test func aDropAfterTextIsAnInterruption() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.text("Half")), .fail(URLError(.networkConnectionLost))]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        await settle(m)
        #expect(m.turns.last?.outcome == .interrupted)
        #expect(m.turns.last?.answer == "Half")
    }

    /// What the stream had buffered when Stop was pressed is not applied: the map doesn't move after Stop.
    @Test func nothingIsAppliedAfterStop() async {
        final class Performed { var actions: [AskAction] = [] }
        let performed = Performed()
        let s = ScriptedAsk([[conversation("c1"), .event(.action(.fit(lisbon))), .event(.done(citations: [], provider: "anthropic"))]])
        s.buffered = true
        let m = await ready(s) { performed.actions.append($0) }
        m.send("zoom to Lisbon", context: context)
        m.stop()  // before the turn's task first runs: everything is in the buffer
        await settle(m)
        #expect(performed.actions.isEmpty)
        #expect(m.turns.last?.outcome == .stopped)
        #expect(m.conversationID == nil)
    }

    /// Two tools at once: the progress line lasts until both are done.
    @Test func parallelToolsKeepTheProgressLine() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.tool(name: "search_events", running: true)),
                              .event(.tool(name: "get_event", running: true)), .event(.tool(name: "search_events", running: false)),
                              .hang]])
        let m = await ready(s)
        m.send("volcanoes?", context: context)
        for _ in 0..<1000 where m.turns.last?.lookingUp != "get_event" { await Task.yield() }
        #expect(m.turns.last?.lookingUp == "get_event")
        m.stop()
        await settle(m)
        #expect(m.turns.last?.lookingUp == nil)
    }

    /// The server's limit counts code points: three family emoji are 3 characters but 21 code points.
    @Test func theLimitCountsWhatTheServerCounts() async {
        let m = await ready(ScriptedAsk())
        #expect(!m.canSend(String(repeating: "👨‍👩‍👧‍👦", count: 3)))
        #expect(m.canSend(String(repeating: "a", count: 20)))
    }

    @Test func theDisclaimerOutlivesAskGoingOff() async {
        let s = ScriptedAsk([[.fail(AskRefusal(reason: .resting))]])
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        #expect(m.status == .resting)
        #expect(m.disclaimer == "Ask explains official sources.")
    }

    /// Another provider mid-conversation starts a new one: the old is cleared on the server.
    @Test func choosingAnotherProviderStartsOver() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.done(citations: [], provider: "anthropic"))],
                             [conversation("c2", "gemini"), .event(.done(citations: [], provider: "gemini"))]])
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        await m.choose(provider: nil)
        #expect(m.turns.count == 1, "the default is the conversation's provider: nothing to start over")
        await m.choose(provider: "gemini")
        #expect(m.turns.isEmpty)
        #expect(m.conversationID == nil)
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.last?.provider == "gemini")
        #expect(s.requests.last?.conversationID == nil)
        #expect(s.log == ["ask", "clear c1", "ask"])
    }

    /// The server saves a new conversation only when its turn ends: stop it before clearing.
    @Test func startingOverStopsTheTurnFirst() async {
        let s = ScriptedAsk([[conversation("c1"), .hang]])
        let m = await ready(s)
        m.send("one", context: context)
        for _ in 0..<1000 where m.conversationProvider == nil { await Task.yield() }
        #expect(m.conversationID == nil, "announced, not saved")
        await m.startOver()
        #expect(s.log == ["ask", "cancelled", "clear c1"])
        #expect(m.turns.isEmpty)
        #expect(!m.isRunning)
    }

    /// The server forgets a conversation within 24 hours anyway: a failed clear still starts over here.
    @Test func startingOverDoesNotWaitOnTheServer() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.done(citations: [], provider: "anthropic"))],
                             [conversation("c2", "gemini"), .event(.done(citations: [], provider: "gemini"))]])
        s.clearError = URLError(.notConnectedToInternet)
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        await m.choose(provider: "gemini")
        #expect(m.turns.isEmpty)
        #expect(m.conversationID == nil)
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.last?.conversationID == nil)
        #expect(s.requests.last?.provider == "gemini")
        await m.startOver()
        #expect(m.turns.isEmpty)
        #expect(s.log == ["ask", "clear c1", "ask", "clear c2"])
    }

    /// A slow clear on the server doesn't hold the reader up, and what they ask meanwhile goes
    /// to the provider they just chose.
    @Test func askingWhileTheServerClears() async {
        let s = ScriptedAsk([[conversation("c1"), .event(.done(citations: [], provider: "anthropic"))],
                             [conversation("c2", "gemini"), .event(.done(citations: [], provider: "gemini"))]])
        s.clearHangs = true
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        let choosing = Task { await m.choose(provider: "gemini") }
        for _ in 0..<1000 where !s.log.contains("clear c1") { await Task.yield() }
        #expect(m.canSend("two"))
        m.send("two", context: context)
        await settle(m)
        #expect(s.requests.last?.provider == "gemini")
        #expect(s.requests.last?.conversationID == nil)
        choosing.cancel()
    }

    @Test func theContextIsWhatTheMapShows() {
        let m = LiveMapModel(provider: ScriptedProvider(), debounce: .zero)
        // Across the antimeridian, near Fiji: west is greater than east.
        m.viewportDidChange(MapViewport(box: GeoBox(minLongitude: 170, minLatitude: -25, maxLongitude: -170, maxLatitude: -5), zoom: 4))
        var q = EventQuery()
        q.window = 6 * 3600
        m.query = q
        m.showsFlights = true
        let id = UUID()
        m.selectedEventID = id

        let c = m.askContext(country: "FJ", location: Coordinate(latitude: -18.1, longitude: 178.4))
        #expect(c.bbox == [170, -25, -170, -5], "west, south, east, north")
        #expect(c.zoom == 4)
        #expect(c.location == [178.4, -18.1], "longitude first")
        #expect(c.selection.eventId == id.uuidString.lowercased())
        #expect(c.layers.flights && !c.layers.detections)
        #expect(c.filters.window == "6h")
        #expect(c.filters.types == q.types.map(\.rawValue).sorted())
        #expect(c.page.country == "FJ")

        #expect(m.askContext().location == nil, "no location before Locate")
        m.query.window = nil
        #expect(m.askContext().filters.window == nil, "any time")
    }

    /// A window without a wire name would read as "any time" to Ask.
    @Test func everyWindowTheSheetOffersHasAName() {
        for window in EventQuery.windows {
            #expect(AskWindow.name(of: window) != nil, "\(window)")
        }
        #expect(Set(AskWindow.names.values) == Set(EventQuery.windows))
    }

    @Test func theHighlightLastsUntilTheNextQuestionOrATap() async {
        let ids = [UUID(), UUID()]
        let done = ScriptedAsk.Step.event(.done(citations: ids, provider: "anthropic"))
        let s = ScriptedAsk([[conversation("c1"), .event(.action(.highlight(ids))), done], [conversation("c1"), done],
                             [conversation("c1"), .event(.action(.highlight(ids))), done]])
        let m = await ready(s)
        m.send("one", context: context)
        await settle(m)
        #expect(m.highlighted == ids)
        #expect(m.turns.last?.citations == ids)
        m.send("two", context: context)
        #expect(m.highlighted.isEmpty)
        await settle(m)
        m.send("three", context: context)
        await settle(m)
        #expect(m.highlighted == ids)
        m.clearHighlight()
        #expect(m.highlighted.isEmpty)
    }

    @Test func oneQuestionAtATimeAndNoLongerThanTheLimit() async {
        let s = ScriptedAsk([[conversation("c1"), .hang]])
        let m = await ready(s)
        #expect(!m.canSend("   "))
        #expect(!m.canSend(String(repeating: "a", count: 21)))
        #expect(m.canSend(String(repeating: "a", count: 20)))
        m.send("  one  ", context: context)
        #expect(m.turns.last?.question == "one")
        #expect(!m.canSend("two"))
        m.send("two", context: context)
        #expect(m.turns.count == 1)
        m.stop()
        await settle(m)
    }

    @Test func nothingIsSentWhileAskIsOff() async {
        let s = ScriptedAsk()
        s.availabilityResult = .resting
        let m = await ready(s)
        #expect(m.status == .resting)
        m.send("one", context: context)
        #expect(m.turns.isEmpty)
        #expect(s.requests.isEmpty)
    }

    @Test func aFilterChangeLeavesWhatItDoesNotName() {
        var q = EventQuery()
        q.window = 6 * 3600
        let changed = AskFilterChange(types: [.earthquake, .conflict], minimumSeverity: .severe).applied(to: q)
        #expect(changed.types == [.earthquake], "conflicts stay their own layer")
        #expect(changed.minimumSeverity == .severe)
        #expect(changed.kinds == q.kinds)
        #expect(changed.window == q.window)
        #expect(AskFilterChange(types: [], kinds: []).applied(to: q) == q, "an empty set would show nothing")
    }
}
