import CryptoKit
import Foundation
import HTTPTypes
import OpenAPIRuntime
import Testing
@testable import ShieldAPI
import ShieldCore

/// `GET /v1/front-line` and its shapes file (ADR 43), in the shape `internal/features/frontline`
/// serves (openapi.yaml `FrontLine`). The places and statuses are the web's fixture.
@Suite struct FrontLineAPITests {
    let base = URL(string: "http://shield.test")!
    /// The shapes file is named by its SHA-256, as the server names it.
    static let hash = SHA256.hash(data: Data(shapesFile.utf8)).map { String(format: "%02x", $0) }.joined()
    static let shapesPath = "/v1/front-line/shapes/\(hash).geojson"

    let answer = """
    {"version":"20261216053606977543","newestDate":"2026-12-15","updatedAt":"2026-12-16T06:01:02.123456789Z",
     "basis":"A place changed hands when both DeepStateMap and UAControlMap, as coded by VIINA, moved it.",
     "attribution":{"notice":"Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
       "licenseUrl":"https://opendatacommons.org/licenses/odbl/1-0/",
       "citation":"Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0.",
       "sourceUrl":"https://github.com/zhukovyuri/VIINA","uses":"Built from DeepStateMap and UAControlMap",
       "namesCredit":"Place names: GeoNames (CC BY 4.0)"},
     "shapes":"\(Self.shapesPath)",
     "days":[
       {"date":"2026-12-13","toRussia":[],"toUkraine":[],"areaKm2":{"toRussia":0,"toUkraine":0}},
       {"date":"2026-12-14","toRussia":[],"toUkraine":[],"areaKm2":{"toRussia":0,"toUkraine":0}},
       {"date":"2026-12-15","toRussia":[703448],"toUkraine":[704508],"areaKm2":{"toRussia":41.3,"toUkraine":12}}],
     "holds":{"703448":"UCR","709717":"RRR","704508":"RRU","712451":"CCC"}}
    """

    static let shapesFile = """
    {"type":"FeatureCollection","features":[
      {"type":"Feature","id":709717,"properties":{"name":"Held"},
       "geometry":{"type":"Polygon","coordinates":[[[37,48],[37.1,48],[37.1,48.1],[37,48]]]}}]}
    """

    private func provider(_ routes: [String: (HTTPResponse.Status, String)],
                          directory: URL? = nil) -> (APIEventProvider, StubTransport) {
        let t = StubTransport(routes, contentTypes: [Self.shapesPath: "application/geo+json"])
        let store = FrontShapesStore(baseURL: base, transport: t, directory: directory)
        return (APIEventProvider(client: .shield(baseURL: base, transport: t), shapes: store), t)
    }

    private func scratch() throws -> URL {
        let url = FileManager.default.temporaryDirectory.appending(path: "front-line-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    @Test func mapsTheWeek() async throws {
        let (p, _) = provider(["/v1/front-line": (.ok, answer)])
        let week = try #require(try await p.frontLine())
        #expect(week.version == "20261216053606977543")
        #expect(week.days.map(\.date) == ["2026-12-13", "2026-12-14", "2026-12-15"])
        #expect(week.days[2].toRussia == [703_448] && week.days[2].toUkraine == [704_508])
        #expect(week.days[2].areaToRussia == 41.3 && week.days[2].areaToUkraine == 12)
        #expect(week.holds[709_717] == "RRR" && week.holds.count == 4)
        #expect(week.shapesPath == Self.shapesPath)
        #expect(week.attribution.uses == "Built from DeepStateMap and UAControlMap")
        #expect(week.attribution.licenseURL == URL(string: "https://opendatacommons.org/licenses/odbl/1-0/"))
        #expect(week.attribution.namesCredit == "Place names: GeoNames (CC BY 4.0)")
    }

    @Test func theAPIOffersTheFrontLineOnlyWithAShapesStore() {
        #expect(provider([:]).0.supportsFrontLine)
        #expect(!APIEventProvider(client: .shield(baseURL: base, transport: StubTransport([:]))).supportsFrontLine)
    }

    @Test func notLoadedYetIsNoWeekNotAFailure() async throws {
        let (p, _) = provider(["/v1/front-line": (.notFound,
            #"{"error":true,"code":"front_line_unavailable","reason":"the front line has not loaded yet"}"#)])
        #expect(try await p.frontLine() == nil)
    }

    @Test func anyOtherNotFoundIsAFailure() async {
        let (p, _) = provider(["/v1/front-line": (.notFound, #"{"error":true,"code":"not_found","reason":"no route"}"#)])
        await #expect(throws: APIError.self) { try await p.frontLine() }
    }

    @Test func anAnswerWhoseEveryHoldsRowIsWrongIsAFailure() async {
        let broken = answer.replacingOccurrences(of: #""UCR""#, with: #""UC""#)
            .replacingOccurrences(of: #""RRR""#, with: #""R""#).replacingOccurrences(of: #""RRU""#, with: #""RU""#)
            .replacingOccurrences(of: #""CCC""#, with: #""C""#)
        let (p, _) = provider(["/v1/front-line": (.ok, broken)])
        await #expect(throws: APIError.self) { try await p.frontLine() }
    }

    @Test func aRateLimitIsReportedAsOne() async {
        let (p, _) = provider(["/v1/front-line": (.tooManyRequests, #"{"error":true,"code":"rate_limited","reason":"slow"}"#)])
        await #expect(throws: APIError.rateLimited(retryAfter: nil)) { try await p.frontLine() }
    }

    @Test func readsTheShapesAndKeepsThemOnDisk() async throws {
        let dir = try scratch()
        defer { try? FileManager.default.removeItem(at: dir) }
        let (p, t) = provider([Self.shapesPath: (.ok, Self.shapesFile)], directory: dir)
        let places = try await p.frontLineShapes(at: Self.shapesPath)
        #expect(places.byID[709_717]?.name == "Held")
        #expect(t.requests.last?.headerFields[.accept] == "application/geo+json")
        #expect(FileManager.default.fileExists(atPath: dir.appending(path: "\(Self.hash).geojson").path))

        // The same file again comes from disk: no second request.
        let again = try await p.frontLineShapes(at: Self.shapesPath)
        #expect(again == places)
        #expect(t.requests.count == 1)
    }

    @Test func aNewFileReplacesTheOldOne() async throws {
        let dir = try scratch()
        defer { try? FileManager.default.removeItem(at: dir) }
        let old = dir.appending(path: "\(String(repeating: "a", count: 64)).geojson")
        try Data(Self.shapesFile.utf8).write(to: old)
        let (p, _) = provider([Self.shapesPath: (.ok, Self.shapesFile)], directory: dir)
        _ = try await p.frontLineShapes(at: Self.shapesPath)
        #expect(!FileManager.default.fileExists(atPath: old.path))
    }

    @Test func refusesAPathThatIsNotAShapesFileWithoutAsking() async {
        let (p, t) = provider([:])
        for path in ["/v1/front-line/shapes/3f9ac1.geojson", "https://evil.test/x.geojson",
                     "/v1/front-line/shapes/../\(Self.hash).geojson",
                     "/v1/front-line/shapes/\(Self.hash.uppercased()).geojson"] {
            await #expect(throws: APIError.self) { try await p.frontLineShapes(at: path) }
        }
        #expect(t.requests.isEmpty)
    }

    @Test func aBrokenFileOnDiskIsFetchedAgain() async throws {
        let dir = try scratch()
        defer { try? FileManager.default.removeItem(at: dir) }
        try Data("not json".utf8).write(to: dir.appending(path: "\(Self.hash).geojson"))
        let (p, t) = provider([Self.shapesPath: (.ok, Self.shapesFile)], directory: dir)
        #expect(try await p.frontLineShapes(at: Self.shapesPath).byID.count == 1)
        #expect(t.requests.count == 1)
    }

    @Test func aBodyThatDoesNotMatchItsNameIsRefusedAndNotKept() async throws {
        let dir = try scratch()
        defer { try? FileManager.default.removeItem(at: dir) }
        let other = Self.shapesFile.replacingOccurrences(of: "Held", with: "Changed")
        let (p, _) = provider([Self.shapesPath: (.ok, other)], directory: dir)
        await #expect(throws: APIError.self) { try await p.frontLineShapes(at: Self.shapesPath) }
        #expect(try FileManager.default.contentsOfDirectory(atPath: dir.path).isEmpty)
    }

    @Test func aMissingCacheFolderIsMade() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "front-line-\(UUID().uuidString)/deeper")
        defer { try? FileManager.default.removeItem(at: dir.deletingLastPathComponent()) }
        let (p, _) = provider([Self.shapesPath: (.ok, Self.shapesFile)], directory: dir)
        _ = try await p.frontLineShapes(at: Self.shapesPath)
        #expect(FileManager.default.fileExists(atPath: dir.appending(path: "\(Self.hash).geojson").path))
    }

    @Test func unavailableShapesAreAnError() async {
        let (p, _) = provider([Self.shapesPath: (.serviceUnavailable, #"{"error":true,"code":"unavailable","reason":"db"}"#)])
        await #expect(throws: APIError.unavailable) { try await p.frontLineShapes(at: Self.shapesPath) }
    }

    @Test func aBodyThatIsNotAFeatureCollectionIsAnError() async {
        let (p, _) = provider([Self.shapesPath: (.ok, #"{"type":"Feature"}"#)])
        await #expect(throws: (any Error).self) { try await p.frontLineShapes(at: Self.shapesPath) }
    }
}
