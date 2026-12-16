import Foundation

/// How old a fact is, in the app's fixed wording: "12 min ago · 14:02 UTC" (DESIGN.md §2, §5).
public enum Freshness {
    /// Stale when the last update is older than three poll intervals (DECISIONS #8).
    public static func isStale(lastUpdate: Date, pollInterval: TimeInterval, now: Date = .now) -> Bool {
        now.timeIntervalSince(lastUpdate) > 3 * pollInterval
    }

    /// "now", "45 s ago", "12 min ago", "3 h ago", "2 d ago". Future dates read "in 12 min".
    public static func relative(_ date: Date, now: Date = .now) -> String {
        let delta = now.timeIntervalSince(date)
        let future = delta < 0
        let s = abs(delta)
        let text: String
        if s < 10 { return "now" }
        else if s < 60 { text = "\(Int(s)) s" }
        else if s < 3600 { text = "\(Int(s / 60)) min" }
        else if s < 86_400 { text = "\(Int(s / 3600)) h" }
        else { text = "\(Int(s / 86_400)) d" }
        return future ? "in \(text)" : "\(text) ago"
    }

    /// "15:02" on the device's clock, "14:02 UTC" in UTC: always 24-hour, as the web.
    public static func clock(_ date: Date, style: TimeStyle = .utc) -> String {
        let c = style.calendar.dateComponents([.hour, .minute], from: date)
        let time = String(format: "%02d:%02d", c.hour ?? 0, c.minute ?? 0)
        return style.showsUTC ? "\(time) UTC" : time
    }

    /// "13 Nov", the day in the style's zone: beside a clock time it must be the same zone's day.
    public static func day(_ date: Date, style: TimeStyle = .utc) -> String {
        let c = style.calendar.dateComponents([.day, .month], from: date)
        return "\(c.day ?? 1) \(months[(c.month ?? 1) - 1])"
    }

    /// "13 Nov, 14:20 UTC", or "13 Nov, 15:20" on the device's clock.
    public static func dayAndClock(_ date: Date, style: TimeStyle = .utc) -> String {
        "\(day(date, style: style)), \(clock(date, style: style))"
    }

    private static let months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]

    /// "12 min ago · 14:02 UTC", or "12 min ago · 15:02" on the device's clock.
    public static func label(_ date: Date, now: Date = .now, style: TimeStyle = .utc) -> String {
        "\(relative(date, now: now)) · \(clock(date, style: style))"
    }
}

/// Whose clock times are shown in (owner, 2026-12-16, after a visitor's comment; DESIGN §2): the
/// device's by default, with no suffix, or UTC, which keeps "UTC". Dates without a time, requests,
/// the replay step grid and the server's own words ("midnight UTC") stay in UTC whatever this says.
/// Formatters take it as a parameter, defaulting to UTC, so nothing global changes under a test.
public struct TimeStyle: Sendable, Hashable {
    public var zone: TimeZone
    public var showsUTC: Bool

    public static let utc = TimeStyle(zone: .gmt, showsUTC: true)

    /// The device's clock; `autoupdatingCurrent` follows travel and daylight saving.
    public static func local(_ zone: TimeZone = .autoupdatingCurrent) -> TimeStyle {
        TimeStyle(zone: zone, showsUTC: false)
    }

    var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = zone
        return calendar
    }
}

/// The choice as Settings stores it, under `ClockZone.key`. Local unless UTC was chosen.
public enum ClockZone: String, Sendable, CaseIterable {
    case local
    case utc

    public static let key = "shield.time"

    public var label: String {
        switch self {
        case .local: "Local time"
        case .utc: "UTC"
        }
    }

    public var style: TimeStyle { self == .utc ? .utc : .local() }
}
