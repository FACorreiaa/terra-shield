import Foundation

/// One country at a glance, for the Watched-country widget (docs/widgets.md, W1): the highest
/// severity active and how many at it, the active count, the two most severe events, whether
/// official warnings cover the country, and when the server answered. From the country
/// summary, which leaves conflicts out (they are monthly estimates, never live).
/// Codable so the widget can keep its last good answer between reloads.
public struct CountryGlance: Codable, Sendable, Hashable {
    public struct Line: Codable, Sendable, Hashable {
        public var title: String
        public var severity: Severity
        public var kind: EventKind
    }

    public var iso2: String
    public var name: String
    public var active: Int
    /// The highest severity among the active events; nil when nothing is active.
    public var highest: Severity?
    /// How many active events are at `highest`.
    public var highestCount: Int
    public var top: [Line]
    public var officialWarnings: Bool
    public var generatedAt: Date

    public init(_ summary: CountrySummary) {
        iso2 = summary.country.iso2
        name = summary.country.name
        var bySeverity: [Severity: Int] = [:]
        for c in summary.counts where c.count > 0 { bySeverity[c.severity, default: 0] += c.count }
        highest = bySeverity.keys.max()
        highestCount = highest.flatMap { bySeverity[$0] } ?? 0
        active = max(summary.country.activeEvents, bySeverity.values.reduce(0, +))
        top = summary.events.prefix(2).map { Line(title: $0.title, severity: $0.severity, kind: $0.kind) }
        officialWarnings = summary.coverage.officialWarnings
        generatedAt = summary.generatedAt
    }

    /// "3 severe · 11 active", or "Nothing active".
    public var headline: String {
        guard let highest, active > 0 else { return "Nothing active" }
        return "\(highestCount) \(highest.rawValue) · \(active) active"
    }

    /// Limited coverage is said: the absence of data is not safety (ADR 7).
    public var coverageLine: String {
        officialWarnings ? "Official warnings cover \(name)" : "Limited coverage: no official warnings"
    }
}

/// What the Watched-country widget shows.
public enum CountryWidgetContent: Sendable, Hashable {
    /// No country chosen yet.
    case chooseCountry
    /// The build has no API host (Beta and Release until the web launch, ADR 22). Never sample data.
    case noAPI
    /// An answer; `refreshFailed` when it is the last good one because the latest fetch failed.
    case glance(CountryGlance, refreshFailed: Bool)
    /// The API doesn't know the country.
    case unknownCountry
    /// No answer yet, and the fetch failed.
    case unavailable

    /// The outcome of one fetch.
    public enum Fetch: Sendable, Hashable {
        case answered(CountryGlance)
        case unknownCountry
        case failed
    }

    /// `lastGood` is the widget's stored answer; it stands in for a failed fetch only when it
    /// is for the same country.
    public static func resolve(iso2: String?, apiConfigured: Bool, fetched: Fetch?,
                               lastGood: CountryGlance?) -> CountryWidgetContent {
        guard let iso2 else { return .chooseCountry }
        guard apiConfigured else { return .noAPI }
        switch fetched {
        case .answered(let glance):
            return .glance(glance, refreshFailed: false)
        case .unknownCountry:
            return .unknownCountry
        case .failed, nil:
            if let lastGood, lastGood.iso2 == iso2 { return .glance(lastGood, refreshFailed: true) }
            return .unavailable
        }
    }
}
