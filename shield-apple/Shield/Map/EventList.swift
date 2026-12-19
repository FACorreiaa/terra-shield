import ShieldCore
import SwiftUI

/// The events in the viewport, most severe first, then newest (DESIGN.md §10.1). It is the
/// accessible alternative to the map (§14), so it is hosted by the iOS sheet and by the
/// sidebar, and choosing a row selects the same event the map would.
///
/// Events inside a cluster are not listed, because the server sends a cluster as a count. The
/// list says how many it leaves out instead of looking complete.
struct EventList: View {
    @Bindable var model: LiveMapModel
    var zoomOut: () -> Void
    @Environment(\.timeStyle) private var timeStyle

    var body: some View {
        if model.isReplaying {
            VStack(spacing: 0) {
                // The list says so itself: at large the sheet covers the status and the bar.
                Text(model.replayStatus(style: timeStyle))
                    .font(ShieldFont.meta.weight(.semibold))
                    .foregroundStyle(Color.warning)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, ShieldSpace.s5)
                    .padding(.top, ShieldSpace.s3)
                    .accessibilityAddTraits(.isHeader)
                content
            }
        } else {
            content
        }
    }

    @ViewBuilder
    private var content: some View {
        if let snapshot = model.snapshot {
            if snapshot.totalCount == 0, model.conflicts?.events.isEmpty ?? true, model.ash?.events.isEmpty ?? true {
                message {
                    // The list, not the map, so the Sentinel may stand here (DESIGN.md §11).
                    EmptyState {
                        EmptyViewWords(filtered: !model.shownQuery.isDefault, replayed: model.replayFrame)
                    } actions: {
                        // Before the record neither would find anything.
                        if model.replayIsBeforeRecord {
                            Button("Back to live", action: model.endReplay)
                        } else {
                            if !model.shownQuery.isDefault {
                                Button("Reset filters", action: model.resetFilters)
                            }
                            Button("Zoom out", action: zoomOut)
                        }
                    }
                }
            } else {
                list(snapshot)
            }
        } else if case .failed(let failure) = model.phase {
            message {
                Text(failure.message)
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.danger)
                Button("Retry", action: model.reload)
                    .font(ShieldFont.body.weight(.semibold))
                    .buttonStyle(.plain)
                    .foregroundStyle(Color.accent)
            }
        } else {
            message {
                Text(model.isReplaying ? "Loading replay…" : "Loading events…")
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.muted)
            }
        }
    }

    private func list(_ snapshot: MapSnapshot) -> some View {
        // Most severe, then newest; resolved events last.
        let events = snapshot.events.sortedForDisplay()
        let clustered = snapshot.totalCount - snapshot.events.count
        return rows(events, noHazards: snapshot.totalCount == 0, conflicts: model.conflicts, ash: model.ash)
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if clustered > 0 || snapshot.truncated {
                    footnote(clustered: clustered, listed: events.count, truncated: snapshot.truncated)
                }
            }
    }

    @ViewBuilder
    private func rows(_ events: [HazardEvent], noHazards: Bool, conflicts: MapSnapshot?,
                      ash: MapSnapshot?) -> some View {
        #if os(macOS)
        // A selection list, so ↑ / ↓ move through the events (DESIGN.md §10 shortcuts).
        List(selection: $model.selectedEventID) {
            ForEach(events) { row($0) }
            if let conflicts { conflictSection(conflicts) }
            if let ash, !ash.events.isEmpty { ashSection(ash) }
        }
        .listStyle(.sidebar)
        #else
        List {
            ForEach(events) { listRow($0) }
            // Not when they are only grouped on the map: the footnote counts those.
            if noHazards, conflicts != nil || ash != nil {
                Text("No hazards in this view from covered sources.")
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.muted)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: ShieldSpace.s3, leading: ShieldSpace.s5,
                                              bottom: ShieldSpace.s3, trailing: ShieldSpace.s5))
            }
            if let conflicts { conflictSection(conflicts) }
            if let ash, !ash.events.isEmpty { ashSection(ash) }
        }
        .listStyle(.plain)
        .scrollContentBackground(.hidden)
        #endif
    }

    #if os(iOS)
    private func listRow(_ event: HazardEvent) -> some View {
        Button { model.selectedEventID = event.id } label: { row(event) }
            .buttonStyle(.plain)
            .listRowBackground(model.selectedEventID == event.id ? Color.raised : Color.clear)
            .listRowSeparatorTint(Color.hairline)
            .listRowInsets(EdgeInsets(top: ShieldSpace.s2, leading: ShieldSpace.s5,
                                      bottom: ShieldSpace.s2, trailing: ShieldSpace.s5))
    }
    #endif

    /// Armed conflicts (ADR 27): their own section after the hazards, never mixed into them.
    private func conflictSection(_ conflicts: MapSnapshot) -> some View {
        let events = conflicts.events.sortedForDisplay()
        let clustered = conflicts.totalCount - conflicts.events.count
        return layerSection(
            events, title: "Armed conflicts · past 90 days",
            note: clustered > 0
                ? "Monthly research estimates (UCDP). \(clustered) more grouped on the map; zoom in to list them."
                : "Monthly research estimates (UCDP), not live reports.")
    }

    /// Volcanic ash (ADR 38): its own section after the conflicts', never mixed into the hazards.
    private func ashSection(_ ash: MapSnapshot) -> some View {
        layerSection(ash.events.sortedForDisplay(), title: AshLayer.section, note: AshLayer.sectionNote)
    }

    /// A layer's events under a title and the line that says what they are.
    private func layerSection(_ events: [HazardEvent], title: String, note: String) -> some View {
        Section {
            #if os(macOS)
            ForEach(events) { row($0) }
            #else
            ForEach(events) { listRow($0) }
            #endif
        } header: {
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                Text(title)
                    .font(ShieldFont.micro)
                    .tracking(ShieldTracking.micro)
                    .textCase(.uppercase)
                    .foregroundStyle(Color.muted)
                Text(note)
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.vertical, ShieldSpace.s2)
        }
    }

    private func row(_ event: HazardEvent) -> some View {
        EventRow(event: event, source: model.sources[event.source],
                 isStale: model.isStale(event), isReplayed: model.isReplaying,
                 isSelected: model.selectedEventID == event.id)
    }

    #if os(macOS)
    private static let chooseCircle = "Click a circle"
    #else
    private static let chooseCircle = "Tap a circle"
    #endif

    private func footnote(clustered: Int, listed: Int, truncated: Bool) -> some View {
        var lines: [String] = []
        if clustered > 0 {
            let events = clustered == 1 ? "1 event is" : "\(clustered) events are"
            // A circle lists its events when chosen (owner, 2026-12-19); replay's circles zoom in.
            let how = model.isReplaying ? "Zoom in to list them." : "\(Self.chooseCircle) to list them."
            lines.append(listed == 0 ? "\(events) grouped on the map. \(how)" : "\(events) also grouped on the map. \(how)")
        }
        if truncated { lines.append("Showing the most severe events here. Zoom in to see them all.") }
        return Text(lines.joined(separator: "\n"))
            .font(ShieldFont.meta)
            .foregroundStyle(Color.muted)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, ShieldSpace.s5)
            .padding(.vertical, ShieldSpace.s3)
            // Opaque: it sits on the sheet's material, and translucent layers never stack
            // (DESIGN.md §8).
            .background(Color.panel)
    }

    private func message<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) { content() }
            .padding(.horizontal, ShieldSpace.s5)
            .padding(.vertical, ShieldSpace.s4)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// What an empty view says. With filters on it says so first: the filters, not the sources, may
/// be what hides events here (DESIGN.md §15, data honesty).
struct EmptyViewWords: View {
    @Environment(\.timeStyle) private var timeStyle
    var filtered: Bool
    /// The frame shown, in replay.
    var replayed: ReplayFrame? = nil

    var body: some View {
        Text(words)
            .font(ShieldFont.body)
            .foregroundStyle(Color.ink)
        Text("Absence of data is not safety. Official warnings come from national services.")
            .font(ShieldFont.meta)
            .foregroundStyle(Color.muted)
    }

    private var words: String {
        // Before Shield's record, filters say nothing either: there is nothing to match.
        if let replayed, let since = replayed.recordedSince, replayed.isBeforeRecord {
            return ReplayWords.noRecord(at: replayed.asOf, since: since, style: timeStyle)
        }
        if filtered { return "No events in this view match your filters." }
        return replayed.map { ReplayWords.empty(at: $0.asOf, style: timeStyle) } ?? "No active events in this view from covered sources."
    }
}
