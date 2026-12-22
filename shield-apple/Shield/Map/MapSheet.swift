#if os(iOS)
import ShieldCore
import SwiftUI

/// What the iOS bottom sheet shows (DESIGN.md §10 shells). Peek: the search field over a
/// one-line stat strip (owner, 2026-11-19). Medium: the full strip and the event list, or the
/// selected event's detail. Large: the same with room for all of it (S3.5). While searching, the
/// results replace the list. A country's overview (S3.4) replaces the strip and list until
/// closed; an event opened from it goes back to it.
struct MapSheet: View {
    @Bindable var model: LiveMapModel
    @Bindable var search: MapSearch
    /// The open country, if any.
    var country: CountryOverview?
    /// The filter sheet, presented from here: a second sheet from the map screen would fail
    /// while this one is up.
    @Binding var showsFilters: Bool
    @Binding var showsSources: Bool
    /// Settings, from the header's gear; presented from here, as only the sheet can present over
    /// itself.
    @Binding var showsSettings: Bool
    /// The sheet sits on its peek detent.
    var isPeek: Bool
    var zoomOut: () -> Void
    /// A search result was chosen: an event (select it) or a place (move the map there).
    var selectEvent: (HazardEvent) -> Void
    var selectPlace: (MapSearch.Place) -> Void
    var selectCountry: (Country) -> Void
    var closeCountry: () -> Void
    /// A tapped circle's list: the name for a country code, and framing the circle on the map.
    var countryName: (String) -> String
    var zoomTo: (GeoBox) -> Void
    /// The selected event in full (DESIGN.md §10.3), built by the map screen.
    var eventDetail: (HazardEvent) -> EventDetailView
    /// A front line day's changes (DESIGN.md §10.10), built by the map screen, and opening one.
    var frontDetail: (FrontDay) -> FrontDetailView
    var openFrontDay: (String) -> Void
    var frontFocus: AccessibilityFocusState<FrontFocus?>.Binding
    /// The height the peek needs for the search field and compact strip; grows with Dynamic Type.
    var peekHeightChanged: (CGFloat) -> Void
    /// The height of the sheet's content as it is dragged or settles.
    var heightChanged: (CGFloat) -> Void

    @FocusState private var searchFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            if let aircraft = model.selectedAircraft, !search.isActive {
                ScrollView {
                    AircraftDetailView(aircraft: aircraft, layer: model.flights,
                                       close: { model.selectedAircraftHex = nil })
                    .padding(.horizontal, ShieldSpace.s5)
                    .padding(.top, ShieldSpace.s5)
                    .padding(.bottom, ShieldSpace.s4)
                }
                .transition(.opacity)
            } else if let base = model.selectedBase, !search.isActive {
                ScrollView {
                    BaseDetailView(base: base, layer: model.bases, close: { model.selectedBaseID = nil })
                    .padding(.horizontal, ShieldSpace.s5)
                    .padding(.top, ShieldSpace.s5)
                    .padding(.bottom, ShieldSpace.s4)
                }
                .transition(.opacity)
            } else if let site = model.selectedHistoricSite, !search.isActive {
                ScrollView {
                    HistoricDetailView(site: site, layer: model.historic, close: { model.selectedHistoricID = nil })
                    .padding(.horizontal, ShieldSpace.s5)
                    .padding(.top, ShieldSpace.s5)
                    .padding(.bottom, ShieldSpace.s4)
                }
                .transition(.opacity)
            } else if let day = model.frontLine.openDay, !search.isActive {
                ScrollView {
                    frontDetail(day)
                    .padding(.horizontal, ShieldSpace.s5)
                    .padding(.top, ShieldSpace.s5)
                    .padding(.bottom, ShieldSpace.s4)
                }
                .id(day.date) // each day opens at its top
                .transition(.opacity)
            } else if let event = model.selectedEvent, !search.isActive {
                // Each event opens at its top. The stack stays, so one event gives way to another at
                // once, and only the way to and from the list fades.
                ZStack {
                    ScrollView {
                        // At medium its top (title, both severities, kind and times) is in view;
                        // the rest scrolls, and fills the sheet at large.
                        eventDetail(event)
                        .padding(.horizontal, ShieldSpace.s5)
                        .padding(.top, ShieldSpace.s5)
                        .padding(.bottom, ShieldSpace.s4)
                    }
                    .id(event.id)
                    .transition(.identity)
                }
                .transition(.opacity)
            } else if let area = model.openArea, !search.isActive {
                ClusterAreaView(area: area, model: model, countryName: countryName,
                                zoomIn: { zoomTo(area.box) }, close: model.closeArea, selectEvent: selectEvent)
                    .transition(.opacity)
            } else if let country, !search.isActive {
                CountryView(overview: country, model: model, close: closeCountry, selectEvent: selectEvent)
                    .transition(.opacity)
            } else {
                header
                Rectangle()
                    .fill(Color.ink.opacity(ShieldAlpha.hairline))
                    .frame(height: 1)
                // An overlay, so at peek the content is cut off below the header instead of
                // pushing the header out of the sheet.
                Color.clear
                    .overlay(alignment: .top) {
                        if search.isActive {
                            MapSearchResults(search: search, model: model,
                                             selectEvent: choose, selectPlace: choose,
                                             selectCountry: choose)
                        } else {
                            EventList(model: model, zoomOut: zoomOut)
                        }
                    }
                    .clipped()
                    .transition(.opacity)
            }
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { heightChanged($0) }
        .animation(ShieldMotion.spring, value: model.selectedEventID)
        .animation(ShieldMotion.standard, value: model.frontLine.openDate)
        .animation(ShieldMotion.standard, value: country?.iso2)
        .animation(ShieldMotion.standard, value: model.openArea.map(ObjectIdentifier.init))
        .animation(ShieldMotion.standard, value: search.isActive)
        .sheet(isPresented: $showsSources) { sourcesSheet }
        .sheet(isPresented: $showsSettings) {
            NavigationStack { SettingsView(done: { showsSettings = false }) }
                .presentationDetents([.large])
                .presentationBackground(Color.panel)
                .preferredColorScheme(.dark)
        }
        .sheet(isPresented: $showsFilters) {
            NavigationStack {
                FilterSheet(model: model, done: { showsFilters = false })
            }
            .presentationDetents([.large])
            .presentationBackground(Color.panel)
            .preferredColorScheme(.dark)
        }
    }

    /// A muted 44 pt glyph in the header row.
    private func headerButton(_ symbol: String, label: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(ShieldFont.body.weight(.semibold))
                .foregroundStyle(Color.muted)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s3) {
            HStack(spacing: ShieldSpace.s2) {
                MapSearchField(search: search, focused: $searchFocused)
                // DESIGN.md §10 shells: Sources opens from the sheet's header, and Settings
                // beside it (the status capsule has no room for it on the narrowest phones).
                if !search.isActive {
                    headerButton("antenna.radiowaves.left.and.right", label: "Sources") { showsSources = true }
                    headerButton("gearshape", label: "Settings") { showsSettings = true }
                }
            }
            // Compact at peek, where the map needs the room; the big numbers above it. Gone
            // while searching: the results need the room.
            if !search.isActive || isPeek {
                StatStrip(cells: StatStrip.Cell.liveMap(model.countedSnapshot, includesResolved: model.shownQuery.includeResolved), style: isPeek ? .compact : .full,
                          query: model.shownQuery, tap: { model.query = model.query.toggling($0) })
            }
            // From half height up; at peek the strip keeps its one line and the key stays on the map.
            if !isPeek, !search.isActive {
                FrontHeadline(front: model.frontLine, focus: frontFocus, open: openFrontDay)
            }
        }
        .padding(.horizontal, ShieldSpace.s5)
        .padding(.top, ShieldSpace.s4)
        .padding(.bottom, ShieldSpace.s3)
        .fixedSize(horizontal: false, vertical: true)
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height in
            // Only the peek layout sets the peek detent; the full strip is taller.
            if isPeek { peekHeightChanged(height) }
        }
    }

    private var sourcesSheet: some View {
        NavigationStack {
            SourcesView(model: model, done: { showsSources = false })
        }
        .presentationDetents([.large])
        .presentationBackground(Color.panel)
        .preferredColorScheme(.dark)
    }

    private func choose(_ event: HazardEvent) {
        searchFocused = false
        search.end()
        selectEvent(event)
    }

    private func choose(_ country: Country) {
        searchFocused = false
        selectCountry(country)
    }

    private func choose(_ place: MapSearch.Place) {
        searchFocused = false
        selectPlace(place)
    }
}

/// The sheet's surface: the one place a panel floats over the map, so it is material with a
/// canvas tint (DESIGN.md §8), and opaque `panel` when transparency is reduced (§14).
struct MapSheetBackground: View {
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var contrast

    var body: some View {
        if reduceTransparency || contrast == .increased {
            Color.panel
        } else {
            Rectangle().fill(.ultraThinMaterial).overlay(Color.canvas.opacity(0.4))
        }
    }
}
#endif
