import Foundation

extension LiveMapModel {
    /// What the map shows now, for Ask (docs/agent.md "Request body").
    ///
    /// - Parameters:
    ///   - country: the country whose summary is open, if any.
    ///   - location: only after the reader pressed Locate.
    public func askContext(country: String? = nil, location: Coordinate? = nil) -> AskContext {
        let box = viewport.box
        return AskContext(
            bbox: [box.minLongitude, box.minLatitude, box.maxLongitude, box.maxLatitude],
            zoom: viewport.zoom,
            filters: AskContext.Filters(
                types: query.types.map(\.rawValue).sorted(),
                minimumSeverity: query.minimumSeverity.rawValue,
                kinds: query.kinds.map(\.rawValue).sorted(),
                window: AskWindow.name(of: query.window),
                includeResolved: query.includeResolved
            ),
            layers: AskContext.Layers(
                detections: showsDetections, conflicts: showsConflicts, flights: showsFlights,
                bases: showsBases, historic: showsHistoric
            ),
            selection: AskContext.Selection(
                eventId: selectedEventID?.uuidString.lowercased(),
                aircraftHex: selectedAircraftHex
            ),
            page: AskContext.Page(country: country, region: nil),
            // Saved regions are Phase 3 on Apple (VIEWS.md): none to send yet.
            regions: [],
            location: location.map { [$0.longitude, $0.latitude] }
        )
    }
}
