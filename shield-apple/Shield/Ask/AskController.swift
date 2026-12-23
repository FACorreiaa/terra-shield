import Foundation
import Observation
import ShieldCore

/// Ask in the app (DESIGN.md §10.9): the conversation, whether the panel is open, and the map moves
/// its actions leave for the map screen. Lives as long as the app, so a conversation lasts for this
/// launch however often the panel opens and closes.
@Observable @MainActor
final class AskController {
    /// A map move waiting for the map screen, which has the sheet's or inspector's room to frame in.
    struct Move: Identifiable, Equatable {
        let id = UUID()
        let move: AskMapMove
    }

    /// The "Filters changed · Undo" toast.
    struct Undo: Identifiable, Equatable {
        let id = UUID()
        let previous: EventQuery
        /// The filters Ask left: any other change means Undo no longer applies.
        let applied: EventQuery
    }

    let map: LiveMapModel
    /// Nil until `init` has finished: its `perform` needs `self`.
    @ObservationIgnored private(set) var model: AskModel!
    let citations: AskCitations

    private(set) var isOpen = false
    /// Moves not yet taken by the map screen, oldest first.
    private(set) var moves: [Move] = []
    private(set) var undo: Undo?
    /// The question being typed: kept while something stacks over the panel, and across closing.
    var draft = ""
    /// A question waiting for the reader's permission, and the providers its notice names. Held
    /// here, so it survives something stacking over the panel.
    struct Waiting: Identifiable, Equatable {
        let id = UUID()
        let question: String
        let providers: [AskProvider]
    }

    private(set) var waiting: Waiting?
    /// The event a citation or `event.open` is opening, so the panel says only its failure.
    var opening: UUID?

    init(service: any AskService, map: LiveMapModel, permission: AskPermission = AskPermission()) {
        self.map = map
        self.citations = AskCitations(provider: map.provider)
        self.model = AskModel(service: service, capabilities: map.askCapabilities, permission: permission) { [weak self] action in
            self?.perform(action)
        }
    }

    /// Ask is offered: on, resting or unreachable. Off hides it (DESIGN.md §10.9), and so does not
    /// knowing yet, so the button doesn't flash in and out at launch.
    var isOffered: Bool {
        switch model.status {
        case .on, .resting, .unreachable: true
        case .off, .unknown: false
        }
    }

    func open() {
        isOpen = true
        // `GET /v1/agent` each time: providers, limit and disclaimer may have changed.
        Task { await model.refresh() }
    }

    /// Closing stops a running answer; the conversation stays for the next open.
    func close() {
        model.stop()
        model.clearHighlight()
        waiting = nil
        isOpen = false
    }

    func toggle() {
        if isOpen { close() } else { open() }
    }

    /// Sends a question with what the map shows. `country` is the open overview, if any. Without
    /// the reader's permission the question waits, and this returns false: nothing went out.
    @discardableResult
    func send(_ text: String, country: String?) -> Bool {
        if model.needsPermission, let info = model.info {
            waiting = Waiting(question: text, providers: info.providers)
            return false
        }
        waiting = nil
        undo = nil
        opening = nil
        model.send(text, context: map.askContext(country: country))
        return true
    }

    /// "Continue": remembers the yes. The caller sends the question.
    func agree(to waiting: Waiting) {
        model.agree(to: waiting.providers)
        self.waiting = nil
    }

    /// "Not now": nothing was sent, and the next question asks again.
    func declinePermission() {
        waiting = nil
    }

    func startOver() async {
        opening = nil
        waiting = nil
        await model.startOver()
        // A question sent while the server cleared may already have cited events.
        if model.turns.isEmpty { citations.reset() }
    }

    func choose(provider: String?) async {
        await model.choose(provider: provider)
        if model.turns.isEmpty { citations.reset() }
    }

    /// The moves waiting, handed over once.
    func takeMoves() -> [Move] {
        guard !moves.isEmpty else { return [] }
        defer { moves = [] }
        return moves
    }

    func undoFilters() {
        guard let undo else { return }
        map.query = undo.previous
        self.undo = nil
    }

    func dismissUndo() {
        undo = nil
    }

    #if DEBUG
    /// Automation (`SHIELD_ASK_SIMULATE`): one action as if Ask had sent it, for those the local
    /// stub never sends. `filters`, `layer`, `country:PT`, `open:<event id>`, `fly` (Madrid, at
    /// today's zoom) or `fly:<zoom>`, which log the zoom before and after.
    func simulate(_ name: String) {
        let parts = name.split(separator: ":", maxSplits: 1).map(String.init)
        switch parts.first {
        case "filters": perform(.setFilters(AskFilterChange(types: [.earthquake], minimumSeverity: .moderate)))
        case "layer": perform(.setLayer(.conflicts, on: true))
        case "country" where parts.count == 2: perform(.openCountry(iso2: parts[1]))
        case "open" where parts.count == 2: if let id = UUID(uuidString: parts[1]) { perform(.openEvent(id)) }
        case "fly":
            print("SHIELD_ASK_SIMULATE zoom before", map.viewport.zoom, map.viewport.box.longitudeSpan)
            perform(.flyTo(Coordinate(latitude: 40.42, longitude: -3.70), zoom: parts.count == 2 ? Double(parts[1]) : nil))
            Task {
                try? await Task.sleep(for: .seconds(3))
                print("SHIELD_ASK_SIMULATE zoom after", map.viewport.zoom, map.viewport.box.longitudeSpan)
            }
        default: break
        }
    }
    #endif

    private func perform(_ action: AskAction) {
        switch map.perform(action) {
        case .filtersChanged(let previous)?:
            // A second change in the same answer undoes back to before the first.
            undo = Undo(previous: undo?.previous ?? previous, applied: map.query)
        case let move?:
            if case .openEvent(let id) = move { opening = id }
            moves.append(Move(move: move))
        case nil:
            break
        }
    }
}
