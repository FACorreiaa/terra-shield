import Foundation
import HTTPTypes
import Testing
@testable import ShieldAPI
import ShieldCore

// Turns captured from `shield-ask serve` against the local Anthropic stub (no key, no model),
// 2026-12-10. The bytes are the server's own, heartbeat gaps aside. Each literal ends with an
// extra line because a multiline literal drops its last newline, and an event without its blank
// line is never dispatched.

/// "What volcanoes are erupting?": text, tool progress, a highlight, then done with citations.
private let capturedTurn = #"""
event: conversation
data: {"id":"1eef4e04-0aea-42b7-90ce-d15fd4caba3c","model":"ask-stub","provider":"anthropic"}

event: text
data: {"delta":"Let "}

event: text
data: {"delta":"me "}

event: text
data: {"delta":"check.\n\n"}

event: tool
data: {"name":"search_events","status":"started"}

event: tool
data: {"name":"search_events","status":"done"}

event: tool
data: {"name":"events_highlight","status":"started"}

event: action
data: {"ids":["2841a6ab-2119-4cd8-9564-94ad4aae4416","20721421-86f0-4f40-9a69-c1f4c744ee55","930d06ef-56f6-40e6-ad41-61017179bbb8"],"type":"events.highlight"}

event: tool
data: {"name":"events_highlight","status":"done"}

event: text
data: {"delta":"(Ask "}

event: text
data: {"delta":"stub, "}

event: text
data: {"delta":"no "}

event: text
data: {"delta":"model.) "}

event: text
data: {"delta":"The "}

event: text
data: {"delta":"sources "}

event: text
data: {"delta":"show:\n- "}

event: text
data: {"delta":"USGS-VOLCANO: "}

event: text
data: {"delta":"Great "}

event: text
data: {"delta":"Sitkin, "}

event: text
data: {"delta":"Aleutians, "}

event: text
data: {"delta":"Shield "}

event: text
data: {"delta":"severity "}

event: text
data: {"delta":"severe.\n- "}

event: text
data: {"delta":"USGS-VOLCANO: "}

event: text
data: {"delta":"Kilauea, "}

event: text
data: {"delta":"Hawaii, "}

event: text
data: {"delta":"Shield "}

event: text
data: {"delta":"severity "}

event: text
data: {"delta":"moderate.\n- "}

event: text
data: {"delta":"USGS-VOLCANO: "}

event: text
data: {"delta":"Ahyi "}

event: text
data: {"delta":"Seamount, "}

event: text
data: {"delta":"Northern "}

event: text
data: {"delta":"Mariana "}

event: text
data: {"delta":"Islands, "}

event: text
data: {"delta":"Shield "}

event: text
data: {"delta":"severity "}

event: text
data: {"delta":"moderate."}

event: done
data: {"citations":["2841a6ab-2119-4cd8-9564-94ad4aae4416","20721421-86f0-4f40-9a69-c1f4c744ee55","930d06ef-56f6-40e6-ad41-61017179bbb8"],"provider":"anthropic"}


"""#

/// "Zoom to Lisbon": only a map move, no text.
private let capturedMapMove = #"""
event: conversation
data: {"id":"1eef4e04-0aea-42b7-90ce-d15fd4caba3c","model":"ask-stub","provider":"anthropic"}

event: tool
data: {"name":"map_fit","status":"started"}

event: action
data: {"bbox":[-9.6,38.6,-9,39],"type":"map.fit"}

event: tool
data: {"name":"map_fit","status":"done"}

event: done
data: {"citations":[],"provider":"anthropic"}


"""#

/// The provider failed mid-turn (the stub answered 529).
private let capturedError = #"""
event: conversation
data: {"id":"b0340378-be21-4994-b4dd-5c1fbfa6dbe5","model":"ask-stub","provider":"anthropic"}

event: error
data: {"code":"unavailable","message":"Ask is unavailable right now. Try again in a few minutes."}


"""#

/// A 2001-character message.
private let capturedBadRequest = #"""
{"error":true,"code":"bad_request","reason":"message must be 1 to 2000 characters","requestId":"qkZbtCwtYqATXHyaQLLlJMyIHtFfeGsA"}
"""#

/// A provider that is not on.
private let capturedProviderOff = #"""
{"error":true,"code":"provider_off","reason":"that provider is not available; see GET /v1/agent","requestId":"ccqoCKGjiPJFDmkchjvnwitXNgYKnJEO"}
"""#

/// Serves one canned response to `POST /v1/agent/messages`, and records the request.
private final class CannedTurn: StreamTransport, @unchecked Sendable {
    // @unchecked: test-only; `lock` guards `requests`.
    private let lock = NSLock()
    private var _requests: [URLRequest] = []
    let status: Int
    let headers: [String: String]
    let body: String
    /// Thrown by `open`, as URLSession does when there is no network.
    let openError: (any Error)?
    /// Thrown after `body`, as a dropped connection does.
    let dropError: (any Error)?
    /// Keeps the stream open after `body`, like a turn still being written.
    let hangs: Bool
    private var _closed = false
    /// The stream was terminated: in the app, URLSession closes the request.
    var closed: Bool { lock.withLock { _closed } }

    init(status: Int = 200, headers: [String: String] = ["Content-Type": "text/event-stream"], body: String,
         openError: (any Error)? = nil, dropError: (any Error)? = nil, hangs: Bool = false) {
        self.status = status
        self.headers = headers
        self.body = body
        self.openError = openError
        self.dropError = dropError
        self.hangs = hangs
    }

    var requests: [URLRequest] { lock.withLock { _requests } }

    func open(_ request: URLRequest) async throws -> (HTTPURLResponse, AsyncThrowingStream<UInt8, any Error>) {
        lock.withLock { _requests.append(request) }
        if let openError { throw openError }
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: "HTTP/1.1", headerFields: headers)!
        let bytes = Array(body.utf8)
        let drop = dropError, hangs = hangs
        return (response, AsyncThrowingStream { c in
            c.onTermination = { _ in self.lock.withLock { self._closed = true } }
            for b in bytes { c.yield(b) }
            if !hangs { c.finish(throwing: drop) }
        })
    }
}

private let base = URL(string: "http://shield.test")!

private func service(_ turn: CannedTurn, client: Client = .shield(baseURL: base)) -> APIAskService {
    APIAskService(client: client, stream: LiveStreamConfig(baseURL: base, transport: turn))
}

private let context = AskContext(
    bbox: [-10, 36, 4, 44],
    zoom: 5,
    filters: .init(types: ["earthquake", "wildfire"], minimumSeverity: "moderate", kinds: ["observed", "warning"],
                   window: "24h", includeResolved: false),
    layers: .init(detections: true, conflicts: false, flights: false, bases: false, historic: false),
    selection: .init(eventId: "2841a6ab-2119-4cd8-9564-94ad4aae4416", aircraftHex: nil),
    page: .init(country: "PT", region: nil)
)

private func request(_ message: String = "What volcanoes are erupting?", conversation: String? = nil,
                     provider: String? = "anthropic") -> AskRequest {
    AskRequest(conversationID: conversation, provider: provider, message: message, context: context,
               capabilities: AskCapability.allCases)
}

private func collect(_ s: APIAskService, _ r: AskRequest = request()) async throws -> [AskEvent] {
    var out: [AskEvent] = []
    for try await e in s.ask(r) { out.append(e) }
    return out
}

private func refusal(_ status: Int, _ code: String, retryAfter: String? = nil) async throws -> AskRefusal {
    var headers = ["Content-Type": "application/json"]
    if let retryAfter { headers["Retry-After"] = retryAfter }
    let body = #"{"error":true,"code":"\#(code)","reason":"server words","requestId":"r1"}"#
    let t = CannedTurn(status: status, headers: headers, body: body)
    do {
        _ = try await collect(service(t))
    } catch let r as AskRefusal {
        return r
    }
    Issue.record("\(status) \(code) did not refuse the turn")
    return AskRefusal(reason: .other(code: "none"))
}

private func uuid(_ s: String) -> UUID { UUID(uuidString: s)! }

@Suite struct AskAPITests {
    @Test func aCapturedTurnDecodes() async throws {
        let events = try await collect(service(CannedTurn(body: capturedTurn)))
        let ids = [uuid("2841a6ab-2119-4cd8-9564-94ad4aae4416"), uuid("20721421-86f0-4f40-9a69-c1f4c744ee55"),
                   uuid("930d06ef-56f6-40e6-ad41-61017179bbb8")]

        #expect(events.first == .conversation(id: "1eef4e04-0aea-42b7-90ce-d15fd4caba3c", provider: "anthropic", model: "ask-stub"))
        #expect(events.last == .done(citations: ids, provider: "anthropic"))
        #expect(events.contains(.tool(name: "search_events", running: true)))
        #expect(events.contains(.tool(name: "search_events", running: false)))
        #expect(events.contains(.action(.highlight(ids))))
        let text = events.compactMap { if case .text(let t) = $0 { t } else { nil } }.joined()
        #expect(text.hasPrefix("Let me check.\n\n(Ask stub, no model.) The sources show:\n- USGS-VOLCANO: Great Sitkin"))
        #expect(text.hasSuffix("Ahyi Seamount, Northern Mariana Islands, Shield severity moderate."))
    }

    @Test func aMapMoveHasNoText() async throws {
        let events = try await collect(service(CannedTurn(body: capturedMapMove)))
        #expect(events == [
            .conversation(id: "1eef4e04-0aea-42b7-90ce-d15fd4caba3c", provider: "anthropic", model: "ask-stub"),
            .tool(name: "map_fit", running: true),
            .action(.fit(GeoBox(minLongitude: -9.6, minLatitude: 38.6, maxLongitude: -9, maxLatitude: 39))),
            .tool(name: "map_fit", running: false),
            .done(citations: [], provider: "anthropic"),
        ])
    }

    @Test func anErrorEndsTheTurnWithTheServersWords() async throws {
        let events = try await collect(service(CannedTurn(body: capturedError)))
        #expect(events.last == .failed(code: "unavailable", message: "Ask is unavailable right now. Try again in a few minutes."))
        #expect(events.count == 2)
    }

    @Test func heartbeatsAndNewerEventsAreSkipped() async throws {
        let body = """
        : ping

        event: conversation
        data: {"id":"c1","model":"m","provider":"anthropic"}

        event: thinking
        data: {"delta":"hmm"}

        event: action
        data: {"type":"map.spin","degrees":90}

        event: tool
        data: {"name":"search_events","status":"queued"}

        event: text
        data: {"delta":"Draft"}

        event: notice
        data: {"kind":"failover","provider":"openai"}

        event: reset
        data: {}

        : ping

        event: action
        data: {"type":"filters.set","types":["earthquake","conflict","sinkhole"],"minimumSeverity":"severe","window":"6h"}

        event: action
        data: {"type":"layer.set","layer":"flights","on":true}

        event: action
        data: {"type":"layer.set","layer":"radar","on":true}

        event: action
        data: {"type":"map.flyTo","lon":-155.29,"lat":19.42,"zoom":null}

        event: action
        data: {"type":"event.open","id":"2841a6ab-2119-4cd8-9564-94ad4aae4416"}

        event: action
        data: {"type":"country.open","iso2":"PT"}

        event: error
        data: {"code":"budget","message":"Ask is resting."}


        """
        let events = try await collect(service(CannedTurn(body: body)))
        #expect(events == [
            .conversation(id: "c1", provider: "anthropic", model: "m"),
            .tool(name: "search_events", running: false),
            .text("Draft"),
            .failover(provider: "openai"),
            .reset,
            .action(.setFilters(AskFilterChange(types: [.earthquake, .conflict], minimumSeverity: .severe, window: 6 * 3600))),
            .action(.setLayer(.flights, on: true)),
            .action(.flyTo(Coordinate(latitude: 19.42, longitude: -155.29), zoom: nil)),
            .action(.openEvent(uuid("2841a6ab-2119-4cd8-9564-94ad4aae4416"))),
            .action(.openCountry(iso2: "PT")),
            .failed(code: "budget", message: "Ask is resting."),
        ])
    }

    @Test func refusalsBeforeTheStreamAreTold() async throws {
        let limit = try await refusal(429, "turn_limit", retryAfter: "120")
        #expect(limit.reason == .turnLimit)
        #expect(limit.retryAfter == 120)
        #expect(limit.userMessage == "You’ve asked a lot recently. Try again in 2 minutes.")

        #expect(try await refusal(503, "agent_resting").reason == .resting)
        #expect(try await refusal(503, "agent_off").reason == .off)
        #expect(try await refusal(409, "conversation_busy").reason == .busy)
        #expect(try await refusal(429, "turn_running").reason == .turnRunning)

        let t = CannedTurn(status: 400, headers: ["Content-Type": "application/json"], body: capturedProviderOff)
        await #expect(throws: AskRefusal(reason: .providerOff, detail: "that provider is not available; see GET /v1/agent")) {
            _ = try await collect(service(t))
        }
        let bad = CannedTurn(status: 400, headers: ["Content-Type": "application/json"], body: capturedBadRequest)
        await #expect(throws: AskRefusal(reason: .other(code: "bad_request"), detail: "message must be 1 to 2000 characters")) {
            _ = try await collect(service(bad))
        }
        #expect(t.requests.count == 1, "a refused turn is never sent again")

        let proxy = CannedTurn(status: 502, headers: ["Content-Type": "text/html"], body: "<html>Bad gateway</html>")
        await #expect(throws: APIError.server(status: 502, nil)) { _ = try await collect(service(proxy)) }
    }

    /// The per-IP limit and a timed-out request use the API's own codes: they are the server's
    /// trouble, not Ask refusing, and read like every other API error.
    @Test func theAPIsOwnErrorsAreNotAskRefusing() async throws {
        let json = ["Content-Type": "application/json"]
        let limited = CannedTurn(status: 429, headers: json.merging(["Retry-After": "3"]) { $1 },
                                 body: #"{"error":true,"code":"rate_limited","reason":"slow down","requestId":"r1"}"#)
        await #expect(throws: APIError.rateLimited(retryAfter: 3)) { _ = try await collect(service(limited)) }
        let timedOut = CannedTurn(status: 503, headers: json,
                                  body: #"{"error":true,"code":"unavailable","reason":"Service Unavailable","requestId":"r1"}"#)
        await #expect(throws: APIError.unavailable) { _ = try await collect(service(timedOut)) }
    }

    /// A proxy's odd `Retry-After` must not trap, and a `done` whose citations can't be read still
    /// completes the turn.
    @Test func oddValuesDoNotBreakATurn() async throws {
        for header in ["inf", "1e30", "-5", "soon"] {
            let r = try await refusal(429, "turn_limit", retryAfter: header)
            #expect(r.retryAfter == nil, "\(header)")
            #expect(r.userMessage == "You’ve asked a lot recently. Try again later.")
        }
        #expect(AskRefusal(reason: .turnLimit, retryAfter: .greatestFiniteMagnitude).userMessage.hasSuffix("hours."))

        let events = try await collect(service(CannedTurn(body: "event: done\ndata: {\"citations\":null,\"provider\":\"anthropic\"}\n\n")))
        #expect(events == [.done(citations: [], provider: "anthropic")])
    }

    /// Stop is the client closing the request (docs/agent.md): when the reader stops reading, the
    /// transport's stream is terminated, which closes the URLSession request.
    @Test func stoppingClosesTheRequest() async throws {
        let t = CannedTurn(body: capturedError.components(separatedBy: "event: error")[0], hangs: true)
        for try await e in service(t).ask(request()) {
            if case .conversation = e { break }
        }
        let deadline = ContinuousClock.now + .seconds(2)
        while !t.closed, ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(5)) }
        #expect(t.closed)
    }

    /// The model tells "offline" from a stop by the error itself, so the transport's error must
    /// come through as it is.
    @Test func aNetworkFailureComesThroughAsItIs() async throws {
        let offline = CannedTurn(body: "", openError: URLError(.notConnectedToInternet))
        await #expect(throws: URLError(.notConnectedToInternet)) { _ = try await collect(service(offline)) }

        let dropped = CannedTurn(body: capturedError.components(separatedBy: "event: error")[0],
                                 dropError: URLError(.networkConnectionLost))
        var events: [AskEvent] = []
        await #expect(throws: URLError(.networkConnectionLost)) {
            for try await e in service(dropped).ask(request()) { events.append(e) }
        }
        #expect(events == [.conversation(id: "b0340378-be21-4994-b4dd-5c1fbfa6dbe5", provider: "anthropic", model: "ask-stub")])
    }

    @Test func theRequestIsWhatTheServerReads() async throws {
        let t = CannedTurn(body: capturedMapMove)
        _ = try await collect(service(t), request("Zoom to Lisbon", conversation: nil, provider: "anthropic"))
        _ = try await collect(service(t), request("And Porto?", conversation: "1eef4e04-0aea-42b7-90ce-d15fd4caba3c", provider: nil))

        let first = try #require(t.requests.first)
        #expect(first.httpMethod == "POST")
        #expect(first.url?.absoluteString == "http://shield.test/v1/agent/messages")
        #expect(first.value(forHTTPHeaderField: "Accept") == "text/event-stream")
        let body = try #require(first.httpBody)

        let message = try JSONDecoder().decode(Components.Schemas.AgentMessage.self, from: body)
        #expect(message.message == "Zoom to Lisbon")
        #expect(message.provider == "anthropic")
        #expect(message.conversationId == nil)
        #expect(message.capabilities?.contains("layer.set:flights") == true)
        #expect(message.capabilities?.count == AskCapability.allCases.count)

        let json = try #require(try JSONSerialization.jsonObject(with: body) as? [String: Any])
        let ctx = try #require(json["context"] as? [String: Any])
        #expect(ctx["bbox"] as? [Double] == [-10, 36, 4, 44], "west, south, east, north")
        #expect(ctx["location"] == nil, "no location before Locate")
        #expect((ctx["selection"] as? [String: Any])?["eventId"] as? String == "2841a6ab-2119-4cd8-9564-94ad4aae4416")
        #expect((ctx["filters"] as? [String: Any])?["window"] as? String == "24h")

        let second = try JSONDecoder().decode(Components.Schemas.AgentMessage.self, from: try #require(t.requests.last?.httpBody))
        #expect(second.conversationId == "1eef4e04-0aea-42b7-90ce-d15fd4caba3c")
        #expect(second.provider == nil)
    }

    @Test func availabilityReadsTheProviders() async throws {
        let info = #"{"providers":[{"id":"anthropic","model":"claude-haiku-5-5","label":"Claude"},{"id":"gemini","model":"gemini-3-flash","label":"Gemini"}],"defaultProvider":"anthropic","limits":{"messageChars":2000,"turnsPerHour":20,"turnsPerDay":60,"maxSteps":8,"turnSeconds":90,"retentionHours":24},"disclaimer":"Ask can be wrong. Check the official source."}"#
        let on = service(CannedTurn(body: ""), client: .shield(baseURL: base, transport: StubTransport(["/v1/agent": (.ok, info)])))
        #expect(try await on.availability() == .on(AskInfo(
            providers: [AskProvider(id: "anthropic", model: "claude-haiku-5-5", label: "Claude"),
                        AskProvider(id: "gemini", model: "gemini-3-flash", label: "Gemini")],
            defaultProvider: "anthropic", messageLimit: 2000, disclaimer: "Ask can be wrong. Check the official source."
        )))

        func unavailable(_ code: String) -> APIAskService {
            let body = #"{"error":true,"code":"\#(code)","reason":"r","requestId":"r1"}"#
            return service(CannedTurn(body: ""), client: .shield(baseURL: base, transport: StubTransport(["/v1/agent": (.serviceUnavailable, body)])))
        }
        #expect(try await unavailable("agent_resting").availability() == .resting)
        #expect(try await unavailable("agent_off").availability() == .off)
        await #expect(throws: APIError.unavailable, "a timed-out request must not hide Ask") {
            _ = try await unavailable("unavailable").availability()
        }
    }

    @Test func clearingDeletesTheConversation() async throws {
        let stub = StubTransport(["/v1/agent/conversations/1eef4e04-0aea-42b7-90ce-d15fd4caba3c": (.noContent, "")])
        let s = service(CannedTurn(body: ""), client: .shield(baseURL: base, transport: stub))
        try await s.clear(conversation: "1eef4e04-0aea-42b7-90ce-d15fd4caba3c")
        #expect(stub.requests.map(\.method) == [.delete])
    }
}
