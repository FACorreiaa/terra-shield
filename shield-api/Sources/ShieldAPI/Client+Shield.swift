import Foundation
import HTTPTypes
import OpenAPIRuntime
import OpenAPIURLSession

extension Client {
    /// A client for the Shield API at `baseURL`, over URLSession unless a transport is given (tests).
    public static func shield(baseURL: URL, transport: (any ClientTransport)? = nil) -> Client {
        Client(
            serverURL: baseURL,
            configuration: Configuration(dateTranscoder: RFC3339DateTranscoder()),
            transport: transport ?? URLSessionTransport(configuration: .init(session: .shield)),
            middlewares: [EventRevalidation()]
        )
    }
}

/// Events are always checked with the server, which answers 304 when nothing changed. It also lets
/// an answer be used for 15 s without asking, but a live change is followed by a reload sooner than
/// that, and URLSession would answer it with the copy from before the change.
struct EventRevalidation: ClientMiddleware {
    private static let operations: Set = [Operations.ListEvents.id, Operations.GetEvent.id]

    func intercept(
        _ request: HTTPRequest,
        body: HTTPBody?,
        baseURL: URL,
        operationID: String,
        next: @Sendable (HTTPRequest, HTTPBody?, URL) async throws -> (HTTPResponse, HTTPBody?)
    ) async throws -> (HTTPResponse, HTTPBody?) {
        var request = request
        // Not `no-cache`: `max-age=0` was measured to send `If-None-Match`.
        if Self.operations.contains(operationID) { request.headerFields[.cacheControl] = "max-age=0" }
        return try await next(request, body, baseURL)
    }
}

extension URLSession {
    /// The API answers with `ETag` and `Cache-Control: max-age` (ADR 16). A real `URLCache`
    /// makes URLSession serve fresh responses locally and revalidate stale ones with
    /// `If-None-Match`, so a 304 never reaches the generated client.
    static let shield: URLSession = {
        let config = URLSessionConfiguration.default
        config.urlCache = URLCache(memoryCapacity: 8 << 20, diskCapacity: 64 << 20)
        config.requestCachePolicy = .useProtocolCachePolicy
        config.waitsForConnectivity = false
        config.timeoutIntervalForRequest = 20
        return URLSession(configuration: config)
    }()
}

/// Go writes RFC 3339 with fractional seconds only when they are non-zero, so a payload mixes
/// `2026-11-16T13:26:00Z` and `2026-11-16T13:34:00.123456789Z`. The runtime's default
/// transcoder accepts only the first form. Encodes without fractions.
struct RFC3339DateTranscoder: DateTranscoder {
    func encode(_ date: Date) throws -> String {
        date.formatted(.iso8601)
    }

    func decode(_ string: String) throws -> Date {
        if let d = try? Date(string, strategy: .iso8601) { return d }
        let fractional = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
        if let d = try? Date(string, strategy: fractional) { return d }
        // Nanosecond fractions (Go) can exceed what the format style parses; trim to milliseconds.
        if let dot = string.firstIndex(of: "."),
           let end = string[dot...].firstIndex(where: { !$0.isNumber && $0 != "." }) {
            let digits = string[string.index(after: dot)..<end].prefix(3)
            let trimmed = string[..<dot] + "." + digits + string[end...]
            if let d = try? Date(String(trimmed), strategy: fractional) { return d }
        }
        throw DecodingError.dataCorrupted(.init(codingPath: [], debugDescription: "Not an RFC 3339 date: \(string)"))
    }
}
