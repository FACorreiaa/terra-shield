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
/// - The server saves a turn only when it completes, so a conversation id is kept only from a turn
///   that ended with `done`. After a stopped or failed turn the next question goes with the last
///   saved id (none for a first turn, which sends the chosen provider again).
/// - Nothing is sent until the reader has agreed to every provider that is on (`AskPermission`).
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
    /// The disclaimer shown next to every answer. Kept when Ask goes off or resting, so answers
    /// already on screen keep it.
    public private(set) var disclaimer: String?

    public var info: AskInfo? {
        if case .on(let info) = status { info } else { nil }
    }

    public var isRunning: Bool { running != nil }

    /// The provider whose name the panel shows: the conversation's, else the chosen one, else the default.
    public var providerInUse: String? {
        conversationProvider ?? chosenProvider ?? info?.defaultProvider
    }

    /// The providers the reader agreed to send questions to.
    private var agreedProviders: Set<String>

    /// Whether the reader has still to agree before a question goes out: a provider that is on is
    /// not among those they agreed to.
    public var needsPermission: Bool {
        guard let info else { return false }
        return !info.providers.allSatisfy { agreedProviders.contains($0.id) }
    }

    private let permission: AskPermission
    private let service: any AskService
    private let capabilities: [AskCapability]
    private let perform: @MainActor (AskAction) -> Void
    private var running: Task<Void, Never>?
    /// The conversation a running turn announced; saved by the server only when the turn completes.
    private var announced: String?
    /// What `conversationProvider` was before the running turn, restored if the turn isn't saved.
    private var providerBefore: String?
    /// True while `startOver` waits on the running turn (not on the server's clear): nothing is
    /// sent in that window.
    private var startingOver = false

    /// - Parameters:
    ///   - capabilities: the actions `perform` applies. The server assumes each listed one was done.
    ///   - permission: where the reader's agreement is kept.
    ///   - perform: applies an action to the app (map, filters, layers, detail).
    public init(service: any AskService, capabilities: [AskCapability], permission: AskPermission,
                perform: @escaping @MainActor (AskAction) -> Void) {
        self.service = service
        self.capabilities = capabilities
        self.permission = permission
        self.agreedProviders = permission.agreed
        self.perform = perform
    }

    /// Asks the server whether Ask is on. Called when the panel opens; cheap.
    public func refresh() async {
        do {
            let availability = try await service.availability()
            switch availability {
            case .on(let info):
                status = .on(info)
                disclaimer = info.disclaimer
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
        // A running first turn is establishing a conversation on the provider it was sent with.
        let startsOver = (conversationID != nil || isRunning) && (provider ?? info?.defaultProvider) != providerInUse
        // Set first: a question sent while the old conversation is being cleared goes to the new provider.
        chosenProvider = provider
        if startsOver { await startOver() }
    }

    /// Whether `text` can be sent now.
    public func canSend(_ text: String) -> Bool {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let info, !isRunning, !startingOver, !trimmed.isEmpty else { return false }
        // The server counts code points, not what reads as one character (a family emoji is 7).
        return trimmed.unicodeScalars.count <= info.messageLimit
    }

    /// The reader agreed to the providers named in the notice they read, and only to those: one
    /// switched on since then is asked about again.
    public func agree(to providers: [AskProvider]) {
        permission.agree(to: providers.map(\.id))
        agreedProviders = permission.agreed
    }

    /// Sends one question with what the reader is looking at. Ignored while a turn runs, and
    /// until the reader has agreed (`needsPermission`).
    public func send(_ text: String, context: AskContext) {
        let message = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard canSend(message), !needsPermission else { return }
        highlighted = []
        let turn = AskTurn(question: message)
        turns.append(turn)
        announced = nil
        providerBefore = conversationProvider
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
        startingOver = true
        // A turn that completed just as it was stopped may have been saved under the id it
        // announced: clear that one too. Clearing an unknown id is harmless. Read before the
        // cancel: nothing is applied after it, and the turn forgets the id as it ends.
        let pending = announced
        if let running {
            running.cancel()
            await running.value
        }
        let ids = Set([conversationID, pending].compactMap { $0 })
        turns = []
        conversationID = nil
        conversationProvider = nil
        announced = nil
        highlighted = []
        // Cleared here: the reader can ask again while the server forgets the old conversation.
        startingOver = false
        for id in ids.sorted() { try? await service.clear(conversation: id) }
    }

    /// A tap on the map clears the ring.
    public func clearHighlight() {
        highlighted = []
    }

    // MARK: The stream

    private func run(_ events: AsyncThrowingStream<AskEvent, any Error>, turn id: UUID) async {
        defer {
            running = nil
            if turns.last(where: { $0.id == id })?.outcome != .answered { conversationProvider = providerBefore }
            announced = nil
        }
        var started = false
        do {
            for try await event in events {
                // A stopped stream still hands out what it had buffered: apply none of it.
                if Task.isCancelled { break }
                started = true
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
            if LoadFailure.isCancellation(error) || Task.isCancelled {
                finish(id, .stopped)
            } else {
                // Once Ask has answered anything, a dropped connection cut the turn short.
                finish(id, started ? .interrupted : .unreachable(LoadFailure(error)))
            }
        }
    }

    private func apply(_ event: AskEvent, to id: UUID) {
        switch event {
        case .conversation(let conversation, let provider, _):
            announced = conversation
            conversationProvider = provider
        case .text(let delta):
            update(id) { $0.answer += delta }
        case .reset:
            update(id) { $0.answer = "" }
        case .tool(let name, let running):
            update(id) { turn in
                if running { turn.tools.append(name) } else if let i = turn.tools.firstIndex(of: name) { turn.tools.remove(at: i) }
            }
        case .failover(let provider):
            update(id) { $0.answeredBy = provider }
        case .action(let action):
            if case .highlight(let ids) = action { highlighted = ids }
            update(id) { $0.actions.append(action) }
            perform(action)
        case .done(let citations, let provider):
            if let announced { conversationID = announced }
            // An unreadable done carries no provider: keep the one the conversation announced.
            if !provider.isEmpty { conversationProvider = provider }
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
            turn.tools = []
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
    /// The tool running now ("search_events"), for a progress line. Several can run at once.
    public var lookingUp: String? { tools.last }
    var tools: [String] = []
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
