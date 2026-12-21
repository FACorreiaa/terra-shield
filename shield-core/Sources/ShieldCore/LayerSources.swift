import Foundation

/// The source behind each opt-in layer, by its id in `/v1/sources`: an empty layer says why it is
/// empty from that source's state (`LiveMapModel.emptiness`).
public enum LayerSource {
    public static let conflicts = "ucdp"
    public static let ash = "vaac-washington"
    public static let detections = "firms"
    public static let historic = "wikidata-historic"
    public static let bases = "wikidata-bases"
    /// Front line changes (ADR 43): the layer exists only while `/v1/sources` lists it.
    public static let frontLine = "viina"
}

/// Why an opt-in layer shows nothing in view, in the web's words (VIEWS.md, agreed 2026-12-17).
/// Only an empty layer asks: one with rows keeps its count.
public enum LayerEmptiness: Sendable, Hashable {
    /// The server has never read the source: none here would be a claim it can't make.
    case noDataYet
    /// The source has gone stale (its last success is older than three poll intervals): the rows
    /// may have expired while nothing new came in, so none here would claim a quiet place.
    case noCurrentData
    /// The source is current and has nothing here.
    case noneInView

    /// "no data yet", "no current data" or "none in this view", as it follows "Layer · ".
    public var phrase: String {
        switch self {
        case .noDataYet: "no data yet"
        case .noCurrentData: "no current data"
        case .noneInView: "none in this view"
        }
    }

    /// The same, as a part of its own ("Satellite heat detections · No current data").
    public var sentence: String { phrase.prefix(1).uppercased() + phrase.dropFirst() }
}

/// The conflicts layer's key (ADR 27; VIEWS.md W6).
public enum ConflictLayer {
    public static let note = "Conflict data are monthly research estimates (UCDP), not live reports."

    /// "Armed conflicts, past 90 days · 12 in this view", or how it is loading or failed. `empty`:
    /// what an empty layer says, from UCDP's state.
    public static func headline(count: Int?, truncated: Bool, failed: Bool,
                                empty: LayerEmptiness = .noneInView) -> String {
        if failed { return "Armed conflicts didn’t load" }
        guard let count else { return "Armed conflicts · loading…" }
        if count == 0, empty != .noneInView { return "Armed conflicts · " + empty.phrase }
        let n = count == 0 ? "none in this view" : count == 1 ? "1 in this view" : "\(count) in this view"
        return "Armed conflicts, past 90 days · \(n)" + (truncated ? " · zoom in for all" : "")
    }
}
