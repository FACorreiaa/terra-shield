import ShieldCore
import SwiftUI

/// The events behind a tapped circle (owner, 2026-12-19: a tap shows what is happening there, not
/// another zoom). Hosted by the iPhone sheet and the Mac and iPad sidebar, where a country's
/// overview sits. A row opens the event; its detail closes back to this list.
struct ClusterAreaView: View {
    let area: ClusterArea
    let model: LiveMapModel
    /// The system's or the country list's name for an ISO code.
    var countryName: (String) -> String
    var zoomIn: () -> Void
    var close: () -> Void
    var selectEvent: (HazardEvent) -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: ShieldSpace.s4) {
                header
                content
            }
            .padding(.horizontal, ShieldSpace.s5)
            .padding(.vertical, ShieldSpace.s4)
        }
        .accessibilityIdentifier("clusterList")
    }

    // MARK: Header

    /// What the list holds once loaded; the circle's own count until then.
    private var count: Int { area.phase == .loaded ? area.events.count : area.count }

    private var header: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s1) {
            HStack(alignment: .firstTextBaseline, spacing: ShieldSpace.s2) {
                Text(count == 1 ? "1 event here" : "\(count) events here")
                    .font(ShieldFont.title)
                    .tracking(ShieldTracking.title)
                    .foregroundStyle(Color.ink)
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: ShieldSpace.s2)
                Button(action: close) {
                    Image(systemName: "xmark.circle.fill")
                        .font(.title3)
                        .symbolRenderingMode(.hierarchical)
                        .foregroundStyle(Color.muted)
                }
                .buttonStyle(.plain)
                // No Escape shortcut here: the map screen's Escape closes an open event first.
                .accessibilityLabel("Close the list")
            }
            if let places {
                Text(places)
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Button(action: zoomIn) {
                Label("Zoom in here", systemImage: "plus.magnifyingglass")
                    .font(ShieldFont.meta.weight(.semibold))
            }
            .buttonStyle(.plain)
            .foregroundStyle(Color.accent)
            .padding(.top, ShieldSpace.s1)
        }
    }

    /// "Spain, Portugal and France", "Spain, Portugal, France and 2 more".
    private var places: String? {
        let names = area.countryCodes.map(countryName)
        guard !names.isEmpty else { return nil }
        let shown = Array(names.prefix(3))
        let rest = names.count - shown.count
        if rest > 0 { return shown.joined(separator: ", ") + " and \(rest) more" }
        guard shown.count > 1 else { return shown[0] }
        return shown.dropLast().joined(separator: ", ") + " and " + shown[shown.count - 1]
    }

    // MARK: Content

    @ViewBuilder
    private var content: some View {
        switch area.phase {
        case .loading:
            ProgressView().frame(maxWidth: .infinity, alignment: .leading)
        case .failed(let failure):
            VStack(alignment: .leading, spacing: ShieldSpace.s3) {
                Text(failure.message)
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.danger)
                    .fixedSize(horizontal: false, vertical: true)
                Button("Retry") { Task { await area.load() } }
                    .font(ShieldFont.body.weight(.semibold))
                    .buttonStyle(.plain)
                    .foregroundStyle(Color.accent)
            }
        case .loaded:
            VStack(alignment: .leading, spacing: ShieldSpace.s2) {
                if area.truncated {
                    Text("Showing the \(area.events.count) most severe of \(area.count). Zoom in for all.")
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(area.events) { event in
                        Button { selectEvent(event) } label: {
                            EventRow(event: event, source: model.sources[event.source],
                                     isStale: model.isStale(event),
                                     isSelected: model.selectedEventID == event.id)
                        }
                        .buttonStyle(.plain)
                        .padding(.vertical, ShieldSpace.s1)
                    }
                }
            }
        }
    }
}
