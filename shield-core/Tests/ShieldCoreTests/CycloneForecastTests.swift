import Foundation
import Testing
@testable import ShieldCore

/// NHC's five-day track (ADR 32, docs/attrs.md "NHC cyclone forecasts"): `attrs.forecast` on a
/// storm with a `stormId`. The cone is the event's geometry and draws already; the track is
/// read here for the map's line and the detail's list.
struct CycloneForecastTests {
    private func decode(_ json: String) throws -> HazardEvent {
        try JSONDecoder.shield.decode(HazardEvent.self, from: Data(json.utf8))
    }

    private func date(_ raw: String) -> Date {
        try! Date(raw, strategy: .iso8601)
    }

    @Test func franklinsTrackIsItsNinePointsInOrder() throws {
        let forecast = try #require(try decode(CycloneFixture.franklin).cycloneForecast)
        #expect(forecast.advisory == "006")
        #expect(forecast.issuedAt == date("2023-08-22T03:00:00Z"))
        #expect(forecast.points.map(\.hoursAhead) == [0, 12, 24, 36, 48, 60, 72, 96, 120])
        let first = try #require(forecast.points.first)
        #expect(first.coordinate == Coordinate(latitude: 14.5, longitude: -70.2))
        #expect(first.at == date("2023-08-22T00:00:00Z"))
        #expect(first.windKt == 45)
        #expect(first.gustKt == 55)
        #expect(first.stormType == "TS")
        let last = try #require(forecast.points.last)
        #expect(last.at == date("2023-08-27T00:00:00Z"))
        #expect(last.windKt == 70)
        #expect(last.stormType == "HU")
    }

    /// Longitudes stay as sent (wrapped to ±180°); the map unwraps the line across 180°.
    @Test func dorasTrackKeepsItsLongitudesAcross180() throws {
        let points = try #require(try decode(CycloneFixture.dora).cycloneForecast).points
        #expect(points.count == 9)
        #expect(points[3].coordinate.longitude == -178.8)
        #expect(points[4].coordinate.longitude == 178.2)
        #expect(points.first?.stormType == "MH")
    }

    /// PTWC's tsunami forecast also sends `attrs.forecast` (bands of places), and GDACS's
    /// cyclones have no track: neither is a cyclone forecast.
    @Test func onlyAnNHCStormHasATrack() throws {
        var tsunami = try decode(CycloneFixture.franklin)
        tsunami.type = .tsunami
        #expect(tsunami.cycloneForecast == nil)

        var gdacs = try decode(CycloneFixture.franklin)
        gdacs.attrs["stormId"] = nil
        #expect(gdacs.cycloneForecast == nil)

        var empty = try decode(CycloneFixture.franklin)
        empty.attrs["forecast"] = .array([])
        #expect(empty.cycloneForecast == nil)
    }

    /// A point without a position is left out; the rest keep their order by hour, and a figure
    /// the source left out stays unknown rather than zero.
    @Test func aPointWithoutAPositionIsLeftOut() throws {
        var event = try decode(CycloneFixture.franklin)
        event.attrs["forecast"] = .array([
            .object(["tau": .number(24), "lon": .number(-70.7), "lat": .number(16.3)]),
            .object(["tau": .number(12), "windKt": .number(50)]),
            .object(["tau": .number(0), "lon": .number(-70.2), "lat": .number(14.5), "windKt": .number(45)]),
        ])
        let points = try #require(event.cycloneForecast).points
        #expect(points.map(\.hoursAhead) == [0, 24])
        #expect(points[1].windKt == nil)
        #expect(points[1].at == nil)
        #expect(points[1].stormType == nil)
    }

    /// An hour no integer holds drops its point instead of crashing.
    @Test func anAbsurdHourIsLeftOut() throws {
        var event = try decode(CycloneFixture.franklin)
        event.attrs["forecast"] = .array([
            .object(["tau": .number(1e300), "lon": .number(-70.7), "lat": .number(16.3)]),
            .object(["tau": .number(0), "lon": .number(-70.2), "lat": .number(14.5)]),
        ])
        #expect(try #require(event.cycloneForecast).points.map(\.hoursAhead) == [0])
    }

    /// Times read as the rest of the API's are, with or without fractional seconds.
    @Test func aFractionalTimeIsKept() throws {
        var event = try decode(CycloneFixture.franklin)
        event.attrs["forecast"] = .array([
            .object(["tau": .number(0), "lon": .number(-70.2), "lat": .number(14.5),
                     "at": .string("2023-08-22T00:00:00.000Z")]),
        ])
        event.attrs["forecastIssuedAt"] = .string("2023-08-22T03:00:00.250Z")
        let forecast = try #require(event.cycloneForecast)
        #expect(forecast.points.first?.at == date("2023-08-22T00:00:00Z"))
        #expect(forecast.issuedAt == Date(timeIntervalSince1970: date("2023-08-22T03:00:00Z").timeIntervalSince1970 + 0.25))
    }

    /// NHC's storm-type codes, as NHC names them; a code not listed reads as sent.
    @Test func stormTypesReadAsNHCNamesThem() {
        #expect(CycloneForecast.Point.name(ofStormType: "TD") == "Tropical depression")
        #expect(CycloneForecast.Point.name(ofStormType: "TS") == "Tropical storm")
        #expect(CycloneForecast.Point.name(ofStormType: "HU") == "Hurricane")
        #expect(CycloneForecast.Point.name(ofStormType: "MH") == "Major hurricane")
        #expect(CycloneForecast.Point.name(ofStormType: "STS") == "Subtropical storm")
        #expect(CycloneForecast.Point.name(ofStormType: "LO") == "Remnant low")
        // As the server's titles name them (`classifications` in sources/nhc/storms.go).
        #expect(CycloneForecast.Point.name(ofStormType: "PTC") == "Post-tropical cyclone")
        #expect(CycloneForecast.Point.name(ofStormType: "PC") == "Potential tropical cyclone")
        #expect(CycloneForecast.Point.name(ofStormType: "XX") == "XX")
    }

    /// The row the detail lists and VoiceOver reads for each point: the wind and the type.
    @Test func aPointSaysItsWindAndType() throws {
        let points = try #require(try decode(CycloneFixture.franklin).cycloneForecast).points
        #expect(points[0].summary == "45 kt, tropical storm")
        #expect(points[8].summary == "70 kt, hurricane")
        var bare = points[0]
        bare.stormType = "XX"
        #expect(bare.summary == "45 kt, XX") // not "xX"
        bare.windKt = nil
        bare.stormType = nil
        #expect(bare.summary == nil)
    }
}
