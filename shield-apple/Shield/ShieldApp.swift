import ShieldAPI
import ShieldCore
import ShieldTelemetry
import SwiftUI

@main
struct ShieldApp: App {
    /// The API when the build has one (Debug: localhost, BACKLOG "Local-first"), else sample
    /// data, which `MapScreen` then badges (DESIGN.md §15).
    @State private var model: LiveMapModel
    /// Ask (ADR 40) when the build has an API; nil on sample data.
    @State private var ask: AskController?

    init() {
        #if !DEBUG
        // Crash reports and app-open counts, in TestFlight and App Store builds that carry their
        // keys (S3.10, docs/privacy: none of it identifies the person). Never in Debug, so local
        // and UI-test runs, which use Debug, send nothing.
        Telemetry.start(TelemetrySettings(info: Bundle.main.infoDictionary ?? [:],
                                          process: ProcessInfo.processInfo.environment))
        #endif
        let model = Self.makeModel()
        _model = State(initialValue: model)
        _ask = State(initialValue: Self.makeAsk(map: model))
    }

    private static func makeModel() -> LiveMapModel {
        let filters = FilterStore()
        #if DEBUG
        // Screenshot runs start clean (`SHIELD_RESET_FILTERS=1`): saved filters would leak
        // from one launch into the next.
        if ProcessInfo.processInfo.environment["SHIELD_RESET_FILTERS"] == "1" { filters.clear() }
        #endif
        // The person's filters, kept across launches (S3.3).
        let model = LiveMapModel(provider: ShieldApp.makeProvider(), filters: filters)
        #if DEBUG
        // Screenshot automation: start with heat detections on (`SHIELD_DETECTIONS=1`) …
        let env = ProcessInfo.processInfo.environment
        if env["SHIELD_DETECTIONS"] == "1" { model.showsDetections = true }
        // … with the armed-conflicts layer on (`SHIELD_CONFLICTS=1`).
        if env["SHIELD_CONFLICTS"] == "1" { model.showsConflicts = true }
        // … with the volcanic-ash layer on (`SHIELD_ASH=1`).
        if env["SHIELD_ASH"] == "1" { model.showsAsh = true }
        // … with the military-bases layer on (`SHIELD_BASES=1`).
        if env["SHIELD_BASES"] == "1" { model.showsBases = true }
        // … with the front line layer wanted (`SHIELD_FRONT_LINE=1`): it shows once the server lists VIINA.
        if env["SHIELD_FRONT_LINE"] == "1" { model.showsFrontLine = true }
        // … with the historic-sites layer on (`SHIELD_HISTORIC=1`).
        if env["SHIELD_HISTORIC"] == "1" { model.showsHistoric = true }
        // … showing only World Heritage Sites (`SHIELD_WORLD_HERITAGE=1`).
        if env["SHIELD_WORLD_HERITAGE"] == "1" { model.historicWorldHeritageOnly = true }
        // … and with an event selected (`SHIELD_SELECT=<event id>`).
        if let id = env["SHIELD_SELECT"].flatMap(UUID.init(uuidString:)) { model.selectedEventID = id }
        // … and with a set of filters on (`SHIELD_FILTER_DEMO=1`): moderate and up, warnings
        // and forecasts, earthquakes and floods, and those that ended in the last 7 days.
        if env["SHIELD_FILTER_DEMO"] == "1" {
            var q = EventQuery()
            q.minimumSeverity = .moderate
            q.kinds = [.warning, .forecast]
            q.types = [.earthquake, .flood]
            q.window = 7 * 86400
            q.includeResolved = true
            model.query = q
        }
        // … and with resolved events included (`SHIELD_RESOLVED=1`).
        if env["SHIELD_RESOLVED"] == "1" { model.query.includeResolved = true }
        #endif
        return model
    }

    private static func makeAsk(map: LiveMapModel) -> AskController? {
        guard let url = AppConfig.apiBaseURL, !map.provider.isSampleData else { return nil }
        var permission = AskPermission()
        #if DEBUG
        // UI tests: `SHIELD_ASK_PERMISSION=reset` starts as if the reader was never asked.
        if ProcessInfo.processInfo.environment["SHIELD_ASK_PERMISSION"] == "reset" {
            permission = AskPermission(key: "ask.agreedProviders.uitest")
            UserDefaults.standard.removeObject(forKey: permission.key)
        }
        #endif
        return AskController(service: APIAskService(client: .shield(baseURL: url), stream: LiveStreamConfig(baseURL: url)),
                             map: map, permission: permission)
    }

    /// Whose clock times are shown in (Settings; local unless UTC was chosen).
    @AppStorage(ClockZone.key) private var clockZone = ClockZone.local

    /// Finished or skipped the first-run cards (DESIGN.md §10.8).
    @AppStorage(Onboarding.completedKey) private var onboardingCompleted = false
    /// Read once at launch: whether this run starts on the cards, and on which.
    @State private var onboarding: Int? = {
        let env = ShieldApp.automationEnvironment
        let completed = UserDefaults.standard.bool(forKey: Onboarding.completedKey)
        return Onboarding.shouldShow(completed: completed, environment: env) ? Onboarding.firstCard(environment: env) : nil
    }()

    /// `SHIELD_*` launch hooks exist in Debug builds only.
    private static var automationEnvironment: [String: String] {
        #if DEBUG
        ProcessInfo.processInfo.environment
        #else
        [:]
        #endif
    }

    var body: some Scene {
        WindowGroup {
            Group {
                #if DEBUG
                // Screenshot automation: `SHIELD_GALLERY=1` (or `=detail`) opens the component gallery instead.
                if ProcessInfo.processInfo.environment["SHIELD_GALLERY"] != nil {
                    ComponentGallery(provider: SampleEventProvider())
                } else {
                    root
                }
                #else
                root
                #endif
            }
            .preferredColorScheme(.dark)
            .tint(.accent)
            .environment(\.timeStyle, clockZone.style)
        }
        #if os(macOS)
        .defaultSize(width: 1200, height: 800)
        #endif
        .commands { SidebarCommands() }

        #if os(macOS)
        // ⌘, (DESIGN.md §10 shortcuts).
        Settings {
            NavigationStack { SettingsView() }
                .frame(width: 420, height: 200)
                .preferredColorScheme(.dark)
                .tint(.accent)
        }
        #endif

        #if os(macOS) && DEBUG
        Window("Component Gallery", id: "gallery") {
            ComponentGallery(provider: SampleEventProvider())
                .preferredColorScheme(.dark)
                .tint(.accent)
        }
        .defaultSize(width: 1100, height: 760)
        #endif
    }

    /// The cards stand in for the map until they're done: the iPhone map keeps its sheet
    /// presented, so the cards can't be a modal over it.
    @ViewBuilder
    private var root: some View {
        if let start = onboarding {
            OnboardingView(startAt: start) {
                onboardingCompleted = true
                withAnimation(ShieldMotion.standard) { onboarding = nil }
            }
            .transition(.opacity)
        } else {
            MapScreen(model: model, ask: ask)
        }
    }

    private static func makeProvider() -> any HazardEventProvider {
        guard let url = AppConfig.apiBaseURL else { return SampleEventProvider() }
        // Polls /v1/events and follows /v1/stream for live changes (S3.6).
        return APIEventProvider(client: .shield(baseURL: url), stream: LiveStreamConfig(baseURL: url),
                                shapes: FrontShapesStore(baseURL: url))
    }
}
