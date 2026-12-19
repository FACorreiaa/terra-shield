import ShieldCore
import ShieldTelemetry
import SwiftUI

/// Settings (DESIGN.md §10 shells: the capsule's gear on iPhone, a sidebar row on iPad, ⌘, on the
/// Mac): the clock times are shown on (owner, 2026-12-16), in the web's words, and whether the
/// app sends crash reports and app-open counts (S3.10, owner 2026-12-19: a switch, on by default).
struct SettingsView: View {
    /// Nil in the Mac's Settings window, which closes like any window.
    var done: (() -> Void)?

    @AppStorage(ClockZone.key) private var clockZone = ClockZone.local
    @AppStorage(Telemetry.enabledKey) private var sharesDiagnostics = true

    /// The privacy page names both services and says what each gets.
    private static let privacyURL = URL(string: "https://aegis.facorreia.com/privacy")!

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: ShieldSpace.s3) {
                Text("TIME")
                    .font(ShieldFont.micro)
                    .tracking(ShieldTracking.micro)
                    .foregroundStyle(Color.muted)
                    .accessibilityAddTraits(.isHeader)
                Text("Show times in")
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
                    .accessibilityHidden(true)
                Picker("Show times in", selection: $clockZone) {
                    ForEach(ClockZone.allCases, id: \.self) { zone in
                        Text(zone.label).tag(zone)
                    }
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                privacy
                    .padding(.top, ShieldSpace.s5)
            }
            .padding(ShieldSpace.s5)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .background(Color.panel)
        .navigationTitle("Settings")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .toolbar {
            if let done {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done", action: done)
                        .keyboardShortcut(.cancelAction)
                }
            }
        }
    }

    private var privacy: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s3) {
            Text("PRIVACY")
                .font(ShieldFont.micro)
                .tracking(ShieldTracking.micro)
                .foregroundStyle(Color.muted)
                .accessibilityAddTraits(.isHeader)
            Toggle("Send crash reports and app-open counts", isOn: Binding(
                get: { sharesDiagnostics },
                set: { on in
                    sharesDiagnostics = on
                    Telemetry.setEnabled(on)
                }
            ))
            .font(ShieldFont.body)
            Text("Neither can identify you.")
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
            Link("What is sent", destination: Self.privacyURL)
                .font(ShieldFont.meta)
        }
    }
}
