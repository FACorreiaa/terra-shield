import Foundation

/// The source behind each opt-in layer, by its id in `/v1/sources`: while the server has never read
/// it, an empty layer reads "no data yet" (`LiveMapModel.neverLoaded`).
public enum LayerSource {
    public static let conflicts = "ucdp"
    public static let ash = "vaac-washington"
    public static let detections = "firms"
    public static let historic = "wikidata-historic"
    public static let bases = "wikidata-bases"
}

/// The conflicts layer's key (ADR 27; VIEWS.md W6).
public enum ConflictLayer {
    public static let note = "Conflict data are monthly research estimates (UCDP), not live reports."

    /// "Armed conflicts, past 90 days · 12 in this view", or how it is loading or failed. `noData`:
    /// the server has never read UCDP, so none here would be a claim it can't make.
    public static func headline(count: Int?, truncated: Bool, failed: Bool, noData: Bool = false) -> String {
        if failed { return "Armed conflicts didn’t load" }
        guard let count else { return "Armed conflicts · loading…" }
        if count == 0, noData { return "Armed conflicts · no data yet" }
        let n = count == 0 ? "none in this view" : count == 1 ? "1 in this view" : "\(count) in this view"
        return "Armed conflicts, past 90 days · \(n)" + (truncated ? " · zoom in for all" : "")
    }
}
