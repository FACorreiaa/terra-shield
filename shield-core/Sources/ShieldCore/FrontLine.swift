import Foundation

// Front line changes (Ukraine), ADR 43: VIINA's daily control of populated places, as words and
// codes. Spec: docs/superpowers/specs/2026-12-17-front-line-changes-design.md (basis §6.0); the
// words are the web's, word for word (VIEWS.md build item 12, DESIGN.md §10.10). Only "changed
// hands", "to Russia", "to Ukraine" and "contested"; never a word that takes a side or overclaims.

/// Who held a place on a day, as `GET /v1/front-line` codes it in `holds`.
public enum FrontHold: Character, Sendable, Hashable {
    /// Both maps say Russia.
    case russia = "R"
    /// Either map says contested, or the two differ.
    case contested = "C"
    /// Both maps say Ukraine: drawn with no fill.
    case ukraine = "U"
}

/// Which way a place changed hands. Neither map moved a place to or from contested in 2026, so
/// there is no "now contested" (spec §6.2).
public enum FrontDirection: String, Sendable, Hashable, CaseIterable {
    case toRussia, toUkraine

    /// "To Russia", the detail's group heading and the area row's lead.
    public var label: String {
        switch self {
        case .toRussia: "To Russia"
        case .toUkraine: "To Ukraine"
        }
    }
}

/// One published day: a date VIINA published, never a calendar day it skipped.
public struct FrontDay: Sendable, Hashable, Identifiable {
    /// `YYYY-MM-DD`: a date, not an instant, so no time zone may move it.
    public var date: String
    /// GeoNames ids of the places that moved that day: both DeepStateMap and UAControlMap moved.
    public var toRussia: [Int64]
    public var toUkraine: [Int64]
    /// The geodesic area of those places' cells, unrounded: an estimate (spec §6.5).
    public var areaToRussia: Double
    public var areaToUkraine: Double

    public var id: String { date }

    public init(date: String, toRussia: [Int64], toUkraine: [Int64], areaToRussia: Double, areaToUkraine: Double) {
        self.date = date
        self.toRussia = toRussia
        self.toUkraine = toUkraine
        self.areaToRussia = areaToRussia
        self.areaToUkraine = areaToUkraine
    }

    public func places(_ direction: FrontDirection) -> [Int64] {
        switch direction {
        case .toRussia: toRussia
        case .toUkraine: toUkraine
        }
    }

    public func area(_ direction: FrontDirection) -> Double {
        switch direction {
        case .toRussia: areaToRussia
        case .toUkraine: areaToUkraine
        }
    }

    /// Both directions together: what the headline counts.
    public var changedCount: Int { toRussia.count + toUkraine.count }
}

/// What the layer owes VIINA (ODbL 1.0) and GeoNames (CC BY 4.0), from the server.
public struct FrontAttribution: Sendable, Hashable {
    /// The ODbL notice; shown with the layer and in the detail, as a link to the licence.
    public var notice: String
    public var licenseURL: URL
    /// VIINA's own citation, which overrides the ODbL's rules (its README).
    public var citation: String
    public var sourceURL: URL
    /// "Built from DeepStateMap and UAControlMap".
    public var uses: String
    /// "Place names: GeoNames (CC BY 4.0)"; nil when the server sends none.
    public var namesCredit: String?

    public init(notice: String, licenseURL: URL, citation: String, sourceURL: URL, uses: String,
                namesCredit: String?) {
        self.notice = notice
        self.licenseURL = licenseURL
        self.citation = citation
        self.sourceURL = sourceURL
        self.uses = uses
        self.namesCredit = namesCredit.flatMap { $0.isEmpty ? nil : $0 }
    }
}

/// `GET /v1/front-line`: the last seven published days, oldest first.
public struct FrontWeek: Sendable, Hashable {
    /// VIINA's release the window was computed from.
    public var version: String
    /// Oldest first, at most seven.
    public var days: [FrontDay]
    /// One code per day, aligned with `days`. A place not here was held by Ukraine every day.
    public var holds: [Int64: String]
    /// Where the places' cells are: content-addressed, so the same path is the same file.
    public var shapesPath: String
    public var attribution: FrontAttribution

    /// Keeps each well-formed `holds` row; nil when every row is malformed, since a map showing
    /// nothing held would then be wrong rather than empty. One bad row never costs the others.
    public init?(version: String, days: [FrontDay], rawHolds: [String: String], shapesPath: String,
                 attribution: FrontAttribution) {
        // A day is a date as written: anything else would print as is.
        guard days.allSatisfy({ Self.isDate($0.date) }) else { return nil }
        var kept: [Int64: String] = [:]
        for (key, codes) in rawHolds {
            guard let id = Self.placeID(key), codes.count == days.count,
                  codes.allSatisfy({ FrontHold(rawValue: $0) != nil }) else { continue }
            kept[id] = codes
        }
        if kept.isEmpty, !rawHolds.isEmpty { return nil }
        self.version = version
        self.days = days
        self.holds = kept
        self.shapesPath = shapesPath
        self.attribution = attribution
    }

    /// `YYYY-MM-DD`, as the server writes a published date.
    static func isDate(_ text: String) -> Bool {
        let parts = text.split(separator: "-", omittingEmptySubsequences: false)
        return parts.count == 3 && zip(parts, [4, 2, 2]).allSatisfy { part, length in
            part.count == length && part.allSatisfy { $0.isASCII && $0.isNumber }
        }
    }

    /// Digits only: `holds` keys are GeoNames ids as strings.
    private static func placeID(_ key: String) -> Int64? {
        guard !key.isEmpty, key.allSatisfy(\.isASCII), key.allSatisfy(\.isNumber) else { return nil }
        return Int64(key)
    }

    /// Who held `id` on day `day`; a place not listed was held by Ukraine.
    public func hold(_ id: Int64, on day: Int) -> FrontHold {
        guard let codes = holds[id], day >= 0, day < codes.count else { return .ukraine }
        return FrontHold(rawValue: codes[codes.index(codes.startIndex, offsetBy: day)]) ?? .ukraine
    }

    /// Which way `id` changed hands on day `day`, if it did.
    public func change(_ id: Int64, on day: Int) -> FrontDirection? {
        guard days.indices.contains(day) else { return nil }
        return FrontDirection.allCases.first { days[day].places($0).contains(id) }
    }

    /// The week names at least one place: held by Russia or contested on some day, or changed hands.
    public var namesPlaces: Bool {
        !holds.isEmpty || days.contains { $0.changedCount > 0 }
    }

    /// The index of `date` in `days`, else the newest day's; nil for an empty week. A date, so a
    /// new week keeps the same day.
    public func dayIndex(of date: String?) -> Int? {
        if let date, let found = days.firstIndex(where: { $0.date == date }) { return found }
        return days.isEmpty ? nil : days.count - 1
    }

    public func contains(day date: String) -> Bool {
        days.contains { $0.date == date }
    }
}

/// The front line layer's words (VIEWS.md build item 12).
public enum FrontLineWords {
    public static let layerName = "Front line changes (Ukraine)"
    static let placesNotLines = "Places, not exact front lines."
    /// Always visible with the layer (spec §6.2).
    public static let fixedLine = "\(placesNotLines) About one day behind."
    public static let heldLabel = "Held by Russia"
    /// The hatched swatch: a place the two maps disagree on is drawn as contested.
    public static let contestedLabel = "Contested, or the two maps differ"
    public static let toRussiaLabel = "Changed to Russia"
    public static let toUkraineLabel = "Changed to Ukraine"
    /// Always directly under the area rows (spec §6.5).
    public static let areaNote =
        "Area is the land closest to each place that changed, not ground held. Rural places cover more land, so one village can count for tens of km²."
    public static let sourceLine =
        "Daily control by place, from the DeepStateMap and UAControlMap maps as coded by VIINA (Georgetown University). A place counts as changed only when both maps show it. About one day behind. Places, not exact front lines."
    public static let revisionNote =
        "VIINA's sources sometimes correct earlier days, so a change can be a correction rather than a move on the ground."
    public static let unnamedPlace = "Unnamed place"
    /// A group's rows while the cells load (web #178).
    public static let loadingPlaceNames = "Loading place names…"
    public static let retry = "Retry"
    public static let quietDay = "No places changed hands"
    public static let roughArea = "Rough area"
    public static let sourceLink = "VIINA on GitHub"
    /// The detail's kicker and the Mac card's title.
    public static let section = "Front line changes"
    public static let sliderLabel = "Front line day"
    public static let sliderGroup = "Front line days"
    public static let earlier = "A day earlier"
    public static let later = "A day later"

    /// The key's first line: the layer's name, or what is wrong with it.
    public static func keyTitle(failed: Bool, notYet: Bool, loading: Bool, stale: Bool) -> String {
        if failed { return "Front line changes didn’t load" }
        if notYet { return "Front line changes · no data yet" }
        if loading { return "Front line changes · loading…" }
        if stale { return "Front line changes · no current data" }
        return layerName
    }

    private static let months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
                                 "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]

    /// "15 Dec": a published date, read as written, which no time zone or clock setting may move.
    public static func dayLabel(_ date: String) -> String {
        let parts = date.split(separator: "-")
        guard parts.count == 3, let month = Int(parts[1]), let day = Int(parts[2]),
              months.indices.contains(month - 1) else { return date }
        return "\(day) \(months[month - 1])"
    }

    /// "Changed hands, 15 Dec": the detail's title.
    public static func detailTitle(_ day: FrontDay) -> String {
        "Changed hands, \(dayLabel(day.date))"
    }

    /// The daily headline: places only, never area (owner, 2026-12-16). `detail` is nil on a day
    /// without a change, whose title says so.
    public static func headline(_ day: FrontDay) -> (title: String, detail: String?) {
        let asOf = "as of \(dayLabel(day.date)), VIINA"
        let changed = day.changedCount
        guard changed > 0 else { return ("No places changed hands · \(asOf)", nil) }
        var parts: [String] = []
        if !day.toRussia.isEmpty { parts.append("\(day.toRussia.count) to Russia") }
        if !day.toUkraine.isEmpty { parts.append("\(day.toUkraine.count) to Ukraine") }
        parts.append(asOf)
        let places = changed == 1 ? "1 place" : "\(changed) places"
        return ("\(places) changed hands", parts.joined(separator: " · "))
    }

    /// "To Russia · 5": a group heading in the detail.
    public static func groupHeading(_ direction: FrontDirection, count: Int) -> String {
        "\(direction.label) · \(count)"
    }

    private static let areaStep = 10.0

    /// "≈ 40 km²", rounded to 10; "under 10 km²"; nil when no land changed that way.
    public static func areaWords(_ km2: Double) -> String? {
        guard km2 > 0 else { return nil }
        guard km2 >= areaStep else { return "under 10 km²" }
        let rounded = Int((km2 / areaStep).rounded() * areaStep)
        return "≈ \(rounded.formatted(.number.locale(Locale(identifier: "en_US")))) km²"
    }

    /// The day's "Rough area" rows ("To Russia ≈ 40 km²"); none on a day without area.
    public static func areaRows(_ day: FrontDay) -> [String] {
        FrontDirection.allCases.compactMap { direction in
            areaWords(day.area(direction)).map { "\(direction.label) \($0)" }
        }
    }

    /// VIINA publishes about daily; past this many days without a new one, the line says so.
    static let silentDays = 3

    /// The always-visible line. It says VIINA has gone quiet only when the server marks `viina`
    /// stale and the newest day is over three days before `now`: a wrong device clock alone, or a
    /// failed poll alone, can't make that claim.
    public static func ageLine(_ week: FrontWeek?, now: Date, stale: Bool) -> String {
        guard stale, let newest = week?.days.last, let published = utcMidnight(newest.date) else { return fixedLine }
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        let today = utc.startOfDay(for: now)
        let age = today.timeIntervalSince(published) / 86_400
        return age > Double(silentDays)
            ? "\(placesNotLines) VIINA has not published since \(dayLabel(newest.date))."
            : fixedLine
    }

    private static func utcMidnight(_ date: String) -> Date? {
        try? Date("\(date)T00:00:00Z", strategy: .iso8601)
    }
}

// MARK: - The places' cells

/// One populated place's cell, from the shapes file (`/v1/front-line/shapes/…`).
public struct FrontPlace: Sendable, Hashable, Identifiable {
    /// The GeoNames id.
    public var id: Int64
    /// Its GeoNames name; empty when the file has none ("Unnamed place").
    public var name: String
    /// Polygons, each its rings (outer first), each ring its points.
    public var polygons: [[[Coordinate]]]
    /// The cell's extent, for culling and for framing it on the map.
    public var box: GeoBox

    public init(id: Int64, name: String, polygons: [[[Coordinate]]]) {
        self.id = id
        self.name = name
        self.polygons = polygons
        var minLon = 180.0, minLat = 90.0, maxLon = -180.0, maxLat = -90.0
        for point in polygons.lazy.compactMap(\.first).joined() {
            minLon = min(minLon, point.longitude); maxLon = max(maxLon, point.longitude)
            minLat = min(minLat, point.latitude); maxLat = max(maxLat, point.latitude)
        }
        box = GeoBox(minLongitude: minLon, minLatitude: minLat, maxLongitude: maxLon, maxLatitude: maxLat)
    }

    /// The name as the detail shows it.
    public var displayName: String { name.isEmpty ? FrontLineWords.unnamedPlace : name }
}

/// Every cell the week can draw, by GeoNames id: decoded once per shapes file.
public struct FrontPlaces: Sendable, Hashable {
    public var byID: [Int64: FrontPlace]

    public init(_ places: [FrontPlace]) {
        byID = Dictionary(places.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
    }

    /// Reads the GeoJSON FeatureCollection the server sends: each feature's `id` is the place's
    /// GeoNames id, `properties.name` its name, its geometry a Polygon or MultiPolygon. A feature
    /// it can't read (no numeric id, another geometry) is skipped; a body that isn't a
    /// FeatureCollection throws.
    public static func decode(_ data: Data) throws -> FrontPlaces {
        let file = try JSONDecoder().decode(ShapesFile.self, from: data)
        guard file.type == "FeatureCollection" else { throw ShapesFile.NotACollection() }
        return FrontPlaces(file.features.compactMap { $0.place })
    }
}

/// The few fields of the shapes file this app reads, decoded straight from bytes: a multi-MB
/// file through a generic JSON tree would hold the main thread for seconds.
private struct ShapesFile: Decodable {
    struct NotACollection: Error {}

    struct Feature: Decodable {
        var place: FrontPlace?

        private enum Keys: String, CodingKey { case id, properties, geometry }
        private enum PropertyKeys: String, CodingKey { case name }
        private enum GeometryKeys: String, CodingKey { case type, coordinates }

        init(from decoder: any Decoder) throws {
            let c = try decoder.container(keyedBy: Keys.self)
            guard let id = try? c.decode(Int64.self, forKey: .id) else { return }
            let name = (try? c.nestedContainer(keyedBy: PropertyKeys.self, forKey: .properties)
                .decodeIfPresent(String.self, forKey: .name)) ?? nil
            guard let geometry = try? c.nestedContainer(keyedBy: GeometryKeys.self, forKey: .geometry) else { return }
            let polygons: [[[[Double]]]]
            switch try? geometry.decode(String.self, forKey: .type) {
            case "Polygon"?:
                guard let one = try? geometry.decode([[[Double]]].self, forKey: .coordinates) else { return }
                polygons = [one]
            case "MultiPolygon"?:
                guard let many = try? geometry.decode([[[[Double]]]].self, forKey: .coordinates) else { return }
                polygons = many
            default:
                return
            }
            let rings = polygons.map { polygon in
                polygon.map { ring in
                    ring.compactMap { pair in
                        pair.count >= 2 ? Coordinate(latitude: pair[1], longitude: pair[0]) : nil
                    }
                }.filter { $0.count >= 3 }
            }.filter { !$0.isEmpty }
            guard !rings.isEmpty else { return }
            place = FrontPlace(id: id, name: name ?? "", polygons: rings)
        }
    }

    var type: String
    var features: [Feature]
}
