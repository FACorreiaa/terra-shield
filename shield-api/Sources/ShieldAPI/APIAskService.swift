import Foundation
import OpenAPIRuntime
import OSLog
import ShieldCore

/// Ask over the Shield API (ADR 40, docs/agent.md). Info and clearing go through the generated
/// client; a turn streams over `StreamTransport`, like `/v1/stream`, because the generated client
/// buffers a response body. Nothing here retries: a turn is never sent twice by the app.
public struct APIAskService: AskService {
    private let client: Client
    private let stream: LiveStreamConfig

    public init(client: Client, stream: LiveStreamConfig) {
        self.client = client
        self.stream = stream
    }

    public func availability() async throws -> AskAvailability {
        switch try await unwrapping({ try await client.getAgent() }) {
        case .ok(let ok):
            let info = try ok.body.json
            return .on(AskInfo(
                providers: info.providers.map { AskProvider(id: $0.id, model: $0.model, label: $0.label) },
                defaultProvider: info.defaultProvider,
                messageLimit: info.limits.messageChars,
                disclaimer: info.disclaimer
            ))
        case .serviceUnavailable(let r):
            // Only Ask's own codes say anything about Ask; any other 503 is the server timing a
            // request out or shutting down, which must not hide Ask.
            switch try? r.body.json.code {
            case "agent_resting": return .resting
            case "agent_off": return .off
            default: throw APIError.unavailable
            }
        case .tooManyRequests(let r):
            throw APIError.rateLimited(retryAfter: r.headers.retryAfter)
        case .default(let status, let r):
            throw APIError.server(status: status, try? r.body.json.reason)
        }
    }

    public func clear(conversation id: String) async throws {
        switch try await unwrapping({ try await client.deleteAgentConversation(path: .init(id: id)) }) {
        case .noContent:
            return
        case .badRequest(let r):
            throw APIError.server(status: 400, try? r.body.json.reason)
        case .tooManyRequests(let r):
            throw APIError.rateLimited(retryAfter: r.headers.retryAfter)
        case .serviceUnavailable:
            throw APIError.unavailable
        case .default(let status, let r):
            throw APIError.server(status: status, try? r.body.json.reason)
        }
    }

    public func ask(_ request: AskRequest) -> AsyncThrowingStream<AskEvent, any Error> {
        AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    let (response, bytes) = try await stream.transport.open(try urlRequest(for: request))
                    guard response.statusCode == 200 else {
                        throw try await Self.refusal(response, body: bytes)
                    }
                    var decoder = SSEStreamDecoder()
                    for try await byte in bytes {
                        // Comment heartbeats (`: ping`) dispatch nothing; Ask's events carry no id.
                        guard case .message(let message)? = decoder.feed(byte) else { continue }
                        if let event = AskEventDecoder.decode(message) { continuation.yield(event) }
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    func urlRequest(for request: AskRequest) throws -> URLRequest {
        var r = URLRequest(url: stream.baseURL.appending(path: "v1/agent/messages"))
        r.httpMethod = "POST"
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        r.setValue("no-cache", forHTTPHeaderField: "Cache-Control")
        r.httpBody = try JSONEncoder().encode(AskBody(request))
        return r
    }

    /// The JSON error envelope sent before any event (docs/agent.md "Errors before the stream").
    static func refusal(_ response: HTTPURLResponse, body: AsyncThrowingStream<UInt8, any Error>) async throws -> any Error {
        var data = Data()
        for try await byte in body {
            data.append(byte)
            if data.count > 64 << 10 { break }
        }
        // Whole seconds only, as the server sends: "inf" or "1e30" from a proxy must not trap.
        let seconds = response.value(forHTTPHeaderField: "Retry-After").flatMap { Int($0) }.flatMap { $0 >= 0 ? $0 : nil }
        let retryAfter = seconds.map(TimeInterval.init)
        guard let envelope = try? JSONDecoder().decode(Components.Schemas._Error.self, from: data) else {
            if response.statusCode == 429 { return APIError.rateLimited(retryAfter: seconds) }
            return APIError.server(status: response.statusCode, nil)
        }
        let reason = AskRefusal.Reason(code: envelope.code)
        if case .other = reason {
            // Not Ask's own refusal: the per-IP limit, a request timeout, a shutting-down pod.
            if response.statusCode == 429 { return APIError.rateLimited(retryAfter: seconds) }
            if response.statusCode == 503 { return APIError.unavailable }
            Logger.ask.error("Ask refused a turn: \(response.statusCode) \(envelope.code, privacy: .public): \(envelope.reason, privacy: .public)")
        }
        return AskRefusal(reason: reason, detail: envelope.reason, retryAfter: retryAfter)
    }
}

/// `POST /v1/agent/messages`'s body. The context is the app's own type: the server takes it as an
/// opaque object for the model to read.
private struct AskBody: Encodable {
    var conversationId: String?
    var provider: String?
    var message: String
    var context: AskContext
    var capabilities: [String]

    init(_ r: AskRequest) {
        conversationId = r.conversationID
        provider = r.provider
        message = r.message
        context = r.context
        capabilities = r.capabilities.map(\.rawValue)
    }
}

/// One SSE message of a turn, into an `AskEvent`. Payloads decode through the generated types, so
/// a contract change fails here, in tests, and not on a reader's phone. An unknown event or
/// action is dropped (docs/agent.md: "Ignores an unknown type").
enum AskEventDecoder {
    static func decode(_ message: SSEMessage) -> AskEvent? {
        let data = Data(message.data.utf8)
        let decoder = JSONDecoder()
        do {
            switch message.event {
            case "conversation":
                let e = try decoder.decode(Components.Schemas.AgentConversationEvent.self, from: data)
                return .conversation(id: e.id, provider: e.provider, model: e.model)
            case "text":
                return .text(try decoder.decode(Components.Schemas.AgentTextEvent.self, from: data).delta)
            case "tool":
                // Decoded loosely: a newer status only loses the progress line.
                let e = try decoder.decode(LooseTool.self, from: data)
                return .tool(name: e.name, running: e.status == "started")
            case "action":
                return AskActionDecoder.decode(data)
            case "notice":
                let e = try decoder.decode(Components.Schemas.AgentNoticeEvent.self, from: data)
                switch e.kind {
                case .failover: return .failover(provider: e.provider)
                }
            case "reset":
                return .reset
            case "done":
                // The turn completed even if its citations can't be read: never turn it into an
                // interruption.
                if let e = try? decoder.decode(Components.Schemas.AgentDoneEvent.self, from: data) {
                    return .done(citations: e.citations.compactMap(UUID.init(uuidString:)), provider: e.provider)
                }
                let e = try decoder.decode(LooseDone.self, from: data)
                return .done(citations: (e.citations ?? []).compactMap(UUID.init(uuidString:)), provider: e.provider ?? "")
            case "error":
                // A newer code still ends the turn, with the server's words.
                if let e = try? decoder.decode(Components.Schemas.AgentErrorEvent.self, from: data) {
                    return .failed(code: e.code.rawValue, message: e.message)
                }
                let e = try decoder.decode(LooseError.self, from: data)
                return .failed(code: e.code, message: e.message)
            default:
                Logger.ask.notice("Ask: unknown event \(message.event, privacy: .public)")
                return nil
            }
        } catch {
            Logger.ask.error("Ask: undecodable \(message.event, privacy: .public) event: \(error.localizedDescription, privacy: .public)")
            // An error event that can't be read still ends the turn.
            return message.event == "error" ? .failed(code: "internal", message: "Something went wrong. Try again.") : nil
        }
    }

    private struct LooseTool: Decodable { let name: String; let status: String }
    private struct LooseError: Decodable { let code: String; let message: String }
    private struct LooseDone: Decodable { let citations: [String]?; let provider: String? }
}

/// `action` payloads (docs/agent.md "Client actions"): `type` names the action, its fields sit
/// beside it.
enum AskActionDecoder {
    static func decode(_ data: Data) -> AskEvent? {
        let decoder = JSONDecoder()
        guard let head = try? decoder.decode(Components.Schemas.AgentAction.self, from: data) else { return nil }
        let action: AskAction?
        switch head._type {
        case "map.fit":
            action = (try? decoder.decode(Fit.self, from: data)).flatMap { f in
                guard f.bbox.count == 4 else { return nil }
                return .fit(GeoBox(minLongitude: f.bbox[0], minLatitude: f.bbox[1], maxLongitude: f.bbox[2], maxLatitude: f.bbox[3]))
            }
        case "map.flyTo":
            action = (try? decoder.decode(FlyTo.self, from: data)).map {
                .flyTo(Coordinate(latitude: $0.lat, longitude: $0.lon), zoom: $0.zoom)
            }
        case "filters.set":
            action = (try? decoder.decode(Filters.self, from: data)).map { .setFilters($0.change) }
        case "layer.set":
            action = (try? decoder.decode(Layer.self, from: data)).flatMap { l in
                AskLayer(rawValue: l.layer).map { .setLayer($0, on: l.on) }
            }
        case "event.open":
            action = (try? decoder.decode(Open.self, from: data)).flatMap { UUID(uuidString: $0.id) }.map { .openEvent($0) }
        case "country.open":
            action = (try? decoder.decode(Country.self, from: data)).map { .openCountry(iso2: $0.iso2) }
        case "events.highlight":
            action = (try? decoder.decode(Highlight.self, from: data)).map { .highlight($0.ids.compactMap(UUID.init(uuidString:))) }
        default:
            Logger.ask.notice("Ask: unknown action \(head._type, privacy: .public)")
            action = nil
        }
        if action == nil, ["map.fit", "map.flyTo", "filters.set", "layer.set", "event.open", "country.open", "events.highlight"].contains(head._type) {
            Logger.ask.error("Ask: unreadable \(head._type, privacy: .public) action")
        }
        return action.map(AskEvent.action)
    }

    private struct Fit: Decodable { let bbox: [Double] }
    private struct FlyTo: Decodable { let lon: Double; let lat: Double; let zoom: Double? }
    private struct Layer: Decodable { let layer: String; let on: Bool }
    private struct Open: Decodable { let id: String }
    private struct Country: Decodable { let iso2: String }
    private struct Highlight: Decodable { let ids: [String] }

    private struct Filters: Decodable {
        let types: [String]?
        let minimumSeverity: String?
        let kinds: [String]?
        let window: String?
        let includeResolved: Bool?

        var change: AskFilterChange {
            AskFilterChange(
                types: types.map { Set($0.compactMap(HazardType.init(rawValue:))) },
                minimumSeverity: minimumSeverity.flatMap(Severity.init(rawValue:)),
                kinds: kinds.map { Set($0.compactMap(EventKind.init(rawValue:))) },
                window: window.flatMap { AskWindow.names[$0] },
                includeResolved: includeResolved
            )
        }
    }
}

extension Logger {
    static let ask = Logger(subsystem: "com.fernandocorreia.shield", category: "ask")
}
