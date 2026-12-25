import MapKit
import ShieldCore
import SwiftUI

/// The global live map (DESIGN.md §10.1): the map always on screen, a status capsule on top and
/// floating controls. Every state keeps the map: loading shows a progress line, failures keep
/// the last data and say how old it is.
///
/// Two shells (DESIGN.md §10). Compact width (iPhone) is the full-screen map under a sheet with
/// three detents. macOS and regular width (iPad) put the stat strip and the event list in a
/// sidebar and show the selected event as a card on the map.
struct MapScreen: View {
    @Bindable var model: LiveMapModel
    /// Nil without an API (sample data): no Ask.
    var ask: AskController? = nil
    /// What Ask's panel covers: whatever was open when Ask opened, while it stays open. Anything in
    /// front that is not covered was opened since, and stacks over the panel with "‹ Ask"
    /// (DESIGN.md §10.9).
    @State private var coveredByAsk: Set<AskFront> = []
    /// iPhone: the composer has the keyboard, so Ask's moves leave the sheet where it is.
    @State private var askEditing = false
    /// The latest Ask move waiting for the sheet to come down; a newer one replaces it.
    @State private var framing: Task<Void, Never>?
    /// Mac and iPad: a country Ask opened, stacked in the inspector. The sidebar's own country
    /// (`country`) stays as the reader left it.
    @State private var askCountry: CountryOverview?
    @State private var fitWorldRequest = 0
    @State private var search = MapSearch()
    @State private var showsFilters = false
    @State private var showsSources = false
    @State private var showsSettings = false
    @Environment(\.timeStyle) private var timeStyle
    /// Where a chosen place moves the map.
    @State private var focus: MapFocus?
    /// The country whose overview is open (S3.4).
    @State private var country: CountryOverview?
    /// The sidebar holds the list and its notices; the map repeats them only when it's hidden.
    @State private var columnVisibility = NavigationSplitViewVisibility.automatic
    @FocusState private var sidebarSearchFocused: Bool
    /// The sidebar's section (DESIGN.md §10, macOS and iPad).
    @State private var section = SidebarSection.monitor
    /// The countries list failed to load (the Countries section offers Retry).
    @State private var countriesFailed = false
    /// The map layer's trailing safe-area inset. iPadOS gives the inspector as one, and the map,
    /// which ignores the safe area, runs on underneath it; framing has to leave that part out.
    @State private var mapTrailingInset: CGFloat = 0
    /// ⌥⌘I or the toolbar hid the inspector; the selection stays, and the next one shows it again.
    @State private var inspectorHidden = false
    /// When ⌥⌘I last hid or showed it: the Mac writes `false` back through the binding a moment
    /// after a hide, and after a fast hide-and-show that late write would clear the selection.
    @State private var inspectorToggledAt: Date?
    @Environment(\.accessibilityReduceMotion) private var reduceMotionForToast
    /// VoiceOver goes back to the headline when a front line day closes (Layers at peek).
    @AccessibilityFocusState private var frontFocus: FrontFocus?
    /// Flights poll only while the window can be seen: the feed's quota is shared server-wide.
    @Environment(\.scenePhase) private var scenePhase
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var sizeClass
    @State private var peekHeight = MapScreen.defaultPeekHeight
    @State private var detent = PresentationDetent.height(MapScreen.defaultPeekHeight)
    @State private var sheetHeight: CGFloat = 0
    /// Where the sheet was when search opened it to large, to go back on Cancel.
    @State private var detentBeforeSearch: PresentationDetent?
    #endif

    var body: some View {
        shell
            .background(Color.canvas)
            .task { await model.keepFresh() }
            // Whether Ask is on decides whether its entry shows.
            .task { await ask?.model.refresh() }
            .modifier(AskTracking(screen: self))
            .modifier(ReplayTracking(screen: self))
            // Flights refresh on their own minute while the layer is on (ADR 28).
            .task(id: model.showsFlights && scenePhase != .background) {
                if model.showsFlights, scenePhase != .background { await model.keepFlightsFresh() }
            }
            .task { await loadCountries() }
            // Opening a country loads it; one that crosses ±180° is framed by its events once
            // they arrive (`Country.mapBox(for:)`).
            // Keyed on the instance: choosing the open country again makes a new overview, which
            // must load too.
            .task(id: country.map(ObjectIdentifier.init)) {
                guard let country else { return }
                let opened = ContinuousClock.now
                await country.load()
                // Once the sheet has settled, so the map frames the country above it.
                try? await Task.sleep(until: opened + .milliseconds(450))
                guard !Task.isCancelled, let box = country.summary.map({ $0.country.mapBox(for: $0.events) })
                        ?? country.country?.mapBox(for: []) else { return }
                focus = MapFocus(region: MKCoordinateRegion(box))
            }
            .task(id: askCountry.map(ObjectIdentifier.init)) {
                guard let askCountry else { return }
                await askCountry.load()
                guard !Task.isCancelled, let box = askCountry.summary.map({ $0.country.mapBox(for: $0.events) })
                        ?? askCountry.country?.mapBox(for: []) else { return }
                focus = MapFocus(region: MKCoordinateRegion(box), animated: !reduceMotionForToast)
            }
            // A tapped circle's list takes the country's place, and opens the sheet halfway, with
            // the circle still in view above it.
            .onChange(of: model.openArea.map(ObjectIdentifier.init)) { _, opened in
                guard opened != nil else { return }
                search.end()
                if country != nil { country = nil }
                // Mac and iPad list it in the sidebar's Monitor section: show that column.
                if isSplit {
                    section = .monitor
                    if columnVisibility == .detailOnly { columnVisibility = .all }
                }
                #if os(iOS)
                if !isSplit { withAnimation(ShieldMotion.spring) { detent = .medium } }
                #endif
            }
            // The map refreshed, changed or not: an overview older than a minute follows it.
            .onChange(of: model.lastSuccess) {
                Task { await country?.refresh(ifOlderThan: 60) }
            }
            // The list arrives late or failed: try again when someone starts typing.
            .onChange(of: search.isActive) { _, active in
                if active, search.countries.isEmpty { Task { await loadCountries() } }
            }
            #if DEBUG
            // Automation: `SHIELD_SHOW_SETTINGS=1` opens Settings.
            .task {
                if ProcessInfo.processInfo.environment["SHIELD_SHOW_SETTINGS"] == "1" {
                    try? await Task.sleep(for: .seconds(1))
                    showsSettings = true
                }
            }
            // Automation: `SHIELD_SHOW_SOURCES=1` opens the Sources screen.
            .task {
                if ProcessInfo.processInfo.environment["SHIELD_SHOW_SOURCES"] == "1" {
                    try? await Task.sleep(for: .seconds(1))
                    showsSources = true
                }
            }
            // Automation: `SHIELD_FAKE_ARRIVAL=1` sends a copy of an event in view, made severe
            // and new, through the stream path once it is live (the toast and the arrive fade).
            .task {
                guard ProcessInfo.processInfo.environment["SHIELD_FAKE_ARRIVAL"] == "1" else { return }
                // Once live, plus time for Show on map to settle when combined with it.
                for _ in 0..<120 where !model.isLive { try? await Task.sleep(for: .milliseconds(250)) }
                try? await Task.sleep(for: .seconds(4))
                guard var copy = model.snapshot?.events.first else { return }
                copy.id = UUID()
                copy.severity = .severe
                // Beside the original, so the two don't merge into one cluster.
                copy.centroid = Coordinate(latitude: copy.centroid.latitude - 0.6,
                                           longitude: copy.centroid.longitude + 0.6)
                model.simulate(.created(copy))
            }
            // Automation: `SHIELD_DETAIL_ACTION=map|country` runs the detail's Show on map, or its
            // first country link, once the selected event's detail loads (no simulator taps).
            .task {
                guard let action = ProcessInfo.processInfo.environment["SHIELD_DETAIL_ACTION"] else { return }
                for _ in 0..<40 {
                    if case .loaded = model.selectedDetail { break }
                    try? await Task.sleep(for: .milliseconds(250))
                }
                try? await Task.sleep(for: .seconds(1))
                guard let event = model.selectedEvent else { return }
                let detail = eventDetail(event)
                switch action {
                case "map": detail.showOnMap?()
                case "country": if let iso2 = event.countries.first?.iso2 { detail.openCountry?(iso2) }
                default: break
                }
            }
            // Screenshot automation: `SHIELD_SECTION=2` selects that sidebar section (⌘2, Countries).
            .task {
                guard let raw = ProcessInfo.processInfo.environment["SHIELD_SECTION"],
                      let target = Int(raw).flatMap(SidebarSection.init(rawValue:)) else { return }
                try? await Task.sleep(for: .seconds(1))
                go(target)
            }
            // Automation: `SHIELD_FLIGHTS=1` turns the flights layer on (only ever against a
            // replay: ADR 28); `SHIELD_AIRCRAFT=<hex>` then selects that aircraft.
            .task {
                let env = ProcessInfo.processInfo.environment
                guard env["SHIELD_FLIGHTS"] == "1" else { return }
                try? await Task.sleep(for: .seconds(1))
                model.showsFlights = true
                guard let hex = env["SHIELD_AIRCRAFT"] else { return }
                for _ in 0..<40 where model.flights == nil { try? await Task.sleep(for: .milliseconds(250)) }
                model.selectedAircraftHex = hex
            }
            // Automation: `SHIELD_BASE=<Wikidata ID>` selects that base once the list is in
            // (`SHIELD_BASES=1` turns the layer on at launch).
            .task {
                guard let id = ProcessInfo.processInfo.environment["SHIELD_BASE"] else { return }
                for _ in 0..<40 where model.bases == nil { try? await Task.sleep(for: .milliseconds(250)) }
                model.selectedBaseID = id
            }
            // Automation: `SHIELD_SITE=<Wikidata ID>` selects that historic site once an answer
            // holds it (`SHIELD_HISTORIC=1` turns the layer on at launch).
            .task {
                guard let id = ProcessInfo.processInfo.environment["SHIELD_SITE"] else { return }
                for _ in 0..<60 where model.historic?.sites.contains(where: { $0.id == id }) != true {
                    try? await Task.sleep(for: .milliseconds(250))
                }
                model.selectedHistoricID = id
            }
            // Automation: `SHIELD_ASK=1` opens Ask; `SHIELD_ASK_SEND=<questions>` asks them once Ask is on;
            // `SHIELD_ASK_SIMULATE=filters|layer|country:PT|open:<event id>` applies one action the
            // local stub can't send.
            .task {
                let env = ProcessInfo.processInfo.environment
                guard let ask, env["SHIELD_ASK"] == "1" else { return }
                for _ in 0..<40 where !ask.isOffered { try? await Task.sleep(for: .milliseconds(250)) }
                try? await Task.sleep(for: .seconds(1))
                ask.open()
                // Several questions, `|` between them, each once the last has ended; `STOP` stops the
                // one running after a moment.
                for question in env["SHIELD_ASK_SEND"]?.split(separator: "|").map(String.init) ?? [] {
                    try? await Task.sleep(for: .seconds(1))
                    if question == "STOP" {
                        ask.model.stop()
                        continue
                    }
                    for _ in 0..<120 where ask.model.isRunning { try? await Task.sleep(for: .milliseconds(250)) }
                    // Asked for by whoever launched it so: no notice to tap.
                    if let info = ask.model.info { ask.model.agree(to: info.providers) }
                    ask.send(question, country: country?.iso2)
                }
                if let action = env["SHIELD_ASK_SIMULATE"] {
                    try? await Task.sleep(for: .seconds(2))
                    ask.simulate(action)
                }
            }
            // Screenshot automation: `SHIELD_COUNTRY=PT` opens Portugal's overview.
            .task {
                guard let code = ProcessInfo.processInfo.environment["SHIELD_COUNTRY"] else { return }
                let known = (try? await model.provider.countries())?.first { $0.iso2 == code.uppercased() }
                open(known, iso2: code)
                #if os(iOS)
                if ProcessInfo.processInfo.environment["SHIELD_SHEET"] == "large" { detent = .large }
                #endif
            }
            #endif
            #if os(macOS)
            .onKeyPress(.escape) {
                if search.isActive {
                    search.end()
                    sidebarSearchFocused = false
                    return .handled
                }
                // Hidden by ⌥⌘I: Esc puts away all of it at once, so nothing hidden surfaces.
                if inspectorHidden, inspectorSubject != nil {
                    inspectorHidden = false
                    ask?.close()
                    model.clearSelection()
                    return .handled
                }
                if askShowsStack {
                    askBack()
                    return .handled
                }
                // Ask in front: Esc closes it, not a selection hidden under it.
                if let ask, ask.isOpen {
                    ask.close()
                    return .handled
                }
                if model.frontLine.openDate != nil {
                    closeFrontDay()
                    return .handled
                }
                if model.hasSelection {
                    model.clearSelection()
                    return .handled
                }
                if model.openArea != nil {
                    model.closeArea()
                    return .handled
                }
                guard country != nil else { return .ignored }
                closeCountry()
                return .handled
            }
            #endif
    }

    @ViewBuilder
    private var shell: some View {
        #if os(macOS)
        splitShell
        #else
        if sizeClass == .regular { splitShell } else { sheetShell }
        #endif
    }

    // MARK: Shells

    private var splitShell: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            VStack(spacing: 0) {
                // DESIGN.md §10: Monitor and Countries on top, Sources pinned at the bottom.
                VStack(spacing: ShieldSpace.s1) {
                    ForEach(SidebarSection.shown.filter { $0 != .sources }) { item in
                        SidebarSectionRow(section: item, isSelected: section == item) { go(item) }
                    }
                }
                .padding(.horizontal, ShieldSpace.s2)
                .padding(.top, ShieldSpace.s3)
                .background {
                    // ⌘F: search places, countries and events (DESIGN.md §10 keyboard shortcuts);
                    // the field is Monitor's.
                    Button("Search") {
                        // Only a section change: in Monitor an open country stays open.
                        if section != .monitor { go(.monitor) }
                        Task { sidebarSearchFocused = true }
                    }
                    .keyboardShortcut("f", modifiers: .command)
                    .opacity(0)
                    .accessibilityHidden(true)
                }
                switch section {
                case .countries:
                    countriesSidebar
                default:
                    monitorSidebar
                }
                Spacer(minLength: 0)
                Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1)
                SourcesSidebarRow(health: Source.overallHealth(model.sourceList)) { go(.sources) }
                #if os(iOS)
                // The Mac's is ⌘, and the app menu.
                SettingsSidebarRow { showsSettings = true }
                #endif
            }
            // The column takes the height it is given. Without this AppKit derives the window's
            // minimum from the sidebar measured at almost no width, where the vertically fixed
            // texts (stat strip, list footnote) wrap a word per line: the window opened 1121 pt
            // tall, over a 1084 pt screen, and could not be made shorter (S3.8).
            #if os(macOS)
            .frame(minHeight: 480, maxHeight: .infinity)
            #endif
            .navigationSplitViewColumnWidth(min: 220, ideal: 240, max: 260) // DESIGN.md §10
        } detail: {
            mapLayer(showsNotices: columnVisibility == .detailOnly, trailingCover: inspectorCover)
                #if os(iOS)
                .onGeometryChange(for: CGFloat.self) { $0.safeAreaInsets.trailing } action: { mapTrailingInset = $0 }
                #endif
                .toolbar(removing: .title)
                .toolbar { detailToolbar }
                .focusedSceneValue(\.sidebarNavigation, SidebarNavigation(section: section, go: go))
                // DESIGN.md §10 (macOS): the selected event in the inspector, beside the map.
                .inspector(isPresented: inspectorShown) {
                    if let ask, ask.isOpen, !askShowsStack {
                        askPanel(ask)
                            .background(Color.panel)
                            .inspectorColumnWidth(min: 320, ideal: 350, max: 380)
                    } else {
                        VStack(spacing: 0) {
                            if askShowsStack { AskBackBar(back: askBack) }
                            if case .country? = front, let askCountry {
                                CountryView(overview: askCountry, model: model, close: askBack,
                                            selectEvent: { model.select($0) })
                            } else {
                                selectionInspector
                            }
                        }
                        .background(Color.panel)
                        .inspectorColumnWidth(min: 320, ideal: 350, max: 380)
                    }
                }
                .sheet(isPresented: $showsSources) { sourcesSheet }
                #if os(iOS)
                .sheet(isPresented: $showsSettings) {
                    NavigationStack { SettingsView(done: { showsSettings = false }) }
                        .presentationBackground(Color.panel)
                }
                #endif
                .sheet(isPresented: $showsFilters) {
                    NavigationStack {
                        FilterSheet(model: model, done: { showsFilters = false })
                    }
                    .frame(minWidth: 440, idealWidth: 480, minHeight: 600)
                }
                #if DEBUG
                .onAppear {
                    if ProcessInfo.processInfo.environment["SHIELD_SHOW_FILTERS"] == "1" { showsFilters = true }
                }
                #endif
        }
    }

    // MARK: Toolbar (Mac and iPad; DESIGN.md §10)

    @ToolbarContentBuilder
    private var detailToolbar: some ToolbarContent {
        if let ask, ask.isOffered || ask.isOpen {
            ToolbarItem(placement: .primaryAction) {
                // Open but hidden by ⌥⌘I: ⌘K shows it rather than closing it unseen.
                let shown = ask.isOpen && !inspectorHidden
                Button { if ask.isOpen && inspectorHidden { revealInspector() } else { ask.toggle() } } label: {
                    Label(shown ? "Close Ask" : "Ask", systemImage: "sparkles") // draft glyph (DESIGN.md §10.9)
                }
                .keyboardShortcut("k", modifiers: .command)
                .help(shown ? "Close Ask (⌘K)" : "Ask (⌘K)")
            }
        }
        // Each layer's ⌥⌘ shortcut stays on its switch in the map controls: one place each.
        if !groupsLayers, !layers.isEmpty {
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    ForEach(layers) { layer in
                        Toggle(layer.name, systemImage: layer.symbol, isOn: layer.isOn)
                    }
                } label: {
                    Label("Layers", systemImage: "square.3.layers.3d")
                }
                .menuOrder(.fixed)
                .accessibilityLabel("Layers") // the Mac's toolbar otherwise says "menu button"
                .help("Layers")
            }
        }
        ToolbarItem(placement: .primaryAction) { shareButton }
        ToolbarItem(placement: .primaryAction) {
            let isShown = inspectorShown.wrappedValue
            Button { inspectorHidden.toggle(); inspectorToggledAt = .now } label: {
                Label(isShown ? "Hide Inspector" : "Show Inspector", systemImage: "sidebar.trailing")
            }
            .keyboardShortcut("i", modifiers: [.command, .option])
            .disabled(inspectorSubject == nil)
            .help(isShown ? "Hide Inspector (⌥⌘I)" : "Show Inspector (⌥⌘I)")
        }
    }

    /// The selected event's link, as its page's own Share: the source's record until the web's
    /// address is connected.
    @ViewBuilder
    private var shareButton: some View {
        if let event = model.selectedEvent, case .event? = front, ask?.isOpen != true || askShowsStack,
           let url = event.url ?? model.sources[event.source]?.url ?? detailSourceURL {
            ShareLink(item: url, subject: Text(event.title), message: Text(event.title)) {
                Label("Share", systemImage: "square.and.arrow.up")
            }
            .help("Share this event")
        } else {
            Button {} label: { Label("Share", systemImage: "square.and.arrow.up") }
                .disabled(true)
                .help("Select an event to share it")
        }
    }

    /// The source's address from the loaded detail, as the page's own Share falls back to.
    private var detailSourceURL: URL? {
        if case .loaded(let detail) = model.selectedDetail { return detail.source?.url }
        return nil
    }

    /// The selection in the inspector (Mac and iPad).
    @ViewBuilder
    private var selectionInspector: some View {
        if let aircraft = model.selectedAircraft {
            ScrollView {
                AircraftDetailView(aircraft: aircraft, layer: model.flights,
                                   close: { model.selectedAircraftHex = nil })
                    .padding(ShieldSpace.s5)
            }
        } else if let base = model.selectedBase {
            ScrollView {
                BaseDetailView(base: base, layer: model.bases, close: { model.selectedBaseID = nil })
                    .padding(ShieldSpace.s5)
            }
        } else if let site = model.selectedHistoricSite {
            ScrollView {
                HistoricDetailView(site: site, layer: model.historic,
                                   close: { model.selectedHistoricID = nil })
                    .padding(ShieldSpace.s5)
            }
        } else if let day = model.frontLine.openDay {
            ScrollView {
                frontDetail(day)
                    .padding(ShieldSpace.s5)
            }
            .id(day.date) // each day opens at its top
        } else if let event = model.selectedEvent {
            ScrollView {
                eventDetail(event)
                    .padding(ShieldSpace.s5)
            }
            .id(event.id) // each event opens at its top
        }
    }

    /// Monitor: search, the stat strip and the events in view (or an open country).
    @ViewBuilder
    private var monitorSidebar: some View {
        MapSearchField(search: search, focused: $sidebarSearchFocused)
            .padding(.horizontal, ShieldSpace.s4)
            .padding(.top, ShieldSpace.s3)
        // The sample badge is the map's own (always in view), not repeated here. The
        // strip steps aside while searching, and for a country's overview.
        if let area = model.openArea, !search.isActive {
            Rectangle()
                .fill(Color.ink.opacity(ShieldAlpha.hairline))
                .frame(height: 1)
                .padding(.top, ShieldSpace.s3)
            ClusterAreaView(area: area, model: model, countryName: countryName,
                            zoomIn: { zoom(to: area.box) }, close: model.closeArea,
                            selectEvent: { model.select($0); revealInspector() })
        } else if let country, !search.isActive {
            Rectangle()
                .fill(Color.ink.opacity(ShieldAlpha.hairline))
                .frame(height: 1)
                .padding(.top, ShieldSpace.s3)
            CountryView(overview: country, model: model, close: closeCountry,
                        selectEvent: { model.select($0) })
        } else if !search.isActive {
            StatStrip(cells: StatStrip.Cell.liveMap(model.countedSnapshot, includesResolved: model.shownQuery.includeResolved),
                      query: model.shownQuery, tap: { model.query = model.query.toggling($0) })
                .padding(.horizontal, ShieldSpace.s4)
                .padding(.vertical, ShieldSpace.s3)
            if model.frontLine.isShown, model.frontLine.chosenDay != nil {
                Rectangle()
                    .fill(Color.ink.opacity(ShieldAlpha.hairline))
                    .frame(height: 1)
                VStack(alignment: .leading, spacing: 0) {
                    Text(FrontLineWords.section)
                        .font(ShieldFont.micro)
                        .tracking(ShieldTracking.micro)
                        .textCase(.uppercase)
                        .foregroundStyle(Color.muted)
                        .accessibilityAddTraits(.isHeader)
                    FrontHeadline(front: model.frontLine, focus: $frontFocus, open: openFrontDay)
                }
                .padding(.horizontal, ShieldSpace.s4)
                .padding(.top, ShieldSpace.s3)
                .padding(.bottom, ShieldSpace.s2)
            }
        } else {
            Spacer().frame(height: ShieldSpace.s3)
        }
        if (country == nil && model.openArea == nil) || search.isActive {
            Rectangle()
                .fill(Color.ink.opacity(ShieldAlpha.hairline))
                .frame(height: 1)
        }
        if search.isActive {
            MapSearchResults(search: search, model: model,
                             selectEvent: { event in
                                 sidebarSearchFocused = false
                                 search.end()
                                 model.selectedEventID = event.id
                                 revealInspector()
                             },
                             selectPlace: { place in
                                 sidebarSearchFocused = false
                                 Task { await go(to: place) }
                             },
                             selectCountry: { country in
                                 sidebarSearchFocused = false
                                 open(country)
                             })
        } else if country == nil, model.openArea == nil {
            EventList(model: model, zoomOut: fitWorld)
        }
    }

    /// Countries: every country with its active count; one opens its overview here.
    @ViewBuilder
    private var countriesSidebar: some View {
        if let country {
            Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1).padding(.top, ShieldSpace.s3)
            CountryView(overview: country, model: model, close: closeCountry,
                        selectEvent: { model.select($0) })
        } else {
            CountriesPane(countries: search.countries, failed: countriesFailed,
                          retry: { Task { await loadCountries(refresh: true) } },
                          open: { open($0) })
                .padding(.top, ShieldSpace.s2)
        }
    }

    /// ⌘1–⌘5 and the sidebar rows. Changing section closes an open country and any search.
    private func go(_ target: SidebarSection) {
        guard target.isAvailable else { return }
        if target == .sources {
            showsSources = true
            return
        }
        if columnVisibility == .detailOnly { columnVisibility = .all }
        // The same section again goes back to its top: the list, not the open country.
        guard target != section else {
            if country != nil { closeCountry() }
            return
        }
        search.end()
        sidebarSearchFocused = false
        if country != nil { closeCountry() }
        model.closeArea()
        section = target
        if target == .countries { Task { await loadCountries(refresh: true) } }
    }

    #if os(iOS)
    /// The peek's height (search field + compact strip) before it has been measured.
    private static let defaultPeekHeight: CGFloat = 96

    private var sheetShell: some View {
        // The map's attribution sits above the sheet wherever the map is still usable: at peek
        // and at medium. The notices sit above the peek.
        // Above medium the sheet's list shows the empty and truncated notices itself.
        mapLayer(showsNotices: detent == .height(peekHeight),
                 bottomCover: detent == .medium ? max(sheetHeight, peekHeight) : peekHeight)
            .safeAreaInset(edge: .bottom, spacing: 0) { Color.clear.frame(height: peekHeight) }
            .sheet(isPresented: .constant(true)) {
                sheetContent
                    .presentationDetents([.height(peekHeight), .medium, .large], selection: $detent)
                    // The map stays usable at peek and medium (DESIGN.md §10 shells).
                    .presentationBackgroundInteraction(.enabled(upThrough: .medium))
                    .presentationBackground { MapSheetBackground() }
                    .presentationDragIndicator(.visible)
                    .interactiveDismissDisabled()
                    .preferredColorScheme(.dark)
                    .tint(.accent)
            }
            // Typing needs the room: results fill the sheet, as in Maps.
            .onChange(of: search.isEditing) { _, editing in
                guard editing, detent != .large else { return }
                detentBeforeSearch = detent
                withAnimation(ShieldMotion.spring) { detent = .large }
            }
            // Search put away with nothing chosen (Cancel, or cleared and dismissed): back to
            // where the sheet was. Choosing an event or a place sets its own detent first.
            .onChange(of: search.isActive) { _, active in
                guard !active, let previous = detentBeforeSearch else { return }
                detentBeforeSearch = nil
                guard detent == .large, !model.hasSelection, country == nil else { return }
                withAnimation(ShieldMotion.spring) { detent = previous }
            }
            // A marker tapped while the sheet peeks: open far enough to show the event and
            // still leave the map in view.
            .onChange(of: model.selectedEventID, initial: true) { _, selected in
                guard selected != nil, detent == .height(peekHeight) else { return }
                withAnimation(ShieldMotion.spring) { detent = .medium }
            }
            .onChange(of: model.selectedAircraftHex) { _, selected in
                guard selected != nil, detent == .height(peekHeight) else { return }
                withAnimation(ShieldMotion.spring) { detent = .medium }
            }
            .onChange(of: model.selectedBaseID) { _, selected in
                guard selected != nil, detent == .height(peekHeight) else { return }
                withAnimation(ShieldMotion.spring) { detent = .medium }
            }
            .onChange(of: model.selectedHistoricID) { _, selected in
                guard selected != nil, detent == .height(peekHeight) else { return }
                withAnimation(ShieldMotion.spring) { detent = .medium }
            }
            .onChange(of: model.frontLine.openDate, initial: true) { _, opened in
                guard opened != nil, detent == .height(peekHeight) else { return }
                withAnimation(ShieldMotion.spring) { detent = .medium }
            }
            #if DEBUG
            // Screenshot automation: `SHIELD_SHEET=peek|medium|large`.
            .onAppear {
                let env = ProcessInfo.processInfo.environment
                switch env["SHIELD_SHEET"] {
                case "medium": detent = .medium
                case "large": detent = .large
                default: break
                }
                // `SHIELD_SEARCH=<text>` types into search; `SHIELD_SEARCH_GO=1` also picks the
                // first place once it arrives.
                if env["SHIELD_SHOW_FILTERS"] == "1" { showsFilters = true }
                if let text = env["SHIELD_SEARCH"] {
                    search.text = text
                    detent = .large
                }
            }
            .onChange(of: search.places.first?.id) { _, first in
                guard ProcessInfo.processInfo.environment["SHIELD_SEARCH_GO"] == "1",
                      first != nil, let place = search.places.first else { return }
                // A matching country wins, as a tap on the first result would.
                if let match = search.countryMatches.first { open(match) } else { Task { await go(to: place) } }
            }
            // `SHIELD_CELL=wind:moderate` picks a matrix cell once the overview loads.
            .onChange(of: country?.summary?.generatedAt) {
                guard let raw = ProcessInfo.processInfo.environment["SHIELD_CELL"], country?.cell == nil else { return }
                let parts = raw.split(separator: ":").map(String.init)
                guard parts.count == 2, let type = HazardType(rawValue: parts[0]),
                      let severity = Severity(rawValue: parts[1]) else { return }
                country?.cell = MatrixCell(type: type, severity: severity)
            }
            #endif
    }

    /// The sheet: Ask while it is open (it takes the sheet over), else the map's own sheet, with
    /// "‹ Ask" over what Ask stacked.
    @ViewBuilder
    private var sheetContent: some View {
        if let ask, ask.isOpen, !askShowsStack {
            askPanel(ask)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { sheetHeight = $0.rounded(.up) }
                // The chips over the map open the filters from here while Ask has the sheet.
                .sheet(isPresented: $showsFilters) {
                    NavigationStack {
                        FilterSheet(model: model, done: { showsFilters = false })
                    }
                    .presentationDetents([.large])
                    .presentationBackground(Color.panel)
                    .preferredColorScheme(.dark)
                }
        } else {
            VStack(spacing: 0) {
                if askShowsStack { AskBackBar(back: askBack) }
                mapSheet
            }
        }
    }

    private var mapSheet: some View {
        MapSheet(model: model, search: search, country: country, showsFilters: $showsFilters,
                 showsSources: $showsSources,
                 showsSettings: $showsSettings,
                 isPeek: detent == .height(peekHeight),
                 zoomOut: fitWorld,
                 selectEvent: { event in
                     model.select(event)
                     withAnimation(ShieldMotion.spring) { detent = .medium }
                 },
                 selectPlace: { place in Task { await go(to: place) } },
                 selectCountry: { open($0) },
                 closeCountry: closeCountry,
                 countryName: countryName,
                 zoomTo: zoom(to:),
                 eventDetail: eventDetail,
                 frontDetail: frontDetail,
                 openFrontDay: openFrontDay,
                 frontFocus: $frontFocus,
                 peekHeightChanged: setPeekHeight,
                 heightChanged: { sheetHeight = $0.rounded(.up) })
    }

    /// Keeps the peek detent as tall as the stat strip, and the sheet on it if it was there.
    private func setPeekHeight(_ height: CGFloat) {
        let height = height.rounded(.up)
        guard height > 0, height != peekHeight else { return }
        let wasPeeking = detent == .height(peekHeight)
        peekHeight = height
        if wasPeeking { detent = .height(height) }
    }
    #endif

    private func fitWorld() { fitWorldRequest += 1 }

    /// Frames a circle's events, and puts its list away: zoomed in, the circle splits and the map
    /// is what the reader asked to see. Events in one place make a box of no size: the map then
    /// shows about a degree around them, enough for their markers to stand apart.
    private func zoom(to box: GeoBox) {
        model.closeArea()
        #if os(iOS)
        // The sheet goes down first, so the circle is framed in the map it leaves in view.
        if !isSplit { withAnimation(ShieldMotion.spring) { detent = .height(peekHeight) } }
        #endif
        var region = MKCoordinateRegion(box)
        region.span.latitudeDelta = max(region.span.latitudeDelta * 1.4, 1)
        region.span.longitudeDelta = max(region.span.longitudeDelta * 1.4, 1)
        Task {
            #if os(iOS)
            if !isSplit { try? await Task.sleep(for: .milliseconds(400)) }
            #endif
            focus = MapFocus(region: region, animated: !reduceMotionForToast)
        }
    }

    private var filterChips: some View {
        FilterChips(query: model.shownQuery,
                    openFilters: { showsFilters = true },
                    remove: { model.query = model.query.removing($0) })
    }

    /// Loads the country list for search. A failure leaves search with places and events only.
    /// Once for search; again on each visit to the Countries section, whose counts should be current.
    private func loadCountries(refresh: Bool = false) async {
        guard refresh || search.countries.isEmpty else { return }
        do {
            search.countries = try await model.provider.countries()
            countriesFailed = false
        } catch {
            countriesFailed = true
        }
    }

    /// Opens a country's overview and frames it on the map (DESIGN.md §10.2). The map's filters
    /// and its own list stay as they were, ready for when the overview closes.
    private func open(_ known: Country?, iso2: String? = nil) {
        guard let overview = CountryOverview(iso2: iso2 ?? known?.iso2 ?? "", known: known,
                                             provider: model.provider) else { return }
        model.selectedEventID = nil
        model.frontLine.close()
        model.closeArea()
        search.end()
        country = overview
        #if os(iOS)
        // Medium, not large: the country stays in view above its overview (owner to confirm;
        // DESIGN.md §10.2 says large).
        withAnimation(ShieldMotion.spring) { detent = .medium }
        #endif
    }

    private func open(_ country: Country) { open(country, iso2: nil) }

    private func closeCountry() {
        model.selectedEventID = nil
        country = nil
    }

    // MARK: Event detail

    /// What the inspector would show, by identity: an event, an aircraft, a base, a site, a front
    /// line day, or Ask.
    private var inspectorSubject: String? {
        if ask?.isOpen == true { return "ask" }
        if let hex = model.selectedAircraft?.hex { return "aircraft:\(hex)" }
        if let id = model.selectedBase?.id { return "base:\(id)" }
        if let id = model.selectedHistoricSite?.id { return "site:\(id)" }
        if let day = model.frontLine.openDay { return "front:\(day.date)" }
        if let id = model.selectedEventID, model.selectedEvent != nil { return "event:\(id)" }
        return nil
    }

    /// What was chosen, by id alone (a replay frame or a reload can drop the copy for a moment
    /// without anyone choosing anything), and whether Ask is open.
    private var selectionKey: [String?] {
        [ask?.isOpen == true ? "ask" : nil, model.selectedEventID?.uuidString, model.selectedAircraftHex,
         model.selectedBaseID, model.selectedHistoricID, model.frontLine.openDate]
    }

    /// Shows a hidden inspector for a choice that may not change the selection (the same event again).
    private func revealInspector() { inspectorHidden = false }

    /// The inspector is open while there is something to show in it, unless ⌥⌘I hid it.
    private var inspectorShown: Binding<Bool> {
        Binding(get: { inspectorSubject != nil && !inspectorHidden },
                set: {
                    // The Mac writes false back after ⌥⌘I hides it, sometimes after a fast second
                    // ⌥⌘I has shown it again: neither is someone closing it, so the selection stays.
                    let justToggled = inspectorToggledAt.map { Date.now.timeIntervalSince($0) < 1 } ?? false
                    if !$0, !inspectorHidden, !justToggled {
                        ask?.close()
                        model.clearSelection()
                    }
                })
    }

    /// The selected event in full (DESIGN.md §10.3), for the sheet and the inspector alike.
    private func eventDetail(_ event: HazardEvent) -> EventDetailView {
        var detailSource: Source?
        if case .loaded(let detail) = model.selectedDetail { detailSource = detail.source }
        return EventDetailView(
            event: event,
            state: model.selectedDetail,
            source: model.sources[event.source] ?? detailSource,
            isStale: model.isStaleToday(event),
            replayed: model.replayedSelection,
            countryName: countryName,
            openCountry: { iso2 in open(search.countries.first { $0.iso2 == iso2 }, iso2: iso2) },
            showOnMap: { showOnMap(event) },
            sourceName: { model.sources[$0]?.name ?? $0 },
            relatedOpening: model.relatedOpening,
            openRelated: { model.open($0) },
            focusesTitle: model.openedFromLink,
            titleFocused: { model.titleFocused($0) },
            close: { model.selectedEventID = nil }
        )
    }

    // MARK: Front line day (DESIGN.md §10.10)

    /// One day's changes, for the sheet and the inspector alike.
    private func frontDetail(_ day: FrontDay) -> FrontDetailView {
        FrontDetailView(front: model.frontLine, day: day, close: closeFrontDay, centre: centreFrontPlace)
    }

    /// Opens a day's detail, from the headline or a tap on a changed place.
    private func openFrontDay(_ date: String) {
        model.frontLine.open(date)
        // The week may have moved on while the tap waited to be a single one.
        guard model.frontLine.openDate == date else { return }
        // The day already open under Ask, or in a hidden inspector: nothing changes, so show it here.
        coveredByAsk.remove(.frontDay(date))
        revealInspector()
        #if os(iOS)
        guard !isSplit else { return }
        search.end() // results would cover the day in the sheet
        if detent == .height(peekHeight) { withAnimation(ShieldMotion.spring) { detent = .medium } }
        #endif
    }

    /// Closed by hand: VoiceOver goes back to where the day can be opened again.
    private func closeFrontDay() {
        model.frontLine.close()
        // Once the headline is back on screen: a focus set before that is dropped.
        Task {
            try? await Task.sleep(for: .milliseconds(400))
            if !model.hasSelection { frontFocus = showsFrontHeadline ? .headline : .layers }
        }
    }

    /// The headline is on screen: not at peek, nor behind a country, a circle's list, search or
    /// Ask, nor in a hidden sidebar.
    private var showsFrontHeadline: Bool {
        guard country == nil, model.openArea == nil, !search.isActive else { return false }
        #if os(iOS)
        if !isSplit { return detent != .height(peekHeight) && ask?.isOpen != true }
        #endif
        return section != .countries && columnVisibility != .detailOnly
    }

    /// Frames a place's cell in the part of the map left in view; the day stays open.
    private func centreFrontPlace(_ box: GeoBox) {
        #if os(iOS)
        if !isSplit { withAnimation(ShieldMotion.spring) { detent = .medium } }
        #endif
        Task {
            #if os(iOS)
            if !isSplit { try? await Task.sleep(for: .milliseconds(400)) } // after the sheet settles
            #endif
            focus = MapFocus(region: MKCoordinateRegion(box), animated: !reduceMotionForToast)
        }
    }

    /// Sources & attribution (DESIGN.md §10.7), as a sheet from either shell.
    private var sourcesSheet: some View {
        NavigationStack {
            SourcesView(model: model, done: { showsSources = false })
        }
        #if os(iOS)
        .presentationDetents([.large])
        #else
        .frame(minWidth: 460, idealWidth: 520, minHeight: 560, idealHeight: 720)
        #endif
        .presentationBackground(Color.panel)
        .preferredColorScheme(.dark)
    }

    /// The name the country list gives, else the system's English name.
    private func countryName(_ iso2: String) -> String {
        search.countries.first { $0.iso2 == iso2 }?.name
            ?? Locale(identifier: "en").localizedString(forRegionCode: iso2) ?? iso2
    }

    /// Frames the event's area (or its point) in the part of the map left in view.
    private func showOnMap(_ event: HazardEvent) {
        #if os(iOS)
        if sizeClass != .regular { withAnimation(ShieldMotion.spring) { detent = .medium } }
        #endif
        let region = MKCoordinateRegion((model.selectedGeometry ?? .point(event.centroid)).frame(around: event.centroid))
        Task {
            #if os(iOS)
            try? await Task.sleep(for: .milliseconds(400)) // after the sheet settles
            #endif
            focus = MapFocus(region: region)
        }
    }

    /// Moves the map to a chosen place and puts the search away, so the map is in view.
    private func go(to place: MapSearch.Place) async {
        guard let region = await search.region(for: place) else { return }
        search.end()
        #if os(iOS)
        // The sheet goes down first, so the place is framed in the map it leaves in view.
        withAnimation(ShieldMotion.spring) { detent = .height(peekHeight) }
        try? await Task.sleep(for: .milliseconds(400))
        #endif
        focus = MapFocus(region: region)
    }

    // MARK: Ask

    /// The split shell (macOS, iPad): Ask in the inspector, countries in the sidebar.
    private var isSplit: Bool {
        #if os(macOS)
        true
        #else
        sizeClass == .regular
        #endif
    }

    /// An iPhone in any orientation, and an iPad window too narrow for the split shell.
    private var groupsLayers: Bool {
        #if os(macOS)
        false
        #else
        !isSplit || UIDevice.current.userInterfaceIdiom == .phone
        #endif
    }

    /// What is in front: the selection, then (iPhone, where it shares the sheet) the open country.
    private var front: AskFront? { fronts.first }

    private var fronts: [AskFront] {
        var all: [AskFront] = []
        if let hex = model.selectedAircraftHex, model.selectedAircraft != nil { all.append(.aircraft(hex)) }
        if let id = model.selectedBaseID, model.selectedBase != nil { all.append(.base(id)) }
        if let id = model.selectedHistoricID, model.selectedHistoricSite != nil { all.append(.site(id)) }
        if let day = model.frontLine.openDay { all.append(.frontDay(day.date)) }
        if let id = model.selectedEventID, model.selectedEvent != nil { all.append(.event(id)) }
        if isSplit {
            if let askCountry { all.append(.country(ObjectIdentifier(askCountry))) }
        } else if let country {
            all.append(.country(ObjectIdentifier(country)))
        }
        return all
    }

    /// Something opened since Ask opened is showing over its panel.
    private var askShowsStack: Bool {
        guard ask?.isOpen == true, let front else { return false }
        return !coveredByAsk.contains(front)
    }

    /// "‹ Ask": puts away what was stacked and goes back to the conversation as it was.
    private func askBack() {
        switch front {
        case .country?:
            if isSplit { askCountry = nil } else { closeCountry() }
        default:
            model.clearSelection()
        }
    }

    private func askPanel(_ ask: AskController) -> some View {
        AskPanel(ask: ask, country: country?.iso2, openEvent: { id in
            ask.map.open(eventID: id)
            handle(.openEvent(id))
        }, close: ask.close, editingChanged: { editing in
            askEditing = editing
            #if os(iOS)
            // Typing needs the room, as search does; sending brings the map back into view.
            if editing, !isSplit, detent != .large { withAnimation(ShieldMotion.spring) { detent = .large } }
            #endif
        }, sent: {
            #if os(iOS)
            if !isSplit, detent == .large { withAnimation(ShieldMotion.spring) { detent = .medium } }
            #endif
        })
    }

    /// iPhone: Ask's entry sits in the status capsule while Ask is offered.
    private var capsuleAsk: (() -> Void)? {
        #if os(iOS)
        guard !isSplit, let ask, ask.isOffered || ask.isOpen else { return nil }
        return { ask.isOpen ? ask.close() : ask.open() }
        #else
        nil
        #endif
    }

    /// What an Ask action leaves to the screen: framing in the room the sheet or inspector leaves,
    /// and showing what it opened.
    private func handle(_ move: AskMapMove) {
        switch move {
        case .frame(let box):
            frame(box, keepsScale: false)
        case .fly(let box):
            frame(box, keepsScale: true)
        case .openEvent(let id):
            // Already selected when Ask opened: nothing changes, so uncover it here.
            if model.selectedEventID == id { coveredByAsk.remove(.event(id)) }
            #if os(iOS)
            if !isSplit, detent == .height(peekHeight) { withAnimation(ShieldMotion.spring) { detent = .medium } }
            #endif
        case .openCountry(let iso2):
            let known = search.countries.first { $0.iso2 == iso2 }
            // Any selection would stay in front of the country.
            model.selectedAircraftHex = nil
            model.selectedBaseID = nil
            model.selectedHistoricID = nil
            model.frontLine.close()
            if isSplit {
                // Stacked in the inspector beside the conversation (DESIGN.md §10.9).
                model.selectedEventID = nil
                askCountry = CountryOverview(iso2: iso2, known: known, provider: model.provider)
            } else {
                open(known, iso2: iso2)
            }
        case .filtersChanged:
            break
        }
    }


    /// An Ask move, seen: on iPhone the sheet comes down from large first.
    private func frame(_ box: GeoBox, keepsScale: Bool) {
        let target = MapFocus(region: MKCoordinateRegion(box), animated: !reduceMotionForToast, keepsScale: keepsScale)
        let sheetComingDown = framing != nil
        framing?.cancel()
        framing = nil
        #if os(iOS)
        // Down to medium first, so the move happens where it can be seen; not while typing, when the
        // keyboard needs the room. Moves arriving meanwhile replace this one.
        // Stacked over the panel, the composer is gone even if its focus change never arrived.
        let typing = askEditing && !askShowsStack
        if !isSplit, !typing, detent == .large || sheetComingDown {
            withAnimation(ShieldMotion.spring) { detent = .medium }
            framing = Task {
                try? await Task.sleep(for: .milliseconds(400))
                guard !Task.isCancelled else { return }
                focus = target
                framing = nil
            }
            return
        }
        #endif
        focus = target
    }


    // MARK: Replay (ADR 39)

    /// The clock button: the map at a past minute, or back to live.
    private func toggleReplay() {
        if model.isReplaying {
            model.endReplay()
            return
        }
        // Ask and an open country say how things are now.
        ask?.close()
        ask?.dismissUndo()
        if country != nil { closeCountry() }
        section = .monitor
        model.startReplay()
    }

    /// iPhone: the bar sits under the status, one row of it while the sheet leaves little map.
    private var replayBarIsCompact: Bool {
        #if os(iOS)
        detent != .height(peekHeight)
        #else
        false
        #endif
    }

    /// A page that says how things are now: the map beside it is live.
    private var showsTodayBesideTheMap: Bool { country != nil || section == .countries }

    fileprivate func trackingReplay(_ content: some View) -> some View {
        content
            .onChange(of: showsTodayBesideTheMap) { _, today in
                if today { model.pauseReplay() } else { model.resumeReplay() }
            }
            // Ask answers about now.
            .onChange(of: ask?.isOpen) { _, open in
                if open == true { model.endReplay() }
            }
            // The map changed under a step or a scrub: VoiceOver hears which minute it shows.
            .onChange(of: model.replayFrame?.asOf) { _, asOf in
                if asOf != nil { AccessibilityNotification.Announcement(model.replayStatus(style: timeStyle)).post() }
            }
            .onChange(of: model.phase) { _, phase in
                if model.isReplaying, case .failed(let failure) = phase {
                    AccessibilityNotification.Announcement(failure.message).post()
                }
            }
            // A country's page and Ask speak for themselves.
            .onChange(of: model.isReplaying) { _, replaying in
                if !replaying, !showsTodayBesideTheMap, ask?.isOpen != true {
                    AccessibilityNotification.Announcement("Live map").post()
                }
            }
            #if DEBUG
            // Automation: `SHIELD_REPLAY=<range>:<steps back>` (`day`, `week`, `quarter`) replays.
            .task {
                let parts = ProcessInfo.processInfo.environment["SHIELD_REPLAY"]?.split(separator: ":").map(String.init) ?? []
                guard let range = parts.first.flatMap(ReplayRange.init(rawValue:)) else { return }
                for _ in 0..<40 where model.snapshot == nil { try? await Task.sleep(for: .milliseconds(250)) }
                if !model.isReplaying { toggleReplay() }
                model.setReplayRange(range)
                if parts.count == 2, let back = Int(parts[1]) { model.moveReplay(to: range.steps - back) }
            }
            #endif
    }

    /// The map's layers, top to bottom: those this provider has, all off until asked for. In replay
    /// only the places: the others show now, and come back with the live map.
    private var layers: [MapLayer] {
        @Bindable var model = model
        var all: [MapLayer] = []
        // Live flights (ADR 28): off at every launch, never saved.
        if model.provider.supportsAircraft, !model.isReplaying {
            all.append(MapLayer(name: "Live flights", symbol: "airplane", isOn: $model.showsFlights, key: "a"))
        }
        // The others are saved with the filters: military bases (ADR 29), historic sites (ADR 30),
        if model.provider.supportsBases {
            all.append(MapLayer(name: "Military bases", symbol: "star.square", isOn: $model.showsBases, key: "b"))
        }
        if model.provider.supportsHistoric {
            all.append(MapLayer(name: "Historic sites", symbol: "building.columns", isOn: $model.showsHistoric, key: "l"))
        }
        if model.isReplaying { return all }
        // Front line changes (Ukraine, ADR 43): no switch at all until the server lists VIINA.
        if model.frontLineIsAvailable {
            all.append(MapLayer(name: FrontLineWords.layerName, symbol: FrontLegend.symbol,
                                isOn: $model.showsFrontLine, key: "u"))
        }
        // armed conflicts (ADR 27), volcanic ash (ADR 38; a draft key, the web's is `v`),
        all.append(MapLayer(name: "Armed conflicts", symbol: HazardType.conflict.sfSymbol,
                            isOn: $model.showsConflicts, key: "c"))
        all.append(MapLayer(name: "Volcanic ash", symbol: HazardType.volcanicAsh.sfSymbol,
                            isOn: $model.showsAsh, key: "v"))
        // and heat (DESIGN.md §5): the words are "heat detections", never "fires". ⌥⌘H is the
        // system's Hide Others.
        all.append(MapLayer(name: "Satellite heat detections", symbol: "thermometer.high",
                            isOn: $model.showsDetections, key: "e", tint: .detection))
        return all
    }

    /// Ask's observers, apart from `body` so the compiler can type-check both.
    fileprivate func trackingAsk(_ content: some View) -> some View {
        content
    .onChange(of: ask?.moves.last?.id) {
        for move in ask?.takeMoves() ?? [] { handle(move.move) }
    }
    .onChange(of: ask?.isOpen) { _, open in
        askCountry = nil
        askEditing = false
        framing?.cancel()
        coveredByAsk = open == true ? Set(fronts) : []
        guard open == true else { return }
        search.end()
        sidebarSearchFocused = false
        #if os(iOS)
        if !isSplit { withAnimation(ShieldMotion.spring) { detent = .medium } }
        #endif
    }
    // Once put away, what Ask covered is gone: opened again, it stacks like anything new.
    .onChange(of: fronts) { _, now in coveredByAsk.formIntersection(now) }
    // Any new choice or Ask opening shows a hidden inspector: a click never seems to do nothing.
    // By id alone, so the flag can't outlive a choice whose copy hasn't arrived yet.
    .onChange(of: selectionKey) { inspectorHidden = false }
    // Read out from here, so an answer ending while something is stacked is still heard.
    .onChange(of: ask?.model.turns.last?.outcome) { _, outcome in
        guard let ask, ask.isOpen, outcome != nil, let turn = ask.model.turns.last,
              let words = AskTurnView.spoken(turn) else { return }
        AccessibilityNotification.Announcement(words).post()
    }
    // Filters changed by hand while the toast is up: Undo would throw that change away.
    .onChange(of: model.query) { _, query in
        if let undo = ask?.undo, query != undo.applied { ask?.dismissUndo() }
    }
    // Back in the app: Ask may have been switched on or off meanwhile.
    .onChange(of: scenePhase) { _, phase in
        guard phase == .active, let ask, !ask.model.isRunning else { return }
        Task { await ask.model.refresh() }
    }
    }

    // MARK: Map

    /// How much of the map's trailing edge the inspector covers: zero beside it, its width over it.
    /// How much of the map's trailing edge sits under the inspector (iPad); zero on the Mac,
    /// whose inspector is a column beside the map.
    private var inspectorCover: CGFloat {
        #if os(iOS)
        mapTrailingInset
        #else
        0
        #endif
    }

    private func mapLayer(showsNotices: Bool, bottomCover: CGFloat = 0, trailingCover: CGFloat = 0) -> some View {
        ZStack {
            HazardMapView(model: model, fitWorldRequest: fitWorldRequest, focus: focus,
                          bottomCover: bottomCover, trailingCover: trailingCover,
                          highlighted: Set(ask?.model.highlighted ?? []),
                          tapped: { ask?.model.clearHighlight() },
                          frontDayTapped: openFrontDay)
                .ignoresSafeArea()

            VStack(spacing: ShieldSpace.s2) {
                HStack(alignment: .top) {
                    statusAndChips
                    Spacer(minLength: ShieldSpace.s2)
                    #if os(macOS)
                    filterChips.fixedSize()
                    Spacer(minLength: ShieldSpace.s2)
                    #endif
                    mapControls
                }
                if let toast = model.toast {
                    NewEventToast(toast: toast, open: {
                        model.selectedEventID = toast.event.id
                        revealInspector()
                        model.dismissToast()
                    }, dismiss: model.dismissToast)
                    .id(toast.id)
                    .transition(reduceMotionForToast ? .opacity : .move(edge: .top).combined(with: .opacity))
                }
                if case .failed(.unreachable(let reason)) = model.phase {
                    ErrorBanner(message: reason, retry: model.reload)
                        .transition(.move(edge: .top).combined(with: .opacity))
                }
                if model.provider.isSampleData {
                    HStack { SampleDataBadge(); Spacer() }
                }
                legends
                Spacer()
                VStack(spacing: ShieldSpace.s2) {
                    bottom(showsNotices: showsNotices)
                    if isSplit {
                        ReplayBar(model: model, backToLive: model.endReplay)
                        // Replay's place: the two are never shown together.
                        DaySlider(front: model.frontLine)
                    }
                }
                    // Clear of the map's attribution ("Maps · Legal"), which must stay
                    // visible (DECISIONS #11).
                    .padding(.bottom, ShieldSpace.s6)
            }
            .padding(ShieldSpace.s3)
            #if os(macOS)
            // The legends must not size the window: AppKit takes the window's minimum from this
            // stack measured at almost no width, where their text wraps a word per line, so
            // turning a layer on made the window taller (S3.8 found the same in the sidebar).
            .frame(minHeight: 0, maxHeight: .infinity)
            #endif
            .animation(ShieldMotion.standard, value: model.phase)
            .animation(ShieldMotion.spring, value: model.selectedEventID)
            .animation(ShieldMotion.standard, value: model.showsDetections)
            .animation(ShieldMotion.standard, value: model.showsConflicts)
            .animation(ShieldMotion.standard, value: model.showsAsh)
            .animation(ShieldMotion.standard, value: model.showsFlights)
            .animation(ShieldMotion.standard, value: model.showsBases)
            .animation(ShieldMotion.standard, value: model.showsHistoric)
            .animation(ShieldMotion.standard, value: model.frontLine.isShown)
            .animation(ShieldMotion.standard, value: model.toast)
            .animation(ShieldMotion.standard, value: ask?.undo)
            .animation(ShieldMotion.standard, value: model.isReplaying)
        }
        // The undo toast is read out and leaves after 6 s, like the new-event one.
        .task(id: ask?.undo?.id) {
            guard let id = ask?.undo?.id else { return }
            AccessibilityNotification.Announcement("Ask changed the filters. Undo is available.").post()
            do { try await Task.sleep(for: .seconds(6)) } catch { return }
            if ask?.undo?.id == id { ask?.dismissUndo() }
        }
        // A toast is read out once and leaves after 6 s; a newer one restarts the clock.
        .task(id: model.toast?.id) {
            guard let toast = model.toast else { return }
            AccessibilityNotification.Announcement(toast.text).post()
            do { try await Task.sleep(for: .seconds(6)) } catch { return }
            if model.toast?.id == toast.id { model.dismissToast() }
        }
    }

    private var mapControls: some View {
        MapControls(
            isRefreshing: model.phase == .loading,
            layers: layers,
            groupsLayers: groupsLayers,
            isReplaying: model.isReplaying,
            replay: model.provider.supportsReplay ? { toggleReplay() } : nil,
            fitWorld: fitWorld,
            refresh: { model.reload() },
            focus: $frontFocus
        )
    }

    /// Top-left: the status, and on iOS replay's bar and the filters under it.
    private var statusAndChips: some View {
        // iPhone: the chips sit under the capsule, left of the controls (DESIGN.md
        // §10 shells); the Mac puts them top-centre.
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            StatusCapsule(model: model, isNarrow: !isSplit, ask: capsuleAsk, askIsOpen: ask?.isOpen == true)
            #if os(iOS)
            if !isSplit {
                ReplayBar(model: model, isCompact: replayBarIsCompact, backToLive: model.endReplay)
                DaySlider(front: model.frontLine, isCompact: replayBarIsCompact)
            }
            filterChips
            #endif
            // Under the chips it changed, beside the controls rather than below them.
            if let ask, let undo = ask.undo {
                FiltersChangedToast(undo: ask.undoFilters, dismiss: ask.dismissUndo)
                    .id(undo.id)
                    .transition(reduceMotionForToast ? .opacity : .move(edge: .top).combined(with: .opacity))
            }
        }
    }

    /// The key of each layer that is on.
    @ViewBuilder
    private var legends: some View {
        if model.showsDetections {
            HStack {
                DetectionLegend(layer: model.detections, failed: model.detectionsFailed,
                                isLoading: model.phase == .loading,
                                empty: model.emptiness(LayerSource.detections))
                Spacer()
            }
            .transition(.opacity)
        }
        if model.showsFlights {
            HStack {
                FlightsLegend(model: model)
                Spacer()
            }
            .transition(.opacity)
        }
        if model.showsBases {
            HStack {
                BasesLegend(model: model)
                Spacer()
            }
            .transition(.opacity)
        }
        if model.showsHistoric {
            HStack {
                HistoricLegend(model: model)
                Spacer()
            }
            .transition(.opacity)
        }
        if model.frontLine.isShown {
            HStack {
                FrontLegend(front: model.frontLine, now: { model.serverNow })
                Spacer()
            }
            .transition(.opacity)
        }
        if model.showsConflicts {
            HStack {
                ConflictLegend(count: model.conflicts?.totalCount, truncated: model.conflicts?.truncated ?? false,
                               failed: model.conflictsFailed, empty: model.emptiness(LayerSource.conflicts),
                               deaths: model.conflicts?.conflictDeaths)
                Spacer()
            }
            .transition(.opacity)
        }
        if model.showsAsh {
            HStack {
                AshLegend(count: model.ash?.events.count, failed: model.ashFailed,
                          empty: model.emptiness(LayerSource.ash))
                Spacer()
            }
            .transition(.opacity)
        }
    }

    /// The empty and truncated notices, when no list is in view to show them.
    @ViewBuilder
    private func bottom(showsNotices: Bool) -> some View {
        if !showsNotices {
            EmptyView()
        } else if let snapshot = model.snapshot, snapshot.totalCount == 0 {
            EmptyViewNotice(filtered: !model.shownQuery.isDefault, replayed: model.replayFrame,
                            zoomOut: fitWorld, resetFilters: model.resetFilters, backToLive: model.endReplay)
        } else if model.snapshot?.truncated == true {
            Notice(text: "Showing the most severe events here. Zoom in to see them all.")
        }
    }
}

// MARK: - Status capsule

/// `EVENWATCH` · live dot · freshness (DESIGN.md §10 shells). Re-reads the clock every 10 s.
private struct StatusCapsule: View {
    let model: LiveMapModel
    /// iPhone: the wordmark gives its room to replay's time.
    var isNarrow = false
    /// iPhone: Ask's entry, at the capsule's end (DESIGN.md §10.9); nil hides it.
    var ask: (() -> Void)?
    var askIsOpen = false
    @Environment(\.timeStyle) private var timeStyle

    var body: some View {
        TimelineView(.periodic(from: .now, by: 10)) { context in
            HStack(spacing: ShieldSpace.s2) {
                    if !(isNarrow && model.isReplaying) {
                        Text("EVENWATCH")
                            .font(ShieldFont.micro)
                            .tracking(ShieldTracking.micro)
                            .foregroundStyle(Color.muted)
                    }
                    // Filled while the live stream is connected, a ring while only polling:
                    // shape as well as colour (DESIGN.md §14).
                    Circle()
                        .fill(isLive ? dotColor : .clear)
                        .strokeBorder(dotColor, lineWidth: 1.5)
                        .frame(width: 6, height: 6)
                        .accessibilityHidden(true)
                    Text(status(now: context.date))
                        .font(ShieldFont.meta)
                        .foregroundStyle(textColor)
                        .contentTransition(.numericText())
                    if case .failed(.offline) = model.phase {
                        Button("Retry", action: model.reload)
                            .font(ShieldFont.meta.weight(.semibold))
                            .buttonStyle(.plain)
                            .foregroundStyle(Color.accent)
                    }
                }
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.vertical, ShieldSpace.s2)
            .accessibilityElement(children: .combine)
            .accessibilityValue(isLive ? "Live" : "")
            // Its own element: the status above reads as one.
            .modifier(AskEntry(ask: ask, isOpen: askIsOpen))
            // An overlay, so the line takes the capsule's width instead of widening it.
            .overlay(alignment: .bottom) { ProgressLine(isActive: model.phase == .loading || model.replayIsCatchingUp) }
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
            .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md)
                .strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
            .clipShape(RoundedRectangle(cornerRadius: ShieldRadius.md))
        }
    }

    /// Never in replay, whatever the stream does meanwhile.
    private var isLive: Bool { model.isLive && !model.isReplaying }

    private func status(now: Date) -> String {
        if model.isReplaying { return model.replayStatus(style: timeStyle) }
        switch model.phase {
        case .loading where model.lastSuccess == nil:
            return "Loading events…"
        case .failed(.offline):
            return model.lastSuccess.map { "Offline · showing data from \(Freshness.clock($0, style: timeStyle))" } ?? "Offline"
        default:
            // While live, a heartbeat confirms the data too (S3.6); the dot says it's live.
            guard let last = model.lastUpdate else { return "No data yet" }
            let ago = Freshness.relative(last, now: now)
            return model.dataIsStale ? "Last update \(ago)" : "Updated \(ago)"
        }
    }

    private var dotColor: Color {
        if model.isReplaying { return Color.warning }
        return switch model.phase {
        case .failed(.offline): Color.muted
        case .failed: Color.danger
        default: model.dataIsStale ? Color.warning : Color.ok
        }
    }

    private var textColor: Color {
        if model.isReplaying { return Color.warning }
        if case .failed(.offline) = model.phase { return Color.warning }
        return model.dataIsStale ? Color.warning : Color.ink
    }
}

/// Ask's button at the end of the status capsule (iPhone, DESIGN.md §10.9): a hairline, then
/// `sparkles` (a draft glyph for the owner).
private struct AskEntry: ViewModifier {
    var ask: (() -> Void)?
    var isOpen: Bool

    func body(content: Content) -> some View {
        HStack(spacing: 0) {
            content
            if let ask {
                Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(width: 1)
                Button(action: ask) {
                    Image(systemName: "sparkles")
                        .font(ShieldFont.body.weight(.semibold))
                        .foregroundStyle(Color.accent)
                        .frame(width: 44)
                        .frame(maxHeight: .infinity)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(isOpen ? "Close Ask" : "Ask")
            }
        }
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// A thin accent line under the capsule while loading (DESIGN.md §10.1 *Loading*).
private struct ProgressLine: View {
    var isActive: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        GeometryReader { proxy in
            if isActive {
                if reduceMotion {
                    Rectangle().fill(Color.accent.opacity(0.6))
                } else {
                    PhaseAnimator([false, true]) { forward in
                        Rectangle()
                            .fill(Color.accent)
                            .frame(width: proxy.size.width * 0.3)
                            .offset(x: forward ? proxy.size.width * 0.7 : 0)
                    } animation: { _ in .easeInOut(duration: 0.9) }
                }
            }
        }
        .frame(height: 2)
        .accessibilityHidden(true)
    }
}

// MARK: - Controls

/// One of the map's layers, as its switch shows it.
private struct MapLayer: Identifiable {
    var name: String
    var symbol: String
    var isOn: Binding<Bool>
    /// With ⌥⌘, where the switch is a button of its own.
    var key: KeyEquivalent
    var tint: Color = .accent
    var id: String { name }
}

/// Floating controls, top-right, 44 pt targets (DESIGN.md §9).
private struct MapControls: View {
    var isRefreshing: Bool
    var layers: [MapLayer]
    /// One Layers button (owner, 2026-12-13) on an iPhone and in a narrow iPad window: a switch each
    /// would run under the sheet at medium. The Mac and a full iPad have the height.
    var groupsLayers: Bool
    var isReplaying: Bool
    /// Nil hides the button: no server to replay from (sample data).
    var replay: (() -> Void)?
    var fitWorld: () -> Void
    var refresh: () -> Void
    var focus: AccessibilityFocusState<FrontFocus?>.Binding

    var body: some View {
        VStack(spacing: 0) {
            if groupsLayers {
                layersMenu
                    .accessibilityFocused(focus, equals: .layers)
                    .background { shortcuts }
                Divider().overlay(Color.ink.opacity(ShieldAlpha.hairline))
            } else {
                ForEach(layers) { layer in
                    switchButton(layer)
                    Divider().overlay(Color.ink.opacity(ShieldAlpha.hairline))
                }
            }
            if let replay {
                replayButton(replay)
                Divider().overlay(Color.ink.opacity(ShieldAlpha.hairline))
            }
            button("globe.europe.africa", label: "Show the whole world", action: fitWorld)
                .keyboardShortcut("0", modifiers: .command)
            Divider().overlay(Color.ink.opacity(ShieldAlpha.hairline))
            button("arrow.clockwise", label: "Refresh", action: refresh)
                .keyboardShortcut("r", modifiers: .command)
                .disabled(isRefreshing)
        }
        .frame(width: 44)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
    }

    /// Stays open while switching, so several layers take one visit.
    private var layersMenu: some View {
        let shown = layers.filter(\.isOn.wrappedValue)
        return Menu {
            ForEach(layers) { layer in
                Toggle(layer.name, systemImage: layer.symbol, isOn: layer.isOn)
            }
            #if os(iOS)
            .menuActionDismissBehavior(.disabled)
            #endif
        } label: {
            icon("square.3.layers.3d", isOn: !shown.isEmpty, tint: .accent)
        }
        .menuOrder(.fixed)
        .buttonStyle(.plain)
        .accessibilityLabel("Layers")
        .accessibilityValue(shown.isEmpty ? "None shown" : "\(Self.list(shown.map(\.name))) shown")
    }

    /// A menu's own shortcuts work only while it is open, and a narrow iPad window can have a
    /// keyboard. Not on an iPhone: the buttons stay in its accessibility tree, if without a size.
    private var shortcuts: some View {
        ZStack {
            if hasKeyboardShortcuts {
                ForEach(layers) { layer in
                    Button("") { layer.isOn.wrappedValue.toggle() }
                        .keyboardShortcut(layer.key, modifiers: [.command, .option])
                }
            }
        }
        .opacity(0)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    private var hasKeyboardShortcuts: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .pad
        #else
        true
        #endif
    }

    /// In English, like the names it joins.
    private static func list(_ names: [String]) -> String {
        names.formatted(.list(type: .and).locale(Locale(identifier: "en")))
    }

    /// The map at a past minute (ADR 39), tinted like its status while on. ⌥⌘R (owner, 2026-12-13):
    /// ⌥⌘T hides the toolbar in most Mac apps.
    private func replayButton(_ action: @escaping () -> Void) -> some View {
        Button(action: action) { icon("clock", isOn: isReplaying, tint: .warning) }
            .buttonStyle(.plain)
            .accessibilityLabel("Replay")
            .accessibilityValue(isReplaying ? "On" : "Off")
            .accessibilityAddTraits(.isToggle)
            .help(isReplaying ? "Back to live" : "Replay")
            .keyboardShortcut("r", modifiers: [.command, .option])
    }

    private func switchButton(_ layer: MapLayer) -> some View {
        let isOn = layer.isOn.wrappedValue
        let name = layer.name.prefix(1).lowercased() + layer.name.dropFirst()
        return Button { layer.isOn.wrappedValue.toggle() } label: {
            icon(layer.symbol, isOn: isOn, tint: layer.tint)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(layer.name)
        .accessibilityValue(isOn ? "Shown" : "Hidden")
        .accessibilityAddTraits(.isToggle)
        .help(isOn ? "Hide \(name)" : "Show \(name)")
        .keyboardShortcut(layer.key, modifiers: [.command, .option])
    }

    private func icon(_ symbol: String, isOn: Bool, tint: Color) -> some View {
        Image(systemName: symbol)
            .font(.system(size: 16, weight: .semibold))
            .foregroundStyle(isOn ? tint : Color.ink)
            .frame(width: 44, height: 44)
            .background(isOn ? tint.opacity(0.14) : .clear)
            .contentShape(Rectangle())
    }

    private func button(_ symbol: String, label: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(Color.ink)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .help(label)
    }
}

// MARK: - Banners and notices

/// What the heat layer is and how old it is: "Detected 3 h ago", never "Updated" (FIRMS NRT
/// lags the satellite pass by ~3 h, DESIGN.md §5).
private struct DetectionLegend: View {
    var layer: DetectionLayer
    var failed: Bool
    var isLoading: Bool
    var empty = LayerEmptiness.noneInView

    var body: some View {
        TimelineView(.periodic(from: .now, by: 60)) { context in
            HStack(spacing: ShieldSpace.s2) {
                Circle().fill(Color.detection).frame(width: 6, height: 6).accessibilityHidden(true)
                Text(text(now: context.date))
                    .font(ShieldFont.meta)
                    .foregroundStyle(failed ? Color.warning : Color.ink)
            }
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.vertical, ShieldSpace.s2)
            .background(.ultraThinMaterial, in: Capsule())
            .overlay(Capsule().strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
            .accessibilityElement(children: .combine)
        }
    }

    private func text(now: Date) -> String {
        if failed { return "Heat detections didn’t load" }
        var parts = ["Satellite heat detections"]
        if let latest = layer.latest {
            parts.append("Detected \(Freshness.relative(latest, now: now))")
        } else if isLoading {
            parts.append("Loading…")
        } else {
            // Never read, or gone stale: none here would be a claim it can't make.
            parts.append(empty.sentence)
        }
        if case .points(_, truncated: true) = layer { parts.append("Zoom in for all") }
        return parts.joined(separator: " · ")
    }
}

/// The conflicts layer's key: what is shown, and that it is not live (BACKLOG L2 copy).
private struct ConflictLegend: View {
    var count: Int?
    var truncated = false
    var failed: Bool
    var empty = LayerEmptiness.noneInView
    var deaths: ConflictDeaths?

    var body: some View {
        LayerLegend(symbol: HazardType.conflict.sfSymbol,
                    headline: ConflictLayer.headline(count: count, truncated: truncated, failed: failed, empty: empty),
                    facts: failed ? [] : ConflictLayer.deathLines(deaths),
                    note: ConflictLayer.note, failed: failed)
    }
}

/// A layer's key: its glyph and headline over the line that says what the data are.
private struct LayerLegend: View {
    var symbol: String
    var headline: String
    var facts: [String] = []
    var note: String
    var failed: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s1) {
            HStack(spacing: ShieldSpace.s2) {
                Image(systemName: symbol)
                    .font(.system(size: 11, weight: .semibold))
                    .accessibilityHidden(true)
                Text(headline)
                    .font(ShieldFont.meta.weight(.semibold))
            }
            .foregroundStyle(failed ? Color.warning : Color.ink)
            ForEach(facts, id: \.self) { fact in
                Text(fact)
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.ink)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Text(note)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, ShieldSpace.s3)
        .padding(.vertical, ShieldSpace.s2)
        .frame(maxWidth: 360, alignment: .leading)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
        .accessibilityElement(children: .combine)
    }
}

/// The ash layer's key: how many advisories are in view, and always what they are (ADR 38).
private struct AshLegend: View {
    var count: Int?
    var failed: Bool
    var empty = LayerEmptiness.noneInView

    var body: some View {
        LayerLegend(symbol: HazardType.volcanicAsh.sfSymbol,
                    headline: AshLayer.headline(count: count, failed: failed, empty: empty),
                    note: AshLayer.note, failed: failed)
    }
}

/// *Error:* `danger` text on `panel`, with Retry. The map stays (DESIGN.md §10.1).
private struct ErrorBanner: View {
    var message: String
    var retry: () -> Void

    var body: some View {
        HStack(spacing: ShieldSpace.s3) {
            Image(systemName: "exclamationmark.triangle.fill")
                .foregroundStyle(Color.danger)
                .accessibilityHidden(true)
            Text(message)
                .font(ShieldFont.body)
                .foregroundStyle(Color.danger)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button("Retry", action: retry)
                .font(ShieldFont.body.weight(.semibold))
                .buttonStyle(.plain)
                .foregroundStyle(Color.accent)
        }
        .padding(ShieldSpace.s3)
        .background(Color.panel, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.danger.opacity(0.35)))
        .frame(maxWidth: 560)
        .accessibilityElement(children: .combine)
    }
}

/// *Empty view:* says what isn't covered instead of implying safety (DECISIONS #7).
private struct EmptyViewNotice: View {
    /// Filters are on: they, not the sources, may be what hides the events (DESIGN.md §15).
    var filtered: Bool
    var replayed: ReplayFrame?
    var zoomOut: () -> Void
    var resetFilters: () -> Void
    var backToLive: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            EmptyViewWords(filtered: filtered, replayed: replayed)
            HStack(spacing: ShieldSpace.s5) {
                // Before the record neither would find anything.
                if replayed?.isBeforeRecord == true {
                    Button("Back to live", action: backToLive)
                } else {
                    if filtered {
                        Button("Reset filters", action: resetFilters)
                    }
                    Button("Zoom out", action: zoomOut)
                }
            }
            .font(ShieldFont.body.weight(.semibold))
            .buttonStyle(.plain)
            .foregroundStyle(Color.accent)
        }
        .padding(ShieldSpace.s4)
        .frame(maxWidth: 560, alignment: .leading)
        .background(Color.panel, in: RoundedRectangle(cornerRadius: ShieldRadius.lg))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.lg).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
    }
}

private struct Notice: View {
    var text: String

    var body: some View {
        Text(text)
            .font(ShieldFont.meta)
            .foregroundStyle(Color.muted)
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.vertical, ShieldSpace.s2)
            .background(.ultraThinMaterial, in: Capsule())
    }
}

/// What can sit in front of Ask's panel (DESIGN.md §10.9 "stacks").
enum AskFront: Hashable {
    case event(UUID)
    case aircraft(String)
    case base(String)
    case site(String)
    /// A front line day's detail, by its date.
    case frontDay(String)
    case country(ObjectIdentifier)
}

/// Applies `MapScreen.trackingAsk`, keeping that chain out of `body`.
private struct ReplayTracking: ViewModifier {
    let screen: MapScreen
    func body(content: Content) -> some View { screen.trackingReplay(content) }
}

private struct AskTracking: ViewModifier {
    let screen: MapScreen
    func body(content: Content) -> some View { screen.trackingAsk(content) }
}
