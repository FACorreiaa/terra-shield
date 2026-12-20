import CryptoKit
import Foundation
import HTTPTypes
import OpenAPIRuntime
import OpenAPIURLSession
import ShieldCore

// Front line changes (ADR 43): `GET /v1/front-line` through the generated client, and its shapes
// file through `FrontShapesStore`, which reads the raw bytes and keeps them on disk.

extension APIEventProvider {
    public var supportsFrontLine: Bool { shapes != nil }

    /// The week, or nil while the server has not loaded VIINA (a 404 with
    /// `front_line_unavailable`, which production also answers while the layer is off).
    public func frontLine() async throws -> FrontWeek? {
        switch try await unwrapping({ try await client.getFrontLine() }) {
        case .ok(let ok):
            guard let week = FrontWeek(try ok.body.json) else { throw APIError.server(status: 200, Self.notAgreed) }
            return week
        case .notFound(let r):
            let error = try? r.body.json
            if error?.code == Self.frontLineUnavailable { return nil }
            throw APIError.server(status: 404, error?.reason)
        case .notModified:
            throw APIError.unexpectedNotModified
        case .tooManyRequests(let r):
            throw APIError.rateLimited(retryAfter: r.headers.retryAfter)
        case .serviceUnavailable:
            throw APIError.unavailable
        case .default(let status, let r):
            throw APIError.server(status: status, try? r.body.json.reason)
        }
    }

    public func frontLineShapes(at path: String) async throws -> FrontPlaces {
        guard let shapes else { return FrontPlaces([]) }
        return try await shapes.places(at: path)
    }

    /// The server's code for "not loaded yet" (`internal/features/frontline`).
    static let frontLineUnavailable = "front_line_unavailable"
    static let notAgreed = "The front line answer isn't in the agreed shape"
}

extension FrontWeek {
    init?(_ raw: Components.Schemas.FrontLine) {
        guard let license = URL(string: raw.attribution.licenseUrl),
              let source = URL(string: raw.attribution.sourceUrl) else { return nil }
        let attribution = FrontAttribution(
            notice: raw.attribution.notice, licenseURL: license, citation: raw.attribution.citation,
            sourceURL: source, uses: raw.attribution.uses, namesCredit: raw.attribution.namesCredit)
        let days = raw.days.map {
            FrontDay(date: $0.date, toRussia: $0.toRussia, toUkraine: $0.toUkraine,
                     areaToRussia: $0.areaKm2.toRussia, areaToUkraine: $0.areaKm2.toUkraine)
        }
        self.init(version: raw.version, days: days, rawHolds: raw.holds.additionalProperties,
                  shapesPath: raw.shapes, attribution: attribution)
    }
}

/// Reads the front line's shapes file, a few MB of GeoJSON, and keeps the newest one in Caches.
///
/// The generated client would decode it into a generic JSON tree first, and `URLCache` skips a
/// body over about 5% of its disk (3 MB of 64), so it would be fetched again at every launch. The
/// file is named by its SHA-256 and never changes, so a file on disk under that name is the answer.
public struct FrontShapesStore: Sendable {
    private let baseURL: URL
    private let transport: any ClientTransport
    private let directory: URL?

    /// `transport`: URLSession unless given (tests). `directory`: where the newest file is kept;
    /// nil keeps nothing.
    public init(baseURL: URL, transport: (any ClientTransport)? = nil, directory: URL? = Self.defaultDirectory) {
        self.baseURL = baseURL
        self.transport = transport ?? URLSessionTransport(configuration: .init(session: .shield))
        self.directory = directory
    }

    public static var defaultDirectory: URL? {
        FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?
            .appending(path: "front-line", directoryHint: .isDirectory)
    }

    /// A served shapes file is far under this; past it the answer is not one.
    static let maxBytes = 64 << 20

    /// The cells at `path`, from disk when this file was read before. Off the caller's actor:
    /// decoding thousands of polygons takes a second or so.
    @concurrent
    func places(at path: String) async throws -> FrontPlaces {
        guard let name = Self.fileName(path) else { throw APIError.server(status: 0, "Not a shapes path: \(path)") }
        let file = directory?.appending(path: name)
        if let file, let data = try? Data(contentsOf: file), Self.matches(data, name),
           let places = try? FrontPlaces.decode(data) {
            return places
        }
        let request = HTTPRequest(method: .get, scheme: nil, authority: nil, path: Self.prefix + name,
                                  headerFields: [.accept: "application/geo+json"])
        let (response, body) = try await transport.send(request, body: nil, baseURL: baseURL,
                                                        operationID: "getFrontLineShapes")
        switch response.status.code {
        case 200:
            break
        case 429:
            throw APIError.rateLimited(retryAfter: response.headerFields[.retryAfter].flatMap { Int($0) })
        case 503:
            throw APIError.unavailable
        default:
            throw APIError.server(status: response.status.code, nil)
        }
        guard let body else { throw APIError.server(status: 200, "The front line shapes came empty") }
        let data = try await Data(collecting: body, upTo: Self.maxBytes)
        // The name is the file's SHA-256: anything else (a proxy's page, a cut-off body) is not
        // the file, and kept under its name it would stay wrong until the next release.
        guard Self.matches(data, name) else { throw APIError.server(status: 200, "The front line shapes don't match their name") }
        let places = try FrontPlaces.decode(data)
        // A newer read may have replaced this one: don't delete its file for an older one.
        try Task.checkCancellation()
        if let file { keep(data, at: file) }
        return places
    }

    static let prefix = "/v1/front-line/shapes/"

    /// `data`'s SHA-256 is the hex in `name`.
    static func matches(_ data: Data, _ name: String) -> Bool {
        SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined() == name.dropLast(".geojson".count)
    }

    /// The file's name, only for a path on our API in the server's form: `<sha256 hex>.geojson`.
    static func fileName(_ path: String) -> String? {
        guard path.hasPrefix(prefix) else { return nil }
        let name = path.dropFirst(prefix.count)
        let hex = name.dropLast(".geojson".count)
        guard name.hasSuffix(".geojson"), hex.count == 64,
              hex.allSatisfy({ $0.isASCII && $0.isHexDigit && !$0.isUppercase }) else { return nil }
        return String(name)
    }

    /// Writes the newest file and removes the older ones: only one week is ever drawn. Losing
    /// the copy costs a download next time, never the answer, so failures are ignored.
    private func keep(_ data: Data, at file: URL) {
        let fm = FileManager.default
        let directory = file.deletingLastPathComponent()
        try? fm.createDirectory(at: directory, withIntermediateDirectories: true)
        for old in (try? fm.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)) ?? []
        where old.lastPathComponent != file.lastPathComponent && old.pathExtension == "geojson" {
            try? fm.removeItem(at: old)
        }
        try? data.write(to: file, options: .atomic)
    }
}
