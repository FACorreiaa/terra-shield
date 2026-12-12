import Foundation
import Observation

/// The events Ask's answers cite, for their rows: a citation is only an id (docs/agent.md
/// "Citations"). From the map when it has them, else from `GET /v1/events/{id}`; each id is
/// fetched once per conversation.
@Observable @MainActor
public final class AskCitations {
    public enum State: Sendable, Hashable {
        case loading
        case loaded(HazardEvent)
        /// Its source no longer publishes it.
        case gone
        case failed
    }

    public private(set) var states: [UUID: State] = [:]

    private let provider: any HazardEventProvider

    public init(provider: any HazardEventProvider) {
        self.provider = provider
    }

    /// Fills in `ids` not already known or loading. `known` is the map's copy, used first.
    public func resolve(_ ids: [UUID], known: (UUID) -> HazardEvent?) async {
        let missing = ids.filter { id in
            switch states[id] {
            case nil, .failed?: true
            default: false
            }
        }
        var fetching: [UUID] = []
        for id in missing {
            if let event = known(id) {
                states[id] = .loaded(event)
            } else {
                states[id] = .loading
                fetching.append(id)
            }
        }
        let provider = provider
        await withTaskGroup(of: (UUID, State).self) { group in
            for id in fetching {
                group.addTask {
                    do {
                        guard let detail = try await provider.detail(id: id) else { return (id, .gone) }
                        return (id, .loaded(detail.event))
                    } catch {
                        return (id, .failed)
                    }
                }
            }
            for await (id, state) in group where states[id] == .loading {
                states[id] = state
            }
        }
    }

    /// A new conversation: nothing cited yet.
    public func reset() {
        states = [:]
    }
}
