import Foundation

// Ask, the Shield agent (ADR 40). The contract is docs/agent.md; these are its shapes in the
// app's own terms, so the model and the views never see the wire.

/// The seam between Ask's model and the server: `APIAskService` in the app, a scripted one in tests.
public protocol AskService: Sendable {
    /// `GET /v1/agent`: whether Ask is on, and with which providers.
    func availability() async throws -> AskAvailability
    /// `POST /v1/agent/messages`: one turn, as it streams. Throws `AskRefusal` when the server
    /// refuses the turn before the stream starts. Cancelling the iteration stops the turn.
    func ask(_ request: AskRequest) -> AsyncThrowingStream<AskEvent, any Error>
    /// `DELETE /v1/agent/conversations/{id}`: forgets a conversation now instead of in 24 hours.
    func clear(conversation id: String) async throws
}

public enum AskAvailability: Sendable, Hashable {
    case on(AskInfo)
    /// No provider is on (`agent_off`): the app hides Ask.
    case off
    /// The day's budget is spent (`agent_resting`), until 00:00 UTC.
    case resting
}

public struct AskInfo: Sendable, Hashable {
    public var providers: [AskProvider]
    public var defaultProvider: String
    /// The longest message the server takes, in characters.
    public var messageLimit: Int
    /// Shown next to every answer.
    public var disclaimer: String

    public init(providers: [AskProvider], defaultProvider: String, messageLimit: Int, disclaimer: String) {
        self.providers = providers
        self.defaultProvider = defaultProvider
        self.messageLimit = messageLimit
        self.disclaimer = disclaimer
    }

    public func label(of provider: String) -> String {
        providers.first { $0.id == provider }?.label ?? provider
    }
}

public struct AskProvider: Sendable, Hashable, Identifiable {
    public var id: String
    public var model: String
    /// The name the app shows ("Claude").
    public var label: String

    public init(id: String, model: String, label: String) {
        self.id = id
        self.model = model
        self.label = label
    }
}

/// The client actions the app applies (docs/agent.md "Client actions"). The model calls only the
/// ones the request lists, and the server assumes every listed one was applied, so the app lists
/// exactly what it can do.
public enum AskCapability: String, Sendable, Hashable, CaseIterable {
    case fit = "map.fit"
    case flyTo = "map.flyTo"
    case setFilters = "filters.set"
    case showDetections = "layer.set:detections"
    case showConflicts = "layer.set:conflicts"
    case showFlights = "layer.set:flights"
    case showBases = "layer.set:bases"
    case showHistoric = "layer.set:historic"
    case openEvent = "event.open"
    case openCountry = "country.open"
    case highlight = "events.highlight"
}

public struct AskRequest: Sendable, Hashable {
    /// Nil starts a new conversation.
    public var conversationID: String?
    /// Only for a new conversation: one keeps the provider of its first turn.
    public var provider: String?
    public var message: String
    public var context: AskContext
    public var capabilities: [AskCapability]

    public init(conversationID: String?, provider: String?, message: String, context: AskContext,
                capabilities: [AskCapability]) {
        self.conversationID = conversationID
        self.provider = provider
        self.message = message
        self.context = context
        self.capabilities = capabilities
    }
}

/// What the reader is looking at, sent with every message so "here" and "the selected one" mean
/// something. Names and boxes only: never an identity, and a location only after Locate.
public struct AskContext: Sendable, Hashable, Encodable {
    /// `[west, south, east, north]`; west > east when the view crosses the antimeridian.
    public var bbox: [Double]
    public var zoom: Int
    public var filters: Filters
    public var layers: Layers
    public var selection: Selection
    public var page: Page
    public var regions: [Region]
    /// `[longitude, latitude]`, only after the reader pressed Locate.
    public var location: [Double]?

    public struct Filters: Sendable, Hashable, Encodable {
        public var types: [String]
        public var minimumSeverity: String
        public var kinds: [String]
        /// "1h", "6h", "24h" or "7d"; nil for any time.
        public var window: String?
        public var includeResolved: Bool

        public init(types: [String], minimumSeverity: String, kinds: [String], window: String?, includeResolved: Bool) {
            self.types = types
            self.minimumSeverity = minimumSeverity
            self.kinds = kinds
            self.window = window
            self.includeResolved = includeResolved
        }
    }

    public struct Layers: Sendable, Hashable, Encodable {
        public var detections: Bool
        public var conflicts: Bool
        public var flights: Bool
        public var bases: Bool
        public var historic: Bool

        public init(detections: Bool, conflicts: Bool, flights: Bool, bases: Bool, historic: Bool) {
            self.detections = detections
            self.conflicts = conflicts
            self.flights = flights
            self.bases = bases
            self.historic = historic
        }
    }

    public struct Selection: Sendable, Hashable, Encodable {
        public var eventId: String?
        public var aircraftHex: String?

        public init(eventId: String?, aircraftHex: String?) {
            self.eventId = eventId
            self.aircraftHex = aircraftHex
        }
    }

    public struct Page: Sendable, Hashable, Encodable {
        /// The country whose summary is open.
        public var country: String?
        public var region: String?

        public init(country: String?, region: String?) {
            self.country = country
            self.region = region
        }
    }

    public struct Region: Sendable, Hashable, Encodable {
        public var name: String
        public var bbox: [Double]

        public init(name: String, bbox: [Double]) {
            self.name = name
            self.bbox = bbox
        }
    }

    public init(bbox: [Double], zoom: Int, filters: Filters, layers: Layers, selection: Selection, page: Page,
                regions: [Region] = [], location: [Double]? = nil) {
        self.bbox = bbox
        self.zoom = zoom
        self.filters = filters
        self.layers = layers
        self.selection = selection
        self.page = page
        self.regions = regions
        self.location = location
    }
}

/// One event of a turn's stream (docs/agent.md "Stream events"), decoded. Unknown events never
/// get here: the decoder drops them, so a newer server doesn't break an older app.
public enum AskEvent: Sendable, Hashable {
    /// The conversation this turn belongs to. Comes again after a failover, with a new id.
    case conversation(id: String, provider: String, model: String)
    case text(String)
    case tool(name: String, running: Bool)
    case action(AskAction)
    /// Another provider took over this turn.
    case failover(provider: String)
    /// Discard this turn's answer text so far; more may follow.
    case reset
    /// The turn ended. Citations are the events the answer is about.
    case done(citations: [UUID], provider: String)
    /// The turn ended with this message for the reader.
    case failed(code: String, message: String)
}

/// What Ask asks the app to do. It never round-trips: the app applies it, or ignores it.
public enum AskAction: Sendable, Hashable {
    case fit(GeoBox)
    case flyTo(Coordinate, zoom: Double?)
    case setFilters(AskFilterChange)
    case setLayer(AskLayer, on: Bool)
    case openEvent(UUID)
    case openCountry(iso2: String)
    /// Ring these events; cleared on the next turn or any map tap.
    case highlight([UUID])
}

public enum AskLayer: String, Sendable, Hashable, CaseIterable {
    case detections, conflicts, flights, bases, historic
}

/// `filters.set`: each nil field stays as it is.
public struct AskFilterChange: Sendable, Hashable {
    public var types: Set<HazardType>?
    public var minimumSeverity: Severity?
    public var kinds: Set<EventKind>?
    public var window: TimeInterval?
    public var includeResolved: Bool?

    public init(types: Set<HazardType>? = nil, minimumSeverity: Severity? = nil, kinds: Set<EventKind>? = nil,
                window: TimeInterval? = nil, includeResolved: Bool? = nil) {
        self.types = types
        self.minimumSeverity = minimumSeverity
        self.kinds = kinds
        self.window = window
        self.includeResolved = includeResolved
    }

    /// The query with this change made. Conflicts stay their own layer (ADR 27), and an empty
    /// set would show nothing at all, so either is dropped rather than applied.
    public func applied(to query: EventQuery) -> EventQuery {
        var q = query
        if let types {
            let hazards = types.intersection(HazardType.hazards)
            if !hazards.isEmpty { q.types = hazards }
        }
        if let minimumSeverity { q.minimumSeverity = minimumSeverity }
        if let kinds, !kinds.isEmpty { q.kinds = kinds }
        if let window { q.window = window }
        if let includeResolved { q.includeResolved = includeResolved }
        return q
    }
}

/// The wire names of the windows the filter sheet offers.
public enum AskWindow {
    public static let names: [String: TimeInterval] = ["1h": 3600, "6h": 6 * 3600, "24h": 24 * 3600, "7d": 7 * 86400]

    public static func name(of window: TimeInterval?) -> String? {
        guard let window else { return nil }
        return names.first { $0.value == window }?.key
    }
}

/// The server refused a turn before it started (docs/agent.md "Errors before the stream").
/// Never retried by the app: the reader sends again.
public struct AskRefusal: Error, Sendable, Hashable {
    public enum Reason: Sendable, Hashable {
        /// `agent_off`: no provider is on. Ask is hidden.
        case off
        /// `agent_resting`: the day's budget is spent, until 00:00 UTC.
        case resting
        /// `turn_running`: another turn from this network is still running.
        case turnRunning
        /// `turn_limit`: this network's hourly or daily turns are spent.
        case turnLimit
        /// `conversation_busy`: a turn is still running on this conversation.
        case busy
        /// `provider_off`: the chosen provider was turned off.
        case providerOff
        /// Anything else: a malformed request (a bug) or a code newer than the app.
        case other(code: String)

        public init(code: String) {
            switch code {
            case "agent_off": self = .off
            case "agent_resting": self = .resting
            case "turn_running": self = .turnRunning
            case "turn_limit": self = .turnLimit
            case "conversation_busy": self = .busy
            case "provider_off": self = .providerOff
            default: self = .other(code: code)
            }
        }
    }

    public var reason: Reason
    /// The server's own reason, for logs.
    public var detail: String?
    public var retryAfter: TimeInterval?

    public init(reason: Reason, detail: String? = nil, retryAfter: TimeInterval? = nil) {
        self.reason = reason
        self.detail = detail
        self.retryAfter = retryAfter
    }
}

extension AskRefusal: UserFacingError {
    public var userMessage: String {
        switch reason {
        case .off: "Ask is off right now."
        case .resting: "Ask is resting until midnight UTC."
        case .turnRunning, .busy: "Another answer is still being written. Wait for it, or stop it."
        case .turnLimit:
            if let retryAfter, retryAfter > 0 {
                "You’ve asked a lot recently. Try again \(Self.later(retryAfter))."
            } else {
                "You’ve asked a lot recently. Try again later."
            }
        case .providerOff: "That assistant isn’t available now. Start a new conversation."
        case .other: "Ask couldn’t take that question. Try again."
        }
    }

    static func later(_ seconds: TimeInterval) -> String {
        let minutes = Int((min(seconds, 7 * 86400) / 60).rounded(.up))
        if minutes < 2 { return "in a minute" }
        if minutes < 60 { return "in \(minutes) minutes" }
        let hours = Int((Double(minutes) / 60).rounded(.up))
        return hours == 1 ? "in an hour" : "in \(hours) hours"
    }
}
