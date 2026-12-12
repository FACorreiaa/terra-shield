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

/// What an Ask action leaves for the view to do: the camera and navigation, which need the
/// sheet or inspector's room. Everything else `perform(_:)` does itself.
public enum AskMapMove: Sendable, Hashable {
    case frame(GeoBox)
    case fly(Coordinate, zoom: Double?)
    /// The event is being opened (`open(eventID:)`): show its detail.
    case openEvent(UUID)
    case openCountry(iso2: String)
    /// The filters changed; `previous` puts them back (the "Filters changed · Undo" toast).
    case filtersChanged(previous: EventQuery)
}

extension LiveMapModel {
    /// Applies one of Ask's actions (docs/agent.md "Client actions"). Filters, layers, the
    /// highlight and opening an event happen here; what's left for the view comes back.
    public func perform(_ action: AskAction) -> AskMapMove? {
        switch action {
        case .fit(let box):
            return .frame(box)
        case .flyTo(let point, let zoom):
            return .fly(point, zoom: zoom)
        case .setFilters(let change):
            let previous = query
            let next = change.applied(to: previous)
            // A change that changes nothing offers nothing to undo.
            guard next != previous else { return nil }
            query = next
            return .filtersChanged(previous: previous)
        case .setLayer(let layer, let on):
            switch layer {
            case .detections: showsDetections = on
            case .conflicts: showsConflicts = on
            case .flights: if provider.supportsAircraft { showsFlights = on }
            case .bases: if provider.supportsBases { showsBases = on }
            case .historic: if provider.supportsHistoric { showsHistoric = on }
            }
            return nil
        case .openEvent(let id):
            open(eventID: id)
            return .openEvent(id)
        case .openCountry(let iso2):
            return .openCountry(iso2: iso2.uppercased())
        case .highlight(let ids):
            highlightedEventIDs = Set(ids)
            return nil
        }
    }

    /// The actions this build applies: the server assumes each listed one was done, so layers the
    /// provider can't show are left out.
    public var askCapabilities: [AskCapability] {
        AskCapability.allCases.filter { capability in
            switch capability {
            case .showFlights: provider.supportsAircraft
            case .showBases: provider.supportsBases
            case .showHistoric: provider.supportsHistoric
            default: true
            }
        }
    }
}
