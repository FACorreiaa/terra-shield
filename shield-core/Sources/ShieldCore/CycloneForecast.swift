import Foundation

/// An official cyclone forecast's five-day track (NHC and CPHC, ADR 32; docs/attrs.md "NHC
/// cyclone forecasts"). The cone is the event's geometry; the track is `attrs.forecast`, one
/// point per forecast hour, from the forecast advisory named here.
public struct CycloneForecast: Sendable, Hashable {
    /// The forecast advisory the cone and track come from (`011`; intermediate public
    /// advisories such as `011A` move the pin but not the track).
    public var advisory: String?
    public var issuedAt: Date?
    /// By forecast hour, the starting position first.
    public var points: [Point]

    public struct Point: Sendable, Hashable, Identifiable {
        /// Hours after the forecast's synoptic time (`tau`); 0 is where the track starts, a few
        /// hours before the advisory, and not necessarily where the pin is now.
        public var hoursAhead: Int
        public var at: Date?
        public var coordinate: Coordinate
        public var windKt: Double?
        public var gustKt: Double?
        /// NHC's code (`TS`, `HU`, `MH`, …), as sent.
        public var stormType: String?

        public var id: Int { hoursAhead }

        /// "50 kt, tropical storm": the wind and the type the source forecasts for this point.
        public var summary: String? {
            let parts = [
                windKt.map { "\(Figures.number($0)) kt" },
                stormType.map { Self.name(ofStormType: $0).lowercasedFirst },
            ].compactMap { $0 }
            return parts.isEmpty ? nil : parts.joined(separator: ", ")
        }

        /// NHC's storm-type codes as NHC names them; a code not listed reads as sent.
        public static func name(ofStormType code: String) -> String {
            switch code.uppercased() {
            case "TD": "Tropical depression"
            case "TS": "Tropical storm"
            case "HU": "Hurricane"
            case "MH": "Major hurricane"
            case "STD", "SD": "Subtropical depression"
            case "STS", "SS": "Subtropical storm"
            case "PTC": "Potential tropical cyclone"
            case "EX", "PT": "Post-tropical cyclone"
            case "LO": "Remnant low"
            case "DB": "Disturbance"
            default: code
            }
        }
    }
}

extension HazardEvent {
    /// The track of an NHC storm (a tropical cyclone with a `stormId`), or nil for anything
    /// else: PTWC's tsunami forecasts also send `attrs.forecast`, and GDACS's cyclones have no
    /// track. A point without a position is left out.
    public var cycloneForecast: CycloneForecast? {
        guard type == .tropicalCyclone, attrs["stormId"]?.stringValue != nil,
              case .array(let items)? = attrs["forecast"] else { return nil }
        let points = items.compactMap { item -> CycloneForecast.Point? in
            guard case .object(let o) = item,
                  let tau = o["tau"]?.doubleValue,
                  let lat = o["lat"]?.doubleValue, let lon = o["lon"]?.doubleValue else { return nil }
            return CycloneForecast.Point(
                hoursAhead: Int(tau), at: o["at"]?.stringValue.flatMap(Self.forecastDate),
                coordinate: Coordinate(latitude: lat, longitude: lon),
                windKt: o["windKt"]?.doubleValue, gustKt: o["gustKt"]?.doubleValue,
                stormType: o["stormType"]?.stringValue)
        }
        .sorted { $0.hoursAhead < $1.hoursAhead }
        guard !points.isEmpty else { return nil }
        return CycloneForecast(advisory: attrs["forecastAdvisory"]?.stringValue,
                               issuedAt: attrs["forecastIssuedAt"]?.stringValue.flatMap(Self.forecastDate),
                               points: points)
    }

    /// As `JSONDecoder.shield` reads dates: with fractional seconds first (which `.iso8601` alone
    /// rejects on older systems), then without.
    private static func forecastDate(_ raw: String) -> Date? {
        if let date = try? Date(raw, strategy: .iso8601.year().month().day()
            .time(includingFractionalSeconds: true).timeZone(separator: .omitted)) { return date }
        return try? Date(raw, strategy: .iso8601)
    }
}

private extension String {
    var lowercasedFirst: String { prefix(1).lowercased() + dropFirst() }
}
