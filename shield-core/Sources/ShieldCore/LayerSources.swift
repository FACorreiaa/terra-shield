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

    /// The deaths behind the layer (ADR 46), a line each, in the web's words: at the places on the
    /// map, then those UCDP knows only by country, which belong to no marker and don't shrink as
    /// the map zooms in. "In Ukraine" is where people died; who they were is said only when the
    /// server names the forces. None without a total.
    public static func deathLines(_ deaths: ConflictDeaths?) -> [String] {
        guard let deaths else { return [] }
        var lines: [String] = []
        if deaths.placed > 0 {
            lines.append("\(about(deaths.placed)) \(deaths.placed == 1 ? "death" : "deaths") at mapped places")
        }
        let total = deaths.unplaced.reduce(0) { $0 + $1.deaths }
        guard let most = deaths.unplaced.first, total > 0 else { return lines }
        let many = "\(about(total)) \(deaths.placed > 0 ? "more" : total == 1 ? "death" : "deaths")"
        let country = Locale(identifier: "en").localizedString(forRegionCode: most.iso2) ?? most.iso2
        if deaths.unplaced.count == 1 {
            let whose = most.forces.map { ", \($0.deaths == total ? "all" : "mostly") \(losses(of: $0.country))" }
            lines.append("\(many) in \(country) with no exact place\(whose ?? "")")
        } else if let forces = most.forces, forces.deaths * 2 > total {
            lines.append("\(many) with no exact place, mostly \(losses(of: forces.country)) in \(country)")
        } else if most.deaths * 2 > total {
            lines.append("\(many) with no exact place, mostly in \(country)")
        } else {
            lines.append("\(many) in \(deaths.unplaced.count) countries with no exact place")
        }
        return lines
    }

    /// "documented": UCDP counts what it can document, and often one side's losses far better than the other's.
    private static func losses(of country: String) -> String { "documented losses of \(country)’s forces" }

    /// An estimate added up is no exact count: 1196 → "About 1,200", 544 → "About 540", 57 → "About 57".
    private static func about(_ count: Int) -> String {
        let step = count < 100 ? 1.0 : count < 1000 ? 10 : 100
        return "About " + Figures.number((Double(count) / step).rounded() * step)
    }
}

/// The best estimates behind a view of the conflicts layer, added up by the server (ADR 46).
/// `placed` and `unplaced` never hold the same death.
public struct ConflictDeaths: Sendable, Hashable {
    /// One country's deaths with no exact place.
    public struct InCountry: Sendable, Hashable {
        /// How many were the forces of another country's government: "Russia".
        public struct Forces: Sendable, Hashable {
            public let country: String
            public let deaths: Int

            public init(country: String, deaths: Int) {
                self.country = country
                self.deaths = deaths
            }
        }

        public let iso2: String
        public let deaths: Int
        /// Set when most of `deaths` were theirs; nil says nothing about who died.
        public let forces: Forces?

        public init(iso2: String, deaths: Int, forces: Forces? = nil) {
            self.iso2 = iso2
            self.deaths = deaths
            self.forces = forces
        }
    }

    /// Every event that matched, listed or not.
    public let placed: Int
    /// For each country in view, most first.
    public let unplaced: [InCountry]

    public init(placed: Int, unplaced: [InCountry]) {
        self.placed = placed
        self.unplaced = unplaced
    }
}
