import MapKit
import ShieldCore
import SwiftUI

/// The map canvas (DESIGN.md §9): MapKit, muted and dark, with events as severity markers and
/// clusters. The server clusters below zoom 6; MapKit clusters overlapping markers from zoom 6.
/// `MKMapView` in a representable, since SwiftUI `Map` has no clustering (ARCHITECTURE).
@MainActor
struct HazardMapView {
    let model: LiveMapModel
    /// Bump to fit the whole world (recentre control, ⌘0).
    var fitWorldRequest: Int = 0
    /// A place chosen in search; a new value moves the map there.
    var focus: MapFocus?
    /// Points of the map's bottom edge covered by other UI, on top of the safe area (iOS: the
    /// peeking sheet). The attribution must stay visible above it (DECISIONS #11).
    var bottomCover: CGFloat = 0
    /// Points of the trailing edge under the inspector (iPad), which framing leaves out.
    var trailingCover: CGFloat = 0
    /// Events Ask rings (DESIGN.md §10.9): style only, so one in a cluster or off the map shows none.
    var highlighted: Set<UUID> = []
    /// Any tap on the map, marker or not (Ask's ring ends with one).
    var tapped: () -> Void = {}
    /// A tap on a place that changed hands on the front line's chosen day, with that day's date.
    var frontDayTapped: (String) -> Void = { _ in }

    func makeCoordinator() -> Coordinator { Coordinator(model: model) }

    /// Internal for tests.
    func makeMap(_ coordinator: Coordinator) -> MKMapView {
        let map = MKMapView()
        let config = MKStandardMapConfiguration(elevationStyle: .flat, emphasisStyle: .muted)
        config.pointOfInterestFilter = .excludingAll
        config.showsTraffic = false
        map.preferredConfiguration = config
        map.isPitchEnabled = false
        map.isRotateEnabled = false
        #if os(iOS)
        map.overrideUserInterfaceStyle = .dark
        // MapKit frames its region inside the layout margins. Only the sheet's cover should count
        // (`bottomCover`): with the safe area added too, a medium sheet left margins taller than
        // the map and a region with no height, which loads no events (2026-11-19).
        map.insetsLayoutMarginsFromSafeArea = false
        #else
        map.appearance = NSAppearance(named: .darkAqua)
        map.showsZoomControls = true
        #endif
        map.register(EventMarkerView.self, forAnnotationViewWithReuseIdentifier: EventMarkerView.reuseID)
        map.register(ServerClusterView.self, forAnnotationViewWithReuseIdentifier: ServerClusterView.reuseID)
        map.register(LocalClusterView.self, forAnnotationViewWithReuseIdentifier: LocalClusterView.reuseID)
        map.register(AircraftMarkerView.self, forAnnotationViewWithReuseIdentifier: AircraftMarkerView.reuseID)
        map.register(BaseMarkerView.self, forAnnotationViewWithReuseIdentifier: BaseMarkerView.reuseID)
        map.register(HistoricMarkerView.self, forAnnotationViewWithReuseIdentifier: HistoricMarkerView.reuseID)
        map.delegate = coordinator
        // Watches taps without taking them: markers and the map keep their own handling.
        #if os(iOS)
        let tap = UITapGestureRecognizer(target: coordinator, action: #selector(Coordinator.mapTapped))
        let frontTap = UITapGestureRecognizer(target: coordinator, action: #selector(Coordinator.frontTapped))
        let doubleTap = UITapGestureRecognizer()
        doubleTap.numberOfTapsRequired = 2
        for recognizer in [tap, frontTap, doubleTap] {
            recognizer.cancelsTouchesInView = false
            // `doubleTap` waits for a second tap after each one: nothing under it should wait too.
            recognizer.delaysTouchesEnded = false
        }
        #else
        let tap = NSClickGestureRecognizer(target: coordinator, action: #selector(Coordinator.mapTapped))
        let frontTap = NSClickGestureRecognizer(target: coordinator, action: #selector(Coordinator.frontTapped))
        let doubleTap = NSClickGestureRecognizer()
        doubleTap.numberOfClicksRequired = 2
        for recognizer in [tap, frontTap, doubleTap] { recognizer.delaysPrimaryMouseButtonEvents = false }
        #endif
        coordinator.frontTap = frontTap
        coordinator.doubleTap = doubleTap
        for recognizer in [tap, frontTap, doubleTap] {
            recognizer.delegate = coordinator
            map.addGestureRecognizer(recognizer)
        }
        coordinator.map = map
        map.setRegion(Coordinator.startRegion, animated: false)
        return map
    }

    private func update(_ coordinator: Coordinator) {
        coordinator.trailingCover = trailingCover
        coordinator.tapped = tapped
        coordinator.frontDayTapped = frontDayTapped
        // Reading these here registers them with Observation: SwiftUI calls update again
        // when any of them changes.
        coordinator.apply(
            snapshot: model.snapshot,
            selectedID: model.selectedEventID,
            highlighted: highlighted,
            localClustering: model.viewport.zoom >= MapViewport.detailZoom,
            staleSources: model.staleSources
        )
        coordinator.apply(conflicts: model.conflicts)
        coordinator.apply(ash: model.ash)
        coordinator.apply(flights: model.flights, selectedHex: model.selectedAircraftHex)
        coordinator.apply(bases: model.bases, selectedID: model.selectedBaseID)
        coordinator.apply(historic: model.historic, chips: model.historicChips, selected: model.selectedHistoricSite)
        coordinator.apply(detections: model.detections)
        coordinator.applyFrontLine()
        coordinator.apply(area: model.selectedGeometry, of: model.drawnEvent)
        if fitWorldRequest != coordinator.fitWorldRequest {
            coordinator.fitWorldRequest = fitWorldRequest
            coordinator.fitWorld()
        }
        if let focus, focus.id != coordinator.focusID {
            coordinator.focusID = focus.id
            coordinator.lastFocus = (focus, .now, bottomCover)
            coordinator.show(focus, bottomCover: bottomCover)
        } else if let pending = coordinator.pendingFocus {
            coordinator.show(pending.focus, bottomCover: bottomCover)
        } else if let last = coordinator.lastFocus, last.cover != bottomCover,
                  Date.now.timeIntervalSince(last.at) < 1.5 {
            // The sheet the focus framed around is still moving (opening a country takes it to
            // medium): frame again as its height settles, the same way (scale kept, or not).
            coordinator.lastFocus?.cover = bottomCover
            coordinator.show(last.focus, bottomCover: bottomCover)
        }
    }

    @MainActor
    final class Coordinator: NSObject, MKMapViewDelegate {
        static let worldRegion = MKCoordinateRegion(
            center: CLLocationCoordinate2D(latitude: 20, longitude: 10),
            span: MKCoordinateSpan(latitudeDelta: 150, longitudeDelta: 360)
        )

        /// The whole world, or in DEBUG `SHIELD_REGION=lat,lon,latSpan,lonSpan` for screenshots.
        static var startRegion: MKCoordinateRegion {
            #if DEBUG
            let parts = ProcessInfo.processInfo.environment["SHIELD_REGION"]?
                .split(separator: ",").compactMap { Double($0) } ?? []
            if parts.count == 4 {
                return MKCoordinateRegion(center: CLLocationCoordinate2D(latitude: parts[0], longitude: parts[1]),
                                          span: MKCoordinateSpan(latitudeDelta: parts[2], longitudeDelta: parts[3]))
            }
            #endif
            return worldRegion
        }

        let model: LiveMapModel
        weak var map: MKMapView?
        /// Any tap on the map (`HazardMapView.tapped`).
        var tapped: () -> Void = {}

        /// A tap on a place that changed hands (`HazardMapView.frontDayTapped`).
        var frontDayTapped: (String) -> Void = { _ in }
        /// Waits for `doubleTap` to fail: a double tap zooms the map, and must not open a day too.
        weak var frontTap: PlatformGestureRecognizer?
        weak var doubleTap: PlatformGestureRecognizer?
        /// The day under the last tap, read as it landed: by the time a double tap is ruled out, a
        /// circle it hit may have moved the map.
        private var frontDayUnderTap: String?
        /// MapKit selected something since the last touch landed: the tap was the marker's.
        private var markerTookTap = false

        /// A finger or the mouse button came down on the map: whatever the last tap was waiting to
        /// open is off (the second tap of two, or the drag of a one-finger zoom).
        func touchLanded() {
            frontDayUnderTap = nil
            markerTookTap = false
        }

        @objc func mapTapped(_ recognizer: PlatformGestureRecognizer) {
            tapped()
            frontDayUnderTap = map.flatMap { frontDay(at: recognizer.location(in: $0)) }
        }

        @objc func frontTapped() {
            // Both, so a selection the app made between taps costs one tap at most.
            defer { touchLanded() }
            // Not by what is selected now: on iOS MapKit answers a tap a moment after this, so an
            // event open since before the tap still is. A marker it selects by then takes over from
            // the day; `hasMarker` is what keeps the day from opening over one at all.
            guard let date = frontDayUnderTap, !markerTookTap else { return }
            frontDayTapped(date)
        }

        /// The front line's chosen day, if `point` is on a place that changed hands that day and
        /// on no marker: those draw above the layer and are what the tap means (DESIGN.md §9).
        func frontDay(at point: CGPoint) -> String? {
            guard let map, let day = model.frontLine.chosenDay, let shapes = frontLine.shapes else { return nil }
            let place = MKMapPoint(map.convert(point, toCoordinateFrom: map))
            guard shapes.cell(at: place, among: model.frontLine.tappable) != nil,
                  !hasMarker(at: point, on: map) else { return nil }
            return day.date
        }

        /// A marker within its 44 pt target at `point`. By where it is drawn, not by what MapKit
        /// selects: which of the two hears a tap first isn't promised.
        private func hasMarker(at point: CGPoint, on map: MKMapView) -> Bool {
            let reach = CGRect(x: point.x, y: point.y, width: 0, height: 0).insetBy(dx: -44, dy: -44)
            let a = MKMapPoint(map.convert(CGPoint(x: reach.minX, y: reach.minY), toCoordinateFrom: map))
            let b = MKMapPoint(map.convert(CGPoint(x: reach.maxX, y: reach.maxY), toCoordinateFrom: map))
            let near = MKMapRect(x: min(a.x, b.x), y: min(a.y, b.y), width: abs(a.x - b.x), height: abs(a.y - b.y))
            return map.annotations(in: near).contains { item in
                // Hidden: beaten in a collision, or inside a circle MapKit drew.
                guard let annotation = item as? any MKAnnotation, let view = map.view(for: annotation),
                      !view.isHidden else { return false }
                let frame = view.convert(view.bounds, to: map)
                return frame.insetBy(dx: min(0, (frame.width - 44) / 2), dy: min(0, (frame.height - 44) / 2))
                    .contains(point)
            }
        }

        var fitWorldRequest = 0

        /// Front line changes (ADR 43): under everything else on the map.
        private lazy var frontLine: FrontLineMapLayer = {
            let layer = FrontLineMapLayer()
            layer.rebuilt = { [weak self] in self?.applyFrontLine() }
            return layer
        }()

        func applyFrontLine() {
            guard let map else { return }
            frontLine.apply(model.frontLine, to: map)
        }

        private var hazards = AnnotationSet(isConflict: false)
        /// The conflicts layer (ADR 27): its own events and clusters, never mixed with hazards.
        private var conflictSet = AnnotationSet(isConflict: true)
        /// The ash layer (ADR 38): its advisories, never clustered.
        private var ashSet = AnnotationSet(isConflict: false)
        /// An event's live annotation, in any layer.
        private func annotation(for id: UUID) -> EventAnnotation? {
            hazards.events[id] ?? conflictSet.events[id] ?? ashSet.events[id]
        }
        private var selectedID: UUID?
        /// Events Ask rings (`events.highlight`).
        private var highlighted: Set<UUID> = []
        /// The event whose marker joins no local cluster: the selected one, once MapKit put it in one,
        /// or once it replaced a freed one without a tap (see `apply(snapshot:)`). Always nil or the
        /// selected event after `apply`.
        private var freedID: UUID?
        /// Told the events of each local cluster MapKit draws, as its view arrives. Tests only: they
        /// catch a cluster that forms and goes between two polls. Nil in the app, which keeps nothing.
        var clusterAdded: ((Set<UUID>) -> Void)?
        private var localClustering = false
        private var staleSources: Set<String> = []
        private var detectionOverlay: DetectionOverlay?
        /// Live flights by address (ADR 28), moved in place on each refresh.
        private var aircraft: [String: AircraftAnnotation] = [:]
        private var selectedHex: String?
        private var appliedFlights: AircraftLayer?
        /// Military bases by Wikidata ID (ADR 29), added once per load of the list.
        private var bases: [String: BaseAnnotation] = [:]
        private var selectedBaseID: String?
        private var appliedBases: BaseLayer?
        /// Historic sites by Wikidata ID (ADR 30), kept across answers: a pan adds and removes
        /// only the sites that came into or left the answer.
        private var historicSites: [String: HistoricAnnotation] = [:]
        private var appliedChips: [HistoricSite] = []
        private var selectedSiteID: String?
        private var appliedHistoric: HistoricLayer?
        private var appliedSelectedSite: HistoricSite?
        private var historicDots: HistoricDotsOverlay?
        private var area: (geometry: EventGeometry?, event: HazardEvent, isStale: Bool, overlay: (any MKOverlay)?, track: CycloneTrack?)?

        init(model: LiveMapModel) {
            self.model = model
        }

        // MARK: Model → map

        func apply(snapshot: MapSnapshot?, selectedID: UUID?, highlighted: Set<UUID> = [], localClustering: Bool,
                   staleSources: Set<String>) {
            guard let map else { return }
            let reclustering = localClustering != self.localClustering
            // The highlight is style only: it never touches clustering (see the comment below).
            let restyle = selectedID != self.selectedID || staleSources != self.staleSources
                || highlighted != self.highlighted
            self.selectedID = selectedID
            self.highlighted = highlighted
            self.localClustering = localClustering
            self.staleSources = staleSources
            // The freed marker rejoins clusters once another event is selected. A marker tapped on
            // the map was standing apart from it (colliding, MapKit would have hidden or clustered
            // it), so it keeps its view, and VoiceOver its place. Opened any other way (a link in
            // the detail, a list), the new selection may be the freed one's twin at the same spot:
            // it takes the freed place in the same pass, or MapKit folds the two into a "2" for a
            // moment before `freeSelection(after:)` takes it out (SelectedMarkerTests).
            var renewing: Set<UUID> = []
            if let freed = freedID, freed != selectedID {
                freedID = isShowingSelected(selectedID, on: map) ? nil : selectedID
                renewing = [freed]
                if let freedID { renewing.insert(freedID) }
            }

            // A marker's `clusteringIdentifier` must never change while it is on the map: MapKit
            // keeps clustered views under their identifier, and on macOS a stale entry later
            // asks for an empty cluster with no identifier, which throws inside MapKit and
            // crashed the app on "Show the whole world" (2026-11-25). Crossing zoom 6, every
            // event marker is replaced instead, so `viewFor` configures fresh views.
            if reclustering {
                hazards.renewEvents().apply(to: map)
                conflictSet.renewEvents().apply(to: map)
                // Ash joins no cluster at any zoom, so its markers stay.
            } else if !renewing.isEmpty {
                renew(renewing, on: map)
            }
            if let snapshot { hazards.diff(snapshot).apply(to: map) }
            if restyle { restyleVisibleMarkers(on: map) }
            freeSelection(on: map)
            syncSelection(on: map)
        }

        /// Takes the selected event's marker out of the local cluster MapKit put it in: hidden there,
        /// the map wouldn't show which event is open. Only then, so a marker tapped directly keeps
        /// its view, and VoiceOver its place. Replaced like the others crossing zoom 6, because its
        /// `clusteringIdentifier` can't change in place.
        private func freeSelection(on map: MKMapView) {
            guard localClustering, let selectedID, freedID != selectedID,
                  let annotation = annotation(for: selectedID),
                  map.annotations.contains(where: { cluster in
                      (cluster as? MKClusterAnnotation)?.memberAnnotations.contains { $0 === annotation } == true
                  }) else { return }
            // `apply` leaves no other event freed; renewing one anyway keeps its identifier from
            // changing in place if that ever stops holding.
            var renewing: Set<UUID> = [selectedID]
            if let freedID { renewing.insert(freedID) }
            freedID = selectedID
            renew(renewing, on: map)
        }

        /// MapKit already shows `id` as selected: the reader tapped its marker.
        private func isShowingSelected(_ id: UUID?, on map: MKMapView) -> Bool {
            guard let id else { return false }
            return map.selectedAnnotations.contains { ($0 as? EventAnnotation)?.event.id == id }
        }

        private func renew(_ ids: Set<UUID>, on map: MKMapView) {
            hazards.renewEvents(only: ids).apply(to: map)
            conflictSet.renewEvents(only: ids).apply(to: map)
            ashSet.renewEvents(only: ids).apply(to: map)
        }

        /// The conflicts layer's snapshot; nil (layer off) removes every conflict annotation.
        func apply(conflicts: MapSnapshot?) {
            guard let map else { return }
            conflictSet.diff(conflicts ?? MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: .now))
                .apply(to: map)
            syncSelection(on: map)
        }

        /// The ash layer's snapshot; nil (layer off) removes every advisory.
        func apply(ash: MapSnapshot?) {
            guard let map else { return }
            ashSet.diff(ash ?? MapSnapshot(events: [], clusters: [], truncated: false, generatedAt: .now))
                .apply(to: map)
            syncSelection(on: map)
        }

        /// Adds, moves in place and removes aircraft; re-renders a marker only when it looks
        /// different or its selection changed. A no-op when neither layer nor selection changed.
        func apply(flights: AircraftLayer?, selectedHex: String?) {
            guard let map, flights != appliedFlights || selectedHex != self.selectedHex else { return }
            let oldSelected = self.selectedHex
            // Before adding: `viewFor` reads it for the new annotations.
            self.selectedHex = selectedHex
            appliedFlights = flights
            let list = flights?.aircraft ?? []
            let wanted = Set(list.map(\.hex))
            let gone = aircraft.filter { !wanted.contains($0.key) }
            if !gone.isEmpty {
                map.removeAnnotations(Array(gone.values))
                for hex in gone.keys { aircraft[hex] = nil }
            }
            var added: [AircraftAnnotation] = []
            for a in list {
                if let existing = aircraft[a.hex] {
                    let changed = !AircraftMarkerView.looksSame(existing.aircraft, a)
                    existing.update(a)
                    if changed || (a.hex == selectedHex) != (a.hex == oldSelected),
                       let view = map.view(for: existing) as? AircraftMarkerView {
                        view.configure(a, isSelected: a.hex == selectedHex)
                    }
                } else {
                    let annotation = AircraftAnnotation(a)
                    aircraft[a.hex] = annotation
                    added.append(annotation)
                }
            }
            if !added.isEmpty { map.addAnnotations(added) }
            if let old = oldSelected, old != selectedHex, let annotation = aircraft[old] {
                map.deselectAnnotation(annotation, animated: false)
                (map.view(for: annotation) as? AircraftMarkerView)?.configure(annotation.aircraft, isSelected: false)
            }
        }

        /// Adds the whole list when it arrives and removes it when the layer goes off; between
        /// those only a selection changes, which re-renders two markers. The list's equality
        /// check is cheap when unchanged: the same array storage compares equal at once.
        func apply(bases layer: BaseLayer?, selectedID: String?) {
            guard let map else { return }
            let oldSelected = selectedBaseID
            // Before adding: `viewFor` reads it for the new annotations.
            selectedBaseID = selectedID
            if layer != appliedBases {
                appliedBases = layer
                // Emptied first: removing deselects, and `didDeselect` must not take that for
                // the user clearing the selection.
                let old = Array(bases.values)
                bases = [:]
                if !old.isEmpty { map.removeAnnotations(old) }
                let added = (layer?.bases ?? []).map(BaseAnnotation.init)
                for a in added { bases[a.base.id] = a }
                if !added.isEmpty { map.addAnnotations(added) }
                return
            }
            guard selectedID != oldSelected else { return }
            for id in [oldSelected, selectedID].compactMap({ $0 }) {
                guard let annotation = bases[id] else { continue }
                if id == oldSelected { map.deselectAnnotation(annotation, animated: false) }
                (map.view(for: annotation) as? BaseMarkerView)?.configure(annotation.base, isSelected: id == selectedID)
            }
        }

        /// From zoom 8, adds and removes the chips that entered or left (every site, or past the
        /// chip limit the best known in the view, over the dots), keeping the rest; the dots and
        /// the grid are an overlay swapped with the answer. The selected site keeps its marker while
        /// the answer leaves it out (a grid, or a pan away), so the sheet's site stays on the map.
        func apply(historic layer: HistoricLayer?, chips: [HistoricSite], selected: HistoricSite?) {
            guard let map, layer != appliedHistoric || chips != appliedChips || selected != appliedSelectedSite
            else { return }
            appliedChips = chips
            let oldSelected = selectedSiteID
            // Before adding: `viewFor` reads it for the new annotations.
            selectedSiteID = selected?.id
            appliedSelectedSite = selected
            if layer != appliedHistoric {
                appliedHistoric = layer
                apply(historicDots: layer)
            }

            var wanted = chips
            if let selected, !wanted.contains(where: { $0.id == selected.id }) { wanted.append(selected) }
            let ids = Set(wanted.map(\.id))
            // Out of the dictionary before MapKit hears of it: removing the selected annotation
            // deselects it at once, and `didDeselect` must not take that for the user's tap.
            let gone = historicSites.filter { !ids.contains($0.key) }
            for id in gone.keys { historicSites[id] = nil }
            if !gone.isEmpty { map.removeAnnotations(Array(gone.values)) }
            var added: [HistoricAnnotation] = []
            for site in wanted where historicSites[site.id]?.site != site {
                if let old = historicSites[site.id] {
                    historicSites[site.id] = nil
                    map.removeAnnotation(old)
                }
                let annotation = HistoricAnnotation(site)
                historicSites[site.id] = annotation
                added.append(annotation)
            }
            if !added.isEmpty { map.addAnnotations(added) }

            if selectedSiteID != oldSelected {
                for id in [oldSelected, selectedSiteID].compactMap({ $0 }) {
                    guard let annotation = historicSites[id] else { continue }
                    if id == oldSelected { map.deselectAnnotation(annotation, animated: false) }
                    (map.view(for: annotation) as? HistoricMarkerView)?
                        .configure(annotation.site, isSelected: id == selectedSiteID)
                }
            }
            // MapKit's own selection follows the model's, as events' does: a site the app chose
            // (`SHIELD_SITE`, an annotation replaced by a changed site) is then cleared by a tap on
            // empty map like one the user tapped.
            if let selectedSiteID, let annotation = historicSites[selectedSiteID],
               !map.selectedAnnotations.contains(where: { $0 === annotation }) {
                map.selectAnnotation(annotation, animated: false)
            }
        }

        /// The grid, or sites too many for chips, as dots under everything else on the map: the
        /// selected event's footprint, the detections and every marker.
        private func apply(historicDots layer: HistoricLayer?) {
            guard let map else { return }
            if let old = historicDots { map.removeOverlay(old) }
            historicDots = nil
            guard let layer, !layer.drawsChips else { return }
            switch layer.content {
            case .grid(let cells, _) where cells.isEmpty: return
            case .points(let sites, _) where sites.isEmpty: return
            default: break
            }
            let overlay = HistoricDotsOverlay(layer.content)
            // Over the front line, which stays at the bottom (DESIGN.md §9, layer order).
            if let front = frontLine.overlay {
                map.insertOverlay(overlay, above: front)
            } else {
                map.insertOverlay(overlay, at: 0, level: .aboveRoads)
            }
            historicDots = overlay
        }

        /// Swaps the detection overlay when its data changes; an empty layer removes it.
        func apply(detections: DetectionLayer) {
            guard let map, detections != detectionOverlay?.layer ?? .empty else { return }
            if let old = detectionOverlay { map.removeOverlay(old) }
            detectionOverlay = nil
            guard !detections.isEmpty else { return }
            let overlay = DetectionOverlay(detections)
            map.addOverlay(overlay, level: .aboveRoads)
            detectionOverlay = overlay
        }

        /// Shows the selected event's footprint under everything else, and a storm's forecast
        /// track over its cone; replaces them when the selection or the event changes. The track
        /// comes from the event, so it shows before the detail (and the cone) loads.
        func apply(area geometry: EventGeometry?, of event: HazardEvent?) {
            guard let map else { return }
            let stale = event.map { staleSources.contains($0.source) } ?? false
            if let area, area.geometry == geometry, area.event == event, area.isStale == stale { return }
            if let old = area?.overlay { map.removeOverlay(old) }
            if let old = area?.track { map.removeOverlay(old) }
            area = nil
            guard let event else { return }
            let overlay = geometry.flatMap(EventArea.overlay(for:))
            let track = EventArea.track(for: event)
            guard overlay != nil || track != nil else { return }
            // Recorded first: MapKit asks for the renderer during the insert, and caches it.
            area = (geometry, event, stale, overlay, track)
            // Below the detection layer (DESIGN.md §9, layer order), above the historic grid and
            // the front line; the track just above the cone.
            var below: (any MKOverlay)? = historicDots ?? frontLine.overlay
            for shape in [overlay, track].compactMap({ $0 }) {
                if let below {
                    map.insertOverlay(shape, above: below)
                } else {
                    map.insertOverlay(shape, at: 0, level: .aboveRoads)
                }
                below = shape
            }
        }

        private func restyleVisibleMarkers(on map: MKMapView) {
            for annotation in [hazards.events.values, conflictSet.events.values, ashSet.events.values].joined() {
                guard let view = map.view(for: annotation) as? EventMarkerView else { continue }
                configure(view, for: annotation)
            }
        }

        private func syncSelection(on map: MKMapView) {
            let current = map.selectedAnnotations.compactMap { $0 as? EventAnnotation }.first
            guard current?.event.id != selectedID else { return }
            if let selectedID, let annotation = annotation(for: selectedID) {
                map.selectAnnotation(annotation, animated: true)
            } else if let current {
                map.deselectAnnotation(current, animated: true)
            }
        }

        private func configure(_ view: EventMarkerView, for annotation: EventAnnotation) {
            let e = annotation.event
            view.configure(e, isStale: staleSources.contains(e.source), isSelected: e.id == selectedID,
                           isHighlighted: highlighted.contains(e.id),
                           localClustering: localClustering && e.id != freedID)
        }

        // MARK: Camera

        func fitWorld() {
            map?.setRegion(Self.worldRegion, animated: true)
        }

        var focusID: UUID?
        /// The last focus, when it came and the cover it was framed for.
        var lastFocus: (focus: MapFocus, at: Date, cover: CGFloat)?
        /// The inspector's cover of the trailing edge (iPad). MapKit leaves the bottom margin out
        /// of `setVisibleMapRect` by itself but not this one, so `show` pads for it.
        var trailingCover: CGFloat = 0
        /// A focus that came before the map had a size.
        var pendingFocus: (focus: MapFocus, cover: CGFloat)?

        /// A searched place or a country, framed in the part of the map nothing covers. The
        /// sheet is the map's bottom layout margin (`bottomCover`), which MapKit leaves out by
        /// itself; the padding keeps clear of the status capsule and the controls. A point-sized
        /// region (a small town) still shows its surroundings. Works across ±180°, where the
        /// rect simply runs past the world's edge.
        func show(_ focus: MapFocus, bottomCover: CGFloat) {
            guard let map else { return }
            // Before the map has a real size (launch), keep the focus for the next update.
            guard map.bounds.width > 120, map.bounds.height > 240 else {
                pendingFocus = (focus, bottomCover)
                return
            }
            let region = focus.region, animated = focus.animated, keepsScale = focus.keepsScale
            pendingFocus = nil
            #if os(iOS)
            let padding = UIEdgeInsets(top: 104, left: 24, bottom: 24, right: 72 + trailingCover)
            let margins = map.directionalLayoutMargins.bottom
            #else
            let padding = NSEdgeInsets(top: 72, left: 32, bottom: 56, right: 80)
            let margins: CGFloat = 0
            #endif
            if keepsScale {
                // The room left, in points; the region's degrees per point over the whole width kept
                // across it, and its height following the room's shape so the width decides.
                let roomWidth = max(map.bounds.width - padding.left - padding.right, 1)
                let roomHeight = max(map.bounds.height - padding.top - padding.bottom - margins, 1)
                let lonSpan = max(region.span.longitudeDelta * roomWidth / map.bounds.width, 0.0005)
                let width = MKMapSize.world.width * lonSpan / 360
                let center = MKMapPoint(region.center)
                let height = width * roomHeight / roomWidth
                let rect = MKMapRect(x: center.x - width / 2, y: center.y - height / 2, width: width, height: height)
                map.setVisibleMapRect(rect, edgePadding: padding, animated: animated)
                return
            }
            let latSpan = max(region.span.latitudeDelta, 0.5)
            let lonSpan = max(region.span.longitudeDelta, 0.5)
            let north = MKMapPoint(CLLocationCoordinate2D(latitude: min(region.center.latitude + latSpan / 2, 85),
                                                          longitude: region.center.longitude))
            let south = MKMapPoint(CLLocationCoordinate2D(latitude: max(region.center.latitude - latSpan / 2, -85),
                                                          longitude: region.center.longitude))
            let width = MKMapSize.world.width * lonSpan / 360
            let center = MKMapPoint(region.center)
            let rect = MKMapRect(x: center.x - width / 2, y: north.y, width: width, height: south.y - north.y)
            map.setVisibleMapRect(rect, edgePadding: padding, animated: animated)
        }

        /// Zooms to a server cluster's members. Co-located members have a zero-area box, so the
        /// fit never goes below a quarter of the current span: two zoom levels in, enough for the
        /// server to split or, from zoom 6, for MapKit to take over (backend, 2026-11-18).
        private func zoom(to box: GeoBox, on map: MKMapView) {
            let current = map.region.span
            let lonSpan = max(box.longitudeSpan * 1.4, current.longitudeDelta / 4)
            let latSpan = max((box.maxLatitude - box.minLatitude) * 1.4, current.latitudeDelta / 4)
            let center = CLLocationCoordinate2D(
                latitude: (box.minLatitude + box.maxLatitude) / 2,
                longitude: (box.minLongitude + box.maxLongitude) / 2
            )
            let region = MKCoordinateRegion(center: center, span: MKCoordinateSpan(latitudeDelta: latSpan, longitudeDelta: lonSpan))
            map.setRegion(map.regionThatFits(region), animated: true)
        }

        // MARK: MKMapViewDelegate

        /// DESIGN.md §13 `arrive`: a live arrival fades in and scales up from 0.6 (a plain fade
        /// under Reduce Motion). Only events the model names as arrivals; a reload's markers
        /// just appear.
        func mapView(_ mapView: MKMapView, didAdd views: [MKAnnotationView]) {
            if let clusterAdded {
                for case let cluster as MKClusterAnnotation in views.map(\.annotation) {
                    clusterAdded(Set(cluster.memberAnnotations.compactMap { ($0 as? EventAnnotation)?.event.id }))
                }
            }
            freeSelection(after: views, on: mapView)
            for view in views {
                guard let a = view.annotation as? EventAnnotation, model.arrivals.contains(a.event.id) else { continue }
                model.arrived(a.event.id)
                Self.arrive(view)
            }
        }

        private static func arrive(_ view: MKAnnotationView) {
            #if os(iOS)
            let reduceMotion = UIAccessibility.isReduceMotionEnabled
            let layer = view.layer
            // UIKit layers scale about their centre.
            let from = CATransform3DMakeScale(0.6, 0.6, 1)
            #else
            let reduceMotion = NSWorkspace.shared.accessibilityDisplayShouldReduceMotion
            view.wantsLayer = true
            guard let layer = view.layer else { return }
            // AppKit layers anchor at the corner: scale about the centre explicitly.
            let mid = CGPoint(x: layer.bounds.midX, y: layer.bounds.midY)
            let from = CATransform3DConcat(
                CATransform3DConcat(CATransform3DMakeTranslation(-mid.x, -mid.y, 0), CATransform3DMakeScale(0.6, 0.6, 1)),
                CATransform3DMakeTranslation(mid.x, mid.y, 0))
            #endif
            let fade = CABasicAnimation(keyPath: "opacity")
            fade.fromValue = 0
            fade.toValue = 1
            var animations: [CAAnimation] = [fade]
            if !reduceMotion {
                let grow = CABasicAnimation(keyPath: "transform")
                grow.fromValue = NSValue(caTransform3D: from)
                grow.toValue = NSValue(caTransform3D: CATransform3DIdentity)
                animations.append(grow)
            }
            let group = CAAnimationGroup()
            group.animations = animations
            group.duration = 0.4 // tokens.json motion.arrive
            group.timingFunction = CAMediaTimingFunction(name: .easeOut)
            layer.add(group, forKey: "arrive")
        }

        func mapView(_ mapView: MKMapView, viewFor annotation: any MKAnnotation) -> MKAnnotationView? {
            switch annotation {
            case let a as EventAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: EventMarkerView.reuseID, for: a)
                if let view = view as? EventMarkerView { configure(view, for: a) }
                return view
            case let a as ServerClusterAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: ServerClusterView.reuseID, for: a)
                (view as? ServerClusterView)?.configure(a.cluster, isConflict: a.isConflict)
                return view
            case let a as AircraftAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: AircraftMarkerView.reuseID, for: a)
                (view as? AircraftMarkerView)?.configure(a.aircraft, isSelected: a.aircraft.hex == selectedHex)
                return view
            case let a as BaseAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: BaseMarkerView.reuseID, for: a)
                (view as? BaseMarkerView)?.configure(a.base, isSelected: a.base.id == selectedBaseID)
                return view
            case let a as HistoricAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: HistoricMarkerView.reuseID, for: a)
                (view as? HistoricMarkerView)?.configure(a.site, isSelected: a.site.id == selectedSiteID)
                return view
            case let a as MKClusterAnnotation:
                let view = mapView.dequeueReusableAnnotationView(withIdentifier: LocalClusterView.reuseID, for: a)
                (view as? LocalClusterView)?.configure(a)
                return view
            default:
                return nil
            }
        }

        func mapView(_ mapView: MKMapView, rendererFor overlay: any MKOverlay) -> MKOverlayRenderer {
            if let overlay = overlay as? DetectionOverlay { return DetectionRenderer(overlay) }
            if let overlay = overlay as? FrontLineOverlay { return FrontLineRenderer(overlay) }
            if let overlay = overlay as? HistoricDotsOverlay { return HistoricDotsRenderer(overlay) }
            if let area, overlay === area.overlay || overlay === area.track {
                return EventArea.renderer(for: overlay, event: area.event, isStale: staleSources.contains(area.event.source))
            }
            return MKOverlayRenderer(overlay: overlay)
        }

        func mapView(_ mapView: MKMapView, regionDidChangeAnimated animated: Bool) {
            let r = mapView.region
            model.viewportDidChange(MapViewport(
                centerLatitude: r.center.latitude, centerLongitude: r.center.longitude,
                latitudeSpan: r.span.latitudeDelta, longitudeSpan: r.span.longitudeDelta,
                widthPoints: mapView.bounds.width
            ))
        }

        /// MapKit made new clusters (a zoom, or the first ones): the selected event may be in one.
        private func freeSelection(after views: [MKAnnotationView], on map: MKMapView) {
            guard selectedID != nil, views.contains(where: { $0.annotation is MKClusterAnnotation }) else { return }
            // Not while MapKit is still adding them.
            Task { @MainActor [weak self, weak map] in
                // A tap on empty map in between already cleared the model; the next update
                // deselects. Selecting it again here would undo the tap.
                guard let self, let map, self.selectedID == self.model.selectedEventID else { return }
                self.freeSelection(on: map)
                self.syncSelection(on: map)
            }
        }

        func mapView(_ mapView: MKMapView, didSelect view: MKAnnotationView) {
            markerTookTap = true
            switch view.annotation {
            case let a as EventAnnotation:
                model.selectedEventID = a.event.id
            case let a as AircraftAnnotation:
                model.selectedAircraftHex = a.aircraft.hex
            case let a as BaseAnnotation:
                model.selectedBaseID = a.base.id
            case let a as HistoricAnnotation:
                model.selectedHistoricID = a.site.id
            case let a as ServerClusterAnnotation:
                mapView.deselectAnnotation(a, animated: false)
                // A tap lists the circle's events in the sheet (owner, 2026-12-19). Conflicts
                // come from their own request, and replay's circles are of then: those zoom in.
                if a.isConflict || !model.open(a.cluster) { zoom(to: a.cluster.box, on: mapView) }
            case let a as MKClusterAnnotation:
                mapView.deselectAnnotation(a, animated: false)
                // Conflicts cluster apart from hazards, and zoom in like the server's conflict circles.
                let events = a.memberAnnotations.compactMap { ($0 as? EventAnnotation)?.event }
                if !model.isReplaying, events.count == a.memberAnnotations.count,
                   !events.contains(where: { $0.type == .conflict }) {
                    model.open(clustered: events)
                } else {
                    mapView.showAnnotations(a.memberAnnotations, animated: true)
                }
            default:
                break
            }
        }

        func mapView(_ mapView: MKMapView, didDeselect view: MKAnnotationView) {
            guard let annotation = view.annotation else { return }
            if let a = annotation as? AircraftAnnotation {
                // A tap on empty map clears it; a refresh never replaces the annotation.
                if model.selectedAircraftHex == a.aircraft.hex, aircraft[a.aircraft.hex] === a {
                    model.selectedAircraftHex = nil
                }
                return
            }
            if let a = annotation as? BaseAnnotation {
                // A tap on empty map clears it; a reload of the list replaces every annotation.
                if model.selectedBaseID == a.base.id, bases[a.base.id] === a {
                    model.selectedBaseID = nil
                }
                return
            }
            if let a = annotation as? HistoricAnnotation {
                // A tap on empty map clears it; an answer that drops or replaces the annotation
                // has already taken it out of `historicSites`.
                if model.selectedHistoricID == a.site.id, historicSites[a.site.id] === a {
                    model.selectedHistoricID = nil
                }
                return
            }
            // A refresh replaces a changed event's annotation, which deselects the old one; only
            // a deselect of the live annotation means the user cleared the selection.
            guard let a = annotation as? EventAnnotation, self.annotation(for: a.event.id) === a,
                  model.selectedEventID == a.event.id else { return }
            model.selectedEventID = nil
        }
    }
}

#if os(iOS)
extension HazardMapView: UIViewRepresentable {
    func makeUIView(context: Context) -> MKMapView { makeMap(context.coordinator) }
    func updateUIView(_ uiView: MKMapView, context: Context) {
        // Lifts the attribution above whatever covers the map's bottom edge (the peeking sheet),
        // plus the home indicator's inset, which the sheet sits above. The window's inset, not
        // the map's: the map's own safe area grows strangely under a medium sheet.
        let cover = bottomCover + (uiView.window?.safeAreaInsets.bottom ?? 0)
        if uiView.directionalLayoutMargins.bottom != cover {
            uiView.directionalLayoutMargins.bottom = cover
        }
        update(context.coordinator)
    }
}
#else
extension HazardMapView: NSViewRepresentable {
    func makeNSView(context: Context) -> MKMapView { makeMap(context.coordinator) }
    func updateNSView(_ nsView: MKMapView, context: Context) { update(context.coordinator) }
}
#endif

/// One layer's annotations by id. Only changed ones are touched, so a refresh doesn't flicker
/// the map.
@MainActor
private struct AnnotationSet {
    let isConflict: Bool
    var events: [UUID: EventAnnotation] = [:]
    var clusters: [String: ServerClusterAnnotation] = [:]

    init(isConflict: Bool) { self.isConflict = isConflict }

    /// What to take off the map and put on it. Applied by the caller once the set's mutation has
    /// ended: removing the selected annotation calls `didDeselect` at once, which reads the
    /// sets, and a read during a `mutating` call is an exclusivity violation (a trap).
    @MainActor struct Changes {
        var removed: [any MKAnnotation] = []
        var added: [any MKAnnotation] = []

        func apply(to map: MKMapView) {
            if !removed.isEmpty { map.removeAnnotations(removed) }
            if !added.isEmpty { map.addAnnotations(added) }
        }
    }

    /// Replaces every event annotation (or those in `ids`) with a new one for the same event, so
    /// MapKit drops the old views and asks `viewFor` again. Replaced in the set before removal:
    /// `didDeselect` then sees the old selected annotation is no longer the live one and keeps
    /// the selection.
    mutating func renewEvents(only ids: Set<UUID>? = nil) -> Changes {
        let old = events.filter { ids?.contains($0.key) ?? true }
        let new = old.mapValues { EventAnnotation($0.event) }
        events.merge(new) { $1 }
        return Changes(removed: Array(old.values), added: Array(new.values))
    }

    mutating func diff(_ snapshot: MapSnapshot) -> Changes {
        var removed: [any MKAnnotation] = []
        var added: [any MKAnnotation] = []

        let incoming = Dictionary(snapshot.events.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        for (id, annotation) in events where incoming[id] != annotation.event {
            removed.append(annotation)
            events[id] = nil
        }
        for (id, event) in incoming where events[id] == nil {
            let annotation = EventAnnotation(event)
            events[id] = annotation
            added.append(annotation)
        }

        let incomingClusters = Dictionary(snapshot.clusters.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        for (id, annotation) in clusters where incomingClusters[id] != annotation.cluster {
            removed.append(annotation)
            clusters[id] = nil
        }
        for (id, cluster) in incomingClusters where clusters[id] == nil {
            let annotation = ServerClusterAnnotation(cluster, isConflict: isConflict)
            clusters[id] = annotation
            added.append(annotation)
        }

        return Changes(removed: removed, added: added)
    }
}

#if os(iOS)
typealias PlatformGestureRecognizer = UIGestureRecognizer
typealias PlatformGestureRecognizerDelegate = UIGestureRecognizerDelegate
#else
typealias PlatformGestureRecognizer = NSGestureRecognizer
typealias PlatformGestureRecognizerDelegate = NSGestureRecognizerDelegate
#endif

// The app's taps run beside MapKit's own recognizers, never instead of them.
extension HazardMapView.Coordinator: PlatformGestureRecognizerDelegate {
    func gestureRecognizer(_ gestureRecognizer: PlatformGestureRecognizer,
                           shouldRecognizeSimultaneouslyWith other: PlatformGestureRecognizer) -> Bool { true }

    func gestureRecognizer(_ gestureRecognizer: PlatformGestureRecognizer,
                           shouldRequireFailureOf other: PlatformGestureRecognizer) -> Bool {
        gestureRecognizer === frontTap && other === doubleTap
    }

    // Asked as each touch lands, before any recognizer or marker acts on it.
    #if os(iOS)
    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        touchLanded()
        return true
    }
    #else
    func gestureRecognizer(_ gestureRecognizer: NSGestureRecognizer,
                           shouldAttemptToRecognizeWith event: NSEvent) -> Bool {
        if event.type == .leftMouseDown { touchLanded() }
        return true
    }
    #endif
}
