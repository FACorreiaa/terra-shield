import Foundation
import Observation

/// State behind Ask (ADR 40, docs/agent.md): the conversation, the turn being written, and
/// whether Ask is on. Owns no UI, so the stream's rules are unit-tested here.
///
/// Rules:
/// - One turn at a time. Stop cancels it; the server rolls it back, so the next question
///   continues from the last finished answer.
/// - `reset` discards the turn's text so far, with or without a failover notice; text after it
///   appends as usual.
/// - A turn can end with no text ("Zoom to Lisbon" moves the map): that is an answer, not a failure.
/// - A conversation keeps the provider of its first turn. Another provider means a new conversation.
/// - Actions are handed to `perform` as they arrive. The app decides how; the model only keeps
///   the highlight, which ends with the turn's successor or a tap on the map.
@Observable @MainActor
public final class AskModel {
    public enum Status: Equatable, Sendable {
        case unknown
        case on(AskInfo)
        case off
        case resting
        /// `GET /v1/agent` failed (offline, or the server is down): try again later.
        case unreachable
    }

    public private(set) var status: Status = .unknown
    public private(set) var turns: [AskTurn] = []
    public private(set) var conversationID: String?
    /// The provider answering this conversation, once its first turn said so.
    public private(set) var conversationProvider: String?
    /// The provider a new conversation starts with; nil means the server's default.
    public private(set) var chosenProvider: String?
    /// Events the last answer pointed at, ringed on the map.
    public private(set) var highlighted: [UUID] = []

    public var info: AskInfo? {
        if case .on(let info) = status { info } else { nil }
    }

    public var isRunning: Bool { running != nil }

    /// The provider whose name the panel shows: the conversation's, else the chosen one, else the default.
    public var providerInUse: String? {
        conversationProvider ?? chosenProvider ?? info?.defaultProvider
    }

    private let service: any AskService
    private let capabilities: [AskCapability]
    private let perform: @MainActor (AskAction) -> Void
    private var running: Task<Void, Never>?

    /// - Parameters:
    ///   - capabilities: the actions `perform` applies. The server assumes each listed one was done.
    ///   - perform: applies an action to the app (map, filters, layers, detail).
    public init(service: any AskService, capabilities: [AskCapability],
                perform: @escaping @MainActor (AskAction) -> Void) {
        self.service = service
        self.capabilities = capabilities
        self.perform = perform
    }

    /// Asks the server whether Ask is on. Called when the panel opens; cheap.
    public func refresh() async {
        do {
            let availability = try await service.availability()
            switch availability {
            case .on(let info):
                status = .on(info)
                if let chosen = chosenProvider, !info.providers.contains(where: { $0.id == chosen }) {
                    chosenProvider = nil
                }
            case .off: status = .off
            case .resting: status = .resting
            }
        } catch {
            if !LoadFailure.isCancellation(error) { status = .unreachable }
        }
    }

    /// Picks the provider for the next conversation. Changing it mid-conversation starts a new one.
    public func choose(provider: String?) async {
        if conversationID != nil, (provider ?? info?.defaultProvider) != conversationProvider {
            await startOver()
        }
        chosenProvider = provider
    }

    /// Whether `text` can be sent now.
    public func canSend(_ text: String) -> Bool {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let info, !isRunning, !trimmed.isEmpty else { return false }
        return trimmed.count <= info.messageLimit
    }

    /// Sends one question with what the reader is looking at. Ignored while a turn runs.
    public func send(_ text: String, context: AskContext) {
        let message = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard canSend(message) else { return }
        highlighted = []
        let turn = AskTurn(question: message)
        turns.append(turn)
        let request = AskRequest(
            conversationID: conversationID,
            provider: conversationID == nil ? chosenProvider : nil,
            message: message, context: context, capabilities: capabilities
        )
        running = Task { [service] in
            await self.run(service.ask(request), turn: turn.id)
        }
    }

    /// Stops the turn being written. Its partial answer stays, marked as stopped.
    public func stop() {
        running?.cancel()
    }

    /// Clears the conversation here and on the server, after stopping a running turn (the server
    /// saves a new conversation's first turn only when it ends).
    public func startOver() async {
        if let running {
            running.cancel()
            await running.value
        }
        let id = conversationID
        turns = []
        conversationID = nil
        conversationProvider = nil
        highlighted = []
        if let id { try? await service.clear(conversation: id) }
    }

    /// A tap on the map clears the ring.
    public func clearHighlight() {
        highlighted = []
    }

    // MARK: The stream

    private func run(_ events: AsyncThrowingStream<AskEvent, any Error>, turn id: UUID) async {
        defer { running = nil }
        do {
            for try await event in events {
                apply(event, to: id)
                if turns.last(where: { $0.id == id })?.outcome != nil { return }
            }
            // The stream closed without `done` or `error`: the connection dropped, or Stop.
            finish(id, Task.isCancelled ? .stopped : .interrupted)
        } catch let refusal as AskRefusal {
            switch refusal.reason {
            case .off: status = .off
            case .resting: status = .resting
            default: break
            }
            finish(id, .refused(refusal))
        } catch {
            finish(id, LoadFailure.isCancellation(error) || Task.isCancelled ? .stopped : .unreachable(LoadFailure(error)))
        }
    }

    private func apply(_ event: AskEvent, to id: UUID) {
        switch event {
        case .conversation(let conversation, let provider, _):
            conversationID = conversation
            conversationProvider = provider
        case .text(let delta):
            update(id) { $0.answer += delta }
        case .reset:
            update(id) { $0.answer = "" }
        case .tool(let name, let running):
            update(id) { $0.lookingUp = running ? name : nil }
        case .failover(let provider):
            update(id) { $0.answeredBy = provider }
        case .action(let action):
            if case .highlight(let ids) = action { highlighted = ids }
            update(id) { $0.actions.append(action) }
            perform(action)
        case .done(let citations, let provider):
            conversationProvider = provider
            update(id) { $0.citations = citations }
            finish(id, .answered)
        case .failed(_, let message):
            finish(id, .failed(message))
        }
    }

    private func finish(_ id: UUID, _ outcome: AskTurn.Outcome) {
        update(id) { turn in
            guard turn.outcome == nil else { return }
            turn.outcome = outcome
            turn.lookingUp = nil
        }
    }

    private func update(_ id: UUID, _ change: (inout AskTurn) -> Void) {
        guard let i = turns.lastIndex(where: { $0.id == id }) else { return }
        change(&turns[i])
    }
}

/// One question and its answer.
public struct AskTurn: Identifiable, Sendable, Equatable {
    public enum Outcome: Equatable, Sendable {
        /// `done`. The answer may be empty when the turn only moved the map.
        case answered
        /// The reader pressed Stop.
        case stopped
        /// The stream closed before the turn ended.
        case interrupted
        /// The server ended the turn with this message (`error`).
        case failed(String)
        /// Refused before it started.
        case refused(AskRefusal)
        /// The request never reached Ask.
        case unreachable(LoadFailure)
    }

    public let id = UUID()
    public let question: String
    public var answer = ""
    /// The tool running now ("search_events"), for a progress line.
    public var lookingUp: String?
    /// The provider that took over after a failover.
    public var answeredBy: String?
    public var actions: [AskAction] = []
    public var citations: [UUID] = []
    /// Nil while the answer is being written.
    public var outcome: Outcome?

    public init(question: String) {
        self.question = question
    }
}
