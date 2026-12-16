import Foundation

/// An official cyclone forecast's five-day track: NHC and CPHC (ADR 32) or JMA (ADR 37); see
/// docs/attrs.md "NHC cyclone forecasts" and "JMA typhoon forecasts". The cone is the event's
/// geometry; the track is `attrs.forecast`, one point per forecast hour, from the report named here.
public struct CycloneForecast: Sendable, Hashable {
    public var agency: Agency
    /// The report the cone and track come from: NHC's forecast advisory (`011`; intermediate
    /// public advisories such as `011A` move the pin but not the track), or JMA's report number.
    public var report: String?
    public var issuedAt: Date?
    /// How the winds are averaged when the source says so (`10-minute`, JMA).
    public var windAveraging: String?
    /// By forecast hour, the starting position first.
    public var points: [Point]

    /// "Advisory 006" (NHC) or "Report 55" (JMA).
    public var reportLabel: String? {
        report.map { agency == .nhc ? "Advisory \($0)" : "Report \($0)" }
    }

    /// Said beside the winds when they aren't the 1-minute means NHC gives, since the same storm
    /// reads lower on a longer average.
    public var windNote: String? { windAveraging.map { "Winds are \($0) averages." } }

    /// What the list is headed with: "Advisory 006, issued 22 Aug, 03:00 UTC", and how the winds are
    /// averaged when the source says: "Report 55, issued 13 Sep, 12:45 UTC. Winds are 10-minute averages."
    public var caption: String? { caption(style: .utc) }

    /// `caption`, with the issue time on the chosen clock.
    public func caption(style: TimeStyle) -> String? {
        let issued = issuedAt.map { "issued \(Freshness.dayAndClock($0, style: style))" }
        let source = [reportLabel, issued].compactMap { $0 }.joined(separator: ", ")
        let parts = [source.isEmpty ? nil : source.prefix(1).uppercased() + source.dropFirst(), windNote]
            .compactMap { $0 }
        return parts.isEmpty ? nil : parts.joined(separator: ". ")
    }

    /// Whose forecast it is: the codes for a storm's type are each agency's own.
    public enum Agency: Sendable, Hashable {
        case nhc, jma

        /// The type as the server's titles name it (`classifications` in sources/nhc/storms.go,
        /// `classNames` in sources/jma/build.go); a code not listed reads as sent, unless it is JMA's
        /// Japanese class name, which the server sends when there is no code in it.
        public func name(ofStormType code: String) -> String {
            let names = self == .nhc ? Self.nhcNames : Self.jmaNames
            return names[code.uppercased()] ?? (code.allSatisfy(\.isASCII) ? code : "tropical cyclone")
        }

        private static let nhcNames = [
            "TD": "tropical depression",
            "TS": "tropical storm",
            "HU": "hurricane",
            "MH": "major hurricane",
            "STD": "subtropical depression",
            "STS": "subtropical storm",
            "PTC": "post-tropical cyclone",
            "PC": "potential tropical cyclone",
            "LO": "remnant low",
        ]

        private static let jmaNames = [
            "TD": "tropical depression",
            "TS": "tropical storm",
            "STS": "severe tropical storm",
            "TY": "typhoon",
            "LOW": "extratropical low",
            "HURRICANE": "hurricane",
            "TROPICAL STORM": "tropical storm",
        ]
    }

    public struct Point: Sendable, Hashable, Identifiable {
        public var agency: Agency
        /// Hours after the forecast's own start (`tau`); 0 is where the track starts, up to a few
        /// hours before the report, and not necessarily where the pin is now.
        public var hoursAhead: Int
        public var at: Date?
        public var coordinate: Coordinate
        public var windKt: Double?
        public var gustKt: Double?
        /// The agency's code (`TS`, `HU`, `TY`, …), as sent.
        public var stormType: String?
        /// JMA's estimate (推定) of where the storm is an hour after the analysis, not a forecast.
        public var isEstimate = false

        public var id: Int { hoursAhead }

        /// What the position is when it isn't a forecast. JMA's hour 0 is its analysis, which is also
        /// where the pin is; NHC's is where its forecast starts.
        private var positionNote: String? {
            if isEstimate { return "estimated position" }
            return agency == .jma && hoursAhead == 0 ? "analysed position" : nil
        }

        /// "50 kt, tropical storm": the wind and the type the source gives for this point.
        public var summary: String? {
            let parts = [
                windKt.map { "\(Figures.number($0)) kt" },
                stormType.map(agency.name(ofStormType:)),
                positionNote,
            ].compactMap { $0 }
            return parts.isEmpty ? nil : parts.joined(separator: ", ")
        }
    }
}

extension HazardEvent {
    /// The track of an NHC storm (a tropical cyclone with a `stormId`) or a JMA typhoon (source
    /// `jma`), or nil for anything else: PTWC's tsunami forecasts also send `attrs.forecast`, and
    /// GDACS's cyclones have no track. A point without a position is left out, and so is a second
    /// point for the same hour. One point is no track: JMA's last report on a storm has only its
    /// analysis.
    public var cycloneForecast: CycloneForecast? {
        guard type == .tropicalCyclone, let agency = forecastAgency,
              case .array(let items)? = attrs["forecast"] else { return nil }
        var hours = Set<Int>()
        let points = items.compactMap { item -> CycloneForecast.Point? in
            guard case .object(let o) = item,
                  let tau = o["tau"]?.doubleValue.flatMap(Int.init(exactly:)),
                  let lat = o["lat"]?.doubleValue, let lon = o["lon"]?.doubleValue,
                  hours.insert(tau).inserted else { return nil }
            return CycloneForecast.Point(
                agency: agency, hoursAhead: tau, at: o["at"]?.stringValue.flatMap(Self.forecastDate),
                coordinate: Coordinate(latitude: lat, longitude: lon),
                windKt: o["windKt"]?.doubleValue, gustKt: o["gustKt"]?.doubleValue,
                stormType: o["stormType"]?.stringValue, isEstimate: o["estimate"] == .bool(true))
        }
        .sorted { $0.hoursAhead < $1.hoursAhead }
        guard points.count > 1 else { return nil }
        let report: String?, issued: String?
        switch agency {
        case .nhc:
            report = attrs["forecastAdvisory"]?.stringValue
            issued = attrs["forecastIssuedAt"]?.stringValue
        case .jma:
            report = attrs["serial"]?.doubleValue.map(Figures.number)
            issued = attrs["issuedAt"]?.stringValue
        }
        return CycloneForecast(agency: agency, report: report, issuedAt: issued.flatMap(Self.forecastDate),
                               windAveraging: attrs["windAveraging"]?.stringValue, points: points)
    }

    private var forecastAgency: CycloneForecast.Agency? {
        if source == "jma" { return .jma }
        return attrs["stormId"]?.stringValue == nil ? nil : .nhc
    }

    /// As `JSONDecoder.shield` reads dates: with fractional seconds first (which `.iso8601` alone
    /// rejects on older systems), then without.
    private static func forecastDate(_ raw: String) -> Date? {
        if let date = try? Date(raw, strategy: .iso8601.year().month().day()
            .time(includingFractionalSeconds: true).timeZone(separator: .omitted)) { return date }
        return try? Date(raw, strategy: .iso8601)
    }
}
