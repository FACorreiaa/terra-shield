import Foundation

/// Replay (ADR 39): the map as it was at a past minute. A range is a fixed grid of frames in UTC, as
/// the web's, so everyone looking at the same days asks for the same minutes and the server's cache
/// answers.
public enum ReplayRange: String, CaseIterable, Identifiable, Sendable {
    case day, week, quarter

    public var id: Self { self }

    public var label: String {
        switch self {
        case .day: "24 h"
        case .week: "7 d"
        case .quarter: "90 d"
        }
    }

    /// Between two frames, in seconds.
    public var step: TimeInterval {
        switch self {
        case .day: 600
        case .week: 3600
        case .quarter: 6 * 3600
        }
    }

    /// One step in words, for the buttons: "1 hour earlier".
    public var stepWords: String {
        switch self {
        case .day: "10 minutes"
        case .week: "1 hour"
        case .quarter: "6 hours"
        }
    }

    /// Steps from the oldest frame to the newest. 90 days stops two steps short: the server refuses
    /// older, and the edge moves while the bar is open.
    public var steps: Int {
        switch self {
        case .day: 144
        case .week: 168
        case .quarter: 358
        }
    }

    func newestFrame(_ now: Date) -> Date {
        Date(timeIntervalSince1970: (now.timeIntervalSince1970 / step).rounded(.down) * step)
    }
}

/// Where the time bar stands: `position` counts steps from the range's oldest frame, 0, to its newest.
public struct ReplayPosition: Sendable, Hashable {
    public let range: ReplayRange
    /// The newest frame: it moves only with `current(now:)`, so positions hold still under a finger.
    public let newest: Date
    public let position: Int

    init(range: ReplayRange, newest: Date, position: Int) {
        self.range = range
        self.newest = newest
        self.position = min(range.steps, max(0, position))
    }

    /// Opens on the last 7 days, at the newest frame.
    static func start(now: Date) -> ReplayPosition {
        ReplayPosition(range: .week, newest: ReplayRange.week.newestFrame(now), position: ReplayRange.week.steps)
    }

    /// The minute it stands for.
    public var at: Date { newest.addingTimeInterval(-Double(range.steps - position) * range.step) }

    public var isOldest: Bool { position == 0 }
    public var isNewest: Bool { position == range.steps }

    func moved(to position: Int) -> ReplayPosition {
        ReplayPosition(range: range, newest: newest, position: position)
    }

    /// Another range, at the frame nearest the one shown, or its oldest when that is further back.
    func with(_ range: ReplayRange, now: Date) -> ReplayPosition {
        let newest = range.newestFrame(now)
        let back = (newest.timeIntervalSince(at) / range.step).rounded()
        return ReplayPosition(range: range, newest: newest, position: range.steps - Int(back))
    }

    /// The same time on a grid that ends now. A bar open for hours would otherwise end where it
    /// began, and its oldest frames fall past 90 days.
    func current(now: Date) -> ReplayPosition {
        range.newestFrame(now) == newest ? self : with(range, now: now)
    }
}

/// One replayed answer: the events as they were at `asOf`, the minute the server says it shows.
public struct ReplayFrame: Sendable, Hashable {
    public let snapshot: MapSnapshot
    public let asOf: Date
    /// The first minute Shield has a record of, while that is less than 90 days back (ADR 39).
    public let recordedSince: Date?

    public init(snapshot: MapSnapshot, asOf: Date, recordedSince: Date? = nil) {
        self.snapshot = snapshot
        self.asOf = asOf
        self.recordedSince = recordedSince
    }

    /// Shield wasn't recording yet: the empty frame says nothing about what was active.
    public var isBeforeRecord: Bool { recordedSince.map { asOf < $0 } ?? false }
}

/// The server refused the minute itself.
public enum ReplayRefusal: Error, Equatable, UserFacingError {
    /// More than 90 days back.
    case tooOld
    /// Ahead of the server's clock: this device's runs fast.
    case future

    public var userMessage: String {
        switch self {
        case .tooOld: "Replay goes back 90 days."
        case .future: "Something went wrong loading this time."
        }
    }
}

/// Replay's words, the web's verbatim (VIEWS.md W10, part 3).
public enum ReplayWords {
    public static let areasNote = "Areas are shown as they are now."
    public static let filtersNote = "Replay lists the events that were active then. "
        + "Resolved events and the heat layer are on the live map."
    public static let severityThen = "Its severity then. The rest of this page is as it is now."
    public static let pageIsToday = "This page shows the event as it is now."
    /// The frame's own copy, while today's could not be loaded.
    public static let pageIsThen = "This page shows the event as it was then. Today’s didn’t load."

    /// "1 Dec, 14:00 UTC".
    public static func time(_ at: Date) -> String {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .gmt
        let c = calendar.dateComponents([.day, .month], from: at)
        let months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
        return "\(c.day ?? 1) \(months[(c.month ?? 1) - 1]), \(Freshness.utcClock(at))"
    }

    /// Before Shield's record: "Aegis Terra has no record of 6 Dec, 14:00 UTC. It began recording on
    /// 13 Dec, 11:25 UTC." (agreed with the web, VIEWS.md W10 part 3).
    public static func noRecord(at: Date, since: Date) -> String {
        "Aegis Terra has no record of \(time(at)). It began recording on \(time(since))."
    }

    /// The bar's line, in place of `areasNote`, while it stands before the record.
    public static func noRecordBefore(_ since: Date) -> String { "No record before \(time(since))." }

    /// The one-row bar's, in place of how long ago.
    public static let noRecordShort = "No record"

    /// "No active events in this view from covered sources at 1 Dec, 14:00 UTC."
    public static func empty(at: Date) -> String {
        "No active events in this view from covered sources at \(time(at))."
    }

    /// The status while replaying: dated by the frame on the map, never by the slider, so it changes
    /// when the map does.
    static func status(asOf: Date?, phase: LiveMapModel.Phase) -> String {
        if case .failed(.offline) = phase { return asOf.map { "Offline · \(time($0))" } ?? "Offline" }
        if let asOf { return "Replay · \(time(asOf))" }
        return phase == .loading ? "Loading replay…" : "Replay · no data yet"
    }
}

extension EventQuery {
    /// The filters that count in replay. Every event it lists was active then, so the resolved
    /// switch and its window mean nothing there.
    public var inReplay: EventQuery { removing(.status).removing(.window) }

    /// Reset, in replay: type, severity and kind only. The rest is the live map's, and comes back
    /// with it as it was.
    var resetInReplay: EventQuery { removing(.types).removing(.severity).removing(.kinds) }
}

/// The selected event in the frame the map shows, for the note at the top of its page: the page
/// itself is today's.
public struct ReplayedEvent: Sendable, Hashable {
    public let asOf: Date
    /// As it was then; nil when the frame doesn't list it (in a cluster, filtered out, not begun).
    public let event: HazardEvent?
    /// Today's page didn't load, so the frame's copy stands in for it.
    public let pageIsThen: Bool
}
