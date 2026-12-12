import Foundation
import Testing
@testable import ShieldAPI
import ShieldCore

/// Against a running Ask only, e.g. `shield-ask serve` on the local Anthropic stub (no key):
/// `SHIELD_ASK_URL=http://localhost:18083 swift test --filter AskSmokeTests`.
/// Exercises the real URLSession transport, which `AskAPITests`' canned turns bypass. Skipped in CI.
/// Each run spends a few turns: start the server with `AGENT_TURNS_PER_HOUR` raised (default 20).
@Suite(.enabled(if: ProcessInfo.processInfo.environment["SHIELD_ASK_URL"] != nil), .serialized)
struct AskSmokeTests {
    private var service: APIAskService {
        get throws {
            let base = try #require(ProcessInfo.processInfo.environment["SHIELD_ASK_URL"].flatMap(URL.init(string:)))
            return APIAskService(client: .shield(baseURL: base), stream: LiveStreamConfig(baseURL: base))
        }
    }

    private func request(_ message: String) -> AskRequest {
        AskRequest(
            conversationID: nil, provider: nil, message: message,
            context: AskContext(
                bbox: [-160, 18, -154, 23], zoom: 6,
                filters: .init(types: ["volcano"], minimumSeverity: "minor", kinds: ["observed", "warning"], window: "7d",
                               includeResolved: false),
                layers: .init(detections: false, conflicts: false, flights: false, bases: false, historic: false),
                selection: .init(eventId: nil, aircraftHex: nil), page: .init(country: nil, region: nil)
            ),
            capabilities: AskCapability.allCases
        )
    }

    /// A whole turn over URLSession: the text comes as many events, the turn ends with `done`, and
    /// the conversation can be cleared.
    @Test(.timeLimit(.minutes(1)))
    func aTurnStreamsAndEnds() async throws {
        let s = try service
        guard case .on = try await s.availability() else {
            Issue.record("Ask is not on")
            return
        }
        var events: [AskEvent] = []
        for try await e in s.ask(request("What volcanoes are erupting?")) { events.append(e) }

        guard case .conversation(let id, _, _)? = events.first else {
            Issue.record("no conversation first: \(events.prefix(1))")
            return
        }
        guard case .done? = events.last else {
            Issue.record("no done last: \(events.suffix(1))")
            return
        }
        #expect(events.filter { if case .text = $0 { true } else { false } }.count > 1, "text arrives in pieces")
        try await s.clear(conversation: id)
    }

    /// Stopping reading cancels the request on the server too. The server runs one turn per
    /// network (`turn_running`): while a turn is held open a second is refused (the control), and
    /// soon after stopping one a second is taken. The held and stopped turns use the stub's `slow`
    /// script (about 20 s), and their first text must come early, so a transport that buffered
    /// the whole turn would fail here instead of passing.
    @Test(.timeLimit(.minutes(1)))
    func stoppingEndsTheTurnOnTheServer() async throws {
        let s = try service
        func isTurnRunning(_ error: any Error) -> Bool { (error as? AskRefusal)?.reason == .turnRunning }

        do {
            var held = s.ask(request("What volcanoes are erupting? slow")).makeAsyncIterator()
            while let e = try await held.next() {
                if case .text = e { break }
            }
            await #expect { for try await _ in s.ask(request("And now?")) {} } throws: { isTurnRunning($0) }
            withExtendedLifetime(held) {}
        }
        try await Task.sleep(for: .milliseconds(500))

        let opened = ContinuousClock.now
        for try await e in s.ask(request("What volcanoes are erupting? slow")) {
            if case .text = e { break }
        }
        #expect(ContinuousClock.now - opened < .seconds(5), "the first text came late: something buffers")
        // Accepted means the first event arrived; the rest of that turn is not waited for.
        let stopped = ContinuousClock.now
        var taken: Duration?
        while taken == nil, ContinuousClock.now - stopped < .seconds(1) {
            do {
                for try await _ in s.ask(request("And now?")) {
                    taken = ContinuousClock.now - stopped
                    break
                }
            } catch where isTurnRunning(error) {
                try await Task.sleep(for: .milliseconds(20))
            }
        }
        let after = try #require(taken, "the server still ran the stopped turn a second later")
        #expect(after < .milliseconds(500))
    }
}
