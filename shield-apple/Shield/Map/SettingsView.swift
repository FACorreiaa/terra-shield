import ShieldCore
import SwiftUI

/// Settings (DESIGN.md §10 shells: the capsule's gear on iPhone, a sidebar row on iPad, ⌘, on the
/// Mac). For now only the clock times are shown on (owner, 2026-12-16), in the web's words.
struct SettingsView: View {
    /// Nil in the Mac's Settings window, which closes like any window.
    var done: (() -> Void)?

    @AppStorage(ClockZone.key) private var clockZone = ClockZone.local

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
}
