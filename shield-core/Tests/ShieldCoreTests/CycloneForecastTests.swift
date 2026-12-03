import Foundation
import Testing
@testable import ShieldCore

/// NHC's and JMA's five-day tracks (ADR 32 and 37, docs/attrs.md "NHC cyclone forecasts" and "JMA
/// typhoon forecasts"): `attrs.forecast` on their storms. The cone is the event's geometry and
/// draws already; the track is read here for the map's line and the detail's list.
struct CycloneForecastTests {
    private func decode(_ json: String) throws -> HazardEvent {
        try JSONDecoder.shield.decode(HazardEvent.self, from: Data(json.utf8))
    }

    private func date(_ raw: String) -> Date {
        try! Date(raw, strategy: .iso8601)
    }

    @Test func franklinsTrackIsItsNinePointsInOrder() throws {
        let forecast = try #require(try decode(CycloneFixture.franklin).cycloneForecast)
        #expect(forecast.agency == .nhc)
        #expect(forecast.report == "006")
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
    @Test func onlyAnNHCOrJMAStormHasATrack() throws {
        var tsunami = try decode(CycloneFixture.franklin)
        tsunami.type = .tsunami
        #expect(tsunami.cycloneForecast == nil)

        var gdacs = try decode(CycloneFixture.franklin)
        gdacs.attrs["stormId"] = nil
        #expect(gdacs.cycloneForecast == nil)

        var empty = try decode(CycloneFixture.franklin)
        empty.attrs["forecast"] = .array([])
        #expect(empty.cycloneForecast == nil)

        var other = try decode(TyphoonFixture.talim)
        other.source = "gdacs"
        #expect(other.cycloneForecast == nil)

        var wind = try decode(TyphoonFixture.talim)
        wind.type = .wind
        #expect(wind.cycloneForecast == nil)
    }

    /// JMA's last report on a storm has only its analysis: no forecast, so no track to list.
    @Test func onePointIsNoTrack() throws {
        var event = try decode(TyphoonFixture.talim)
        guard case .array(let points)? = event.attrs["forecast"] else { Issue.record("no points"); return }
        event.attrs["forecast"] = .array(Array(points.prefix(1)))
        #expect(event.cycloneForecast == nil)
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
            .object(["tau": .number(12), "lon": .number(-70.5), "lat": .number(15.4)]),
        ])
        #expect(try #require(event.cycloneForecast).points.map(\.hoursAhead) == [0, 12])
    }

    /// Times read as the rest of the API's are, with or without fractional seconds.
    @Test func aFractionalTimeIsKept() throws {
        var event = try decode(CycloneFixture.franklin)
        event.attrs["forecast"] = .array([
            .object(["tau": .number(0), "lon": .number(-70.2), "lat": .number(14.5),
                     "at": .string("2023-08-22T00:00:00.000Z")]),
            .object(["tau": .number(12), "lon": .number(-70.5), "lat": .number(15.4)]),
        ])
        event.attrs["forecastIssuedAt"] = .string("2023-08-22T03:00:00.250Z")
        let forecast = try #require(event.cycloneForecast)
        #expect(forecast.points.first?.at == date("2023-08-22T00:00:00Z"))
        #expect(forecast.issuedAt == Date(timeIntervalSince1970: date("2023-08-22T03:00:00Z").timeIntervalSince1970 + 0.25))
    }

    /// Each agency's storm-type codes, as the server's titles name them (`classifications` in
    /// sources/nhc/storms.go, `classNames` in sources/jma/build.go). `STS` is subtropical for NHC
    /// and severe tropical for JMA. A code not listed reads as sent.
    @Test func stormTypesReadAsTheirAgencyNamesThem() {
        let nhc = CycloneForecast.Agency.nhc, jma = CycloneForecast.Agency.jma
        #expect(nhc.name(ofStormType: "TD") == "tropical depression")
        #expect(nhc.name(ofStormType: "TS") == "tropical storm")
        #expect(nhc.name(ofStormType: "HU") == "hurricane")
        #expect(nhc.name(ofStormType: "MH") == "major hurricane")
        #expect(nhc.name(ofStormType: "STS") == "subtropical storm")
        #expect(nhc.name(ofStormType: "LO") == "remnant low")
        #expect(nhc.name(ofStormType: "PTC") == "post-tropical cyclone")
        #expect(nhc.name(ofStormType: "PC") == "potential tropical cyclone")
        #expect(nhc.name(ofStormType: "XX") == "XX")
        #expect(jma.name(ofStormType: "TY") == "typhoon")
        #expect(jma.name(ofStormType: "STS") == "severe tropical storm")
        #expect(jma.name(ofStormType: "TS") == "tropical storm")
        #expect(jma.name(ofStormType: "TD") == "tropical depression")
        #expect(jma.name(ofStormType: "LOW") == "extratropical low")
        #expect(jma.name(ofStormType: "Hurricane") == "hurricane")
        #expect(jma.name(ofStormType: "HU") == "HU")
        #expect(jma.name(ofStormType: "熱帯低気圧") == "tropical cyclone")
    }

    /// A JMA typhoon has no `stormId`; its track has NHC's shape (ADR 37).
    @Test func aTyphoonsTrackIsRead() throws {
        let event = try decode(TyphoonFixture.talim)
        let forecast = try #require(event.cycloneForecast)
        #expect(forecast.agency == .jma)
        #expect(forecast.issuedAt == date("2017-09-13T12:45:00Z"))
        #expect(forecast.points.map(\.hoursAhead) == [0, 1, 3, 6, 9, 12, 15, 18, 21, 24, 48, 72, 96, 120])
        #expect(forecast.points.first?.coordinate == Coordinate(latitude: 25.5, longitude: 125.5))
        #expect(forecast.points.map(\.isEstimate) == [false, true] + Array(repeating: false, count: 12))
        #expect(forecast.points[0].summary == "85 kt, typhoon, analysed position")
        #expect(forecast.points[1].summary == "85 kt, typhoon, estimated position")
        #expect(forecast.points[12].summary == "60 kt, severe tropical storm")
        #expect(forecast.points[13].summary == "55 kt, extratropical low")
    }

    /// Which report the track is from, and what its winds are: JMA's are 10-minute means, so its
    /// 85 kt is not NHC's 85 kt.
    @Test func theForecastSaysWhichReportItIsAndHowWindIsMeasured() throws {
        let talim = try #require(try decode(TyphoonFixture.talim).cycloneForecast)
        #expect(talim.reportLabel == "Report 55")
        #expect(talim.windNote == "Winds are 10-minute averages.")
        #expect(talim.caption == "Report 55, issued 13 Sep, 12:45 UTC. Winds are 10-minute averages.")
        let franklin = try #require(try decode(CycloneFixture.franklin).cycloneForecast)
        #expect(franklin.reportLabel == "Advisory 006")
        #expect(franklin.windNote == nil)
        #expect(franklin.caption == "Advisory 006, issued 22 Aug, 03:00 UTC")
        var bare = franklin
        bare.report = nil
        #expect(bare.caption == "Issued 22 Aug, 03:00 UTC")
        bare.issuedAt = nil
        #expect(bare.caption == nil)
    }

    /// Two points for one hour would share a list id; the first is kept.
    @Test func anHourSentTwiceIsListedOnce() throws {
        var event = try decode(TyphoonFixture.talim)
        event.attrs["forecast"] = .array([
            .object(["tau": .number(0), "lon": .number(125), "lat": .number(25)]),
            .object(["tau": .number(0), "lon": .number(126), "lat": .number(26)]),
            .object(["tau": .number(3), "lon": .number(127), "lat": .number(27)]),
        ])
        #expect(try #require(event.cycloneForecast).points.map(\.coordinate.longitude) == [125, 127])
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
